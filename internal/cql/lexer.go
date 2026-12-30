package cql

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// tokenKind is the type of a token.
type tokenKind uint8

const (
	endToken        tokenKind = iota
	nameToken                 // a filter, a variable, or a word such as o-o
	numberToken               // 42
	stringToken               // "text", or a sign such as \n
	designatorToken           // R, [Rr]a1, b-d4 or .
	symbolToken               // an operator or a bracket
	remarkToken               // ///, which starts a comment for the output
	groupToken                // \1 or \-1, a part of the last text that a regular expression matched
	invalidToken
)

// token is one word of a query.
type token struct {
	kind   tokenKind
	text   string // the ASCII form of a symbol, or the content of a string
	pos    int    // the offset of the first byte
	end    int    // the offset after the last byte
	spaced bool   // white space or a comment comes before the token
	blank  bool   // an empty line comes before the token

	number  int
	pieces  pieceSet // of a designator, or 0 if it names only squares
	squares []area   // of a designator, or nil if it names only pieces
}

func (t *token) is(symbol string) bool { return t.kind == symbolToken && t.text == symbol }

func (t *token) isName(name string) bool { return t.kind == nameToken && t.text == name }

// area is a set of squares on some files and some ranks. It has one bit for each of them.
type area struct {
	files, ranks uint8
}

func (a area) set() bitboard {
	var set bitboard
	for rank := range 8 {
		if a.ranks>>rank&1 != 0 {
			set |= bitboard(a.files) << (8 * rank)
		}
	}
	return set
}

// lexer splits a query into tokens. The parser can move offset to read a text again.
type lexer struct {
	text   string
	offset int

	// isVariable reports whether a name is a variable, so that c[1] is a part of it and
	// not the square c1.
	isVariable func(name string) bool
}

// symbols lists the operators and the brackets. A symbol comes after the longer ones
// that start with it.
var symbols = []string{
	"[element]", "[forall]", "[<=]", "[>=]", "[<]", "[>]", "[x]", "[]",
	"-->", "<--", "->", "<-", "--", "<=", ">=", "==", "!=", "=?", "+=", "-=", "*=", "/=", "%=", "~~",
	"<", ">", "=", "+", "-", "*", "/", "%", "~", "|", "&", "#", ":", ",", "?", "(", ")", "{", "}", "[", "]",
}

// signs gives the ASCII form of the characters that CQL permits in place of a word or a symbol.
var signs = map[rune]string{
	'\u22a2': "path",
	'\u25ce': "focus",
	'\u2735': "flip",
	'\u2b13': "flipcolor",
	'\u2219': "currentposition",
	'\u00d7': "[x]",
	'\u2192': "->",
	'\u2190': "<-",
	'\u2264': "<=",
	'\u2265': ">=",
	'\u2260': "!=",
	'\u220a': "[element]",
	'\u2208': "[element]",
	'\u222a': "|",
	'\u2229': "&",
	'\u2200': "[forall]",
	'\u227a': "[<]",
	'\u227b': "[>]",
	'\u227c': "[<=]",
	'\u227d': "[>=]",
	'\u2015': "-", // two of them are --
}

// figurines gives the pieces that a character stands for. Some of them can follow each other.
var figurines = map[rune]pieceSet{
	'\u2654': 1 << whiteKing, '\u2655': 1 << whiteQueen, '\u2656': 1 << whiteRook,
	'\u2657': 1 << whiteBishop, '\u2658': 1 << whiteKnight, '\u2659': 1 << whitePawn,
	'\u265a': 1 << blackKing, '\u265b': 1 << blackQueen, '\u265c': 1 << blackRook,
	'\u265d': 1 << blackBishop, '\u265e': 1 << blackKnight, '\u265f': 1 << blackPawn,
	'\u25b3': whitePieces, '\u25b2': blackPieces, '\u25ed': anyPiece, '\u25a1': 1 << empty,
}

// piecesOf returns the pieces that a letter stands for, or 0.
func piecesOf(letter byte) pieceSet {
	switch letter {
	case 'A':
		return whitePieces
	case 'a':
		return blackPieces
	}
	if i := strings.IndexByte("_PNBRQKpnbrqk", letter); i >= 0 {
		return 1 << i
	}
	return 0
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isNameByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || isDigit(c) || c == '_' || c == '$'
}

// next returns the token at the offset, and moves the offset after it.
func (l *lexer) next() token {
	start := l.offset
	blank := l.skipSpace()
	tok := l.scan()
	tok.spaced = tok.pos > start
	tok.blank = blank
	l.offset = tok.end
	return tok
}

