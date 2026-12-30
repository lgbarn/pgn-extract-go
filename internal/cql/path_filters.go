package cql

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// pathOptions holds the words between "path" or "line" and the first constituent.
type pathOptions struct {
	backward     bool // a line goes to the start of the game
	primary      bool // only first moves
	secondary    bool // only moves that start a variation
	capture      bool // captures of the pieces in focus count as their moves
	singleColor  bool // only positions with the same side to move as the first one
	firstMatch   bool // do not look for a longer sequence
	lastPosition bool // the value is the last position
	nestBan      bool // no start in a sequence that matched earlier
	keepAll      bool // the comments of all sequences with the best value stay
	verbose      bool // add a comment to each move
	piecePath    bool // add a comment with the squares of the pieces in focus
	title        string

	ban int // the index in env.covered
}

// pathStatus is what filters such as pathcount show: the path around the filter, or the
// last path that matched.
type pathStatus struct {
	start, end *position
	count      int
	inside     bool // the filter is a part of the path
}

func init() {
	define("path", parsePath)
	define("line", parseLine)
	define("consecutivemoves", parseConsecutiveMoves)
	definePosition("pathstart", func(e *env) *position { return e.path.start })
	definePosition("pathlastposition", func(e *env) *position { return e.path.end })
	defineNumber("pathcount", func(e *env) (int, bool) { return e.path.count, e.path.start != nil })
	defineNumber("pathcountunfocused", func(e *env) (int, bool) {
		status, last := e.path, e.path.end
		if status.inside {
			last = e.pos
		}
		if status.start == nil || last == nil {
			return 0, false
		}
		return last.ply - status.start.ply - status.count, true
	})
}

// The names of the nodes that only a path or a line contains.
const (
	chainName  = "chain"
	repeatName = "repeat"
)

// The order of the arguments of a path node. The constituents follow them. A line has
// two numbers in place of the first two.
const (
	pathFocus = iota
	pathMax
	pathBody

	lineLow  = pathFocus
	lineHigh = pathMax
)

// The order of the arguments of a repeat node.
const (
	repeatLow = iota
	repeatHigh
	repeatBody
)

// parsePath parses "path", its parameters, and its constituents.
func parsePath(p *parser, tok token) *node {
	options := &pathOptions{}
	var focus, maximum *node
	flags := map[string]*bool{
		"primary": &options.primary, "verbose": &options.verbose, "keepallbest": &options.keepAll,
		"piecepath": &options.piecePath, "nestban": &options.nestBan, "firstmatch": &options.firstMatch,
		"lastposition": &options.lastPosition, "quiet": new(bool),
	}
	p.apart(func() {
		for p.tok.kind == nameToken {
			switch flag := flags[p.tok.text]; {
			case flag != nil:
				p.advance()
				*flag = true
			case focus == nil && p.acceptName("focus"):
				options.capture = p.acceptName("capture")
				focus = p.value(setValue, lowest)
			case maximum == nil && p.acceptName("max"):
				maximum = p.value(numberValue, lowest)
			case p.acceptName("title"):
				if p.tok.kind != stringToken {
					p.unexpected("a text in quotes")
				}
				options.title = p.tok.text
				p.advance()
			default:
				return
			}
		}
	})
	if options.piecePath && focus == nil {
		p.fail(tok, "the word \"piecepath\" needs the word \"focus\" and the pieces")
	}

	moves := p.moves
	args := append([]*node{pathFocus: focus, pathMax: maximum}, p.steps()...)
	p.moves = moves // a path around this one does not make these moves
	if len(args) == pathBody {
		p.unexpected("a move or a filter for the path")
	}
	n := p.newPath("path", options, args)
	n.effects = n.effects || options.verbose || options.piecePath
	p.output = p.output || options.verbose || options.piecePath
	return n
}

func (p *parser) newPath(name string, options *pathOptions, args []*node) *node {
	kind := numberValue
	if options.lastPosition {
		kind = positionValue
	}
	if options.nestBan {
		options.ban = p.query.nestBans
		p.query.nestBans++
	}
	n := p.newNode(name, kind, buildPath, args...)
	n.path = options
	return n
}

