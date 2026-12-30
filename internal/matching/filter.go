package matching

import (
	"bufio"
	"fmt"
	"io"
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

// LoadTags adds the tag criteria and positions of a file.
// File format: one criterion per line
// TagName "value"
// TagName < "value"
// TagName >= "value"
// FENPattern "pattern" label
// etc.
func (gf *GameFilter) LoadTags(r io.Reader) error {
	scanner := bufio.NewScanner(r)
	for lineNum := 1; scanner.Scan(); lineNum++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || IsComment(line) {
			continue
		}

		var err error
		switch name, rest := cutTagName(line); name {
		case "FEN", "FENPattern", "FENPatternI":
			err = gf.addPosition(name, strings.TrimSpace(rest))
		default:
			err = gf.TagMatcher.ParseCriterion(line)
		}
		if err != nil {
			return fmt.Errorf("line %d: %w", lineNum, err)
		}
	}

	return scanner.Err()
}

// addPosition adds the position of a FEN, FENPattern or FENPatternI line. The text after the
// quotes is the label of the position.
func (gf *GameFilter) addPosition(name, value string) error {
	label := ""
	if quoted, found := strings.CutPrefix(value, `"`); found {
		if value, label, found = strings.Cut(quoted, `"`); !found {
			return fmt.Errorf("the value for %s does not end with a quote", name)
		}
	}
	return gf.PositionMatcher.AddPattern(value, strings.TrimSpace(label), name == "FENPatternI")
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

// AddTimeControlFilter adds alternatives for the start of the TimeControl tag.
func (gf *GameFilter) AddTimeControlFilter(starts ...string) {
	gf.TagMatcher.AddStarts("TimeControl", starts...)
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

// AddFENFilter adds a filter for a position. Only the piece placement of the FEN counts.
func (gf *GameFilter) AddFENFilter(fen string) error {
	return gf.PositionMatcher.AddFEN(fen, "")
}

// AddPatternFilter adds a FEN pattern filter.
func (gf *GameFilter) AddPatternFilter(pattern string, includeInvert bool) error {
	return gf.PositionMatcher.AddPattern(pattern, "", includeInvert)
}

// MatchGame checks if a game matches the filter criteria.
func (gf *GameFilter) MatchGame(game *chess.Game) bool {
	_, matched := gf.FindMatches(game)
	return matched
}

// FindMatches reports whether a game matches the tag criteria and has one of the positions.
// It returns the positions that match.
func (gf *GameFilter) FindMatches(game *chess.Game) (positions []Match, matched bool) {
	if gf.TagMatcher.CriteriaCount() > 0 && !gf.TagMatcher.MatchGame(game) {
		return nil, false
	}
	if gf.PositionMatcher.PatternCount() == 0 {
		return nil, true
	}
	positions = gf.PositionMatcher.FindMatches(game)
	return positions, len(positions) > 0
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
