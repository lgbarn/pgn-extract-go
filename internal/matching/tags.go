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
	OpNone TagOperator = iota // the tag value starts with the text
	OpEqual
	OpNotEqual // the tag value does not start with the text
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
	Soundex    string         // soundex value, if names that sound the same must match
	LowerValue string         // pre-computed lowercase

	// alternatives are the other values for this tag. The game matches if this criterion
	// or one of the alternatives matches.
	alternatives []*TagCriterion

	// players has the criteria for the ratings of White and Black, if the tag is eloTag.
	// One of the players must match all of them.
	players []*TagMatcher
}

// These names stand for values that are not a tag of the game.
const (
	playerTag  = "_Player" // White or Black. A criteria file uses the name Player
	eloTag     = "Elo"     // WhiteElo or BlackElo
	eloDiffTag = "EloDiff" // the difference between WhiteElo and BlackElo
)

// TagMatcher provides tag-based game filtering.
type TagMatcher struct {
	criteria       []*TagCriterion
	fileValues     map[string]*TagCriterion // first value for each tag in a criteria file
	filePlayers    []*TagMatcher            // criteria for White and Black from the Elo lines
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

// SetUseSoundex makes names match that sound the same. It changes the criteria that are
// added after it.
func (tm *TagMatcher) SetUseSoundex(use bool) {
	tm.useSoundex = use
}

// SetSubstringMatch makes criteria match any part of the tag value, not only the start or
// the complete value.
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

// newTextCriterion creates a criterion for an operator other than OpRegex.
func newTextCriterion(tagName, value string, op TagOperator) *TagCriterion {
	c := &TagCriterion{
		TagName:    tagName,
		Value:      value,
		Operator:   op,
		LowerValue: strings.ToLower(value),
	}
	if op == OpSoundex {
		c.Soundex = Soundex(value)
	}
	return c
}

// newCriterion creates a criterion and prepares its value for the operator.
func newCriterion(tagName, value string, op TagOperator) (*TagCriterion, error) {
	c := newTextCriterion(tagName, value, op)

	// Compile regex if needed
	if op == OpRegex {
		re, err := regexp.Compile(value)
		if err != nil {
			return nil, err
		}
		c.Regex = re
	}

	return c, nil
}

// AddSimpleCriterion adds a simple equality criterion.
func (tm *TagMatcher) AddSimpleCriterion(tagName, value string) {
	tm.AddCriterion(tagName, value, OpEqual)
}

// AddNames adds a criterion that matches if any part of the tag value is one of the names,
// or sounds like one of them if SetUseSoundex is on. It ignores empty names.
func (tm *TagMatcher) AddNames(tagName string, names ...string) {
	if tm.useSoundex {
		tm.addValues(tagName, OpSoundex, names)
	} else {
		tm.addValues(tagName, OpContains, names)
	}
}

// AddStarts adds a criterion that matches if the tag value starts with one of the texts.
// It ignores empty texts.
func (tm *TagMatcher) AddStarts(tagName string, texts ...string) {
	tm.addValues(tagName, OpNone, texts)
}

// addValues adds one criterion with a list of values, of which one must match.
func (tm *TagMatcher) addValues(tagName string, op TagOperator, values []string) {
	var alternatives []*TagCriterion
	for _, value := range values {
		if value != "" {
			alternatives = append(alternatives, newTextCriterion(tagName, value, op))
		}
	}
	if len(alternatives) > 0 {
		first := alternatives[0]
		first.alternatives = alternatives[1:]
		tm.criteria = append(tm.criteria, first)
	}
}

// AddPlayerCriterion adds a criterion that matches either White or Black.
func (tm *TagMatcher) AddPlayerCriterion(playerNames ...string) {
	// This is handled specially in MatchGame
	tm.AddNames(playerTag, playerNames...)
}

// IsComment reports whether a line of a criteria file is a comment.
func IsComment(line string) bool {
	return strings.HasPrefix(line, "#") || strings.HasPrefix(line, "%")
}

// ParseCriterion adds a line of a criteria file, such as `Date >= "1970"`. Several values
// (without an operator, or with = or ~) for one tag are alternatives, and one of them must
// match. All other lines must match.
func (tm *TagMatcher) ParseCriterion(line string) error {
	line = strings.TrimSpace(line)
	if line == "" || IsComment(line) {
		return nil
	}

	tagName, rest := cutTagName(line)
	if tagName == "" || rest == "" || !strings.ContainsRune(" \t<>=!~\"", rune(rest[0])) {
		return fmt.Errorf("want a tag name and a value, got %q", line)
	}
	rest = strings.TrimSpace(rest)

	// Parse operator
	op := OpNone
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
	} else if strings.HasPrefix(rest, "=~") {
		op = OpRegex
		valueStart = 2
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

	switch tagName {
	case "Player":
		tagName = playerTag
	case eloTag:
		return tm.addFileRating(value, op)
	case eloDiffTag:
		if _, err := strconv.Atoi(value); err != nil || op == OpNone || op == OpRegex {
			return fmt.Errorf("%s needs a number with an operator, such as %s >= \"100\"", eloDiffTag, eloDiffTag)
		}
	}
	return tm.addFileCriterion(tagName, value, op)
}

// cutTagName splits a line after the tag name at its start.
func cutTagName(line string) (name, rest string) {
	end := strings.IndexFunc(line, func(r rune) bool { return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if end < 0 {
		return line, ""
	}
	return line[:end], line[end:]
}

// addFileRating adds a line for the name Elo. All these lines must match the same player.
func (tm *TagMatcher) addFileRating(value string, op TagOperator) error {
	if tm.filePlayers == nil {
		tm.filePlayers = []*TagMatcher{NewTagMatcher(), NewTagMatcher()}
		tm.criteria = append(tm.criteria, &TagCriterion{TagName: eloTag, players: tm.filePlayers})
	}
	for i, tagName := range []string{"WhiteElo", "BlackElo"} {
		tm.filePlayers[i].SetSubstringMatch(tm.substringMatch)
		if err := tm.filePlayers[i].addFileCriterion(tagName, value, op); err != nil {
			return err
		}
	}
	return nil
}

// addFileCriterion adds the criterion of a line. It adds a value to the criterion for the
// earlier values of the same tag.
func (tm *TagMatcher) addFileCriterion(tagName, value string, op TagOperator) error {
	c, err := newCriterion(tagName, value, op)
	if err != nil {
		return err
	}
	if tm.useSoundex && (op == OpNone || op == OpNotEqual) && hasName(tagName) {
		c.Soundex = Soundex(value)
	}
	if op != OpNone && op != OpEqual && op != OpRegex {
		tm.criteria = append(tm.criteria, c)
		return nil
	}
	if first := tm.fileValues[tagName]; first != nil {
		first.alternatives = append(first.alternatives, c)
		return nil
	}
	tm.fileValues[tagName] = c
	tm.criteria = append(tm.criteria, c)
	return nil
}

// hasName reports whether the value of the tag is a name that SetUseSoundex compares by sound.
func hasName(tagName string) bool {
	switch tagName {
	case playerTag, "White", "Black", "Annotator", "Event", "Site":
		return true
	}
	return false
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
	// Special case: one of the players must match all criteria for a rating
	if c.players != nil {
		return slices.ContainsFunc(c.players, func(player *TagMatcher) bool { return player.MatchGame(game) })
	}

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
	switch c.TagName {
	case eloDiffTag:
		tagValue, ok = eloDifference(game)
	case "TimeControl":
		if _, err := strconv.Atoi(c.Value); err == nil && c.Operator != OpNone && c.Operator != OpRegex {
			tagValue = firstPeriod(tagValue)
		}
	}
	if !ok {
		// Tag doesn't exist
		return c.Operator == OpNotEqual // only != matches missing tags
	}

	return tm.matchValue(tagValue, c)
}

// eloDifference returns the difference between the ratings of the players. The result is
// false if one of the ratings is unknown. Some programs write 0 for an unknown rating.
func eloDifference(game *chess.Game) (string, bool) {
	white, whiteErr := strconv.Atoi(game.Tags["WhiteElo"])
	black, blackErr := strconv.Atoi(game.Tags["BlackElo"])
	if whiteErr != nil || blackErr != nil || white == 0 || black == 0 {
		return "", false
	}
	return strconv.Itoa(max(white-black, black-white)), true
}

// firstPeriod returns the seconds of the first period in the value of a TimeControl tag:
// 9000 for "40/9000:20/3600", 300 for "300+5", 180 for "*180" (a sandclock), and the
// complete value for "?" and "-".
func firstPeriod(timeControl string) string {
	period, _, _ := strings.Cut(timeControl, ":")
	period, _, _ = strings.Cut(period, "+")
	if _, seconds, found := strings.Cut(period, "/"); found {
		period = seconds
	}
	return strings.TrimPrefix(period, "*")
}

// matchValue compares a tag value against a criterion.
func (tm *TagMatcher) matchValue(tagValue string, c *TagCriterion) bool {
	switch c.Operator {
	case OpNone, OpSoundex:
		return tm.matchText(tagValue, c)

	case OpEqual:
		if tm.substringMatch {
			return strings.Contains(strings.ToLower(tagValue), c.LowerValue)
		}
		return strings.EqualFold(tagValue, c.Value)

	case OpNotEqual:
		// Round 10 starts with 1, but it is not round 1
		tagNumber, tagErr := strconv.Atoi(tagValue)
		number, err := strconv.Atoi(c.Value)
		if tagErr == nil && err == nil {
			return tagNumber != number
		}
		return !tm.matchText(tagValue, c)

	case OpContains:
		return strings.Contains(strings.ToLower(tagValue), c.LowerValue)

	case OpRegex:
		if c.Regex == nil {
			return false
		}
		return c.Regex.MatchString(tagValue)

	case OpLessThan, OpLessOrEqual, OpGreaterThan, OpGreaterOrEqual:
		return tm.compareValues(tagValue, c.Value, c.Operator)
	}

	return false
}

// matchText reports whether a tag value sounds like the text, contains it (with
// SetSubstringMatch) or starts with it. An empty text only matches an empty value.
func (tm *TagMatcher) matchText(tagValue string, c *TagCriterion) bool {
	switch {
	case c.Soundex != "":
		return Soundex(tagValue) == c.Soundex || soundexPartsMatch(c.Value, tagValue)
	case c.Value == "":
		return tagValue == ""
	case tm.substringMatch:
		return strings.Contains(strings.ToLower(tagValue), c.LowerValue)
	}
	return strings.HasPrefix(strings.ToLower(tagValue), c.LowerValue)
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