// steps parses the constituents of a path up to a token that cannot start a filter. An
// empty line ends a path that is not in parentheses.
func (p *parser) steps() []*node {
	repeats, inPath := p.repeats, p.inPath
	p.repeats, p.inPath = true, true
	defer func() { p.repeats, p.inPath = repeats, inPath }()

	var parts []*node
	for p.startsFilter() && (len(parts) == 0 || !p.tok.blank) {
		parts = append(parts, p.step())
		if low, high, ok := p.repetition(); ok {
			parts = p.repeatStep(parts, low, high)
		}
	}
	return parts
}

// step parses a move, a filter, or a chain in parentheses.
func (p *parser) step() *node {
	if !p.tok.is("(") {
		start, moves := p.tok, p.moves
		n := p.condition()
		p.checkStep(start, n, moves)
		return n
	}
	return p.chain(func() []*node {
		parts := p.steps()
		for p.tok.blank && p.startsFilter() { // an empty line does not end a chain
			parts = append(parts, p.steps()...)
		}
		return parts
	})
}

// checkStep reports an error if a move is a part of another filter. In a path, it would
// not be clear whether the path makes the move.
func (p *parser) checkStep(start token, n *node, moves int) {
	if n.name != moveName && p.moves != moves {
		p.fail(start, "a move of a path stands alone; if it is a part of a filter, put the filter in braces, such as {legal --e4}")
	}
}

// startsFilter reports whether the current token can be the first one of a filter.
func (p *parser) startsFilter() bool {
	switch p.tok.kind {
	case endToken, invalidToken:
		return false
	case symbolToken:
		return prefixSymbols[p.tok.text] != nil
	case nameToken:
		_, isOperator := infixOperators[p.tok.text]
		return !isOperator && p.tok.text != "then" && p.tok.text != "else"
	}
	return true
}

// chain parses the text from "(" to ")", which the function reads: some constituents,
// or only a filter with operators after it, such as (A&~to)->k.
func (p *parser) chain(parse func() []*node) *node {
	defer p.nest()()
	start, moves := p.tok, p.moves
	p.advance()
	if p.tok.isName("and") || p.tok.isName("or") || p.tok.kind == symbolToken && comparisons[p.tok.text] != nil {
		return p.operators(start, p.parenthesis(start), lowest)
	}
	parts := parse()
	if len(parts) == 0 {
		p.unexpected("a filter")
	}
	p.expect(")")
	if first := parts[0]; len(parts) == 1 && first.name != repeatName && first.name != chainName && first.name != moveName {
		grouped := *first
		grouped.grouped = true
		n := p.operators(start, &grouped, lowest)
		p.checkStep(start, n, moves)
		return n
	}
	return p.newNode(chainName, noValue, nil, parts...)
}

var repeatPattern = regexp.MustCompile(`^\{\s*(?:(\+)|(\*)|([0-9]+)\s*(?:(,)\s*|\s+)([0-9]+)|([0-9]+)\s*(,?)|,\s*([0-9]+))\s*\}`)

// maxRepeats limits the numbers between { and }.
const maxRepeats = 1000

// repetition parses a sign such as *, + or {2,5} after a constituent.
func (p *parser) repetition() (low, high int, ok bool) {
	switch {
	case p.accept("*"):
		return 0, math.MaxInt, true
	case p.accept("+"):
		return 1, math.MaxInt, true
	case p.accept("?"):
		return 0, 1, true
	case !p.tok.is("{"):
		return 0, 0, false
	}
	match := repeatPattern.FindStringSubmatch(p.lex.text[p.tok.pos:])
	if match == nil {
		return 0, 0, false
	}
	start := p.tok
	number := func(digits string) int {
		n, err := strconv.Atoi(digits)
		if err != nil || n > maxRepeats {
			p.fail(start, "a path cannot repeat a part more than %d times; use * for any number", maxRepeats)
		}
		return n
	}
	switch {
	case match[1] != "":
		low, high = 1, math.MaxInt
	case match[2] != "":
		low, high = 0, math.MaxInt
	case match[3] != "":
		low, high = number(match[3]), number(match[5])
	case match[8] != "":
		low, high = 0, number(match[8])
	case match[7] != "":
		low, high = number(match[6]), math.MaxInt
	default:
		low = number(match[6])
		high = low
	}
	if high < low {
		p.fail(start, "the range %d %d ends before it starts", low, high)
	}
	p.reset(start.pos + len(match[0]))
	return low, high, true
}

