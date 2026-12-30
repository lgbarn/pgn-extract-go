package cql

// This file contains the forms that pgn-extract had before it could read all of CQL.

func init() {
	define("attack", func(p *parser, _ token) *node {
		return p.newNode("->", setValue, buildAttack, p.oldPieces(anyPiece), p.oldPieceOrSquare(anyPiece))
	})
	define("count", func(p *parser, _ token) *node {
		return p.newNode("count", numberValue, buildSize, p.oldPieces(anyPiece))
	})
	define("material", func(p *parser, _ token) *node {
		s := p.optionalSide(nameToken, stringToken)
		if s == noSide {
			p.unexpected(`"white" or "black"`)
		}
		n := p.newNode("material", numberValue, func(_ *compiler, n *node) filter {
			c := n.side.color()
			return numberFilter(func(e *env) (int, bool) { return e.pos.power(e.pos.colors[c]), true })
		})
		n.side = s
		return n
	})
}

// oldNumbers contains the filters that are valid only as a part of a comparison.
var oldNumbers = map[string]bool{"count": true, "material": true}

func (p *parser) rejectOldNumber(start token, n *node) {
	if oldNumbers[n.name] {
		p.fail(start, "%q returns a number and must be used in a comparison", n.name)
	}
}

// oldPieces parses a designator without squares. The meaning of ? depends on the filter.
func (p *parser) oldPieces(questionMark pieceSet) *node {
	n := p.oldDesignator(questionMark, true, false)
	if n == nil {
		p.unexpected("a piece")
	}
	return n
}

// oldSquares parses a designator without pieces.
func (p *parser) oldSquares() *node {
	n := p.oldDesignator(0, false, true)
	if n == nil {
		p.unexpected("a square")
	}
	return n
}

func (p *parser) oldPieceOrSquare(questionMark pieceSet) *node {
	n := p.oldDesignator(questionMark, true, true)
	if n == nil {
		p.unexpected("a piece or a square")
	}
	return n
}

// oldDesignator returns nil if the current token is not a designator of the given form.
func (p *parser) oldDesignator(questionMark pieceSet, pieces, squares bool) *node {
	tok := p.tok
	if tok.is("?") && pieces {
		tok.pieces = questionMark
	} else if tok.kind != designatorToken || (tok.pieces != 0) != pieces && (tok.squares != nil) != squares {
		return nil
	}
	p.advance()
	return p.designator(tok)
}

// oldPiece parses "piece K g1", after the word "piece".
func (p *parser) oldPiece() *node {
	n, on := p.oldPieces(anyContent), p.oldSquares()
	n.squares = on.squares
	return n
}

// oldPin parses "pin N b K". It returns nil if the text is not three designators of pieces.
func (p *parser) oldPin() *node {
	start := p.tok
	var parts [3]*node
	for i := range parts {
		if parts[i] = p.oldDesignator(anyContent, true, false); parts[i] == nil {
			if i > 0 {
				p.reset(start.pos)
			}
			return nil
		}
	}
	return p.newNode("->", setValue, buildAttack, parts[1], parts[0], parts[2])
}
