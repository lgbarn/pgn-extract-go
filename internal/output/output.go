// Package output provides game output formatting in various notations.
package output

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/config"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
	"github.com/lgbarn/pgn-extract-go/internal/hashing"
)

// clockAnnotationRegex matches clock annotations like [%clk H:MM:SS] or [%clk H:MM:SS.d]
var clockAnnotationRegex = regexp.MustCompile(`\[%clk\s+\d+:\d{2}:\d{2}(?:\.\d+)?\]`)

// stripClockAnnotations removes clock annotations from comment text.
func stripClockAnnotations(text string) string {
	return strings.TrimSpace(clockAnnotationRegex.ReplaceAllString(text, ""))
}

// OutputWriter handles formatted output with line length control.
type OutputWriter struct {
	w             io.Writer
	lineLength    int
	maxLineLength int
	needsSpace    bool
}

// NewOutputWriter creates a new output writer.
func NewOutputWriter(w io.Writer, maxLineLength int) *OutputWriter {
	if maxLineLength <= 0 {
		maxLineLength = 80
	}
	return &OutputWriter{
		w:             w,
		maxLineLength: maxLineLength,
	}
}

// Write writes a string, adding a space separator if needed.
func (o *OutputWriter) Write(s string) {
	if o.needsSpace && len(s) > 0 {
		// Check if we need a new line
		if o.lineLength+1+len(s) > o.maxLineLength {
			fmt.Fprintln(o.w)
			o.lineLength = 0
			o.needsSpace = false
		} else {
			fmt.Fprint(o.w, " ")
			o.lineLength++
		}
	}

	o.WriteNoSpace(s)
}

// WriteNoSpace writes without adding a leading space.
func (o *OutputWriter) WriteNoSpace(s string) {
	fmt.Fprint(o.w, s)
	if lastBreak := strings.LastIndexByte(s, '\n'); lastBreak >= 0 {
		o.lineLength = len(s) - lastBreak - 1
	} else {
		o.lineLength += len(s)
	}
	o.needsSpace = true
}

// NewLine starts a new line.
func (o *OutputWriter) NewLine() {
	fmt.Fprintln(o.w)
	o.lineLength = 0
	o.needsSpace = false
}

// OutputGameTo outputs a game to dst in the configured format.
// It sends the complete game to dst in one write, because dst is usually an
// unbuffered file. It returns the write error.
func OutputGameTo(game *chess.Game, cfg *config.Config, dst io.Writer) error {
	w := &bytes.Buffer{}

	switch cfg.Output.Format {
	case config.EPD, config.FEN:
		outputPositions(game, cfg.Output.Format, w)
	case config.CM:
		outputChessmaster(game, cfg, w)
	default:
		outputTags(game, cfg, w)
		fmt.Fprintln(w)
		outputMoves(game, cfg, w)
		fmt.Fprintln(w)
	}

	_, err := dst.Write(w.Bytes())
	return err
}

// outputPositions writes the initial position and the position after each main
// line move, one per line. A blank line ends the game.
func outputPositions(game *chess.Game, format config.OutputFormat, w io.Writer) {
	board := engine.NewBoardForGame(game)
	writePosition(board, format, w)
	for move := game.Moves; move != nil; move = move.Next {
		if !engine.ApplyMove(board, move) {
			break
		}
		writePosition(board, format, w)
	}
	fmt.Fprintln(w)
}

// writePosition writes one position. EPD is a FEN without the two move counters.
func writePosition(board *chess.Board, format config.OutputFormat, w io.Writer) {
	fen := engine.BoardToFEN(board)
	if format == config.EPD {
		fen = strings.Join(strings.Fields(fen)[:4], " ")
	}
	fmt.Fprintln(w, fen)
}

// outputTags outputs the game tags.
func outputTags(game *chess.Game, cfg *config.Config, w io.Writer) {
	for _, tag := range tagsToWrite(game.Tags, cfg.Output) {
		fmt.Fprintf(w, "[%s \"%s\"]\n", tag, escapeTagValue(tagValue(game.Tags, tag)))
	}
}

