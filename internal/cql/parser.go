package cql

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/errors"
)

const (
	// maxNestingDepth limits expression nesting. A Go stack overflow is fatal and
	// cannot be recovered, so the parser rejects deeper input.
	maxNestingDepth = 1000

	// maxVersions limits how many times nested transforms can evaluate one pattern. Each
	// transform multiplies the evaluations of the patterns inside it.
	maxVersions = 4096

	// maxNodes limits the size of a query, because each call of a function repeats its body.
	maxNodes = 1 << 18
)

// The precedence of the filters, from the lowest to the highest. A filter with an
// argument takes all operators with a higher precedence as a part of the argument.
const (
	lowest = iota // find, if, loop, transforms, and the filters between brackets
	orLevel
	andLevel
	notLevel
	inLevel
	compareLevel
	rootLevel // abs, sqrt, makesquare, position, assignments
	convertLevel
	addLevel
	caseLevel // lowercase, uppercase
	negateLevel
	multiplyLevel
	measureLevel // power, type, rank, file, between, piece assignments
	dashLevel
	unionLevel
	intersectLevel
	complementLevel
	attackLevel
	pinLevel
	directionLevel
	indexLevel
	atLevel // position:filter
)

// syntaxError is the panic value of the parser. Parse recovers it.
type syntaxError struct {
	message string
}

// wrongType is the panic value of the parser if a dictionary has another type of values
// than the one that the parser expected. Parse then reads the text again.
type wrongType struct {
	dictionary string
	kind       valueKind
}

// scope holds the names that a query defines.
type scope struct {
	variables map[string]*variable
	functions map[string]*function
}

// parser reads a query. Its methods panic with a syntaxError if the text is not valid.
type parser struct {
	lex   lexer
	tok   token
	last  int // the offset where the text before tok ends
	query *Query

	names     scope
	types     map[string]valueKind
	arguments []map[string]*variable // of the functions around the text, the innermost last

	depth   int
	nodes   int
	repeats bool // + and * repeat a part of a path or a line, so they are not operators
	inPath  bool // a move is a step of a path
	moves   int  // the number of these moves
	inDash  bool // = starts a promotion
	listed  bool // a text after a filter is the next argument of a list

	refused refusal // the last operator that could not follow the filter before it

	converts bool         // the text is the argument of ascii or int
	mixed    map[sum]bool // the sums of a text and a number in such an argument

	// Properties of the complete query.
	output     bool // a filter writes comments, tags or messages
	keeps      bool // a variable keeps its value between games
	usesGroups bool // a filter uses \1 or a similar name
}

// refusal is an operator that needs another type of value before it.
type refusal struct {
	symbol token
	left   string // the text of the filter before the operator
	kind   valueKind
	needed []valueKind
}

// sum is a + in the text of the query, with the type of the value before it.
type sum struct {
	pos  int
	left valueKind
}

// Parse reads a CQL query. It accepts the language of CQL 6.2, and the older form of
// pgn-extract such as (and (piece K g1) mate). An error wraps errors.ErrCQLSyntax.
func Parse(text string) (*Query, error) {
	types := map[string]valueKind{}
	for {
		query, problem := parse(text, types)
		switch problem := problem.(type) {
		case nil:
			return query, nil
		case syntaxError:
			return nil, fmt.Errorf("%s: %w", problem.message, errors.ErrCQLSyntax)
		case wrongType:
			types[problem.dictionary] = problem.kind
		default:
			panic(problem)
		}
	}
}

// parse reads a query. The types are those of the values of dictionaries that the query
// uses before it assigns a value. It returns the value of a panic.
func parse(text string, types map[string]valueKind) (query *Query, problem any) {
	defer func() { problem = recover() }()

	every := interval{math.MinInt, math.MaxInt}
	p := &parser{query: &Query{options: header{matches: interval{1, math.MaxInt}, games: every}}, types: types}
	p.names = scope{variables: map[string]*variable{}, functions: map[string]*function{}}
	p.lex = lexer{text: text, isVariable: func(name string) bool { return p.lookup(name) != nil }}
	p.advance()

	hasHeader := p.tok.isName("cql")
	if hasHeader {
		p.parseHeader()
	}
	if p.tok.kind == endToken && !hasHeader {
		p.fail(p.tok, "the query is empty")
	}
	body := p.sequence(func() bool { return p.tok.kind == endToken })
	p.query.compile(body, p)
	return p.query, nil
}

