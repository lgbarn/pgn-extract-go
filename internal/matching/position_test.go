package matching

import (
	"os"
	"testing"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
	"github.com/lgbarn/pgn-extract-go/internal/testutil"
)

// gameFrom returns a game without moves that starts with the pieces of a FEN.
func gameFrom(placement string) *chess.Game {
	return &chess.Game{Tags: map[string]string{"FEN": placement + " w - - 0 1"}}
}

// The position has the squares on rank 4, and the pattern of this rank must match them.
func TestPatternOfARank(t *testing.T) {
	tests := []struct {
		name    string
		squares string // in the notation of a FEN
		pattern string
		want    bool
	}{
		// Letters
		{"same pieces", "RNBQKBNR", "RNBQKBNR", true},
		{"empty square and not a rook", "RNBQKBNR", "RNBQKBN_", false},
		{"all white letters", "KQRBNP2", "KQRBNP__", true},
		{"all black letters", "kqrbnp2", "kqrbnp__", true},
		{"white letters for black pieces", "kqrbnp2", "KQRBNP__", false},
		{"black letters for white pieces", "KQRBNP2", "kqrbnp__", false},
		{"another piece", "R7", "N_______", false},
		{"piece of the other color", "p7", "P_______", false},

		// ? is any square
		{"any square with a piece", "RNBQKBNR", "?NBQKBNR", true},
		{"any square without a piece", "8", "????????", true},

		// ! is any piece
		{"any piece", "RNBQKBNR", "!NBQKBNR", true},
		{"any piece on an empty square", "8", "!_______", false},
		{"any piece on all squares", "RNBQkbnr", "!!!!!!!!", true},
		{"any piece on the last square", "RNBQKBN1", "*!", false},

		// A is any white piece, a is any black piece
		{"white piece", "RNBQKBNR", "ANBQKBNR", true},
		{"white piece for a black one", "rnbqkbnr", "Anbqkbnr", false},
		{"white piece on an empty square", "8", "A_______", false},
		{"white piece on the last square", "RNBQKBNr", "*A", false},
		{"black piece", "rnbqkbnr", "anbqkbnr", true},
		{"black piece for a white one", "RNBQKBNR", "aNBQKBNR", false},
		{"black piece on an empty square", "8", "a_______", false},
		{"black piece on the last square", "rnbqkbnR", "*a", false},

		// _ is an empty square, and a number is several empty squares
		{"empty squares", "8", "________", true},
		{"empty square with a piece", "RNBQKBNR", "_NBQKBNR", false},
		{"empty squares with a piece", "R7", "________", false},
		{"number", "8", "8", true},
		{"number and empty squares", "8", "4____", true},
		{"number with a piece", "R7", "8", false},
		{"several numbers", "8", "11111111", true},
		{"number before pieces", "4KBNR", "4KBNR", true},
		{"number after pieces", "RNBQ4", "RNBQ4", true},
		{"number with one piece", "R1BQKBNR", "2BQKBNR", false},
		{"number is larger than the empty part", "3QKBNR", "*8", false},

		// * is any number of squares
		{"star only", "RNBQKBNR", "*", true},
		{"star on an empty rank", "8", "*", true},
		{"star for no square at the end", "RNBQKBNR", "RNBQKBNR*", true},
		{"star for no square", "RNBQKBNR", "R*NBQKBNR", true},
		{"star at the start", "RNBQKBNR", "*KBNR", true},
		{"star in the middle", "RNBQKBNR", "R*R", true},
		{"star at the end", "RNBQKBNR", "RNB*", true},
		{"two stars", "RNBQKBNR", "*Q*", true},
		{"piece after a star occurs more than once", "RNBQKBNR", "*N*R", true},
		{"two stars together", "RNBQKBNR", "R**R", true},
		{"piece after a star is not the last one", "RNBQKBNR", "R*Q", false},
		{"piece after a star is missing", "RNB1KBNR", "*Q*", false},
		{"square and star", "RNBQKBNR", "?N*NR", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pm := NewPositionMatcher()
			if err := pm.AddPattern("*/*/*/*/"+tt.pattern+"/*/*/*", "", false); err != nil {
				t.Fatal(err)
			}
			if got := pm.MatchGame(gameFrom("4k3/8/8/8/"+tt.squares+"/8/8/4K3")) != nil; got != tt.want {
				t.Errorf("pattern %q for %q = %v, want %v", tt.pattern, tt.squares, got, tt.want)
			}
		})
	}
}

