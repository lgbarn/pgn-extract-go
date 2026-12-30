// analysis.go - Game analysis, validation, and fixing functions
package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/config"
	"github.com/lgbarn/pgn-extract-go/internal/cql"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
	"github.com/lgbarn/pgn-extract-go/internal/output"
	"github.com/lgbarn/pgn-extract-go/internal/processing"
)

// GameAnalysis is a type alias for backward compatibility.
type GameAnalysis = processing.GameAnalysis

// ValidationResult is a type alias for backward compatibility.
type ValidationResult = processing.ValidationResult

// analyzeGame replays a game and analyzes it for various features.
// This is a thin wrapper around processing.AnalyzeGame.
func analyzeGame(game *chess.Game) (*chess.Board, *GameAnalysis) {
	return processing.AnalyzeGame(game)
}

// replayGame replays a game from the initial position to get the final board state.
// This is a thin wrapper around processing.ReplayGame.
func replayGame(game *chess.Game) *chess.Board {
	return processing.ReplayGame(game)
}

// validateGame validates all moves in a game are legal.
// This is a thin wrapper around processing.ValidateGame.
func validateGame(game *chess.Game) *ValidationResult {
	return processing.ValidateGame(game)
}

// matchesCQL checks if any position in the game matches the CQL query.
func matchesCQL(game *chess.Game, cqlNode cql.Node) bool {
	board := engine.NewBoardForGame(game)

	// Create evaluator once and reuse for all positions
	eval := cql.NewEvaluatorWithGame(board, game)

	// Check starting position
	if eval.Evaluate(cqlNode) {
		return true
	}

	// Check each position after a move
	for move := game.Moves; move != nil; move = move.Next {
		if !engine.ApplyMove(board, move) {
			break
		}
		// Board is modified in place, evaluator already has pointer to it
		if eval.Evaluate(cqlNode) {
			return true
		}
	}

	return false
}

// fixGame attempts to fix common issues in a game.
func fixGame(game *chess.Game) bool {
	fixed := fixMissingTags(game)
	fixed = fixResultTag(game) || fixed
	fixed = fixDateFormat(game) || fixed
	fixed = cleanAllTags(game) || fixed
	return fixed
}

// fixMissingTags adds placeholder values for missing required tags.
func fixMissingTags(game *chess.Game) bool {
	requiredTags := map[string]string{
		"Event":  "?",
		"Site":   "?",
		"Date":   "????.??.??",
		"Round":  "?",
		"White":  "?",
		"Black":  "?",
		"Result": "*",
	}

	fixed := false
	for tag, defaultValue := range requiredTags {
		if game.GetTag(tag) == "" {
			game.SetTag(tag, defaultValue)
			fixed = true
		}
	}
	return fixed
}

// checkStartPosition returns an error if the tags for the start position of a game are not
// correct. It adds the SetUp tag that belongs to a FEN tag, and with -addfencastling the
// castling rights.
func checkStartPosition(game *chess.Game, cfg *config.Config) error {
	fen, ok := game.Tags["FEN"]
	if !ok {
		if game.Tags["SetUp"] == "1" {
			return errors.New("SetUp tag without a FEN tag, using the standard initial position")
		}
		return nil
	}
	board, err := engine.NewBoardFromFEN(fen)
	if err != nil {
		return fmt.Errorf("invalid FEN tag, using the standard initial position: %w", err)
	}
	if !game.HasTag("SetUp") {
		game.Tags["SetUp"] = "1"
	}
	if cfg.Annotation.AddFENCastling {
		addCastlingRights(game, board, cfg)
	}
	if err := engine.CheckSideToMove(board); err != nil {
		return fmt.Errorf("invalid FEN tag: %q: %w", fen, err)
	}
	return nil
}

// addCastlingRights corrects a FEN tag that has no castling rights. The board shows the position
// of the tag. A game with a Variant tag stays as it is, because its rules can be different.
func addCastlingRights(game *chess.Game, board *chess.Board, cfg *config.Config) {
	if game.HasTag("Variant") || !engine.AddCastlingRights(board) {
		return
	}
	game.Tags["FEN"] = output.FEN(board, cfg)
}

