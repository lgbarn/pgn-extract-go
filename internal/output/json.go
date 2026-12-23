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
	FEN            string       `json:"fen,omitempty"`
	Hash           string       `json:"hash,omitempty"`
}

// JSONOutput holds multiple games for array output.
type JSONOutput struct {
	Games []*JSONGame `json:"games"`
}

// OutputGameJSON outputs a single game in JSON format.
func OutputGameJSON(game *chess.Game, cfg *config.Config) error {
	jsonGame := GameToJSON(game, cfg)
	enc := json.NewEncoder(cfg.OutputFile)
	enc.SetIndent("", "  ")
	return enc.Encode(jsonGame)
}

// OutputGamesJSON outputs multiple games as one JSON document.
func OutputGamesJSON(games []*chess.Game, cfg *config.Config, w io.Writer) error {
	stream := NewJSONStream(w, cfg)
	for _, game := range games {
		if err := stream.WriteGame(game); err != nil {
			return err
		}
	}
	return stream.Close()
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
		Tags: copyTags(game.Tags, cfg.Output.TagFormat),
	}
	if cfg.Output.KeepComments {
		jg.Comments = appendComments(nil, game.PrefixComment, cfg)
	}

	// Get starting position
	board, initialFEN := getInitialBoard(game)
	board.Chess960 = cfg.Chess960Mode || engine.IsChess960Game(game)
	jg.InitialFEN = initialFEN

	// Convert moves and count plies
	jg.Moves = convertMoveList(game.Moves, board, cfg, true)
	jg.PlyCount = countPlies(game.Moves)

	// Get result
	if result := game.GetTag("Result"); result != "" {
		jg.Result = result
	} else {
		jg.Result = "*"
	}

	// Final FEN if requested
	if cfg.Annotation.OutputFEN {
		jg.FinalFEN = engine.BoardToFEN(board)
	}

	return jg
}

// copyTags copies the tags that the format includes and ensures that the seven
// tag roster has values.
func copyTags(tags map[string]string, format config.TagOutputForm) map[string]string {
	result := make(map[string]string, len(tags)+len(chess.SevenTagRoster))
	if format == config.NoTags {
		return result
	}
	for tag, value := range tags {
		if keepsTag(tag, format) {
			result[tag] = value
		}
	}
	for _, tag := range chess.SevenTagRoster {
		if _, ok := result[tag]; !ok {
			result[tag] = "?"
		}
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

// convertMoveList converts a move list to JSON format.
// The includeFEN parameter controls whether FEN is added after each move.
func convertMoveList(moves *chess.Move, board *chess.Board, cfg *config.Config, includeFEN bool) []JSONMove {
	result := make([]JSONMove, 0, countPlies(moves))

	moveNum := board.MoveNumber
	isWhite := board.ToMove == chess.White

	for move := moves; move != nil; move = move.Next {
		jm := convertSingleMove(move, board, cfg, moveNum, isWhite)

		// Add FEN after move if requested (only for main line)
		if includeFEN && cfg.Annotation.AddFENComments {
			jm.FEN = engine.BoardToFEN(board)
		}
		if includeFEN && cfg.Annotation.AddHashComments {
			jm.Hash = positionHash(board)
		}

		result = append(result, jm)

		if !isWhite {
			moveNum++
		}
		isWhite = !isWhite
	}

	return result
}

// convertSingleMove converts a single move to JSON format and applies it to the board.
func convertSingleMove(move *chess.Move, board *chess.Board, cfg *config.Config, moveNum uint, isWhite bool) JSONMove {
	jm := JSONMove{
		SAN:   move.Text,
		Color: colorName(isWhite),
		Piece: pieceTypeName(move.PieceToMove),
		UCI:   formatUCI(move, board),
	}

	if isWhite {
		jm.MoveNumber = int(moveNum)
	}

	// Source and destination squares
	fromCol, fromRank := engine.FindSource(board, move)
	if fromCol != 0 && fromRank != 0 {
		jm.From = string([]byte{byte(fromCol), byte(fromRank)})
	}
	if move.ToCol != 0 && move.ToRank != 0 {
		jm.To = string([]byte{byte(move.ToCol), byte(move.ToRank)})
	}

	// Captured piece
	jm.Captured = pieceTypeName(engine.CapturedPiece(board, move))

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
		jm.Variations = convertVariationsJSON(move.Variations, board, cfg)
	}

	// Apply move to track position
	engine.ApplyMove(board, move)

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
	var result []string
	for _, nag := range move.NAGs {
		result = appendComments(result, nag.Comments, cfg)
	}
	result = appendComments(result, move.Comments, cfg)
	if cfg.Output.KeepVariations {
		for _, variation := range move.Variations {
			result = appendComments(result, variation.SuffixComment, cfg)
		}
	}
	return result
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

// convertVariationsJSON converts all variations of a move to JSON format.
func convertVariationsJSON(variations []*chess.Variation, board *chess.Board, cfg *config.Config) [][]JSONMove {
	if len(variations) == 0 {
		return nil
	}
	var result [][]JSONMove
	for _, v := range variations {
		varMoves := convertMoveList(v.Moves, board.Copy(), cfg, false)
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