func TestPatternErrors(t *testing.T) {
	tests := []struct{ name, pattern, want string }{
		{"no text", "", `pattern "" has 1 ranks instead of 8`},
		{"9 ranks", "*/*/*/*/*/*/*/*/*", `pattern "*/*/*/*/*/*/*/*/*" has 9 ranks instead of 8`},
		{"rank without squares", "*/*/*/*/*/*/*/", `rank "" of pattern "*/*/*/*/*/*/*/" does not have 8 squares`},
		{"short rank", "RNBQ/*/*/*/*/*/*/*", `rank "RNBQ" of pattern "RNBQ/*/*/*/*/*/*/*" does not have 8 squares`},
		{"long rank", "RNBQKBNR?/*/*/*/*/*/*/*", `rank "RNBQKBNR?" of pattern "RNBQKBNR?/*/*/*/*/*/*/*" does not have 8 squares`},
		{"long rank with a star", "8*1/*/*/*/*/*/*/*", `rank "8*1" of pattern "8*1/*/*/*/*/*/*/*" does not have 8 squares`},
		{"unknown letter", "*é/*/*/*/*/*/*/*", `rank "*é" of pattern "*é/*/*/*/*/*/*/*" has an unknown character 'é'`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pm := NewPositionMatcher()

			err := pm.AddPattern(tt.pattern, "", true)

			if err == nil || err.Error() != tt.want || pm.PatternCount() != 0 {
				t.Errorf("error %v and %d patterns, want error %q and no pattern", err, pm.PatternCount(), tt.want)
			}
		})
	}
}

// --- invertPattern tests ---

