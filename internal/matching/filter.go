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
		if line == "" || strings.HasPrefix(line, "#") {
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

// AddPlayerFilter adds a filter for player name (matches White or Black).
func (gf *GameFilter) AddPlayerFilter(name string) {
	gf.TagMatcher.AddPlayerCriterion(name)
}

// AddWhiteFilter adds a filter for White player.
func (gf *GameFilter) AddWhiteFilter(name string) {
	gf.TagMatcher.AddCriterion("White", name, OpContains)
}

// AddBlackFilter adds a filter for Black player.
func (gf *GameFilter) AddBlackFilter(name string) {
	gf.TagMatcher.AddCriterion("Black", name, OpContains)
}

// AddECOFilter adds a filter for ECO code prefix.
func (gf *GameFilter) AddECOFilter(eco string) {
	gf.TagMatcher.AddCriterion("ECO", eco, OpContains)
}

// AddResultFilter adds a filter for game result.
func (gf *GameFilter) AddResultFilter(result string) {
	gf.TagMatcher.AddCriterion("Result", result, OpEqual)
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

// SetUseSoundex enables soundex matching for player names.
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
