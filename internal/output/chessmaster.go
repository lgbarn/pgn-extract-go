package output

import (
	"fmt"
	"io"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/config"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
)

// The Chessmaster format has columns for the move number, the white move, the black move and
// a comment.
const (
	commentColumn   = 35                     // the number of characters before a comment
	blackMovePrefix = "     ...            " // the start of a line without a white move
)

// outputChessmaster writes the main line of a game in the format of the program Chessmaster.
// The C version of pgn-extract is the only description of this format, so the layout is the
// same as there.
func outputChessmaster(game *chess.Game, cfg *config.Config, w io.Writer) {
	width := NewOutputWriter(w, int(cfg.Output.MaxLineLength)).maxLineLength
	fmt.Fprintf(w, "WHITE: %s\nBLACK: %s\n\n", game.Tags["White"], game.Tags["Black"])
	if cfg.Output.KeepComments {
		if comments := appendComments(nil, game.PrefixComment, cfg); len(comments) > 0 {
			writeChessmasterComment(w, comments, 0, width)
		}
	}

	board := engine.NewBoardForGame(game)
	if engine.BoardToFEN(board) != engine.InitialFEN {
		fmt.Fprintf(cfg.LogFile, "%s: game at line %d: the Chessmaster format has no place for the start position of this game\n",
			cfg.CurrentInputFile, game.StartLine)
	}
	place := nextHalfMove(board)
	if game.Moves != nil && !place.isWhite() {
		fmt.Fprintf(w, "%3d. %-15s", place.moveNumber(), "...")
	}
	for move := game.Moves; move != nil; move, place = move.Next, place+1 {
		isWhite := place.isWhite()
		if isWhite {
			fmt.Fprintf(w, "%3d. ", place.moveNumber())
		}
		fmt.Fprintf(w, "%-15s", strings.Replace(withoutCheckSign(move.Text, cfg), "#", "++", 1))
		board = applyMove(board, move)

		var comments []string
		if cfg.Output.KeepComments {
			comments = collectComments(move, cfg)
		}
		comments = append(comments, positionComments(board, cfg)...)
		if move.Next == nil {
			if text := finalPositionComment(game, board, cfg); text != "" {
				comments = append(comments, text)
			}
		}
		isMate := board != nil && engine.IsCheckmate(board)
		hasResult := move.Next == nil && cfg.Output.KeepResults && !isMate
		if isWhite && (len(comments) > 0 || hasResult) {
			fmt.Fprintf(w, "%-15s", "...")
		}

		indent := 0
		if len(comments) > 0 {
			writeChessmasterComment(w, comments, commentColumn, width)
			indent = commentColumn
			if isWhite {
				fmt.Fprint(w, blackMovePrefix)
				indent -= len(blackMovePrefix)
			}
		}
		switch {
		case hasResult:
			fmt.Fprintf(w, "%*s; %s\n", indent, "", chessmasterResult(getGameResult(game)))
			if isWhite && len(comments) == 0 {
				fmt.Fprintln(w, blackMovePrefix)
			}
		case isWhite && move.Next == nil, !isWhite && len(comments) == 0:
			fmt.Fprintln(w)
		}
	}
	fmt.Fprintln(w)
}

// writeChessmasterComment writes the comments of one place behind a semicolon. The text starts
// in the given column, and so do its other lines. The width is the maximum line length.
func writeChessmasterComment(w io.Writer, comments []string, column, width int) {
	const start = ";"
	fmt.Fprint(w, start)
	length := column + len(start)
	for _, word := range strings.Fields(strings.Join(comments, " ")) {
		if length+1+len(word) > width {
			fmt.Fprint(w, "\n", strings.Repeat(" ", column), start)
			length = column + len(start)
		}
		fmt.Fprint(w, " ", word)
		length += 1 + len(word)
	}
	fmt.Fprintln(w)
}

// chessmasterResult returns the text for the result of a game that did not end with mate.
func chessmasterResult(result string) string {
	switch result {
	case "1-0":
		return "and black resigns"
	case "0-1":
		return "and white resigns"
	case "1/2-1/2":
		return "draw"
	default:
		return "incomplete result"
	}
}
