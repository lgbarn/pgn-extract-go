package cql

import "strings"

// This file contains filters about the pieces on the board and about the course of the
// game that official CQL does not have.

func init() {
	for name, set := range map[string]func(*position) bitboard{
		"backwardpawns": (*position).backwardPawns,
		"hangingpawns":  (*position).hangingPawns,
		"openfiles":     func(p *position) bitboard { return ^(p.pawnFiles(white) | p.pawnFiles(black)) },
		"outposts":      (*position).outposts,
		"bishoppair":    (*position).bishopPairs,
	} {
		defineOwn(name, plain(name, setValue, setFilter(func(e *env) bitboard { return set(e.pos) })))
	}
	for name, match := range map[string]func(*position) bool{
		"oppositebishops":  (*position).hasOppositeBishops,
		"oppositecastling": (*position).hasOppositeCastling,
		"symmetrical":      (*position).isSymmetrical,
	} {
		defineOwn(name, plain(name, noValue, conditionFilter(func(e *env) bool { return match(e.pos) })))
	}
	for name, number := range map[string]func(*position) int{
		"repetition":    (*position).occurrences,
		"halfmoveclock": func(p *position) int { return p.clock },
	} {
		defineOwn(name, plain(name, numberValue, numberFilter(func(e *env) (int, bool) { return number(e.pos), true })))
	}
	defineOwn("halfopenfiles", func(p *parser, _ token) *node {
		return p.ofSide("halfopenfiles", setValue, func(c color) filter {
			return setFilter(func(e *env) bitboard { return e.pos.pawnFiles(c.other()) &^ e.pos.pawnFiles(c) })
		})
	})
	defineOwn("pawnislands", func(p *parser, _ token) *node {
		return p.ofSide("pawnislands", numberValue, func(c color) filter {
			return numberFilter(func(e *env) (int, bool) {
				files := e.pos.pawnFiles(c) & rank1
				return (files &^ files.step(right)).count(), true
			})
		})
	})
	defineOwn("mobility", setFunction("mobility", numberValue, func(set func(*env) (bitboard, bool)) filter {
		return numberFilter(func(e *env) (int, bool) {
			b, _ := set(e)
			return e.pos.mobility(b), true
		})
	}))
	defineOwn("signature", func(p *parser, _ token) *node {
		n := p.newNode("signature", textValue, func(_ *compiler, n *node) filter {
			first := n.side.color()
			return textFilter(func(e *env) (string, bool) { return e.pos.signature(first), true })
		})
		n.side = whiteSide
		return n
	})
	defineOwn("castled", func(p *parser, _ token) *node {
		n := p.newNode("castled", setValue, func(_ *compiler, n *node) filter {
			wanted := moveKind(n.number) //nolint:gosec // G115: the number is a moveKind
			return setFilter(func(e *env) bitboard { return e.pos.castledKings(wanted) })
		})
		if p.acceptName("o-o") {
			n.number = int(castleKingside)
		} else if p.acceptName("o-o-o") {
			n.number = int(castleQueenside)
		}
		return n
	})
}

// ofSide parses "white" or "black" after the name of a filter.
func (p *parser) ofSide(name string, kind valueKind, build func(c color) filter) *node {
	s := p.optionalSide(nameToken)
	if s == noSide {
		p.unexpected(`"white" or "black"`)
	}
	n := p.newNode(name, kind, func(_ *compiler, n *node) filter { return build(n.side.color()) })
	n.side = s
	return n
}

// backwardPawns returns the pawns that have fallen behind the pawns beside them, and that
// an enemy pawn stops, because it attacks the square in front of them.
func (p *position) backwardPawns() bitboard {
	return p.choosePawns(func(c color, s square, own, enemies bitboard) bool {
		neighbors := pawnMasks.adjacent[s] & own
		forward := up
		if c == black {
			forward = down
		}
		next := s.set().step(forward)
		if neighbors == 0 || neighbors&^pawnMasks.ahead[c][s] != 0 || next == 0 {
			return false
		}
		return pawnAttacks[c][next.first()]&enemies != 0
	})
}

// hangingPawns returns each two pawns that stand side by side on half-open files, without
// other pawns of the same side on their files and on the files beside them.
func (p *position) hangingPawns() bitboard {
	return p.choosePawns(func(_ color, s square, own, enemies bitboard) bool {
		partner, ok := (own & (pawnMasks.adjacent[s] | pawnMasks.files[s])).single()
		if !ok || partner.rank() != s.rank() {
			return false
		}
		files := pawnMasks.files[s] | pawnMasks.files[partner]
		around := files | pawnMasks.adjacent[s] | pawnMasks.adjacent[partner]
		return own&around == partner.set() && enemies&files == 0
	})
}

// pawnFiles returns the complete files on which a side has a pawn.
func (p *position) pawnFiles(c color) bitboard {
	files := p.sets[makePiece(c, pawn)]
	files |= files >> 8
	files |= files >> 16
	files |= files >> 32
	return files & rank1 * fileA
}

