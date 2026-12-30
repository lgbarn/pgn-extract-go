package cql

import (
	"math"
	"strconv"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
)

// This file contains filters that read the clock times and the evaluations which Lichess,
// Chess.com and other programs write into comments, such as [%clk 0:05:00] and
// [%eval 0.35]. Official CQL does not have them. The format of the commands comes from
// https://github.com/mliebelt/pgn-spec-commented/blob/main/pgn-spec-supplement.md.

func init() {
	defineOwn("clock", func(p *parser, _ token) *node {
		n := p.newNode("clock", numberValue, func(_ *compiler, n *node) filter {
			return numberFilter(func(e *env) (int, bool) {
				q := e.pos
				if n.side != noSide && q.parent != nil && q.parent.turn != n.side.color() {
					q = q.parent // the last move of the other side
				}
				milliseconds, ok := q.clockTime()
				return milliseconds / 1000, ok && (n.side == noSide || q.parent.turn == n.side.color())
			})
		})
		n.side = p.optionalSide(nameToken)
		return n
	})
	defineOwn("timespent", plain("timespent", numberValue, numberFilter(func(e *env) (int, bool) {
		milliseconds, ok := e.timeSpent()
		return milliseconds / 1000, ok
	})))
	defineOwn("eval", func(p *parser, _ token) *node {
		n := p.newNode("eval", numberValue, func(_ *compiler, n *node) filter {
			c := n.side.color()
			return numberFilter(func(e *env) (int, bool) { return e.pos.evaluation(c) })
		})
		if n.side = p.optionalSide(nameToken); n.side == noSide {
			n.side = whiteSide
		}
		return n
	})
	defineOwn("evalloss", plain("evalloss", numberValue, numberFilter(func(e *env) (int, bool) { return e.pos.evaluationLoss() })))
}

// eachComment yields the comments after the move that led to p, in the order of
// [chess.Move.AllComments], but without a new list for each move.
func (p *position) eachComment(yield func(text string) bool) {
	if p.source == nil {
		return
	}
	all := func(comments []*chess.Comment) bool {
		for _, comment := range comments {
			if !yield(comment.Text) {
				return false
			}
		}
		return true
	}
	for _, nag := range p.source.NAGs {
		if !all(nag.Comments) {
			return
		}
	}
	if !all(p.source.Comments) {
		return
	}
	for _, variation := range p.source.Variations {
		if !all(variation.SuffixComment) {
			return
		}
	}
}

// command returns the first parameter of a command in the comments, such as 0:05:00 for
// "clk" and [%clk 0:05:00].
func (p *position) command(name string) (string, bool) {
	for text := range p.eachComment {
		_, rest, found := strings.Cut(text, "[%"+name)
		if parameters, _, closed := strings.Cut(rest, "]"); found && closed && strings.HasPrefix(rest, " ") {
			first, _, _ := strings.Cut(parameters, ",")
			return strings.TrimSpace(first), true
		}
	}
	return "", false
}

// milliseconds converts a time such as 1:05:23 or 0:00:09.8.
func milliseconds(text string) (int, bool) {
	total := 0.0
	for part := range strings.SplitSeq(text, ":") {
		number, err := strconv.ParseFloat(part, 64)
		if err != nil || number < 0 || !isDigit(part[0]) {
			return 0, false
		}
		total = 60*total + number
	}
	return int(math.Round(1000 * total)), total < math.MaxInt32
}

// clockTime returns the time that the clock shows after the last move.
func (p *position) clockTime() (int, bool) {
	text, ok := p.command("clk")
	if !ok {
		return 0, false
	}
	return milliseconds(text)
}

// timeSpent returns how long the last move took. A comment can contain this time. If not,
// it is the difference between two clock times, with the increment of the time control.
func (e *env) timeSpent() (int, bool) {
	if text, ok := e.pos.command("emt"); ok {
		return milliseconds(text)
	}
	now, ok := e.pos.clockTime()
	if !ok {
		return 0, false
	}
	control := parseTimeControl(e.tree.game.GetTag("TimeControl"))
	before, increment := control.time, control.increment
	if previous := e.pos.parent.parent; !control.eachMove && previous != nil && previous.parent != nil {
		if before, ok = previous.clockTime(); !ok {
			return 0, false
		}
	} else if now == before {
		increment = 0 // the clock did not run for the first move
	}
	spent := before + increment - now
	return spent, spent >= 0
}

// timeControl is the first period of the time control of a game, in milliseconds.
type timeControl struct {
	time, increment int
	eachMove        bool // each move has the complete time, as in a correspondence game
}

// parseTimeControl reads the value of the tag TimeControl, such as 300+5, 40/7200:1800, or
// 1/259200 for three days for each move. The result is zero if the time is not known.
func parseTimeControl(tag string) (control timeControl) {
	period, _, _ := strings.Cut(tag, ":")
	period, increment, _ := strings.Cut(period, "+")
	moves, seconds, hasMoves := strings.Cut(period, "/")
	if !hasMoves {
		seconds = moves
	}
	time, err := strconv.Atoi(seconds)
	if err != nil {
		return timeControl{}
	}
	if extra, err := strconv.Atoi(increment); err == nil {
		control.increment = 1000 * extra
	}
	control.time = 1000 * time
	control.eachMove = hasMoves && moves == "1"
	return control
}

// mateValue is the evaluation of a mate in 0 moves, in centipawns.
const mateValue = 10000

// evaluation returns the evaluation of the position in centipawns, from the view of a
// side. A mate in 3 is 9997, or -9997 for the other side.
func (p *position) evaluation(c color) (int, bool) {
	text, ok := p.command("eval")
	if !ok {
		return 0, false
	}
	centipawns := 0
	if mate, isMate := strings.CutPrefix(text, "#"); isMate {
		moves, err := strconv.Atoi(mate)
		if err != nil {
			return 0, false
		}
		centipawns = mateValue - moves
		if strings.HasPrefix(mate, "-") {
			centipawns = -mateValue - moves
		}
	} else {
		pawns, err := strconv.ParseFloat(text, 64)
		if err != nil || math.Abs(pawns) > mateValue {
			return 0, false
		}
		centipawns = int(math.Round(100 * pawns))
	}
	if c == black {
		centipawns = -centipawns
	}
	return centipawns, true
}

// evaluationLimit is the highest evaluation that counts for a loss, as in the average
// centipawn loss of Lichess. A move that is only a slower win is not a mistake.
const evaluationLimit = 1000

// evaluationLoss returns how many centipawns the last move lost for the side that made it.
func (p *position) evaluationLoss() (int, bool) {
	if p.parent == nil {
		return 0, false
	}
	mover := p.parent.turn
	before, known := p.parent.evaluation(mover)
	after, ok := p.evaluation(mover)
	limit := func(centipawns int) int { return min(max(centipawns, -evaluationLimit), evaluationLimit) }
	return max(0, limit(before)-limit(after)), ok && known
}
