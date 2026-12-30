package cql

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
)

func init() {
	for name, tag := range map[string]string{
		"event": "Event", "site": "Site", "date": "Date", "eventdate": "EventDate", "eco": "ECO",
	} {
		define(name, func(p *parser, _ token) *node { return p.searchable(p.tag(tag)) })
	}
	define("tag", func(p *parser, _ token) *node {
		name := p.tok
		if name.kind != stringToken || name.text == "" {
			p.unexpected("the name of a tag in quotes")
		}
		p.advance()
		return p.searchable(p.tag(name.text))
	})
	define("player", func(p *parser, _ token) *node {
		n := p.newNode("player", textValue, buildPlayer)
		n.side = p.optionalSide(nameToken)
		return p.searchable(n)
	})
	define("elo", func(p *parser, _ token) *node {
		n := p.newNode("elo", numberValue, buildElo)
		n.side = p.optionalSide(nameToken, stringToken)
		return n
	})
	defineNumber("year", func(e *env) (int, bool) { return yearOf(e.tree.game) })
	define("result", func(p *parser, _ token) *node {
		n := p.newNode("result", noValue, func(_ *compiler, n *node) filter {
			want := n.text
			return conditionFilter(func(e *env) bool { return e.tree.game.Result() == want })
		})
		n.text = p.resultText()
		return n
	})
	defineNumber("gamenumber", func(e *env) (int, bool) { return e.tree.game.Number, true })
	for name, s := range map[string]side{"white": whiteSide, "black": blackSide} {
		define(name, func(p *parser, _ token) *node {
			n := p.newNode("color", numberValue, func(_ *compiler, n *node) filter {
				number := 1 - 2*int(n.side.color())
				return numberFilter(func(*env) (int, bool) { return number, true })
			})
			n.side = s
			return n
		})
	}

	define("originalcomment", parseOriginalComment)
	define("hascomment", parseOriginalComment)
	define("fen", parseFEN)

	define("lowercase", caseFunction("lowercase", strings.ToLower))
	define("uppercase", caseFunction("uppercase", strings.ToUpper))
	define("int", parseInt)
	define("ascii", parseASCII)
	define("indexof", parseIndexOf)
	define("str", func(p *parser, tok token) *node { return p.newNode("str", textValue, buildText, p.textList(tok)...) })
}

// optionalSide parses "white" or "black" if it is a token of one of the kinds.
func (p *parser) optionalSide(kinds ...tokenKind) side {
	s, ok := map[string]side{"white": whiteSide, "black": blackSide}[p.tok.text]
	if !ok || !slices.Contains(kinds, p.tok.kind) {
		return noSide
	}
	p.advance()
	return s
}

// resultText parses a game result, with or without quotes.
func (p *parser) resultText() string {
	if p.tok.kind == stringToken {
		text := p.tok.text
		p.advance()
		return text
	}
	rest := p.lex.text[p.tok.pos:]
	for _, result := range []string{"1-0", "0-1", "1/2-1/2", "*"} {
		if strings.HasPrefix(rest, result) {
			p.reset(p.tok.pos + len(result))
			return result
		}
	}
	p.unexpected("a result such as 1-0")
	return ""
}

// tag returns a filter with the value of a tag.
func (p *parser) tag(name string) *node {
	n := p.newNode("tag", textValue, func(_ *compiler, n *node) filter {
		return textFilter(func(e *env) (string, bool) {
			text, ok := e.tree.game.Tags[n.text]
			return text, ok
		})
	})
	n.text = name
	return n
}

// searchable parses an optional text after a filter. The filter then matches if its
// value contains the text.
func (p *parser) searchable(n *node) *node {
	if p.tok.kind != stringToken || p.listed {
		return n
	}
	text := p.literal(p.tok.text)
	p.advance()
	return p.newNode("in", noValue, buildInclusion, text, n)
}

func buildPlayer(_ *compiler, n *node) filter {
	tags := map[side]string{whiteSide: "White", blackSide: "Black"}
	if name, ok := tags[n.side]; ok {
		return textFilter(func(e *env) (string, bool) {
			text, ok := e.tree.game.Tags[name]
			return text, ok
		})
	}
	return textFilter(func(e *env) (string, bool) {
		return e.tree.game.White() + "\n" + e.tree.game.Black(), true
	})
}

