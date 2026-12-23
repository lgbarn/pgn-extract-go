package cql

import "strings"

// squareTransform maps a square to its transformed square.
type squareTransform func(col, rank int) (int, int)

// patternTransform describes how to transform a pattern.
type patternTransform struct {
	square     squareTransform
	swapColors bool
}

// noSquares is a designator that parseSquareSet reads as an empty set.
const noSquares = "-"

// colorSwapMap maps piece characters to their opposite color equivalents.
var colorSwapMap = map[rune]rune{
	'K': 'k', 'Q': 'q', 'R': 'r', 'B': 'b', 'N': 'n', 'P': 'p',
	'k': 'K', 'q': 'Q', 'r': 'R', 'b': 'B', 'n': 'N', 'p': 'P',
	'A': 'a', 'a': 'A',
}

func flipHorizontal(col, rank int) (int, int) {
	return 7 - col, rank // a↔h, b↔g, etc.
}

func flipVertical(col, rank int) (int, int) {
	return col, 7 - rank // 1↔8, 2↔7, etc.
}

// evalFlip evaluates the child expression with horizontal flip transformation.
// Tries both the original pattern and its horizontal mirror (a↔h files).
func (e *Evaluator) evalFlip(args []Node) bool {
	if len(args) < 1 {
		return false
	}

	// Try original
	if e.Evaluate(args[0]) {
		return true
	}

	// Try horizontal flip - transform the pattern and evaluate
	flippedNode := e.transformNode(args[0], patternTransform{square: flipHorizontal})
	return e.Evaluate(flippedNode)
}

// evalFlipVertical evaluates with vertical flip transformation (1↔8 ranks).
func (e *Evaluator) evalFlipVertical(args []Node) bool {
	if len(args) < 1 {
		return false
	}

	// Try original
	if e.Evaluate(args[0]) {
		return true
	}

	// Try vertical flip
	flippedNode := e.transformNode(args[0], patternTransform{square: flipVertical})
	return e.Evaluate(flippedNode)
}

// evalFlipColor evaluates with color flip transformation (white↔black).
func (e *Evaluator) evalFlipColor(args []Node) bool {
	if len(args) < 1 {
		return false
	}

	// Try original
	if e.Evaluate(args[0]) {
		return true
	}

	// Try color flip. White plays up the board and Black plays down, so the
	// ranks are mirrored too.
	flippedNode := e.transformNode(args[0], patternTransform{square: flipVertical, swapColors: true})
	return e.Evaluate(flippedNode)
}

// evalShift tries all possible translations of the pattern.
func (e *Evaluator) evalShift(args []Node) bool {
	if len(args) < 1 {
		return false
	}

	// Try all possible shifts
	for dCol := -7; dCol <= 7; dCol++ {
		for dRank := -7; dRank <= 7; dRank++ {
			shiftedNode := e.transformNode(args[0], patternTransform{square: func(col, rank int) (int, int) {
				return col + dCol, rank + dRank
			}})
			if e.Evaluate(shiftedNode) {
				return true
			}
		}
	}
	return false
}

// evalShiftHorizontal tries all horizontal translations.
func (e *Evaluator) evalShiftHorizontal(args []Node) bool {
	if len(args) < 1 {
		return false
	}

	// Try all horizontal shifts
	for dCol := -7; dCol <= 7; dCol++ {
		shiftedNode := e.transformNode(args[0], patternTransform{square: func(col, rank int) (int, int) {
			return col + dCol, rank
		}})
		if e.Evaluate(shiftedNode) {
			return true
		}
	}
	return false
}

// evalShiftVertical tries all vertical translations.
func (e *Evaluator) evalShiftVertical(args []Node) bool {
	if len(args) < 1 {
		return false
	}

	// Try all vertical shifts
	for dRank := -7; dRank <= 7; dRank++ {
		shiftedNode := e.transformNode(args[0], patternTransform{square: func(col, rank int) (int, int) {
			return col, rank + dRank
		}})
		if e.Evaluate(shiftedNode) {
			return true
		}
	}
	return false
}

// transformNode creates a transformed copy of an AST node.
func (e *Evaluator) transformNode(node Node, transform patternTransform) Node {
	switch n := node.(type) {
	case *FilterNode:
		return e.transformFilterNode(n, transform)
	case *LogicalNode:
		children := make([]Node, len(n.Children))
		for i, child := range n.Children {
			children[i] = e.transformNode(child, transform)
		}
		return &LogicalNode{Op: n.Op, Children: children}
	case *SquareNode:
		return e.transformSquareNode(n, transform)
	case *ComparisonNode:
		return &ComparisonNode{
			Op:    n.Op,
			Left:  e.transformNode(n.Left, transform),
			Right: e.transformNode(n.Right, transform),
		}
	case *PieceNode:
		if transform.swapColors {
			return e.transformPieceNodeColor(n)
		}
		return n
	default:
		return node
	}
}

// transformFilterNode transforms a filter node with the given transform.
func (e *Evaluator) transformFilterNode(f *FilterNode, transform patternTransform) *FilterNode {
	name := f.Name
	if transform.swapColors {
		switch name {
		case "wtm":
			name = "btm"
		case "btm":
			name = "wtm"
		}
	}

	// Transform arguments
	args := make([]Node, len(f.Args))
	for i, arg := range f.Args {
		args[i] = e.transformNode(arg, transform)
	}
	return &FilterNode{Name: name, Args: args}
}

// transformSquareNode transforms a square node with the given transform.
// Squares that leave the board are dropped.
func (e *Evaluator) transformSquareNode(s *SquareNode, transform patternTransform) *SquareNode {
	squares := e.parseSquareSet(s.Designator)
	if s.Designator == "." || len(squares) == 0 {
		return s
	}

	// Each square set is a set of files combined with a set of ranks, and each
	// transform keeps that shape. parseSquareSet reads the file and rank letters
	// back as the same combination.
	var files, ranks strings.Builder
	for _, sq := range squares {
		col, rank := transform.square(int(sq.col), int(sq.rank))
		if col < 0 || col > 7 || rank < 0 || rank > 7 {
			continue
		}
		if file := string(rune('a' + col)); !strings.Contains(files.String(), file) {
			files.WriteString(file)
		}
		if r := string(rune('1' + rank)); !strings.Contains(ranks.String(), r) {
			ranks.WriteString(r)
		}
	}
	if files.Len() == 0 {
		return &SquareNode{Designator: noSquares}
	}
	return &SquareNode{Designator: files.String() + ranks.String()}
}

// transformPieceNodeColor swaps piece colors in a piece node.
func (e *Evaluator) transformPieceNodeColor(p *PieceNode) *PieceNode {
	var sb strings.Builder
	sb.Grow(len(p.Designator))

	for _, c := range p.Designator {
		if swapped, ok := colorSwapMap[c]; ok {
			sb.WriteRune(swapped)
		} else {
			sb.WriteRune(c)
		}
	}

	return &PieceNode{Designator: sb.String()}
}
