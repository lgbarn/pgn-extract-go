package cql

import "strings"

// shadeName is the name of the nodes of "light" and "dark". Some transforms exchange them.
const shadeName = "light or dark"

func init() {
	defineCondition("check", func(e *env) bool { return e.pos.inCheck() })
	defineCondition("mate", func(e *env) bool { return e.pos.isMate() })
	defineCondition("stalemate", func(e *env) bool { return e.pos.isStalemate() })
	define("wtm", sideFilter(whiteSide))
	define("btm", sideFilter(blackSide))
	defineNumber("sidetomove", func(e *env) (int, bool) { return 1 - 2*int(e.pos.turn), true })

	define("power", setFunction("power", numberValue, func(set func(*env) (bitboard, bool)) filter {
		return numberFilter(func(e *env) (int, bool) {
			b, _ := set(e)
			return e.pos.power(b), true
		})
	}))
	definePieceNumber("type", func(content piece) int { return content.kind() })
	definePieceNumber("colortype", func(content piece) int {
		if content.color() == black {
			return -content.kind()
		}
		return content.kind()
	})
	definePieceName("typename", func(content piece) string { return strings.ToUpper(string(content.letter())) })
	definePieceName("piecename", func(content piece) string { return string(content.letter()) })
	defineSquareNumber("pieceid", func(e *env, s square) int { return int(e.pos.ids[s]) })
	defineSquareNumber("rank", func(_ *env, s square) int { return s.rank() + 1 })
	defineSquareNumber("file", func(_ *env, s square) int { return s.file() + 1 })
	define("makesquare", parseMakeSquare)

	for name, light := range map[string]bool{"light": true, "dark": false} {
		define(name, func(p *parser, _ token) *node {
			n := p.newNode(shadeName, setValue, buildShade, p.value(setValue, directionLevel))
			n.light = light
			return n
		})
	}
	for name, directions := range directionNames {
		define(name, func(p *parser, _ token) *node {
			low, high := p.optionalRange()
			n := p.newNode("direction", setValue, buildDirection, low, high, p.value(setValue, directionLevel))
			n.directions = directions
			return n
		})
	}

	for name, set := range map[string]func(*position) bitboard{
		"passedpawns":    (*position).passedPawns,
		"isolatedpawns":  (*position).isolatedPawns,
		"doubledpawns":   (*position).doubledPawns,
		"connectedpawns": (*position).connectedPawns,
	} {
		defineSet(name, func(e *env) bitboard { return set(e.pos) })
	}
}

// directionNames contains the filters that move squares, which are also the parameters of "ray".
var directionNames = map[string]directionSet{
	"up": 1 << up, "down": 1 << down, "left": 1 << left, "right": 1 << right,
	"northeast": 1 << northeast, "northwest": 1 << northwest, "southwest": 1 << southwest, "southeast": 1 << southeast,
	"vertical": 1<<up | 1<<down, "horizontal": 1<<left | 1<<right,
	"orthogonal": orthogonalDirections, "diagonal": diagonalDirections, "anydirection": allDirections,
}

// sideFilter returns the parse function of a filter that matches if a side is to move.
func sideFilter(s side) func(*parser, token) *node {
	return func(p *parser, _ token) *node {
		n := p.newNode("side to move", noValue, func(_ *compiler, n *node) filter {
			turn := n.side.color()
			return conditionFilter(func(e *env) bool { return e.pos.turn == turn })
		})
		n.side = s
		return n
	}
}

// designator returns the filter of pieces, squares, or pieces on squares.
func (p *parser) designator(tok token) *node {
	n := p.newNode("designator", setValue, buildDesignator)
	n.pieces, n.squares = tok.pieces, tok.squares
	if n.pieces == 0 {
		n.pieces = anyContent
	}
	if n.squares == nil {
		n.squares = []area{{0xff, 0xff}}
	}
	return n
}

func buildDesignator(_ *compiler, n *node) filter {
	var squares bitboard
	for _, a := range n.squares {
		squares |= a.set()
	}
	switch n.pieces {
	case anyContent:
		return setFilter(func(*env) bitboard { return squares })
	case anyPiece:
		return setFilter(func(e *env) bitboard { return e.pos.occupied() & squares })
	case whitePieces:
		return setFilter(func(e *env) bitboard { return e.pos.colors[white] & squares })
	case blackPieces:
		return setFilter(func(e *env) bitboard { return e.pos.colors[black] & squares })
	}
	var contents []piece
	for content := range numPieces {
		if n.pieces>>content&1 != 0 {
			contents = append(contents, content)
		}
	}
	first := contents[0]
	if len(contents) == 1 {
		return setFilter(func(e *env) bitboard { return e.pos.sets[first] & squares })
	}
	return setFilter(func(e *env) bitboard {
		set := e.pos.sets[first]
		for _, content := range contents[1:] {
			set |= e.pos.sets[content]
		}
		return set & squares
	})
}