// outposts returns the pieces, except pawns and kings, that stand on an outpost: a square
// from the fourth to the seventh rank of their side that an own pawn protects, and that no
// enemy pawn can attack now or later.
func (p *position) outposts() bitboard {
	var found bitboard
	for _, c := range []color{white, black} {
		ranks := rank1<<24 | rank1<<32 | rank1<<40 | rank1<<48
		if c == black {
			ranks = rank1<<8 | rank1<<16 | rank1<<24 | rank1<<32
		}
		own, enemies := p.sets[makePiece(c, pawn)], p.sets[makePiece(c.other(), pawn)]
		for rest := p.pieces(c) & ranks &^ p.sets[makePiece(c, king)]; rest != 0; rest &= rest - 1 {
			s := rest.first()
			if pawnAttacks[c.other()][s]&own != 0 && pawnMasks.ahead[c][s]&pawnMasks.adjacent[s]&enemies == 0 {
				found |= s.set()
			}
		}
	}
	return found
}

// bishopPairs returns the bishops of each side that has a bishop on both colors of squares.
func (p *position) bishopPairs() bitboard {
	var found bitboard
	for _, c := range []color{white, black} {
		if bishops := p.sets[makePiece(c, bishop)]; bishops&lightSquares != 0 && bishops&^lightSquares != 0 {
			found |= bishops
		}
	}
	return found
}

// hasOppositeBishops reports whether each side has one bishop, and only one of the two
// stands on a light square.
func (p *position) hasOppositeBishops() bool {
	whites, blacks := p.sets[whiteBishop], p.sets[blackBishop]
	return whites.count() == 1 && blacks.count() == 1 && ((whites|blacks)&lightSquares).count() == 1
}

func (p *position) hasOppositeCastling() bool {
	return p.castled[white] != noMove && p.castled[black] != noMove && p.castled[white] != p.castled[black]
}

// castledKings returns the kings that castled before, or only those with the wanted kind of
// castling if it is not noMove.
func (p *position) castledKings(wanted moveKind) bitboard {
	var kings bitboard
	for c, kind := range p.castled {
		if kind != noMove && (wanted == noMove || kind == wanted) {
			kings |= p.sets[makePiece(color(c), king)] //nolint:gosec // G115: the index is 0 or 1
		}
	}
	return kings
}

// isSymmetrical reports whether both sides have the same pieces on the squares opposite
// each other, such as e4 and e5.
func (p *position) isSymmetrical() bool {
	for s := range square(32) {
		if 1<<p.board[s] != (pieceSet(1) << p.board[s^56]).swapColors() {
			return false
		}
	}
	return true
}

// occurrences returns how often the position has occurred in the game until now. In equal
// positions the same moves are possible, as article 9.2 of the FIDE Laws of Chess says.
func (p *position) occurrences() int {
	count := 1
	for q := p; q.parent != nil && q.isReversible(); {
		q = q.parent
		if q.board == p.board && q.turn == p.turn && q.castling == p.castling && !q.canTakeEnPassant() {
			count++
		}
	}
	return count
}

// isReversible reports whether later moves can bring back the position before the last move.
func (p *position) isReversible() bool {
	m := &p.last
	return m.kind == nullMove || m.kind == plainMove && m.captured == noSquare && p.parent.board[m.from].kind() != pawn
}

func (p *position) canTakeEnPassant() bool {
	if p.enPassant == noSquare || pawnAttacks[p.turn.other()][p.enPassant]&p.sets[makePiece(p.turn, pawn)] == 0 {
		return false
	}
	for m := range p.legalMoves {
		if m.kind == enPassantMove {
			return true
		}
	}
	return false
}

// mobility returns the number of squares where the pieces can go, each one alone. It does
// not matter which side is to move, or whether a king is in check.
func (p *position) mobility(pieces bitboard) int {
	count := 0
	occupied := p.occupied()
	for rest := pieces & occupied; rest != 0; rest &= rest - 1 {
		s := rest.first()
		content := p.board[s]
		c := content.color()
		targets := attacksOf(content, s, occupied) &^ p.colors[c]
		if content.kind() == pawn {
			forward, start := up, rank1<<8
			if c == black {
				forward, start = down, rank8>>8
			}
			targets &= p.colors[c.other()]
			if c == p.turn {
				targets |= pawnAttacks[c][s] & p.enPassant.set()
			}
			step := s.set().step(forward) &^ occupied
			targets |= step
			if start.has(s) {
				targets |= step.step(forward) &^ occupied
			}
		}
		count += targets.count()
	}
	return count
}

// signature returns the pieces of both sides, such as KRPvKR.
func (p *position) signature(first color) string {
	var sb strings.Builder
	for i, c := range []color{first, first.other()} {
		if i > 0 {
			sb.WriteByte('v')
		}
		for kind := king; kind >= pawn; kind-- {
			for range p.sets[makePiece(c, kind)].count() {
				sb.WriteByte(makePiece(white, kind).letter())
			}
		}
	}
	return sb.String()
}