func buildElo(_ *compiler, n *node) filter {
	rating := func(tag string) func(e *env) (int, bool) {
		return func(e *env) (int, bool) {
			number, err := strconv.Atoi(e.tree.game.Tags[tag])
			return number, err == nil && number > 0
		}
	}
	whiteElo, blackElo := rating("WhiteElo"), rating("BlackElo")
	switch n.side {
	case whiteSide:
		return numberFilter(whiteElo)
	case blackSide:
		return numberFilter(blackElo)
	}
	return numberFilter(extreme([]func(*env) (int, bool){whiteElo, blackElo}, func(a, b int) bool { return a > b }))
}

// yearOf returns the year of a game, or false if it is not known.
func yearOf(game *chess.Game) (int, bool) {
	year, _, _ := strings.Cut(game.Date(), ".")
	number, err := strconv.Atoi(year)
	return number, err == nil && number > 0
}

// glyphs contains the signs of CQL for the numbers of annotations (NAGs).
var glyphs = map[string]string{
	"!": "$1", "?": "$2", "!!": "$3", "??": "$4", "!?": "$5", "?!": "$6", "=": "$10",
	"+/=": "$14", "=/+": "$15", "+/-": "$16", "-/+": "$17", "+-": "$18", "-+": "$19",
}

var nagPattern = regexp.MustCompile(`^\$[0-9]+$`)

func parseOriginalComment(p *parser, _ token) *node {
	n := p.newNode("original comment", textValue, always(textFilter(func(e *env) (string, bool) {
		text := e.pos.comment(e.tree.game)
		return text, text != ""
	})))
	if p.tok.kind != stringToken || p.listed {
		return n
	}
	nag, isSign := glyphs[p.tok.text]
	if !isSign {
		nag = p.tok.text
	}
	if !nagPattern.MatchString(nag) {
		return p.searchable(n)
	}
	p.advance()
	n = p.newNode("nag", noValue, func(_ *compiler, n *node) filter {
		return conditionFilter(func(e *env) bool { return e.pos.hasNAG(n.text) })
	})
	n.text = nag
	return n
}

// comment returns the comments of the game at a position.
func (p *position) comment(game *chess.Game) string {
	var texts []string
	add := func(comments []*chess.Comment) {
		for _, comment := range comments {
			texts = append(texts, comment.Text)
		}
	}
	if p.parent == nil {
		add(game.PrefixComment)
	} else if p.source != nil {
		for _, nag := range p.source.NAGs {
			add(nag.Comments) // these come before the comments of the move
		}
		add(p.source.Comments)
	}
	return strings.Join(texts, " ")
}

func (p *position) hasNAG(nag string) bool {
	if p.source == nil {
		return false
	}
	for _, n := range p.source.NAGs {
		if slices.Contains(n.Text, nag) {
			return true
		}
	}
	return false
}

// parseFEN parses "fen", or "fen" with the squares of a board such as "8/8/8/8/8/8/8/K6k".
func parseFEN(p *parser, _ token) *node {
	if p.tok.kind != stringToken || p.listed {
		return p.newNode("fen text", textValue, always(textFilter(func(e *env) (string, bool) { return e.pos.fen(), true })))
	}
	placement, _, _ := strings.Cut(p.tok.text, " ")
	if !isPlacement(placement) {
		p.fail(p.tok, "%q does not describe the squares of a board as FEN does", p.tok.text)
	}
	p.advance()
	n := p.newNode("fen", noValue, buildFEN)
	n.text = placement
	return n
}

func isPlacement(text string) bool {
	ranks := strings.Split(text, "/")
	if len(ranks) != 8 {
		return false
	}
	for _, rank := range ranks {
		squares := 0
		for i := range len(rank) {
			switch c := rank[i]; {
			case c >= '1' && c <= '8':
				squares += int(c - '0')
			case c == '.' || piecesOf(c) != 0:
				squares++
			default:
				return false
			}
		}
		if squares != 8 {
			return false
		}
	}
	return true
}

func buildFEN(_ *compiler, n *node) filter {
	want := map[pieceSet]bitboard{1 << empty: allSquares}
	rank, file := 7, 0
	for i := range len(n.text) {
		c := n.text[i]
		switch {
		case c == '/':
			rank, file = rank-1, 0
			continue
		case isDigit(c):
			file += int(c - '0')
			continue
		}
		s := squareAt(file, rank).set()
		file++
		want[1<<empty] &^= s
		if c != '.' {
			want[piecesOf(c)] |= s
		}
	}
	return conditionFilter(func(e *env) bool {
		for pieces, squares := range want {
			if squares&^e.pos.find(pieces) != 0 {
				return false
			}
		}
		return true
	})
}

