package cql

import (
	"cmp"
	"strings"
)

// infixOperator is an operator between two filters.
type infixOperator struct {
	level int

	// kinds lists the values that the left operand can have, or it is nil if a condition
	// is enough. If the filter before the operator has another value, the operator belongs
	// to a filter around it, as in "find all check>20".
	kinds []valueKind

	// parse reads the right operand. The left one starts at the token start. It returns nil
	// if the operator belongs to a filter around the left operand.
	parse func(p *parser, start token, left *node, symbol token) *node

	adjacent bool // the operator needs a left operand without a space between them
	repeats  bool // the symbol can also repeat a part of a path or a line
}

// follows reports whether the current token can be this operator, and not the start of
// another filter.
func (o *infixOperator) follows(p *parser) bool {
	return (!o.adjacent || p.isAdjacent()) && (!o.repeats || !p.repeats)
}

var (
	infixOperators map[string]infixOperator
	prefixSymbols  map[string]func(p *parser, tok token) *node
)

// The init function avoids a cycle: the parse functions use the maps.
func init() {
	number, set, text := []valueKind{numberValue}, []valueKind{setValue}, []valueKind{textValue}
	position := []valueKind{positionValue}

	infixOperators = map[string]infixOperator{
		"or":         {level: orLevel, parse: (*parser).logic},
		"and":        {level: andLevel, parse: (*parser).logic},
		"in":         {level: inLevel, kinds: []valueKind{setValue, textValue}, parse: (*parser).inclusion},
		"+":          {level: addLevel, kinds: []valueKind{numberValue, textValue}, parse: (*parser).arithmetic, repeats: true},
		"-":          {level: addLevel, kinds: number, parse: (*parser).arithmetic},
		"*":          {level: multiplyLevel, kinds: number, parse: (*parser).arithmetic, repeats: true},
		"/":          {level: multiplyLevel, kinds: number, parse: (*parser).arithmetic},
		"%":          {level: multiplyLevel, kinds: number, parse: (*parser).arithmetic},
		"|":          {level: unionLevel, kinds: set, parse: (*parser).union},
		"&":          {level: intersectLevel, kinds: []valueKind{setValue, positionValue}, parse: (*parser).intersection},
		"->":         {level: attackLevel, kinds: set, parse: (*parser).attack},
		"attacks":    {level: attackLevel, kinds: set, parse: (*parser).attack},
		"<-":         {level: attackLevel, kinds: set, parse: (*parser).attack},
		"attackedby": {level: attackLevel, kinds: set, parse: (*parser).attack},
		"attacked":   {level: attackLevel, kinds: set, parse: (*parser).attack},
		"--":         {level: dashLevel, kinds: set, parse: (*parser).dash, adjacent: true},
		"[x]":        {level: dashLevel, kinds: set, parse: (*parser).dash, adjacent: true},
		"~~":         {level: indexLevel, kinds: text, parse: (*parser).patternMatch},
		"[":          {level: indexLevel, kinds: text, parse: (*parser).textIndex, adjacent: true},
		":":          {level: atLevel, kinds: position, parse: (*parser).at},
	}
	for symbol := range comparisons {
		kinds := []valueKind{numberValue, setValue, textValue, positionValue}
		infixOperators[symbol] = infixOperator{level: compareLevel, kinds: kinds, parse: (*parser).infixComparison}
	}
	for symbol := range relations {
		infixOperators[symbol] = infixOperator{level: compareLevel, kinds: position, parse: (*parser).relation}
	}

	prefixSymbols = map[string]func(*parser, token) *node{
		"(":        (*parser).parenthesis,
		"{":        (*parser).braces,
		"~":        (*parser).complement,
		"-":        (*parser).negation,
		"#":        (*parser).size,
		"[]":       plain("[]", setValue, setFilter(func(*env) bitboard { return 0 })),
		"--":       func(p *parser, tok token) *node { return p.dash(tok, nil, tok) },
		"[x]":      func(p *parser, tok token) *node { return p.dash(tok, nil, tok) },
		"[forall]": (*parser).forAll,
	}

	define("not", (*parser).negated)
	define("true", plain("true", noValue, conditionFilter(func(*env) bool { return true })))
	define("false", plain("false", noValue, conditionFilter(func(*env) bool { return false })))
	define("abs", rootFunction("abs", func(n int) (int, bool) { return max(n, -n), true }))
	define("sqrt", rootFunction("sqrt", squareRoot))
	define("min", extremeOf)
	define("max", extremeOf)
}

