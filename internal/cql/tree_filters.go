package cql

import "math"

func init() {
	defineCondition("mainline", func(e *env) bool { return e.pos.depth == 0 })
	defineCondition("variation", func(e *env) bool { return e.pos.depth > 0 })
	defineCondition("terminal", func(e *env) bool { return e.childOf(e.pos) == nil })
	defineCondition("virtualmainline", func(e *env) bool { return e.pos.inVirtualMainLine() })
	defineCondition("primary", func(e *env) bool { return e.pos.parent != nil && !e.pos.isSecondary() })
	defineCondition("secondary", func(e *env) bool { return e.pos.isSecondary() })
	defineCondition("try", func(e *env) bool { return e.pos.isTry() })

	defineNumber("depth", func(e *env) (int, bool) { return e.pos.depth, true })
	defineNumber("ply", func(e *env) (int, bool) { return e.pos.ply, true })
	defineNumber("movenumber", func(e *env) (int, bool) { return e.pos.number, true })
	defineNumber("positionid", func(e *env) (int, bool) { return e.pos.id, true })

	definePosition("initial", func(e *env) *position {
		if e.pos.parent != nil {
			return nil
		}
		return e.pos
	})
	definePosition("initialposition", func(e *env) *position { return &e.tree.positions[0] })
	definePosition("currentposition", func(e *env) *position { return e.pos })
	definePosition("parent", func(e *env) *position { return e.pos.parent })
	define("child", parseChild)
	define("position", func(p *parser, _ token) *node {
		return p.newNode("position", positionValue, func(c *compiler, n *node) filter {
			number := c.compile(n.args[0]).number
			return positionFilter(func(e *env) *position {
				id, ok := number(e)
				if !ok {
					return nil
				}
				return e.positionWith(id)
			})
		}, p.value(numberValue, rootLevel))
	})

	define("lca", pairFunction(positionValue, func(find func(*env) (a, b *position)) filter {
		return positionFilter(func(e *env) *position { return commonAncestor(find(e)) })
	}))
	define("distance", pairFunction(numberValue, func(find func(*env) (a, b *position)) filter {
		return numberFilter(func(e *env) (int, bool) {
			a, b := find(e)
			last := commonAncestor(a, b)
			if last == nil {
				return 0, false
			}
			return a.ply + b.ply - 2*last.ply, true
		})
	}))
	for name, related := range map[string]func(a, b *position) bool{"ancestor": relations["[<]"], "descendant": relations["[>]"]} {
		define(name, pairFunction(noValue, func(find func(*env) (a, b *position)) filter {
			return conditionFilter(func(e *env) bool {
				a, b := find(e)
				return a != nil && b != nil && related(a, b)
			})
		}))
	}
	define("find", parseFind)
	define("echo", parseEcho)
}

// isSecondary reports whether the last move starts a variation.
func (p *position) isSecondary() bool { return p.parent != nil && p.parent.child != p }

// inVirtualMainLine reports whether only Black starts variations on the way to p.
func (p *position) inVirtualMainLine() bool {
	for ; p.depth > 0; p = p.parent {
		if p.isSecondary() && p.parent.turn == white {
			return false
		}
	}
	return true
}

// isTry reports whether White starts exactly one variation on the way to p.
func (p *position) isTry() bool {
	count := 0
	for ; p.depth > 0; p = p.parent {
		if p.isSecondary() && p.parent.turn == white {
			count++
		}
	}
	return count == 1
}

// commonAncestor returns the last position before which the ways to a and b are the same.
func commonAncestor(a, b *position) *position {
	if a == nil || b == nil {
		return nil
	}
	for a != b {
		if a.ply > b.ply {
			a = a.parent
		} else if b.ply > a.ply {
			b = b.parent
		} else {
			a, b = a.parent, b.parent
		}
	}
	return a
}

