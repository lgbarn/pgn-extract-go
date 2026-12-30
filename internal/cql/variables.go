package cql

import (
	"cmp"
	"slices"
	"strings"
)

// variable is a variable or a dictionary of a query.
type variable struct {
	name       string
	index      int
	kind       valueKind // noValue until the query gives the variable a value
	piece      bool      // the variable holds a piece, and its value is the square of the piece
	keep       bool      // the variable keeps its value between games
	shown      bool      // the program prints the value after the last game
	atomic     bool      // a path that does not match restores the value
	dictionary *dictionaryType
}

// dictionaryType holds the types of a dictionary. They are noValue until the query uses them.
type dictionaryType struct {
	key, value valueKind
	guessed    bool // the query uses a value before it assigns one
}

// function is a part of the query text with a name and parameters.
type function struct {
	name       string
	parameters []string
	body       int  // the offset after "{"
	active     bool // the parser reads a call of the function
}

// assignments contains the operators that change a variable.
var assignments = map[string]bool{"=": true, "=?": true, "+=": true, "-=": true, "*=": true, "/=": true, "%=": true}

func init() {
	define("function", parseFunction)
	define("if", parseIf)
	define("while", parseWhile)
	define("loop", func(p *parser, _ token) *node {
		return p.newNode("loop", noValue, buildLoop, p.filter(lowest))
	})
	define("isbound", func(p *parser, _ token) *node { return p.boundTest(true) })
	define("isunbound", func(p *parser, _ token) *node { return p.boundTest(false) })
	define("unbind", parseUnbind)
	define("atomic", func(p *parser, tok token) *node {
		v, n := p.firstAssignment(tok)
		v.atomic = true
		return n
	})
	define("persistent", parsePersistent)
	define("local", func(p *parser, _ token) *node {
		p.expectName("dictionary")
		return p.declareDictionary(false)
	})
	define("dictionary", func(p *parser, _ token) *node { return p.declareDictionary(true) })
	define("piece", func(p *parser, _ token) *node {
		if p.tok.kind == designatorToken || p.tok.is("?") {
			return p.oldPiece()
		}
		return p.wordIteration(true)
	})
	define("square", func(p *parser, _ token) *node { return p.wordIteration(false) })
}

// lookup returns the variable that a name stands for, or nil.
func (p *parser) lookup(name string) *variable {
	if len(p.arguments) > 0 {
		if v := p.arguments[len(p.arguments)-1][name]; v != nil {
			return v
		}
	}
	return p.names.variables[name]
}

// declare returns the variable with a name. It makes a new one if there is none.
func (p *parser) declare(name string) *variable {
	v := p.lookup(name)
	if v == nil {
		v = p.newVariable(name)
		p.names.variables[name] = v
	}
	return v
}

func (p *parser) newVariable(name string) *variable {
	v := &variable{name: name, index: len(p.query.variables)}
	p.query.variables = append(p.query.variables, v)
	return v
}

// setKind gives a variable its type. A variable cannot change its type.
func (p *parser) setKind(tok token, v *variable, kind valueKind, piece bool) {
	if v.dictionary != nil {
		p.fail(tok, "%q is a dictionary", v.name)
	}
	if v.kind != noValue && (v.kind != kind || v.piece != piece) {
		p.fail(tok, "the variable %q already holds %s", v.name, v.description())
	}
	v.kind, v.piece = kind, piece
}

func (v *variable) description() string {
	if v.piece {
		return "a piece"
	}
	return v.kind.String()
}

// reference returns a filter with the value of a variable.
func (p *parser) reference(v *variable) *node {
	n := p.newNode("variable", v.kind, buildReference)
	n.variable = v
	return n
}

func buildReference(_ *compiler, n *node) filter {
	i := n.variable.index
	if n.variable.piece {
		return setFilter(func(e *env) bitboard { return e.pos.places[e.values[i].number].set() })
	}
	return valueFilter(n.kind, func(e *env) (value, bool) { return e.values[i], e.values[i].bound })
}

