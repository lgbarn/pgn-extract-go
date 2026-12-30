// Package output provides game output formatting in various notations.
package output

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/config"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
)

// clockAnnotationRegex matches clock annotations like [%clk H:MM:SS] or [%clk H:MM:SS.d]
var clockAnnotationRegex = regexp.MustCompile(`\[%clk\s+\d+:\d{2}:\d{2}(?:\.\d+)?\]`)

// stripClockAnnotations removes clock annotations from comment text.
func stripClockAnnotations(text string) string {
	return strings.TrimSpace(clockAnnotationRegex.ReplaceAllString(text, ""))
}

// OutputWriter handles formatted output with line length control.
type OutputWriter struct {
	w             *bytes.Buffer
	lineLength    int
	maxLineLength int
	needsSpace    bool
	afterComment  bool // a comment or a variation follows the last move
	commentLines  bool // each comment has its own line
	needsLine     bool // the next text starts a new line, because of a comment
}

// NewOutputWriter creates a new output writer.
func NewOutputWriter(w *bytes.Buffer, maxLineLength int) *OutputWriter {
	if maxLineLength <= 0 {
		maxLineLength = 80
	}
	return &OutputWriter{
		w:             w,
		maxLineLength: maxLineLength,
	}
}

// Write writes a text, adding a space separator if needed. The text can have several parts.
func (o *OutputWriter) Write(parts ...string) {
	length := 0
	for _, part := range parts {
		length += len(part)
	}
	if o.needsSpace && !o.needsLine && length > 0 {
		// Check if we need a new line
		if o.lineLength+1+length > o.maxLineLength {
			o.w.WriteByte('\n')
			o.lineLength = 0
			o.needsSpace = false
		} else {
			o.w.WriteByte(' ')
			o.lineLength++
		}
	}

	o.WriteNoSpace(parts...)
}

// WriteNoSpace writes without adding a leading space.
func (o *OutputWriter) WriteNoSpace(parts ...string) {
	if o.needsLine {
		o.NewLine()
	}
	for _, part := range parts {
		o.w.WriteString(part)
		if lastBreak := strings.LastIndexByte(part, '\n'); lastBreak >= 0 {
			o.lineLength = len(part) - lastBreak - 1
		} else {
			o.lineLength += len(part)
		}
	}
	o.needsSpace = true
}

// NewLine starts a new line.
func (o *OutputWriter) NewLine() {
	o.w.WriteByte('\n')
	o.lineLength = 0
	o.needsSpace = false
	o.needsLine = false
}

