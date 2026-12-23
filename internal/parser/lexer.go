package parser

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/config"
)

// maxProblems limits the problems that a game keeps. The log receives all of them.
const maxProblems = 10

// Lexer tokenizes PGN input.
type Lexer struct {
	reader   *bufio.Reader
	line     string
	pos      int
	lineNum  uint
	ravLevel uint
	lastMove string
	eof      bool
	err      error    // Read error other than io.EOF
	problems []string // First syntax problems since the last call of takeProblems
	cfg      *config.Config

	// Comment nesting depth
	commentDepth uint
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
	if cfg == nil {
		cfg = config.NewConfig()
	}
	return &Lexer{
		reader:  bufio.NewReader(r),
		lineNum: 0,
		cfg:     cfg,
	}
}

// utf8BOM is the byte order mark that some editors write at the start of a file.
const utf8BOM = "\xef\xbb\xbf"

// lineCommentBraces removes braces. The output puts each comment in braces, so a
// brace in the text would end the comment there.
var lineCommentBraces = strings.NewReplacer("{", "", "}", "")

// readLine reads the next line from input.
func (l *Lexer) readLine() bool {
	line, err := l.reader.ReadString('\n')
	if err != nil && (err != io.EOF || line == "") {
		if err != io.EOF {
			l.err = err
		}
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

// takeProblems returns the problems since the last call and clears the list.
func (l *Lexer) takeProblems() []string {
	problems := l.problems
	l.problems = nil
	return problems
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

// NextToken returns the next token from the input.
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
			return &Token{Type: EOFToken}
		}
		return noToken
	}

	ch := l.currentChar()
	symbolStart := l.pos
	l.advance()

	tokenType := chTab[ch]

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
		return &Token{Type: NAGToken, TokenString: text}

	case Annotate:
		// Gather annotation symbols (!, ?, !!, ??, !?, ?!)
		for l.pos < len(l.line) && chTab[l.currentChar()] == Annotate {
			l.advance()
		}
		text := l.line[symbolStart:l.pos]
		nagStr := annotationToNAG(text)
		return &Token{Type: NAGToken, TokenString: nagStr}

	case CheckSymbol:
		// Allow ++ for double check
		for l.pos < len(l.line) && chTab[l.currentChar()] == CheckSymbol {
			l.advance()
		}
		return &Token{Type: CheckSymbol, TokenString: l.line[symbolStart:l.pos]}

	case Dot:
		// Skip dots
		for l.pos < len(l.line) && chTab[l.currentChar()] == Dot {
			l.advance()
		}
		return noToken

	case RAVStart:
		l.ravLevel++
		return &Token{Type: RAVStart}

	case RAVEnd:
		if l.ravLevel > 0 {
			l.ravLevel--
			return &Token{Type: RAVEnd}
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
		return l.gatherAlpha(ch, symbolStart)

	case Digit:
		return l.gatherNumeric(ch)

	case Star:
		return &Token{Type: TerminatingResult, TokenString: "*"}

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
			return &Token{Type: EOFToken}
		}
		return noToken

	case Operator:
		l.report("Operator in illegal context on line %d.", l.lineNum)
		for l.pos < len(l.line) && chTab[l.currentChar()] == Operator {
			l.advance()
		}
		return noToken

	case ErrorToken:
		l.report("Unknown character %c (0x%x) on line %d.", ch, ch, l.lineNum)
		for l.pos < len(l.line) && chTab[l.currentChar()] == ErrorToken {
			l.advance()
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
		tagName := l.line[start:l.pos]
		tagIndex, ok := chess.StringToTagName[tagName]
		if !ok {
			// New tag - for now just use a high index
			tagIndex = chess.OriginalNumberOfTags
		}
		return &Token{Type: TagToken, TokenString: tagName, TagIndex: int(tagIndex)}
	}
	return noToken
}

// gatherString gathers a quoted string.
func (l *Lexer) gatherString() *Token {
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
			return &Token{Type: StringToken, TokenString: sb.String()}
		}

		sb.WriteByte(ch)
	}

	// String not properly terminated
	l.report("Missing closing quote on line %d.", l.lineNum)
	return &Token{Type: StringToken, TokenString: sb.String()}
}

// gatherComment gathers a comment block.
func (l *Lexer) gatherComment() *Token {
	var sb strings.Builder
	startLine := l.lineNum
	l.commentDepth++

	for {
		for l.pos < len(l.line) {
			ch := l.currentChar()
			l.advance()

			switch {
			case ch == '{' && l.cfg.AllowNestedComments:
				l.commentDepth++
				sb.WriteByte(ch)
			case ch == '}':
				if l.cfg.AllowNestedComments && l.commentDepth > 1 {
					l.commentDepth--
					sb.WriteByte(ch)
				} else {
					l.commentDepth--
					token := l.makeCommentToken(sb.String())
					token.Line = startLine
					return token
				}
			default:
				sb.WriteByte(ch)
			}
		}

		// The text of the line includes its line end
		if !l.readLine() {
			break
		}
	}

	if l.commentDepth > 0 {
		l.commentDepth = 0
		l.report("Missing end of comment.")
	}

	return l.makeCommentToken(sb.String())
}

