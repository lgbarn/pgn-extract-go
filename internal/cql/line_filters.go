package cql

func init() {
	define("ray", parseRay)
	define("xray", func(p *parser, tok token) *node {
		return p.newNode("xray", setValue, buildXray, p.sets(tok, 2)...)
	})
	define("between", func(p *parser, tok token) *node {
		if !p.tok.is("(") {
			return p.newNode("between", setValue, buildBetween, p.oldSquares(), p.oldSquares())
		}
		start := p.tok
		args := p.sets(tok, 2)
		if len(args) != 2 {
			p.fail(start, "\"between\" takes two sets of squares, got %d", len(args))
		}
		return p.newNode("between", setValue, buildBetween, args...)
	})
	define("pin", parsePin)
}

// sets parses a list of sets of squares between parentheses.
func (p *parser) sets(tok token, atLeast int) []*node {
	start := p.tok
	args := p.list(tok)
	for _, arg := range args {
		if arg.kind != setValue {
			p.fail(start, "each argument of %q must be a set of squares", tok.text)
		}
	}
	if len(args) < atLeast {
		p.fail(start, "%q takes %d or more sets of squares, got %d", tok.text, atLeast, len(args))
	}
	return args
}

// attack parses the right operand of an attack. A chain such as R->n->k is one filter
// about pieces on one line.
func (p *parser) attack(_ token, left *node, symbol token) *node {
	name := "->"
	if symbol.text != "->" && symbol.text != "attacks" {
		name = "<-"
	}
	if symbol.text == "attacked" {
		p.expectName("by")
	}
	right := p.value(setValue, attackLevel+1)
	if left.name == name && !left.grouped {
		left.args = append(left.args, right)
		left.effects = left.effects || right.effects
		return left
	}
	return p.newNode(name, setValue, buildAttack, left, right)
}

func buildAttack(c *compiler, n *node) filter {
	filters := c.compileAll(n.args)
	if len(filters) > 2 {
		return buildAttackChain(filters, n.name == "<-")
	}
	left, right := filters[0].set, filters[1].set
	if n.name == "->" {
		return setFilter(func(e *env) bitboard {
			from, _ := left(e)
			if from == 0 {
				return 0
			}
			targets, _ := right(e)
			return e.pos.attacking(from, targets)
		})
	}
	return setFilter(func(e *env) bitboard {
		targets, _ := left(e)
		if targets == 0 {
			return 0
		}
		from, _ := right(e)
		return e.pos.attacked(from) & targets
	})
}

// attacking returns the squares of from with a piece that attacks a target.
func (p *position) attacking(from, targets bitboard) bitboard {
	occupied := p.occupied()
	from &= occupied
	if from == 0 || targets == 0 {
		return 0
	}
	if s, ok := targets.single(); ok {
		return p.attackersOf(s, occupied) & from
	}
	var found bitboard
	for ; from != 0; from &= from - 1 {
		s := from.first()
		if attacksOf(p.board[s], s, occupied)&targets != 0 {
			found |= s.set()
		}
	}
	return found
}

// attacked returns all squares that the pieces on the squares attack.
func (p *position) attacked(from bitboard) bitboard {
	occupied := p.occupied()
	var found bitboard
	for from &= occupied; from != 0; from &= from - 1 {
		s := from.first()
		found |= attacksOf(p.board[s], s, occupied)
	}
	return found
}

// lineEnds follows a line from a square. The line must meet one square of each set in
// order, with only empty squares between them. The result contains the last squares.
func lineEnds(s square, d direction, sets []bitboard, occupied bitboard) bitboard {
	next := slide(s, d, occupied) & sets[0]
	if len(sets) == 1 {
		return next
	}
	var ends bitboard
	for ; next != 0; next &= next - 1 {
		ends |= lineEnds(next.first(), d, sets[1:], occupied)
	}
	return ends
}

