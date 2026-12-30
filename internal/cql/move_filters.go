package cql

func init() {
	defineSet("from", func(e *env) bitboard { return e.lastMove().from })
	defineSet("to", func(e *env) bitboard { return e.lastMove().to })
	defineSet("enpassantsquare", func(e *env) bitboard {
		if last := &e.pos.last; last.kind == enPassantMove {
			return last.captured.set()
		}
		return 0
	})
	for name, accepts := range moveNames {
		defineCondition(name, func(e *env) bool { return accepts(&e.pos.last) })
	}
	define("legal", func(p *parser, tok token) *node { return p.possibleMove(tok, false) })
	define("pseudolegal", func(p *parser, tok token) *node { return p.possibleMove(tok, true) })
	define("countmoves", parseCountMoves)
	define("currentmove", parseCurrentMove)
	define("move", parseMove)
}

// moveNames contains the filters about the kind of the last move.
var moveNames = map[string]func(*move) bool{
	"enpassant": func(m *move) bool { return m.kind == enPassantMove },
	"nullmove":  func(m *move) bool { return m.kind == nullMove },
	"o-o":       func(m *move) bool { return m.kind == castleKingside },
	"o-o-o":     func(m *move) bool { return m.kind == castleQueenside },
	"castle":    (*move).isCastling,
}

// movedSquares contains the squares of the pieces that a move moves. Castling has two.
type movedSquares struct {
	known    bool
	from, to bitboard
}

// squares returns the squares of the move. If the move is castling, it returns only
// those of the pieces that go from a square of left to a square of right.
func (m *move) squares(left, right bitboard) movedSquares {
	result := movedSquares{known: true}
	if m.kind == noMove {
		return result
	}
	if left.has(m.from) && right.has(m.to) || !m.isCastling() {
		result.from, result.to = m.from.set(), m.to.set()
	}
	if m.isCastling() && left.has(m.rookFrom) && right.has(m.rookTo) {
		result.from |= m.rookFrom.set()
		result.to |= m.rookTo.set()
	}
	return result
}

// lastMove returns the squares of the move that led to the current position.
func (e *env) lastMove() movedSquares {
	if e.moved.known {
		return e.moved
	}
	return e.pos.last.squares(allSquares, allSquares)
}

// firstChild returns the position after the first move from the current one, or nil. In
// a line, it is the next position of the line.
func (e *env) firstChild() *position {
	if e.next != nil {
		return e.next
	}
	return e.childOf(e.pos)
}

func (e *env) nextChild(p *position) *position {
	if e.next != nil {
		return nil
	}
	return p.sibling
}

// moveName is the name of the nodes for moves such as R--a8.
const moveName = "--"

// The order of the arguments of a node with this name.
const (
	dashLeft = iota
	dashRight
	dashPromotion // a variable with the letters of the new pieces
	dashTarget
)

// dash parses the rest of a move such as R--a8=Q(check) after its left side, which can
// be nil. There is no white space between the parts.
func (p *parser) dash(_ token, left *node, symbol token) *node {
	n := p.newNode(moveName, noValue, buildDash, left, nil, nil, nil)
	n.option = symbol.is("[x]")
	if p.inPath {
		p.moves++
	}

	if p.isAdjacent() && p.startsSet() {
		inDash := p.inDash
		p.inDash = true
		n.args[dashRight] = p.value(setValue, dashLevel+1)
		p.inDash = inDash
	}
	if p.tok.is("=") && p.isAdjacent() {
		p.advance()
		if v := p.lookup(p.tok.text); p.tok.kind == nameToken && v != nil && v.kind == textValue {
			p.advance()
			n.args[dashPromotion] = p.reference(v)
		} else {
			n.number = p.promotion()
		}
	}
	if p.tok.is("(") && p.isAdjacent() && !p.inPath {
		p.advance()
		var target *node
		p.apart(func() { target = p.sequence(func() bool { return p.tok.is(")") }) })
		p.expect(")")
		n.args[dashTarget] = target
		n.kind = target.kind
	}
	for _, arg := range n.args {
		n.effects = n.effects || arg != nil && arg.effects
	}
	return n
}

