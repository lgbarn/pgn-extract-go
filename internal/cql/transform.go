package cql

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// transform is a change of the board. It mirrors the ranks if wanted, then turns the
// board counterclockwise, and then moves it.
type transform struct {
	mirrored bool
	turns    direction // in steps of 45 degrees
	files    int       // the number of files to the right
	ranks    int       // the number of ranks up
	swapped  bool      // the colors are exchanged
	loose    bool      // only directions turn, so squares have no new place
}

// The transforms of each filter, starting with the one that changes nothing.
var transformFilters = map[string]func() []transform{
	"flip": func() []transform {
		return append(rotations(false, 2), rotations(true, 2)...)
	},
	"fliphorizontal": func() []transform { return []transform{{}, {mirrored: true}} },
	"flipvertical":   func() []transform { return []transform{{}, {mirrored: true, turns: 4}} },
	"flipcolor":      func() []transform { return []transform{{}, {mirrored: true, swapped: true}} },
	"reversecolor":   func() []transform { return []transform{{mirrored: true, swapped: true}} },
	"rotate90":       func() []transform { return rotations(false, 2) },
	"rotate45": func() []transform {
		list := rotations(false, 1)
		for i := range list {
			list[i].loose = list[i].turns != 0
		}
		return list
	},
	"shift":           func() []transform { return shifts(7, 7) },
	"shifthorizontal": func() []transform { return shifts(7, 0) },
	"shiftvertical":   func() []transform { return shifts(0, 7) },
}

func init() {
	for name := range transformFilters {
		define(name, parseTransform)
	}
	define("notransform", func(p *parser, _ token) *node {
		arg := p.filter(lowest)
		return p.newNode("notransform", arg.kind, func(c *compiler, n *node) filter { return c.compile(n.args[0]) }, arg)
	})
	define("currenttransform", func(p *parser, _ token) *node {
		return p.newNode("currenttransform", textValue, func(_ *compiler, n *node) filter {
			text := "<" + n.text + ">"
			return textFilter(func(*env) (string, bool) { return text, true })
		})
	})
}

// parseTransform parses "flip F" or "flip count F", and the other transforms.
func parseTransform(p *parser, tok token) *node {
	versions := transformFilters[tok.text]()
	counts := p.acceptName("count")
	arg := p.filter(lowest)
	if len(arg.transforms) > 0 && !arg.option {
		// One transform can do the work of two, and it needs each version only once.
		versions = combine(versions, arg.transforms)
		arg = arg.args[0]
	}
	kind := arg.kind
	switch {
	case counts:
		kind = numberValue
	case kind == textValue || kind == positionValue:
		kind = noValue
	}
	n := p.newNode("transform", kind, buildTransform, arg)
	n.transforms, n.option = versions, counts
	if n.versions *= len(versions); n.versions > maxVersions {
		p.fail(tok, "the nested transforms need more than %d versions of a filter", maxVersions)
	}
	return n
}

// combine returns all transforms that apply one of inner, and then one of outer.
func combine(outer, inner []transform) []transform {
	var result []transform
	seen := map[transform]bool{}
	for _, first := range inner {
		for _, second := range outer {
			if t := second.after(first); !seen[t] {
				seen[t] = true
				result = append(result, t)
			}
		}
	}
	return result
}

// buildTransform compiles the versions of the argument that the transforms give. The
// value is the union of the sets, the greatest number, or the count of the versions that match.
func buildTransform(c *compiler, n *node) filter {
	var versions []filter
	seen := map[string]bool{}
	for _, t := range n.transforms {
		version, ok := t.apply(n.args[0])
		if !ok {
			continue
		}
		if key := version.key(); !seen[key] {
			seen[key] = true
			versions = append(versions, c.compile(version))
		}
	}

	count := func(e *env) int {
		matched := 0
		for i := range versions {
			if versions[i].match(e) {
				matched++
			}
		}
		return matched
	}
	switch {
	case n.option:
		return numberFilter(func(e *env) (int, bool) { return count(e), true })
	case n.kind == setValue:
		return matchingSetFilter(func(e *env) (bitboard, bool) {
			var union bitboard
			matched := false
			for i := range versions {
				set, ok := versions[i].set(e)
				union |= set
				matched = matched || ok
			}
			return union, matched
		})
	case n.kind == numberValue:
		numbers := make([]func(*env) (int, bool), len(versions))
		for i := range versions {
			numbers[i] = versions[i].number
		}
		return numberFilter(extreme(numbers, func(a, b int) bool { return a > b }))
	case n.effects:
		return conditionFilter(func(e *env) bool { return count(e) > 0 })
	}
	return conditionFilter(anyMatch(versions))
}