// sliderDirections returns the directions in which a piece can move more than one square.
func sliderDirections(content piece) directionSet {
	switch content.kind() {
	case rook:
		return orthogonalDirections
	case bishop:
		return diagonalDirections
	case queen:
		return allDirections
	}
	return 0
}

// maxLine is the number of squares on the longest line.
const maxLine = 8

// buildAttackChain compiles a chain such as R->n->k. The value is a part of the first
// set in the text. A backward chain such as k<-n<-R has the attacker at its end.
func buildAttackChain(filters []filter, backward bool) filter {
	if len(filters) > maxLine {
		return setFilter(func(*env) bitboard { return 0 })
	}
	return setFilter(func(e *env) bitboard {
		var buffer [maxLine]bitboard
		sets := buffer[:len(filters)]
		for i := range filters {
			position := i
			if backward {
				position = len(filters) - 1 - i
			}
			sets[position], _ = filters[i].set(e)
		}
		occupied := e.pos.occupied()
		var starts, ends bitboard
		for from := sets[0] & occupied; from != 0; from &= from - 1 {
			s := from.first()
			directions := sliderDirections(e.pos.board[s])
			for d := range numDirections {
				if !directions.has(d) {
					continue
				}
				if found := lineEnds(s, d, sets[1:], occupied); found != 0 {
					starts |= s.set()
					ends |= found
				}
			}
		}
		if backward {
			return ends
		}
		return starts
	})
}

// parseRay parses "ray up (R a k)", or the older form with two arguments and no parentheses.
func parseRay(p *parser, tok token) *node {
	directions := allDirections
	if named, ok := directionNames[p.tok.text]; ok && (p.tok.kind == nameToken || p.tok.kind == stringToken) {
		directions = named
		p.advance()
	} else if !p.tok.is("(") {
		p.unexpected(`a direction such as "horizontal", "vertical", "diagonal" or "orthogonal"`)
	}
	var n *node
	if p.tok.is("(") {
		n = p.newNode("ray", setValue, buildRay, p.sets(tok, 2)...)
	} else {
		n = p.newNode("aligned", noValue, buildAligned, p.oldPieceOrSquare(anyContent), p.oldPieceOrSquare(anyContent))
	}
	n.directions = directions
	return n
}

func buildRay(c *compiler, n *node) filter {
	filters := c.compileAll(n.args)
	directions := n.directions
	return lineFilter(filters, func(piece) directionSet { return directions })
}

// buildXray compiles a ray that starts at a rook, a bishop, or a queen.
func buildXray(c *compiler, n *node) filter {
	return lineFilter(c.compileAll(n.args), sliderDirections)
}

// lineFilter returns the last squares of the lines that meet each set in order.
func lineFilter(filters []filter, directionsOf func(piece) directionSet) filter {
	if len(filters) > maxLine {
		return setFilter(func(*env) bitboard { return 0 })
	}
	return setFilter(func(e *env) bitboard {
		var buffer [maxLine]bitboard
		sets := buffer[:len(filters)]
		for i := range filters {
			if sets[i], _ = filters[i].set(e); sets[i] == 0 {
				return 0
			}
		}
		var ends bitboard
		for from := sets[0]; from != 0; from &= from - 1 {
			s := from.first()
			directions := directionsOf(e.pos.board[s])
			for d := range numDirections {
				if directions.has(d) {
					ends |= lineEnds(s, d, sets[1:], e.pos.occupied())
				}
			}
		}
		return ends
	})
}

// buildAligned compiles the older form of "ray": two squares lie on one line, and the
// pieces between them do not matter.
func buildAligned(c *compiler, n *node) filter {
	left, right := c.compile(n.args[0]).set, c.compile(n.args[1]).set
	directions := n.directions
	return conditionFilter(func(e *env) bool {
		from, _ := left(e)
		to, _ := right(e)
		for ; from != 0 && to != 0; from &= from - 1 {
			s := from.first()
			for d := range numDirections {
				if directions.has(d) && rays[d][s]&to != 0 {
					return true
				}
			}
		}
		return false
	})
}

