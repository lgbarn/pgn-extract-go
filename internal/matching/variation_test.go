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

func TestLoadFromFile_BasicMoveSequences(t *testing.T) {
	dir := t.TempDir()
	content := "1. e4 e5 2. Nf3 Nc6\n1. d4 d5 2. c4\n"
	path := writeTempFile(t, dir, "moves.txt", content)

	vm := NewVariationMatcher()
	if err := vm.LoadFromFile(path); err != nil {
		t.Fatalf("LoadFromFile: %v", err)
	}

	if len(vm.moveSequences) != 2 {
		t.Fatalf("expected 2 move sequences, got %d", len(vm.moveSequences))
	}

	// Move numbers should be stripped
	want0 := []string{"e4", "e5", "Nf3", "Nc6"}
	want1 := []string{"d4", "d5", "c4"}
	for i, w := range want0 {
		if vm.moveSequences[0][i] != w {
			t.Errorf("seq[0][%d] = %q, want %q", i, vm.moveSequences[0][i], w)
		}
	}
	for i, w := range want1 {
		if vm.moveSequences[1][i] != w {
			t.Errorf("seq[1][%d] = %q, want %q", i, vm.moveSequences[1][i], w)
		}
	}
}

func TestLoadFromFile_CommentsAndEmptyLines(t *testing.T) {
	dir := t.TempDir()
	content := "# This is a comment\n\n1. e4 e5\n# Another comment\n\n1. d4 d5\n"
	path := writeTempFile(t, dir, "moves.txt", content)

	vm := NewVariationMatcher()
	if err := vm.LoadFromFile(path); err != nil {
		t.Fatalf("LoadFromFile: %v", err)
	}

	if len(vm.moveSequences) != 2 {
		t.Errorf("expected 2 move sequences (comments and blanks skipped), got %d", len(vm.moveSequences))
	}
}

func TestLoadFromFile_EmptyFile(t *testing.T) {
	dir := t.TempDir()
	path := writeTempFile(t, dir, "empty.txt", "")

	vm := NewVariationMatcher()
	if err := vm.LoadFromFile(path); err != nil {
		t.Fatalf("LoadFromFile on empty file: %v", err)
	}

	if len(vm.moveSequences) != 0 {
		t.Errorf("expected 0 move sequences from empty file, got %d", len(vm.moveSequences))
	}
}