// literal returns a filter with a text as its value.
func (p *parser) literal(text string) *node {
	n := p.newNode("text", textValue, buildLiteral)
	n.text = text
	return n
}

func buildLiteral(_ *compiler, n *node) filter {
	return textFilter(func(*env) (string, bool) { return n.text, true })
}

// literalNumber returns a filter with a number as its value.
func (p *parser) literalNumber(number int) *node {
	n := p.newNode("number", numberValue, buildNumber)
	n.number = number
	return n
}

func buildNumber(_ *compiler, n *node) filter {
	return numberFilter(func(*env) (int, bool) { return n.number, true })
}

// logic parses the right operand of "and" or "or".
func (p *parser) logic(_ token, left *node, symbol token) *node {
	start := p.tok
	right := p.filter(infixOperators[symbol.text].level + 1)
	p.rejectOldNumber(start, right)
	if left.name == symbol.text && !left.grouped {
		left.args = append(left.args, right)
		left.effects = left.effects || right.effects
		return left
	}
	return p.newNode(symbol.text, noValue, buildLogic, left, right)
}

func buildLogic(c *compiler, n *node) filter {
	filters := c.compileAll(n.args)
	if n.name == "or" {
		return conditionFilter(anyMatch(filters))
	}
	return undoing(n, conditionFilter(allMatch(filters)))
}

// allMatch returns a function that calls the filters in order until one does not match.
func allMatch(filters []filter) func(*env) bool {
	switch len(filters) {
	case 0:
		return func(*env) bool { return true }
	case 1:
		return filters[0].match
	case 2:
		first, second := filters[0].match, filters[1].match
		return func(e *env) bool { return first(e) && second(e) }
	}
	return func(e *env) bool {
		for i := range filters {
			if !filters[i].match(e) {
				return false
			}
		}
		return true
	}
}

// anyMatch returns a function that calls the filters in order until one matches.
func anyMatch(filters []filter) func(*env) bool {
	return func(e *env) bool {
		for i := range filters {
			if filters[i].match(e) {
				return true
			}
		}
		return false
	}
}

// negated parses the operand of "not".
func (p *parser) negated(token) *node {
	start := p.tok
	operand := p.filter(notLevel)
	p.rejectOldNumber(start, operand)
	return p.newNode("not", noValue, buildNot, operand)
}

func buildNot(c *compiler, n *node) filter {
	match := c.compile(n.args[0]).match
	return conditionFilter(func(e *env) bool {
		mark := len(e.effects)
		matched := match(e)
		e.effects = e.effects[:mark]
		return !matched
	})
}

// buildCompound compiles {...}. Its value is that of the last filter.
func buildCompound(c *compiler, n *node) filter {
	filters := c.compileAll(n.args)
	if n.kind == noValue {
		return undoing(n, conditionFilter(allMatch(filters)))
	}
	last := len(filters) - 1
	condition := allMatch(filters[:last])
	return undoing(n, filters[last].wrap(func(e *env, evaluate func(*env) bool) bool {
		return condition(e) && evaluate(e)
	}))
}

// undoing returns the filter with a rule: if it does not match, the comments that it
// made disappear.
func undoing(n *node, f filter) filter {
	if !n.effects {
		return f
	}
	return f.wrap(func(e *env, evaluate func(*env) bool) bool {
		mark := len(e.effects)
		if evaluate(e) {
			return true
		}
		e.effects = e.effects[:mark]
		return false
	})
}

// inclusion parses the right operand of "in".
func (p *parser) inclusion(_ token, left *node, _ token) *node {
	right := p.value(left.kind, inLevel+1)
	return p.newNode("in", noValue, buildInclusion, left, right)
}

