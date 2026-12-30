// Package cql finds chess games with CQL, the Chess Query Language. It reads the language
// that https://gadycosteff.com/cql describes, version 6.2, with some filters of its own.
package cql

import (
	"math"
	"slices"
	"sync"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
)

// Query is a compiled CQL query. Several goroutines can use it at the same time, except
// if InOrder returns true.
type Query struct {
	options   header
	variables []*variable
	sorts     []*sorting
	nestBans  int // the number of paths with the word "nestban"
	splits    int // the number of places in the paths from which more than one way goes on

	ofGame   func(*env) bool // the part of the query that depends only on the tags, or nil
	body     func(*env) bool
	complete bool // look at all positions, because the query has other results than a match

	storesPositions bool // in variables, dictionaries, or lists of the paths

	pool   sync.Pool // of *env
	shared *env      // keeps the variables that hold their values between games
}

// header holds the parameters between "cql(" and ")".
type header struct {
	variations  bool
	matches     interval // the number of matching positions
	sorted      *sorting // by the number of matching positions, or nil
	games       interval // the numbers of the games
	results     []string
	silent      bool
	matchString string // the comment for each matching position
}

// interval is a range of numbers that includes both limits.
type interval struct {
	low, high int
}

func (i interval) contains(n int) bool { return n >= i.low && n <= i.high }

// value is the content of a variable. Only the field for the type of the variable has a
// meaning.
type value struct {
	bound    bool
	number   int // also the number of a piece
	set      bitboard
	text     string
	position *position
}

// env is the state of a query while it looks at a game.
type env struct {
	query    *Query
	tree     gameTree
	pos      *position // the current position
	values   []value   // of the variables, by index
	tables   []map[value]value
	wrapped  value // see wrapValue
	found    textMatch
	moved    movedSquares // what "from" and "to" are in the target of a move
	next     *position    // the next position of the line that a "line" filter looks at
	spare    []*position  // for the positions after possible moves, one for each move inside another
	possible int          // how many of them are in use
	path     pathStatus
	covered  []map[*position]*position // by "nestban" filter: the starts of the paths through a position
	seen     [][]int                   // by split of a path: the last search that came there, by position
	stamp    int                       // the number of the last search
	effects  []effect
	messages []string
	keys     []sortKey
}

// Result is what a query found in a game.
type Result struct {
	Matched  bool
	Messages []string // of the message filters, also for a game that does not match

	effects []effect
	keys    []value // of the "sort" filters
}

// compile completes the query. The parser has read the filter body.
func (q *Query) compile(body *node, p *parser) {
	c := &compiler{query: q}
	ofGame, ofPosition := p.splitGameConditions(body)
	if len(ofGame) > 0 {
		q.ofGame = allMatch(c.compileAll(ofGame))
	}
	q.body = undoing(body, conditionFilter(allMatch(c.compileAll(ofPosition)))).match
	if q.options.sorted != nil {
		q.sorts = append(q.sorts, q.options.sorted)
	}
	q.complete = p.output || p.keeps || len(q.sorts) > 0 || q.options.matches != interval{1, math.MaxInt} || q.options.matchString != ""
	q.storesPositions = q.nestBans > 0 || slices.ContainsFunc(q.variables, func(v *variable) bool {
		return v.kind == positionValue || v.dictionary != nil && (v.dictionary.key == positionValue || v.dictionary.value == positionValue)
	})
	if p.keeps {
		q.shared = q.newEnv()
	}
	q.pool.New = func() any { return q.newEnv() }
}

func (q *Query) newEnv() *env {
	e := &env{
		query: q, values: make([]value, len(q.variables)), tables: make([]map[value]value, len(q.variables)),
		seen: make([][]int, q.splits),
	}
	for range q.nestBans {
		e.covered = append(e.covered, map[*position]*position{})
	}
	for i, v := range q.variables {
		e.values[i].bound = v.keep
		if v.dictionary != nil {
			e.tables[i] = map[value]value{}
		}
	}
	return e
}

// InOrder reports whether the query must see all games in the order of the input, one
// after the other, because it keeps values from game to game.
func (q *Query) InOrder() bool { return q.shared != nil }

// Match looks for the query in a game. It does not change the game.
func (q *Query) Match(game *chess.Game) Result {
	e := q.shared
	if e == nil {
		e = q.pool.Get().(*env) //nolint:errcheck,forcetypeassert // the pool holds nothing else
		defer q.pool.Put(e)
	}
	return e.match(game)
}

func (e *env) match(game *chess.Game) Result {
	q := e.query
	e.reset(game)
	if !q.options.games.contains(game.Number) || (q.options.results != nil && !slices.Contains(q.options.results, game.Result())) {
		return Result{}
	}
	if q.ofGame != nil && !q.ofGame(e) {
		return Result{Messages: e.messages}
	}

	e.tree.load(game, q.options.variations)
	if q.options.variations {
		e.tree.loadAll(true)
	}
	matches := 0
	for i := 0; i < len(e.tree.positions) || e.tree.extend() != nil; i++ {
		e.pos = &e.tree.positions[i]
		if !q.body(e) {
			continue
		}
		if matches++; !q.complete {
			break
		}
		if q.options.matchString != "" {
			e.effects = append(e.effects, effect{kind: addComment, move: e.pos.source, text: q.options.matchString})
		}
	}

	if !q.options.matches.contains(matches) {
		return Result{Messages: e.messages}
	}
	if q.options.sorted != nil {
		e.keys[len(e.keys)-1].value = value{bound: true, number: matches}
	}
	return e.result()
}

