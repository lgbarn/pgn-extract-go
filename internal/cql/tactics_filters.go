package cql

import "slices"

// This file contains filters about tactics that official CQL does not have. The definitions
// follow https://www.chessprogramming.org and https://lichess.org/training/themes. Except
// for "matein", the filters look at one position and do not search for the best move.

func init() {
	for name, set := range map[string]func(*position) bitboard{
		"hanging":          (*position).hanging,
		"loose":            (*position).loose,
		"fork":             (*position).forks,
		"overloaded":       (*position).overloaded,
		"trapped":          (*position).trapped,
		"discoveredattack": (*position).discoveredAttacks,
	} {
		defineOwn(name, plain(name, setValue, setFilter(func(e *env) bitboard { return set(e.pos) })))
	}
	for name, match := range map[string]func(*position) bool{
		"doublecheck":     func(p *position) bool { return p.checkers(p.turn).count() > 1 },
		"discoveredcheck": (*position).isDiscoveredCheck,
		"backrankmate":    (*position).isBackRankMate,
		"smotheredmate":   (*position).isSmotheredMate,
	} {
		defineOwn(name, plain(name, noValue, conditionFilter(func(e *env) bool { return match(e.pos) })))
	}
	defineOwn("skewer", func(p *parser, _ token) *node { return p.linePieces("skewer", buildSkewer) })
	defineOwn("exchange", setFunction("exchange", numberValue, func(set func(*env) (bitboard, bool)) filter {
		return numberFilter(func(e *env) (int, bool) {
			b, _ := set(e)
			best, ok := 0, false
			for b &= e.pos.occupied(); b != 0; b &= b - 1 {
				best, ok = max(best, e.pos.exchange(b.first())), true
			}
			return best, ok
		})
	}))
	defineOwn("sacrifice", plain("sacrifice", numberValue, numberFilter(func(e *env) (int, bool) {
		loss := e.pos.sacrificed()
		return loss, loss > 0
	})))
	defineOwn("matein", func(p *parser, _ token) *node {
		limit := p.tok
		if limit.kind != numberToken || limit.number < 1 || limit.number > maxMateSearch {
			p.fail(limit, `"matein" needs a number of moves from 1 to %d`, maxMateSearch)
		}
		p.advance()
		n := p.newNode("matein", numberValue, func(_ *compiler, n *node) filter {
			limit := n.number
			return numberFilter(func(e *env) (int, bool) {
				moves := e.pos.mateIn(limit)
				return moves, moves > 0
			})
		})
		n.number = limit.number
		return n
	})
}

// pieces returns the pieces of a side without the pawns.
func (p *position) pieces(c color) bitboard { return p.colors[c] &^ p.sets[makePiece(c, pawn)] }

// attacksFrom returns the squares that the piece on s attacks.
func (p *position) attacksFrom(s square) bitboard { return attacksOf(p.board[s], s, p.occupied()) }

// attackedBy returns the squares that a side attacks.
func (p *position) attackedBy(c color) bitboard {
	var attacked bitboard
	for rest := p.colors[c]; rest != 0; rest &= rest - 1 {
		attacked |= p.attacksFrom(rest.first())
	}
	return attacked
}

// choose returns the squares of the set that the function accepts.
func (b bitboard) choose(accept func(square) bool) bitboard {
	var chosen bitboard
	for ; b != 0; b &= b - 1 {
		if s := b.first(); accept(s) {
			chosen |= s.set()
		}
	}
	return chosen
}

// exchange returns how much material the opponent wins with captures of the piece on s,
// and then on the same square. Both sides take with the piece of the lowest value that can
// legally do so, and a side stops when the next capture would lose material.
func (p *position) exchange(s square) int { return p.exchangeWithout(s, 0) }

// exchangeWithout does the same, but the pieces on the idle squares do not capture.
func (p *position) exchangeWithout(s square, idle bitboard) int {
	if first := p.capturer(s, p.board[s].color().other(), p.occupied()&^idle, p.occupied()); first != noSquare {
		return max(0, p.capture(first, s, idle))
	}
	return 0
}

