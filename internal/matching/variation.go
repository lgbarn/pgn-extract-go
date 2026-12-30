// Package matching provides game filtering by tags and positions.
package matching

import (
	"bufio"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
	"github.com/lgbarn/pgn-extract-go/internal/parser"
	"github.com/lgbarn/pgn-extract-go/internal/processing"
)

// VariationMatcher matches games against lines of moves.
type VariationMatcher struct {
	lines []moveLine
	// If true, match the lines anywhere in the game (not just from the beginning)
	matchAnywhere bool
	// If true, match the moves only in the order of the line
	exactOrder bool
}

// moveLine has a place for each half-move of a line.
type moveLine []linePlace

// linePlace has the moves that a game can have at one half-move, or the moves that it must
// not have. A place without moves permits every move.
type linePlace struct {
	moves      []string // in SAN, without a check symbol
	isExcluded bool
}

func (p linePlace) permits(move string) bool {
	return len(p.moves) == 0 || slices.Contains(p.moves, move) != p.isExcluded
}

// NewVariationMatcher creates a new variation matcher.
func NewVariationMatcher() *VariationMatcher {
	return &VariationMatcher{}
}

// LoadFromFile loads lines of moves from a file, which has one on each line.
func (vm *VariationMatcher) LoadFromFile(filename string) error {
	file, err := os.Open(filename) // #nosec G304 -- the user names the file
	if err != nil {
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for lineNum := 1; scanner.Scan(); lineNum++ {
		line := strings.TrimSpace(scanner.Text())
		if IsComment(line) {
			continue
		}
		if err := vm.AddLine(line); err != nil {
			return fmt.Errorf("line %d: %w", lineNum, err)
		}
	}

	return scanner.Err()
}

// AddLine adds a line of moves, such as "1. e4 c5 2. Nf3|c3 *". In place of a move, a line can
// have * for any move, several moves with | between them, or ! before the moves that a game
// must not have.
func (vm *VariationMatcher) AddLine(text string) error {
	var line moveLine
	board := engine.NewInitialBoard() // nil if the position before the next place is not known
	notSAN := "and the line is not legal from the start position"
	for _, field := range parseMoveSequence(text) {
		place, move, err := parsePlace(field, board)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(place.moves, isNotSAN) {
			return fmt.Errorf("%q is not in SAN, %s", field, notSAN)
		}
		line = append(line, place)
		if len(place.moves) != 1 || place.isExcluded {
			notSAN = "which is necessary after *, ! or different moves"
		}
		if move == nil || !engine.ApplyMove(board, move) {
			board = nil
		}
	}
	if len(line) > 0 {
		vm.lines = append(vm.lines, line)
	}
	return nil
}

var withoutParentheses = strings.NewReplacer("(", "", ")", "")

// parsePlace returns the place for a text such as Nf3, Nf3|c3, !Nf3 or *. It converts the moves
// to SAN if they are legal, because the moves of the games are in SAN. It also returns the
// move to the next position, or nil if that position is not known.
func parsePlace(text string, board *chess.Board) (linePlace, *chess.Move, error) {
	var place linePlace
	if text == "*" {
		return place, nil, nil
	}
	moves, isExcluded := strings.CutPrefix(withoutParentheses.Replace(text), "!")
	place.isExcluded = isExcluded
	var legalMove *chess.Move
	for alternative := range strings.SplitSeq(moves, "|") {
		move := parser.DecodeMove(normalizeMove(alternative))
		if move.Class == chess.UnknownMove {
			return place, nil, fmt.Errorf("%q is not a move", text)
		}
		san := move.Text
		if board != nil && engine.IsLegalMove(board, move) {
			san = engine.SAN(board, move)
			legalMove = move
		}
		if san = normalizeMove(san); !slices.Contains(place.moves, san) {
			place.moves = append(place.moves, san)
		}
	}
	if isExcluded || len(place.moves) > 1 {
		return place, nil, nil
	}
	return place, legalMove, nil
}

func isNotSAN(move string) bool {
	return !processing.IsSAN(move)
}

// MatchGame reports whether a game has one of the lines. Without lines, all games match.
func (vm *VariationMatcher) MatchGame(game *chess.Game) bool {
	for _, line := range vm.lines {
		if vm.matchLine(game, line) {
			return true
		}
	}

	return len(vm.lines) == 0
}

// matchLine reports whether the game starts with the line, or has it at any point when
// matchAnywhere is set.
func (vm *VariationMatcher) matchLine(game *chess.Game, line moveLine) bool {
	for move := game.Moves; move != nil; move = move.Next {
		if vm.startsWithLine(move, line) {
			return true
		}
		if !vm.matchAnywhere {
			return false
		}
	}

	return false
}

// startsWithLine reports whether the moves from move onward start with the line. Each side can
// make its moves in any order, unless exactOrder is set.
func (vm *VariationMatcher) startsWithLine(move *chess.Move, line moveLine) bool {
	var made []string
	for ply := range line {
		if move == nil {
			return false
		}
		text := normalizeMove(move.Text)
		if vm.exactOrder && !line[ply].permits(text) || !vm.exactOrder && !line.permitsSomewhere(ply, text) {
			return false
		}
		made = append(made, text)
		move = move.Next
	}
	if vm.exactOrder {
		return true
	}

	owners := make([]int, len(line)) // the half-move that each place is for, counted from 1
	seen := make([]bool, len(line))
	for ply := range made {
		clear(seen)
		if !line.findPlace(ply, made, owners, seen) {
			return false
		}
	}
	return true
}

// permitsSomewhere reports whether a side can make a move at one of its places in the line. A
// move that the side must not make at one place is not permitted at its other places.
func (line moveLine) permitsSomewhere(ply int, move string) bool {
	found := false
	for i := ply % 2; i < len(line); i += 2 {
		switch {
		case line[i].permits(move):
			found = true
		case line[i].isExcluded:
			return false
		}
	}
	return found
}

// findPlace gives a half-move its own place in the line. It moves other half-moves to other
// places if that is necessary.
func (line moveLine) findPlace(ply int, made []string, owners []int, seen []bool) bool {
	for i := ply % 2; i < len(line); i += 2 {
		if seen[i] || !line[i].permits(made[ply]) {
			continue
		}
		seen[i] = true
		if owners[i] == 0 || line.findPlace(owners[i]-1, made, owners, seen) {
			owners[i] = ply + 1
			return true
		}
	}
	return false
}

// parseMoveSequence parses a line of moves into individual move texts.
func parseMoveSequence(line string) []string {
	var moves []string

	for part := range strings.FieldsSeq(line) {
		// Remove a move number with its dots ("1.", "1...", "1.e4", "...")
		if i := strings.LastIndexByte(part, '.'); i >= 0 && strings.Trim(part[:i], "0123456789.") == "" {
			part = part[i+1:]
		}
		if part != "" {
			moves = append(moves, part)
		}
	}

	return moves
}

// normalizeMove normalizes a move text for comparison.
func normalizeMove(text string) string {
	// Remove annotations, check symbols, etc.
	return strings.TrimRight(strings.TrimSpace(text), "+#!?")
}

// HasCriteria returns true if any matching criteria are set.
func (vm *VariationMatcher) HasCriteria() bool {
	return len(vm.lines) > 0
}

// SetMatchAnywhere enables matching lines anywhere in the game.
func (vm *VariationMatcher) SetMatchAnywhere(anywhere bool) {
	vm.matchAnywhere = anywhere
}

// SetExactOrder makes lines match only in their own move order.
func (vm *VariationMatcher) SetExactOrder(exact bool) {
	vm.exactOrder = exact
}

// Match implements GameMatcher interface.
func (vm *VariationMatcher) Match(game *chess.Game) bool {
	return vm.MatchGame(game)
}

// Name implements GameMatcher interface.
func (vm *VariationMatcher) Name() string {
	return "VariationMatcher"
}
