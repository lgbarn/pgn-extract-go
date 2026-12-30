package matching

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
)

// GameFilter combines tag and position matching.
type GameFilter struct {
	TagMatcher      *TagMatcher
	PositionMatcher *PositionMatcher
	RequireBoth     bool // true = both tag AND position must match
}

// NewGameFilter creates a new game filter.
func NewGameFilter() *GameFilter {
	return &GameFilter{
		TagMatcher:      NewTagMatcher(),
		PositionMatcher: NewPositionMatcher(),
		RequireBoth:     false, // default: either matches
	}
}

// LoadTagFile loads tag criteria from a file.
// File format: one criterion per line
// TagName "value"
// TagName < "value"
// TagName >= "value"
// etc.
func (gf *GameFilter) LoadTagFile(filename string) error {
	file, err := os.Open(filename) //nolint:gosec // G304: CLI tool opens user-specified files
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

		var err error
		switch name, value, _ := strings.Cut(line, " "); name {
		case "FEN", "FENPattern":
			err = gf.addPosition(strings.Trim(strings.TrimSpace(value), "\""), name == "FENPattern")
		case "FENPatternI":
			err = errors.New("FENPatternI is not supported: add a second FENPattern line for the other color")
		default:
			err = gf.TagMatcher.ParseCriterion(line)
		}
		if err != nil {
			return fmt.Errorf("line %d: %w", lineNum, err)
		}
	}

	return scanner.Err()
}

// addPosition adds the position of a FEN or FENPattern line. A FEN is also a pattern if
// its piece placement has wildcards. A pattern uses only the piece placement.
func (gf *GameFilter) addPosition(fen string, isPattern bool) error {
	placement, _, _ := strings.Cut(fen, " ")
	if !isPattern && !strings.ContainsAny(placement, "?!*Aa_") {
		return gf.PositionMatcher.AddFEN(fen, "")
	}
	if err := validatePattern(placement); err != nil {
		return err
	}
	gf.PositionMatcher.AddPattern(placement, "", false)
	return nil
}

// AddTagCriterion adds a tag criterion directly.
func (gf *GameFilter) AddTagCriterion(tagName, value string, op TagOperator) {
	gf.TagMatcher.AddCriterion(tagName, value, op)
}

// AddPlayerFilter adds a filter for player names. White or Black must match one of them.
func (gf *GameFilter) AddPlayerFilter(names ...string) {
	gf.TagMatcher.AddPlayerCriterion(names...)
}

// AddWhiteFilter adds a filter for White players, of which one must match.
func (gf *GameFilter) AddWhiteFilter(names ...string) {
	gf.TagMatcher.AddNames("White", names...)
}

// AddBlackFilter adds a filter for Black players, of which one must match.
func (gf *GameFilter) AddBlackFilter(names ...string) {
	gf.TagMatcher.AddNames("Black", names...)
}

// AddAnnotatorFilter adds a filter for annotators, of which one must match.
func (gf *GameFilter) AddAnnotatorFilter(names ...string) {
	gf.TagMatcher.AddNames("Annotator", names...)
}

// AddECOFilter adds a filter for the start of the ECO code. One of the texts must match.
func (gf *GameFilter) AddECOFilter(starts ...string) {
	gf.TagMatcher.AddStarts("ECO", starts...)
}

// AddResultFilter adds a filter for the start of the result. One of the texts must match.
func (gf *GameFilter) AddResultFilter(starts ...string) {
	gf.TagMatcher.AddStarts("Result", starts...)
}

// AddHashCodeFilter adds a filter for the start of the hash code. One of the texts must match.
func (gf *GameFilter) AddHashCodeFilter(starts ...string) {
	gf.TagMatcher.AddStarts("HashCode", starts...)
}

// AddDateFilters adds dates as the C version of pgn-extract writes them: b1962 for the
// dates before 1962, a1962.03.15 for the dates after a day, and 1962.03 for a month. All
// limits must match, and one of the other dates.
func (gf *GameFilter) AddDateFilters(dates ...string) error {
	var starts []string
	for _, value := range dates {
		date, op := value, OpNone
		if rest, found := strings.CutPrefix(value, "b"); found {
			date, op = rest, OpLessThan
		} else if rest, found := strings.CutPrefix(value, "a"); found {
			date, op = rest, OpGreaterThan
		}
		if value == "" {
			continue
		}
		if parseDate(date) == 0 {
			return fmt.Errorf("%q is not a date such as 1962.03.15, b1962 or a1962", value)
		}
		if op == OpNone {
			starts = append(starts, date)
		} else if err := gf.TagMatcher.AddCriterion("Date", date, op); err != nil {
			return err
		}
	}
	gf.TagMatcher.AddStarts("Date", starts...)
	return nil
}

// AddDateFilter adds a date filter with operator.
func (gf *GameFilter) AddDateFilter(date string, op TagOperator) {
	gf.TagMatcher.AddCriterion("Date", date, op)
}

// AddFENFilter adds an exact FEN position filter.
func (gf *GameFilter) AddFENFilter(fen string) error {
	return gf.PositionMatcher.AddFEN(fen, "")
}

// AddPatternFilter adds a FEN pattern filter.
func (gf *GameFilter) AddPatternFilter(pattern string, includeInvert bool) {
	gf.PositionMatcher.AddPattern(pattern, "", includeInvert)
}

// MatchGame checks if a game matches the filter criteria.
func (gf *GameFilter) MatchGame(game *chess.Game) bool {
	hasTagCriteria := gf.TagMatcher.CriteriaCount() > 0
	hasPositionCriteria := gf.PositionMatcher.PatternCount() > 0

	if !hasTagCriteria && !hasPositionCriteria {
		return true // no criteria = match all
	}

	tagMatches := !hasTagCriteria || gf.TagMatcher.MatchGame(game)
	positionMatches := !hasPositionCriteria || gf.PositionMatcher.MatchGame(game) != nil

	// Both criteria types must match when present (AND logic)
	return tagMatches && positionMatches
}

// HasCriteria returns true if any filter criteria are set.
func (gf *GameFilter) HasCriteria() bool {
	return gf.TagMatcher.CriteriaCount() > 0 || gf.PositionMatcher.PatternCount() > 0
}

// SetUseSoundex makes names match that sound the same, in the criteria that are added after it.
func (gf *GameFilter) SetUseSoundex(use bool) {
	gf.TagMatcher.SetUseSoundex(use)
}

// SetSubstringMatch enables substring matching for tag values.
func (gf *GameFilter) SetSubstringMatch(use bool) {
	gf.TagMatcher.SetSubstringMatch(use)
}

// Match implements GameMatcher interface.
func (gf *GameFilter) Match(game *chess.Game) bool {
	return gf.MatchGame(game)
}

// Name implements GameMatcher interface.
func (gf *GameFilter) Name() string {
	return "GameFilter"
}
