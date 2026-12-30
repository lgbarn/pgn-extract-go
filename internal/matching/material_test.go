package matching

import (
	"testing"

	"github.com/lgbarn/pgn-extract-go/internal/testutil"
)

const (
	startPlacement = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR"
	kingsPlacement = "4k3/8/8/8/8/8/8/4K3"
)

// patternMatcher returns a matcher for one pattern of the options -y (exact) and -z.
func patternMatcher(t *testing.T, pattern string, exact bool) *MaterialMatcher {
	t.Helper()
	mm := NewMaterialMatcher()
	if err := mm.AddPattern(pattern, exact); err != nil {
		t.Fatal(err)
	}
	return mm
}

func TestMaterialPattern(t *testing.T) {
	tests := []struct {
		name      string
		placement string
		pattern   string
		exact     bool
		want      bool
	}{
		{"exact full material", startPlacement, "KQRRBBNNPPPPPPPP:kqrrbbnnpppppppp", true, true},
		{"exact full material without king letters", startPlacement, "QRRBBNNPPPPPPPP:qrrbbnnpppppppp", true, true},
		{"exact king only", startPlacement, "K:k", true, false},
		{"exact with a rook too few", startPlacement, "KQRBBNNPPPPPPPP:kqrrbbnnpppppppp", true, false},
		{"exact with more white pieces on the board", startPlacement, "K:kqrrbbnnpppppppp", true, false},
		{"exact with more black pieces on the board", startPlacement, "KQRRBBNNPPPPPPPP:k", true, false},
		{"exact without pieces", startPlacement, ":", true, false},
		{"exact kings", kingsPlacement, "K:k", true, true},
		{"exact without pieces, only kings", kingsPlacement, ":", true, true},
		{"at least one queen each", startPlacement, "Q:q", false, true},
		{"at least a king each", startPlacement, "K:k", false, true},
		{"at least one queen, without queens", kingsPlacement, "Q:k", false, false},
		{"at least two black rooks", "4k3/r7/r7/8/8/8/8/R3K3", "R:rr", false, true},
		{"at least two white rooks", "4k3/r7/r7/8/8/8/8/R3K3", "RR:r", false, false},
		{"white pieces only", "4k3/8/8/8/8/8/8/Q3K3", "KQ", false, true},
		{"black queen for a white one", "q3k3/8/8/8/8/8/8/4K3", "KQ", false, false},
		{"small letters for White", "4k3/8/8/8/8/8/8/Q3K3", "q:", false, true},
		{"at least three pawns", "4k3/ppp5/8/8/8/8/PPP5/4K3", "PPP:ppp", false, true},
		{"at least three pawns, two on the board", "4k3/pp6/8/8/8/8/PPP5/4K3", "PPP:ppp", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := patternMatcher(t, tt.pattern, tt.exact).Match(gameFrom(tt.placement)); got != tt.want {
				t.Errorf("Match() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMaterialPatternErrors(t *testing.T) {
	for _, pattern := range []string{"XYZ123", "K:k:extra", "Q1:q"} {
		t.Run(pattern, func(t *testing.T) {
			mm := NewMaterialMatcher()

			if err := mm.AddPattern(pattern, false); err == nil || mm.HasCriteria() {
				t.Errorf("AddPattern() = %v and HasCriteria() = %v, want an error and no criteria", err, mm.HasCriteria())
			}
		})
	}
}

func TestMaterialMatcher_HasCriteria(t *testing.T) {
	if NewMaterialMatcher().HasCriteria() {
		t.Error("HasCriteria() = true without a pattern, want false")
	}
	for _, pattern := range []string{"Q:q", "K"} {
		if !patternMatcher(t, pattern, false).HasCriteria() {
			t.Errorf("HasCriteria() = false with the pattern %q, want true", pattern)
		}
	}
}

func TestMaterialMatcher_MatchGame_InitialPosition(t *testing.T) {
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

	// Full material is present at the start
	if !patternMatcher(t, "KQRRBBNNPPPPPPPP:kqrrbbnnpppppppp", true).Match(game) {
		t.Error("expected match at initial position")
	}
}

func TestMaterialMatcher_MatchGame_AfterCaptures(t *testing.T) {
	// Scandinavian Defense: 1. e4 d5 2. exd5 - white captures a pawn
	game := testutil.MustParseGame(t, `
[Event "Test"]
[Site "Test"]
[Date "2024.01.01"]
[Round "1"]
[White "A"]
[Black "B"]
[Result "*"]

1. e4 d5 2. exd5 *
`)

	// The game starts with 8 black pawns, so this matches before the first move.
	if !patternMatcher(t, "K:kpppppppp", false).Match(game) {
		t.Error("expected match at initial position (8 black pawns)")
	}

	// Exact match for 7 black pawns should match after the capture
	if !patternMatcher(t, "KQRRBBNNPPPPPPPP:kqrrbbnnppppppp", true).Match(game) {
		t.Error("expected exact match after pawn capture")
	}
}

func TestMaterialMatcher_MatchGame_NoMatch(t *testing.T) {
	game := testutil.MustParseGame(t, `
[Event "Test"]
[Site "Test"]
[Date "2024.01.01"]
[Round "1"]
[White "A"]
[Black "B"]
[Result "*"]

1. e4 e5 2. Nf3 *
`)

	// King-only exact match should never occur in this short game
	if patternMatcher(t, "K:k", true).Match(game) {
		t.Error("expected no match for king-only in a full game")
	}
}

func TestMaterialMatcher_Name(t *testing.T) {
	if name := NewMaterialMatcher().Name(); name != "MaterialMatcher" {
		t.Errorf("Name() = %q, want %q", name, "MaterialMatcher")
	}
}
