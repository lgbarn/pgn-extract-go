package cql

import (
	"fmt"
	"strings"
)

// valueKind is the type of the value of a filter.
type valueKind uint8

const (
	noValue valueKind = iota // the filter matches a position or not, and that is all
	numberValue
	setValue
	textValue
	positionValue
)

func (k valueKind) String() string {
	return [...]string{"a condition", "a number", "a set of squares", "a text", "a position"}[k]
}

// node is a filter of the query text. A transform copies the node and changes the copy.
type node struct {
	name  string // nodes with the same name and the same data have the same behavior
	kind  valueKind
	args  []*node // an argument that the query leaves out is nil
	build func(c *compiler, n *node) filter

	// Data that transforms change.
	pieces     pieceSet
	squares    []area // nil means that no version of the squares is left
	directions directionSet
	side       side
	light      bool // of the squares of a filter with the name shadeName
	text       string

	// Data that stays as it is.
	number     int
	option     bool // the query has an optional word that changes the filter
	variable   *variable
	transforms []transform
	path       *pathOptions
	versions   int  // how many versions of one pattern the transforms in the filter need
	grouped    bool // the filter is in parentheses
	effects    bool // the filter changes a variable or the output, so each evaluation counts
}

// side selects a player. The zero value selects none.
type side uint8

const (
	noSide side = iota
	whiteSide
	blackSide
)

func (s side) color() color { return color(s - whiteSide) }

func (s side) other() side {
	if s == noSide {
		return noSide
	}
	return whiteSide + blackSide - s
}

// key returns a text that is the same for two nodes only if they behave in the same way.
func (n *node) key() string {
	var sb strings.Builder
	n.writeKey(&sb)
	return sb.String()
}

func (n *node) writeKey(sb *strings.Builder) {
	if n == nil {
		sb.WriteString("nil,")
		return
	}
	fmt.Fprintf(sb, "%s %d %x %v %x %d %t %q %d %t %v ", n.name, n.kind, n.pieces, n.squares, n.directions,
		n.side, n.light, n.text, n.number, n.option, n.transforms)
	if n.variable != nil {
		fmt.Fprintf(sb, "v%d", n.variable.index)
	}
	if n.path != nil {
		fmt.Fprintf(sb, "p%p", n.path)
	}
	sb.WriteByte('(')
	for _, arg := range n.args {
		arg.writeKey(sb)
	}
	sb.WriteByte(')')
}

// filter is the compiled form of a node. match is always present, and one other function
// is present if the filter has a value.
type filter struct {
	match func(*env) bool

	// number, text and position have a result only if the filter matches.
	number   func(*env) (int, bool)
	text     func(*env) (string, bool)
	position func(*env) (*position, bool)

	// set returns the squares and whether the filter matches. A filter that does not
	// match has no squares, but one without squares can match, such as Q==0.
	set func(*env) (bitboard, bool)
}

func conditionFilter(match func(*env) bool) filter { return filter{match: match} }

func numberFilter(number func(*env) (int, bool)) filter {
	return filter{number: number, match: matches(number)}
}

func textFilter(text func(*env) (string, bool)) filter {
	return filter{text: text, match: matches(text)}
}

// positionFilter returns a filter that matches if the function returns a position.
func positionFilter(find func(*env) *position) filter {
	position := func(e *env) (*position, bool) {
		p := find(e)
		return p, p != nil
	}
	return filter{position: position, match: matches(position)}
}

// matchingSetFilter returns a filter that can match without a square.
func matchingSetFilter(set func(*env) (bitboard, bool)) filter {
	return filter{set: set, match: matches(set)}
}

func matches[T any](value func(*env) (T, bool)) func(*env) bool {
	return func(e *env) bool {
		_, ok := value(e)
		return ok
	}
}

// setFilter returns a filter that matches if the set has a square.
func setFilter(set func(*env) bitboard) filter {
	return filter{
		match: func(e *env) bool { return set(e) != 0 },
		set: func(e *env) (bitboard, bool) {
			b := set(e)
			return b, b != 0
		},
	}
}

// wrap returns a filter with the same type of value. Each evaluation calls the function
// around, which can evaluate f, and which decides whether the new filter matches. After an
// evaluation that matches, the function must not evaluate anything else.
func (f filter) wrap(around func(e *env, evaluate func(*env) bool) bool) filter {
	return filter{
		match:    func(e *env) bool { return around(e, f.match) },
		number:   wrapValue(f.number, around, func(e *env) *int { return &e.wrapped.number }),
		text:     wrapValue(f.text, around, func(e *env) *string { return &e.wrapped.text }),
		position: wrapValue(f.position, around, func(e *env) **position { return &e.wrapped.position }),
		set:      wrapValue(f.set, around, func(e *env) *bitboard { return &e.wrapped.set }),
	}
}

// wrapValue passes the value through a place in env, because a local variable for it would
// need new memory for each evaluation.
func wrapValue[T any](get func(*env) (T, bool), around func(*env, func(*env) bool) bool, place func(*env) *T) func(*env) (T, bool) {
	if get == nil {
		return nil
	}
	evaluate := func(e *env) bool {
		result, ok := get(e)
		*place(e) = result
		return ok
	}
	return func(e *env) (T, bool) {
		if !around(e, evaluate) {
			var none T
			return none, false
		}
		return *place(e), true
	}
}

// maxCompiledNodes limits the memory that a query with many nested transforms can use.
const maxCompiledNodes = 1 << 20

// compiler turns nodes into filters.
type compiler struct {
	query *Query
	nodes int
}

func (c *compiler) compile(n *node) filter {
	c.nodes++
	if c.nodes > maxCompiledNodes {
		panic(syntaxError{message: fmt.Sprintf("the query has more than %d filters after its transforms", maxCompiledNodes)})
	}
	return n.build(c, n)
}

// compileAll compiles the arguments of a node.
func (c *compiler) compileAll(nodes []*node) []filter {
	filters := make([]filter, len(nodes))
	for i, n := range nodes {
		filters[i] = c.compile(n)
	}
	return filters
}

// always returns the build function of a filter that does not depend on the data of its node.
func always(f filter) func(*compiler, *node) filter {
	return func(*compiler, *node) filter { return f }
}