func TestLoadFromFile_OnlyComments(t *testing.T) {
	dir := t.TempDir()
	content := "# comment 1\n# comment 2\n"
	path := writeTempFile(t, dir, "comments.txt", content)

	vm := NewVariationMatcher()
	if err := vm.LoadFromFile(path); err != nil {
		t.Fatalf("LoadFromFile: %v", err)
	}

	if len(vm.moveSequences) != 0 {
		t.Errorf("expected 0 move sequences from comment-only file, got %d", len(vm.moveSequences))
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

	vm := NewVariationMatcher()

	// Sequence that matches from the start: e4 e5 Nf3
	if !vm.matchMoveSequence(game, []string{"e4", "e5", "Nf3"}) {
		t.Error("expected match for opening sequence e4 e5 Nf3")
	}
}

func TestMatchMoveSequence_MatchAnywhere(t *testing.T) {
	game := testutil.MustParseGame(t, italianGamePGN)

	vm := NewVariationMatcher()
	vm.SetMatchAnywhere(true)

	// Sequence later in the game: Nf3 Nc6 Bc4
	if !vm.matchMoveSequence(game, []string{"Nf3", "Nc6", "Bc4"}) {
		t.Error("expected match for mid-game sequence Nf3 Nc6 Bc4")
	}
}

func TestMatchMoveSequence_DefaultRejectsMidGameSequence(t *testing.T) {
	game := testutil.MustParseGame(t, italianGamePGN)
	vm := NewVariationMatcher()

	if vm.matchMoveSequence(game, []string{"Nf3", "Nc6", "Bc4"}) {
		t.Error("mid-game sequence matched although matchAnywhere is off")
	}
}

func TestMatchMoveSequence_NoMatch(t *testing.T) {
	game := testutil.MustParseGame(t, italianGamePGN)

	vm := NewVariationMatcher()

	// Sequence not in the game
	if vm.matchMoveSequence(game, []string{"d4", "d5", "c4"}) {
		t.Error("expected no match for d4 d5 c4 in Italian Game")
	}
}

func TestMatchMoveSequence_EmptySequence(t *testing.T) {
	game := testutil.MustParseGame(t, shortGamePGN)
	vm := NewVariationMatcher()

	if !vm.matchMoveSequence(game, []string{}) {
		t.Error("expected match for empty sequence")
	}
}

func TestMatchMoveSequence_FullGameMatch(t *testing.T) {
	game := testutil.MustParseGame(t, shortGamePGN)
	vm := NewVariationMatcher()

	if !vm.matchMoveSequence(game, []string{"e4", "e5"}) {
		t.Error("expected match for complete game moves")
	}
}

func TestMatchMoveSequence_SequenceLongerThanGame(t *testing.T) {
	game := testutil.MustParseGame(t, shortGamePGN)
	vm := NewVariationMatcher()

	if vm.matchMoveSequence(game, []string{"e4", "e5", "Nf3", "Nc6"}) {
		t.Error("expected no match when sequence is longer than game")
	}
}

func TestMatchMoveSequence_WithAnnotations(t *testing.T) {
	game := testutil.MustParseGame(t, italianGamePGN)
	vm := NewVariationMatcher()

	// Annotations should be stripped during comparison
	if !vm.matchMoveSequence(game, []string{"e4+", "e5!", "Nf3#"}) {
		t.Error("expected match despite annotations in search sequence")
	}
}

func TestMatchMoveSequence_ResetOnMismatch(t *testing.T) {
	// Game: e4 e5 Nf3 Nc6 Bc4 Bc5
	// Search: e5 Nf3 Nc6
	// After matching e4 (no), e5 should start matching
	game := testutil.MustParseGame(t, italianGamePGN)
	vm := NewVariationMatcher()
	vm.SetMatchAnywhere(true)

	if !vm.matchMoveSequence(game, []string{"e5", "Nf3", "Nc6"}) {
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

	vm := NewVariationMatcher()
	vm.SetMatchAnywhere(true)
	// a3 a6 b3 is NOT contiguous in the game -- the actual sequence is a3 a6 a3 a6 b3
	// After first a3, a6 matches. Then a3 mismatches b3, reset. a3 matches, a6 matches, b3 matches!
	// Actually: positions a3(match a3) -> a6(match a6) -> a3(mismatch b3, reset, check a3==a3 yes, seqIdx=1)
	// -> a6(match a6, seqIdx=2) -> b3(match b3, seqIdx=3, done!) => TRUE
	if !vm.matchMoveSequence(game, []string{"a3", "a6", "b3"}) {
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
	vm := NewVariationMatcher()
	vm.AddMoveSequence([]string{"e4", "e5", "Nf3"})

	if !vm.MatchGame(game) {
		t.Error("expected MatchGame to return true for matching move sequence")
	}
}

func TestMatchGame_WithNonMatchingMoveSequence(t *testing.T) {
	game := testutil.MustParseGame(t, italianGamePGN)
	vm := NewVariationMatcher()
	vm.AddMoveSequence([]string{"d4", "d5", "c4"})

	if vm.MatchGame(game) {
		t.Error("expected MatchGame to return false for non-matching move sequence")
	}
}

func TestMatchGame_MultipleSequencesOneMatches(t *testing.T) {
	game := testutil.MustParseGame(t, italianGamePGN)
	vm := NewVariationMatcher()
	vm.AddMoveSequence([]string{"d4", "d5"}) // does not match
	vm.AddMoveSequence([]string{"e4", "e5"}) // matches
	vm.AddMoveSequence([]string{"c4", "e5"}) // does not match

	if !vm.MatchGame(game) {
		t.Error("expected MatchGame to return true when at least one sequence matches")
	}
}

func TestMatchGame_AllSequencesFail(t *testing.T) {
	game := testutil.MustParseGame(t, italianGamePGN)
	vm := NewVariationMatcher()
	vm.AddMoveSequence([]string{"d4", "d5"})
	vm.AddMoveSequence([]string{"c4", "e5"})

	if vm.MatchGame(game) {
		t.Error("expected MatchGame to return false when no sequences match")
	}
}

// ---------------------------------------------------------------------------
// Match interface method test
// ---------------------------------------------------------------------------

func TestMatch_DelegatesToMatchGame(t *testing.T) {
	game := testutil.MustParseGame(t, shortGamePGN)
	vm := NewVariationMatcher()
	vm.AddMoveSequence([]string{"e4", "e5"})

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
	tests := []struct {
		name     string
		setup    func(*VariationMatcher)
		expected bool
	}{
		{
			name:     "no criteria",
			setup:    func(vm *VariationMatcher) {},
			expected: false,
		},
		{
			name: "with move sequence",
			setup: func(vm *VariationMatcher) {
				vm.AddMoveSequence([]string{"e4", "e5"})
			},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vm := NewVariationMatcher()
			tt.setup(vm)
			if got := vm.HasCriteria(); got != tt.expected {
				t.Errorf("HasCriteria() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestAddMoveSequence(t *testing.T) {
	vm := NewVariationMatcher()

	vm.AddMoveSequence([]string{"e4", "e5"})
	if len(vm.moveSequences) != 1 {
		t.Fatalf("expected 1 move sequence, got %d", len(vm.moveSequences))
	}

	vm.AddMoveSequence([]string{"d4", "d5"})
	if len(vm.moveSequences) != 2 {
		t.Fatalf("expected 2 move sequences, got %d", len(vm.moveSequences))
	}

	if vm.moveSequences[0][0] != "e4" || vm.moveSequences[1][0] != "d4" {
		t.Error("move sequences not stored in order")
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
	if vm.moveSequences != nil {
		t.Error("expected moveSequences to be nil initially")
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
	vm := NewVariationMatcher()
	vm.AddMoveSequence([]string{"e4"})

	if vm.MatchGame(game) {
		t.Error("expected no match for game with nil moves")
	}
}
