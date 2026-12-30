package matching

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/testutil"
)

// ---------------------------------------------------------------------------
// Helper: write a temp file with given content, return its path
// ---------------------------------------------------------------------------

func writeTempFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write temp file %s: %v", path, err)
	}
	return path
}

// ---------------------------------------------------------------------------
// Standard PGN snippets used across tests
// ---------------------------------------------------------------------------

const italianGamePGN = `[Event "Test"]
[Site "Test"]
[Date "2024.01.01"]
[Round "1"]
[White "A"]
[Black "B"]
[Result "*"]

1. e4 e5 2. Nf3 Nc6 3. Bc4 Bc5 *
`

const sicilianPGN = `[Event "Test"]
[Site "Test"]
[Date "2024.01.01"]
[Round "1"]
[White "A"]
[Black "B"]
[Result "*"]

1. e4 c5 2. Nf3 d6 3. d4 cxd4 4. Nxd4 *
`

const shortGamePGN = `[Event "Test"]
[Site "Test"]
[Date "2024.01.01"]
[Round "1"]
[White "A"]
[Black "B"]
[Result "*"]

1. e4 e5 *
`

// ===========================================================================
// Task 1: LoadFromFile tests
// ===========================================================================

// matcherForFile returns a matcher for the lines of a file with this content.
func matcherForFile(t *testing.T, content string) *VariationMatcher {
	t.Helper()
	vm := NewVariationMatcher()
	if err := vm.LoadFromFile(writeTempFile(t, t.TempDir(), "moves.txt", content)); err != nil {
		t.Fatalf("LoadFromFile: %v", err)
	}
	return vm
}

// matcherForLines returns a matcher for lines of moves.
func matcherForLines(t *testing.T, lines ...string) *VariationMatcher {
	t.Helper()
	vm := NewVariationMatcher()
	for _, line := range lines {
		if err := vm.AddLine(line); err != nil {
			t.Fatalf("AddLine(%q): %v", line, err)
		}
	}
	return vm
}

func TestLoadFromFile_BasicMoveSequences(t *testing.T) {
	vm := matcherForFile(t, "1. e4 e5 2. Nf3 Nc6\n1. d4 d5 2. c4\n")

	for moves, want := range map[string]bool{
		"1. e4 e5 2. Nf3 Nc6 *": true,
		"1. e4 e5 2. Nf3 *":     false,
		"1. d4 d5 2. c4 *":      true,
		"1. d4 d5 2. Nf3 *":     false,
	} {
		if got := vm.MatchGame(testutil.MustParseGame(t, "[Event \"Test\"]\n\n"+moves+"\n")); got != want {
			t.Errorf("MatchGame(%s) = %v, want %v", moves, got, want)
		}
	}
}

func TestLoadFromFile_CommentsAndEmptyLines(t *testing.T) {
	vm := matcherForFile(t, "# This is a comment\n\n1. e4 c5\n# Another comment\n\n1. d4 d5\n")

	if vm.MatchGame(testutil.MustParseGame(t, shortGamePGN)) {
		t.Error("the game 1. e4 e5 matched, although no line has these moves")
	}
	if !vm.MatchGame(testutil.MustParseGame(t, sicilianPGN)) {
		t.Error("the Sicilian game did not match the line 1. e4 c5")
	}
}

func TestLoadFromFile_WithoutLines(t *testing.T) {
	for name, content := range map[string]string{"empty file": "", "only comments": "# comment 1\n% comment 2\n"} {
		t.Run(name, func(t *testing.T) {
			if matcherForFile(t, content).HasCriteria() {
				t.Error("HasCriteria() = true, want false")
			}
		})
	}
}

func TestLoadFromFile_NonExistentFile(t *testing.T) {
	vm := NewVariationMatcher()
	err := vm.LoadFromFile("/nonexistent/path/file.txt")
	if err == nil {
		t.Error("expected error for non-existent file, got nil")
	}
}

// ===========================================================================
// Task 2: Move sequence matching tests
// ===========================================================================

