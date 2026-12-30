package matching

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
	"github.com/lgbarn/pgn-extract-go/internal/hashing"
	"github.com/lgbarn/pgn-extract-go/internal/parser"
)

// Match is a position of a game that matches a filter.
type Match struct {
	Move  *chess.Move // the last move before the position, or nil for the start position
	Board *chess.Board
	Label string // the label of the pattern, if it has one

	// FirstSide is the side that has the first pieces of a material filter: White or Black.
	FirstSide string
}

// FindPosition returns the first position of the main line for which matches is true, or nil.
func FindPosition(game *chess.Game, matches func(*chess.Board) bool) *Match {
	board := engine.NewBoardForGame(game)
	if matches(board) {
		return &Match{Board: board}
	}
	for move := game.Moves; move != nil && engine.ApplyMove(board, move); move = move.Next {
		if matches(board) {
			return &Match{Move: move, Board: board}
		}
	}
	return nil
}

// squareSet is a set of possible contents of a square. Each colored piece has a bit, and
// an empty square has one.
type squareSet uint64

const (
	emptySquare squareSet = 1 << chess.Empty

	// anySquares stands for a * in a rankPattern: any number of squares with any contents.
	anySquares squareSet = 0
)

var (
	whitePieces = pieceSet(chess.White)
	blackPieces = pieceSet(chess.Black)
	anyContents = emptySquare | whitePieces | blackPieces
)

// pieceSet returns the set of all pieces of a color.
func pieceSet(colour chess.Colour) squareSet {
	var set squareSet
	for piece := chess.Pawn; piece <= chess.King; piece++ {
		set |= 1 << chess.MakeColouredPiece(colour, piece)
	}
	return set
}

// rankPattern has the permitted contents of each square of a rank, from the a-file on.
type rankPattern []squareSet

// pattern is a position to look for.
type pattern struct {
	ranks []rankPattern // from rank 8 to rank 1
	label string
}

// newPattern parses the piece placement of a FEN, which can have wildcards:
//   - ? is any square
//   - ! is any piece
//   - A is any white piece, and a is any black piece
//   - _ is an empty square
//   - * is any number of squares
//   - [BN] is one of the listed contents, and [^BN] is any other contents
func newPattern(placement, label string) (*pattern, error) {
	ranks := strings.Split(placement, "/")
	if len(ranks) != chess.BoardSize {
		return nil, fmt.Errorf("pattern %q has %d ranks instead of %d", placement, len(ranks), chess.BoardSize)
	}
	parsed := &pattern{label: label}
	for _, text := range ranks {
		rank, err := parseRankPattern([]rune(text))
		if err != nil {
			return nil, fmt.Errorf("rank %q of pattern %q %w", text, placement, err)
		}
		parsed.ranks = append(parsed.ranks, rank)
	}
	return parsed, nil
}

// parseRankPattern parses one rank of a pattern.
func parseRankPattern(symbols []rune) (rankPattern, error) {
	var rank rankPattern
	squares := 0
	for i := 0; i < len(symbols); i++ {
		symbol := symbols[i]
		switch {
		case symbol == '*':
			if len(rank) == 0 || rank[len(rank)-1] != anySquares {
				rank = append(rank, anySquares)
			}
			continue
		case symbol >= '1' && symbol <= '8':
			count := int(symbol - '0')
			rank = append(rank, slices.Repeat(rankPattern{emptySquare}, count)...)
			squares += count
			continue
		case symbol == '[':
			length := slices.Index(symbols[i+1:], ']')
			if length < 0 {
				return nil, errors.New("has no ] after [")
			}
			set, err := parseBrackets(symbols[i+1 : i+1+length])
			if err != nil {
				return nil, err
			}
			rank = append(rank, set)
			i += length + 1
		default:
			set, err := symbolSet(symbol)
			if err != nil {
				return nil, err
			}
			rank = append(rank, set)
		}
		squares++
	}
	if squares > chess.BoardSize || (squares < chess.BoardSize && !slices.Contains(rank, anySquares)) {
		return nil, fmt.Errorf("does not have %d squares", chess.BoardSize)
	}
	return rank, nil
}

// parseBrackets returns the contents that the text between two brackets permits.
func parseBrackets(symbols []rune) (squareSet, error) {
	inverted := len(symbols) > 0 && symbols[0] == '^'
	if inverted {
		symbols = symbols[1:]
	}
	var set squareSet
	for _, symbol := range symbols {
		contents, err := symbolSet(symbol)
		if err != nil {
			return 0, err
		}
		set |= contents
	}
	if inverted {
		set = anyContents &^ set
	}
	if set == 0 {
		return 0, errors.New("has brackets that match nothing")
	}
	return set, nil
}