// positionWith returns the position with a number, or nil.
func (e *env) positionWith(id int) *position {
	if id < 0 {
		return nil
	}
	if !e.query.options.variations {
		for id >= len(e.tree.positions) {
			if e.tree.extend() == nil {
				return nil
			}
		}
		return &e.tree.positions[id]
	}
	for i := range e.tree.positions {
		if e.tree.positions[i].id == id {
			return &e.tree.positions[i]
		}
	}
	return nil
}

// relations contains the operators that compare the places of two positions in the game.
var relations = map[string]func(a, b *position) bool{
	"[<]":  func(a, b *position) bool { return a.isAncestorOf(b) },
	"[<=]": func(a, b *position) bool { return a == b || a.isAncestorOf(b) },
	"[>]":  func(a, b *position) bool { return b.isAncestorOf(a) },
	"[>=]": func(a, b *position) bool { return a == b || b.isAncestorOf(a) },
}

// relation parses the right operand of an operator such as [<]. The value is the left
// operand, and the operators are right associative.
func (p *parser) relation(_ token, left *node, symbol token) *node {
	return p.newNode(symbol.text, positionValue, func(c *compiler, n *node) filter {
		left, right := c.compile(n.args[0]).position, c.compile(n.args[1]).position
		related := relations[n.name]
		return positionFilter(func(e *env) *position {
			a, _ := left(e)
			b, _ := right(e)
			if a == nil || b == nil || !related(a, b) {
				return nil
			}
			return a
		})
	}, left, p.value(positionValue, compareLevel))
}

// pairFunction returns the parse function of a filter with two positions, such as
// lca(x y). The function find returns nil for a position that does not exist.
func pairFunction(kind valueKind, build func(find func(*env) (a, b *position)) filter) func(*parser, token) *node {
	return func(p *parser, tok token) *node {
		args := p.list(tok)
		if len(args) != 2 || args[0].kind != positionValue || args[1].kind != positionValue {
			p.fail(tok, "%q takes two positions, such as %s(parent currentposition)", tok.text, tok.text)
		}
		return p.newNode(tok.text, kind, func(c *compiler, n *node) filter {
			first, second := c.compile(n.args[0]).position, c.compile(n.args[1]).position
			return build(func(e *env) (a, b *position) {
				a, _ = first(e)
				b, _ = second(e)
				return a, b
			})
		}, args...)
	}
}

// parseChild parses "child" or "child(1)".
func parseChild(p *parser, _ token) *node {
	index := p.literalNumber(0)
	if p.accept("(") {
		p.apart(func() { index = p.value(numberValue, lowest) })
		p.expect(")")
	}
	return p.newNode("child", positionValue, func(c *compiler, n *node) filter {
		number := c.compile(n.args[0]).number
		return positionFilter(func(e *env) *position {
			index, ok := number(e)
			if !ok || index < 0 {
				return nil
			}
			child := e.childOf(e.pos)
			for ; child != nil && index > 0; index-- {
				child = child.sibling
			}
			return child
		})
	}, index)
}

// at parses the filter after position:, and evaluates it at that position.
func (p *parser) at(_ token, left *node, _ token) *node {
	right := p.filter(atLevel)
	return p.newNode(":", right.kind, func(c *compiler, n *node) filter {
		find := c.compile(n.args[0]).position
		return c.compile(n.args[1]).wrap(func(e *env, evaluate func(*env) bool) bool {
			target, ok := find(e)
			if !ok {
				return false
			}
			old := e.enter(target)
			defer e.leave(old)
			return evaluate(e)
		})
	}, left, right)
}

// eachFrom calls the function with a position and the positions after it, until it returns
// false. A line comes before its variations, and the last variation comes first.
func (e *env) eachFrom(start *position, visit func(*position) bool) bool {
	last := start
	for p := start; p != nil; p = e.childOf(p) {
		if !visit(p) {
			return false
		}
		last = p
	}
	for p := last; p != start; p = p.parent {
		for next := p.sibling; next != nil; next = next.sibling {
			if !e.eachFrom(next, visit) {
				return false
			}
		}
	}
	return true
}