// repeatStep replaces the constituents to which a repetition applies: the last move and
// the filters after it, or a chain with a move.
func (p *parser) repeatStep(parts []*node, low, high int) []*node {
	first := len(parts) - 1
	for first >= 0 && !hasMove(parts[first]) {
		first--
	}
	if first < 0 || parts[first].name != moveName && (first < len(parts)-1 || parts[first].name != chainName) {
		p.fail(p.tok, "a repetition such as + must follow a move, the filters after a move, or a group with a move")
	}
	return append(parts[:first:first], p.newRepeat(low, high, parts[first:]))
}

func hasMove(n *node) bool {
	return n.name == moveName || (n.name == chainName || n.name == repeatName) && slices.ContainsFunc(n.args, hasMove)
}

func (p *parser) newRepeat(low, high int, body []*node) *node {
	args := make([]*node, 0, repeatBody+len(body))
	args = append(args, p.literalNumber(low), p.literalNumber(high))
	return p.newNode(repeatName, noValue, nil, append(args, body...)...)
}

// parseLine parses "line", its parameters, and the filters between its arrows.
func parseLine(p *parser, _ token) *node {
	options := &pathOptions{}
	flags := map[string]*bool{
		"firstmatch": &options.firstMatch, "lastposition": &options.lastPosition, "singlecolor": &options.singleColor,
		"quiet": new(bool), "nestban": &options.nestBan, "primary": &options.primary, "secondary": &options.secondary,
	}
	var low, high *node
	for !p.tok.is("-->") && !p.tok.is("<--") {
		if flag := flags[p.tok.text]; flag != nil && p.tok.kind == nameToken {
			p.advance()
			*flag = true
			continue
		}
		if low == nil {
			if low, high = p.optionalRange(); low != nil {
				continue
			}
		}
		p.unexpected(`"-->" or "<--"`)
	}
	options.backward = p.tok.is("<--")
	arrow := p.tok.text
	p.advance()
	args := append([]*node{lineLow: low, lineHigh: high}, p.places(arrow)...)
	return p.newPath("line", options, args)
}

// places parses the filters between the arrows of a line.
func (p *parser) places(arrow string) []*node {
	repeats, inPath := p.repeats, p.inPath
	p.repeats, p.inPath = true, false
	defer func() { p.repeats, p.inPath = repeats, inPath }()

	var parts []*node
	for len(parts) == 0 || p.accept(arrow) {
		var part *node
		if p.tok.is("(") {
			part = p.chain(func() []*node { return p.places(arrow) })
		} else {
			part = p.condition()
		}
		if low, high, ok := p.repetition(); ok {
			part = p.newRepeat(low, high, []*node{part})
		}
		parts = append(parts, part)
	}
	return parts
}

// The kinds of steps of a path.
type stepKind uint8

const (
	moveStep   stepKind = iota // go to the position after a move
	filterStep                 // test the current position
	placeStep                  // test the current position of a line, and go to the next one
	splitStep                  // try the rest of the path from the next step, and from the other one
	endStep
)

// pathStep is a part of a compiled path. The numbers of the steps are their indexes.
type pathStep struct {
	kind  stepKind
	next  int
	other int
	mark  int // the number of a split
	test  moveTest
	match func(*env) bool
}