// valueFilter returns a filter whose value has a type that is known only here.
func valueFilter(kind valueKind, get func(*env) (value, bool)) filter {
	switch kind {
	case numberValue:
		return numberFilter(func(e *env) (int, bool) {
			v, ok := get(e)
			return v.number, ok
		})
	case textValue:
		return textFilter(func(e *env) (string, bool) {
			v, ok := get(e)
			return v.text, ok
		})
	case positionValue:
		return positionFilter(func(e *env) *position {
			v, _ := get(e)
			return v.position
		})
	default:
		return setFilter(func(e *env) bitboard {
			v, _ := get(e)
			return v.set
		})
	}
}

// valueOf returns the function that puts the value of a filter into the right field. A
// set always has a value.
func valueOf(kind valueKind, f filter) func(*env) (value, bool) {
	switch kind {
	case numberValue:
		return func(e *env) (value, bool) {
			number, ok := f.number(e)
			return value{bound: true, number: number}, ok
		}
	case textValue:
		return func(e *env) (value, bool) {
			text, ok := f.text(e)
			return value{bound: true, text: text}, ok
		}
	case positionValue:
		return func(e *env) (value, bool) {
			position, ok := f.position(e)
			return value{bound: true, position: position}, ok
		}
	default:
		return func(e *env) (value, bool) {
			set, _ := f.set(e)
			return value{bound: true, set: set}, true
		}
	}
}

// variable parses a filter that starts with the name of a variable.
func (p *parser) variable(tok token, v *variable) *node {
	if v.dictionary != nil {
		return p.entry(tok, v)
	}
	switch {
	case p.tok.is("[element]"):
		return p.symbolIteration(tok, false, false)
	case p.tok.is("=") && p.inDash:
	case p.tok.kind == symbolToken && assignments[p.tok.text]:
		return p.assignment(tok, v)
	case v.kind == textValue && p.startsIndex() && p.isAdjacent():
		return p.partOfVariable(v)
	}
	if v.kind == noValue {
		p.fail(tok, "the variable %q has no value yet", v.name)
	}
	return p.reference(v)
}

// startsIndex reports whether the text continues with "[", which can also be the start
// of a longer token such as [x] or [a2].
func (p *parser) startsIndex() bool {
	return p.tok.pos < len(p.lex.text) && p.lex.text[p.tok.pos] == '['
}

// definition parses the first use of a variable, such as x=R. It returns nil if the text
// after the name is not a definition.
func (p *parser) definition(tok token) *node {
	switch {
	case p.tok.is("[element]"):
		return p.symbolIteration(tok, false, false)
	case p.tok.is("=") && !p.inDash, p.tok.is("=?"):
		return p.assignment(tok, nil)
	}
	return nil
}

// assignment parses an operator such as = or += and the new value. The variable is nil
// if the query has not used it before, so its new value cannot depend on it.
func (p *parser) assignment(tok token, v *variable) *node {
	operator := p.tok
	p.advance()
	start := p.tok
	operand := p.filter(rootLevel)
	p.require(start, operand, numberValue, setValue, textValue, positionValue)
	if v == nil {
		v = p.declare(tok.text)
	}
	if operator.is("=") || operator.is("=?") {
		return p.assign(tok, v, operand, operator.is("=?"))
	}

	if v.kind == noValue {
		p.fail(tok, "the variable %q has no value yet", v.name)
	}
	if v.kind != numberValue && (v.kind != textValue || !operator.is("+=")) {
		p.fail(operator, "the operator %s does not work with the variable %q, which is %s", operator.text, v.name, v.description())
	}
	p.require(start, operand, v.kind)
	n := p.newNode(operator.text, v.kind, buildChange, operand)
	n.variable = v
	n.effects = true
	return n
}

// assign returns a filter that gives a variable the value of another filter. If a set
// must have a square, the filter does not match for an empty set.
func (p *parser) assign(tok token, v *variable, operand *node, needsSquare bool) *node {
	p.setKind(tok, v, operand.kind, false)
	n := p.newNode("=", v.kind, buildAssign, operand)
	if needsSquare {
		n.name = "=?"
	}
	n.variable = v
	n.effects = true
	return n
}

