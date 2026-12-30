package cql

import (
	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
)

// This file converts positions and moves of the chess package.

// kinds converts the kinds of pieces of the chess package.
var kinds = [chess.King + 1]int{
	chess.Pawn: pawn, chess.Knight: knight, chess.Bishop: bishop, chess.Rook: rook, chess.Queen: queen, chess.King: king,
}

// chessPieces converts the kinds in the other direction.
var chessPieces = [king + 1]chess.Piece{
	pawn: chess.Pawn, knight: chess.Knight, bishop: chess.Bishop, rook: chess.Rook, queen: chess.Queen, king: chess.King,
}

// squareOf returns noSquare if the file or the rank is not on the board.
func squareOf(col chess.Col, rank chess.Rank) square {
	if col < chess.FirstCol || col > chess.LastCol || rank < chess.FirstRank || rank > chess.LastRank {
		return noSquare
	}
	return squareAt(int(col)-chess.FirstCol, int(rank)-chess.FirstRank)
}

func (s square) col() chess.Col {
	return chess.Col(chess.FirstCol + s.file()) // #nosec G115 -- the file is from 0 to 7
}

func (s square) chessRank() chess.Rank {
	return chess.Rank(chess.FirstRank + s.rank()) // #nosec G115 -- the rank is from 0 to 7
}

// newPosition returns the first position of a game.
func newPosition(b *chess.Board) position {
	p := position{
		sets: [numPieces]bitboard{empty: allSquares}, enPassant: noSquare,
		number: int(b.MoveNumber), clock: int(b.HalfmoveClock),
	}
	for i := range p.places {
		p.places[i] = noSquare
	}
	id := uint8(0)
	for file := range chess.BoardSize {
		for rank := range chess.BoardSize {
			s := squareAt(file, rank)
			if content := b.Get(s.col(), s.chessRank()); content != chess.Empty {
				id++
				p.put(s, makePiece(colorOf(chess.ExtractColour(content)), kinds[chess.ExtractPiece(content)]), id)
			}
		}
	}
	p.turn = colorOf(b.ToMove)
	if b.EnPassant {
		p.enPassant = squareOf(b.EPCol, b.EPRank)
	}
	for c, files := range [2][2]chess.Col{{b.WKingCastle, b.WQueenCastle}, {b.BKingCastle, b.BQueenCastle}} {
		for side, file := range files {
			p.castling[c][side] = squareOf(file, chess.Rank(chess.FirstRank+7*c))
		}
	}
	return p
}

func colorOf(c chess.Colour) color {
	if c == chess.White {
		return white
	}
	return black
}

// read returns the move of the game text, or false if no piece can make it. The text can
// name a move that is not legal, but the program can then still show the rest of the game.
func (p *position) read(source *chess.Move) (move, bool) {
	from, to := noSquare, squareOf(source.ToCol, source.ToRank)
	switch source.Class {
	case chess.PieceMove:
		from = p.originOfPiece(source, to)
	case chess.PawnMove, chess.EnPassantPawnMove, chess.PawnMoveWithPromotion:
		from = p.originOfPawn(source, to)
	}
	if from == noSquare {
		return p.readUnusual(source)
	}
	return p.moveBetween(from, to, source), true
}

// moveBetween returns the move of the piece on from.
func (p *position) moveBetween(from, to square, source *chess.Move) move {
	m := move{kind: plainMove, from: from, to: to, rookFrom: noSquare, rookTo: noSquare, captured: noSquare}
	switch {
	case p.board[to] != empty:
		m.captured = to
	case to == p.enPassant && p.board[from].kind() == pawn && from.file() != to.file(), source.Class == chess.EnPassantPawnMove:
		m.kind = enPassantMove
		m.captured = squareAt(to.file(), from.rank())
	}
	if source.Class == chess.PawnMoveWithPromotion {
		kind := kinds[source.PromotedPiece]
		if kind == 0 {
			kind = queen
		}
		m.promotion = makePiece(p.turn, kind)
	}
	return m
}

// originOfPiece returns the square of the only piece that can make a move such as Nbd7. It
// returns noSquare if there is none, or if the move is not usual.
func (p *position) originOfPiece(source *chess.Move, to square) square {
	if to == noSquare || p.colors[p.turn].has(to) {
		return noSquare
	}
	content := makePiece(p.turn, kinds[source.PieceToMove])
	origins := attacksOf(content, to, p.occupied()) & p.sets[content]
	if source.FromCol != 0 {
		origins &= fileA << (source.FromCol - chess.FirstCol)
	}
	if source.FromRank != 0 {
		origins &= rank1 << (8 * (source.FromRank - chess.FirstRank))
	}
	if from, ok := origins.single(); ok {
		return from
	}
	// If two pieces attack the square, only one of them can move without a danger for the king.
	from, _ := origins.choose(func(from square) bool {
		m := p.moveBetween(from, to, source)
		return p.isLegal(&m)
	}).single()
	return from
}

