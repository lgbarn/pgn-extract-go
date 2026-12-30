package cql

import (
	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
)

// gameTree holds the positions of a game.
type gameTree struct {
	game      *chess.Game
	positions []position  // in the order of the game text; their addresses do not change
	size      int         // the numbers from here on do not belong to a position of the game
	next      *chess.Move // the main line move that is not in positions yet
}

// startPosition is the first position of a game without a FEN tag.
var startPosition = newPosition(engine.NewInitialBoard())

// load starts with the first position of a game. extend or loadAll add the others.
func (t *gameTree) load(game *chess.Game, variations bool) {
	t.game = game
	t.next = game.Moves
	if t.size = 1 + countMoves(game.Moves, variations); t.size > cap(t.positions) {
		t.positions = make([]position, 0, t.size+t.size/2)
	}
	t.positions = t.positions[:1]
	t.positions[0] = startPosition
	if game.HasTag("FEN") {
		t.positions[0] = newPosition(engine.NewBoardForGame(game))
	}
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
	for p := &t.positions[0]; p != nil && p.depth == 0; p = p.child {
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
		next := t.advance(p, m)
		for _, v := range m.Variations {
			t.addLine(p, v.Moves, depth+1)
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

// advance adds the position after a move of the game. It returns nil if the pieces on the
// board cannot make the move.
func (t *gameTree) advance(parent *position, source *chess.Move) *position {
	m, ok := parent.read(source)
	if !ok {
		return nil
	}
	t.positions = append(t.positions, *parent)
	p := &t.positions[len(t.positions)-1]
	p.parent, p.child, p.sibling = parent, nil, nil
	p.source = source
	p.play(&m)

	link := &parent.child
	for *link != nil {
		link = &(*link).sibling
	}
	*link = p
	return p
}