// capture returns how much material the piece on first wins when it takes the piece on s.
// The value is negative if the opponent then wins more with captures on the same square.
func (p *position) capture(first, s square, idle bitboard) int {
	var gains [32]int
	captures := 0
	side, prize := p.board[first].color(), p.board[s].kind()
	occupied := p.occupied()
	for from := first; from != noSquare; from = p.capturer(s, side, occupied&^idle, occupied) {
		gains[captures] = pieceValues[prize]
		captures++
		prize = p.board[from].kind()
		occupied &^= from.set()
		side = side.other()
	}
	gain := 0
	for _, value := range slices.Backward(gains[1:captures]) {
		gain = max(0, value-gain)
	}
	return gains[0] - gain
}

// capturer returns the piece of the lowest value that a side can take with on s, or
// noSquare. The piece must be one of the able pieces.
func (p *position) capturer(s square, side color, able, occupied bitboard) square {
	if p.board[s].kind() == king {
		return noSquare
	}
	attackers := p.attackersOf(s, occupied) & able & p.colors[side]
	for kind := pawn; kind <= king && attackers != 0; kind++ {
		for rest := attackers & p.sets[makePiece(side, kind)]; rest != 0; rest &= rest - 1 {
			if from := rest.first(); p.canTake(from, s, occupied) {
				return from
			}
		}
	}
	return noSquare
}

// canTake reports whether the king of the piece on from is safe after this piece takes on s.
func (p *position) canTake(from, s square, occupied bitboard) bool {
	side := p.board[from].color()
	kingSquare, ok := p.kingOf(side)
	if !ok {
		return true
	}
	if from == kingSquare {
		kingSquare = s
	}
	occupied &^= from.set()
	return p.attackersOf(kingSquare, occupied)&occupied&p.colors[side.other()]&^s.set() == 0
}

// threatens reports whether the piece on from, which attacks the piece on to, gives check
// or could win material when it takes this piece.
func (p *position) threatens(from, to square) bool {
	return p.board[to].kind() == king || p.canTake(from, to, p.occupied()) && p.capture(from, to, 0) > 0
}

// hanging returns the pieces that the opponent can capture and win material.
func (p *position) hanging() bitboard {
	attacked := p.colors[white]&p.attackedBy(black) | p.colors[black]&p.attackedBy(white)
	return attacked.choose(func(s square) bool { return p.exchange(s) > 0 })
}

// loose returns the pieces that no other piece protects.
func (p *position) loose() bitboard {
	kings := p.sets[whiteKing] | p.sets[blackKing]
	return (p.colors[white]&^p.attackedBy(white) | p.colors[black]&^p.attackedBy(black)) &^ kings
}

// forks returns the pieces that threaten two or more pieces of the opponent. A pawn is not
// one of these pieces. A piece that the opponent can capture for free does not fork.
func (p *position) forks() bitboard {
	return p.occupied().choose(func(s square) bool {
		targets := p.attacksFrom(s) & p.pieces(p.board[s].color().other())
		if targets.count() < 2 {
			return false
		}
		threats := targets.choose(func(to square) bool { return p.threatens(s, to) })
		return threats.count() > 1 && p.exchange(s) == 0
	})
}

func buildSkewer(c *compiler, n *node) filter {
	parts := c.lineParts(n, anyPieceSet(anyPiece))
	return setFilter(func(e *env) bitboard { return e.pos.skewers(parts.sets(e))[n.number] })
}