// pathFilter is the compiled form of a path or a line.
type pathFilter struct {
	*pathOptions
	isLine bool // the parts are positions, not moves
	steps  []pathStep
	focus  func(*env) (bitboard, bool) // nil for all pieces
	value  func(*env) (int, bool)      // what the path makes as great as possible, or nil for its length
	varies bool                        // the path changes variables, so the same place can have another result
	atomic []int                       // the variables that get their old value after a failure
}

// maxPathSteps limits the size of a path after its repetitions.
const maxPathSteps = 100000

func buildPath(c *compiler, n *node) filter {
	f := &pathFilter{pathOptions: n.path, isLine: n.name == "line"}
	limits := func(*env) (int, int, bool) { return math.MinInt, math.MaxInt, true }
	if f.isLine {
		limits = c.limits(n.args[lineLow], n.args[lineHigh], 1, math.MaxInt)
	} else {
		if n.args[pathFocus] != nil {
			f.focus = c.compile(n.args[pathFocus]).set
		}
		if n.args[pathMax] != nil {
			f.value = c.compile(n.args[pathMax]).number
		}
	}
	for _, arg := range n.args[pathBody:] {
		f.varies = f.varies || arg.changesVariable()
	}
	for i, v := range c.query.variables {
		if v.atomic {
			f.atomic = append(f.atomic, i)
		}
	}
	f.addSteps(c, n.args[pathBody:])
	f.steps = append(f.steps, pathStep{kind: endStep})

	find := func(e *env) (outcome, bool) {
		best, ok := f.find(e)
		low, high, valid := limits(e)
		return best, ok && valid && best.value >= low && best.value <= high
	}
	if f.lastPosition {
		return positionFilter(func(e *env) *position {
			best, ok := find(e)
			if !ok {
				return nil
			}
			return best.end
		})
	}
	return numberFilter(func(e *env) (int, bool) {
		best, ok := find(e)
		return best.value, ok
	})
}

// changesVariable reports whether an evaluation of the filter can change a variable.
func (n *node) changesVariable() bool {
	return n != nil && (n.effects && n.variable != nil || slices.ContainsFunc(n.args, (*node).changesVariable))
}

// addSteps compiles constituents. Each step leads to the one that follows it.
func (f *pathFilter) addSteps(c *compiler, parts []*node) {
	for _, part := range parts {
		if len(f.steps) > maxPathSteps {
			panic(syntaxError{message: "the path has too many repetitions"})
		}
		step := pathStep{next: len(f.steps) + 1}
		switch {
		case part.name == chainName:
			f.addSteps(c, part.args)
			continue
		case part.name == repeatName:
			f.addRepeat(c, part)
			continue
		case f.isLine:
			step.kind, step.match = placeStep, c.compile(part).match
		case part.name == moveName:
			step.kind, step.test = moveStep, c.moveTest(part)
		default:
			step.kind, step.match = filterStep, c.compile(part).match
		}
		f.steps = append(f.steps, step)
	}
}

// addRepeat compiles a repetition. The steps of the minimum number come first, and then
// either a loop or one optional copy for each other number.
func (f *pathFilter) addRepeat(c *compiler, n *node) {
	low, high, body := n.args[repeatLow].number, n.args[repeatHigh].number, n.args[repeatBody:]
	for range low {
		f.addSteps(c, body)
	}
	split := func() int {
		f.steps = append(f.steps, pathStep{kind: splitStep, next: len(f.steps) + 1, mark: c.query.splits})
		c.query.splits++
		return len(f.steps) - 1
	}
	if high == math.MaxInt {
		start := split()
		f.addSteps(c, body)
		f.steps = append(f.steps, pathStep{kind: splitStep, next: start, other: start, mark: -1})
		f.steps[start].other = len(f.steps)
		return
	}
	var starts []int
	for range high - low {
		starts = append(starts, split())
		f.addSteps(c, body)
	}
	for _, start := range starts {
		f.steps[start].other = len(f.steps)
	}
}

// outcome describes a sequence of moves or positions that matches.
type outcome struct {
	value   int
	count   int
	end     *position
	route   []*position // the positions after the moves of a path, or those of a line
	effects []effect
	atomic  []value
}

