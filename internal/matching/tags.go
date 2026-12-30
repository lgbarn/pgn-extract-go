// Package matching provides game filtering by tags and positions.
package matching

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
)

// TagOperator represents comparison operators for tag matching.
type TagOperator int

const (
	OpNone TagOperator = iota
	OpEqual
	OpNotEqual
	OpLessThan
	OpLessOrEqual
	OpGreaterThan
	OpGreaterOrEqual
	OpContains // substring match
	OpRegex    // regex match
	OpSoundex  // soundex match for names
)

// TagCriterion represents a single tag matching criterion.
type TagCriterion struct {
	TagName    string
	Value      string
	Operator   TagOperator
	Regex      *regexp.Regexp // compiled regex for OpRegex
	Soundex    string         // soundex value for OpSoundex
	LowerValue string         // pre-computed lowercase for OpContains

	// alternatives are the other values for this tag in a criteria file. The game matches
	// if this criterion or one of the alternatives matches.
	alternatives []*TagCriterion
}

// playerTag stands for the White and Black tags. A criteria file uses the name Player.
const playerTag = "_Player"

// TagMatcher provides tag-based game filtering.
type TagMatcher struct {
	criteria       []*TagCriterion
	fileValues     map[string]*TagCriterion // first value for each tag in a criteria file
	useSoundex     bool
	substringMatch bool
	matchAll       bool // true = AND all criteria, false = OR
}

// NewTagMatcher creates a new tag matcher.
func NewTagMatcher() *TagMatcher {
	return &TagMatcher{
		fileValues: make(map[string]*TagCriterion),
		matchAll:   true, // default: all criteria must match
	}
}

// SetMatchAll sets whether all criteria must match (AND) or any (OR).
func (tm *TagMatcher) SetMatchAll(all bool) {
	tm.matchAll = all
}

// SetUseSoundex enables soundex matching for player names.
func (tm *TagMatcher) SetUseSoundex(use bool) {
	tm.useSoundex = use
}

// SetSubstringMatch makes equality criteria match any part of the tag value.
func (tm *TagMatcher) SetSubstringMatch(use bool) {
	tm.substringMatch = use
}

// AddCriterion adds a tag matching criterion.
func (tm *TagMatcher) AddCriterion(tagName, value string, op TagOperator) error {
	c, err := newCriterion(tagName, value, op)
	if err != nil {
		return err
	}
	tm.criteria = append(tm.criteria, c)
	return nil
}

// newCriterion creates a criterion and prepares its value for the operator.
func newCriterion(tagName, value string, op TagOperator) (*TagCriterion, error) {
	c := &TagCriterion{
		TagName:  tagName,
		Value:    value,
		Operator: op,
	}

	// Compile regex if needed
	if op == OpRegex {
		re, err := regexp.Compile(value)
		if err != nil {
			return nil, err
		}
		c.Regex = re
	}

	// Calculate soundex if needed
	if op == OpSoundex {
		c.Soundex = Soundex(value)
	}

	// Pre-compute lowercase for contains matching. OpEqual also uses it when
	// SetSubstringMatch is on.
	if op == OpContains || op == OpEqual {
		c.LowerValue = strings.ToLower(value)
	}

	return c, nil
}

// AddSimpleCriterion adds a simple equality criterion.
func (tm *TagMatcher) AddSimpleCriterion(tagName, value string) {
	tm.AddCriterion(tagName, value, OpEqual)
}

// AddPlayerCriterion adds a criterion that matches either White or Black.
func (tm *TagMatcher) AddPlayerCriterion(playerName string) {
	// This is handled specially in MatchGame
	op := OpContains
	if tm.useSoundex {
		op = OpSoundex
	}
	tm.AddCriterion(playerTag, playerName, op)
}

// ParseCriterion adds a line of a criteria file, such as `Date >= "1970"`. Several values
// (= or ~) for one tag are alternatives, and one of them must match. All other lines must match.
func (tm *TagMatcher) ParseCriterion(line string) error {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return nil // empty or comment
	}

	// Find tag name
	tagEnd := strings.IndexFunc(line, func(r rune) bool {
		return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	if tagEnd <= 0 || !strings.ContainsRune(" \t<>=!~\"", rune(line[tagEnd])) {
		return fmt.Errorf("want a tag name and a value, got %q", line)
	}

	tagName := line[:tagEnd]
	rest := strings.TrimSpace(line[tagEnd:])

	// Parse operator
	op := OpEqual
	valueStart := 0

	if strings.HasPrefix(rest, "<=") {
		op = OpLessOrEqual
		valueStart = 2
	} else if strings.HasPrefix(rest, ">=") {
		op = OpGreaterOrEqual
		valueStart = 2
	} else if strings.HasPrefix(rest, "<>") || strings.HasPrefix(rest, "!=") {
		op = OpNotEqual
		valueStart = 2
	} else if strings.HasPrefix(rest, "<") {
		op = OpLessThan
		valueStart = 1
	} else if strings.HasPrefix(rest, ">") {
		op = OpGreaterThan
		valueStart = 1
	} else if strings.HasPrefix(rest, "=") {
		op = OpEqual
		valueStart = 1
	} else if strings.HasPrefix(rest, "~") {
		op = OpRegex
		valueStart = 1
	}

	value := strings.TrimSpace(rest[valueStart:])
	if value == "" {
		return fmt.Errorf("no value for the tag %s", tagName)
	}

	// Remove quotes if present
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		value = value[1 : len(value)-1]
	} else if strings.Contains(value, `"`) {
		return fmt.Errorf("the value for the tag %s does not start and end with a quote: %s", tagName, strconv.Quote(value))
	}

	if tagName == "Player" {
		tagName = playerTag
	}
	if op != OpEqual && op != OpRegex {
		return tm.AddCriterion(tagName, value, op)
	}
	c, err := newCriterion(tagName, value, op)
	if err != nil {
		return err
	}
	if first := tm.fileValues[tagName]; first != nil {
		first.alternatives = append(first.alternatives, c)
		return nil
	}
	tm.fileValues[tagName] = c
	tm.criteria = append(tm.criteria, c)
	return nil
}