// startsSet reports whether the current token can start the right side of a move.
func (p *parser) startsSet() bool {
	switch {
	case p.tok.kind == designatorToken, p.tok.kind == nameToken, p.tok.is("~"), p.tok.is("[]"):
		return true
	case p.tok.is("{"):
		return !p.repeats || !repeatPattern.MatchString(p.lex.text[p.tok.pos:])
	}
	return false
}

// promotion parses the pieces after = as one bit for each kind.
func (p *parser) promotion() int {
	kinds := kindsOf(p.tok.pieces)
	if p.tok.kind == stringToken {
		kinds = kindsOfText(p.tok.text)
	}
	if kinds == 0 || p.tok.squares != nil {
		p.unexpected("pieces for a promotion")
	}
	p.advance()
	return kinds
}

// kindsOf returns one bit for each kind of piece in the set. The color does not matter.
func kindsOf(pieces pieceSet) int {
	kinds := 0
	for content := whitePawn; content < numPieces; content++ {
		if pieces>>content&1 != 0 {
			kinds |= 1 << content.kind()
		}
	}
	return kinds
}

// kindsOfText returns the kinds for letters such as "RBN", or 0 if one is not a piece.
func kindsOfText(letters string) int {
	kinds := 0
	for i := range len(letters) {
		kind := kindsOf(piecesOf(letters[i]))
		if kind == 0 {
			return 0
		}
		kinds |= kind
	}
	return kinds
}

// moveTest is the compiled form of a dash node without its target.
type moveTest struct {
	left, right func(*env) (bitboard, bool) // nil for all squares
	promotion   func(*env) (string, bool)   // nil if the query does not use a variable for it
	promotions  int                         // the kinds of new pieces, or 0 for any move
	captures    bool
}

func (c *compiler) moveTest(n *node) moveTest {
	test := moveTest{promotions: n.number, captures: n.option}
	if arg := n.args[dashLeft]; arg != nil {
		test.left = c.compile(arg).set
	}
	if arg := n.args[dashRight]; arg != nil {
		test.right = c.compile(arg).set
	}
	if arg := n.args[dashPromotion]; arg != nil {
		test.promotion = c.compile(arg).text
	}
	return test
}

// wantedMoves describes the moves from one position that a query looks for.
type wantedMoves struct {
	left, right bitboard
	promotions  int
	captures    bool
}

// at evaluates the parts of the test at the current position, from which the moves start.
func (t *moveTest) at(e *env) wantedMoves {
	w := wantedMoves{left: allSquares, right: allSquares, promotions: t.promotions, captures: t.captures}
	if t.left != nil {
		w.left, _ = t.left(e)
	}
	if t.right != nil && w.left != 0 {
		w.right, _ = t.right(e)
	}
	if t.promotion != nil {
		letters, _ := t.promotion(e)
		if w.promotions = kindsOfText(letters); w.promotions == 0 {
			w.left = 0
		}
	}
	return w
}

// isNone reports whether no move can be the wanted one.
func (w *wantedMoves) isNone() bool { return w.left == 0 || w.right == 0 }

func (w *wantedMoves) accepts(m *move) bool {
	if w.captures && m.captured == noSquare || w.promotions != 0 && w.promotions>>m.promotion.kind()&1 == 0 {
		return false
	}
	if w.left.has(m.from) && w.right.has(m.to) {
		return true
	}
	return m.isCastling() && w.left.has(m.rookFrom) && w.right.has(m.rookTo)
}

// buildDash compiles a move of the game from the current position.
func buildDash(c *compiler, n *node) filter {
	test := c.moveTest(n)
	target := conditionFilter(func(*env) bool { return true })
	if n.args[dashTarget] != nil {
		target = c.compile(n.args[dashTarget])
	}
	return target.wrap(func(e *env, evaluate func(*env) bool) bool {
		child := e.firstChild()
		if child == nil {
			return false
		}
		wanted := test.at(e)
		if wanted.isNone() {
			return false
		}
		for ; child != nil; child = e.nextChild(child) {
			if wanted.accepts(&child.last) && e.evaluateAfter(child, &wanted, evaluate) {
				return true
			}
		}
		return false
	})
}

