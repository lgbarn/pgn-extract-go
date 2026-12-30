package matching

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
)

// MaterialMatcher finds positions by the pieces that each side has.
type MaterialMatcher struct {
	alternatives []material // a position must have one of them
}

// material describes the pieces of both sides.
type material struct {
	first, second pieceRules
	halfMoves     int            // the material must last for this number of half-moves
	firstSides    []chess.Colour // the sides that can have the first pieces
}

// pieceCounts has the number of pieces of one side for each kind of piece. Bishops and
// knights also count as minorPiece.
type pieceCounts [chess.NumPieceValues + 1]int

const minorPiece = chess.NumPieceValues

// pieceRules has a rule for each kind of piece. The rule for a kind that a description does
// not name is the zero value: no piece.
type pieceRules [chess.NumPieceValues + 1]countRule

// countRule limits the number of pieces of one kind, or the difference from the number that
// the other side has.
type countRule struct {
	min, max     int
	isDifference bool
	isExcluded   bool // the number must not be from min to max
}

var anyNumber = countRule{max: math.MaxInt}

func (r countRule) permits(count, otherSide int) bool {
	if r.isDifference {
		count -= otherSide
	}
	return (r.min <= count && count <= r.max) != r.isExcluded
}

// NewMaterialMatcher creates a new material matcher.
func NewMaterialMatcher() *MaterialMatcher {
	return &MaterialMatcher{}
}

// ValidateMaterialPattern returns an error if the pattern is not one or two
// lists of piece letters with a colon between them.
func ValidateMaterialPattern(pattern string) error {
	if strings.Count(pattern, ":") > 1 {
		return fmt.Errorf("material pattern %q has more than one colon", pattern)
	}
	for _, c := range pattern {
		if !strings.ContainsRune("KQRBNPkqrbnp:", c) {
			return fmt.Errorf("material pattern %q has an invalid character %q: use K, Q, R, B, N, P and one colon, or the name of a file", pattern, c)
		}
	}
	return nil
}

// AddPattern adds a pattern such as "QR:qrr", with the white pieces before the colon and the
// black pieces after it. A position must have at least these pieces, or exactly these pieces.
// Each side always has a king, so a pattern does not have to name it.
func (mm *MaterialMatcher) AddPattern(pattern string, exact bool) error {
	if err := ValidateMaterialPattern(pattern); err != nil {
		return err
	}
	white, black, _ := strings.Cut(pattern, ":")
	mm.alternatives = append(mm.alternatives, material{
		first:      patternRules(white, exact),
		second:     patternRules(black, exact),
		firstSides: []chess.Colour{chess.White},
	})
	return nil
}

// patternRules returns the rules for one side of a pattern.
func patternRules(letters string, exact bool) pieceRules {
	rules := pieceRules{minorPiece: anyNumber}
	for _, letter := range letters {
		rules[pieceKind(letter)].min++
	}
	for kind := chess.Pawn; kind <= chess.King; kind++ {
		if exact && (kind != chess.King || rules[kind].min > 0) {
			rules[kind].max = rules[kind].min
		} else {
			rules[kind].max = math.MaxInt
		}
	}
	return rules
}

// pieceKind returns the piece for one of the letters K, Q, R, B, N, P and L.
func pieceKind(letter rune) chess.Piece {
	switch unicode.ToUpper(letter) {
	case 'K':
		return chess.King
	case 'Q':
		return chess.Queen
	case 'R':
		return chess.Rook
	case 'B':
		return chess.Bishop
	case 'N':
		return chess.Knight
	case 'P':
		return chess.Pawn
	default:
		return minorPiece
	}
}

// LoadFile adds the material descriptions of a file, which has one on each line.
func (mm *MaterialMatcher) LoadFile(filename string, bothColors bool) error {
	file, err := os.Open(filename) // #nosec G304 -- the user names the file
	if err != nil {
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for lineNum := 1; scanner.Scan(); lineNum++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || IsComment(line) {
			continue
		}
		if err := mm.AddDescription(line, bothColors); err != nil {
			return fmt.Errorf("line %d: %w", lineNum, err)
		}
	}
	return scanner.Err()
}

// defaultHalfMoves is the number of half-moves for which the material of a description
// without a number must last. It leaves out the positions in the middle of an exchange.
const defaultHalfMoves = 2

// AddDescription adds a description of the C version of pgn-extract, such as "4 QR2P+ QB1N1P=".
// It has the number of half-moves for which the material must last, the pieces of one side, and
// the pieces of the other side, which has only a king if they are missing. The first pieces are
// the white ones, or the pieces of any side with bothColors.
func (mm *MaterialMatcher) AddDescription(description string, bothColors bool) error {
	fields := strings.Fields(description)
	if comment := slices.IndexFunc(fields, IsComment); comment >= 0 {
		fields = fields[:comment]
	}
	added := material{halfMoves: defaultHalfMoves, firstSides: []chess.Colour{chess.White}}
	if bothColors {
		added.firstSides = []chess.Colour{chess.White, chess.Black}
	}
	if len(fields) > 0 {
		if number, err := strconv.Atoi(fields[0]); err == nil && number >= 0 {
			added.halfMoves = number
			fields = fields[1:]
		}
	}

	switch len(fields) {
	case 0:
		return fmt.Errorf("%q has no pieces", description)
	case 1:
		fields = append(fields, "K")
	case 2:
	default:
		return fmt.Errorf("%q has more than two groups of pieces", description)
	}
	var err error
	if added.first, err = descriptionRules(fields[0]); err == nil {
		added.second, err = descriptionRules(fields[1])
	}
	if err != nil {
		return fmt.Errorf("%q %w", description, err)
	}
	mm.alternatives = append(mm.alternatives, added)
	return nil
}

