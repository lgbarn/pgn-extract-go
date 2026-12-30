package cql

import (
	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
)

// color is one of the two sides.
type color uint8

const (
	white color = iota
	black
)

func (c color) other() color { return c ^ 1 }

// piece is the content of a square.
type piece uint8

const (
	empty piece = iota
	whitePawn
	whiteKnight
	whiteBishop
	whiteRook
	whiteQueen
	whiteKing
	blackPawn
	blackKnight
	blackBishop
	blackRook
	blackQueen
	blackKing
	numPieces
)

// The kinds of pieces, as the "type" filter numbers them.
const (
	pawn = iota + 1
	knight
	bishop
	rook
	queen
	king
)

func makePiece(c color, kind int) piece { return piece(int(c)*king + kind) }

// kind returns a number from pawn to king, or 0 for an empty square.
func (p piece) kind() int {
	if p > whiteKing {
		return int(p) - king
	}
	return int(p)
}

func (p piece) color() color {
	if p > whiteKing {
		return black
	}
	return white
}

// letter returns the piece designator of p.
func (p piece) letter() byte { return "_PNBRQKpnbrqk"[p] }

// pieceSet has one bit for each value of piece.
type pieceSet uint16

const (
	whitePieces pieceSet = 1<<whitePawn | 1<<whiteKnight | 1<<whiteBishop | 1<<whiteRook | 1<<whiteQueen | 1<<whiteKing
	blackPieces          = whitePieces << king
	anyPiece             = whitePieces | blackPieces
	anyContent           = anyPiece | 1<<empty
)

// swapColors returns the set with each piece replaced by the same piece of the other side.
func (ps pieceSet) swapColors() pieceSet {
	return ps&(1<<empty) | ps&whitePieces<<king | ps&blackPieces>>king
}

// moveKind separates the moves that change more than two squares, or none.
type moveKind uint8

const (
	noMove moveKind = iota // the start position has no move that led to it
	plainMove
	enPassantMove
	castleKingside
	castleQueenside
	nullMove
)

// move is a move of the game or a possible move.
type move struct {
	kind             moveKind
	from, to         square // the squares of the king, for castling
	rookFrom, rookTo square // noSquare if the move is not castling
	captured         square // the square of the captured piece, or noSquare
	promotion        piece  // the new piece of a pawn, or empty
}

func (m *move) isCastling() bool { return m.kind == castleKingside || m.kind == castleQueenside }

// position is one position of a game.
type position struct {
	board     [64]piece
	sets      [numPieces]bitboard // the squares of each piece, and the empty squares
	colors    [2]bitboard
	ids       [64]uint8    // the number of the piece on each square, or 0
	places    [65]square   // the square of the piece with each number, or noSquare
	castling  [2][2]square // the rooks that can castle: by color, kingside first
	castled   [2]moveKind  // the castling move of each side in the game, or noMove
	enPassant square       // the square that a pawn passed with the last move
	turn      color
	number    int // of the move
	clock     int // half moves since the last capture or pawn move

	last   move        // the move that led to this position
	source *chess.Move // the same move in the game, or nil

	parent  *position
	child   *position // the position after the first move from here
	sibling *position // the next position with the same parent
	depth   int       // the number of variations around the position
	ply     int
	id      int // the main line has the numbers from 0, and the variations follow
}

func (p *position) occupied() bitboard { return p.colors[white] | p.colors[black] }

// find returns the squares that hold one of the pieces.
func (p *position) find(pieces pieceSet) bitboard {
	var found bitboard
	for i, set := range &p.sets {
		if pieces>>i&1 != 0 {
			found |= set
		}
	}
	return found
}

// put places a piece with a number on an empty square.
func (p *position) put(s square, content piece, id uint8) {
	b := s.set()
	p.board[s] = content
	p.sets[empty] &^= b
	p.sets[content] |= b
	p.colors[content.color()] |= b
	p.ids[s] = id
	p.places[id] = s
}

// clear removes the piece from a square, if there is one.
func (p *position) clear(s square) {
	content := p.board[s]
	if content == empty {
		return
	}
	b := s.set()
	p.board[s] = empty
	p.sets[content] &^= b
	p.sets[empty] |= b
	p.colors[content.color()] &^= b
	p.places[p.ids[s]] = noSquare
	p.ids[s] = 0
}

// attacksOf returns the squares that a piece on s attacks. A pawn attacks only the
// squares where it can capture.
func attacksOf(content piece, s square, occupied bitboard) bitboard {
	switch content.kind() {
	case pawn:
		return pawnAttacks[content.color()][s]
	case knight:
		return knightMoves[s]
	case bishop:
		return bishopAttacks(s, occupied)
	case rook:
		return rookAttacks(s, occupied)
	case queen:
		return rookAttacks(s, occupied) | bishopAttacks(s, occupied)
	case king:
		return kingMoves[s]
	}
	return 0
}