// evaluateAfter evaluates a filter at the position after a move.
func (e *env) evaluateAfter(child *position, wanted *wantedMoves, evaluate func(*env) bool) bool {
	old := e.enter(child)
	if child.last.isCastling() {
		e.moved = child.last.squares(wanted.left, wanted.right)
	}
	matched := evaluate(e)
	e.leave(old)
	return matched
}

// evaluateAfterPossible evaluates a filter at the position after a move that is not a part
// of the game. This position has a number that no other one has, and no moves after it.
func (e *env) evaluateAfterPossible(m *move, wanted *wantedMoves, evaluate func(*env) bool) bool {
	if e.possible == len(e.spare) {
		e.spare = append(e.spare, new(position))
	}
	p := e.spare[e.possible]
	*p = *e.pos
	p.parent, p.child, p.sibling, p.source = e.pos, nil, nil, nil
	p.depth++
	p.id = e.tree.size + e.possible
	if e.query.storesPositions {
		e.tree.size++
		e.spare[e.possible] = new(position) // a variable can still use p after this function
	}
	p.play(m)

	e.possible++
	matched := e.evaluateAfter(p, wanted, evaluate)
	e.possible--
	return matched
}

// dashArgument parses the move after a filter such as "legal".
func (p *parser) dashArgument(tok token) *node {
	start := p.tok
	n := p.filter(dashLevel)
	if n.name != moveName {
		p.fail(start, "%q needs a move such as R--a8", tok.text)
	}
	return n
}

// possibleMove parses the argument of "legal" or "pseudolegal". In official CQL, only the
// kind of the move can follow it in parentheses. Here, all filters can.
func (p *parser) possibleMove(tok token, inCheck bool) *node {
	dash := p.dashArgument(tok)
	n := p.newNode("legal", noValue, func(c *compiler, n *node) filter {
		moves := c.possibleMoves(n)
		return conditionFilter(func(e *env) bool {
			for range moves(e) {
				return true
			}
			return false
		})
	}, dash)
	n.option = inCheck
	return n
}

// possibleMoves returns a function that yields the moves of a "legal" node. It yields
// only one of the moves that differ in the new piece of a pawn.
func (c *compiler) possibleMoves(n *node) func(*env) func(yield func(*move) bool) {
	dash := n.args[0]
	test, inCheck := c.moveTest(dash), n.option
	isKind := func(*move) bool { return true }
	var target func(*env) bool
	if arg := dash.args[dashTarget]; arg != nil {
		if kind := moveNames[arg.name]; kind != nil {
			isKind = kind
		} else {
			target = c.compile(arg).match
		}
	}
	return func(e *env) func(yield func(*move) bool) {
		return func(yield func(*move) bool) {
			wanted := test.at(e)
			if wanted.isNone() {
				return
			}
			var last move
			e.pos.pseudolegalMoves(func(m move) bool {
				if !wanted.accepts(&m) || !isKind(&m) || !inCheck && !e.pos.isLegal(&m) {
					return true
				}
				if m.promotion != empty && last.promotion != empty && m.from == last.from && m.to == last.to {
					return true
				}
				if target != nil && !e.evaluateAfterPossible(&m, &wanted, target) {
					return true
				}
				last = m
				return yield(&m)
			})
		}
	}
}

// parseCountMoves parses the filter that counts the moves of its argument.
func parseCountMoves(p *parser, tok token) *node {
	start := p.tok
	arg := p.filter(dashLevel)
	switch arg.name {
	case "legal":
		return p.newNode("countmoves legal", numberValue, func(c *compiler, n *node) filter {
			moves := c.possibleMoves(n.args[0])
			return numberFilter(func(e *env) (int, bool) {
				count := 0
				for range moves(e) {
					count++
				}
				return count, true
			})
		}, arg)
	case moveName:
		return p.newNode("countmoves", numberValue, buildCountMoves, arg)
	}
	p.fail(start, "%q needs a move such as R--a8 or legal R--a8", tok.text)
	return nil
}

