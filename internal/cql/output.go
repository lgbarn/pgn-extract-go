package cql

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
)

// effectKind is the type of a change that a query asks for.
type effectKind uint8

const (
	addComment effectKind = iota
	removeComments
	setTag
)

// effect is a change of a game. The caller makes it only if the game matches.
type effect struct {
	kind effectKind
	move *chess.Move // the comments are after this move, or before the first move if it is nil
	name string      // of a tag
	text string
}

// sorting is a "sort" filter. The games with the best values come first.
type sorting struct {
	name      string // the text that explains the value, or ""
	ascending bool
	quiet     bool
	kind      valueKind
}

// sortKey is the best value of a "sort" filter in a game, with the effects of the
// evaluation that had this value.
type sortKey struct {
	value   value
	effects []effect
}

func init() {
	define("comment", func(p *parser, tok token) *node { return p.comment(p.textList(tok)) })
	define("message", func(p *parser, tok token) *node {
		quiet := p.acceptName("quiet")
		n := p.newNode("message", noValue, func(c *compiler, n *node) filter {
			text := c.texts(n.args)
			return conditionFilter(func(e *env) bool {
				e.report(text(e), n.option)
				return true
			})
		}, p.textList(tok)...)
		n.option = quiet
		return p.withOutput(n)
	})
	define("assert", func(p *parser, tok token) *node {
		line := 1 + strings.Count(p.lex.text[:tok.pos], "\n")
		n := p.newNode("assert", noValue, func(c *compiler, n *node) filter {
			match := c.compile(n.args[0]).match
			return conditionFilter(func(e *env) bool {
				if match(e) {
					return true
				}
				e.report(fmt.Sprintf("the assertion in line %d of the query is false", n.number), false)
				return false
			})
		}, p.filter(lowest))
		n.number = line
		return p.withOutput(n)
	})
	define("removecomment", func(p *parser, _ token) *node {
		return p.withOutput(p.newNode("removecomment", noValue, always(conditionFilter(func(e *env) bool {
			e.effects = append(e.effects, effect{kind: removeComments, move: e.pos.gameMove()})
			return true
		}))))
	})
	define("settag", parseSetTag)
	define("sort", parseSort)
}

// withOutput marks a filter that writes something.
func (p *parser) withOutput(n *node) *node {
	n.effects = true
	p.output = true
	return n
}

// report adds a message, which usually names the game and the position.
func (e *env) report(text string, quiet bool) {
	if !quiet {
		text = "game " + strconv.Itoa(e.tree.game.Number) + ", " + e.pos.String() + ": " + text
	}
	e.messages = append(e.messages, text)
}

// comment returns the filter that adds a comment to the current position.
func (p *parser) comment(args []*node) *node {
	return p.withOutput(p.newNode("comment", noValue, func(c *compiler, n *node) filter {
		text := c.texts(n.args)
		return conditionFilter(func(e *env) bool {
			e.effects = append(e.effects, effect{kind: addComment, move: e.pos.gameMove(), text: text(e)})
			return true
		})
	}, args...))
}

// remark parses /// and the arguments of the comment, which end with the line.
func (p *parser) remark() *node {
	text, start := p.lex.text, p.tok.end
	end := start + lineLength(text[start:])
	p.lex.text = text[:end]
	p.reset(start)
	var args []*node
	p.apart(func() {
		p.listed = true
		for p.tok.kind != endToken {
			args = append(args, p.filter(lowest))
		}
	})
	p.lex.text = text
	p.reset(end)
	return p.comment(args)
}

// isStandardTag reports whether a query must not change a tag.
func isStandardTag(name string) bool {
	return strings.HasPrefix(name, "White") || strings.HasPrefix(name, "Black") ||
		slices.Contains([]string{"Event", "Site", "Date", "ECO", "FEN", "Round", "Result", "EventDate", "SetUp"}, name)
}

var tagNamePattern = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

// parseSetTag parses settag("Name" value).
func parseSetTag(p *parser, tok token) *node {
	if !p.tok.is("(") {
		p.unexpected(`"("`)
	}
	p.advance()
	name := p.tok
	if name.kind != stringToken || name.text == "" {
		p.unexpected("a tag in quotes")
	}
	if !tagNamePattern.MatchString(name.text) {
		p.fail(name, "the name of a tag can have only letters, digits, and _, not %q", name.text)
	}
	if isStandardTag(name.text) {
		p.fail(name, "%q cannot change the tag %q", tok.text, name.text)
	}
	p.advance()
	var text *node
	p.apart(func() { text = p.filter(lowest) })
	p.expect(")")
	n := p.newNode("settag", noValue, func(c *compiler, n *node) filter {
		name, match, text := n.text, c.compile(n.args[0]).match, c.textOf(n.args[0])
		if n.args[0].kind == noValue || n.args[0].kind == setValue {
			match = func(*env) bool { return true }
		}
		return conditionFilter(func(e *env) bool {
			if !match(e) {
				return false
			}
			e.effects = append(e.effects, effect{kind: setTag, name: name, text: text(e)})
			return true
		})
	}, text)
	n.text = name.text
	return p.withOutput(n)
}