func buildInclusion(c *compiler, n *node) filter {
	left, right := c.compile(n.args[0]), c.compile(n.args[1])
	if n.args[0].kind == setValue {
		return conditionFilter(func(e *env) bool {
			part, _ := left.set(e)
			whole, _ := right.set(e)
			return part&^whole == 0
		})
	}
	return conditionFilter(func(e *env) bool {
		part, ok := left.text(e)
		if !ok {
			return false
		}
		whole, ok := right.text(e)
		return ok && strings.Contains(whole, part)
	})
}

// comparisons contains the operators that compare two values. The function gets a number
// that is negative, zero, or positive if the left value is less, equal, or greater.
var comparisons = map[string]func(order int) bool{
	"<":  func(order int) bool { return order < 0 },
	"<=": func(order int) bool { return order <= 0 },
	">":  func(order int) bool { return order > 0 },
	">=": func(order int) bool { return order >= 0 },
	"==": func(order int) bool { return order == 0 },
	"!=": func(order int) bool { return order != 0 },
}

// infixComparison parses the right operand of a comparison. The operators are right
// associative, so 4 <= P < 7 is 4 <= (P < 7).
func (p *parser) infixComparison(start token, left *node, symbol token) *node {
	rightStart := p.tok
	right := p.filter(compareLevel)
	if symbol.text != "!=" {
		return p.compare(start, rightStart, symbol.text, left, right)
	}
	// This operator is an abbreviation, so it also matches if an operand has no value.
	return p.newNode("not", noValue, buildNot, p.compare(start, rightStart, "==", left, right))
}

// compare returns a comparison, which has the value of its left operand.
func (p *parser) compare(start, rightStart token, symbol string, left, right *node) *node {
	switch left.kind {
	case numberValue, setValue:
		p.require(rightStart, right, numberValue, setValue)
	case textValue, positionValue:
		p.require(rightStart, right, left.kind)
	default:
		p.require(start, left, numberValue, setValue, textValue, positionValue)
	}
	kind := left.kind
	if left.kind == setValue {
		kind = numberValue // the number of squares
		if right.kind == setValue && symbol == "==" {
			kind = noValue // the filter compares the squares, which can be none
		}
	}
	return p.newNode(symbol, kind, buildComparison, left, right)
}

func buildComparison(c *compiler, n *node) filter {
	left, right := n.args[0], n.args[1]
	l, r := c.compile(left), c.compile(right)
	accepts := comparisons[n.name]
	switch left.kind {
	case textValue:
		return textFilter(compareValues(l.text, r.text, strings.Compare, accepts))
	case positionValue:
		compare := func(a, b *position) int { return cmp.Compare(a.id, b.id) }
		position := compareValues(l.position, r.position, compare, accepts)
		return filter{position: position, match: matches(position)}
	}
	if n.kind == noValue {
		return conditionFilter(func(e *env) bool {
			a, _ := l.set(e)
			b, _ := r.set(e)
			return a == b
		})
	}
	return numberFilter(compareValues(sizeOf(l), sizeOf(r), cmp.Compare[int], accepts))
}

// compareValues returns the left value if both values exist and the comparison is true.
func compareValues[T any](left, right func(*env) (T, bool), compare func(a, b T) int, accepts func(int) bool) func(*env) (T, bool) {
	return func(e *env) (T, bool) {
		var none T
		a, ok := left(e)
		if !ok {
			return none, false
		}
		b, ok := right(e)
		if !ok || !accepts(compare(a, b)) {
			return none, false
		}
		return a, true
	}
}

// sizeOf returns the number of a filter: its value, or the size of its set. A set has a
// size even if the filter does not match.
func sizeOf(f filter) func(*env) (int, bool) {
	if f.set == nil {
		return f.number
	}
	return func(e *env) (int, bool) {
		set, _ := f.set(e)
		return set.count(), true
	}
}

