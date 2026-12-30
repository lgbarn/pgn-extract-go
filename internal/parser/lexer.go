package parser

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/config"
)

// maxProblems limits the problems that a game keeps. The log receives all of them.
const maxProblems = 10

// Lexer tokenizes PGN input. The texts of its tokens are parts of the input, not copies.
type Lexer struct {
	input    input
	block    string // Text of the input after the current line, if the lexer has it already
	line     string
	pos      int
	lineNum  uint
	ravLevel uint
	lastMove string
	eof      bool
	err      error    // Read error other than io.EOF
	problems []string // First syntax problems since the last call of takeProblems
	doubtful bool     // Move text since that call can be missing
	cfg      *config.Config

	// Whether the text up to the current position ends between two games, see input
	betweenGames bool

	token    Token // The last token
	moves    pool[chess.Move]
	comments pool[chess.Comment]
}

// Character classification table
var chTab [256]TokenType

// Move character classification table
var moveChars [256]bool

func init() {
	initLexTables()
}

// initLexTables initializes the character classification tables.
func initLexTables() {
	// Initialize all to error
	for i := range chTab {
		chTab[i] = ErrorToken
	}

	// Whitespace
	for _, c := range []byte{' ', '\t', '\r', '\n'} {
		chTab[c] = Whitespace
	}

	// Brackets and quotes
	chTab['['] = TagStart
	chTab[']'] = TagEnd
	chTab['"'] = DoubleQuote
	chTab['{'] = CommentStart
	chTab['}'] = CommentEnd
	chTab[';'] = LineComment

	// Special symbols
	chTab['$'] = NAGToken
	chTab['!'] = Annotate
	chTab['?'] = Annotate
	chTab['+'] = CheckSymbol
	chTab['#'] = CheckSymbol
	chTab['.'] = Dot
	chTab['('] = RAVStart
	chTab[')'] = RAVEnd
	chTab['%'] = Percent
	chTab['\\'] = Escape
	chTab[0] = EOS
	chTab['*'] = Star
	chTab['-'] = Dash

	// Operators (only allowed in tag files)
	for _, c := range []byte{'<', '>', '='} {
		chTab[c] = Operator
	}

	// Digits
	for c := byte('0'); c <= '9'; c++ {
		chTab[c] = Digit
	}

	// Alpha characters (upper and lowercase)
	for c := byte('A'); c <= 'Z'; c++ {
		chTab[c] = Alpha
		chTab[c+32] = Alpha
	}
	chTab['_'] = Alpha

	// Russian piece letters
	for _, c := range []byte{RussianKnightOrKing, RussianKingSecondLetter, RussianQueen, RussianRook, RussianBishop} {
		chTab[c] = Alpha
	}

	// Initialize move character table
	initMoveChars()
}

// initMoveChars initializes the move character classification table.
func initMoveChars() {
	// Files (a-h) and ranks (1-8)
	for c := byte('a'); c <= 'h'; c++ {
		moveChars[c] = true
	}
	for c := byte('1'); c <= '8'; c++ {
		moveChars[c] = true
	}

	// Piece letters: English (upper/lower), Dutch/German, Russian
	pieceChars := []byte{
		'K', 'Q', 'R', 'N', 'B', 'k', 'q', 'r', 'n', 'b', // English
		'D', 'T', 'S', 'P', 'L', // Dutch/German
		RussianKnightOrKing, RussianKingSecondLetter, RussianQueen, RussianRook, RussianBishop,
	}
	for _, c := range pieceChars {
		moveChars[c] = true
	}

	// Capture/separators, promotion, castling, en passant
	specialChars := []byte{'x', 'X', ':', '-', '=', 'O', 'o', '0', 'p'}
	for _, c := range specialChars {
		moveChars[c] = true
	}
}

// noToken is shared to avoid an allocation for each skipped symbol.
// NextToken never returns it, so no caller can change it.
var noToken = &Token{Type: NoToken}

// NewLexer creates a new lexer for the given reader.
// If cfg is nil, a default config is created.
func NewLexer(r io.Reader, cfg *config.Config) *Lexer {
	return newLexer(&blockReader{reader: r, buffer: make([]byte, blockSize)}, cfg)
}