func buildBetween(c *compiler, n *node) filter {
	left, right := c.compile(n.args[0]).set, c.compile(n.args[1]).set
	return setFilter(func(e *env) bitboard {
		from, _ := left(e)
		to, _ := right(e)
		var squares bitboard
		for ; from != 0; from &= from - 1 {
			for rest := to; rest != 0; rest &= rest - 1 {
				squares |= between[from.first()][rest.first()]
			}
		}
		return squares
	})
}

// The order of the arguments of a pin node.
const (
	pinFrom = iota
	pinThrough
	pinTo
)

// parsePin parses "pin from S through S to S", where each part is optional. The older
// form is "pin <pinned piece> <pinning piece> <target>".
func parsePin(p *parser, _ token) *node {
	if old := p.oldPin(); old != nil {
		return old
	}
	return p.linePieces("pin", buildPin)
}

// linePieces parses the optional parameters "from S", "through S" and "to S" of a filter
// about three pieces on a line. The first one in the text gives the value of the filter.
func (p *parser) linePieces(name string, build func(*compiler, *node) filter) *node {
	args := []*node{pinFrom: nil, pinThrough: nil, pinTo: nil}
	value := -1
	for {
		part := -1
		switch {
		case p.tok.isName("from"):
			part = pinFrom
		case p.tok.isName("through"):
			part = pinThrough
		case p.tok.isName("to"):
			part = pinTo
		}
		if part < 0 || args[part] != nil {
			break
		}
		p.advance()
		args[part] = p.value(setValue, pinLevel)
		if value < 0 {
			value = part
		}
	}
	if value < 0 {
		value = pinThrough
	}
	n := p.newNode(name, setValue, build, args...)
	n.number = value
	return n
}

func buildPin(c *compiler, n *node) filter {
	parts := c.lineParts(n, anyPieceSet(1<<whiteKing|1<<blackKing))
	return setFilter(func(e *env) bitboard {
		sets := parts.sets(e)
		return e.pos.pins(sets[pinFrom], sets[pinThrough], sets[pinTo])[n.number]
	})
}

// lineParts contains the filters of the three pieces on a line.
type lineParts [3]func(*env) (bitboard, bool)

// lineParts compiles the arguments of a node from linePieces. The target can have a
// special set if the query does not name one. The other parts are all pieces then.
func (c *compiler) lineParts(n *node, targets func(*env) (bitboard, bool)) lineParts {
	parts := lineParts{pinFrom: anyPieceSet(anyPiece), pinThrough: anyPieceSet(anyPiece), pinTo: targets}
	for i, arg := range n.args {
		if arg != nil {
			parts[i] = c.compile(arg).set
		}
	}
	return parts
}

func (parts *lineParts) sets(e *env) (sets [3]bitboard) {
	for i, part := range parts {
		sets[i], _ = part(e)
	}
	return sets
}

func anyPieceSet(pieces pieceSet) func(*env) (bitboard, bool) {
	return func(e *env) (bitboard, bool) {
		set := e.pos.find(pieces)
		return set, set != 0
	}
}

// pins finds each piece on through that a slider on from pins to a square of to. The
// result contains the pinning pieces, the pinned pieces, and the target squares.
func (p *position) pins(from, through, to bitboard) (found [3]bitboard) {
	occupied := p.occupied()
	for from &= p.find(sliders); from != 0; from &= from - 1 {
		s := from.first()
		c := p.board[s].color()
		directions := sliderDirections(p.board[s])
		for d := range numDirections {
			if !directions.has(d) || rays[d][s]&to == 0 {
				continue
			}
			pinned, ok := (slide(s, d, occupied) & through & p.colors[c.other()]).single()
			if !ok {
				continue
			}
			if targets := slide(pinned, d, occupied) & to &^ p.colors[c]; targets != 0 {
				found[pinFrom] |= s.set()
				found[pinThrough] |= pinned.set()
				found[pinTo] |= targets
			}
		}
	}
	return found
}