// tagsToWrite returns the names of the tags in the order of the output: the roster, and
// then the other tags of the game. It includes the tags of the roster that the game does not
// have if the PGN standard defines a text for them.
func tagsToWrite(tags map[string]string, cfg *config.OutputConfig) []string {
	if cfg.TagFormat == config.NoTags {
		return nil
	}
	roster := cfg.TagRoster
	if roster == nil {
		roster = chess.SevenTagRoster
	}

	var names []string
	for _, tag := range roster {
		if _, ok := tags[tag]; ok || chess.IsSevenTagRosterTag(tag) {
			names = append(names, tag)
		}
	}
	if !cfg.OnlyTagRoster {
		// Sort the other tags because Go map order changes on each run.
		for _, tag := range slices.Sorted(maps.Keys(tags)) {
			if !slices.Contains(roster, tag) && keepsTag(tag, cfg.TagFormat) {
				names = append(names, tag)
			}
		}
	}
	return slices.DeleteFunc(names, func(tag string) bool { return slices.Contains(cfg.RemovedTags, tag) })
}

// tagValue returns the value of a tag. For an unknown value of a tag of the seven tag roster,
// it returns the text that the PGN standard defines.
func tagValue(tags map[string]string, tag string) string {
	value := tags[tag]
	switch {
	case tag == "Result" && (value == "" || value == "?"):
		return "*"
	case value != "" || !chess.IsSevenTagRosterTag(tag):
		return value
	case tag == "Date":
		return "????.??.??"
	default:
		return "?"
	}
}

// keepsTag reports whether the tag format includes a tag. The seven tag roster
// format keeps the start position, because the moves have no meaning without it.
func keepsTag(tag string, format config.TagOutputForm) bool {
	switch format {
	case config.NoTags:
		return false
	case config.SevenTagRoster:
		return chess.IsSevenTagRosterTag(tag) || tag == "FEN" || tag == "SetUp" || tag == "Variant"
	default:
		return true
	}
}

// escapeTagValue escapes special characters in tag values.
func escapeTagValue(s string) string {
	// Fast path: if no escaping needed, return original string
	if !strings.ContainsAny(s, "\\\"") {
		return s
	}
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	return s
}

// outputMoves outputs the game moves.
func outputMoves(game *chess.Game, cfg *config.Config, w io.Writer) {
	ow := NewOutputWriter(w, int(cfg.Output.MaxLineLength))

	// Start with initial position or FEN
	board := engine.NewBoardForGame(game)
	board.Chess960 = cfg.Chess960Mode || engine.IsChess960Game(game)

	moveNum := board.MoveNumber
	isWhite := board.ToMove == chess.White

	// Comments before the first move
	if cfg.Output.KeepComments {
		for _, comment := range game.PrefixComment {
			outputComment(comment, cfg, ow, false)
		}
	}

	for move := game.Moves; move != nil; move = move.Next {
		// Output move number
		if cfg.Output.KeepMoveNumbers {
			if isWhite {
				ow.Write(fmt.Sprintf("%d.", moveNum))
			} else if move.Prev == nil {
				// Black to move at start
				ow.Write(fmt.Sprintf("%d...", moveNum))
			}
		}

		// Output the move in the configured format
		ow.Write(formatMove(move, board, cfg))

		// Output NAGs
		outputNAGs(move, cfg, ow)

		// Output comments
		if cfg.Output.KeepComments {
			for _, comment := range move.Comments {
				outputComment(comment, cfg, ow, false)
			}
		}

		// Output variations
		if cfg.Output.KeepVariations {
			outputVariations(move.Variations, board, cfg, ow)
		}

		// Apply the move to track position
		if engine.ApplyMove(board, move) {
			if cfg.Annotation.AddFENComments {
				ow.Write("{" + engine.BoardToFEN(board) + "}")
			}
			if cfg.Annotation.AddHashComments {
				ow.Write("{" + positionHash(board) + "}")
			}
		}

		if !isWhite {
			moveNum++
		}
		isWhite = !isWhite
	}

	// Output result
	if cfg.Output.KeepResults {
		result := getGameResult(game)
		ow.Write(result)
	}

	ow.NewLine()
}