func buildAssign(c *compiler, n *node) filter {
	i := n.variable.index
	get := valueOf(n.args[0].kind, c.compile(n.args[0]))
	needsSquare := n.name == "=?" && n.kind == setValue
	set := func(e *env) (value, bool) {
		v, ok := get(e)
		if !ok || needsSquare && v.set == 0 {
			return value{}, false
		}
		e.values[i] = v
		return v, true
	}
	f := valueFilter(n.kind, set)
	f.match = matches(set)
	if n.kind == setValue {
		f.set = func(e *env) (bitboard, bool) {
			v, ok := set(e)
			return v.set, ok
		}
	}
	return f
}

// buildChange compiles an operator such as +=.
func buildChange(c *compiler, n *node) filter {
	i := n.variable.index
	operand := c.compile(n.args[0])
	if n.kind == textValue {
		return textFilter(func(e *env) (string, bool) {
			v := &e.values[i]
			added, ok := operand.text(e)
			if !ok || !v.bound {
				return "", false
			}
			v.text += added
			return v.text, true
		})
	}
	calculate := calculations[strings.TrimSuffix(n.name, "=")]
	return numberFilter(func(e *env) (int, bool) {
		v := &e.values[i]
		other, ok := operand.number(e)
		if !ok || !v.bound {
			return 0, false
		}
		result, ok := calculate(v.number, other)
		if ok {
			v.number = result
		}
		return result, ok
	})
}

// firstAssignment parses the first use of a variable after a word such as "atomic".
func (p *parser) firstAssignment(tok token) (*variable, *node) {
	name := p.tok
	if name.kind != nameToken {
		p.unexpected("the name of a variable")
	}
	if p.lookup(name.text) != nil {
		p.fail(name, "%q must come before the first use of the variable %q", tok.text, name.text)
	}
	p.advance()
	if !p.tok.is("=") {
		p.unexpected(`"="`)
	}
	n := p.assignment(name, nil)
	return n.variable, n
}

// parsePersistent parses "persistent x = 1", "persistent x += 1", or the same with "quiet".
func parsePersistent(p *parser, tok token) *node {
	quiet := p.acceptName("quiet")
	name := p.tok
	if name.kind != nameToken {
		p.unexpected("the name of a variable")
	}
	if p.lookup(name.text) != nil {
		p.fail(name, "%q must come before the first use of the variable %q", tok.text, name.text)
	}
	p.advance()
	if !assignments[p.tok.text] || p.tok.kind != symbolToken {
		p.unexpected("an assignment")
	}

	// The type of the value is the type of the variable, so parse the value first.
	operator := p.tok
	p.advance()
	start := p.tok
	kind := p.filter(rootLevel).kind
	p.require(start, &node{kind: kind}, numberValue, textValue, setValue)
	p.reset(operator.pos)

	v := p.declare(name.text)
	v.kind, v.keep, v.shown = kind, true, !quiet
	p.keeps = true
	return p.assignment(name, v)
}

// boundTest parses the name after "isbound" or "isunbound".
func (p *parser) boundTest(want bool) *node {
	if p.tok.kind != nameToken {
		p.unexpected("the name of a variable")
	}
	v := p.declare(p.tok.text)
	p.advance()
	name := "isunbound"
	if want {
		name = "isbound"
	}
	n := p.newNode(name, noValue, func(_ *compiler, n *node) filter {
		i := n.variable.index
		return conditionFilter(func(e *env) bool { return e.values[i].bound == want })
	})
	n.variable = v
	return n
}

