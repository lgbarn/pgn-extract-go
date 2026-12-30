package output

import (
	"encoding/json"
	"io"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/config"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
)

// JSONGame represents a game in JSON format.
type JSONGame struct {
	Tags       map[string]string `json:"tags"`
	Comments   []string          `json:"comments,omitempty"` // comments before the first move
	Moves      []JSONMove        `json:"moves,omitempty"`
	Result     string            `json:"result,omitempty"`
	PlyCount   int               `json:"plyCount,omitempty"`
	FinalFEN   string            `json:"finalFEN,omitempty"`
	InitialFEN string            `json:"initialFEN,omitempty"`
}

// JSONMove represents a move in JSON format.
type JSONMove struct {
	MoveNumber int      `json:"moveNumber,omitempty"`
	Color      string   `json:"color"` // "white" or "black"
	SAN        string   `json:"san"`
	UCI        string   `json:"uci,omitempty"`
	From       string   `json:"from,omitempty"`
	To         string   `json:"to,omitempty"`
	Piece      string   `json:"piece,omitempty"`
	Captured   string   `json:"captured,omitempty"`
	Promotion  string   `json:"promotion,omitempty"`
	NAGs       []string `json:"nags,omitempty"`
	Comments   []string `json:"comments,omitempty"`
	// CommentsBefore holds the comments before the first move of a variation.
	CommentsBefore []string     `json:"commentsBefore,omitempty"`
	Variations     [][]JSONMove `json:"variations,omitempty"`
	Evaluation     json.Number  `json:"evaluation,omitempty"`
	FEN            string       `json:"fen,omitempty"`
	Hash           string       `json:"hash,omitempty"`
}

// JSONOutput holds multiple games for array output.
type JSONOutput struct {
	Games []*JSONGame `json:"games"`
}

// JSONStream writes one JSON document, {"games": [...]}, one game at a time.
// Close completes the document. It does not close the destination.
type JSONStream struct {
	w     io.Writer
	cfg   *config.Config
	games int
}

// NewJSONStream creates a JSONStream that writes to w.
func NewJSONStream(w io.Writer, cfg *config.Config) *JSONStream {
	return &JSONStream{w: w, cfg: cfg}
}

// Write passes text to the destination without change. With it, a JSONStream can
// take the place of the output file in a config.
func (s *JSONStream) Write(p []byte) (int, error) {
	return s.w.Write(p)
}

// WriteGame adds a game to the document.
func (s *JSONStream) WriteGame(game *chess.Game) error {
	data, err := json.MarshalIndent(GameToJSON(game, s.cfg), "    ", "  ")
	if err != nil {
		return err
	}
	separator := ",\n    "
	if s.games == 0 {
		separator = "{\n  \"games\": [\n    "
	}
	s.games++
	_, err = s.w.Write(append([]byte(separator), data...))
	return err
}

// Close writes the end of the document. A document without games has an empty list.
func (s *JSONStream) Close() error {
	end := "\n  ]\n}\n"
	if s.games == 0 {
		end = "{\n  \"games\": []\n}\n"
	}
	_, err := io.WriteString(s.w, end)
	return err
}

// GameToJSON converts a chess game to JSON format.
func GameToJSON(game *chess.Game, cfg *config.Config) *JSONGame {
	jg := &JSONGame{
		Tags: copyTags(game.Tags, cfg.Output),
	}
	if cfg.Output.KeepComments {
		jg.Comments = appendComments(nil, game.PrefixComment, cfg)
	}

	// Get starting position
	board, initialFEN := getInitialBoard(game)
	board.Chess960 = cfg.Chess960Mode || engine.IsChess960Game(game)
	jg.InitialFEN = initialFEN

	// Convert moves and count plies
	jg.Moves, board = convertMoveList(game.Moves, nextHalfMove(board), board, cfg)
	jg.PlyCount = countPlies(game.Moves)

	jg.Result = tagValue(game.Tags, "Result")

	// Final FEN if requested
	if cfg.Annotation.AddFinalFEN && game.Moves != nil && board != nil {
		jg.FinalFEN = FEN(board, cfg)
	}

	return jg
}

// copyTags copies the tags that the configuration includes.
func copyTags(tags map[string]string, cfg *config.OutputConfig) map[string]string {
	result := make(map[string]string, len(tags)+len(chess.SevenTagRoster))
	for _, tag := range tagsToWrite(tags, cfg) {
		result[tag] = tagValue(tags, tag)
	}
	return result
}

// getInitialBoard returns the starting board and initial FEN (if any).
func getInitialBoard(game *chess.Game) (*chess.Board, string) {
	if fen := game.GetTag("FEN"); fen != "" {
		board, err := engine.NewBoardFromFEN(fen)
		if err == nil && board != nil {
			return board, fen
		}
	}
	return engine.NewInitialBoard(), ""
}

