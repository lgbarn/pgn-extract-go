package config

// AnnotationConfig holds settings for adding annotations to games.
type AnnotationConfig struct {
	// Position annotations
	AddFENComments   bool   // Add the FEN after each move as a comment
	AddFinalFEN      bool   // Add the FEN of the final position as a comment
	ReplacedComment  string // Replace the comments with this text by the FEN of their position
	FENCommentFormat string // Format of a comment with a FEN: %s is the FEN and %% a percent sign
	AddEvaluation    bool   // Add an evaluation after each move as a comment
	AddFENCastling   bool   // Add missing castling rights to FEN tags

	// Hash annotations
	AddHashComments bool // Add position hash as comments
	AddHashTag      bool // Add hashcode tag to game

	// Ply count annotations
	AddPlyCount      bool // Add a tag with the number of moves of the main line
	AddTotalPlyCount bool // Add a tag with the number of moves, also those in variations

	// Player annotations: the values of the players by name, for the tags of White and Black
	EloRatings map[string]string
	FIDEIDs    map[string]string

	// Match annotations
	AddMatchTag      bool   // Add tag indicating match
	AddMatchLabelTag bool   // Add label to match tag
	MatchCommentText string // Text for position match comments
	AddMatchComments bool   // Add comments at match positions

	// Fix options
	FixResultTags bool // Fix inconsistent result tags
	FixTagStrings bool // Fix malformed tag strings
}

// NewAnnotationConfig creates an AnnotationConfig with default values.
// All boolean fields default to false (Go zero value).
func NewAnnotationConfig() *AnnotationConfig {
	return &AnnotationConfig{}
}