// makeCommentToken creates a comment token from the given text.
func (l *Lexer) makeCommentToken(text string) *Token {
	return &Token{
		Type:     CommentToken,
		Comments: []*chess.Comment{{Text: strings.TrimSpace(text)}},
	}
}

// gatherAlpha handles alpha characters (potential moves).
func (l *Lexer) gatherAlpha(ch byte, symbolStart int) *Token {
	// Check for null move Z0
	if ch == 'Z' && l.pos < len(l.line) && l.currentChar() == '0' {
		l.advance()
		return l.makeNullMoveToken()
	}

	if !moveChars[ch] {
		l.report("Unknown character %c (0x%x) on line %d.", ch, ch, l.lineNum)
		return noToken
	}

	// Gather move characters
	for l.pos < len(l.line) && moveChars[l.currentChar()] {
		l.advance()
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

	if moveSeemValid(moveText) {
		if move := DecodeMove(moveText); move != nil {
			l.lastMove = moveText
			return &Token{Type: MoveToken, MoveDetails: move}
		}
	}

	l.report("Unknown move text %s on line %d.", moveText, l.lineNum)
	return noToken
}

// makeNullMoveToken creates a token for a null move.
func (l *Lexer) makeNullMoveToken() *Token {
	move := chess.NewMove()
	move.Text = chess.NullMoveString
	move.Class = chess.NullMove
	l.lastMove = chess.NullMoveString
	return &Token{Type: MoveToken, MoveDetails: move}
}

// gatherNumeric handles numeric tokens (move numbers, results, castling).
func (l *Lexer) gatherNumeric(initialDigit byte) *Token {
	remaining := l.line[l.pos:]

	switch initialDigit {
	case '0':
		// Could be 0-1 (result) or 0-0 / 0-0-0 (castling)
		if strings.HasPrefix(remaining, "-1") {
			l.pos += 2
			return &Token{Type: TerminatingResult, TokenString: "0-1"}
		}
		if strings.HasPrefix(remaining, "-0-0") {
			l.pos += 4
			return l.makeCastleToken("O-O-O", chess.QueensideCastle)
		}
		if strings.HasPrefix(remaining, "-0") {
			l.pos += 2
			return l.makeCastleToken("O-O", chess.KingsideCastle)
		}
	case '1':
		if strings.HasPrefix(remaining, "-0") {
			l.pos += 2
			return &Token{Type: TerminatingResult, TokenString: "1-0"}
		}
		if strings.HasPrefix(remaining, "/2") {
			l.pos += 2
			if strings.HasPrefix(l.line[l.pos:], "-1/2") {
				l.pos += 4
			}
			return &Token{Type: TerminatingResult, TokenString: "1/2-1/2"}
		}
	}

	return l.gatherMoveNumber(initialDigit)
}

// makeCastleToken creates a castling move token.
func (l *Lexer) makeCastleToken(text string, class chess.MoveClass) *Token {
	move := chess.NewMove()
	move.Text = text
	move.Class = class
	move.PieceToMove = chess.King
	l.lastMove = text
	return &Token{Type: MoveToken, MoveDetails: move}
}

// gatherMoveNumber parses a move number token.
func (l *Lexer) gatherMoveNumber(initialDigit byte) *Token {
	start := l.pos - 1
	for l.pos < len(l.line) && unicode.IsDigit(rune(l.currentChar())) {
		l.advance()
	}

	// Skip trailing dots
	for l.pos < len(l.line) && l.currentChar() == '.' {
		l.advance()
	}

	numStr := strings.TrimRight(l.line[start:l.pos], ".")
	moveNum, err := strconv.ParseUint(numStr, 10, 0)
	if err != nil {
		moveNum = 0
	}

	return &Token{Type: MoveNumber, MoveNum: uint(moveNum)}
}

// annotationToNAG converts annotation symbols to NAG strings.
func annotationToNAG(text string) string {
	switch text {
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
	case "?!":
		return "$6"
	default:
		return "$0"
	}
}

// moveSeemValid does a basic check if the move text looks valid.
func moveSeemValid(text string) bool {
	if len(text) < 2 {
		return false
	}

	// Castling
	if text == "O-O" || text == "O-O-O" || text == "o-o" || text == "o-o-o" ||
		text == "0-0" || text == "0-0-0" {
		return true
	}

	// Must contain at least one file (a-h) and one rank (1-8)
	hasFile := false
	hasRank := false
	for _, c := range text {
		if c >= 'a' && c <= 'h' {
			hasFile = true
		}
		if c >= '1' && c <= '8' {
			hasRank = true
		}
	}

	return hasFile && hasRank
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