// originOfPawn returns the square of the pawn that can make a move such as e4 or exd5. It
// returns noSquare if there is none, or if the move is not usual.
func (p *position) originOfPawn(source *chess.Move, to square) square {
	back, startRank, lastRank := down, 1, 7
	if p.turn == black {
		back, startRank, lastRank = up, 6, 0
	}
	if to == noSquare || (to.rank() == lastRank) != (source.Class == chess.PawnMoveWithPromotion) {
		return noSquare
	}
	pawns, free := p.sets[makePiece(p.turn, pawn)], p.sets[empty]
	var origins bitboard
	switch {
	case source.FromCol != 0 && source.FromCol != to.col(): // a capture
		if (p.colors[p.turn.other()] | p.enPassant.set()).has(to) {
			origins = pawnAttacks[p.turn.other()][to] & pawns & (fileA << (source.FromCol - chess.FirstCol))
		}
	case free.has(to):
		one := to.set().step(back)
		origins = (one | (one&free).step(back)&(rank1<<(8*startRank))) & pawns
	}
	if source.FromRank != 0 {
		origins &= rank1 << (8 * (source.FromRank - chess.FirstRank))
	}
	from, _ := origins.single()
	return from
}

// readUnusual returns a move that the text does not describe in the usual way, such as
// g1f3 or exd, and castling and null moves. It leaves the decision to the engine package.
func (p *position) readUnusual(source *chess.Move) (move, bool) {
	board := p.chessBoard()
	source = engine.ResolveMove(board, source)
	m := move{from: noSquare, to: noSquare, rookFrom: noSquare, rookTo: noSquare, captured: noSquare}
	switch source.Class {
	case chess.NullMove:
		m.kind = nullMove
		m.from, _ = p.kingOf(p.turn)
		m.to = m.from
		return m, true
	case chess.KingsideCastle, chess.QueensideCastle:
		kingside := source.Class == chess.KingsideCastle
		rank, kingFile, rookFile := engine.CastlingSquares(board, kingside)
		m.kind, m.from, m.rookFrom = castleQueenside, squareOf(kingFile, rank), squareOf(rookFile, rank)
		m.to, m.rookTo = squareOf('c', rank), squareOf('d', rank)
		if kingside {
			m.kind, m.to, m.rookTo = castleKingside, squareOf('g', rank), squareOf('f', rank)
		}
		return m, p.sets[makePiece(p.turn, king)].has(m.from) && p.sets[makePiece(p.turn, rook)].has(m.rookFrom)
	}
	from, to := squareOf(engine.FindSource(board, source)), squareOf(source.ToCol, source.ToRank)
	if from == noSquare || to == noSquare || p.board[from] == empty {
		return m, false
	}
	return p.moveBetween(from, to, source), true
}

// chessBoard returns the board of the chess package with the same position.
func (p *position) chessBoard() *chess.Board {
	b := chess.NewBoard()
	b.MoveNumber, b.HalfmoveClock = uint(p.number), uint(p.clock)
	for pieces := p.occupied(); pieces != 0; pieces &= pieces - 1 {
		s := pieces.first()
		colour := chess.White
		if p.board[s].color() == black {
			colour = chess.Black
		}
		b.Set(s.col(), s.chessRank(), chess.MakeColouredPiece(colour, chessPieces[p.board[s].kind()]))
	}
	if s, ok := p.kingOf(white); ok {
		b.WKingCol, b.WKingRank = s.col(), s.chessRank()
	}
	if s, ok := p.kingOf(black); ok {
		b.BKingCol, b.BKingRank = s.col(), s.chessRank()
	}
	if p.turn == black {
		b.ToMove = chess.Black
	}
	if p.enPassant != noSquare {
		b.EnPassant, b.EPCol, b.EPRank = true, p.enPassant.col(), p.enPassant.chessRank()
	}
	for c, files := range [2][2]*chess.Col{{&b.WKingCastle, &b.WQueenCastle}, {&b.BKingCastle, &b.BQueenCastle}} {
		for side, file := range files {
			if s := p.castling[c][side]; s != noSquare {
				*file = s.col()
			}
		}
	}
	return b
}