// reconcileResult makes the Result tag and the result after the moves agree.
// Checkmate, stalemate or insufficient material on the board decides the result. Otherwise the
// result after the moves replaces a different tag, unless it is "*" (unknown).
func reconcileResult(game *chess.Game) {
	lastMove := game.LastMove()
	if lastMove == nil {
		return
	}

	result := lastMove.TerminatingResult
	if validateGame(game).Valid {
		board := replayGame(game)
		switch {
		case engine.IsStalemate(board), engine.HasInsufficientMaterial(board) && engine.HasStandardRules(game):
			result = "1/2-1/2"
		case engine.IsCheckmate(board) && board.ToMove == chess.White:
			result = "0-1"
		case engine.IsCheckmate(board):
			result = "1-0"
		}
	}
	if result == "" || result == "*" {
		return
	}
	game.SetTag("Result", result)
	lastMove.TerminatingResult = result
}

// resultConflict returns a message if the Result tag and the result after the moves differ. A
// result of "*" after the moves agrees with each tag, because it can mean an unknown result.
func resultConflict(game *chess.Game) string {
	lastMove := game.LastMove()
	if lastMove == nil {
		return ""
	}
	tag, result := game.GetTag("Result"), lastMove.TerminatingResult
	if result == "" || result == "*" || tag == result || (tag == "1/2" && result == "1/2-1/2") {
		return ""
	}
	return fmt.Sprintf("the Result tag %q and the result after the moves, %s, are not the same", tag, result)
}

// nullMovePly returns the ply of the first null move in the main line, or 0 if there is none.
func nullMovePly(game *chess.Game) int {
	ply := 1
	for move := game.Moves; move != nil; move, ply = move.Next, ply+1 {
		if move.IsNull() {
			return ply
		}
	}
	return 0
}

// fixResultTag normalizes invalid result tags.
func fixResultTag(game *chess.Game) bool {
	resultTag := game.GetTag("Result")
	validResults := map[string]bool{"1-0": true, "0-1": true, "1/2-1/2": true, "*": true}

	if validResults[resultTag] {
		return false
	}

	normalized := strings.ToLower(strings.TrimSpace(resultTag))
	var newResult string

	switch normalized {
	case "1-0", "1:0", "white", "white wins":
		newResult = "1-0"
	case "0-1", "0:1", "black", "black wins":
		newResult = "0-1"
	case "1/2", "draw", "1/2-1/2", "1/2:1/2", "0.5-0.5", "0.5:0.5":
		newResult = "1/2-1/2"
	default:
		newResult = "*"
	}

	game.SetTag("Result", newResult)
	return true
}

// fixDateFormat normalizes a date to the PGN form YYYY.MM.DD: it changes the
// separators to dots and adds the leading zero to a one-digit month or day.
func fixDateFormat(game *chess.Game) bool {
	date := game.GetTag("Date")
	if date == "" || date == "????.??.??" {
		return false
	}

	normalizedDate := strings.ReplaceAll(date, "/", ".")
	normalizedDate = strings.ReplaceAll(normalizedDate, "-", ".")
	if fields := strings.Split(normalizedDate, "."); len(fields) == 3 && len(fields[0]) == 4 {
		for i, field := range fields[1:] {
			if len(field) == 1 && field[0] >= '1' && field[0] <= '9' {
				fields[i+1] = "0" + field
			}
		}
		normalizedDate = strings.Join(fields, ".")
	}

	if normalizedDate == date {
		return false
	}

	game.SetTag("Date", normalizedDate)
	return true
}

// cleanAllTags trims whitespace and removes control characters from all tags.
func cleanAllTags(game *chess.Game) bool {
	fixed := false
	for tag, value := range game.Tags {
		cleaned := cleanString(strings.TrimSpace(value))
		if cleaned != value {
			game.Tags[tag] = cleaned
			fixed = true
		}
	}
	return fixed
}

// cleanString removes control characters and fixes common encoding issues
func cleanString(s string) string {
	var result strings.Builder
	for _, r := range s {
		// Keep printable ASCII, space, and common Unicode
		if r >= 32 && r != 127 {
			result.WriteRune(r)
		}
	}
	return result.String()
}