func buildCountMoves(c *compiler, n *node) filter {
	dash := n.args[0]
	test := c.moveTest(dash)
	target := func(*env) bool { return true }
	if dash.args[dashTarget] != nil {
		target = c.compile(dash.args[dashTarget]).match
	}
	return numberFilter(func(e *env) (int, bool) {
		wanted := test.at(e)
		count := 0
		for child := e.firstChild(); child != nil; child = e.nextChild(child) {
			if wanted.accepts(&child.last) && e.evaluateAfter(child, &wanted, target) {
				count++
			}
		}
		return count, true
	})
}

// parseCurrentMove parses the filter that tests the move before the current position.
func parseCurrentMove(p *parser, tok token) *node {
	arg := p.dashArgument(tok)
	return p.newNode("currentmove", arg.kind, func(c *compiler, n *node) filter {
		dash := n.args[0]
		test := c.moveTest(dash)
		target := conditionFilter(func(*env) bool { return true })
		if dash.args[dashTarget] != nil {
			target = c.compile(dash.args[dashTarget])
		}
		return target.wrap(func(e *env, evaluate func(*env) bool) bool {
			current := e.pos
			if current.parent == nil {
				return false
			}
			old := e.enter(current.parent)
			wanted := test.at(e)
			e.leave(old)
			return wanted.accepts(&current.last) && e.evaluateAfter(current, &wanted, evaluate)
		})
	}, arg)
}

// The order of the arguments of a move node.
const (
	moveFrom = iota
	moveTo
	moveCapture
	moveEnPassantSquare
	moveComment
)

// The options of the "move" filter have one bit each. The bits below them are the kinds
// of the new pieces of a promotion.
const (
	optionEnPassant = 1 << (iota + king + 1)
	optionNull
	optionCastleKingside
	optionCastleQueenside
	optionPrimary
	optionSecondary
	optionPrevious
	optionLegal
	optionPseudolegal
	optionCount

	promotionOptions = optionEnPassant - 1
	optionCastle     = optionCastleKingside | optionCastleQueenside
)

var moveOptions = map[string]int{
	"enpassant": optionEnPassant, "null": optionNull, "castle": optionCastle,
	"o-o": optionCastleKingside, "o-o-o": optionCastleQueenside,
	"primary": optionPrimary, "secondary": optionSecondary, "previous": optionPrevious,
	"legal": optionLegal, "pseudolegal": optionPseudolegal, "count": optionCount,
}

// parseMove parses the parameters of the "move" filter in any order. The number of the
// node holds the options.
func parseMove(p *parser, tok token) *node {
	n := p.newNode("move", noValue, buildMove, nil, nil, nil, nil, nil)
	parts := map[string]int{"from": moveFrom, "to": moveTo, "capture": moveCapture, "enpassantsquare": moveEnPassantSquare}
	options, value := 0, -1
	for first := true; ; first = false {
		word := p.tok
		part, hasSet := parts[word.text]
		option, isOption := moveOptions[word.text]
		switch {
		case word.kind != nameToken:
		case hasSet && n.args[part] == nil:
			p.advance()
			n.args[part] = p.value(setValue, directionLevel)
			n.effects = n.effects || n.args[part].effects
			if first && part != moveEnPassantSquare {
				value = part
			}
			continue
		case word.text == "promote":
			p.advance()
			options |= p.promotion()
			continue
		case isOption && options&option == 0:
			p.advance()
			options |= option
			continue
		}
		break
	}

	possible := options&(optionLegal|optionPseudolegal) != 0
	switch {
	case options&optionCount != 0:
		if !possible {
			p.fail(tok, "the word \"count\" of the filter \"move\" needs the word \"legal\" or \"pseudolegal\"")
		}
		n.name, n.kind = "move count", numberValue
	case value >= 0:
		n.name, n.kind = [...]string{"move from", "move to", "move capture"}[value], setValue
	}
	if !possible && (p.tok.isName("comment") || p.tok.kind == remarkToken) {
		n.args[moveComment] = p.primary()
		n.effects = true
	}
	n.number = options
	return n
}

// moveFilter is the compiled form of a "move" filter.
type moveFilter struct {
	sets    [4]func(*env) (bitboard, bool) // nil for all squares
	comment func(*env) bool                // nil if there is none
	options int
}