// positionHash returns the Zobrist hash of a position in the form of the HashCode tag.
func positionHash(board *chess.Board) string {
	return fmt.Sprintf("%016x", hashing.GenerateZobristHash(board))
}

// getGameResult returns the result of a game, checking terminating result first. The
// result ends the game in the output, so it must be one of the four values of PGN.
func getGameResult(game *chess.Game) string {
	if game.Moves != nil {
		if lastMove := game.LastMove(); lastMove != nil && lastMove.TerminatingResult != "" {
			return lastMove.TerminatingResult
		}
	}
	switch result := game.GetTag("Result"); result {
	case "1-0", "0-1", "1/2-1/2":
		return result
	case "1/2":
		return "1/2-1/2"
	default:
		return "*"
	}
}

// commentText returns the text of a comment, without clock annotations if the
// configuration removes them.
func commentText(comment *chess.Comment, cfg *config.Config) string {
	if cfg.Output.StripClockAnnotations {
		return stripClockAnnotations(comment.Text)
	}
	return comment.Text
}

// outputComment writes a comment, optionally stripping clock annotations.
func outputComment(comment *chess.Comment, cfg *config.Config, ow *OutputWriter, useNoSpace bool) {
	text := commentText(comment, cfg)
	if text == "" {
		return
	}
	formatted := wrapText("{"+text+"}", ow.maxLineLength)
	if useNoSpace {
		ow.WriteNoSpace(formatted)
	} else {
		ow.Write(formatted)
	}
}