// attackersOf returns the squares of the pieces of both sides that attack s.
func (p *position) attackersOf(s square, occupied bitboard) bitboard {
	sets := &p.sets
	queens := sets[whiteQueen] | sets[blackQueen]
	attackers := pawnAttacks[black][s]&sets[whitePawn] |
		pawnAttacks[white][s]&sets[blackPawn] |
		knightMoves[s]&(sets[whiteKnight]|sets[blackKnight]) |
		kingMoves[s]&(sets[whiteKing]|sets[blackKing])
	if straight := queens | sets[whiteRook] | sets[blackRook]; straight != 0 {
		attackers |= rookAttacks(s, occupied) & straight
	}
	if diagonal := queens | sets[whiteBishop] | sets[blackBishop]; diagonal != 0 {
		attackers |= bishopAttacks(s, occupied) & diagonal
	}
	return attackers
}

// kingOf returns the square of the king, or false if the side has none.
func (p *position) kingOf(c color) (square, bool) {
	kings := p.sets[makePiece(c, king)]
	if kings == 0 {
		return noSquare, false
	}
	return kings.first(), true
}

// checkers returns the pieces that attack the king of c.
func (p *position) checkers(c color) bitboard {
	s, ok := p.kingOf(c)
	if !ok {
		return 0
	}
	return p.attackersOf(s, p.occupied()) & p.colors[c.other()]
}

func (p *position) inCheck() bool { return p.checkers(p.turn) != 0 }

func (p *position) isMate() bool { return p.inCheck() && !p.hasLegalMove() }

func (p *position) isStalemate() bool { return !p.inCheck() && !p.hasLegalMove() }

// isAncestorOf reports whether the game goes from p to q. A position is not its own ancestor.
func (p *position) isAncestorOf(q *position) bool {
	if q.ply <= p.ply {
		return false
	}
	for q.ply > p.ply {
		q = q.parent
	}
	return p == q
}

// gameTree holds the positions of a game.
type gameTree struct {
	game      *chess.Game
	positions []position  // in the order of the game text; their addresses do not change
	board     chess.Board // the position before the next move
	next      *chess.Move // the main line move that is not in positions yet
}

// load starts with the first position of a game. extend or loadAll add the others.
func (t *gameTree) load(game *chess.Game, variations bool) {
	t.game = game
	t.next = game.Moves
	if size := 1 + countMoves(game.Moves, variations); size > cap(t.positions) {
		t.positions = make([]position, 0, size+size/2)
	}

	t.board = *engine.NewBoardForGame(game)
	t.positions = t.positions[:1]
	p := &t.positions[0]
	*p = position{sets: [numPieces]bitboard{empty: allSquares}}
	for i := range p.places {
		p.places[i] = noSquare
	}
	id := uint8(0)
	for s, content := range t.boardChanges(p) {
		id++
		p.put(s, content, id)
	}
	t.readState(p)
}

// extend adds the next position of the main line, or returns nil after the last one.
func (t *gameTree) extend() *position {
	if t.next == nil {
		return nil
	}
	p := t.advance(&t.positions[len(t.positions)-1], t.next)
	if p == nil {
		t.next = nil
		return nil
	}
	p.id = p.ply
	t.next = t.next.Next
	return p
}

// loadAll adds all other positions of the main line, and of the variations if wanted.
func (t *gameTree) loadAll(variations bool) {
	if !variations {
		for t.extend() != nil {
		}
		return
	}
	t.addLine(&t.positions[0], t.next, 0)
	t.next = nil

	// The main line gets the first numbers, and each position a higher one than its parent.
	id := 0
	for p := &t.positions[0]; p != nil; p = p.child {
		p.id = id
		id++
	}
	for i := range t.positions {
		if p := &t.positions[i]; p.depth > 0 {
			p.id = id
			id++
		}
	}
}

// addLine adds the positions after the moves, each with the variations of the move.
func (t *gameTree) addLine(p *position, moves *chess.Move, depth int) {
	for m := moves; m != nil; m = m.Next {
		var before chess.Board
		if len(m.Variations) > 0 {
			before = t.board
		}
		next := t.advance(p, m)
		if len(m.Variations) > 0 {
			after := t.board
			for _, v := range m.Variations {
				t.board = before
				t.addLine(p, v.Moves, depth+1)
			}
			t.board = after
		}
		if next == nil {
			return
		}
		next.depth = depth
		p = next
	}
}

// countMoves counts the moves of a line, with those of its variations if wanted.
func countMoves(moves *chess.Move, variations bool) int {
	count := 0
	for m := moves; m != nil; m = m.Next {
		count++
		if variations {
			for _, v := range m.Variations {
				count += countMoves(v.Moves, true)
			}
		}
	}
	return count
}