// pathRun is one search for the best sequence from a start position.
type pathRun struct {
	*pathFilter
	e       *env
	start   *position
	focused uint64 // the numbers of the pieces in focus, as bits
	mark    int    // the number of effects before the path
	count   int
	last    *position   // of a line: the last position that belongs to it
	route   []*position // as in outcome
	found   bool
	best    outcome
	stamp   int
}

// find looks for the best sequence that starts at the current position.
func (f *pathFilter) find(e *env) (outcome, bool) {
	r := pathRun{pathFilter: f, e: e, start: e.pos, mark: len(e.effects)}
	if f.nestBan {
		if start := e.covered[f.ban][e.pos]; start != nil && start != e.pos {
			return outcome{}, false
		}
	}
	if f.focus != nil {
		squares, _ := f.focus(e)
		for squares &= e.pos.occupied(); squares != 0; squares &= squares - 1 {
			r.focused |= 1 << (e.pos.ids[squares.first()] - 1)
		}
		if r.focused == 0 {
			return outcome{}, false
		}
	}

	status := e.path
	atomic := r.atomicValues()
	e.stamp++
	r.stamp = e.stamp
	e.path = pathStatus{start: e.pos, end: status.end, inside: true}
	old := e.enter(e.pos)
	r.run(0, e.pos)
	e.leave(old)
	e.path = status
	e.effects = e.effects[:r.mark]
	if !r.found {
		r.restoreAtomic(atomic)
		return outcome{}, false
	}

	r.restoreAtomic(r.best.atomic)
	e.effects = append(e.effects, r.best.effects...)
	if !status.inside {
		e.path = pathStatus{start: e.pos, end: r.best.end, count: r.best.count}
	}
	if f.nestBan {
		r.cover(e.covered[f.ban])
	}
	r.annotate()
	return r.best, true
}

// cover records the positions of the best sequence, where no other one can start. A path
// can start where another one ends.
func (r *pathRun) cover(starts map[*position]*position) {
	if r.isLine {
		for _, p := range r.best.route {
			starts[p] = r.start
		}
		return
	}
	if r.best.end == r.start {
		return
	}
	for p := r.best.end.parent; p != r.start; p = p.parent {
		starts[p] = r.start
	}
}

func (r *pathRun) atomicValues() []value {
	if len(r.atomic) == 0 {
		return nil
	}
	values := make([]value, len(r.atomic))
	for i, index := range r.atomic {
		values[i] = r.e.values[index]
	}
	return values
}

func (r *pathRun) restoreAtomic(values []value) {
	for i, index := range r.atomic {
		r.e.values[index] = values[i]
	}
}

// run follows the steps from a position. It returns false if the search is complete. In
// a line, p is nil after the end of the game.
func (r *pathRun) run(step int, p *position) bool {
	e := r.e
	for {
		s := &r.steps[step]
		switch s.kind {
		case filterStep:
			if !s.match(e) {
				return true
			}
			step = s.next
		case moveStep:
			return r.move(s, p)
		case placeStep:
			return r.place(s, p)
		case endStep:
			return r.finish(p)
		case splitStep:
			if s.mark < 0 {
				step = s.next
				continue
			}
			if !r.visit(s, p) {
				return true
			}
			mark, atomic, moved := len(e.effects), r.atomicValues(), e.moved
			if !r.run(s.next, p) {
				return false
			}
			e.effects = e.effects[:mark]
			r.restoreAtomic(atomic)
			e.pos, e.moved = p, moved
			if !r.varies {
				step = s.other
				continue
			}
			more := r.run(s.other, p)
			r.leave(s, p)
			return more
		}
	}
}

// seenAt returns the place that holds the stamp of the last search that came to a split
// at a position.
func (r *pathRun) seenAt(s *pathStep, p *position) *int {
	id := 0 // after the end of a line
	if p != nil {
		id = p.id + 1
	}
	seen := &r.e.seen[s.mark]
	if missing := id + 1 - len(*seen); missing > 0 {
		*seen = append(*seen, make([]int, missing+64)...)
	}
	return &(*seen)[id]
}