func TestInvertPattern(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "simple rank swap",
			input: "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR",
			want:  "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR",
		},
		{
			name:  "single rank uppercase to lowercase",
			input: "RNBQKBNR",
			want:  "rnbqkbnr",
		},
		{
			name:  "single rank lowercase to uppercase",
			input: "rnbqkbnr",
			want:  "RNBQKBNR",
		},
		{
			name:  "mixed with wildcards preserved",
			input: "?*!_/PPPPPPPP",
			want:  "pppppppp/?*!_",
		},
		{
			name:  "digits and special chars unchanged",
			input: "4K3/8",
			want:  "8/4k3",
		},
		{
			name:  "two ranks reversed",
			input: "KBNR/kbnr",
			want:  "KBNR/kbnr",
		},
		{
			name:  "three ranks reversed",
			input: "AAA/BBB/ccc",
			want:  "CCC/bbb/aaa",
		},
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := invertPattern(tt.input)
			if got != tt.want {
				t.Errorf("invertPattern(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// --- PositionMatcher tests ---

func TestNewPositionMatcher(t *testing.T) {
	pm := NewPositionMatcher()
	if pm == nil {
		t.Fatal("NewPositionMatcher returned nil")
	}
	if pm.PatternCount() != 0 {
		t.Errorf("PatternCount() = %d, want 0", pm.PatternCount())
	}
}

func TestPositionMatcher_AddFEN(t *testing.T) {
	pm := NewPositionMatcher()
	err := pm.AddFEN(engine.InitialFEN, "initial")
	if err != nil {
		t.Fatalf("AddFEN failed: %v", err)
	}
	if pm.PatternCount() != 1 {
		t.Errorf("PatternCount() = %d, want 1", pm.PatternCount())
	}
}

func TestPositionMatcher_AddFEN_Invalid(t *testing.T) {
	pm := NewPositionMatcher()
	err := pm.AddFEN("invalid fen string", "bad")
	if err == nil {
		t.Error("expected error for invalid FEN")
	}
	if pm.PatternCount() != 0 {
		t.Errorf("PatternCount() = %d, want 0 after invalid FEN", pm.PatternCount())
	}
}

func TestPositionMatcher_AddPattern(t *testing.T) {
	pm := NewPositionMatcher()
	pm.AddPattern("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR", "initial", false)
	if pm.PatternCount() != 1 {
		t.Errorf("PatternCount() = %d, want 1", pm.PatternCount())
	}
}

func TestPositionMatcher_AddPattern_WithInvert(t *testing.T) {
	pm := NewPositionMatcher()
	pm.AddPattern("PPPPPPPP/*/*/*/*/*/*/*", "white pawns on rank 8", true)
	// Should add the original + the inverted pattern
	if pm.PatternCount() != 2 {
		t.Errorf("PatternCount() = %d, want 2 (original + inverted)", pm.PatternCount())
	}
}

func TestPositionMatcher_MatchGame_FEN(t *testing.T) {
	game := testutil.MustParseGame(t, `
[Event "Test"]
[Site "Test"]
[Date "2024.01.01"]
[Round "1"]
[White "A"]
[Black "B"]
[Result "*"]

1. e4 e5 2. Nf3 Nc6 3. Bb5 *
`)

	pm := NewPositionMatcher()
	err := pm.AddFEN("r1bqkbnr/pppp1ppp/2n5/1B2p3/4P3/5N2/PPPP1PPP/RNBQK2R b KQkq - 3 3", "Ruy Lopez")
	if err != nil {
		t.Fatal(err)
	}

	match := pm.MatchGame(game)
	if match == nil {
		t.Fatal("expected FEN match for Ruy Lopez")
	}
	if match.Label != "Ruy Lopez" {
		t.Errorf("label = %q, want %q", match.Label, "Ruy Lopez")
	}
}

func TestPositionMatcher_MatchGame_NoMatch(t *testing.T) {
	game := testutil.MustParseGame(t, `
[Event "Test"]
[Site "Test"]
[Date "2024.01.01"]
[Round "1"]
[White "A"]
[Black "B"]
[Result "*"]

1. d4 d5 *
`)

	pm := NewPositionMatcher()
	// Sicilian Defense FEN - won't appear in a Queen's Pawn game
	err := pm.AddFEN("rnbqkbnr/pp1ppppp/8/2p5/4P3/8/PPPP1PPP/RNBQKBNR w KQkq c6 0 2", "Sicilian")
	if err != nil {
		t.Fatal(err)
	}

	match := pm.MatchGame(game)
	if match != nil {
		t.Error("expected no match")
	}
}

func TestPositionMatcher_MatchGame_EmptyPatterns(t *testing.T) {
	game := testutil.MustParseGame(t, `
[Event "Test"]
[Site "Test"]
[Date "2024.01.01"]
[Round "1"]
[White "A"]
[Black "B"]
[Result "*"]

1. e4 *
`)

	pm := NewPositionMatcher()
	match := pm.MatchGame(game)
	if match != nil {
		t.Error("expected nil match with no patterns")
	}
}

func TestPositionMatcher_MatchGame_PatternWithWildcards(t *testing.T) {
	game := testutil.MustParseGame(t, `
[Event "Test"]
[Site "Test"]
[Date "2024.01.01"]
[Round "1"]
[White "A"]
[Black "B"]
[Result "*"]

1. e4 *
`)

	pm := NewPositionMatcher()
	// Pattern that matches initial position: rank 8 = rnbqkbnr, rank 1 = RNBQKBNR
	// Using wildcards for middle ranks
	pm.AddPattern("rnbqkbnr/pppppppp/*/*/*/*/*/RNBQKBNR", "initial-like", false)

	match := pm.MatchGame(game)
	if match == nil {
		t.Fatal("expected wildcard pattern match")
	}
	if match.Label != "initial-like" {
		t.Errorf("label = %q, want %q", match.Label, "initial-like")
	}
}

func TestPositionMatcher_GetStartingBoard_WithFENTag(t *testing.T) {
	game := &chess.Game{
		Tags: map[string]string{
			"FEN": "4k3/8/8/8/8/8/8/4K3 w - - 0 1",
		},
	}

	pm := NewPositionMatcher()
	// Pattern matching king-only position
	pm.AddPattern("____k___/8/8/8/8/8/8/____K___", "kings only", false)

	match := pm.MatchGame(game)
	if match == nil {
		t.Fatal("expected match with FEN tag starting position")
	}
}

func TestPositionMatcher_GetStartingBoard_InvalidFENTag(t *testing.T) {
	game := &chess.Game{
		Tags: map[string]string{
			"FEN": "invalid",
		},
	}

	pm := NewPositionMatcher()
	// Should fall back to initial position
	pm.AddPattern("rnbqkbnr/pppppppp/*/*/*/*/*/RNBQKBNR", "initial", false)

	match := pm.MatchGame(game)
	if match == nil {
		t.Error("expected match using fallback initial position")
	}
}

func TestPositionMatcher_MatchPattern_Wildcards(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		want    bool
	}{
		{
			name:    "exact initial position pattern",
			pattern: "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR",
			want:    true,
		},
		{
			name:    "wildcards for empty ranks",
			pattern: "rnbqkbnr/pppppppp/????????/????????/????????/????????/PPPPPPPP/RNBQKBNR",
			want:    true,
		},
		{
			name:    "star for middle ranks",
			pattern: "rnbqkbnr/pppppppp/*/*/*/*/PPPPPPPP/RNBQKBNR",
			want:    true,
		},
		{
			name:    "wrong piece on rank 8",
			pattern: "Rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR",
			want:    false,
		},
		{
			name:    "A wildcard for white piece",
			pattern: "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/ANBQKBNR",
			want:    true,
		},
		{
			name:    "a wildcard for black piece",
			pattern: "anbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR",
			want:    true,
		},
		{
			name:    "! on occupied square",
			pattern: "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/!NBQKBNR",
			want:    true,
		},
		{
			name:    "! fails on empty",
			pattern: "rnbqkbnr/pppppppp/!7/8/8/8/PPPPPPPP/RNBQKBNR",
			want:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pm := NewPositionMatcher()
			if err := pm.AddPattern(tt.pattern, "", false); err != nil {
				t.Fatal(err)
			}
			if got := pm.MatchGame(chess.NewGame()) != nil; got != tt.want {
				t.Errorf("pattern %q for the start position = %v, want %v", tt.pattern, got, tt.want)
			}
		})
	}
}