func newLexer(text input, cfg *config.Config) *Lexer {
	if cfg == nil {
		cfg = config.NewConfig()
	}
	return &Lexer{
		input:    text,
		lineNum:  0,
		cfg:      cfg,
		moves:    pool[chess.Move]{size: 16},
		comments: pool[chess.Comment]{size: 64},
	}
}

// chessSymbolPrefix starts the UTF-8 text of the chess piece symbols, U+2654 to U+265F.
const chessSymbolPrefix = "\xe2\x99"

// moveSeparators has the characters that end a move and the symbols that follow it.
const moveSeparators = " \t\r\n(){;$"

// utf8BOM is the byte order mark that some editors write at the start of a file.
const utf8BOM = "\xef\xbb\xbf"

// lineCommentBraces removes braces. The output puts each comment in braces, so a
// brace in the text would end the comment there.
var lineCommentBraces = strings.NewReplacer("{", "", "}", "")

// cutLine returns the next line of the input with its line end. At the end of the input it
// returns the rest of the text and an error.
func (l *Lexer) cutLine() (string, error) {
	var parts []string // of a line that starts in an earlier block
	for {
		if end := strings.IndexByte(l.block, '\n'); end >= 0 {
			line := l.block[:end+1]
			l.block = l.block[end+1:]
			if parts != nil {
				line = strings.Join(append(parts, line), "")
			}
			return line, nil
		}

		if l.block != "" {
			parts = append(parts, l.block)
		}
		var err error
		if l.block, err = l.input.next(l.betweenGames); err != nil {
			return strings.Join(parts, ""), err
		}
	}
}

// readLine reads the next line from input.
func (l *Lexer) readLine() bool {
	if l.eof {
		return false
	}
	line, err := l.cutLine()
	if err != nil && !errors.Is(err, io.EOF) {
		l.err = err
	}
	if l.err != nil || (err != nil && line == "") {
		l.eof = true
		return false
	}
	if l.lineNum == 0 {
		line = strings.TrimPrefix(line, utf8BOM)
	}
	l.line = line
	l.pos = 0
	l.lineNum++
	return true
}

// report writes a syntax problem to the log. It keeps the first problems for
// takeProblems.
func (l *Lexer) report(format string, args ...any) {
	problem := fmt.Sprintf(format, args...)
	if len(l.problems) < maxProblems {
		l.problems = append(l.problems, problem)
	}
	if !l.cfg.SkippingCurrentGame {
		fmt.Fprintln(l.cfg.LogFile, problem)
	}
}

// reportUnreadable reports text that the lexer skips and that can be a move.
func (l *Lexer) reportUnreadable(format string, args ...any) {
	l.doubtful = true
	l.report(format, args...)
}

// takeProblems returns the problems since the last call, and whether move text can be
// missing. It clears both.
func (l *Lexer) takeProblems() (problems []string, doubtful bool) {
	problems, doubtful = l.problems, l.doubtful
	l.problems, l.doubtful = nil, false
	return problems, doubtful
}

// Err returns the first read error that is not the end of the input.
func (l *Lexer) Err() error {
	return l.err
}

// currentChar returns the current character or 0 if at end of line.
func (l *Lexer) currentChar() byte {
	if l.pos >= len(l.line) {
		return 0
	}
	return l.line[l.pos]
}

// advance moves to the next character.
func (l *Lexer) advance() {
	if l.pos < len(l.line) {
		l.pos++
	}
}

// newToken puts a token in the place of the last one.
func (l *Lexer) newToken(token Token) *Token {
	l.token = token
	return &l.token
}

// NextToken returns the next token from the input. The token is valid until the next call.
func (l *Lexer) NextToken() *Token {
	for {
		token := l.getNextSymbol()
		if token.Type != NoToken {
			if token.Line == 0 {
				token.Line = l.lineNum
			}
			return token
		}
	}
}

