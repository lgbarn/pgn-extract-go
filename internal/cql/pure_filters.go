package cql

func init() {
	for name, pure := range map[string]func(*position) bitboard{"mate": (*position).pureMate, "stalemate": (*position).pureStalemate} {
		defineSet("pure"+name, func(e *env) bitboard { return pure(e.pos) })
		defineSet("model"+name, func(e *env) bitboard { return e.pos.withAll(pure(e.pos), true) })
		defineSet("ideal"+name, func(e *env) bitboard { return e.pos.withAll(pure(e.pos), false) })
	}
}

// withAll returns the pieces that take part in a mate or a stalemate if all pieces do. If
// only the pieces of the winning side count, its king and its pawns do not have to.
func (p *position) withAll(participants bitboard, onlyWinner bool) bitboard {
	wanted := p.occupied()
	if onlyWinner {
		winner := p.turn.other()
		wanted = p.colors[winner] &^ (p.sets[makePiece(winner, king)] | p.sets[makePiece(winner, pawn)])
	}
	if wanted&^participants != 0 {
		return 0
	}
	return participants
}

// pureMate returns the pieces that take part in a pure mate. In a pure mate, no piece
// attacks a square beside the king without need. The set is empty for other positions.
func (p *position) pureMate() bitboard {
	if !p.isMate() {
		return 0
	}
	us, them := p.turn, p.turn.other()
	kingSquare, _ := p.kingOf(us)
	checkers := p.checkers(us)
	checker, oneChecker := checkers.single()

	// The squares where another piece could stop the only check, and the pieces that could
	// go there if they were not pinned. A double check has none.
	var defenses, defenders bitboard
	if oneChecker {
		defenses = checkers | between[checker][kingSquare]
		for m := range p.pseudolegalMoves {
			if m.stops(checker, kingSquare) {
				defenders |= m.from.set()
			}
		}
	} else {
		for rest := checkers; rest != 0; rest &= rest - 1 {
			if !p.canStop(rest.first(), checkers, kingSquare) {
				return 0
			}
		}
	}

	participants := checkers | kingSquare.set() | kingMoves[kingSquare]&p.colors[us]
	pinnedDefenders := defenders & p.pins(p.colors[them], p.colors[us], kingSquare.set())[pinThrough]
	behindKing := p.occupied() &^ kingSquare.set()
	for field := kingMoves[kingSquare]; field != 0; field &= field - 1 {
		s := field.first()
		guards := p.attackersOf(s, behindKing) & p.colors[them]
		least, most := 1, 1
		if p.colors[us].has(s) {
			least = 0
			if !pinnedDefenders.has(s) {
				most = 0
			}
		}
		if count := guards.count(); count < least || count > most {
			return 0
		}
		participants |= guards
	}

	participants |= p.pins(p.colors[them], defenders, kingSquare.set())[pinFrom]
	return participants | p.onlyBlockers(us, p.sets[makePiece(them, king)]|defenses)
}

// stops reports whether the move ends the attack of one piece on the king.
func (m *move) stops(checker, kingSquare square) bool {
	return m.from != kingSquare && (m.captured == checker || between[checker][kingSquare].has(m.to))
}

// canStop reports whether a move could end one check of a double check, if there were no
// other checks.
func (p *position) canStop(checker square, checkers bitboard, kingSquare square) bool {
	enemies := p.colors[p.turn.other()]
	for m := range p.pseudolegalMoves {
		if !m.stops(checker, kingSquare) {
			continue
		}
		occupied := p.occupied()&^(m.from.set()|m.captured.set()) | m.to.set()
		if p.attackersOf(kingSquare, occupied)&enemies&^checkers == 0 {
			return true
		}
	}
	return false
}

// onlyBlockers returns the pieces of both sides that prevent a move of a piece of c to a
// target, each as the only piece on the way.
func (p *position) onlyBlockers(c color, targets bitboard) bitboard {
	occupied := p.occupied()
	var blockers bitboard
	for pieces := p.colors[c]; pieces != 0; pieces &= pieces - 1 {
		s := pieces.first()
		reached := bitboard(0)
		if p.board[s].kind() == pawn {
			reached = pawnAdvance(c, s) &^ occupied
		}
		for d := range numDirections {
			if sliderDirections(p.board[s]).has(d) {
				reached |= rays[d][s]
			}
		}
		for reached &= targets; reached != 0; reached &= reached - 1 {
			if blocker, ok := (between[s][reached.first()] & occupied).single(); ok {
				blockers |= blocker.set()
			}
		}
	}
	return blockers
}

// pawnAdvance returns the square two squares in front of a pawn that has not moved.
func pawnAdvance(c color, s square) bitboard {
	if c == white {
		return s.set() & (rank1 << 8) << 16
	}
	return s.set() & (rank8 >> 8) >> 16
}

// pureStalemate returns the pieces that take part in a pure stalemate, which has the same
// rule as a pure mate. All pieces of the side without a move take part.
func (p *position) pureStalemate() bitboard {
	if !p.isStalemate() {
		return 0
	}
	us, them := p.turn, p.turn.other()
	kingSquare, ok := p.kingOf(us)
	if !ok {
		return 0
	}
	pins := p.pins(p.colors[them], p.colors[us], kingSquare.set())
	participants := p.colors[us] | pins[pinFrom]
	participants |= p.pins(p.colors[us], p.colors[them], p.sets[makePiece(them, king)])[pinThrough]
	for field := kingMoves[kingSquare]; field != 0; field &= field - 1 {
		s := field.first()
		attackers := p.attackersOf(s, p.occupied()) & p.colors[them]
		wanted := 1
		if p.colors[us].has(s) && !pins[pinThrough].has(s) {
			wanted = 0
		}
		if attackers.count() != wanted {
			return 0
		}
		participants |= attackers
	}
	return participants
}