// OutputGameTo outputs a game to dst in the configured format.
// It sends the complete game to dst in one write, because dst is usually an
// unbuffered file. It returns the write error.
func OutputGameTo(game *chess.Game, cfg *config.Config, dst io.Writer) error {
	const usualSize = 4096 // Most games are shorter
	w := bytes.NewBuffer(make([]byte, 0, usualSize))

	switch cfg.Output.Format {
	case config.EPD, config.FEN:
		outputPositions(game, cfg, w)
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
func outputPositions(game *chess.Game, cfg *config.Config, w io.Writer) {
	board := engine.NewBoardForGame(game)
	writePosition(board, cfg, w)
	for move := game.Moves; move != nil; move = move.Next {
		if !engine.ApplyMove(board, move) {
			break
		}
		writePosition(board, cfg, w)
	}
	fmt.Fprintln(w)
}

// writePosition writes one position. EPD is a FEN without the two move counters.
func writePosition(board *chess.Board, cfg *config.Config, w io.Writer) {
	fen := FEN(board, cfg)
	if cfg.Output.Format == config.EPD {
		fen = strings.Join(strings.Fields(fen)[:4], " ")
	}
	fmt.Fprintln(w, fen)
}

// outputTags outputs the game tags.
func outputTags(game *chess.Game, cfg *config.Config, w *bytes.Buffer) {
	for _, tag := range tagsToWrite(game.Tags, cfg.Output) {
		w.WriteString("[" + tag + " \"" + escapeTagValue(tagValue(game.Tags, tag)) + "\"]\n")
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

	names := make([]string, 0, len(roster)+len(tags))
	for _, tag := range roster {
		if _, ok := tags[tag]; ok || chess.IsSevenTagRosterTag(tag) {
			names = append(names, tag)
		}
	}
	if !cfg.OnlyTagRoster {
		others := len(names)
		for tag := range tags {
			if !slices.Contains(roster, tag) && keepsTag(tag, cfg.TagFormat) {
				names = append(names, tag)
			}
		}
		slices.Sort(names[others:]) // because Go map order changes on each run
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

// halfMove is the place of a move in a game: twice the move number, and one more for Black.
type halfMove uint

// nextHalfMove returns the place of the move that follows a position.
func nextHalfMove(board *chess.Board) halfMove {
	place := halfMove(2 * board.MoveNumber)
	if board.ToMove == chess.Black {
		place++
	}
	return place
}

func (h halfMove) isWhite() bool { return h%2 == 0 }

func (h halfMove) moveNumber() uint { return uint(h / 2) }

func (h halfMove) number() string { return strconv.FormatUint(uint64(h.moveNumber()), 10) }

// copyBoard returns a copy of a board, or nil for the board of a position that is not known.
func copyBoard(board *chess.Board) *chess.Board {
	if board == nil {
		return nil
	}
	return board.Copy()
}

// applyMove makes a move and returns the board. It returns nil if the position after the move is
// not known, because the move is illegal or comes after an illegal move.
func applyMove(board *chess.Board, move *chess.Move) *chess.Board {
	if board == nil || !engine.ApplyMove(board, move) {
		return nil
	}
	return board
}

// outputMoves outputs the game moves.
func outputMoves(game *chess.Game, cfg *config.Config, w *bytes.Buffer) {
	ow := NewOutputWriter(w, int(cfg.Output.MaxLineLength))
	ow.commentLines = cfg.Output.SeparateCommentLines

	// Start with initial position or FEN
	board := engine.NewBoardForGame(game)
	board.Chess960 = cfg.Chess960Mode || engine.IsChess960Game(game)

	for _, text := range commentsBeforeMoves(game, cfg) {
		ow.writeComment(text)
	}

	place := nextHalfMove(board)
	if !needsPositions(cfg) {
		board = nil // so that outputLine does not replay the moves
	}
	board = outputLine(game.Moves, place, board, cfg, ow)
	ow.writeComment(finalPositionComment(game, board, cfg))

	// Output result
	if cfg.Output.KeepResults {
		result := getGameResult(game)
		ow.Write(result)
	}

	ow.NewLine()
}

// needsPositions reports whether the output of the moves depends on the positions of the game.
// Without other options, it depends only on the text of each move.
func needsPositions(cfg *config.Config) bool {
	added := cfg.Annotation
	return (cfg.Output.Format != config.SAN && cfg.Output.Format != config.Source) ||
		added.AddEvaluation || added.AddFENComments || added.AddHashComments || added.AddFinalFEN
}

// outputLine writes the moves of the game or of a variation with their comments and variations.
// place and board belong to the first move. The function changes the board, and returns it with the
// position after the last move. A board is nil if the position is not known.
func outputLine(moves *chess.Move, place halfMove, board *chess.Board, cfg *config.Config, ow *OutputWriter) *chess.Board {
	ow.afterComment = true // the first move always has a number
	for move := moves; move != nil; move, place = move.Next, place+1 {
		if cfg.Output.KeepMoveNumbers {
			if place.isWhite() {
				ow.Write(place.number(), ".")
			} else if ow.afterComment {
				ow.Write(place.number(), "...")
			}
		}
		ow.Write(formatMove(move, board, cfg))
		ow.afterComment = false

		var before *chess.Board
		if len(move.Variations) > 0 {
			before = copyBoard(board)
		}
		board = applyMove(board, move)

		outputNAGs(move, cfg, ow)
		outputComments(move.Comments, cfg, ow)
		for _, text := range positionComments(board, cfg) {
			ow.writeComment(text)
		}
		for _, variation := range move.Variations {
			if cfg.Output.KeepVariations {
				outputVariation(variation, place, before, cfg, ow)
			}
			outputComments(variation.SuffixComment, cfg, ow)
		}
	}
	return board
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

// outputComments writes the comments of one place in a game.
func outputComments(comments []*chess.Comment, cfg *config.Config, ow *OutputWriter) {
	if !cfg.Output.KeepComments {
		return
	}
	for _, comment := range comments {
		ow.writeComment(commentText(comment, cfg))
	}
}

// writeComment writes the text of a comment in braces. It writes nothing for an empty text.
func (o *OutputWriter) writeComment(text string) {
	if text == "" {
		return
	}
	if o.commentLines && o.lineLength > 0 {
		o.needsLine = true
	}
	if len("{")+len(text)+len("}") <= o.maxLineLength {
		o.Write("{", text, "}")
	} else {
		o.Write(wrapText("{"+text+"}", o.maxLineLength))
	}
	o.needsLine = o.commentLines
	o.afterComment = true
}

// commentsBeforeMoves returns the texts of the comments before the first move of a game.
func commentsBeforeMoves(game *chess.Game, cfg *config.Config) []string {
	var comments []string
	if cfg.LineNumberMarker != "" {
		comments = append(comments, fmt.Sprintf("%s:%d:%d", cfg.LineNumberMarker, game.StartLine, game.EndLine))
	}
	if cfg.Output.KeepComments {
		comments = appendComments(comments, game.PrefixComment, cfg)
	}
	return comments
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
		outputComments(nag.Comments, cfg, ow)
	}
}

// outputVariation writes a variation in parentheses. place and board belong to its first move.
func outputVariation(variation *chess.Variation, place halfMove, board *chess.Board, cfg *config.Config, ow *OutputWriter) {
	ow.Write("(")
	ow.needsSpace = false // a comment follows the parenthesis directly
	outputComments(variation.PrefixComment, cfg, ow)
	ow.needsSpace = true

	outputLine(variation.Moves, place, copyBoard(board), cfg, ow)

	if cfg.Output.KeepResults {
		if result := getVariationResult(variation); result != "" {
			ow.Write(result)
		}
	}
	ow.WriteNoSpace(")")
	ow.afterComment = true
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
// A move keeps its text if the board is nil, because the position is not known.
func formatEnglishMove(move *chess.Move, board *chess.Board, format config.OutputFormat) string {
	if format == config.Source && move.SourceText != "" {
		return move.SourceText
	}
	if board == nil {
		return move.Text
	}
	switch format {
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