// wrapText breaks each line that is longer than length at a space. A longer word stays
// complete.
func wrapText(text string, length int) string {
	if len(text) <= length {
		return text
	}
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimRight(line, " \r")
		for len(line) > length {
			end := strings.LastIndexByte(line[:length+1], ' ')
			if end <= 0 {
				end = strings.IndexByte(line[1:], ' ') + 1
			}
			if end <= 0 {
				break
			}
			lines = append(lines, strings.TrimRight(line[:end], " "))
			line = strings.TrimLeft(line[end:], " ")
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// outputNAGs writes the NAGs of a move and the comments that follow each NAG.
func outputNAGs(move *chess.Move, cfg *config.Config, ow *OutputWriter) {
	for _, nag := range move.NAGs {
		if cfg.Output.KeepNAGs {
			for _, text := range nag.Text {
				ow.Write(text)
			}
		}
		if cfg.Output.KeepComments {
			for _, comment := range nag.Comments {
				outputComment(comment, cfg, ow, false)
			}
		}
	}
}

// outputVariations outputs all variations for a move.
func outputVariations(variations []*chess.Variation, board *chess.Board, cfg *config.Config, ow *OutputWriter) {
	for _, variation := range variations {
		savedState := board.SaveState()
		outputVariation(variation, board, cfg, ow)
		board.RestoreState(savedState)
	}
}

// outputVariation outputs a variation.
func outputVariation(variation *chess.Variation, board *chess.Board, cfg *config.Config, ow *OutputWriter) {
	ow.Write("(")

	// Prefix comments
	if cfg.Output.KeepComments {
		for _, comment := range variation.PrefixComment {
			outputComment(comment, cfg, ow, true)
		}
	}

	// Moves
	moveNum := board.MoveNumber
	isWhite := board.ToMove == chess.White
	first := true

	for move := variation.Moves; move != nil; move = move.Next {
		// Output move number
		if cfg.Output.KeepMoveNumbers && (isWhite || first) {
			if isWhite {
				ow.Write(fmt.Sprintf("%d.", moveNum))
			} else {
				ow.Write(fmt.Sprintf("%d...", moveNum))
			}
		}
		first = false

		// Output the move
		ow.Write(formatMove(move, board, cfg))

		// Output NAGs
		outputNAGs(move, cfg, ow)

		// Output comments
		if cfg.Output.KeepComments {
			for _, comment := range move.Comments {
				outputComment(comment, cfg, ow, false)
			}
		}

		// Nested variations
		if cfg.Output.KeepVariations {
			outputVariations(move.Variations, board, cfg, ow)
		}

		// Apply the move
		engine.ApplyMove(board, move)

		if !isWhite {
			moveNum++
		}
		isWhite = !isWhite
	}

	// Result in variation
	if cfg.Output.KeepResults {
		if result := getVariationResult(variation); result != "" {
			ow.Write(result)
		}
	}

	ow.WriteNoSpace(")")

	// Suffix comments
	if cfg.Output.KeepComments {
		for _, comment := range variation.SuffixComment {
			outputComment(comment, cfg, ow, false)
		}
	}
}

// getVariationResult returns the terminating result of a variation, if any.
func getVariationResult(variation *chess.Variation) string {
	if variation.Moves == nil {
		return ""
	}
	lastMove := variation.Moves
	for lastMove.Next != nil {
		lastMove = lastMove.Next
	}
	return lastMove.TerminatingResult
}

// withoutCheckSign removes the check or mate sign from the text of a move, unless the
// configuration keeps it.
func withoutCheckSign(text string, cfg *config.Config) string {
	if cfg.Output.KeepChecks {
		return text
	}
	return strings.TrimRight(text, "+#")
}

// formatMove formats a move in the configured notation and with the configured piece letters.
func formatMove(move *chess.Move, board *chess.Board, cfg *config.Config) string {
	text := withoutCheckSign(formatEnglishMove(move, board, cfg.Output.Format), cfg)
	if cfg.Output.PieceLetters != nil {
		text = cfg.Output.PieceLetters.Replace(text)
	}
	return text
}

// formatEnglishMove formats a move in the specified notation with the English piece letters.
func formatEnglishMove(move *chess.Move, board *chess.Board, format config.OutputFormat) string {
	switch format {
	case config.Source:
		if move.SourceText != "" {
			return move.SourceText
		}
		return move.Text
	case config.LALG:
		return formatLongAlgebraic(move, board, false, false)
	case config.HALG:
		return formatLongAlgebraic(move, board, true, false)
	case config.ELALG:
		return formatLongAlgebraic(move, board, false, true)
	case config.XLALG, config.XOLALG, config.XLALGC, config.XOLALGC:
		return formatLongWithCaptures(move, board, format)
	case config.UCI:
		if uci := formatUCI(move, board); uci != "" {
			return uci
		}
		return move.Text
	default:
		return move.Text
	}
}

// formatLongAlgebraic formats a move in long algebraic notation.
func formatLongAlgebraic(move *chess.Move, board *chess.Board, hyphenated bool, enhanced bool) string {
	switch move.Class {
	case chess.KingsideCastle:
		return "O-O"
	case chess.QueensideCastle:
		return "O-O-O"
	case chess.NullMove:
		return "--"
	}

	fromCol, fromRank := engine.FindSource(board, move)
	if fromCol == 0 || fromRank == 0 {
		return move.Text // an illegal move
	}

	var sb strings.Builder

	// Piece letter for enhanced notation
	if enhanced && move.PieceToMove != chess.Pawn && move.PieceToMove != chess.Empty {
		sb.WriteByte(engine.SANPieceLetter(move.PieceToMove))
	}

	// Source square
	sb.WriteByte(byte(fromCol))
	sb.WriteByte(byte(fromRank))

	// Separator for hyphenated notation
	if hyphenated {
		if engine.CapturedPiece(board, move) != chess.Empty {
			sb.WriteByte('x')
		} else {
			sb.WriteByte('-')
		}
	}

	// Destination square
	sb.WriteByte(byte(move.ToCol))
	sb.WriteByte(byte(move.ToRank))

	// Promotion
	if move.Class == chess.PawnMoveWithPromotion && move.PromotedPiece != chess.Empty {
		sb.WriteByte('=')
		sb.WriteByte(engine.SANPieceLetter(move.PromotedPiece))
	}

	return sb.String()
}

// formatLongWithCaptures formats a move with - or x between its squares, such as Ng1-f3,
// Nf6xd5 and e5xd6ep. Two of the formats write castling as O-O, and two of them name the
// captured piece if it is not a pawn. A move without squares keeps its text: an illegal move
// and a null move.
func formatLongWithCaptures(move *chess.Move, board *chess.Board, format config.OutputFormat) string {
	checkSign := move.Text[len(strings.TrimRight(move.Text, "+#")):]
	if move.Class == chess.KingsideCastle || move.Class == chess.QueensideCastle {
		squares := formatUCICastle(board, move.Class == chess.KingsideCastle)
		if squares == "" || format == config.XOLALG || format == config.XOLALGC {
			return move.Text
		}
		return squares[:2] + "-" + squares[2:] + checkSign
	}

	fromCol, fromRank := engine.FindSource(board, move)
	if fromCol == 0 || fromRank == 0 {
		return move.Text
	}

	var text []byte
	if move.Class == chess.PieceMove {
		text = append(text, engine.SANPieceLetter(move.PieceToMove))
	}
	text = append(text, byte(fromCol), byte(fromRank))
	captured := engine.CapturedPiece(board, move)
	switch {
	case captured == chess.Empty:
		text = append(text, '-')
	case captured != chess.Pawn && (format == config.XLALGC || format == config.XOLALGC):
		text = append(text, 'x', engine.SANPieceLetter(captured))
	default:
		text = append(text, 'x')
	}
	text = append(text, byte(move.ToCol), byte(move.ToRank))
	switch {
	case move.Class == chess.PawnMoveWithPromotion:
		text = append(text, engine.SANPieceLetter(move.PromotedPiece))
	case captured != chess.Empty && board.Get(move.ToCol, move.ToRank) == chess.Empty:
		text = append(text, "ep"...) // only an en passant capture goes to an empty square
	}
	return string(text) + checkSign
}

// formatUCICastle formats a castling move in UCI notation. In standard chess, the
// king moves to its target square. In Chess960, the king moves to its own rook.
func formatUCICastle(board *chess.Board, kingside bool) string {
	rank, kingCol, rookCol := engine.CastlingSquares(board, kingside)
	usualRookCol, toCol := chess.Col('h'), chess.Col('g')
	if !kingside {
		usualRookCol, toCol = 'a', 'c'
	}
	if rookCol == 0 || kingCol == 0 {
		return ""
	}
	if board.Chess960 || kingCol != 'e' || rookCol != usualRookCol {
		toCol = rookCol
	}
	return string([]byte{byte(kingCol), byte(rank), byte(toCol), byte(rank)})
}

// formatUCI formats a move in UCI notation.
// It returns an empty string if no piece can make the move.
func formatUCI(move *chess.Move, board *chess.Board) string {
	switch move.Class {
	case chess.KingsideCastle, chess.QueensideCastle:
		return formatUCICastle(board, move.Class == chess.KingsideCastle)
	case chess.NullMove:
		return "0000"
	}

	fromCol, fromRank := engine.FindSource(board, move)
	if fromCol == 0 || fromRank == 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteByte(byte(fromCol))
	sb.WriteByte(byte(fromRank))
	sb.WriteByte(byte(move.ToCol))
	sb.WriteByte(byte(move.ToRank))

	// Promotion (lowercase in UCI)
	if move.Class == chess.PawnMoveWithPromotion && move.PromotedPiece != chess.Empty {
		sb.WriteByte(engine.SANPieceLetter(move.PromotedPiece) + 'a' - 'A')
	}

	return sb.String()
}
