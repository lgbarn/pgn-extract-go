package cql

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"

	"github.com/lgbarn/pgn-extract-go/internal/errors"
)

// maxNestingDepth limits expression nesting. A Go stack overflow is fatal and
// cannot be recovered, so the parser rejects deeper input.
const maxNestingDepth = 1000

// maxTransformCost limits how many times nested transforms can evaluate one
// pattern. Each transform multiplies the evaluations of the patterns inside it.
const maxTransformCost = 4096

// transformCosts maps each transform to the number of patterns it evaluates.
var transformCosts = map[string]int{
	"flip":            2,
	"flipvertical":    2,
	"flipcolor":       2,
	"shift":           15 * 15,
	"shifthorizontal": 15,
	"shiftvertical":   15,
}

// Parser parses CQL expressions into an AST.
type Parser struct {
	lexer   *Lexer
	current Token
	peek    Token
	depth   int // Current parseExpr recursion depth
	cost    int // Product of the enclosing transform costs
}

// NewParser creates a new parser for the given input.
func NewParser(input string) *Parser {
	p := &Parser{lexer: NewLexer(input), cost: 1}
	// Read two tokens to initialize current and peek
	p.nextToken()
	p.nextToken()
	return p
}

func (p *Parser) nextToken() {
	p.current = p.peek
	p.peek = p.lexer.NextToken()
}

// Parse parses a CQL expression and returns the AST.
func Parse(input string) (Node, error) {
	parser := NewParser(input)
	return parser.ParseExpression()
}

// ParseExpression parses the complete expression.
func (p *Parser) ParseExpression() (Node, error) {
	var nodes []Node
	for p.current.Type != EOF {
		node, err := p.parseCondition()
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, node)
	}

	if len(nodes) == 0 {
		return nil, fmt.Errorf("empty expression: %w", errors.ErrCQLSyntax)
	}

	// If single node, return it directly
	if len(nodes) == 1 {
		return nodes[0], nil
	}

	// Multiple top-level expressions → implicit AND
	return &LogicalNode{
		Op:       "and",
		Children: nodes,
	}, nil
}

// parseCondition parses an expression that is true or false.
func (p *Parser) parseCondition() (Node, error) {
	node, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if f, ok := node.(*FilterNode); ok && numericFilters[f.Name] {
		return nil, fmt.Errorf("%q returns a number and must be used in a comparison: %w", f.Name, errors.ErrCQLSyntax)
	}
	return node, nil
}

// parseOperand parses one side of a comparison: a number or a numeric filter.
func (p *Parser) parseOperand() (Node, error) {
	if p.current.Type == NUMBER {
		val, err := strconv.Atoi(p.current.Literal)
		if err != nil {
			return nil, fmt.Errorf("invalid number: %s: %w", p.current.Literal, errors.ErrCQLSyntax)
		}
		p.nextToken()
		return &NumberNode{Value: val}, nil
	}

	node, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if f, ok := node.(*FilterNode); !ok || !numericFilters[f.Name] {
		return nil, fmt.Errorf("%q does not return a number: %w", node, errors.ErrCQLSyntax)
	}
	return node, nil
}

func (p *Parser) parseExpr() (Node, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxNestingDepth {
		return nil, fmt.Errorf("expression nesting exceeds %d levels: %w", maxNestingDepth, errors.ErrCQLSyntax)
	}

	switch p.current.Type {
	case LPAREN:
		return p.parseParenExpr()
	case IDENT:
		return p.parseFilter()
	default:
		return nil, p.unexpected("a filter")
	}
}

// unexpected returns the error for a current token that the grammar does not allow.
func (p *Parser) unexpected(want string) error {
	if p.current.Type == EOF {
		return fmt.Errorf("expected %s, got end of query: %w", want, errors.ErrCQLSyntax)
	}
	return fmt.Errorf("expected %s, got %q at position %d: %w", want, p.current.Literal, p.current.Pos+1, errors.ErrCQLSyntax)
}

// closeParen skips the ')' that ends an expression.
func (p *Parser) closeParen() error {
	if p.current.Type != RPAREN {
		return p.unexpected("')'")
	}
	p.nextToken()
	return nil
}

func (p *Parser) parseParenExpr() (Node, error) {
	// Skip '('
	p.nextToken()

	switch p.current.Type {
	case IDENT:
		switch p.current.Literal {
		case "and", "or", "not":
			return p.parseLogical()
		}
		filter, err := p.parseFilter()
		if err != nil {
			return nil, err
		}
		if err := p.closeParen(); err != nil {
			return nil, err
		}
		return filter, nil
	case LT, GT, LE, GE, EQ, NE:
		return p.parseComparison()
	default:
		return nil, p.unexpected("a filter or an operator after '('")
	}
}

func (p *Parser) parseLogical() (Node, error) {
	op := p.current.Literal
	p.nextToken()

	var children []Node
	for p.current.Type != RPAREN && p.current.Type != EOF {
		child, err := p.parseCondition()
		if err != nil {
			return nil, err
		}
		children = append(children, child)
	}
	if err := p.closeParen(); err != nil {
		return nil, err
	}

	if len(children) == 0 {
		return nil, fmt.Errorf("logical operator %q requires at least one operand: %w", op, errors.ErrCQLSyntax)
	}
	if op == "not" && len(children) > 1 {
		return nil, fmt.Errorf("\"not\" takes one operand, got %d: %w", len(children), errors.ErrCQLSyntax)
	}

	return &LogicalNode{
		Op:       op,
		Children: children,
	}, nil
}