// skipSpace skips white space and comments. It reports whether that has an empty line.
func (l *lexer) skipSpace() (blank bool) {
	newlines := 0
	for l.offset < len(l.text) {
		rest := l.text[l.offset:]
		switch {
		case rest[0] == '\n':
			newlines++
			blank = blank || newlines > 1
			l.offset++
		case rest[0] == ' ' || rest[0] == '\t' || rest[0] == '\r':
			l.offset++
		case strings.HasPrefix(rest, "//") && (!strings.HasPrefix(rest, "///") || strings.HasPrefix(rest, "////")):
			l.offset += lineLength(rest)
			newlines = 0
		case strings.HasPrefix(rest, "/*"):
			end := strings.Index(rest, "*/")
			if end < 0 {
				return blank
			}
			l.offset += end + len("*/")
			newlines = 0
		default:
			return blank
		}
	}
	return blank
}

// lineLength returns the length of the first line, without the end of the line.
func lineLength(text string) int {
	if end := strings.IndexByte(text, '\n'); end >= 0 {
		return end
	}
	return len(text)
}

// scan reads the token at the offset, which is not white space.
func (l *lexer) scan() token {
	rest := l.text[l.offset:]
	tok := token{pos: l.offset, end: l.offset}
	switch {
	case rest == "":
		return tok
	case rest[0] == '"':
		return l.scanString(tok)
	case rest[0] == '\\':
		return l.scanEscape(tok)
	case strings.HasPrefix(rest, "/*"):
		return tok.with(invalidToken, "/*", len("/*")) // a comment without an end
	case strings.HasPrefix(rest, "///"):
		return tok.with(remarkToken, "///", len("///"))
	case isDigit(rest[0]):
		length := leadingBytes(rest, isDigit)
		number, err := strconv.Atoi(rest[:length])
		if err != nil {
			return tok.with(invalidToken, rest[:length], length)
		}
		tok.number = number
		return tok.with(numberToken, rest[:length], length)
	case rest[0] >= utf8.RuneSelf:
		return l.scanSign(tok)
	}

	if designator, ok := l.scanDesignator(tok); ok {
		return designator
	}
	if length := nameLength(rest); length > 0 {
		return tok.with(nameToken, rest[:length], length)
	}
	for _, symbol := range symbols {
		if strings.HasPrefix(rest, symbol) {
			return tok.with(symbolToken, symbol, len(symbol))
		}
	}
	return tok.with(invalidToken, rest[:1], 1)
}

// with completes a token that starts at tok.pos.
func (t token) with(kind tokenKind, text string, length int) token {
	t.kind, t.text, t.end = kind, text, t.pos+length
	return t
}

// leadingBytes counts the bytes at the start of the text that the function accepts.
func leadingBytes(text string, accept func(byte) bool) int {
	length := 0
	for length < len(text) && accept(text[length]) {
		length++
	}
	return length
}

// nameLength returns the length of the name at the start of the text, or 0.
func nameLength(text string) int {
	for _, castling := range []string{"o-o-o", "o-o"} {
		if strings.HasPrefix(text, castling) && endsWord(text[len(castling):]) {
			return len(castling)
		}
	}
	if isDigit(text[0]) {
		return 0
	}
	return leadingBytes(text, isNameByte)
}

// endsWord reports whether no letter or digit follows.
func endsWord(rest string) bool { return rest == "" || !isNameByte(rest[0]) }

func (l *lexer) scanString(tok token) token {
	rest := l.text[l.offset+1:]
	end := strings.IndexByte(rest, '"')
	if end < 0 {
		return tok.with(invalidToken, `"`+rest, len(rest)+1)
	}
	return tok.with(stringToken, rest[:end], end+2)
}

var groupPattern = regexp.MustCompile(`^\\-?[0-9]+`)