// setFunction returns the parse function of a filter that calculates a value from a set.
func setFunction(name string, kind valueKind, build func(set func(*env) (bitboard, bool)) filter) func(*parser, token) *node {
	return func(p *parser, _ token) *node {
		return p.newNode(name, kind, func(c *compiler, n *node) filter {
			return build(c.compile(n.args[0]).set)
		}, p.value(setValue, measureLevel))
	}
}

// defineSquareNumber adds a filter with a number that depends on one square. It does not
// match if its argument has a different number of squares, or if the number is 0.
func defineSquareNumber(name string, number func(e *env, s square) int) {
	define(name, setFunction(name, numberValue, func(set func(*env) (bitboard, bool)) filter {
		return numberFilter(func(e *env) (int, bool) {
			b, _ := set(e)
			s, ok := b.single()
			if !ok {
				return 0, false
			}
			value := number(e, s)
			return value, value != 0
		})
	}))
}

// definePieceNumber adds a filter with a number that depends on the content of one square.
func definePieceNumber(name string, number func(content piece) int) {
	define(name, setFunction(name, numberValue, func(set func(*env) (bitboard, bool)) filter {
		return numberFilter(func(e *env) (int, bool) {
			b, _ := set(e)
			s, ok := b.single()
			if !ok {
				return 0, false
			}
			return number(e.pos.board[s]), true
		})
	}))
}

// definePieceName adds a filter with a text that depends on the content of one square.
func definePieceName(name string, text func(content piece) string) {
	define(name, setFunction(name, textValue, func(set func(*env) (bitboard, bool)) filter {
		return textFilter(func(e *env) (string, bool) {
			b, _ := set(e)
			s, ok := b.single()
			if !ok {
				return "", false
			}
			return text(e.pos.board[s]), true
		})
	}))
}

// pieceValues contains the usual values of the pieces, by kind.
var pieceValues = [king + 1]int{pawn: 1, knight: 3, bishop: 3, rook: 5, queen: 9}

// power returns the sum of the values of the pieces on the squares.
func (p *position) power(squares bitboard) int {
	sum := 0
	for kind := pawn; kind <= queen; kind++ {
		pieces := p.sets[makePiece(white, kind)] | p.sets[makePiece(black, kind)]
		sum += pieceValues[kind] * (pieces & squares).count()
	}
	return sum
}

// parseMakeSquare parses makesquare(file rank) or makesquare "e4".
func parseMakeSquare(p *parser, tok token) *node {
	start := p.tok
	if p.tok.is("(") {
		args := p.list(tok)
		if len(args) == 2 && args[0].kind == numberValue && args[1].kind == numberValue {
			return p.newNode("makesquare(file rank)", setValue, buildMakeSquare, args...)
		}
		p.reset(start.pos)
	}
	return p.newNode("makesquare", setValue, func(c *compiler, n *node) filter {
		text := c.compile(n.args[0]).text
		return setFilter(func(e *env) bitboard {
			name, ok := text(e)
			if a, length := scanArea(name); ok && length == len(name) && length == 2 {
				return a.set()
			}
			return 0
		})
	}, p.value(textValue, rootLevel))
}

func buildMakeSquare(c *compiler, n *node) filter {
	file, rank := c.compile(n.args[0]).number, c.compile(n.args[1]).number
	return setFilter(func(e *env) bitboard {
		f, fileOK := file(e)
		r, rankOK := rank(e)
		if !fileOK || !rankOK || f < 1 || f > 8 || r < 1 || r > 8 {
			return 0
		}
		return squareAt(f-1, r-1).set()
	})
}

func buildShade(c *compiler, n *node) filter {
	set := c.compile(n.args[0]).set
	squares := lightSquares
	if !n.light {
		squares = ^squares
	}
	return setFilter(func(e *env) bitboard {
		b, _ := set(e)
		return b & squares
	})
}

// buildDirection compiles a filter such as "up 1 2 P": the squares that are one or two
// squares above a white pawn.
func buildDirection(c *compiler, n *node) filter {
	limits := c.limits(n.args[0], n.args[1], 1, 7)
	set := c.compile(n.args[2]).set
	return setFilter(func(e *env) bitboard {
		b, _ := set(e)
		low, high, ok := limits(e)
		if !ok {
			return 0
		}
		var moved bitboard
		if low <= 0 && high >= 0 {
			moved = b
		}
		for d := range numDirections {
			if n.directions.has(d) {
				moved |= b.move(d, max(low, 1), high) | b.move(d.opposite(), max(-high, 1), -low)
			}
		}
		return moved
	})
}

