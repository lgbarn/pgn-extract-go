package cql

import "math/bits"

// square is a square of the board: a1 is 0, b1 is 1 and h8 is 63.
type square int8

// noSquare stands for a square that does not exist, such as that of a captured piece.
const noSquare square = -1

func squareAt(file, rank int) square { return square(rank*8 + file) } // #nosec G115 -- both are from 0 to 7

func (s square) file() int { return int(s) & 7 }

func (s square) rank() int { return int(s) >> 3 }

// set returns the set that contains only s. The set of noSquare is empty.
func (s square) set() bitboard {
	if s < 0 {
		return 0
	}
	return 1 << uint(s)
}

func (s square) String() string {
	return string("abcdefgh"[s.file()]) + string("12345678"[s.rank()])
}

// bitboard is a set of squares. The bit with the number of a square stands for it.
type bitboard uint64

const (
	noSquares  bitboard = 0
	allSquares          = ^noSquares

	fileA bitboard = 0x0101010101010101
	fileH          = fileA << 7
	rank1 bitboard = 0xff
	rank8          = rank1 << 56

	// lightSquares contains b1 and h1, but not a1.
	lightSquares bitboard = 0x55aa55aa55aa55aa
)

func (b bitboard) count() int { return bits.OnesCount64(uint64(b)) }

func (b bitboard) has(s square) bool { return b&s.set() != 0 }

// first returns the square with the lowest number. The set must not be empty.
func (b bitboard) first() square { return square(bits.TrailingZeros64(uint64(b)) & 63) }

// last returns the square with the highest number. The set must not be empty.
func (b bitboard) last() square { return square((63 - bits.LeadingZeros64(uint64(b))) & 63) }

// single returns the only square of the set, or false if it has none or more than one.
func (b bitboard) single() (square, bool) {
	if b == 0 || b&(b-1) != 0 {
		return noSquare, false
	}
	return b.first(), true
}

// direction is one of the eight directions of a queen. The order is counterclockwise,
// so a rotation of the board adds a number to the direction.
type direction int8

const (
	right direction = iota
	northeast
	up
	northwest
	left
	southwest
	down
	southeast
	numDirections
)

// directionSet has one bit for each direction.
type directionSet uint8

const (
	orthogonalDirections directionSet = 1<<right | 1<<up | 1<<left | 1<<down
	diagonalDirections   directionSet = ^orthogonalDirections
	allDirections                     = orthogonalDirections | diagonalDirections
)

func (ds directionSet) has(d direction) bool { return ds>>d&1 != 0 }

func (d direction) opposite() direction { return (d + 4) % numDirections }

// step moves each square of the set by one square in the direction. A square that leaves
// the board drops out.
func (b bitboard) step(d direction) bitboard {
	switch d {
	case right:
		return b &^ fileH << 1
	case northeast:
		return b &^ fileH << 9
	case up:
		return b << 8
	case northwest:
		return b &^ fileA << 7
	case left:
		return b &^ fileA >> 1
	case southwest:
		return b &^ fileA >> 9
	case down:
		return b >> 8
	default:
		return b &^ fileH >> 7
	}
}

// Attack tables, by square.
var (
	rays        [numDirections][64]bitboard
	knightMoves [64]bitboard
	kingMoves   [64]bitboard
	pawnAttacks [2][64]bitboard  // by color
	between     [64][64]bitboard // the squares between two squares on one line
)

func init() {
	for i := range 64 {
		s := square(i)
		b := s.set()
		for d := range numDirections {
			for next := b.step(d); next != 0; next = next.step(d) {
				between[s][next.first()] = rays[d][s]
				rays[d][s] |= next
			}
			kingMoves[s] |= b.step(d)
		}
		for _, d := range []direction{up, down} {
			knightMoves[s] |= b.step(d).step(d+1) | b.step(d).step(d-1)
		}
		for _, d := range []direction{right, left} {
			knightMoves[s] |= b.step(d).step(d+1) | b.step(d).step((d+7)%numDirections)
		}
		pawnAttacks[white][s] = b.step(northwest) | b.step(northeast)
		pawnAttacks[black][s] = b.step(southwest) | b.step(southeast)
	}
}

// slide returns the squares that a slider on s attacks in one direction. The first
// occupied square is the last one of them.
func slide(s square, d direction, occupied bitboard) bitboard {
	ray := rays[d][s]
	blockers := ray & occupied
	switch {
	case blockers == 0:
		return ray
	case d < left:
		return ray &^ rays[d][blockers.first()]
	default:
		return ray &^ rays[d][blockers.last()]
	}
}

func rookAttacks(s square, occupied bitboard) bitboard {
	return slide(s, right, occupied) | slide(s, up, occupied) | slide(s, left, occupied) | slide(s, down, occupied)
}

func bishopAttacks(s square, occupied bitboard) bitboard {
	return slide(s, northeast, occupied) | slide(s, northwest, occupied) | slide(s, southwest, occupied) | slide(s, southeast, occupied)
}