func TestPositionMatcher_AddPattern_InvertMatchesFlipped(t *testing.T) {
	// Create a pattern for white pawns on rank 2 and verify the inverted
	// version matches black pawns on rank 7 (which becomes rank 2 after inversion)
	pm := NewPositionMatcher()

	// This pattern: rank8=specific, rest wildcard
	// After inversion: case swap + rank reversal
	pm.AddPattern("????k???/*/*/*/*/*/*/*", "black king on rank 8", true)

	// The inverted pattern should have white king on rank 1
	if pm.PatternCount() != 2 {
		t.Fatalf("PatternCount() = %d, want 2", pm.PatternCount())
	}

	// Verify the inverted pattern string
	invertedPat := invertPattern("????k???/*/*/*/*/*/*/*")
	// After inversion: ranks are reversed and case swapped
	// Original: "????k???/*/*/*/*/*/*/*"
	// Case swap: "????K???/*/*/*/*/*/*/*"
	// Rank reversal: "*/*/*/*/*/*/????K???"  (but only 8 ranks split by /)
	// Actually with 8 parts: ????k???/*/*/*/*/*/*/*, case swap gives ????K???/*/*/*/*/*/*/* and reverse gives */*/*/*/*/*/????K???
	want := "*/*/*/*/*/*/*/????K???"
	if invertedPat != want {
		t.Errorf("invertPattern() = %q, want %q", invertedPat, want)
	}
}

func TestPositionMatcher_MatchGame_WithMoves(t *testing.T) {
	// Test matching after specific moves are played
	game := testutil.MustParseGame(t, `
[Event "Test"]
[Site "Test"]
[Date "2024.01.01"]
[Round "1"]
[White "A"]
[Black "B"]
[Result "*"]

1. e4 e5 *
`)

	pm := NewPositionMatcher()
	// After 1. e4 e5, pawns have moved
	// Rank 4 should have white pawn on e4, rank 5 should have black pawn on e5
	pm.AddPattern("rnbqkbnr/pppp_ppp/8/4p3/4P3/8/PPPP_PPP/RNBQKBNR", "e4 e5", false)

	match := pm.MatchGame(game)
	if match == nil {
		t.Fatal("expected pattern match after 1. e4 e5")
	}
	if match.Label != "e4 e5" {
		t.Errorf("label = %q, want %q", match.Label, "e4 e5")
	}
}