func TestParseMoveSequence(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{
			name:  "standard notation with move numbers",
			input: "1. e4 e5 2. Nf3 Nc6",
			want:  []string{"e4", "e5", "Nf3", "Nc6"},
		},
		{
			name:  "no move numbers",
			input: "e4 e5 Nf3 Nc6",
			want:  []string{"e4", "e5", "Nf3", "Nc6"},
		},
		{
			name:  "black continuation with ellipsis",
			input: "1... e5 2. Nf3",
			want:  []string{"e5", "Nf3"},
		},
		{
			name:  "single move",
			input: "1. e4",
			want:  []string{"e4"},
		},
		{
			name:  "empty line",
			input: "",
			want:  nil,
		},
		{
			name:  "only move numbers",
			input: "1. 2. 3.",
			want:  nil,
		},
		{
			name:  "moves with annotations",
			input: "1. e4! e5? 2. Nf3+",
			want:  []string{"e4!", "e5?", "Nf3+"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseMoveSequence(tt.input)
			if len(got) != len(tt.want) {
				t.Fatalf("parseMoveSequence(%q) returned %d moves, want %d: %v",
					tt.input, len(got), len(tt.want), got)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("parseMoveSequence(%q)[%d] = %q, want %q",
						tt.input, i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestNormalizeMove(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"e4", "e4"},
		{"Nf3+", "Nf3"},
		{"Qh5#", "Qh5"},
		{"e4!", "e4"},
		{"e4!!", "e4"},
		{"e4?", "e4"},
		{"e4??", "e4"},
		{"Nf3+!", "Nf3"},
		{"  e4  ", "e4"},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := normalizeMove(tt.input)
			if got != tt.want {
				t.Errorf("normalizeMove(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestMatchMoveSequence_MatchAtStart(t *testing.T) {
	game := testutil.MustParseGame(t, italianGamePGN)

	vm := matcherForLines(t, "e4 e5 Nf3")

	// Sequence that matches from the start: e4 e5 Nf3
	if !vm.MatchGame(game) {
		t.Error("expected match for opening sequence e4 e5 Nf3")
	}
}

func TestMatchMoveSequence_MatchAnywhere(t *testing.T) {
	game := testutil.MustParseGame(t, italianGamePGN)

	vm := matcherForLines(t, "Nf3 Nc6 Bc4")
	vm.SetMatchAnywhere(true)

	// Sequence later in the game: Nf3 Nc6 Bc4
	if !vm.MatchGame(game) {
		t.Error("expected match for mid-game sequence Nf3 Nc6 Bc4")
	}
}

func TestMatchMoveSequence_DefaultRejectsMidGameSequence(t *testing.T) {
	game := testutil.MustParseGame(t, italianGamePGN)
	vm := matcherForLines(t, "Nf3 Nc6 Bc4")

	if vm.MatchGame(game) {
		t.Error("mid-game sequence matched although matchAnywhere is off")
	}
}

func TestMatchMoveSequence_NoMatch(t *testing.T) {
	game := testutil.MustParseGame(t, italianGamePGN)

	vm := matcherForLines(t, "d4 d5 c4")

	// Sequence not in the game
	if vm.MatchGame(game) {
		t.Error("expected no match for d4 d5 c4 in Italian Game")
	}
}

func TestMatchMoveSequence_EmptySequence(t *testing.T) {
	game := testutil.MustParseGame(t, shortGamePGN)
	vm := matcherForLines(t, "")

	if !vm.MatchGame(game) {
		t.Error("expected match for empty sequence")
	}
}

func TestMatchMoveSequence_FullGameMatch(t *testing.T) {
	game := testutil.MustParseGame(t, shortGamePGN)
	vm := matcherForLines(t, "e4 e5")

	if !vm.MatchGame(game) {
		t.Error("expected match for complete game moves")
	}
}

func TestMatchMoveSequence_SequenceLongerThanGame(t *testing.T) {
	game := testutil.MustParseGame(t, shortGamePGN)
	vm := matcherForLines(t, "e4 e5 Nf3 Nc6")

	if vm.MatchGame(game) {
		t.Error("expected no match when sequence is longer than game")
	}
}

func TestMatchMoveSequence_WithAnnotations(t *testing.T) {
	game := testutil.MustParseGame(t, italianGamePGN)
	vm := matcherForLines(t, "e4+ e5! Nf3#")

	// Annotations should be stripped during comparison
	if !vm.MatchGame(game) {
		t.Error("expected match despite annotations in search sequence")
	}
}

func TestMatchMoveSequence_ResetOnMismatch(t *testing.T) {
	// Game: e4 e5 Nf3 Nc6 Bc4 Bc5
	// Search: e5 Nf3 Nc6
	// After matching e4 (no), e5 should start matching
	game := testutil.MustParseGame(t, italianGamePGN)
	vm := matcherForLines(t, "e5 Nf3 Nc6")
	vm.SetMatchAnywhere(true)

	if !vm.MatchGame(game) {
		t.Error("expected match for sequence starting at move 2")
	}
}

func TestMatchMoveSequence_ResetRestartsFromCurrent(t *testing.T) {
	// Build a game with moves: a3 a6 a3 a6 b3
	// Search for: a3 a6 b3
	// The first a3 a6 matches, then b3 mismatches at a3 -- sequence should
	// restart and eventually NOT find a3 a6 b3 contiguously.
	game := chess.NewGame()
	moves := []string{"a3", "a6", "a3", "a6", "b3"}
	var prev *chess.Move
	for _, m := range moves {
		mv := chess.NewMove()
		mv.Text = m
		if prev != nil {
			prev.Next = mv
			mv.Prev = prev
		} else {
			game.Moves = mv
		}
		prev = mv
	}

	vm := matcherForLines(t, "a3 a6 b3")
	vm.SetMatchAnywhere(true)
	// a3 a6 b3 is NOT contiguous in the game -- the actual sequence is a3 a6 a3 a6 b3
	// After first a3, a6 matches. Then a3 mismatches b3, reset. a3 matches, a6 matches, b3 matches!
	// Actually: positions a3(match a3) -> a6(match a6) -> a3(mismatch b3, reset, check a3==a3 yes, seqIdx=1)
	// -> a6(match a6, seqIdx=2) -> b3(match b3, seqIdx=3, done!) => TRUE
	if !vm.MatchGame(game) {
		t.Error("expected match for a3 a6 b3 in game a3 a6 a3 a6 b3")
	}
}

// ---------------------------------------------------------------------------
// MatchGame integration tests
// ---------------------------------------------------------------------------

func TestMatchGame_NoCriteria(t *testing.T) {
	game := testutil.MustParseGame(t, shortGamePGN)
	vm := NewVariationMatcher()

	// With no criteria, MatchGame returns true
	if !vm.MatchGame(game) {
		t.Error("expected MatchGame to return true when no criteria are set")
	}
}

func TestMatchGame_WithMoveSequence(t *testing.T) {
	game := testutil.MustParseGame(t, italianGamePGN)
	vm := matcherForLines(t, "e4 e5 Nf3")

	if !vm.MatchGame(game) {
		t.Error("expected MatchGame to return true for matching move sequence")
	}
}

func TestMatchGame_WithNonMatchingMoveSequence(t *testing.T) {
	game := testutil.MustParseGame(t, italianGamePGN)
	vm := matcherForLines(t, "d4 d5 c4")

	if vm.MatchGame(game) {
		t.Error("expected MatchGame to return false for non-matching move sequence")
	}
}

func TestMatchGame_MultipleSequencesOneMatches(t *testing.T) {
	game := testutil.MustParseGame(t, italianGamePGN)
	vm := matcherForLines(t, "d4 d5", "e4 e5", "c4 e5")

	if !vm.MatchGame(game) {
		t.Error("expected MatchGame to return true when at least one sequence matches")
	}
}

func TestMatchGame_AllSequencesFail(t *testing.T) {
	game := testutil.MustParseGame(t, italianGamePGN)
	vm := matcherForLines(t, "d4 d5", "c4 e5")

	if vm.MatchGame(game) {
		t.Error("expected MatchGame to return false when no sequences match")
	}
}

// ---------------------------------------------------------------------------
// Match interface method test
// ---------------------------------------------------------------------------

func TestMatch_DelegatesToMatchGame(t *testing.T) {
	game := testutil.MustParseGame(t, shortGamePGN)
	vm := matcherForLines(t, "e4 e5")

	if !vm.Match(game) {
		t.Error("expected Match() to delegate to MatchGame and return true")
	}
}

// ---------------------------------------------------------------------------
// Configuration tests
// ---------------------------------------------------------------------------

func TestSetMatchAnywhere(t *testing.T) {
	vm := NewVariationMatcher()

	if vm.matchAnywhere {
		t.Error("expected matchAnywhere to default to false")
	}

	vm.SetMatchAnywhere(true)
	if !vm.matchAnywhere {
		t.Error("expected matchAnywhere to be true after SetMatchAnywhere(true)")
	}

	vm.SetMatchAnywhere(false)
	if vm.matchAnywhere {
		t.Error("expected matchAnywhere to be false after SetMatchAnywhere(false)")
	}
}

func TestHasCriteria(t *testing.T) {
	if NewVariationMatcher().HasCriteria() {
		t.Error("HasCriteria() = true without lines, want false")
	}
	if !matcherForLines(t, "e4 e5").HasCriteria() {
		t.Error("HasCriteria() = false with a line, want true")
	}
}

func TestName(t *testing.T) {
	vm := NewVariationMatcher()
	if vm.Name() != "VariationMatcher" {
		t.Errorf("Name() = %q, want %q", vm.Name(), "VariationMatcher")
	}
}

func TestNewVariationMatcher(t *testing.T) {
	vm := NewVariationMatcher()
	if vm == nil {
		t.Fatal("NewVariationMatcher() returned nil")
	}
	if vm.HasCriteria() {
		t.Error("expected no lines initially")
	}
	if vm.matchAnywhere {
		t.Error("expected matchAnywhere to be false initially")
	}
}

// ---------------------------------------------------------------------------
// LoadFromFile integration: load then match
// ---------------------------------------------------------------------------

func TestLoadFromFile_ThenMatch(t *testing.T) {
	dir := t.TempDir()
	content := "1. e4 e5 2. Nf3\n"
	path := writeTempFile(t, dir, "moves.txt", content)

	vm := NewVariationMatcher()
	if err := vm.LoadFromFile(path); err != nil {
		t.Fatalf("LoadFromFile: %v", err)
	}

	game := testutil.MustParseGame(t, italianGamePGN)
	if !vm.MatchGame(game) {
		t.Error("expected match after loading move file and matching Italian Game")
	}

	game2 := testutil.MustParseGame(t, sicilianPGN)
	if vm.MatchGame(game2) {
		t.Error("expected no match for Sicilian with Italian opening sequence")
	}
}

func TestMatchGame_NilMoves(t *testing.T) {
	game := chess.NewGame()
	vm := matcherForLines(t, "e4")

	if vm.MatchGame(game) {
		t.Error("expected no match for game with nil moves")
	}
}