// reset prepares the state for a game.
func (e *env) reset(game *chess.Game) {
	e.tree.game = game
	for i, v := range e.query.variables {
		if !v.keep {
			e.values[i] = value{}
			clear(e.tables[i])
		}
	}
	e.found = textMatch{}
	e.moved, e.next, e.path = movedSquares{}, nil, pathStatus{}
	for _, starts := range e.covered {
		clear(starts)
	}
	e.effects = e.effects[:0]
	e.messages = nil
	e.keys = slices.Grow(e.keys[:0], len(e.query.sorts))[:len(e.query.sorts)]
	clear(e.keys)
}

// childOf returns the position after the first move from p, or nil.
func (e *env) childOf(p *position) *position {
	if p.child == nil && p == &e.tree.positions[len(e.tree.positions)-1] {
		return e.tree.extend()
	}
	return p.child
}

// place is what an evaluation at another position changes.
type place struct {
	pos, next *position
	moved     movedSquares
}

// enter makes p the current position. The caller must call leave with the result.
func (e *env) enter(p *position) place {
	old := place{e.pos, e.next, e.moved}
	e.pos, e.next, e.moved = p, nil, movedSquares{}
	return old
}

func (e *env) leave(old place) { e.pos, e.next, e.moved = old.pos, old.next, old.moved }

// splitGameConditions separates the filters that have the same result at all positions
// of a game.
func (p *parser) splitGameConditions(body *node) (ofGame, ofPosition []*node) {
	filters := []*node{body}
	if (body.name == "{}" || body.name == "and") && len(body.args) > 0 {
		filters = body.args
	}
	for i, n := range filters {
		if n.effects && (p.output || p.keeps) {
			return ofGame, append(ofPosition, filters[i:]...) // the filters after n do not prevent the effect
		}
		if p.dependsOnlyOnGame(n) {
			ofGame = append(ofGame, n)
		} else {
			ofPosition = append(ofPosition, n)
		}
	}
	return ofGame, ofPosition
}

// gameFilters contains the names of the nodes whose value depends only on the game, if
// this is also true for all their arguments.
var gameFilters = map[string]bool{}

func (p *parser) dependsOnlyOnGame(n *node) bool {
	if n == nil {
		return true
	}
	if !gameFilters[n.name] || n.name == "~~" && p.usesGroups {
		return false
	}
	return !slices.ContainsFunc(n.args, func(arg *node) bool { return !p.dependsOnlyOnGame(arg) })
}

func init() {
	for _, name := range []string{
		"number", "text", "and", "or", "not", "{}", "true", "false", "join", "abs", "sqrt", "minus", "min", "max", "#",
		"+ numbers", "- numbers", "* numbers", "/ numbers", "% numbers", "~~", "in",
		"tag", "result", "elo", "player", "year", "gamenumber",
	} {
		gameFilters[name] = true
	}
	for symbol := range comparisons {
		gameFilters[symbol] = true
	}
}

// parseHeader parses "cql(...)".
func (p *parser) parseHeader() {
	p.advance()
	p.expect("(")
	options := &p.query.options
	for !p.accept(")") {
		tok := p.tok
		if tok.kind != nameToken {
			p.unexpected("a parameter of the header")
		}
		p.advance()
		switch tok.text {
		case "input", "output":
			p.skipFileName()
		case "matchcount":
			options.matches = p.headerRange()
		case "sort":
			p.expectName("matchcount")
			options.matches, options.sorted = p.headerRange(), &sorting{kind: numberValue}
		case "gamenumber":
			options.games = p.headerRange()
		case "result":
			options.results = append(options.results, p.resultText())
		case "variations":
			options.variations = true
		case "silent":
			options.silent = true
		case "quiet": // the program never adds comments that the query does not ask for
		case "matchstring":
			if p.tok.kind != stringToken {
				p.unexpected("a text in quotes")
			}
			options.matchString = p.tok.text
			p.advance()
		default:
			p.fail(tok, "unknown parameter %q in the header", tok.text)
		}
	}
}

// skipFileName skips the name of a file, which can be without quotes, such as games.pgn.
func (p *parser) skipFileName() {
	if p.tok.kind == stringToken {
		p.advance()
		return
	}
	rest := p.lex.text[p.tok.pos:]
	length := leadingBytes(rest, func(c byte) bool { return c > ' ' && c != ')' && c != '(' })
	if length == 0 {
		p.unexpected("the name of a file")
	}
	p.reset(p.tok.pos + length)
}

// headerRange parses one or two numbers.
func (p *parser) headerRange() interval {
	number := func() int {
		n := p.tok.number
		if p.tok.kind != numberToken {
			p.unexpected("a number")
		}
		p.advance()
		return n
	}
	start := p.tok
	low := number()
	if p.tok.kind != numberToken {
		return interval{low, low}
	}
	high := number()
	if high < low {
		p.fail(start, "the range %d %d ends before it starts", low, high)
	}
	return interval{low, high}
}