// MatchGame checks if a game matches the criteria.
func (tm *TagMatcher) MatchGame(game *chess.Game) bool {
	if len(tm.criteria) == 0 {
		return true // no criteria = match all
	}

	for _, c := range tm.criteria {
		matches := tm.matchCriterion(game, c) ||
			slices.ContainsFunc(c.alternatives, func(other *TagCriterion) bool { return tm.matchCriterion(game, other) })

		if tm.matchAll && !matches {
			return false // AND: any failure = no match
		}
		if !tm.matchAll && matches {
			return true // OR: any success = match
		}
	}

	return tm.matchAll // AND: all passed, OR: none passed
}

// matchCriterion checks if a game matches a single criterion.
func (tm *TagMatcher) matchCriterion(game *chess.Game, c *TagCriterion) bool {
	// Special case: the player can have either color, and an excluded player has neither color
	if c.TagName == playerTag {
		white := tm.matchValue(game.Tags["White"], c)
		black := tm.matchValue(game.Tags["Black"], c)
		if c.Operator == OpNotEqual {
			return white && black
		}
		return white || black
	}

	tagValue, ok := game.Tags[c.TagName]
	if !ok {
		// Tag doesn't exist
		return c.Operator == OpNotEqual // only != matches missing tags
	}

	return tm.matchValue(tagValue, c)
}

// matchValue compares a tag value against a criterion.
func (tm *TagMatcher) matchValue(tagValue string, c *TagCriterion) bool {
	switch c.Operator {
	case OpNone, OpEqual:
		if tm.substringMatch {
			return strings.Contains(strings.ToLower(tagValue), c.LowerValue)
		}
		return strings.EqualFold(tagValue, c.Value)

	case OpNotEqual:
		return !strings.EqualFold(tagValue, c.Value)

	case OpContains:
		return strings.Contains(strings.ToLower(tagValue), c.LowerValue)

	case OpRegex:
		if c.Regex == nil {
			return false
		}
		return c.Regex.MatchString(tagValue)

	case OpSoundex:
		return Soundex(tagValue) == c.Soundex || soundexPartsMatch(c.Value, tagValue)

	case OpLessThan, OpLessOrEqual, OpGreaterThan, OpGreaterOrEqual:
		return tm.compareValues(tagValue, c.Value, c.Operator)
	}

	return false
}

// compareValues compares values using relational operators.
// Handles dates (YYYY.MM.DD) and numeric values.
func (tm *TagMatcher) compareValues(tagValue, criterionValue string, op TagOperator) bool {
	// Try date comparison first (YYYY.MM.DD format)
	tagDate := parseDate(tagValue)
	criterionDate := parseDate(criterionValue)

	if tagDate > 0 && criterionDate > 0 {
		switch op {
		case OpLessThan:
			return tagDate < criterionDate
		case OpLessOrEqual:
			return tagDate <= criterionDate
		case OpGreaterThan:
			return tagDate > criterionDate
		case OpGreaterOrEqual:
			return tagDate >= criterionDate
		}
	}

	// Try numeric comparison
	tagNum, err1 := strconv.ParseFloat(tagValue, 64)
	criterionNum, err2 := strconv.ParseFloat(criterionValue, 64)

	if err1 == nil && err2 == nil {
		switch op {
		case OpLessThan:
			return tagNum < criterionNum
		case OpLessOrEqual:
			return tagNum <= criterionNum
		case OpGreaterThan:
			return tagNum > criterionNum
		case OpGreaterOrEqual:
			return tagNum >= criterionNum
		}
	}

	// A value such as "?" or "-" is unknown, so it is not less or greater than a number
	isNumber := criterionDate > 0 || err2 == nil
	if isNumber && (tagValue == "" || !unicode.IsDigit(rune(tagValue[0])) || strings.Contains(tagValue, "?")) {
		return false
	}

	// Fall back to string comparison
	cmp := strings.Compare(strings.ToLower(tagValue), strings.ToLower(criterionValue))
	switch op {
	case OpLessThan:
		return cmp < 0
	case OpLessOrEqual:
		return cmp <= 0
	case OpGreaterThan:
		return cmp > 0
	case OpGreaterOrEqual:
		return cmp >= 0
	}

	return false
}

// parseDate parses a date in YYYY.MM.DD format and returns encoded value.
// Returns 0 if parsing fails.
func parseDate(s string) int {
	parts := strings.Split(s, ".")
	if len(parts) == 0 {
		return 0
	}

	year, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil || year < 100 || year > 3000 {
		return 0
	}

	month := 1
	if len(parts) >= 2 {
		if m, err := strconv.Atoi(strings.TrimSpace(parts[1])); err == nil && m >= 1 && m <= 12 {
			month = m
		}
	}

	day := 1
	if len(parts) >= 3 {
		if d, err := strconv.Atoi(strings.TrimSpace(parts[2])); err == nil && d >= 1 && d <= 31 {
			day = d
		}
	}

	return year*10000 + month*100 + day
}

// CriteriaCount returns the number of criteria.
func (tm *TagMatcher) CriteriaCount() int {
	return len(tm.criteria)
}