// move returns the squares of the set after all moves from low to high squares in a direction.
func (b bitboard) move(d direction, low, high int) bitboard {
	var moved bitboard
	for distance := 1; distance <= high && b != 0; distance++ {
		b = b.step(d)
		if distance >= low {
			moved |= b
		}
	}
	return moved
}

// optionalRange parses one or two numbers. A single number is a range of its own. The
// result is nil if there is no number.
func (p *parser) optionalRange() (low, high *node) {
	start := p.tok
	if low = p.rangeNumber(); low == nil {
		return nil, nil
	}
	if high = p.rangeNumber(); high == nil {
		return low, low
	}
	if low.name == "number" && high.name == "number" && low.number > high.number {
		p.fail(start, "the range %d %d ends before it starts", low.number, high.number)
	}
	return low, high
}

// rangeNumber parses a number or a variable with a number, or returns nil.
func (p *parser) rangeNumber() *node {
	start := p.tok
	switch {
	case start.kind == numberToken:
		p.advance()
		return p.literalNumber(start.number)
	case start.is("-"):
		p.advance()
		if number := p.tok; number.kind == numberToken {
			p.advance()
			return p.literalNumber(-number.number)
		}
		p.reset(start.pos)
	case start.kind == nameToken:
		v := p.lookup(start.text)
		if v == nil || v.kind != numberValue || v.dictionary != nil {
			return nil
		}
		p.advance()
		_, isOperator := infixOperators[p.tok.text]
		if p.tok.kind == endToken || (p.tok.kind == symbolToken && (isOperator || assignments[p.tok.text] || closers[p.tok.text])) {
			p.reset(start.pos) // the variable starts the filter after the range
			return nil
		}
		return p.reference(v)
	}
	return nil
}

var closers = map[string]bool{")": true, "}": true, "]": true}

// limits compiles a range, which can be absent.
func (c *compiler) limits(low, high *node, defaultLow, defaultHigh int) func(*env) (low, high int, ok bool) {
	if low == nil {
		return func(*env) (int, int, bool) { return defaultLow, defaultHigh, true }
	}
	first, last := c.compile(low).number, c.compile(high).number
	return func(e *env) (int, int, bool) {
		a, ok := first(e)
		if !ok {
			return 0, 0, false
		}
		b, ok := last(e)
		return a, b, ok
	}
}

// pawnMasks contains the squares where other pawns decide what a pawn is.
var pawnMasks = func() (masks struct {
	ahead    [2][64]bitboard // in front of the pawn, on its file and the files beside it
	files    [64]bitboard    // all squares on its file
	adjacent [64]bitboard    // all squares on the files beside it
}) {
	for i := range 64 {
		s := square(i)
		file := fileA << s.file()
		beside := file.step(left) | file.step(right)
		above := ^bitboard(0)
		if s.rank() < 7 {
			above <<= 8 * (s.rank() + 1)
		} else {
			above = 0
		}
		below := bitboard(1)<<(8*s.rank()) - 1
		masks.files[s] = file
		masks.adjacent[s] = beside
		masks.ahead[white][s] = (file | beside) & above
		masks.ahead[black][s] = (file | beside) & below
	}
	return masks
}()

// choosePawns returns the pawns of both sides that the function accepts. It gets the
// other pawns of the same side, and the pawns of the opponent.
func (p *position) choosePawns(accept func(c color, s square, own, enemies bitboard) bool) bitboard {
	var chosen bitboard
	for _, c := range []color{white, black} {
		pawns, enemies := p.sets[makePiece(c, pawn)], p.sets[makePiece(c.other(), pawn)]
		for rest := pawns; rest != 0; rest &= rest - 1 {
			s := rest.first()
			if accept(c, s, pawns&^s.set(), enemies) {
				chosen |= s.set()
			}
		}
	}
	return chosen
}

func (p *position) passedPawns() bitboard {
	return p.choosePawns(func(c color, s square, _, enemies bitboard) bool {
		return pawnMasks.ahead[c][s]&enemies == 0
	})
}

func (p *position) isolatedPawns() bitboard {
	return p.choosePawns(func(_ color, s square, own, _ bitboard) bool { return pawnMasks.adjacent[s]&own == 0 })
}

func (p *position) doubledPawns() bitboard {
	return p.choosePawns(func(_ color, s square, own, _ bitboard) bool { return pawnMasks.files[s]&own != 0 })
}

func (p *position) connectedPawns() bitboard {
	return p.choosePawns(func(_ color, s square, own, _ bitboard) bool { return pawnMasks.adjacent[s]&own != 0 })
}