func (p *parser) advance() {
	p.last = p.tok.end
	p.tok = p.lex.next()
	p.lex.offset = p.tok.end
}

// reset continues to read at an offset of the text.
func (p *parser) reset(offset int) {
	p.lex.offset = offset
	p.advance()
	p.last = offset
}

// textFrom returns the text from a token up to the current one, such as a complete filter.
func (p *parser) textFrom(start token) string {
	return strings.TrimSpace(p.lex.text[start.pos:p.last])
}

// fail reports a problem at a token.
func (p *parser) fail(tok token, format string, args ...any) {
	before := p.lex.text[:min(tok.pos, len(p.lex.text))]
	place := fmt.Sprintf("position %d", len(before)+1)
	if line := strings.Count(before, "\n"); line > 0 {
		place = fmt.Sprintf("line %d, position %d", line+1, len(before)-strings.LastIndexByte(before, '\n'))
	}
	panic(syntaxError{message: fmt.Sprintf(format, args...) + " at " + place})
}

// unexpected reports that the current token is not what the grammar allows.
func (p *parser) unexpected(want string) {
	if p.tok.kind == endToken {
		panic(syntaxError{message: fmt.Sprintf("expected %s, got the end of the query", want)})
	}
	rest := p.lex.text[p.tok.pos:]
	word := rest[:p.tok.end-p.tok.pos]
	switch {
	case p.tok.is("["):
		word = rest[:max(1, strings.IndexAny(rest+" ", " \t\r\n()"))]
	case p.tok.kind == designatorToken && strings.HasPrefix(want, "the name of"):
		p.fail(p.tok, "%q stands for pieces or squares, so it cannot be %s", word, want)
	case p.tok.kind == invalidToken && word[0] == '"':
		p.fail(p.tok, "a closing quotation mark is missing for the text")
	case p.tok.kind == invalidToken && isDigit(word[0]):
		p.fail(p.tok, "the number %s is too large", word)
	case p.tok.kind == invalidToken && word == "/*":
		p.fail(p.tok, `"*/" is missing for the comment`)
	}
	p.fail(p.tok, "expected %s, got %q", want, word)
}

// missingFilter reports that the current token does not start a filter.
func (p *parser) missingFilter() {
	r := &p.refused
	if len(r.needed) > 0 && r.symbol.pos == p.tok.pos {
		p.fail(p.tok, "%q needs %s before it, but %q is %s", r.symbol.text, kindNames(r.needed), r.left, r.kind)
	}
	p.unexpected("a filter")
}

// accept skips a symbol if it is the current token.
func (p *parser) accept(symbol string) bool {
	if !p.tok.is(symbol) {
		return false
	}
	p.advance()
	return true
}

// acceptName skips a word if it is the current token.
func (p *parser) acceptName(name string) bool {
	if !p.tok.isName(name) {
		return false
	}
	p.advance()
	return true
}

func (p *parser) expect(symbol string) {
	if !p.accept(symbol) {
		p.unexpected(fmt.Sprintf("%q", symbol))
	}
}

func (p *parser) expectName(name string) {
	if !p.acceptName(name) {
		p.unexpected(fmt.Sprintf("%q", name))
	}
}

// isAdjacent reports whether the current token follows the previous one without a space.
func (p *parser) isAdjacent() bool { return !p.tok.spaced && p.tok.kind != endToken }

// newNode adds a filter to the query.
func (p *parser) newNode(name string, kind valueKind, build func(*compiler, *node) filter, args ...*node) *node {
	p.nodes++
	if p.nodes > maxNodes {
		p.fail(p.tok, "the query has more than %d filters after the calls of its functions", maxNodes)
	}
	n := &node{name: name, kind: kind, build: build, args: args, versions: 1}
	for _, arg := range args {
		if arg != nil {
			n.effects = n.effects || arg.effects
			n.versions = max(n.versions, arg.versions)
		}
	}
	return n
}

// apart parses a text between brackets or a list of arguments. The rules for the text
// around it do not apply there.
func (p *parser) apart(parse func()) {
	repeats, inPath, inDash, listed, converts := p.repeats, p.inPath, p.inDash, p.listed, p.converts
	p.repeats, p.inPath, p.inDash, p.listed, p.converts = false, false, false, false, false
	parse()
	p.repeats, p.inPath, p.inDash, p.listed, p.converts = repeats, inPath, inDash, listed, converts
}