// fen returns the FEN text of a position. The last two fields are always "0 1", so
// that equal positions have equal texts.
func (p *position) fen() string {
	var sb strings.Builder
	sb.WriteString(writePlacement(func(file, rank int) rune {
		if content := p.board[squareAt(file, rank)]; content != empty {
			return rune(content.letter())
		}
		return 0
	}))
	sb.WriteByte(' ')
	sb.WriteByte("wb"[p.turn])
	sb.WriteByte(' ')
	rights := 0
	for c := range p.castling {
		for i, rookSquare := range p.castling[c] {
			if rookSquare != noSquare {
				sb.WriteByte([2]string{"KQ", "kq"}[c][i])
				rights++
			}
		}
	}
	if rights == 0 {
		sb.WriteByte('-')
	}
	sb.WriteByte(' ')
	if p.enPassant == noSquare {
		sb.WriteByte('-')
	} else {
		sb.WriteString(p.enPassant.String())
	}
	sb.WriteString(" 0 1")
	return sb.String()
}

func caseFunction(name string, convert func(string) string) func(*parser, token) *node {
	return func(p *parser, _ token) *node {
		return p.newNode(name, textValue, func(c *compiler, n *node) filter {
			text := c.compile(n.args[0]).text
			return textFilter(func(e *env) (string, bool) {
				t, ok := text(e)
				return convert(t), ok
			})
		}, p.value(textValue, caseLevel))
	}
}

var integerPattern = regexp.MustCompile(`^-?[0-9]+$`)

// converted parses the argument of ascii or int.
func (p *parser) converted(kinds ...valueKind) *node {
	start, converts := p.tok, p.converts
	p.converts = true
	n := p.filter(convertLevel)
	p.converts = converts
	p.require(start, n, kinds...)
	return n
}

func parseInt(p *parser, _ token) *node {
	return p.newNode("int", numberValue, func(c *compiler, n *node) filter {
		text := c.compile(n.args[0]).text
		return numberFilter(func(e *env) (int, bool) {
			t, ok := text(e)
			if !ok || !integerPattern.MatchString(t) {
				return 0, false
			}
			number, err := strconv.Atoi(t)
			return number, err == nil
		})
	}, p.converted(textValue))
}

// parseASCII parses the filter that converts a character to a number, or back.
func parseASCII(p *parser, _ token) *node {
	operand := p.converted(numberValue, textValue)
	if operand.kind == textValue {
		return p.newNode("ascii number", numberValue, func(c *compiler, n *node) filter {
			text := c.compile(n.args[0]).text
			return numberFilter(func(e *env) (int, bool) {
				t, ok := text(e)
				if !ok || len(t) != 1 {
					return 0, false
				}
				return int(t[0]), true
			})
		}, operand)
	}
	return p.newNode("ascii text", textValue, func(c *compiler, n *node) filter {
		number := c.compile(n.args[0]).number
		return textFilter(func(e *env) (string, bool) {
			code, ok := number(e)
			if !ok || code < 1 || code > 255 {
				return "", false
			}
			return string([]byte{byte(code)}), true
		})
	}, operand)
}

// parseIndexOf parses indexof(part whole).
func parseIndexOf(p *parser, tok token) *node {
	args := p.list(tok)
	if len(args) != 2 || args[0].kind != textValue || args[1].kind != textValue {
		p.fail(tok, "%q takes two texts, such as indexof(\"a\" \"chess\")", tok.text)
	}
	return p.newNode("indexof", numberValue, func(c *compiler, n *node) filter {
		part, whole := c.compile(n.args[0]).text, c.compile(n.args[1]).text
		return numberFilter(func(e *env) (int, bool) {
			a, ok := part(e)
			if !ok {
				return 0, false
			}
			b, ok := whole(e)
			index := strings.Index(b, a)
			return index, ok && index >= 0
		})
	}, args...)
}

// textMatch is the last text that a regular expression found.
type textMatch struct {
	text   string
	places []int // the start and the end of the complete match, and of each group
}