// parseSort parses sort min quiet "text" F, where only F is necessary.
func parseSort(p *parser, _ token) *node {
	s := &sorting{}
	for {
		if p.acceptName("min") {
			s.ascending = true
		} else if p.acceptName("quiet") {
			s.quiet = true
		} else {
			break
		}
	}
	if p.tok.kind == stringToken {
		s.name = p.tok.text
		p.advance()
	}
	start := p.tok
	operand := p.filter(lowest)
	p.require(start, operand, numberValue, setValue, textValue)
	s.kind = operand.kind
	if s.kind == setValue {
		s.kind = numberValue
	}

	index := slices.IndexFunc(p.query.sorts, func(other *sorting) bool { return s.name != "" && *other == *s })
	if index < 0 {
		index = len(p.query.sorts)
		p.query.sorts = append(p.query.sorts, s)
	}
	n := p.newNode("sort", s.kind, buildSort, operand)
	n.number = index
	n.effects = true
	return n
}

func buildSort(c *compiler, n *node) filter {
	index := n.number
	s := c.query.sorts[index]
	operand := c.compile(n.args[0])
	get := valueOf(textValue, operand)
	if n.kind == numberValue {
		get = valueOf(numberValue, filter{number: sizeOf(operand)})
	}
	return valueFilter(n.kind, func(e *env) (value, bool) {
		mark := len(e.effects)
		v, ok := get(e)
		if key := &e.keys[index]; ok && (!key.value.bound || s.compare(v, key.value) < 0) {
			key.value = v
			key.effects = slices.Clone(e.effects[mark:])
		}
		e.effects = e.effects[:mark]
		return v, ok
	})
}

// compare returns a negative number if a comes before b.
func (s *sorting) compare(a, b value) int {
	if !a.bound || !b.bound {
		return cmp.Compare(boolNumber(b.bound), boolNumber(a.bound)) // no value is the worst one
	}
	order := cmp.Or(cmp.Compare(a.number, b.number), strings.Compare(a.text, b.text))
	if s.ascending {
		return order
	}
	return -order
}

func boolNumber(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Sorts reports whether the query sorts the games that match.
func (q *Query) Sorts() bool { return len(q.sorts) > 0 }

// Compare returns a negative number if the game with result a comes before the game with
// result b, a positive number if it comes after it, and otherwise 0.
func (q *Query) Compare(a, b Result) int {
	key := func(r Result, i int) value {
		if i < len(r.keys) {
			return r.keys[i]
		}
		return value{} // the game did not match
	}
	for i, s := range q.sorts {
		if order := s.compare(key(a, i), key(b, i)); order != 0 {
			return order
		}
	}
	return 0
}

// result collects what the query found in a game that matches.
func (e *env) result() Result {
	result := Result{Matched: true, Messages: e.messages, effects: slices.Clone(e.effects)}
	var explanations []effect
	for i, s := range e.query.sorts {
		v := e.keys[i].value
		result.keys = append(result.keys, v)
		result.effects = append(result.effects, e.keys[i].effects...)
		if v.bound && s.name != "" && !s.quiet {
			text := v.text
			if s.kind == numberValue {
				text = strconv.Itoa(v.number)
			}
			explanations = append(explanations, effect{kind: addComment, text: s.name + ": " + text})
		}
	}
	result.effects = append(explanations, result.effects...)
	if e.query.options.silent {
		result.effects = slices.DeleteFunc(result.effects, func(change effect) bool { return change.kind == addComment })
	}
	return result
}

// Annotate adds the comments and the tags of the query to the game of the result.
func (r Result) Annotate(game *chess.Game) {
	for _, change := range r.effects {
		switch {
		case change.kind == setTag:
			game.SetTag(change.name, change.text)
		case change.kind == removeComments && change.move == nil:
			game.PrefixComment = nil
		case change.kind == removeComments:
			change.move.Comments = nil
			for _, nag := range change.move.NAGs {
				nag.Comments = nil
			}
			for _, variation := range change.move.Variations {
				variation.SuffixComment = nil
			}
		}
	}
	added := map[effect]bool{}
	for _, change := range r.effects {
		if change.kind != addComment || added[change] {
			continue
		}
		added[change] = true
		if change.move == nil {
			game.AppendPrefixComment(change.text)
		} else {
			change.move.AppendComment(change.text)
		}
	}
}

// Summary returns a line such as "NumberGames: 12" for each persistent variable. The
// caller can print it after the last game.
func (q *Query) Summary() []string {
	var lines []string
	for i, v := range q.variables {
		if !v.shown {
			continue
		}
		text := q.shared.values[i].text
		switch v.kind {
		case numberValue:
			text = strconv.Itoa(q.shared.values[i].number)
		case setValue:
			text = q.shared.values[i].set.String()
		}
		lines = append(lines, v.name+": "+text)
	}
	return lines
}