// getNextSymbol identifies the next symbol.
func (l *Lexer) getNextSymbol() *Token {
	// Need a new line?
	if l.line == "" || l.pos >= len(l.line) {
		if !l.readLine() {
			return l.newToken(Token{Type: EOFToken})
		}
		return noToken
	}

	ch := l.currentChar()
	symbolStart := l.pos
	l.advance()

	tokenType := chTab[ch]

	if tokenType == CheckSymbol || tokenType == Dash || tokenType == Operator {
		if token := l.gatherEvaluation(symbolStart); token != nil {
			return token
		}
	}

	switch tokenType {
	case Whitespace:
		for l.pos < len(l.line) && chTab[l.currentChar()] == Whitespace {
			l.advance()
		}
		return noToken

	case TagStart:
		return l.gatherTag()

	case TagEnd:
		return noToken

	case DoubleQuote:
		return l.gatherString()

	case CommentStart:
		return l.gatherComment()

	case LineComment:
		// The comment continues to the end of the line
		text := l.line[l.pos:]
		l.pos = len(l.line)
		return l.makeCommentToken(lineCommentBraces.Replace(text))

	case CommentEnd:
		l.report("Unmatched comment end on line %d.", l.lineNum)
		return noToken

	case NAGToken:
		// Gather digits after $
		start := l.pos
		for l.pos < len(l.line) && unicode.IsDigit(rune(l.currentChar())) {
			l.advance()
		}
		text := "$" + l.line[start:l.pos]
		return l.newToken(Token{Type: NAGToken, TokenString: text})

	case Annotate:
		// Gather annotation symbols (!, ?, !!, ??, !?, ?!)
		for l.pos < len(l.line) && chTab[l.currentChar()] == Annotate {
			l.advance()
		}
		text := l.line[symbolStart:l.pos]
		nagStr := annotationToNAG(text)
		return l.newToken(Token{Type: NAGToken, TokenString: nagStr})

	case CheckSymbol:
		// Allow ++ for double check
		for l.pos < len(l.line) && chTab[l.currentChar()] == CheckSymbol {
			l.advance()
		}
		return l.newToken(Token{Type: CheckSymbol, TokenString: l.line[symbolStart:l.pos]})

	case Dot:
		// Skip dots
		for l.pos < len(l.line) && chTab[l.currentChar()] == Dot {
			l.advance()
		}
		return noToken

	case RAVStart:
		l.ravLevel++
		return l.newToken(Token{Type: RAVStart})

	case RAVEnd:
		if l.ravLevel > 0 {
			l.ravLevel--
			return l.newToken(Token{Type: RAVEnd})
		}
		l.report("Too many ')' found on line %d.", l.lineNum)
		return noToken

	case Percent:
		// Skip rest of line (comment)
		l.pos = len(l.line)
		return noToken

	case Escape:
		// Skip next character
		if l.pos < len(l.line) {
			l.advance()
		}
		return noToken

	case Alpha:
		return l.withSourceText(l.gatherAlpha(ch, symbolStart), symbolStart)

	case Digit:
		return l.withSourceText(l.gatherNumeric(ch), symbolStart)

	case Star:
		return l.newToken(Token{Type: TerminatingResult, TokenString: "*"})

	case Dash:
		if l.pos < len(l.line) && chTab[l.currentChar()] == Dash {
			l.advance()
			return l.makeNullMoveToken()
		}
		l.report("Single '-' not allowed on line %d.", l.lineNum)
		return noToken

	case EOS:
		// End of string, get next line
		if !l.readLine() {
			return l.newToken(Token{Type: EOFToken})
		}
		return noToken

	case Operator:
		l.report("Operator in illegal context on line %d.", l.lineNum)
		for l.pos < len(l.line) && chTab[l.currentChar()] == Operator {
			l.advance()
		}
		return noToken

	case ErrorToken:
		l.reportUnreadable("Unknown character %q (0x%x) on line %d.", ch, ch, l.lineNum)
		for l.pos < len(l.line) && chTab[l.currentChar()] == ErrorToken {
			l.advance()
		}
		// The square after a piece symbol or a drop sign, as in N@f3, is not a pawn move
		if ch == '@' || strings.HasPrefix(l.line[symbolStart:], chessSymbolPrefix) {
			for l.pos < len(l.line) && strings.IndexByte(moveSeparators, l.currentChar()) < 0 {
				l.advance()
			}
		}
		return noToken

	default:
		return noToken
	}
}