func (m *textMatch) group(i int) (string, bool) {
	if 2*i+1 >= len(m.places) || m.places[2*i] < 0 {
		return "", false
	}
	return m.text[m.places[2*i]:m.places[2*i+1]], true
}

// pattern parses a regular expression in quotes, or a sign such as \n.
func (p *parser) pattern() (*regexp.Regexp, string) {
	tok := p.tok
	if tok.kind != stringToken {
		p.unexpected("a regular expression in quotes")
	}
	expression, err := regexp.Compile(tok.text)
	if err != nil {
		p.fail(tok, "the regular expression %q is not valid: %v", tok.text, err)
	}
	p.advance()
	return expression, tok.text
}

// patternMatch parses the regular expression after ~~.
func (p *parser) patternMatch(_ token, left *node, _ token) *node {
	expression, text := p.pattern()
	n := p.newNode("~~", textValue, func(c *compiler, n *node) filter {
		target := c.compile(n.args[0]).text
		return textFilter(func(e *env) (string, bool) {
			t, ok := target(e)
			if !ok {
				return "", false
			}
			places := expression.FindStringSubmatchIndex(t)
			if places == nil {
				return "", false
			}
			e.found = textMatch{t, places}
			return t[places[0]:places[1]], true
		})
	}, left)
	n.text = text
	return n
}

// buildSearchLoop compiles "while (text~~pattern) filter".
func buildSearchLoop(c *compiler, n *node) filter {
	search, body := n.args[0], c.compile(n.args[1]).match
	target := c.compile(search.args[0]).text
	expression := regexp.MustCompile(search.text)
	return conditionFilter(func(e *env) bool {
		t, ok := target(e)
		if !ok {
			return false
		}
		for _, places := range expression.FindAllStringSubmatchIndex(t, -1) {
			e.found = textMatch{t, places}
			body(e)
		}
		return true
	})
}

// group returns the filter for \1, a part of the last match, or for \-1, its index.
func (p *parser) group(tok token) *node {
	p.usesGroups = true
	digits, isIndex := strings.CutPrefix(tok.text, "-")
	i, err := strconv.Atoi(digits)
	if err != nil || i > 99 {
		p.fail(tok, "the number in \\%s is too large", tok.text)
	}
	if isIndex {
		n := p.newNode("group index", numberValue, func(_ *compiler, n *node) filter {
			return numberFilter(func(e *env) (int, bool) {
				if _, ok := e.found.group(n.number); !ok {
					return 0, false
				}
				return e.found.places[2*n.number], true
			})
		})
		n.number = i
		return n
	}
	n := p.newNode("group", textValue, func(_ *compiler, n *node) filter {
		return textFilter(func(e *env) (string, bool) { return e.found.group(n.number) })
	})
	n.number = i
	return n
}

// textIndex parses the rest of text[i], text[i:j], text[i:] or text[:j].
func (p *parser) textIndex(_ token, left *node, _ token) *node {
	first, last, isRange := p.index()
	n := p.newNode("[]of", textValue, func(c *compiler, n *node) filter {
		text, limits := c.compile(n.args[0]).text, c.textLimits(n)
		return textFilter(func(e *env) (string, bool) {
			t, ok := text(e)
			if !ok {
				return "", false
			}
			low, high, ok := limits(e, len(t))
			if !ok {
				return "", false
			}
			return t[low:high], true
		})
	}, left, first, last)
	n.option = isRange
	return n
}

// index parses the numbers between [ and ]. A number that is not there is nil.
func (p *parser) index() (first, last *node, isRange bool) {
	p.apart(func() {
		if !p.tok.is(":") {
			first = p.value(numberValue, lowest)
		}
		if isRange = p.accept(":"); isRange && !p.tok.is("]") {
			last = p.value(numberValue, lowest)
		}
	})
	p.expect("]")
	return first, last, isRange
}

// textLimits compiles the second and the third argument of a node: the first and the
// last index of a part of a text with the given length.
func (c *compiler) textLimits(n *node) func(e *env, length int) (low, high int, ok bool) {
	constant := func(*env) (int, bool) { return 0, true }
	first, last := constant, constant
	if n.args[1] != nil {
		first = c.compile(n.args[1]).number
	}
	if n.args[2] != nil {
		last = c.compile(n.args[2]).number
	}
	isRange, toEnd := n.option, n.args[2] == nil
	return func(e *env, length int) (low, high int, ok bool) {
		low, ok = first(e)
		if !ok {
			return 0, 0, false
		}
		if low < 0 {
			low += length
		}
		if !isRange {
			return low, low + 1, low >= 0 && low < length
		}
		high, ok = last(e)
		if !ok {
			return 0, 0, false
		}
		if high < 0 {
			high += length
		}
		if toEnd {
			high = length
		}
		low = max(low, 0)
		high = min(high, length)
		if low > high {
			low, high = min(low, length), min(low, length)
		}
		return low, high, true
	}
}