func TestPositionMatcher_MatchGame_MatchAtInitial(t *testing.T) {
	game := testutil.MustParseGame(t, `
[Event "Test"]
[Site "Test"]
[Date "2024.01.01"]
[Round "1"]
[White "A"]
[Black "B"]
[Result "*"]

1. e4 *
`)

	pm := NewPositionMatcher()
	// Match initial position exactly
	err := pm.AddFEN(engine.InitialFEN, "start")
	if err != nil {
		t.Fatal(err)
	}

	match := pm.MatchGame(game)
	if match == nil {
		t.Fatal("expected match at initial position")
	}
	if match.Label != "start" {
		t.Errorf("label = %q, want %q", match.Label, "start")
	}
}

func TestPositionMatcher_TheFirstPatternGivesTheLabel(t *testing.T) {
	pm := NewPositionMatcher()
	for _, label := range []string{"first", "second"} {
		if err := pm.AddFEN(engine.InitialFEN, label); err != nil {
			t.Fatal(err)
		}
	}

	match := pm.MatchGame(chess.NewGame())
	if match == nil {
		t.Fatal("expected match")
	}
	if match.Label != "first" {
		t.Errorf("label = %q, want %q", match.Label, "first")
	}
}

// loadPositions returns a matcher with the positions of a file that has the content.
func loadPositions(t *testing.T, content string) *PositionMatcher {
	t.Helper()
	pm := NewPositionMatcher()
	if err := pm.LoadFile(writeTempFile(t, t.TempDir(), "positions.txt", content)); err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	return pm
}

const (
	initialPlacement = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR"
	placementE4      = "rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR"
	placementE4E5    = "rnbqkbnr/pppp1ppp/8/4p3/4P3/8/PPPP1PPP/RNBQKBNR"
	placementD4      = "rnbqkbnr/pppppppp/8/8/3P4/8/PPP1PPPP/RNBQKBNR"
)

func TestPositionMatcher_LoadFile_Count(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    int
	}{
		{"empty file", "", 0},
		{"last line without a line end", placementE4, 1},
		{"two lists", placementE4 + "\n" + placementE4E5 + "\n\n" + placementD4 + "\n", 2},
		{"comments", "# A positional sequence\n" + placementE4 + "\n\n# Another\n" + placementD4 + "\n", 2},
		{"several empty lines", placementE4 + "\n\n\n\n" + placementD4 + "\n", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := loadPositions(t, tt.content).PatternCount(); got != tt.want {
				t.Errorf("PatternCount() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestPositionMatcher_LoadFile_NonExistentFile(t *testing.T) {
	if err := NewPositionMatcher().LoadFile("/nonexistent/path/file.txt"); !os.IsNotExist(err) {
		t.Errorf("LoadFile() = %v, want an error for a missing file", err)
	}
}

func TestPositionMatcher_LoadFile_Match(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    bool
	}{
		{"start position", initialPlacement, true},
		{"complete FEN", engine.InitialFEN, true},
		{"position after a move", placementE4, true},
		{"position of another opening", placementD4, false},
		{"two positions", initialPlacement + "\n" + placementE4, true},
		{"more positions than the game has", initialPlacement + "\n" + placementE4 + "\n" + placementE4E5 + "\n" + placementD4, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			game := testutil.MustParseGame(t, shortGamePGN)
			if got := loadPositions(t, tt.content).MatchGame(game) != nil; got != tt.want {
				t.Errorf("match = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPositionMatcher_LoadFile_UsesFENTag(t *testing.T) {
	game := testutil.MustParseGame(t, `[SetUp "1"]
[FEN "4k3/8/8/8/8/8/4P3/4K3 w - - 0 1"]

1. e4 *
`)

	if loadPositions(t, "4k3/8/8/8/4P3/8/8/4K3\n").MatchGame(game) == nil {
		t.Error("position reached from the FEN tag start position did not match")
	}
}