func rotations(mirrored bool, step direction) []transform {
	list := make([]transform, 0, numDirections/step)
	for turns := direction(0); turns < numDirections; turns += step {
		list = append(list, transform{mirrored: mirrored, turns: turns})
	}
	return list
}

func shifts(files, ranks int) []transform {
	list := []transform{{}}
	for f := -files; f <= files; f++ {
		for r := -ranks; r <= ranks; r++ {
			if f != 0 || r != 0 {
				list = append(list, transform{files: f, ranks: r})
			}
		}
	}
	return list
}

// after returns the transform that has the effect of first, and then of t.
func (t transform) after(first transform) transform {
	files, ranks := t.turn(first.files, first.ranks)
	turns := t.turns + first.turns
	if t.mirrored {
		turns = t.turns - first.turns + numDirections
	}
	return transform{
		mirrored: t.mirrored != first.mirrored,
		turns:    turns % numDirections,
		files:    files + t.files,
		ranks:    ranks + t.ranks,
		swapped:  t.swapped != first.swapped,
		loose:    t.loose || first.loose,
	}
}

// turn mirrors and turns a distance on the board. A turn by half a right angle has no
// meaning for squares, so it counts as the next smaller turn.
func (t transform) turn(files, ranks int) (int, int) {
	if t.mirrored {
		ranks = -ranks
	}
	for range t.turns / 2 {
		files, ranks = -ranks, files
	}
	return files, ranks
}

func (t transform) direction(d direction) direction {
	if t.mirrored {
		return (t.turns - d + numDirections) % numDirections
	}
	return (t.turns + d) % numDirections
}

// square returns the new place of a square, which can be off the board.
func (t transform) square(file, rank int) (newFile, newRank int) {
	// The center of the board is between two squares, so count in half squares from there.
	x, y := t.turn(2*file-7, 2*rank-7)
	return (x+7)/2 + t.files, (y+7)/2 + t.ranks
}

// area moves an area as one unit. A complete file does not move up or down, and a
// complete rank does not move to a side. The result is false if no square is left.
func (t transform) area(a area) (area, bool) {
	whole := area{0xff, 0xff}
	if a == whole {
		return a, true
	}
	if t.loose {
		return area{}, false
	}
	still := transform{mirrored: t.mirrored, turns: t.turns}
	var turned area
	for i := range 8 {
		// The first file and the first rank of the area stand for the others.
		if a.files>>i&1 != 0 {
			file, rank := still.square(i, firstBit(a.ranks))
			turned.files |= 1 << file
			turned.ranks |= 1 << rank
		}
		if a.ranks>>i&1 != 0 {
			file, rank := still.square(firstBit(a.files), i)
			turned.files |= 1 << file
			turned.ranks |= 1 << rank
		}
	}
	if turned.files != whole.files {
		turned.files = shiftBits(turned.files, t.files)
	}
	if turned.ranks != whole.ranks {
		turned.ranks = shiftBits(turned.ranks, t.ranks)
	}
	return turned, turned.files != 0 && turned.ranks != 0
}

func firstBit(set uint8) int {
	for i := range 8 {
		if set>>i&1 != 0 {
			return i
		}
	}
	return 0
}

func shiftBits(set uint8, distance int) uint8 {
	if distance < 0 {
		return set >> -distance
	}
	return set << distance
}