// describedPiece is a piece of a description: its letter, a number and an operator.
var describedPiece = regexp.MustCompile(`^([KQRBNPLkqrbnpl])([0-9]?)([<>]=?|[-+*?=#])?`)

// descriptionRules returns the rules for one group of pieces of a description.
func descriptionRules(group string) (pieceRules, error) {
	var rules pieceRules
	named := make(map[chess.Piece]bool)
	for rest := group; rest != ""; {
		part := describedPiece.FindStringSubmatch(rest)
		if part == nil {
			return rules, fmt.Errorf("has %q where a piece must be: use K, Q, R, B, N, P or L, then one digit at most, then a sign such as + or >=", []rune(rest)[0])
		}
		rest = rest[len(part[0]):]
		kind, number, operator := pieceKind(rune(part[1][0])), part[2], part[3]
		switch {
		case named[kind]:
			return rules, fmt.Errorf("has the piece %s two times in one group", part[1])
		case kind == chess.King && number+operator != "":
			return rules, fmt.Errorf("has %s, but each side always has one king", part[0])
		case number != "" && operator != "" && strings.Contains("*?=#", operator):
			return rules, fmt.Errorf("has %s, but the sign %s does not use a number", part[0], operator)
		}
		named[kind] = true
		rules[kind] = newCountRule(number, operator)
	}

	rules[chess.King] = anyNumber
	if !named[minorPiece] {
		rules[minorPiece] = anyNumber
		return rules, nil
	}
	for _, kind := range []chess.Piece{chess.Bishop, chess.Knight} {
		if !named[kind] {
			rules[kind] = anyNumber
		}
	}
	return rules, nil
}

// newCountRule returns the rule for a digit, which is 1 if it is missing, and an operator.
func newCountRule(digit, operator string) countRule {
	number := 1
	if digit != "" {
		number = int(digit[0] - '0')
	}
	switch operator {
	case "+":
		return countRule{min: number, max: math.MaxInt}
	case "-":
		return countRule{max: number}
	case "*":
		return anyNumber
	case "?":
		return countRule{max: 1}
	case "=":
		return countRule{isDifference: true}
	case "#":
		return countRule{isDifference: true, isExcluded: true}
	case ">":
		return countRule{isDifference: true, min: number, max: math.MaxInt}
	case "<":
		return countRule{isDifference: true, min: math.MinInt, max: -number}
	case ">=":
		return countRule{isDifference: true, min: number, max: number}
	case "<=":
		return countRule{isDifference: true, min: -number, max: -number}
	default:
		return countRule{min: number, max: number}
	}
}

// FindMatch returns the first position of the main line that matches, or nil. If the material
// must last, it is the position after the last one of these half-moves.
func (mm *MaterialMatcher) FindMatch(game *chess.Game) *Match {
	// The number of positions in a row that have the material, if White or Black has the first pieces.
	lasted := make([][2]int, len(mm.alternatives))
	var firstSide chess.Colour
	match := FindPosition(game, func(board *chess.Board) bool {
		counts := countPieces(board)
		for i := range mm.alternatives {
			alternative := &mm.alternatives[i]
			for _, side := range alternative.firstSides {
				if !alternative.matches(counts[side], counts[side.Opposite()]) {
					lasted[i][side] = 0
					continue
				}
				if lasted[i][side]++; lasted[i][side] > alternative.halfMoves {
					firstSide = side
					return true
				}
			}
		}
		return false
	})
	if match != nil {
		match.FirstSide = firstSide.String()
	}
	return match
}

// matches reports whether the two sides have the first and the second pieces.
func (m *material) matches(first, second pieceCounts) bool {
	for kind := range first {
		if !m.first[kind].permits(first[kind], second[kind]) || !m.second[kind].permits(second[kind], first[kind]) {
			return false
		}
	}
	return true
}

// countPieces returns the number of pieces of each kind for each color.
func countPieces(board *chess.Board) [2]pieceCounts {
	var counts [2]pieceCounts
	for _, file := range board.Squares[chess.Hedge : chess.Hedge+chess.BoardSize] {
		for _, contents := range file[chess.Hedge : chess.Hedge+chess.BoardSize] {
			if contents != chess.Empty {
				counts[chess.ExtractColour(contents)][chess.ExtractPiece(contents)]++
			}
		}
	}
	for side := range counts {
		counts[side][minorPiece] = counts[side][chess.Bishop] + counts[side][chess.Knight]
	}
	return counts
}

// HasCriteria returns true if the matcher has a pattern or a description.
func (mm *MaterialMatcher) HasCriteria() bool {
	return len(mm.alternatives) > 0
}

// Match implements GameMatcher interface.
func (mm *MaterialMatcher) Match(game *chess.Game) bool {
	return mm.FindMatch(game) != nil
}

// Name implements GameMatcher interface.
func (mm *MaterialMatcher) Name() string {
	return "MaterialMatcher"
}