// sequence parses the filters of a compound filter.
func (p *parser) sequence(atEnd func() bool) *node {
	var filters []*node
	for !atEnd() {
		filters = append(filters, p.condition())
	}
	return p.compound(filters)
}

// compound returns the filter {...} with the given filters.
func (p *parser) compound(filters []*node) *node {
	if len(filters) == 1 {
		return filters[0]
	}
	kind := noValue
	if len(filters) > 0 {
		kind = filters[len(filters)-1].kind
	}
	return p.newNode("{}", kind, buildCompound, filters...)
}

// condition parses one filter of a sequence.
func (p *parser) condition() *node {
	start := p.tok
	n := p.filter(lowest)
	p.rejectOldNumber(start, n)
	return n
}

// value parses a filter with a value of the given type.
func (p *parser) value(kind valueKind, level int) *node {
	start := p.tok
	n := p.filter(level)
	p.require(start, n, kind)
	return n
}

// require reports an error if a filter has a different type of value.
func (p *parser) require(start token, n *node, kinds ...valueKind) {
	for _, kind := range kinds {
		if n.kind == kind {
			return
		}
	}
	p.fail(start, "expected %s, but %q is %s", kindNames(kinds), p.textFrom(start), n.kind)
}

// kindNames returns a text such as "a number, a set of squares or a text".
func kindNames(kinds []valueKind) string {
	text := ""
	for i, kind := range kinds {
		switch {
		case i > 0 && i == len(kinds)-1:
			text += " or "
		case i > 0:
			text += ", "
		}
		text += kind.String()
	}
	return text
}

// nest adds one level of nesting. The caller must call the result at the end of the level.
func (p *parser) nest() (leave func()) {
	p.depth++
	if p.depth > maxNestingDepth {
		p.fail(p.tok, "the nesting of the filters exceeds %d levels", maxNestingDepth)
	}
	return func() { p.depth-- }
}

// filter parses a filter and the operators after it that have at least the given level.
func (p *parser) filter(level int) *node {
	defer p.nest()()
	start := p.tok
	return p.operators(start, p.primary(), level)
}

// operators parses the operators after a filter that have at least the given level.
func (p *parser) operators(start token, n *node, level int) *node {
	for {
		operator, ok := infixOperators[p.tok.text]
		if !ok || p.tok.kind != symbolToken && p.tok.kind != nameToken || operator.level < level || !operator.follows(p) {
			return n
		}
		if p.inPath && p.tok.blank {
			return n // an empty line ends the path
		}
		if operator.kinds != nil && !slices.Contains(operator.kinds, n.kind) {
			if p.refused.symbol.pos != p.tok.pos || p.refused.needed == nil {
				p.refused = refusal{p.tok, p.textFrom(start), n.kind, operator.kinds}
			}
			return n
		}
		symbol := p.tok
		p.advance()
		next := operator.parse(p, start, n, symbol)
		if next == nil {
			p.reset(symbol.pos)
			return n
		}
		n = next
	}
}

// primary parses a filter without the operators after it.
func (p *parser) primary() *node {
	tok := p.tok
	switch tok.kind {
	case numberToken:
		p.advance()
		return p.literalNumber(tok.number)
	case stringToken:
		p.advance()
		return p.literal(tok.text)
	case designatorToken:
		p.advance()
		if n := p.markedPiece(tok); n != nil {
			return n
		}
		return p.designator(tok)
	case nameToken:
		return p.name()
	case remarkToken:
		return p.remark()
	case groupToken:
		p.advance()
		return p.group(tok)
	case symbolToken:
		if parse, ok := prefixSymbols[tok.text]; ok {
			p.advance()
			return parse(p, tok)
		}
	}
	p.missingFilter()
	return nil
}

// name parses a filter that starts with a name.
func (p *parser) name() *node {
	tok := p.tok
	builtin, isBuiltin := builtins[tok.text]
	if v := p.lookup(tok.text); v != nil {
		p.advance()
		return p.variable(tok, v)
	}
	if f := p.names.functions[tok.text]; f != nil {
		p.advance()
		return p.call(tok, f)
	}
	if !isBuiltin || builtin.own {
		p.advance()
		if n := p.definition(tok); n != nil {
			return n
		}
	}
	if _, isOperator := infixOperators[tok.text]; isOperator && !isBuiltin {
		p.reset(tok.pos)
		p.missingFilter()
	}
	if !isBuiltin {
		p.fail(tok, "unknown filter %q", tok.text)
	}
	if !builtin.own {
		p.advance()
	}
	return builtin.parse(p, tok)
}

