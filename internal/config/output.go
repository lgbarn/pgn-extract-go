package config

import "strings"

// OutputConfig holds settings related to output formatting.
type OutputConfig struct {
	// Format specifies the output notation format (SAN, LALG, etc.)
	Format OutputFormat

	// PieceLetters replaces the English piece letters in the text of a move, if it is not nil
	PieceLetters *strings.Replacer

	// MaxLineLength is the maximum line length for PGN output
	MaxLineLength uint

	// JSONFormat enables JSON output instead of PGN
	JSONFormat bool

	// KeepMoveNumbers controls whether move numbers are included
	KeepMoveNumbers bool

	// KeepResults controls whether game results are included
	KeepResults bool

	// KeepChecks controls whether check symbols (+, #) are included
	KeepChecks bool

	// KeepNAGs controls whether Numeric Annotation Glyphs are kept
	KeepNAGs bool

	// KeepComments controls whether comments are kept in output
	KeepComments bool

	// KeepVariations controls whether variations (RAV) are kept
	KeepVariations bool

	// StripClockAnnotations removes clock/time annotations from comments
	StripClockAnnotations bool

	// TagFormat specifies which tags to output (AllTags, SevenTagRoster, NoTags)
	TagFormat TagOutputForm

	// TagRoster lists the tags to write first, in this order. Without a list, the seven
	// tag roster is first.
	TagRoster []string

	// OnlyTagRoster leaves out the tags that are not in TagRoster
	OnlyTagRoster bool

	// RemovedTags lists tags to leave out
	RemovedTags []string

	// SeparateCommentLines puts each comment on its own line
	SeparateCommentLines bool

	// OutputEvaluation includes engine evaluation annotations
	OutputEvaluation bool

	// ECOMaxHandles is the maximum number of open file handles for ECO splitting
	ECOMaxHandles int
}

// NewOutputConfig creates an OutputConfig with default values.
func NewOutputConfig() *OutputConfig {
	return &OutputConfig{
		Format:          SAN,
		MaxLineLength:   80,
		KeepMoveNumbers: true,
		KeepResults:     true,
		KeepChecks:      true,
		KeepNAGs:        true,
		KeepComments:    true,
		KeepVariations:  true,
		TagFormat:       AllTags,
		ECOMaxHandles:   128,
	}
}