// eachBack calls the function with p and the positions before it, until it returns false.
func eachBack(p *position, visit func(*position) bool) {
	for ; p != nil && visit(p); p = p.parent {
	}
}

// parseFind parses the parameters of "find" in any order, and the filter.
func parseFind(p *parser, _ token) *node {
	var low, high *node
	all, backward := false, false
	for {
		switch {
		case p.acceptName("quiet"):
			continue
		case p.accept("<--"):
			backward = true
			continue
		case p.acceptName("all"):
			all = true
			continue
		}
		if first, last := p.optionalRange(); low == nil && first != nil {
			low, high = first, last
			continue
		}
		break
	}
	filter := p.filter(lowest)
	n := p.newNode("find", positionValue, buildFind, filter, low, high)
	if all || low != nil {
		n.name = "find all"
		n.kind = numberValue
	}
	if backward {
		n.name += " <--"
	}
	n.option = backward
	return n
}

func buildFind(c *compiler, n *node) filter {
	match := c.compile(n.args[0]).match
	backward := n.option
	search := func(e *env, visit func(p *position) bool) {
		start := e.pos
		old := e.enter(start)
		defer e.leave(old)
		check := func(p *position) bool {
			e.pos = p
			return !match(e) || visit(p)
		}
		if backward {
			eachBack(start, check)
		} else {
			e.eachFrom(start, check)
		}
	}
	if n.kind == positionValue {
		return positionFilter(func(e *env) *position {
			var found *position
			search(e, func(p *position) bool {
				found = p
				return false
			})
			return found
		})
	}
	limits := c.limits(n.args[1], n.args[2], 1, math.MaxInt)
	return numberFilter(func(e *env) (int, bool) {
		low, high, ok := limits(e)
		if !ok {
			return 0, false
		}
		count := 0
		search(e, func(*position) bool {
			count++
			return true
		})
		return count, count >= low && count <= high
	})
}

// parseEcho parses echo(source target) F.
func parseEcho(p *parser, _ token) *node {
	p.acceptName("quiet")
	p.expect("(")
	var variables [2]*variable
	for i := range variables {
		name := p.tok
		if name.kind != nameToken {
			p.unexpected("the name of a variable")
		}
		p.advance()
		variables[i] = p.declare(name.text)
		p.setKind(name, variables[i], positionValue, false)
	}
	p.expect(")")
	inAll := p.acceptName("in")
	if inAll {
		p.expectName("all")
	}
	body := p.filter(lowest)
	kind := noValue
	if body.kind == numberValue || body.kind == setValue {
		kind = numberValue
	}
	n := p.newNode("echo", kind, buildEcho, body)
	n.number = variables[0].index
	n.variable = variables[1]
	n.option = inAll
	return n
}

func buildEcho(c *compiler, n *node) filter {
	body := c.compile(n.args[0])
	source, target, inAll := n.number, n.variable.index, n.option

	// each evaluates the body at all other positions, until the function returns false.
	each := func(e *env, evaluate func() bool) {
		start := e.pos
		oldSource, oldTarget := e.values[source], e.values[target]
		e.values[source] = value{bound: true, position: start}
		old := e.enter(start)
		for i := 0; i < len(e.tree.positions) || e.tree.extend() != nil; i++ {
			p := &e.tree.positions[i]
			if p == start && !inAll {
				continue
			}
			e.pos = p
			e.values[target] = value{bound: true, position: p}
			if !evaluate() {
				break
			}
		}
		e.leave(old)
		e.values[source], e.values[target] = oldSource, oldTarget
	}
	matchesAll := n.args[0].effects
	f := conditionFilter(func(e *env) bool {
		found := false
		each(e, func() bool {
			found = body.match(e) || found
			return !found || matchesAll
		})
		return found
	})
	if n.kind == noValue {
		return f
	}
	number := sizeOf(body)
	f.number = func(e *env) (int, bool) {
		best, found := 0, false
		each(e, func() bool {
			if value, ok := number(e); ok && (!found || value > best) {
				best, found = value, true
			}
			return true
		})
		return best, found
	}
	return f
}