// gatherTag gathers a tag name after '['.
func (l *Lexer) gatherTag() *Token {
	// Skip whitespace
	for l.pos < len(l.line) && chTab[l.currentChar()] == Whitespace {
		l.advance()
	}

	// Gather tag name
	start := l.pos
	for l.pos < len(l.line) {
		ch := l.currentChar()
		if unicode.IsLetter(rune(ch)) || unicode.IsDigit(rune(ch)) || ch == '_' {
			l.advance()
		} else {
			break
		}
	}

	if l.pos > start {
		return l.newToken(Token{Type: TagToken, TokenString: l.line[start:l.pos]})
	}
	return noToken
}

// gatherString gathers a quoted string.
func (l *Lexer) gatherString() *Token {
	rest := l.line[l.pos:]
	if end := strings.IndexAny(rest, `"\`); end >= 0 && rest[end] == '"' {
		l.pos += end + 1
		return l.newToken(Token{Type: StringToken, TokenString: rest[:end]})
	}

	var sb strings.Builder
	escaped := false

	for l.pos < len(l.line) {
		ch := l.currentChar()
		l.advance()

		if escaped {
			sb.WriteByte(ch)
			escaped = false
			continue
		}

		if ch == '\\' {
			escaped = true
			continue
		}

		if ch == '"' {
			// End of string
			return l.newToken(Token{Type: StringToken, TokenString: sb.String()})
		}

		sb.WriteByte(ch)
	}

	// Without a closing quote, the string ends before the bracket at the end of the line
	l.report("Missing closing quote on line %d.", l.lineNum)
	text := strings.TrimSuffix(strings.TrimSpace(sb.String()), "]")
	return l.newToken(Token{Type: StringToken, TokenString: text})
}

// gatherComment gathers a comment block.
func (l *Lexer) gatherComment() *Token {
	l.betweenGames = false
	braces := "}"
	if l.cfg.AllowNestedComments {
		braces = "{}"
	}

	startLine := l.lineNum
	depth := 1
	var lines strings.Builder // the lines of the comment before the current one
	for {
		start := l.pos
		for depth > 0 {
			brace := strings.IndexAny(l.line[l.pos:], braces)
			if brace < 0 {
				break
			}
			l.pos += brace + 1
			if l.line[l.pos-1] == '{' {
				depth++
			} else {
				depth--
			}
		}
		if depth == 0 {
			text := l.line[start : l.pos-1]
			if lines.Len() > 0 {
				lines.WriteString(text)
				text = lines.String()
			}
			token := l.makeCommentToken(text)
			token.Line = startLine
			return token
		}

		// The text of the line includes its line end
		lines.WriteString(l.line[start:])
		if !l.readLine() {
			l.pos = len(l.line)
			l.report("Missing end of comment.")
			return l.makeCommentToken(lines.String())
		}
	}
}

// withSourceText adds the text of the input to a move token if the text of the move is
// different, such as O-O for 0-0. The token starts at the position start.
func (l *Lexer) withSourceText(token *Token, start int) *Token {
	if token.Type == MoveToken {
		if text := l.line[start:l.pos]; text != token.MoveDetails.Text {
			token.MoveDetails.SourceText = text
		}
	}
	return token
}

// makeCommentToken creates a comment token from the given text.
func (l *Lexer) makeCommentToken(text string) *Token {
	comment := l.comments.next()
	comment.Text = strings.TrimSpace(text)
	return l.newToken(Token{Type: CommentToken, Comment: comment})
}

// gatherAlpha handles alpha characters (potential moves).
func (l *Lexer) gatherAlpha(ch byte, symbolStart int) *Token {
	// Check for null move Z0
	if ch == 'Z' && l.pos < len(l.line) && l.currentChar() == '0' {
		l.advance()
		return l.makeNullMoveToken()
	}

	if !moveChars[ch] {
		l.reportUnreadable("Unknown character %q (0x%x) on line %d.", ch, ch, l.lineNum)
		return noToken
	}

	// Gather move characters
	for l.pos < len(l.line) && moveChars[l.currentChar()] {
		l.advance()
	}

	// A sign at the end, such as = or -+, is an evaluation and not part of the move
	for l.pos > symbolStart && (l.line[l.pos-1] == '-' || l.line[l.pos-1] == '=') {
		l.pos--
	}
	moveText := l.line[symbolStart:l.pos]

	// Remove the en passant suffix (ep, e.p or e.p.), attached or separate. The
	// board shows that the move is an en passant capture.
	if strings.HasSuffix(moveText, "e") && strings.HasPrefix(l.line[l.pos:], ".p") {
		l.pos += len(".p")
		if l.currentChar() == '.' {
			l.advance()
		}
		moveText += "p"
	}
	moveText = strings.TrimSuffix(moveText, "ep")
	if moveText == "" {
		return noToken
	}

	move := l.newMove(moveText)
	decodeMove(move)
	switch {
	case move.Class == chess.UnknownMove && namesSquare(moveText):
		l.report("Unknown move text %s on line %d.", moveText, l.lineNum)
	case move.Class == chess.UnknownMove, move.IsIncomplete() && !l.isWord(symbolStart):
		l.reportUnreadable("Unknown move text %s on line %d.", moveText, l.lineNum)
		return noToken
	case move.IsIncomplete():
		l.doubtful = true // it can also be a word that is not a move, such as de
	}
	l.lastMove = moveText
	return l.newToken(Token{Type: MoveToken, MoveDetails: move})
}

// newMove returns a move with the given text.
func (l *Lexer) newMove(text string) *chess.Move {
	move := l.moves.next()
	move.Text = text
	move.CapturedPiece, move.PromotedPiece = chess.Empty, chess.Empty
	return move
}

// namesSquare reports whether a text has a file and a rank. It is then a move, although
// the program possibly cannot read it.
func namesSquare(text string) bool {
	return strings.ContainsAny(text, "abcdefgh") && strings.ContainsAny(text, "12345678")
}

// isWord reports whether the text from start to the current position is not a part of a
// longer word.
func (l *Lexer) isWord(start int) bool {
	isLetter := func(c byte) bool { return chTab[c] == Alpha || c >= utf8.RuneSelf }
	return (start == 0 || !isLetter(l.line[start-1])) && !isLetter(l.currentChar())
}

// evaluationNAGs maps the signs that evaluate a position to their NAGs. A sign comes
// before the signs that it starts with.
var evaluationNAGs = []struct{ sign, nag string }{
	{"+/-", "$16"}, {"-/+", "$17"}, {"+/=", "$14"}, {"=/+", "$15"},
	{"+-", "$18"}, {"-+", "$19"}, {"+=", "$14"}, {"=+", "$15"}, {"=", "$10"},
}

// gatherEvaluation returns the NAG token for an evaluation sign, or nil if there is no
// such sign at the position start. The sign follows a move of the game.
func (l *Lexer) gatherEvaluation(start int) *Token {
	if l.lastMove == "" {
		return nil
	}
	text := l.line[start:]
	for _, evaluation := range evaluationNAGs {
		rest, ok := strings.CutPrefix(text, evaluation.sign)
		if ok && (rest == "" || strings.IndexByte(moveSeparators, rest[0]) >= 0) {
			l.pos = start + len(evaluation.sign)
			return l.newToken(Token{Type: NAGToken, TokenString: evaluation.nag})
		}
	}
	return nil
}

// makeNullMoveToken creates a token for a null move.
func (l *Lexer) makeNullMoveToken() *Token {
	move := l.newMove(chess.NullMoveString)
	move.Class = chess.NullMove
	l.lastMove = move.Text
	return l.newToken(Token{Type: MoveToken, MoveDetails: move})
}

// gatherNumeric handles numeric tokens (move numbers, results, castling).
func (l *Lexer) gatherNumeric(initialDigit byte) *Token {
	remaining := l.line[l.pos:]

	switch initialDigit {
	case '0':
		// Could be 0-1 (result) or 0-0 / 0-0-0 (castling)
		if strings.HasPrefix(remaining, "-1") {
			l.pos += 2
			return l.newToken(Token{Type: TerminatingResult, TokenString: "0-1"})
		}
		if strings.HasPrefix(remaining, "-0-0") {
			l.pos += 4
			return l.makeCastleToken("O-O-O", chess.QueensideCastle)
		}
		if strings.HasPrefix(remaining, "-0") {
			l.pos += 2
			return l.makeCastleToken("O-O", chess.KingsideCastle)
		}
		// Some files omit the hyphens, and 0000 is the null move of UCI. These are not
		// move numbers, because no move has the number 0.
		switch zeros := remaining[:len(remaining)-len(strings.TrimLeft(remaining, "0"))]; {
		case !isMoveEnd(remaining[len(zeros):]):
		case zeros == "0":
			l.pos += len(zeros)
			return l.makeCastleToken("O-O", chess.KingsideCastle)
		case zeros == "00":
			l.pos += len(zeros)
			return l.makeCastleToken("O-O-O", chess.QueensideCastle)
		case zeros == "000":
			l.pos += len(zeros)
			return l.makeNullMoveToken()
		}
	case '1':
		if strings.HasPrefix(remaining, "-0") {
			l.pos += 2
			return l.newToken(Token{Type: TerminatingResult, TokenString: "1-0"})
		}
		if strings.HasPrefix(remaining, "/2") {
			l.pos += 2
			if strings.HasPrefix(l.line[l.pos:], "-1/2") {
				l.pos += 4
			}
			return l.newToken(Token{Type: TerminatingResult, TokenString: "1/2-1/2"})
		}
	}

	return l.gatherMoveNumber(initialDigit)
}

// makeCastleToken creates a castling move token.
func (l *Lexer) makeCastleToken(text string, class chess.MoveClass) *Token {
	move := l.newMove(text)
	move.Class = class
	move.PieceToMove = chess.King
	l.lastMove = text
	return l.newToken(Token{Type: MoveToken, MoveDetails: move})
}

// gatherMoveNumber parses a move number token.
func (l *Lexer) gatherMoveNumber(initialDigit byte) *Token {
	start := l.pos - 1
	for l.pos < len(l.line) && unicode.IsDigit(rune(l.currentChar())) {
		l.advance()
	}
	digits := l.line[start:l.pos]

	// Skip trailing dots
	for l.pos < len(l.line) && l.currentChar() == '.' {
		l.advance()
	}

	moveNum, err := strconv.ParseUint(digits, 10, 0)
	if err != nil {
		moveNum = 0
	}

	return l.newToken(Token{Type: MoveNumber, MoveNum: uint(moveNum)})
}

// annotationToNAG converts annotation symbols to NAG strings. As in the C version, only the first
// two symbols count, so !!! is the same as !!.
func annotationToNAG(text string) string {
	switch text[:min(len(text), 2)] {
	case "!":
		return "$1"
	case "?":
		return "$2"
	case "!!":
		return "$3"
	case "??":
		return "$4"
	case "!?":
		return "$5"
	default: // ?!
		return "$6"
	}
}

// isMoveEnd reports whether a move can end before the text.
func isMoveEnd(rest string) bool {
	return rest == "" || strings.IndexByte(moveSeparators+"+#!?", rest[0]) >= 0
}

// EndMoves tells the lexer that the next move belongs to another game. The moves of a game refer
// to each other, so a common group would keep all games in memory that follow a game in use.
func (l *Lexer) EndMoves() {
	l.moves.startGroup()
}

// RestartForNewGame resets lexer state for a new game.
func (l *Lexer) RestartForNewGame() {
	l.lastMove = ""
	l.ravLevel = 0
}

// LineNumber returns the current line number.
func (l *Lexer) LineNumber() uint {
	return l.lineNum
}

// RAVLevel returns the current RAV nesting level.
func (l *Lexer) RAVLevel() uint {
	return l.ravLevel
}