// builtin is a filter with a name.
type builtin struct {
	parse func(p *parser, tok token) *node // the current token is the one after the name

	// own is true for a filter that is not a part of official CQL. A query can use the
	// name for a variable or a function.
	own bool
}

// builtins contains all filters with a name. The init functions of this package fill it.
var builtins = map[string]builtin{}

func define(name string, parse func(p *parser, tok token) *node) {
	builtins[name] = builtin{parse: parse}
}

// The init function defines the filters of official CQL that this package does not have.
// They read or write other files, or need to know the number of games before the last one.
func init() {
	for _, name := range []string{"hhdb", "lastgamenumber", "readfile", "similarposition", "writefile"} {
		define(name, func(p *parser, tok token) *node {
			p.fail(tok, "pgn-extract does not support the filter %q", tok.text)
			return nil
		})
	}
}

// defineOwn adds a filter that official CQL does not have.
func defineOwn(name string, parse func(p *parser, tok token) *node) {
	builtins[name] = builtin{parse: parse, own: true}
}

// plain returns the parse function of a filter without arguments.
func plain(name string, kind valueKind, f filter) func(*parser, token) *node {
	return func(p *parser, _ token) *node { return p.newNode(name, kind, always(f)) }
}

func defineCondition(name string, match func(*env) bool) {
	define(name, plain(name, noValue, conditionFilter(match)))
}

func defineNumber(name string, number func(*env) (int, bool)) {
	define(name, plain(name, numberValue, numberFilter(number)))
}

func defineSet(name string, set func(*env) bitboard) {
	define(name, plain(name, setValue, setFilter(set)))
}

func definePosition(name string, position func(*env) *position) {
	define(name, plain(name, positionValue, positionFilter(position)))
}

// parenthesis parses the text after "(": one filter, or an operator with its operands,
// such as (and mate wtm) or (> (count Q) 2).
func (p *parser) parenthesis(tok token) *node {
	var n *node
	p.apart(func() {
		switch {
		case p.tok.kind == symbolToken && comparisons[p.tok.text] != nil:
			n = p.prefixComparison()
		case p.tok.isName("and"), p.tok.isName("or"):
			n = p.prefixLogic()
		case p.tok.isName("not"):
			start := p.tok
			p.advance()
			n = p.operators(start, p.negated(start), lowest)
			p.checkSingleOperand(tok)
		default:
			n = p.filter(lowest)
		}
	})
	p.expect(")")
	grouped := *n
	grouped.grouped = true
	return &grouped
}

// checkSingleOperand reports an error if more filters follow the operand of "not".
func (p *parser) checkSingleOperand(tok token) {
	operands := 1
	for !p.tok.is(")") && p.tok.kind != endToken {
		p.condition()
		operands++
	}
	if operands > 1 && p.tok.is(")") {
		p.fail(tok, "\"not\" takes one operand, got %d", operands)
	}
}

// prefixLogic parses the operands of "and" or "or" up to the closing parenthesis.
func (p *parser) prefixLogic() *node {
	operator := p.tok
	p.advance()
	var operands []*node
	for !p.tok.is(")") {
		operands = append(operands, p.condition())
	}
	if len(operands) == 0 {
		p.fail(operator, "%q requires at least one operand", operator.text)
	}
	return p.newNode(operator.text, noValue, buildLogic, operands...)
}

// prefixComparison parses the two operands of a comparison, which are numbers.
func (p *parser) prefixComparison() *node {
	operator := p.tok
	p.advance()
	start := p.tok
	left := p.value(numberValue, addLevel)
	rightStart := p.tok
	right := p.value(numberValue, addLevel)
	return p.compare(start, rightStart, operator.text, left, right)
}

// braces parses the text after "{".
func (p *parser) braces(token) *node {
	var n *node
	p.apart(func() {
		n = p.sequence(func() bool { return p.tok.is("}") })
	})
	p.expect("}")
	grouped := *n
	grouped.grouped = true
	return &grouped
}
