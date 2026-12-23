package cql

import (
	"strconv"
	"strings"
)

// Node is the interface for all AST nodes.
type Node interface {
	node()
	String() string
}

// FilterNode represents a CQL filter like "piece", "mate", "check".
type FilterNode struct {
	Name string
	Args []Node
}

func (f *FilterNode) node() {}
func (f *FilterNode) String() string {
	if len(f.Args) == 0 {
		return f.Name
	}
	var result strings.Builder
	result.WriteString(f.Name)
	for _, arg := range f.Args {
		result.WriteString(" " + arg.String())
	}
	return result.String()
}

// LogicalNode represents logical operators (and, or, not).
type LogicalNode struct {
	Op       string // "and", "or", "not"
	Children []Node
}

func (l *LogicalNode) node() {}
func (l *LogicalNode) String() string {
	var result strings.Builder
	result.WriteString("(" + l.Op)
	for _, child := range l.Children {
		result.WriteString(" " + child.String())
	}
	result.WriteString(")")
	return result.String()
}

// ComparisonNode represents comparison operations.
type ComparisonNode struct {
	Op    string // "<", ">", "<=", ">=", "==", "!="
	Left  Node
	Right Node
}

func (c *ComparisonNode) node() {}
func (c *ComparisonNode) String() string {
	return "(" + c.Op + " " + c.Left.String() + " " + c.Right.String() + ")"
}

// PieceNode represents a piece designator.
type PieceNode struct {
	Designator string // K, Q, R, B, N, P, k, q, r, b, n, p, A, a, _, ?, or [RQ] etc.
}

func (p *PieceNode) node() {}
func (p *PieceNode) String() string {
	return p.Designator
}

// SquareNode represents a square or square set.
type SquareNode struct {
	Designator string // a1, e4, [a-h]1, a[1-8], [a-d][1-4], .
}

func (s *SquareNode) node() {}
func (s *SquareNode) String() string {
	return s.Designator
}

// NumberNode represents a numeric value.
type NumberNode struct {
	Value int
}

func (n *NumberNode) node() {}
func (n *NumberNode) String() string {
	return strconv.Itoa(n.Value)
}

// StringNode represents a string literal.
type StringNode struct {
	Value string
}

func (s *StringNode) node() {}
func (s *StringNode) String() string {
	return `"` + s.Value + `"`
}