// parseUnbind parses the name of a variable, of a dictionary, or an entry of a dictionary.
func parseUnbind(p *parser, _ token) *node {
	if p.tok.kind != nameToken {
		p.unexpected("the name of a variable")
	}
	v := p.declare(p.tok.text)
	p.advance()
	n := p.newNode("unbind", noValue, func(_ *compiler, n *node) filter {
		i := n.variable.index
		return conditionFilter(func(e *env) bool {
			e.values[i] = value{}
			if e.tables[i] != nil {
				clear(e.tables[i])
			}
			return true
		})
	})
	if v.dictionary != nil && p.startsIndex() {
		n = p.newNode("unbind entry", noValue, func(c *compiler, n *node) filter {
			i := n.variable.index
			key := valueOf(n.args[0].kind, c.compile(n.args[0]))
			return conditionFilter(func(e *env) bool {
				k, ok := key(e)
				if ok {
					delete(e.tables[i], k)
				}
				return ok
			})
		}, p.key(v))
	}
	n.variable = v
	n.effects = true
	return n
}

// The rest of this file is about dictionaries, iterations, functions, and conditions.

// declareDictionary parses the name after "dictionary". The first entry can follow it.
func (p *parser) declareDictionary(keep bool) *node {
	name := p.tok
	if name.kind != nameToken {
		p.unexpected("the name of a dictionary")
	}
	if v := p.lookup(name.text); v == nil {
		v = p.declare(name.text)
		v.dictionary = &dictionaryType{}
		v.keep = keep
		p.keeps = p.keeps || keep
	} else if v.dictionary == nil {
		p.fail(name, "the variable %q is not a dictionary", name.text)
	}
	p.advance()
	if p.startsIndex() {
		return p.entry(name, p.lookup(name.text))
	}
	return p.newNode("true", noValue, always(conditionFilter(func(*env) bool { return true })))
}

// key parses the text between [ and ] after the name of a dictionary.
func (p *parser) key(v *variable) *node {
	p.reset(p.tok.pos + 1)
	var key *node
	start := p.tok
	p.apart(func() { key = p.filter(lowest) })
	p.require(start, key, numberValue, setValue, textValue, positionValue)
	p.expect("]")
	p.unify(start, v, &v.dictionary.key, key.kind)
	return key
}

// unify checks or sets a type of a dictionary.
func (p *parser) unify(tok token, v *variable, known *valueKind, kind valueKind) {
	if *known != noValue && *known != kind {
		p.fail(tok, "the dictionary %q needs %s here, not %s", v.name, *known, kind)
	}
	if kind == positionValue && v.keep {
		p.fail(tok, "only a local dictionary can hold positions")
	}
	*known = kind
}

// entry parses an entry of a dictionary, or an assignment to it.
func (p *parser) entry(tok token, v *variable) *node {
	if p.tok.is("[element]") {
		p.unexpected(`"["`)
	}
	if !p.startsIndex() {
		p.fail(tok, "the dictionary %q needs a key, such as %s[1]", v.name, v.name)
	}
	key := p.key(v)
	if p.tok.is("=") && !p.inDash {
		p.advance()
		start := p.tok
		operand := p.filter(rootLevel)
		p.require(start, operand, numberValue, setValue, textValue, positionValue)
		if _, known := p.types[v.name]; v.dictionary.guessed && !known && v.dictionary.value != operand.kind {
			panic(wrongType{v.name, operand.kind})
		}
		p.unify(start, v, &v.dictionary.value, operand.kind)
		n := p.newNode("entry=", noValue, buildEntryAssign, key, operand)
		n.variable = v
		n.effects = true
		return n
	}
	if v.dictionary.value == noValue {
		v.dictionary.guessed = true
		v.dictionary.value = textValue
		if kind, known := p.types[v.name]; known {
			v.dictionary.value = kind
		}
	}
	n := p.newNode("entry", v.dictionary.value, buildEntry, key)
	n.variable = v
	return n
}

func buildEntryAssign(c *compiler, n *node) filter {
	i := n.variable.index
	key := valueOf(n.args[0].kind, c.compile(n.args[0]))
	operand := valueOf(n.args[1].kind, c.compile(n.args[1]))
	keep := n.variable.keep
	return conditionFilter(func(e *env) bool {
		k, ok := key(e)
		if !ok {
			return false
		}
		v, ok := operand(e)
		if ok {
			if keep {
				// A text of a game can be a part of a larger text, which stays in memory with it
				k.text, v.text = strings.Clone(k.text), strings.Clone(v.text)
			}
			e.tables[i][k] = v
		}
		return ok
	})
}