func (p *Parser) parseFilter() (Node, error) {
	name := p.current.Literal
	pos := p.current.Pos
	p.nextToken()

	if cost, ok := transformCosts[name]; ok {
		return p.parseTransform(name, cost)
	}

	kinds, ok := filterArgs[name]
	if !ok {
		return nil, fmt.Errorf("unknown filter %q at position %d: %w", name, pos+1, errors.ErrCQLSyntax)
	}

	var args []Node
	for _, kind := range kinds {
		arg, err := p.parseArg(kind)
		if err != nil {
			return nil, fmt.Errorf("filter %q: %w", name, err)
		}
		args = append(args, arg)
	}
	return &FilterNode{Name: name, Args: args}, nil
}

// parseArg parses one filter argument of the given kind.
func (p *Parser) parseArg(kind argKind) (Node, error) {
	tok := p.current
	var node Node

	switch tok.Type {
	case PIECE, PIECESET:
		if kind == argPiece || kind == argPieceOrSquare {
			node = &PieceNode{Designator: tok.Literal}
		}
	case SQUARE, SQUARESET:
		if (kind == argSquare || kind == argPieceOrSquare) && isSquareSet(tok.Literal) {
			node = &SquareNode{Designator: tok.Literal}
		}
	case STRING:
		if kind == argString || slices.Contains(keywordArgs[kind], tok.Literal) {
			node = &StringNode{Value: tok.Literal}
		}
	case IDENT:
		if slices.Contains(keywordArgs[kind], tok.Literal) {
			node = &StringNode{Value: tok.Literal}
		}
	}

	if node == nil {
		return nil, p.unexpected(argKindNames[kind])
	}
	p.nextToken()
	return node, nil
}

// parseTransform parses the one pattern that a transform applies to.
func (p *Parser) parseTransform(name string, cost int) (Node, error) {
	outerCost := p.cost
	defer func() { p.cost = outerCost }()
	p.cost *= cost
	if p.cost > maxTransformCost {
		return nil, fmt.Errorf("nested transforms need more than %d evaluations: %w", maxTransformCost, errors.ErrCQLSyntax)
	}

	if p.current.Type == EOF || p.current.Type == RPAREN {
		return nil, fmt.Errorf("transform %q requires a pattern: %w", name, errors.ErrCQLSyntax)
	}
	pattern, err := p.parseCondition()
	if err != nil {
		return nil, err
	}
	return &FilterNode{Name: name, Args: []Node{pattern}}, nil
}

func (p *Parser) parseComparison() (Node, error) {
	op := p.current.Literal
	p.nextToken()

	left, err := p.parseOperand()
	if err != nil {
		return nil, fmt.Errorf("left operand of %q: %w", op, err)
	}

	right, err := p.parseOperand()
	if err != nil {
		return nil, fmt.Errorf("right operand of %q: %w", op, err)
	}

	if err := p.closeParen(); err != nil {
		return nil, err
	}

	return &ComparisonNode{
		Op:    op,
		Left:  left,
		Right: right,
	}, nil
}

// argKind is the kind of value that a filter accepts as an argument.
type argKind int

const (
	argPiece         argKind = iota // K, [RQ], A, _
	argSquare                       // e4, [a-h]1, .
	argPieceOrSquare                // either of the above
	argString                       // "Carlsen"
	argColor                        // "white" or "black"
	argDirection                    // "horizontal", "vertical", "diagonal" or "orthogonal"
)

var argKindNames = map[argKind]string{
	argPiece:         "a piece",
	argSquare:        "a square",
	argPieceOrSquare: "a piece or a square",
	argString:        "a quoted string",
	argColor:         "\"white\" or \"black\"",
	argDirection:     "a direction (\"horizontal\", \"vertical\", \"diagonal\" or \"orthogonal\")",
}

// keywordArgs lists the words that an argument kind accepts, with or without quotes.
var keywordArgs = map[argKind][]string{
	argColor:     {"white", "black"},
	argDirection: {"horizontal", "vertical", "diagonal", "orthogonal"},
}

// filterArgs maps each filter to the arguments that it needs. Transforms take
// a pattern instead and are listed in transformCosts.
var filterArgs = map[string][]argKind{
	"check":     {},
	"mate":      {},
	"stalemate": {},
	"wtm":       {},
	"btm":       {},
	"piece":     {argPiece, argSquare},
	"attack":    {argPiece, argPieceOrSquare},
	"pin":       {argPiece, argPiece, argPiece},
	"ray":       {argDirection, argPieceOrSquare, argPieceOrSquare},
	"between":   {argSquare, argSquare},
	"result":    {argString},
	"player":    {argString},
	"count":     {argPiece},
	"material":  {argColor},
	"elo":       {argColor},
	"year":      {},
}

// numericFilters contains the filters that return a number. They are valid only
// as operands of a comparison.
var numericFilters = map[string]bool{
	"count":    true,
	"material": true,
	"elo":      true,
	"year":     true,
}

// squarePattern matches one square or a set of files combined with a set of ranks.
var squarePattern = regexp.MustCompile(`^([a-h]|\[([a-h]-[a-h]|[a-h]+)\])([1-8]|\[([1-8]-[1-8]|[1-8]+)\])$`)

// isSquareSet reports whether the designator names at least one square.
func isSquareSet(desig string) bool {
	if desig == "." {
		return true
	}
	return squarePattern.MatchString(desig) && len((*Evaluator)(nil).parseSquareSet(desig)) > 0
}
