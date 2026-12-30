package cql

import "github.com/lgbarn/pgn-extract-go/internal/chess"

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

func makePiece(c color, kind int) piece {
	return piece(int(c)*king + kind) // #nosec G115 -- the result is less than numPieces
}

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
	sliders     pieceSet = (1<<whiteBishop | 1<<whiteRook | 1<<whiteQueen) * (1 + 1<<king)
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

// gameMove returns the last move that led to p, or nil. For a position after a possible
// move, which is not in the game, it returns the last move of the game before it.
func (p *position) gameMove() *chess.Move {
	for p.source == nil && p.parent != nil {
		p = p.parent
	}
	return p.source
}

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
