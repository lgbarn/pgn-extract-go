package cql

// promotions lists the kinds of pieces that a pawn can become.
var promotions = [4]int{queen, rook, bishop, knight}

// pseudolegalMoves yields the moves of the side to move. A move can leave the king in check.
func (p *position) pseudolegalMoves(yield func(move) bool) {
	_ = p.pawnMoves(yield) && p.pieceMoves(yield) && p.castlingMoves(yield)
}

// legalMoves yields the legal moves of the side to move.
func (p *position) legalMoves(yield func(move) bool) {
	p.pseudolegalMoves(func(m move) bool {
		return !p.isLegal(&m) || yield(m)
	})
}

func (p *position) hasLegalMove() bool {
	for range p.legalMoves {
		return true
	}
	return false
}

func (p *position) pieceMoves(yield func(move) bool) bool {
	us, them := p.colors[p.turn], p.colors[p.turn.other()]
	for pieces := us &^ p.sets[makePiece(p.turn, pawn)]; pieces != 0; pieces &= pieces - 1 {
		from := pieces.first()
		for targets := attacksOf(p.board[from], from, us|them) &^ us; targets != 0; targets &= targets - 1 {
			m := move{kind: plainMove, from: from, to: targets.first(), rookFrom: noSquare, rookTo: noSquare, captured: noSquare}
			if them.has(m.to) {
				m.captured = m.to
			}
			if !yield(m) {
				return false
			}
		}
	}
	return true
}

func (p *position) pawnMoves(yield func(move) bool) bool {
	forward, startRank, lastRank := up, rank1<<8, rank8
	if p.turn == black {
		forward, startRank, lastRank = down, rank8>>8, rank1
	}
	free, them := p.sets[empty], p.colors[p.turn.other()]

	for pawns := p.sets[makePiece(p.turn, pawn)]; pawns != 0; pawns &= pawns - 1 {
		from := pawns.first()
		targets := from.set().step(forward) & free
		if startRank.has(from) {
			targets |= targets.step(forward) & free
		}
		targets |= pawnAttacks[p.turn][from] & (them | p.enPassant.set())

		for ; targets != 0; targets &= targets - 1 {
			m := move{kind: plainMove, from: from, to: targets.first(), rookFrom: noSquare, rookTo: noSquare, captured: noSquare}
			switch {
			case them.has(m.to):
				m.captured = m.to
			case m.to.file() != from.file():
				m.kind = enPassantMove
				m.captured = squareAt(m.to.file(), from.rank())
			}
			if !lastRank.has(m.to) {
				if !yield(m) {
					return false
				}
				continue
			}
			for _, kind := range promotions {
				m.promotion = makePiece(p.turn, kind)
				if !yield(m) {
					return false
				}
			}
		}
	}
	return true
}

// castlingMoves yields the castling moves whose squares are free. The attacked squares
// matter only for isLegal.
func (p *position) castlingMoves(yield func(move) bool) bool {
	kingFrom, ok := p.kingOf(p.turn)
	if !ok {
		return true
	}
	rank := 7 * int(p.turn)
	for side, m := range [2]move{
		{kind: castleKingside, to: squareAt(6, rank), rookTo: squareAt(5, rank)},
		{kind: castleQueenside, to: squareAt(2, rank), rookTo: squareAt(3, rank)},
	} {
		m.from, m.rookFrom, m.captured = kingFrom, p.castling[p.turn][side], noSquare
		if m.rookFrom == noSquare || p.board[m.rookFrom] != makePiece(p.turn, rook) || kingFrom.rank() != rank {
			continue
		}
		others := p.occupied() &^ (m.from.set() | m.rookFrom.set())
		if others&(path(m.from, m.to)|path(m.rookFrom, m.rookTo)) == 0 && !yield(m) {
			return false
		}
	}
	return true
}

// path returns both squares and all squares between them.
func path(from, to square) bitboard { return from.set() | between[from][to] | to.set() }

// isLegal reports whether a pseudolegal move leaves the king safe. All moves of a side
// without a king are legal.
func (p *position) isLegal(m *move) bool {
	us := p.turn
	kingSquare, ok := p.kingOf(us)
	if !ok {
		return true
	}
	enemies := p.colors[us.other()]
	occupied := p.occupied()

	if m.isCastling() {
		for crossed := path(m.from, m.to); crossed != 0; crossed &= crossed - 1 {
			if p.attackersOf(crossed.first(), occupied)&enemies != 0 {
				return false
			}
		}
		// In Chess960 the rook can uncover an attack on the king when it moves.
		occupied = occupied&^(m.from.set()|m.rookFrom.set()) | m.to.set() | m.rookTo.set()
		return p.attackersOf(m.to, occupied)&enemies == 0
	}

	enemies &^= m.captured.set()
	occupied = occupied&^(m.from.set()|m.captured.set()) | m.to.set()
	if m.from == kingSquare {
		kingSquare = m.to
	}
	return p.attackersOf(kingSquare, occupied)&enemies == 0
}

// play makes a move of the side to move. The move does not have to be legal.
func (p *position) play(m *move) {
	us := p.turn
	p.last = *m
	p.turn = us.other()
	p.enPassant = noSquare
	p.ply++
	p.number += int(us)
	if m.kind == nullMove {
		return
	}

	p.clock++
	content, id := p.board[m.from], p.ids[m.from]
	if m.isCastling() {
		rookID := p.ids[m.rookFrom]
		p.clear(m.from)
		p.clear(m.rookFrom)
		p.clear(m.to) // a game with errors can castle although a piece is in the way
		p.clear(m.rookTo)
		p.put(m.to, content, id)
		p.put(m.rookTo, makePiece(us, rook), rookID)
		p.castling[us] = [2]square{noSquare, noSquare}
		p.castled[us] = m.kind
		return
	}

	if m.captured != noSquare {
		p.clear(m.captured)
		p.clock = 0
	}
	p.clear(m.from)
	if m.promotion != empty {
		p.put(m.to, m.promotion, id)
	} else {
		p.put(m.to, content, id)
	}
	switch content.kind() {
	case pawn:
		p.clock = 0
		if distance := m.to - m.from; distance == 16 || distance == -16 {
			p.enPassant = m.from + distance/2
		}
	case king:
		p.castling[us] = [2]square{noSquare, noSquare}
	}
	for c := range p.castling {
		for side, s := range p.castling[c] {
			if s == m.from || s == m.to {
				p.castling[c][side] = noSquare
			}
		}
	}
}