// apply returns the transformed copy of a filter. It returns false if squares of the
// filter are no longer on the board.
func (t transform) apply(n *node) (*node, bool) {
	if n == nil || t == (transform{}) || n.name == "notransform" {
		return n, true
	}
	result := *n
	if len(n.transforms) > 0 {
		// The versions of an inner transform get the outer one after their own.
		result.transforms = make([]transform, len(n.transforms))
		for i, inner := range n.transforms {
			result.transforms[i] = t.after(inner)
		}
		return &result, true
	}
	if len(n.squares) > 0 {
		result.squares = nil
		for _, a := range n.squares {
			moved, ok := t.area(a)
			if t.loose && !ok {
				return nil, false
			}
			if !ok {
				continue
			}
			result.squares = append(result.squares, moved)
		}
		if len(result.squares) == 0 {
			return nil, false
		}
	}
	result.directions = 0
	for d := range numDirections {
		if n.directions.has(d) {
			result.directions |= 1 << t.direction(d)
		}
	}
	if t.swapped {
		result.pieces = n.pieces.swapColors()
		result.side = n.side.other()
	}
	if file, rank := t.square(0, 0); n.name == shadeName && (file+rank)%2 != 0 {
		result.light = !n.light
	}
	ok := true
	switch n.name {
	case "result":
		result.text = t.result(n.text)
	case "fen":
		result.text, ok = t.placement(n.text)
	case "currenttransform":
		result.text = t.String()
	}
	if !ok {
		return nil, false
	}

	result.args = make([]*node, len(n.args))
	for i, arg := range n.args {
		moved, valid := t.apply(arg)
		if !valid {
			return nil, false
		}
		result.args[i] = moved
	}
	return &result, true
}

// result exchanges the winner of a game result.
func (t transform) result(text string) string {
	switch {
	case t.swapped && text == "1-0":
		return "0-1"
	case t.swapped && text == "0-1":
		return "1-0"
	}
	return text
}

// placement transforms the squares of a FEN text that a query contains. It returns false
// for a transform that moves pieces off the board.
func (t transform) placement(text string) (string, bool) {
	if t.files != 0 || t.ranks != 0 || t.turns%2 != 0 {
		return "", false
	}
	var board [8][8]rune
	rank, file := 7, 0
	for _, c := range text {
		switch {
		case c == '/':
			rank, file = rank-1, 0
		case c >= '1' && c <= '8':
			file += int(c - '0')
		default:
			if t.swapped && unicode.IsUpper(c) {
				c = unicode.ToLower(c)
			} else if t.swapped {
				c = unicode.ToUpper(c)
			}
			newFile, newRank := t.square(file, rank)
			board[newRank][newFile] = c
			file++
		}
	}
	return writePlacement(func(file, rank int) rune { return board[rank][file] }), true
}

// writePlacement writes the squares of a board as in FEN. The function returns 0 for an
// empty square.
func writePlacement(at func(file, rank int) rune) string {
	var sb strings.Builder
	for rank := 7; rank >= 0; rank-- {
		free := 0
		for file := range 8 {
			c := at(file, rank)
			if c == 0 {
				free++
				continue
			}
			if free > 0 {
				sb.WriteByte(byte('0' + free))
				free = 0
			}
			sb.WriteRune(c)
		}
		if free > 0 {
			sb.WriteByte(byte('0' + free))
		}
		if rank > 0 {
			sb.WriteByte('/')
		}
	}
	return sb.String()
}

// String describes the transform for the currenttransform filter.
func (t transform) String() string {
	var parts []string
	switch {
	case t.mirrored && t.turns == 0:
		parts = append(parts, "reflect_h")
	case t.mirrored && t.turns == 4:
		parts = append(parts, "reflect_v")
	case t.mirrored:
		parts = append(parts, "reflect_h", fmt.Sprintf("rotate_%d", int(t.turns)*45))
	case t.turns != 0:
		parts = append(parts, fmt.Sprintf("rotate_%d", int(t.turns)*45))
	}
	if t.swapped {
		parts = append(parts, "reversecolor")
	}
	if t.files != 0 || t.ranks != 0 {
		parts = append(parts, fmt.Sprintf("shift %d %d", t.files, t.ranks))
	}
	slices.Reverse(parts)
	return strings.Join(parts, " ")
}