// arithmetic parses the right operand of a calculation.
// arithmetic parses the right operand of a calculation, or of + between two texts. In
// int "32" + 1 and ascii 65 + "C", the sum is not a part of the argument of int or ascii.
func (p *parser) arithmetic(_ token, left *node, symbol token) *node {
	place := sum{symbol.pos, left.kind}
	if p.converts && p.mixed[place] {
		return nil
	}
	start := p.tok
	right := p.filter(infixOperators[symbol.text].level + 1)
	mixed := left.kind == textValue && right.kind == numberValue || left.kind == numberValue && right.kind == textValue
	if p.converts && mixed {
		if p.mixed == nil {
			p.mixed = map[sum]bool{}
		}
		p.mixed[place] = true
		return nil
	}
	p.require(start, right, left.kind)
	if left.kind == textValue {
		return p.newNode("join", textValue, buildJoin, left, right)
	}
	return p.newNode(symbol.text+" numbers", numberValue, buildArithmetic(calculations[symbol.text]), left, right)
}

// calculations returns false for a calculation without a result.
var calculations = map[string]func(a, b int) (int, bool){
	"+": func(a, b int) (int, bool) { return a + b, true },
	"-": func(a, b int) (int, bool) { return a - b, true },
	"*": func(a, b int) (int, bool) { return a * b, true },
	"/": func(a, b int) (int, bool) {
		if b == 0 {
			return 0, false
		}
		return a / b, true
	},
	"%": func(a, b int) (int, bool) {
		if b == 0 {
			return 0, false
		}
		return a % b, true
	},
}

func buildArithmetic(calculate func(a, b int) (int, bool)) func(*compiler, *node) filter {
	return func(c *compiler, n *node) filter {
		left, right := c.compile(n.args[0]).number, c.compile(n.args[1]).number
		return numberFilter(func(e *env) (int, bool) {
			a, ok := left(e)
			if !ok {
				return 0, false
			}
			b, ok := right(e)
			if !ok {
				return 0, false
			}
			return calculate(a, b)
		})
	}
}

func buildJoin(c *compiler, n *node) filter {
	left, right := c.compile(n.args[0]).text, c.compile(n.args[1]).text
	return textFilter(func(e *env) (string, bool) {
		a, ok := left(e)
		if !ok {
			return "", false
		}
		b, ok := right(e)
		return a + b, ok
	})
}

// numberFunction returns a filter that calculates a number from the number of another filter.
func (p *parser) numberFunction(name string, operand *node, calculate func(int) (int, bool)) *node {
	return p.newNode(name, numberValue, func(c *compiler, n *node) filter {
		number := c.compile(n.args[0]).number
		return numberFilter(func(e *env) (int, bool) {
			value, ok := number(e)
			if !ok {
				return 0, false
			}
			return calculate(value)
		})
	}, operand)
}

func rootFunction(name string, calculate func(int) (int, bool)) func(*parser, token) *node {
	return func(p *parser, _ token) *node {
		return p.numberFunction(name, p.value(numberValue, rootLevel), calculate)
	}
}

func (p *parser) negation(token) *node {
	return p.numberFunction("minus", p.value(numberValue, negateLevel), func(n int) (int, bool) { return -n, true })
}

// squareRoot returns the integer part of the square root.
func squareRoot(n int) (int, bool) {
	if n < 0 {
		return 0, false
	}
	low, high := 0, min(n, 3037000499) // the root of the greatest integer
	for low < high {
		middle := (low + high + 1) / 2
		if middle*middle <= n {
			low = middle
		} else {
			high = middle - 1
		}
	}
	return low, true
}

// extremeOf parses min(...) or max(...). An argument without a value does not count.
func extremeOf(p *parser, tok token) *node {
	args := p.list(tok)
	if len(args) == 0 || (args[0].kind != numberValue && args[0].kind != textValue) {
		p.fail(tok, "%q needs numbers or texts", tok.text)
	}
	for _, arg := range args {
		if arg.kind != args[0].kind {
			p.fail(tok, "the arguments of %q have different types", tok.text)
		}
	}
	return p.newNode(tok.text, args[0].kind, buildExtreme, args...)
}