// partOfVariable parses x[i] or x[i:j] after the name of a text variable. The part can
// get a new value.
func (p *parser) partOfVariable(v *variable) *node {
	open := p.tok
	p.reset(open.pos + 1)
	n := p.textIndex(open, p.reference(v), open)
	if !p.tok.is("=") || p.inDash {
		return n
	}
	p.advance()
	operand := p.value(textValue, rootLevel)
	assignment := p.newNode("[]=", noValue, func(c *compiler, n *node) filter {
		i, limits, text := n.variable.index, c.textLimits(n), c.compile(n.args[3]).text
		return conditionFilter(func(e *env) bool {
			t, ok := text(e)
			if !ok {
				return false
			}
			old := e.values[i].text
			low, high, ok := limits(e, len(old))
			if ok {
				e.values[i].text = old[:low] + t + old[high:]
			}
			return ok
		})
	}, n.args[0], n.args[1], n.args[2], operand)
	assignment.variable, assignment.option, assignment.effects = v, n.option, true
	return assignment
}

// textList parses the arguments of a filter that writes them as one text. The
// parentheses are not necessary for one argument.
func (p *parser) textList(tok token) []*node {
	if !p.tok.is("(") {
		return []*node{p.filter(lowest)}
	}
	p.advance()
	var args []*node
	p.apart(func() {
		p.listed = true
		for !p.tok.is(")") {
			args = append(args, p.filter(lowest))
		}
	})
	p.expect(")")
	return args
}

// buildText compiles the filter that joins the texts of its arguments.
func buildText(c *compiler, n *node) filter {
	text := c.texts(n.args)
	return textFilter(func(e *env) (string, bool) { return text(e), true })
}

// texts returns a function that writes the values of some filters.
func (c *compiler) texts(nodes []*node) func(*env) string {
	writers := make([]func(*env) string, len(nodes))
	for i, n := range nodes {
		writers[i] = c.textOf(n)
	}
	return func(e *env) string {
		var sb strings.Builder
		for _, write := range writers {
			sb.WriteString(write(e))
		}
		return sb.String()
	}
}

const noText = "<false>"

func (c *compiler) textOf(n *node) func(*env) string {
	f := c.compile(n)
	switch {
	case n.kind == numberValue:
		return func(e *env) string {
			if number, ok := f.number(e); ok {
				return strconv.Itoa(number)
			}
			return noText
		}
	case n.kind == textValue:
		return func(e *env) string {
			if text, ok := f.text(e); ok {
				return text
			}
			return noText
		}
	case n.kind == positionValue:
		return func(e *env) string {
			if p, ok := f.position(e); ok {
				return p.String()
			}
			return noText
		}
	case n.kind == setValue && n.name == "variable" && n.variable.piece:
		return func(e *env) string {
			set, _ := f.set(e)
			if s, ok := set.single(); ok {
				return string(e.pos.board[s].letter()) + s.String()
			}
			return "[]"
		}
	case n.kind == setValue:
		return func(e *env) string {
			set, _ := f.set(e)
			return set.String()
		}
	}
	return func(e *env) string {
		if f.match(e) {
			return "<true>"
		}
		return noText
	}
}

// String returns the squares of a set as in a query, such as e4 or [e4,d5].
func (b bitboard) String() string {
	if s, ok := b.single(); ok {
		return s.String()
	}
	var names []string
	for ; b != 0; b &= b - 1 {
		names = append(names, b.first().String())
	}
	return "[" + strings.Join(names, ",") + "]"
}

// String describes the place of a position in its game, such as "move 5 (wtm)".
func (p *position) String() string {
	text := "move " + strconv.Itoa(p.number) + " (" + string("wb"[p.turn]) + "tm)"
	if p.depth > 0 {
		text += " [" + strconv.Itoa(p.id) + "]"
	}
	return text
}