// countPlies counts the number of moves in a move list.
func countPlies(moves *chess.Move) int {
	count := 0
	for move := moves; move != nil; move = move.Next {
		count++
	}
	return count
}

// convertMoveList converts a move list to JSON format. place and board belong to the first move.
// The function changes the board, and also returns it with the position after the last move. A board
// is nil if the position is not known.
func convertMoveList(moves *chess.Move, place halfMove, board *chess.Board, cfg *config.Config) ([]JSONMove, *chess.Board) {
	result := make([]JSONMove, 0, countPlies(moves))

	for move := moves; move != nil; move, place = move.Next, place+1 {
		jm := convertSingleMove(move, place, board, cfg)
		board = applyMove(board, move)
		addPosition(&jm, board, cfg)
		result = append(result, jm)
	}

	return result, board
}

// addPosition adds the requested details of the position after a move.
func addPosition(jm *JSONMove, board *chess.Board, cfg *config.Config) {
	if board == nil {
		return
	}
	if cfg.Annotation.AddEvaluation {
		jm.Evaluation = json.Number(evaluation(board))
	}
	if cfg.Annotation.AddFENComments {
		jm.FEN = FEN(board, cfg)
	}
	if cfg.Annotation.AddHashComments {
		jm.Hash = positionHash(board)
	}
}

// convertSingleMove converts a single move to JSON format. The board is nil if the position before
// the move is not known.
func convertSingleMove(move *chess.Move, place halfMove, board *chess.Board, cfg *config.Config) JSONMove {
	jm := JSONMove{
		SAN:   withoutCheckSign(move.Text, cfg),
		Color: colorName(place.isWhite()),
		Piece: pieceTypeName(move.PieceToMove),
	}

	if place.isWhite() && cfg.Output.KeepMoveNumbers {
		jm.MoveNumber = int(place.moveNumber()) //nolint:gosec // G115: a move number is far below the limit
	}

	if board != nil {
		jm.UCI = formatUCI(move, board)
		if fromCol, fromRank := engine.FindSource(board, move); fromCol != 0 && fromRank != 0 {
			jm.From = string([]byte{byte(fromCol), byte(fromRank)})
		}
		jm.Captured = pieceTypeName(engine.CapturedPiece(board, move))
	}
	if move.ToCol != 0 && move.ToRank != 0 {
		jm.To = string([]byte{byte(move.ToCol), byte(move.ToRank)})
	}

	// Promotion
	if move.Class == chess.PawnMoveWithPromotion && move.PromotedPiece != chess.Empty {
		jm.Promotion = pieceTypeName(move.PromotedPiece)
	}

	// NAGs
	if cfg.Output.KeepNAGs {
		jm.NAGs = collectNAGs(move)
	}

	// Comments
	if cfg.Output.KeepComments {
		jm.Comments = collectComments(move, cfg)
	}

	// Variations
	if cfg.Output.KeepVariations {
		jm.Variations = convertVariationsJSON(move.Variations, place, board, cfg)
	}

	return jm
}

// colorName returns "white" or "black" based on the boolean.
func colorName(isWhite bool) string {
	if isWhite {
		return "white"
	}
	return "black"
}

// collectNAGs collects all NAG strings from a move.
func collectNAGs(move *chess.Move) []string {
	if len(move.NAGs) == 0 {
		return nil
	}
	var result []string
	for _, nag := range move.NAGs {
		result = append(result, nag.Text...)
	}
	return result
}

// collectComments collects the comments that follow a move: after its NAGs,
// after the move, and after its variations.
func collectComments(move *chess.Move, cfg *config.Config) []string {
	return appendComments(nil, move.AllComments(), cfg)
}

// appendComments appends the comment texts that are not empty.
func appendComments(result []string, comments []*chess.Comment, cfg *config.Config) []string {
	for _, comment := range comments {
		if text := commentText(comment, cfg); text != "" {
			result = append(result, text)
		}
	}
	return result
}

// convertVariationsJSON converts all variations of a move to JSON format. place and board belong to
// the move.
func convertVariationsJSON(variations []*chess.Variation, place halfMove, board *chess.Board, cfg *config.Config) [][]JSONMove {
	if len(variations) == 0 {
		return nil
	}
	var result [][]JSONMove
	for _, v := range variations {
		varMoves, _ := convertMoveList(v.Moves, place, copyBoard(board), cfg)
		if len(varMoves) > 0 {
			if cfg.Output.KeepComments {
				varMoves[0].CommentsBefore = appendComments(nil, v.PrefixComment, cfg)
			}
			result = append(result, varMoves)
		}
	}
	return result
}

// pieceTypeName returns the piece type as a string.
func pieceTypeName(p chess.Piece) string {
	switch p {
	case chess.Pawn:
		return "pawn"
	case chess.Knight:
		return "knight"
	case chess.Bishop:
		return "bishop"
	case chess.Rook:
		return "rook"
	case chess.Queen:
		return "queen"
	case chess.King:
		return "king"
	default:
		return ""
	}
}