func (f *moveFilter) has(option int) bool { return f.options&option != 0 }

func buildMove(c *compiler, n *node) filter {
	f := &moveFilter{options: n.number}
	for i := range f.sets {
		if n.args[i] != nil {
			f.sets[i] = c.compile(n.args[i]).set
		}
	}
	if n.args[moveComment] != nil {
		f.comment = c.compile(n.args[moveComment]).match
	}
	switch n.name {
	case "move count":
		return numberFilter(func(e *env) (int, bool) {
			count := 0
			f.each(e, func(*move) bool {
				count++
				return true
			})
			return count, true
		})
	case "move":
		return conditionFilter(func(e *env) bool {
			found := false
			f.each(e, func(*move) bool {
				found = true
				return f.comment != nil
			})
			return found
		})
	}
	square := map[string]func(*move) square{
		"move from":    func(m *move) square { return m.from },
		"move to":      func(m *move) square { return m.to },
		"move capture": func(m *move) square { return m.captured },
	}[n.name]
	return setFilter(func(e *env) bitboard {
		var squares bitboard
		f.each(e, func(m *move) bool {
			squares |= square(m).set()
			return true
		})
		return squares
	})
}

// each calls the function with the moves that match, until it returns false.
func (f *moveFilter) each(e *env, visit func(*move) bool) {
	current := e.pos
	if f.has(optionPrevious) {
		if current.parent == nil {
			return
		}
		old := e.enter(current.parent)
		wanted := f.squares(e)
		e.leave(old)
		if f.accepts(&current.last, current.isSecondary(), &wanted) && f.annotate(e, current) {
			visit(&current.last)
		}
		return
	}

	wanted := f.squares(e)
	if !f.has(optionLegal | optionPseudolegal) {
		for child := e.firstChild(); child != nil; child = e.nextChild(child) {
			if f.accepts(&child.last, child.isSecondary(), &wanted) && f.annotate(e, child) && !visit(&child.last) {
				return
			}
		}
		return
	}
	var last move
	current.pseudolegalMoves(func(m move) bool {
		if !f.accepts(&m, false, &wanted) || f.has(optionLegal) && !current.isLegal(&m) {
			return true
		}
		if m.promotion != empty && last.promotion != empty && m.from == last.from && m.to == last.to {
			return true
		}
		last = m
		return visit(&m)
	})
}

// annotate evaluates the comment after a move filter at the position after the move.
func (f *moveFilter) annotate(e *env, p *position) bool {
	if f.comment != nil {
		old := e.enter(p)
		f.comment(e)
		e.leave(old)
	}
	return true
}

func (f *moveFilter) squares(e *env) (wanted [4]bitboard) {
	for i, set := range f.sets {
		if set != nil {
			wanted[i], _ = set(e)
		}
	}
	return wanted
}

func (f *moveFilter) accepts(m *move, secondary bool, wanted *[4]bitboard) bool {
	squares := [4]square{moveFrom: m.from, moveTo: m.to, moveCapture: m.captured, moveEnPassantSquare: noSquare}
	if m.kind == enPassantMove {
		squares[moveEnPassantSquare] = m.captured
	}
	for i, set := range f.sets {
		if set != nil && !wanted[i].has(squares[i]) {
			return false
		}
	}
	if promotions := f.options & promotionOptions; promotions != 0 && promotions>>m.promotion.kind()&1 == 0 {
		return false
	}
	return f.hasKind(m) && (!f.has(optionPrimary) || !secondary) && (!f.has(optionSecondary) || secondary)
}

// hasKind reports whether the move has the kind that the options name.
func (f *moveFilter) hasKind(m *move) bool {
	wanted := f.options & (optionEnPassant | optionNull | optionCastle)
	switch m.kind {
	case enPassantMove:
		return wanted&^optionEnPassant == 0
	case nullMove:
		return wanted&^optionNull == 0
	case castleKingside:
		return wanted == 0 || wanted&optionCastleKingside != 0
	case castleQueenside:
		return wanted == 0 || wanted&optionCastleQueenside != 0
	}
	return wanted == 0
}