// symbolSet returns the contents that a symbol for one square permits.
func symbolSet(symbol rune) (squareSet, error) {
	switch symbol {
	case '?':
		return anyContents, nil
	case '!':
		return whitePieces | blackPieces, nil
	case 'A':
		return whitePieces, nil
	case 'a':
		return blackPieces, nil
	case '_':
		return emptySquare, nil
	}
	for piece := chess.Pawn; piece <= chess.King; piece++ {
		switch letter := rune(piece.Letter()); symbol {
		case letter:
			return 1 << chess.W(piece), nil
		case letter - 'A' + 'a':
			return 1 << chess.B(piece), nil
		}
	}
	return 0, fmt.Errorf("has an unknown character %q", symbol)
}

// matches reports whether a position matches the pattern.
func (p *pattern) matches(board *chess.Board) bool {
	for i, rank := range p.ranks {
		if !rank.matches(board, chess.Hedge+chess.BoardSize-1-i, chess.Hedge) {
			return false
		}
	}
	return true
}

// matches reports whether the squares of a rank match the pattern, from a file on. The rank and
// the file are indexes of the board array.
func (rp rankPattern) matches(board *chess.Board, rank, file int) bool {
	const end = chess.Hedge + chess.BoardSize
	for i, permitted := range rp {
		if permitted == anySquares {
			rest := rp[i+1:]
			if len(rest) == 0 {
				return true
			}
			for ; file < end; file++ {
				if rest.matches(board, rank, file) {
					return true
				}
			}
			return false
		}
		if file == end || permitted&(1<<board.Squares[file][rank]) == 0 {
			return false
		}
		file++
	}
	return file == end
}

// invertPattern exchanges the colors in a pattern.
func invertPattern(placement string) string {
	ranks := strings.Split(strings.Map(func(symbol rune) rune {
		switch {
		case symbol >= 'A' && symbol <= 'Z':
			return symbol - 'A' + 'a'
		case symbol >= 'a' && symbol <= 'z':
			return symbol - 'a' + 'A'
		default:
			return symbol
		}
	}, placement), "/")
	slices.Reverse(ranks)
	return strings.Join(ranks, "/")
}

// PositionMatcher looks for positions in games. A game matches if it has one of them.
type PositionMatcher struct {
	// Each alternative is a list of positions that a game must reach in this order.
	alternatives [][]*pattern
	hashCodes    map[uint64]bool

	// SideToMove is the side that has the move in the positions.
	SideToMove chess.WhoseMove
	// PlyLimit is the last half-move to search, counted from move 1. This is also so in a game that
	// starts from a FEN with a later move number. 0 means no limit.
	PlyLimit int
	// StartPly is the first half-move to search, counted in the same way. The start position of a
	// game belongs to the first half-move. 0 means no limit.
	StartPly int
	// MainLineOnly excludes the positions in variations.
	MainLineOnly bool
}

// NewPositionMatcher creates a new position matcher.
func NewPositionMatcher() *PositionMatcher {
	return &PositionMatcher{hashCodes: make(map[uint64]bool), SideToMove: chess.EitherToMove}
}

// AddFEN adds a position. Only the piece placement of the FEN counts.
func (pm *PositionMatcher) AddFEN(fen, label string) error {
	return pm.AddPattern(fen, label, false)
}

// AddPattern adds a FEN that can have wildcards in the piece placement. Its other fields have
// no effect. With includeInvert, the pattern with exchanged colors is an alternative, and its
// label ends with I.
func (pm *PositionMatcher) AddPattern(fen, label string, includeInvert bool) error {
	placement := firstField(fen)
	parsed, err := newPattern(placement, label)
	if err != nil {
		return err
	}
	pm.alternatives = append(pm.alternatives, []*pattern{parsed})
	if !includeInvert {
		return nil
	}
	if label != "" {
		label += "I"
	}
	return pm.AddPattern(invertPattern(placement), label, false)
}

// AddHashCode adds the Polyglot hash code of a position.
func (pm *PositionMatcher) AddHashCode(text string) error {
	hash, err := strconv.ParseUint(text, 16, 64)
	if err != nil || len(text) > 16 {
		return fmt.Errorf("%q is not a hash code of 1 to 16 hexadecimal digits", text)
	}
	pm.hashCodes[hash] = true
	return nil
}