// skewers finds each piece on through that a slider on from threatens, with a piece of the
// same or a lower value on to behind it, which the slider would threaten next. The result
// contains the attackers, the pieces in front, and the pieces behind.
func (p *position) skewers(parts [3]bitboard) (found [3]bitboard) {
	occupied := p.occupied()
	for from := parts[pinFrom] & p.find(sliders); from != 0; from &= from - 1 {
		s := from.first()
		enemies := p.pieces(p.board[s].color().other())
		directions := sliderDirections(p.board[s])
		for d := range numDirections {
			if !directions.has(d) || (rays[d][s]&enemies).count() < 2 {
				continue
			}
			front, ok := (slide(s, d, occupied) & parts[pinThrough] & enemies).single()
			if !ok {
				continue
			}
			behind, ok := (slide(front, d, occupied) & parts[pinTo] & enemies).single()
			if !ok || p.board[behind].kind() == king || p.board[front].kind() != king &&
				pieceValues[p.board[behind].kind()] > pieceValues[p.board[front].kind()] {
				continue
			}
			next := *p
			next.clear(front)
			if p.threatens(s, front) && next.threatens(s, behind) {
				found[pinFrom] |= s.set()
				found[pinThrough] |= front.set()
				found[pinTo] |= behind.set()
			}
		}
	}
	return found
}

// overloaded returns the pieces that protect two or more others which the opponent could
// win without this protection.
func (p *position) overloaded() bitboard {
	var found bitboard
	for _, c := range []color{white, black} {
		attacked := p.colors[c] & p.attackedBy(c.other())
		found |= p.colors[c].choose(func(s square) bool {
			guarded := p.attacksFrom(s) & attacked
			if guarded.count() < 2 {
				return false
			}
			duties := guarded.choose(func(to square) bool {
				return p.exchangeWithout(to, s.set()) > 0 && p.exchange(to) == 0
			})
			return duties.count() > 1
		})
	}
	return found
}

// trapped returns the knights, bishops, rooks and queens that the opponent can win, because
// they lose material where they are and on all squares where they can go. It does not matter
// whether the king is in check or whether the piece is pinned.
func (p *position) trapped() bitboard {
	kings := p.sets[whiteKing] | p.sets[blackKing]
	candidates := (p.pieces(white) | p.pieces(black)) &^ kings
	return candidates.choose(func(s square) bool { return p.exchange(s) > 0 && !p.canSave(s) })
}

// canSave reports whether the piece on s has a move that does not lose material.
func (p *position) canSave(s square) bool {
	content, id := p.board[s], p.ids[s]
	kings := p.sets[whiteKing] | p.sets[blackKing]
	for targets := p.attacksFrom(s) &^ (p.colors[content.color()] | kings); targets != 0; targets &= targets - 1 {
		to := targets.first()
		after := *p
		after.clear(s)
		after.clear(to)
		after.put(to, content, id)
		if after.exchange(to) <= pieceValues[p.board[to].kind()] {
			return true
		}
	}
	return false
}

// sacrificed returns the material that the last move offers: what the opponent wins with
// captures on the square of the piece that moved, without the value of what it captured.
func (p *position) sacrificed() int {
	m := &p.last
	if m.kind != plainMove && m.kind != enPassantMove {
		return 0
	}
	loss := p.exchange(m.to)
	if m.captured != noSquare {
		loss -= pieceValues[p.parent.board[m.captured].kind()]
	}
	if m.promotion != empty {
		loss -= pieceValues[m.promotion.kind()] - pieceValues[pawn]
	}
	return loss
}

// discoveredAttacks returns the pieces that threaten a piece of the opponent because the
// last move of another piece opened the line between them.
func (p *position) discoveredAttacks() bitboard {
	if p.last.kind == noMove || p.last.kind == nullMove {
		return 0
	}
	others := p.pieces(p.turn.other()) &^ p.last.moved()
	return others.choose(func(s square) bool {
		opened := p.attacksFrom(s) &^ p.parent.attacksFrom(s) & p.pieces(p.turn)
		return opened.choose(func(to square) bool { return p.threatens(s, to) }) != 0
	})
}

// moved returns the squares of the pieces that the move put on a new square.
func (m *move) moved() bitboard { return m.to.set() | m.rookTo.set() }

// isDiscoveredCheck reports whether a piece gives check that did not move.
func (p *position) isDiscoveredCheck() bool {
	return p.last.kind != noMove && p.last.kind != nullMove && p.checkers(p.turn)&^p.last.moved() != 0
}