func buildEntry(c *compiler, n *node) filter {
	i := n.variable.index
	key := valueOf(n.args[0].kind, c.compile(n.args[0]))
	get := func(e *env) (value, bool) {
		k, ok := key(e)
		if !ok {
			return value{}, false
		}
		v, ok := e.tables[i][k]
		return v, ok
	}
	f := valueFilter(n.kind, get)
	f.match = matches(get)
	return f
}

func buildDictionarySize(_ *compiler, n *node) filter {
	i := n.variable.index
	return numberFilter(func(e *env) (int, bool) { return len(e.tables[i]), true })
}

// wordIteration parses "x in S F" or "all x in S F" after "piece" or "square".
// It also parses the assignment "piece x=S".
func (p *parser) wordIteration(piece bool) *node {
	all := p.acceptName("all")
	name := p.tok
	if name.kind != nameToken {
		p.unexpected("a piece or the name of a variable")
	}
	p.advance()
	if piece && !all && p.tok.is("=") {
		return p.pieceAssignment(name)
	}
	p.expectName("in")
	return p.iteration(name, piece, all)
}

// symbolIteration parses the text after the name in x[element]S F.
func (p *parser) symbolIteration(name token, piece, all bool) *node {
	p.expect("[element]")
	if v := p.lookup(p.tok.text); p.tok.kind == nameToken && v != nil && v.dictionary != nil {
		p.advance()
		return p.keyIteration(name, v)
	}
	return p.iteration(name, piece, all)
}

// forAll parses the text after [forall]: the name of a variable, or [Aa] and the name of
// a piece variable, and then the rest of the iteration.
func (p *parser) forAll(token) *node {
	piece := p.tok.kind == designatorToken && isPieceMark(p.tok)
	if piece {
		p.advance()
	}
	name := p.tok
	if name.kind != nameToken {
		p.unexpected("the name of a variable")
	}
	p.advance()
	return p.symbolIteration(name, piece, true)
}

// isPieceMark reports whether a designator can come before the name of a piece variable.
// The official documentation uses both [Aa] and A for that.
func isPieceMark(tok token) bool {
	return tok.squares == nil && (tok.pieces == anyPiece || tok.pieces == whitePieces)
}

// markedPiece parses the text after [Aa] if it is a part of [Aa]x[element]S F or of
// [Aa]x=S. Otherwise, it returns nil.
func (p *parser) markedPiece(mark token) *node {
	name := p.tok
	if !isPieceMark(mark) || name.kind != nameToken || !p.isAdjacent() {
		return nil
	}
	p.advance()
	switch {
	case p.tok.is("[element]"):
		return p.symbolIteration(name, true, false)
	case p.tok.is("=") && !p.inDash:
		return p.pieceAssignment(name)
	}
	p.reset(name.pos)
	return nil
}

// iteration parses the squares and the filter of an iteration.
func (p *parser) iteration(name token, piece, all bool) *node {
	domain := p.value(setValue, measureLevel)
	v := p.declare(name.text)
	p.setKind(name, v, setValue, piece)
	body := p.filter(lowest)
	kind := setValue
	if all {
		kind = noValue
	}
	n := p.newNode("iteration", kind, buildIteration, domain, body)
	n.variable = v
	return n
}

func buildIteration(c *compiler, n *node) filter {
	domain, body := c.compile(n.args[0]).set, c.compile(n.args[1]).match
	i, piece := n.variable.index, n.variable.piece

	// each calls the function with the squares for which the filter matches, or does not.
	each := func(e *env, visit func(s square, matched bool) bool) {
		squares, _ := domain(e)
		if piece {
			squares &= e.pos.occupied()
		}
		pos := e.pos
		for ; squares != 0; squares &= squares - 1 {
			s := squares.first()
			if piece {
				e.values[i] = value{bound: true, number: int(pos.ids[s])}
			} else {
				e.values[i] = value{bound: true, set: s.set()}
			}
			if !visit(s, body(e)) {
				return
			}
		}
	}
	if n.kind == noValue {
		return conditionFilter(func(e *env) bool {
			all := true
			each(e, func(_ square, matched bool) bool {
				all = matched
				return all
			})
			return all
		})
	}

	f := setFilter(func(e *env) bitboard {
		var found bitboard
		each(e, func(s square, matched bool) bool {
			if matched {
				found |= s.set()
			}
			return true
		})
		return found
	})
	if !n.args[1].effects {
		f.match = func(e *env) bool {
			found := false
			each(e, func(_ square, matched bool) bool {
				found = matched
				return !found
			})
			return found
		}
	}
	return f
}