// Load adds the positions of a file. A line has a FEN, or moves from the start position. The
// moves stand for the position after them, which a game can reach with another move order. FENs
// in lines that follow each other are positions that a game must reach in this order.
func (pm *PositionMatcher) Load(r io.Reader) error {
	var list []*pattern
	endList := func() {
		if len(list) > 0 {
			pm.alternatives = append(pm.alternatives, list)
			list = nil
		}
	}
	scanner := bufio.NewScanner(r)
	for lineNum := 1; scanner.Scan(); lineNum++ {
		line := strings.TrimSpace(scanner.Text())
		if IsComment(line) {
			continue
		}
		var err error
		if placement := firstField(line); strings.Contains(placement, "/") {
			var position *pattern
			position, err = newPattern(placement, "")
			list = append(list, position)
		} else {
			endList()
			if line != "" {
				err = pm.addMoves(line)
			}
		}
		if err != nil {
			return fmt.Errorf("line %d: %w", lineNum, err)
		}
	}
	endList()
	return scanner.Err()
}

// firstField returns the text before the first space.
func firstField(text string) string {
	for field := range strings.FieldsSeq(text) {
		return field
	}
	return ""
}

// addMoves adds the position after a line of moves from the start position.
func (pm *PositionMatcher) addMoves(line string) error {
	board := engine.NewInitialBoard()
	var made []string
	for _, text := range parseMoveSequence(line) {
		if text == "*" {
			break
		}
		move := parser.DecodeMove(normalizeMove(text))
		if !engine.IsLegalMove(board, move) || !engine.ApplyMove(board, move) {
			if len(made) == 0 {
				return fmt.Errorf("%q is not a legal first move", text)
			}
			return fmt.Errorf("%q is not a legal move after %s", text, strings.Join(made, " "))
		}
		made = append(made, text)
	}
	if len(made) == 0 {
		return fmt.Errorf("%q has no moves", line)
	}
	return pm.AddFEN(engine.BoardToFEN(board), "")
}

// MatchGame returns the first position of a game that matches, or nil.
func (pm *PositionMatcher) MatchGame(game *chess.Game) *Match {
	if matches := pm.FindMatches(game); len(matches) > 0 {
		return &matches[0]
	}
	return nil
}

// FindMatches returns the first position of the main line that matches, and the first one of
// each variation before it. The position of the main line comes first.
func (pm *PositionMatcher) FindMatches(game *chess.Game) []Match {
	if pm.PatternCount() == 0 {
		return nil
	}
	board := engine.NewBoardForGame(game)
	ply := 2*int(board.MoveNumber) - 1 //nolint:gosec // G115: a move number is far below the limit
	if board.ToMove == chess.Black {
		ply++
	}
	reached := make([]int, len(pm.alternatives))
	if label, found := pm.matchPosition(board, ply, reached); found {
		return []Match{{Board: board, Label: label}}
	}
	return pm.searchLine(board, game.Moves, ply, reached)
}

// searchLine looks for the positions after the moves of a line, of which the first one is the
// half-move with the number ply.
func (pm *PositionMatcher) searchLine(board *chess.Board, line *chess.Move, ply int, reached []int) []Match {
	var matches []Match
	for move := line; move != nil && (pm.PlyLimit == 0 || ply <= pm.PlyLimit); move, ply = move.Next, ply+1 {
		if !pm.MainLineOnly {
			for _, variation := range move.Variations {
				matches = append(matches, pm.searchLine(board.Copy(), variation.Moves, ply, slices.Clone(reached))...)
			}
		}
		if !engine.ApplyMove(board, move) {
			break
		}
		if label, found := pm.matchPosition(board, ply, reached); found {
			return slices.Insert(matches, 0, Match{Move: move, Board: board, Label: label})
		}
	}
	return matches
}

// matchPosition reports whether a position is a hash code or completes an alternative, and
// returns its label. It updates reached, the number of positions that the line has reached in
// each alternative.
func (pm *PositionMatcher) matchPosition(board *chess.Board, ply int, reached []int) (label string, found bool) {
	switch {
	case ply < pm.StartPly,
		pm.SideToMove == chess.WhiteToMove && board.ToMove != chess.White,
		pm.SideToMove == chess.BlackToMove && board.ToMove != chess.Black:
		return "", false
	}
	for i, list := range pm.alternatives {
		next := list[reached[i]]
		if !next.matches(board) {
			continue
		}
		reached[i]++
		if reached[i] == len(list) {
			return next.label, true
		}
	}
	return "", len(pm.hashCodes) > 0 && pm.hashCodes[hashing.GenerateZobristHash(board)]
}

// PatternCount returns the number of alternatives.
func (pm *PositionMatcher) PatternCount() int {
	return len(pm.alternatives) + len(pm.hashCodes)
}