// scanEscape reads a sign that starts with a backslash.
func (l *lexer) scanEscape(tok token) token {
	rest := l.text[l.offset:]
	if group := groupPattern.FindString(rest); group != "" {
		return tok.with(groupToken, group[1:], len(group))
	}
	if len(rest) > 1 {
		if i := strings.IndexByte(`ntr"\`, rest[1]); i >= 0 {
			return tok.with(stringToken, "\n\t\r\"\\"[i:i+1], 2)
		}
	}
	return tok.with(invalidToken, `\`, 1)
}

// scanSign reads a character that is not ASCII, or a sequence of figurines.
func (l *lexer) scanSign(tok token) token {
	rest := l.text[l.offset:]
	length := 0
	for {
		r, size := utf8.DecodeRuneInString(rest[length:])
		pieces, ok := figurines[r]
		if !ok {
			break
		}
		tok.pieces |= pieces
		length += size
	}
	if length > 0 {
		areas, size := scanSquares(rest[length:])
		tok.squares = areas
		return tok.with(designatorToken, rest[:length+size], length+size)
	}

	r, size := utf8.DecodeRuneInString(rest)
	if r == '\u25a6' {
		tok.squares = []area{{0xff, 0xff}}
		return tok.with(designatorToken, ".", size)
	}
	sign, ok := signs[r]
	switch {
	case !ok:
		return tok.with(invalidToken, string(r), size)
	case strings.HasPrefix(rest[size:], string(r)) && sign == "-":
		return tok.with(symbolToken, "--", 2*size)
	case isNameByte(sign[0]):
		return tok.with(nameToken, sign, size)
	default:
		return tok.with(symbolToken, sign, size)
	}
}

// scanDesignator reads pieces, squares, or both.
func (l *lexer) scanDesignator(tok token) (token, bool) {
	rest := l.text[l.offset:]
	if rest[0] == '.' {
		tok.squares = []area{{0xff, 0xff}}
		return tok.with(designatorToken, ".", 1), true
	}
	if squares, length := l.scanSquareSet(rest); length > 0 {
		tok.squares = []area{squares}
		return tok.with(designatorToken, rest[:length], length), true
	}
	if squares, length := scanSquares(rest); length > 0 {
		tok.squares = squares
		return tok.with(designatorToken, rest[:length], length), true
	}

	pieces, length := scanPieces(rest)
	if length == 0 {
		return tok, false
	}
	squares, size := scanSquares(rest[length:])
	if size == 0 && rest[0] != '[' && !endsWord(rest[length:]) {
		return tok, false // a name that starts with the letter of a piece
	}
	tok.pieces, tok.squares = pieces, squares
	return tok.with(designatorToken, rest[:length+size], length+size), true
}

// scanPieces reads a letter or a set such as [Rr] at the start of the text.
func scanPieces(text string) (pieces pieceSet, length int) {
	if text[0] != '[' {
		if pieces = piecesOf(text[0]); pieces != 0 {
			return pieces, 1
		}
		return 0, 0
	}
	letters, _, closed := strings.Cut(text[1:], "]")
	if !closed || letters == "" {
		return 0, 0
	}
	for i := range len(letters) {
		content := piecesOf(letters[i])
		if content == 0 {
			return 0, 0
		}
		pieces |= content
	}
	return pieces, len(letters) + 2
}

// scanSquares reads squares such as e4, a-h1 or [a1,b2-7] at the start of the text.
func scanSquares(text string) (squares []area, length int) {
	if text == "" {
		return nil, 0
	}
	if text[0] != '[' {
		single, size := scanArea(text)
		if size == 0 || !endsWord(text[size:]) {
			return nil, 0
		}
		return []area{single}, size
	}
	list, _, closed := strings.Cut(text[1:], "]")
	if !closed {
		return nil, 0
	}
	for part := range strings.SplitSeq(list, ",") {
		part = strings.TrimSpace(part)
		single, size := scanArea(part)
		if size == 0 || size != len(part) {
			return nil, 0
		}
		squares = append(squares, single)
	}
	return squares, len(list) + 2
}

// scanArea reads the squares that a range of files and a range of ranks have in common.
func scanArea(text string) (squares area, length int) {
	files, fileLength := scanRange(text, 'a', 'h')
	if fileLength == 0 {
		return area{}, 0
	}
	ranks, rankLength := scanRange(text[fileLength:], '1', '8')
	if rankLength == 0 {
		return area{}, 0
	}
	return area{files, ranks}, fileLength + rankLength
}

// scanRange reads one character from first to last, or two of them with a hyphen.
func scanRange(text string, first, last byte) (set uint8, length int) {
	inRange := func(i int) bool { return i < len(text) && text[i] >= first && text[i] <= last }
	if !inRange(0) {
		return 0, 0
	}
	low, high, length := text[0]-first, text[0]-first, 1
	if len(text) > 2 && text[1] == '-' && inRange(2) && text[2] >= text[0] {
		high, length = text[2]-first, 3
	}
	return uint8(1<<(high+1) - 1<<low), length
}

var squareSetPattern = regexp.MustCompile(`^([a-h]|\[(?:[a-h]-[a-h]|[a-h]+)\])([1-8]|\[(?:[1-8]-[1-8]|[1-8]+)\])`)

// scanSquareSet reads squares with a set of files or a set of ranks in brackets, such as
// [a-h]1, a[1-8] or [ab][12].
func (l *lexer) scanSquareSet(text string) (squares area, length int) {
	match := squareSetPattern.FindStringSubmatch(text)
	if match == nil || !strings.Contains(match[0], "[") || !endsWord(text[len(match[0]):]) {
		return area{}, 0
	}
	if text[0] != '[' && l.isVariable(text[:1]) {
		return area{}, 0
	}
	files, ranks := charSet(match[1], 'a'), charSet(match[2], '1')
	if files == 0 || ranks == 0 {
		return area{}, 0
	}
	return area{files, ranks}, len(match[0])
}

// charSet reads the characters of a set, with or without brackets. A range that ends
// before it starts is empty.
func charSet(text string, first byte) uint8 {
	text = strings.Trim(text, "[]")
	if strings.Contains(text, "-") {
		if text[2] < text[0] {
			return 0
		}
		return uint8(1<<(text[2]-first+1) - 1<<(text[0]-first))
	}
	var set uint8
	for i := range len(text) {
		set |= 1 << (text[i] - first)
	}
	return set
}