func buildExtreme(c *compiler, n *node) filter {
	filters := c.compileAll(n.args)
	better := comparisons["<"]
	if n.name == "max" {
		better = comparisons[">"]
	}
	if n.kind == textValue {
		texts := make([]func(*env) (string, bool), len(filters))
		for i, f := range filters {
			texts[i] = f.text
		}
		return textFilter(extreme(texts, func(a, b string) bool { return better(strings.Compare(a, b)) }))
	}
	numbers := make([]func(*env) (int, bool), len(filters))
	for i, f := range filters {
		numbers[i] = f.number
	}
	return numberFilter(extreme(numbers, func(a, b int) bool { return better(cmp.Compare(a, b)) }))
}

func extreme[T any](values []func(*env) (T, bool), better func(a, b T) bool) func(*env) (T, bool) {
	return func(e *env) (T, bool) {
		var best T
		found := false
		for _, value := range values {
			if v, ok := value(e); ok && (!found || better(v, best)) {
				best, found = v, true
			}
		}
		return best, found
	}
}

// list parses arguments between parentheses, such as (a b c).
func (p *parser) list(tok token) []*node {
	if !p.tok.is("(") {
		p.unexpected(`"(" after ` + tok.text)
	}
	p.advance()
	var args []*node
	p.apart(func() {
		for !p.tok.is(")") {
			args = append(args, p.filter(lowest))
		}
	})
	p.expect(")")
	return args
}

// size parses the argument of #: a set, a text, or a dictionary.
func (p *parser) size(token) *node {
	if v := p.lookup(p.tok.text); p.tok.kind == nameToken && v != nil && v.dictionary != nil {
		p.advance()
		n := p.newNode("# of a dictionary", numberValue, buildDictionarySize)
		n.variable = v
		return n
	}
	start := p.tok
	operand := p.filter(measureLevel)
	p.require(start, operand, setValue, textValue)
	return p.newNode("#", numberValue, buildSize, operand)
}

func buildSize(c *compiler, n *node) filter {
	operand := c.compile(n.args[0])
	if operand.text != nil {
		return numberFilter(func(e *env) (int, bool) {
			text, ok := operand.text(e)
			return len(text), ok
		})
	}
	return numberFilter(sizeOf(operand))
}

// union parses the right operand of |.
func (p *parser) union(_ token, left *node, _ token) *node {
	right := p.value(setValue, unionLevel+1)
	return p.newNode("|", setValue, buildUnion, left, right)
}

func buildUnion(c *compiler, n *node) filter {
	left, right := c.compile(n.args[0]).set, c.compile(n.args[1]).set
	return setFilter(func(e *env) bitboard {
		a, _ := left(e)
		b, _ := right(e)
		return a | b
	})
}

// intersection parses the right operand of &. Two positions have the squares in common
// that have the same content.
func (p *parser) intersection(_ token, left *node, _ token) *node {
	right := p.value(left.kind, intersectLevel+1)
	return p.newNode("&", setValue, buildIntersection, left, right)
}

func buildIntersection(c *compiler, n *node) filter {
	left, right := c.compile(n.args[0]), c.compile(n.args[1])
	if n.args[0].kind == setValue {
		return setFilter(func(e *env) bitboard {
			a, _ := left.set(e)
			b, _ := right.set(e)
			return a & b
		})
	}
	return setFilter(func(e *env) bitboard {
		a, ok := left.position(e)
		if !ok {
			return 0
		}
		b, ok := right.position(e)
		if !ok {
			return 0
		}
		var same bitboard
		for content := range numPieces {
			same |= a.sets[content] & b.sets[content]
		}
		return same
	})
}

func (p *parser) complement(token) *node {
	return p.newNode("~", setValue, buildComplement, p.value(setValue, complementLevel))
}

func buildComplement(c *compiler, n *node) filter {
	set := c.compile(n.args[0]).set
	return setFilter(func(e *env) bitboard {
		b, _ := set(e)
		return ^b
	})
}