// contents converts the pieces of the chess package.
var contents = func() (table [64]piece) {
	for kind, value := range []chess.Piece{chess.Pawn, chess.Knight, chess.Bishop, chess.Rook, chess.Queen, chess.King} {
		table[chess.W(value)] = makePiece(white, kind+1)
		table[chess.B(value)] = makePiece(black, kind+1)
	}
	return table
}()

// boardChanges yields each square where t.board and p differ, with its new content.
func (t *gameTree) boardChanges(p *position) func(yield func(square, piece) bool) {
	return func(yield func(square, piece) bool) {
		for file := range chess.BoardSize {
			squares := (*[chess.BoardSize]chess.Piece)(t.board.Squares[file+chess.Hedge][chess.Hedge:])
			for rank, value := range squares {
				s := squareAt(file, rank)
				if content := contents[value&63]; content != p.board[s] && !yield(s, content) {
					return
				}
			}
		}
	}
}

// advance applies a move to t.board and adds the new position. It returns nil if the
// pieces on the board cannot make the move.
func (t *gameTree) advance(parent *position, source *chess.Move) *position {
	resolved := engine.ResolveMove(&t.board, source)
	last := move{kind: plainMove, from: noSquare, to: noSquare, rookFrom: noSquare, rookTo: noSquare, captured: noSquare}
	switch resolved.Class {
	case chess.NullMove:
		last.kind = nullMove
		last.from, _ = parent.kingOf(parent.turn)
		last.to = last.from
	case chess.KingsideCastle, chess.QueensideCastle:
		last = t.castlingMove(resolved.Class == chess.KingsideCastle)
	}
	if !engine.ApplyMove(&t.board, resolved) {
		return nil
	}

	t.positions = append(t.positions, *parent)
	p := &t.positions[len(t.positions)-1]
	p.parent, p.child, p.sibling = parent, nil, nil
	p.ply++
	p.source = source

	if last.kind == nullMove {
		// Only the side to move changes.
	} else if last.isCastling() {
		kingID, rookID := p.ids[last.from], p.ids[last.rookFrom]
		p.clear(last.from)
		p.clear(last.rookFrom)
		p.put(last.to, makePiece(parent.turn, king), kingID)
		p.put(last.rookTo, makePiece(parent.turn, rook), rookID)
		p.castled[parent.turn] = last.kind
	} else {
		p.movePieces(t.boardChanges(parent), &last)
	}
	p.last = last
	t.readState(p)

	link := &parent.child
	for *link != nil {
		link = &(*link).sibling
	}
	*link = p
	return p
}

// castlingMove returns the castling move of the side to move on t.board.
func (t *gameTree) castlingMove(kingside bool) move {
	kind, kingTo, rookTo := castleQueenside, chess.Col('c'), chess.Col('d')
	if kingside {
		kind, kingTo, rookTo = castleKingside, 'g', 'f'
	}
	rank, king, rook := engine.CastlingSquares(&t.board, kingside)
	at := func(col chess.Col) square { return squareAt(int(col)-chess.FirstCol, int(rank)-chess.FirstRank) }
	return move{kind: kind, from: at(king), to: at(kingTo), rookFrom: at(rook), rookTo: at(rookTo), captured: noSquare}
}

// movePieces makes the changes of a move that is not castling, and records the move.
func (p *position) movePieces(changes func(yield func(square, piece) bool), m *move) {
	mover := p.turn
	placed := empty
	for s, content := range changes {
		old := p.board[s]
		switch {
		case content != empty:
			m.to, placed = s, content
			if old != empty {
				m.captured = s
			}
		case old.color() == mover:
			m.from = s
		default:
			m.captured = s
			m.kind = enPassantMove
		}
	}
	if m.captured != noSquare {
		p.clear(m.captured)
	}
	if m.from == noSquare || m.to == noSquare {
		return
	}
	id, old := p.ids[m.from], p.board[m.from]
	p.clear(m.from)
	p.put(m.to, placed, id)
	if placed != old {
		m.promotion = placed
	}
}

// readState copies the parts of t.board that are not pieces.
func (t *gameTree) readState(p *position) {
	b := &t.board
	p.turn = black
	if b.ToMove == chess.White {
		p.turn = white
	}
	p.number = int(b.MoveNumber)
	p.clock = int(b.HalfmoveClock)
	p.enPassant = noSquare
	if b.EnPassant {
		p.enPassant = squareAt(int(b.EPCol)-chess.FirstCol, int(b.EPRank)-chess.FirstRank)
	}
	for c, files := range [2][2]chess.Col{{b.WKingCastle, b.WQueenCastle}, {b.BKingCastle, b.BQueenCastle}} {
		for side, file := range files {
			p.castling[c][side] = noSquare
			if file != 0 {
				p.castling[c][side] = squareAt(int(file)-chess.FirstCol, 7*c)
			}
		}
	}
}
