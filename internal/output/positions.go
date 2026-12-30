package output

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/config"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
	"github.com/lgbarn/pgn-extract-go/internal/hashing"
)

// FEN returns the FEN of a position in the form that the configuration selects.
func FEN(board *chess.Board, cfg *config.Config) string {
	form := engine.FENForm{RookFiles: cfg.Chess960Mode, LegalEnPassant: cfg.SuppressRedundantEPInfo}
	return form.Write(board)
}

// fenComment returns the FEN of a position as the text of a comment. The usual format applies
// if the configuration has no other one.
func fenComment(board *chess.Board, cfg *config.Config, usualFormat string) string {
	return fmt.Sprintf(cmp.Or(cfg.Annotation.FENCommentFormat, usualFormat), FEN(board, cfg))
}

// positionHash returns the Zobrist hash of a position in the form of the HashCode tag.
func positionHash(board *chess.Board) string {
	return fmt.Sprintf("%016x", hashing.GenerateZobristHash(board))
}

// evaluation returns the evaluation of a position in pawns.
func evaluation(board *chess.Board) string {
	const tenths = 10
	return strconv.FormatFloat(float64(engine.Evaluate(board))/tenths, 'f', 2, 64)
}

// positionComments returns the comments that the configuration adds after each move. The board
// shows the position after the move, or is nil if the position is not known.
func positionComments(board *chess.Board, cfg *config.Config) []string {
	if board == nil {
		return nil
	}
	var comments []string
	if cfg.Annotation.AddEvaluation {
		comments = append(comments, evaluation(board))
	}
	if cfg.Annotation.AddFENComments {
		comments = append(comments, fenComment(board, cfg, "%s"))
	}
	if cfg.Annotation.AddHashComments {
		comments = append(comments, positionHash(board))
	}
	return comments
}

// finalPositionComment returns the comment with the final position of a game, or nothing if the
// configuration does not add it. The FEN comment of the last move makes it unnecessary.
func finalPositionComment(game *chess.Game, board *chess.Board, cfg *config.Config) string {
	if !cfg.Annotation.AddFinalFEN || cfg.Annotation.AddFENComments || game.Moves == nil || board == nil {
		return ""
	}
	return fenComment(board, cfg, `"%s"`)
}

// ReplaceComments replaces each comment that has the text of cfg.Annotation.ReplacedComment by
// the FEN of its position.
func ReplaceComments(game *chess.Game, cfg *config.Config) {
	board := engine.NewBoardForGame(game)
	replaceComments(game.PrefixComment, board, cfg)
	replaceCommentsInLine(game.Moves, board, cfg)
}

// replaceCommentsInLine replaces the comments in a line and its variations. The board shows the
// position before the first move, and the function changes it. The line ends at an illegal move,
// because the later positions are not known.
func replaceCommentsInLine(moves *chess.Move, board *chess.Board, cfg *config.Config) {
	for move := moves; move != nil; move = move.Next {
		for _, variation := range move.Variations {
			replaceComments(variation.PrefixComment, board, cfg)
			replaceCommentsInLine(variation.Moves, board.Copy(), cfg)
		}
		if !engine.ApplyMove(board, move) {
			return
		}
		replaceComments(move.AllComments(), board, cfg)
	}
}

// replaceComments replaces the comments of one place in a game.
func replaceComments(comments []*chess.Comment, board *chess.Board, cfg *config.Config) {
	for _, comment := range comments {
		// The text can have line breaks from the output of another program.
		if strings.Join(strings.Fields(comment.Text), " ") == cfg.Annotation.ReplacedComment {
			comment.Text = fenComment(board, cfg, "%s")
		}
	}
}