// visit reports whether the search has not been at the split at this position.
func (r *pathRun) visit(s *pathStep, p *position) bool {
	seen := r.seenAt(s, p)
	if *seen == r.stamp {
		return false
	}
	*seen = r.stamp
	return true
}

func (r *pathRun) leave(s *pathStep, p *position) { *r.seenAt(s, p) = 0 }

// move tries the moves from a position. If a move is not in focus, it tries the ones
// after it, but the first move of a path must be in focus.
func (r *pathRun) move(s *pathStep, p *position) bool {
	e := r.e
	child := e.childOf(p)
	if child == nil {
		return true
	}
	e.pos, e.moved = p, movedSquares{}
	wanted := s.test.at(e)
	for ; child != nil; child = child.sibling {
		if r.primary && child.isSecondary() {
			continue
		}
		focus := r.focusSquares(child)
		if focus == 0 {
			if r.count > 0 && !r.move(s, child) {
				return false
			}
			continue
		}
		inFocus := wanted
		if child.last.isCastling() {
			inFocus.left &= focus
		}
		if inFocus.accepts(&child.last) && !r.follow(s, child, &inFocus) {
			return false
		}
	}
	return true
}

// follow continues the path at the position after a move.
func (r *pathRun) follow(s *pathStep, child *position, wanted *wantedMoves) bool {
	e := r.e
	mark, atomic := len(e.effects), r.atomicValues()
	e.pos, e.moved = child, movedSquares{}
	if child.last.isCastling() {
		e.moved = child.last.squares(wanted.left, wanted.right)
	}
	r.count++
	e.path.count = r.count
	r.route = append(r.route, child)
	more := r.run(s.next, child)
	r.route = r.route[:len(r.route)-1]
	r.count--
	e.path.count = r.count
	e.effects = e.effects[:mark]
	r.restoreAtomic(atomic)
	return more
}

// focusSquares returns the squares from which the last move of a position moved pieces
// in focus. The set is not empty if a piece in focus was captured, and that counts.
func (r *pathRun) focusSquares(p *position) bitboard {
	if r.focus == nil {
		return allSquares
	}
	before, last := p.parent, &p.last
	isFocused := func(s square) bool {
		return s != noSquare && before.ids[s] != 0 && r.focused>>(before.ids[s]-1)&1 != 0
	}
	if r.capture && isFocused(last.captured) {
		return allSquares
	}
	var squares bitboard
	if isFocused(last.from) {
		squares |= last.from.set()
	}
	if isFocused(last.rookFrom) {
		squares |= last.rookFrom.set()
	}
	return squares
}

// place tests a position of a line, and goes to the next one. If the game has more than
// one next move, each of them is a different line, and the filters see only its move.
func (r *pathRun) place(s *pathStep, p *position) bool {
	if p == nil {
		return true
	}
	last := r.last
	r.last = p
	r.count++
	r.route = append(r.route, p)
	defer func() {
		r.last = last
		r.count--
		r.route = r.route[:len(r.route)-1]
	}()

	if r.backward {
		return r.toNext(s, p, nil, p.parent)
	}
	isLast := true
	for next := r.e.childOf(p); next != nil; next = next.sibling {
		if secondary := next.isSecondary(); r.primary && secondary || r.secondary && !secondary {
			continue
		}
		isLast = false
		if !r.toNext(s, p, next, next) {
			return false
		}
	}
	return !isLast || r.toNext(s, p, nil, nil)
}

// toNext evaluates the filter of a line at p, where move filters see only the given
// child, and continues at the next position.
func (r *pathRun) toNext(s *pathStep, p, child, next *position) bool {
	e := r.e
	mark, atomic := len(e.effects), r.atomicValues()
	e.pos, e.next, e.moved = p, child, movedSquares{}
	more := !s.match(e) || r.run(s.next, r.skip(next))
	e.effects = e.effects[:mark]
	r.restoreAtomic(atomic)
	return more
}