// isBackRankMate reports whether a rook or a queen gives mate along the first rank of a
// king, whose own pieces stand on all squares in front of it.
func (p *position) isBackRankMate() bool {
	s, ok := p.kingOf(p.turn)
	home, front := rank1, rank1<<8
	if p.turn == black {
		home, front = rank8, rank8>>8
	}
	if !ok || !home.has(s) || kingMoves[s]&front&^p.colors[p.turn] != 0 {
		return false
	}
	return p.checkers(p.turn)&home != 0 && p.isMate()
}

// isSmotheredMate reports whether a knight gives mate to a king that has its own pieces on
// all squares beside it.
func (p *position) isSmotheredMate() bool {
	s, ok := p.kingOf(p.turn)
	if !ok || kingMoves[s]&^p.colors[p.turn] != 0 {
		return false
	}
	return p.checkers(p.turn)&(p.sets[whiteKnight]|p.sets[blackKnight]) != 0 && p.isMate()
}

// maxMateSearch limits "matein", because each move more takes about a hundred times longer.
const maxMateSearch = 5

// mateIn returns the lowest number of moves in which the side to move can force mate, or 0
// if it needs more than the limit.
func (p *position) mateIn(limit int) int {
	for moves := 1; moves <= limit; moves++ {
		if p.canMate(moves) {
			return moves
		}
	}
	return 0
}

// canMate reports whether the side to move can force mate in the given number of moves.
func (p *position) canMate(moves int) bool {
	checks := p.checkingMoves()
	var refutation move // the reply that saved the opponent the last time
	for m := range p.pseudolegalMoves {
		if moves == 1 && !checks.contain(p.board[m.from].kind(), &m) || !p.isLegal(&m) {
			continue
		}
		after := *p
		after.play(&m)
		if moves == 1 && after.isMate() || moves > 1 && after.losesTo(moves-1, &refutation) {
			return true
		}
	}
	return false
}

// losesTo reports whether the opponent can mate in the given number of moves after each
// move of the side to move, or has done so. It looks at the refutation first, and changes
// it if another move saves the side to move.
func (p *position) losesTo(moves int, refutation *move) bool {
	var list [128]move
	replies := list[:0]
	for m := range p.pseudolegalMoves {
		replies = append(replies, m)
	}
	if first := slices.Index(replies, *refutation); first > 0 {
		replies[0], replies[first] = replies[first], replies[0]
	}
	canMove := false
	for i := range replies {
		if !p.isLegal(&replies[i]) {
			continue
		}
		canMove = true
		after := *p
		after.play(&replies[i])
		if after.mateIn(moves) == 0 {
			*refutation = replies[i]
			return false
		}
	}
	return canMove || p.inCheck()
}

// checkingMoves describes the moves that can give check.
type checkingMoves struct {
	targets  [king + 1]bitboard // by kind of piece: the squares where it attacks the king
	blockers bitboard           // the pieces that can open a line to the king
}

func (p *position) checkingMoves() (checks checkingMoves) {
	target, ok := p.kingOf(p.turn.other())
	if !ok {
		return checkingMoves{}
	}
	occupied := p.occupied()
	checks.targets[pawn] = pawnAttacks[p.turn.other()][target]
	checks.targets[knight] = knightMoves[target]
	checks.targets[bishop] = bishopAttacks(target, occupied)
	checks.targets[rook] = rookAttacks(target, occupied)
	checks.targets[queen] = checks.targets[bishop] | checks.targets[rook]
	checks.blockers = checks.targets[queen] & p.colors[p.turn]
	return checks
}

// contain reports whether the move of a kind of piece can give check. It can be wrong if
// the result is true.
func (checks *checkingMoves) contain(kind int, m *move) bool {
	return checks.targets[kind].has(m.to) || checks.blockers.has(m.from) || m.kind != plainMove || m.promotion != empty
}