// pieceAssignment parses the text after the name in "piece x=S".
func (p *parser) pieceAssignment(name token) *node {
	p.expect("=")
	operand := p.value(setValue, measureLevel)
	v := p.declare(name.text)
	p.setKind(name, v, setValue, true)
	n := p.newNode("piece=", setValue, func(c *compiler, n *node) filter {
		i := n.variable.index
		set := c.compile(n.args[0]).set
		return setFilter(func(e *env) bitboard {
			b, _ := set(e)
			s, ok := b.single()
			if !ok || e.pos.board[s] == empty {
				return 0
			}
			e.values[i] = value{bound: true, number: int(e.pos.ids[s])}
			return b
		})
	}, operand)
	n.variable = v
	n.effects = true
	return n
}

// keyIteration parses the filter that is evaluated for each key of a dictionary.
func (p *parser) keyIteration(name token, dictionary *variable) *node {
	kind := dictionary.dictionary.key
	if kind == noValue {
		p.fail(name, "the dictionary %q has no entries before this place of the query", dictionary.name)
	}
	v := p.declare(name.text)
	p.setKind(name, v, kind, false)
	n := p.newNode("key iteration", noValue, func(c *compiler, n *node) filter {
		table, body := n.number, c.compile(n.args[0]).match
		i := n.variable.index
		return conditionFilter(func(e *env) bool {
			found := false
			for _, key := range sortedKeys(e.tables[table]) {
				e.values[i] = key
				found = body(e) || found
			}
			return found
		})
	}, p.filter(lowest))
	n.variable = v
	n.number = dictionary.index
	return n
}

// sortedKeys returns the keys of a dictionary in an order that does not change.
func sortedKeys(table map[value]value) []value {
	keys := make([]value, 0, len(table))
	for key := range table {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b value) int {
		if a.position != nil && b.position != nil {
			return cmp.Compare(a.position.id, b.position.id)
		}
		return cmp.Or(cmp.Compare(a.number, b.number), cmp.Compare(a.set, b.set), strings.Compare(a.text, b.text))
	})
	return keys
}

// parseFunction parses a definition. The parser reads the body again for each call.
func parseFunction(p *parser, _ token) *node {
	name := p.tok
	if name.kind != nameToken {
		p.unexpected("the name of a function")
	}
	if p.lookup(name.text) != nil || p.names.functions[name.text] != nil {
		p.fail(name, "the name %q already has a meaning", name.text)
	}
	if b, ok := builtins[name.text]; ok && !b.own {
		p.fail(name, "%q is a filter of CQL, so a function cannot have this name", name.text)
	}
	p.advance()
	f := &function{name: name.text}
	p.expect("(")
	for !p.accept(")") {
		if p.tok.kind != nameToken {
			p.unexpected("the name of a parameter")
		}
		f.parameters = append(f.parameters, p.tok.text)
		p.advance()
	}
	if !p.tok.is("{") {
		p.unexpected(`"{"`)
	}
	f.body = p.tok.end
	for open := 0; ; p.advance() {
		if p.tok.is("{") {
			open++
		} else if p.tok.is("}") {
			open--
		}
		if p.tok.kind == endToken {
			p.unexpected(`"}"`)
		}
		if open == 0 {
			break
		}
	}
	p.advance()
	p.names.functions[f.name] = f
	return p.newNode("true", noValue, always(conditionFilter(func(*env) bool { return true })))
}