// skip returns the first position from p on that has the right side to move.
func (r *pathRun) skip(p *position) *position {
	for r.singleColor && p != nil && p.turn != r.start.turn {
		if r.backward {
			p = p.parent
		} else {
			p = r.e.childOf(p)
		}
	}
	return p
}

// finish compares a complete sequence with the best one.
func (r *pathRun) finish(p *position) bool {
	e := r.e
	value := r.count
	if r.value != nil {
		var ok bool
		if value, ok = r.value(e); !ok {
			return true
		}
	}
	if r.last != nil {
		p = r.last
	}
	if r.found && value <= r.best.value {
		if value == r.best.value && r.keepAll {
			r.best.effects = append(r.best.effects, e.effects[r.mark:]...)
		}
		return true
	}
	r.found = true
	r.best = outcome{value: value, count: r.count, end: p, effects: slices.Clone(e.effects[r.mark:]), atomic: r.atomicValues()}
	if r.nestBan || r.verbose || r.piecePath {
		r.best.route = slices.Clone(r.route)
	}
	return !r.firstMatch
}

// annotate adds the comments that the words "verbose" and "piecepath" ask for.
func (r *pathRun) annotate() {
	comment := func(p *position, text string) {
		r.e.effects = append(r.e.effects, effect{kind: addComment, move: p.gameMove(), text: strings.TrimSpace(r.title + text)})
	}
	if r.piecePath {
		var routes []string
		for squares := r.start.occupied(); squares != 0; squares &= squares - 1 {
			s := squares.first()
			id := r.start.ids[s]
			if r.focused>>(id-1)&1 == 0 {
				continue
			}
			route := string(r.start.board[s].letter()) + s.String()
			for _, p := range r.best.route {
				if place := p.places[id]; place != noSquare && place != s {
					route += "-" + place.String()
					s = place
				}
			}
			if s != squares.first() {
				routes = append(routes, route)
			}
		}
		comment(r.start, " Focus path: "+strings.Join(routes, " "))
	}
	if r.verbose {
		name := ": move "
		if r.title == "" {
			name = "path: move "
		}
		for i, p := range r.best.route {
			comment(p, name+strconv.Itoa(i+1)+" of "+strconv.Itoa(len(r.best.route)))
		}
	}
}

// parseConsecutiveMoves parses consecutivemoves(x y).
func parseConsecutiveMoves(p *parser, tok token) *node {
	p.acceptName("quiet")
	low, high := p.optionalRange()
	if p.acceptName("quiet") && low == nil {
		low, high = p.optionalRange()
	}
	args := p.list(tok)
	if len(args) != 2 || args[0].kind != positionValue || args[1].kind != positionValue {
		p.fail(tok, "%q takes two positions, such as %s(source target)", tok.text, tok.text)
	}
	return p.newNode("consecutivemoves", numberValue, func(c *compiler, n *node) filter {
		first, second := c.compile(n.args[0]).position, c.compile(n.args[1]).position
		limits := c.limits(n.args[2], n.args[3], math.MinInt, math.MaxInt)
		return numberFilter(func(e *env) (int, bool) {
			a, _ := first(e)
			b, _ := second(e)
			low, high, ok := limits(e)
			if a == nil || b == nil || !ok {
				return 0, false
			}
			length := commonMoves(a, b)
			return length, length >= low && length <= high
		})
	}, args[0], args[1], low, high)
}

// commonMoves returns the length of the longest sequence of moves that is a part of the
// way to a and of the way to b, after the last position before both.
func commonMoves(a, b *position) int {
	start := commonAncestor(a, b)
	longest := 0
	for ; a != start; a = a.parent {
		for q := b; q != start; q = q.parent {
			length := 0
			for x, y := a, q; x != start && y != start && x.last == y.last; x, y = x.parent, y.parent {
				length++
			}
			longest = max(longest, length)
		}
	}
	return longest
}