// call parses the arguments of a function, and then the body of the function.
func (p *parser) call(tok token, f *function) *node {
	if f.active {
		p.fail(tok, "the function %q calls itself", f.name)
	}
	if !p.tok.is("(") {
		p.unexpected(`"(" after the name of the function`)
	}
	p.advance()

	names := map[string]*variable{}
	var filters []*node
	count := 0
	p.apart(func() {
		for !p.tok.is(")") {
			start := p.tok
			arg := p.filter(lowest)
			if count++; count > len(f.parameters) {
				continue
			}
			name := f.parameters[count-1]
			if arg.name == "variable" && !arg.grouped {
				names[name] = arg.variable
				continue
			}
			p.require(start, arg, numberValue, setValue, textValue, positionValue)
			v := p.newVariable(name)
			names[name] = v
			filters = append(filters, p.assign(start, v, arg, false))
		}
	})
	if count != len(f.parameters) {
		p.fail(tok, "the function %q takes %d arguments, got %d", f.name, len(f.parameters), count)
	}

	after, mixed := p.tok.end, p.mixed
	p.arguments = append(p.arguments, names)
	f.active = true
	p.mixed = nil // the arguments of another call can have other types
	p.reset(f.body)
	filters = append(filters, p.braces(tok))
	f.active = false
	p.arguments = p.arguments[:len(p.arguments)-1]
	p.mixed = mixed
	p.reset(after)
	n := p.newNode("{}", filters[len(filters)-1].kind, buildCompound, filters...)
	n.grouped = true
	return n
}

// parseIf parses "if condition filter else filter", where the last part is optional.
func parseIf(p *parser, _ token) *node {
	condition := p.filter(lowest)
	p.acceptName("then")
	consequent := p.filter(lowest)
	if !p.acceptName("else") {
		return p.newNode("if", noValue, buildIf, condition, consequent)
	}
	alternative := p.filter(lowest)
	kind := noValue
	if consequent.kind == alternative.kind {
		kind = consequent.kind
	}
	return p.newNode("if", kind, buildIf, condition, consequent, alternative)
}

func buildIf(c *compiler, n *node) filter {
	condition, first := c.compile(n.args[0]).match, c.compile(n.args[1])
	if len(n.args) == 2 {
		return conditionFilter(func(e *env) bool { return !condition(e) || first.match(e) })
	}
	second := c.compile(n.args[2])
	return filter{
		match: func(e *env) bool {
			if condition(e) {
				return first.match(e)
			}
			return second.match(e)
		},
		number:   choose(condition, first.number, second.number),
		text:     choose(condition, first.text, second.text),
		position: choose(condition, first.position, second.position),
		set:      choose(condition, first.set, second.set),
	}
}

func choose[T any](condition func(*env) bool, first, second func(*env) (T, bool)) func(*env) (T, bool) {
	if first == nil || second == nil {
		return nil
	}
	return func(e *env) (T, bool) {
		if condition(e) {
			return first(e)
		}
		return second(e)
	}
}

// parseWhile parses "while (condition) filter". If the condition is a search with a
// regular expression, the filter is evaluated for each text that it finds.
func parseWhile(p *parser, _ token) *node {
	if !p.tok.is("(") {
		p.unexpected(`"("`)
	}
	p.advance()
	var condition *node
	p.apart(func() { condition = p.filter(lowest) })
	p.expect(")")
	body := p.filter(lowest)
	if condition.name == "~~" {
		return p.newNode("while ~~", noValue, buildSearchLoop, condition, body)
	}
	return p.newNode("while", noValue, func(c *compiler, n *node) filter {
		condition, body := c.compile(n.args[0]).match, c.compile(n.args[1]).match
		return conditionFilter(func(e *env) bool {
			for condition(e) {
				body(e)
			}
			return true
		})
	}, condition, body)
}

func buildLoop(c *compiler, n *node) filter {
	body := c.compile(n.args[0]).match
	return conditionFilter(func(e *env) bool {
		matched := false
		for body(e) {
			matched = true
		}
		return matched
	})
}
