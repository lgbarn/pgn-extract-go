package parser

import (
	"io"
	"runtime"
	"slices"
	"strings"
	"testing"
	"weak"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/config"
)

// parseTestGame is a helper that parses a PGN string and returns the game.
func parseTestGame(t *testing.T, pgn string) *chess.Game {
	t.Helper()
	p := NewParser(strings.NewReader(pgn), config.NewConfig())
	game, err := p.ParseGame()
	if err != nil {
		t.Fatalf("ParseGame error: %v", err)
	}
	if game == nil {
		t.Fatal("Expected game, got nil")
	}
	return game
}

func TestParseSimpleGame(t *testing.T) {
	pgn := `[Event "Test"]
[Site "?"]
[Date "2024.01.01"]
[Round "1"]
[White "Player1"]
[Black "Player2"]
[Result "1-0"]

1. e4 e5 2. Nf3 Nc6 3. Bb5 a6 1-0
`

	game := parseTestGame(t, pgn)

	// Check tags
	if got := game.GetTag("Event"); got != "Test" {
		t.Errorf("Event = %q, want %q", got, "Test")
	}
	if got := game.GetTag("White"); got != "Player1" {
		t.Errorf("White = %q, want %q", got, "Player1")
	}
	if got := game.GetTag("Black"); got != "Player2" {
		t.Errorf("Black = %q, want %q", got, "Player2")
	}

	// Check moves
	if game.Moves == nil {
		t.Fatal("Expected moves, got nil")
	}
	if count := game.PlyCount(); count != 6 {
		t.Errorf("PlyCount = %d, want 6", count)
	}
	if got := game.Moves.Text; got != "e4" {
		t.Errorf("First move = %q, want %q", got, "e4")
	}

	// Check result
	lastMove := game.LastMove()
	if lastMove == nil {
		t.Fatal("Expected last move, got nil")
	}
	if got := lastMove.TerminatingResult; got != "1-0" {
		t.Errorf("Result = %q, want %q", got, "1-0")
	}
}

func TestParseFoolsMate(t *testing.T) {
	pgn := `1. f3 e5 2. g4 Qh4# 0-1`
	game := parseTestGame(t, pgn)

	if count := game.PlyCount(); count != 4 {
		t.Errorf("PlyCount = %d, want 4", count)
	}
	if got := game.LastMove().TerminatingResult; got != "0-1" {
		t.Errorf("Result = %q, want %q", got, "0-1")
	}
}

func TestParseWithComments(t *testing.T) {
	pgn := `[Event "Test"]
[White "Player1"]
[Black "Player2"]
[Result "*"]

1. e4 {Best by test} e5 2. Nf3 Nc6 *
`

	game := parseTestGame(t, pgn)

	if len(game.Moves.Comments) == 0 {
		t.Fatal("Expected comment on first move")
	}
	if got := game.Moves.Comments[0].Text; got != "Best by test" {
		t.Errorf("Comment = %q, want %q", got, "Best by test")
	}
}

func TestParseWithVariations(t *testing.T) {
	pgn := `[Event "Test"]
[Result "*"]

1. e4 e5 (1... c5 2. Nf3) 2. Nf3 *
`

	game := parseTestGame(t, pgn)

	if game.Moves == nil || game.Moves.Next == nil {
		t.Fatal("Expected at least 2 moves")
	}

	e5 := game.Moves.Next
	if len(e5.Variations) == 0 {
		t.Error("Expected variation on 1...e5")
	}
}

func TestParseCastling(t *testing.T) {
	tests := []struct {
		name     string
		pgn      string
		expected string
	}{
		{"O-O", "1. e4 e5 2. Nf3 Nc6 3. Bc4 Bc5 4. O-O *", "O-O"},
		{"O-O-O", "1. d4 d5 2. Nc3 Nc6 3. Bf4 Bf5 4. Qd2 Qd7 5. O-O-O *", "O-O-O"},
		{"0-0", "1. e4 e5 2. Nf3 Nc6 3. Bc4 Bc5 4. 0-0 *", "O-O"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			game := parseTestGame(t, tt.pgn)

			found := false
			for move := game.Moves; move != nil; move = move.Next {
				if move.Text == tt.expected || move.Text == "0-0" || move.Text == "0-0-0" {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("Expected castling move %s not found", tt.expected)
			}
		})
	}
}

func TestParseMultipleGames(t *testing.T) {
	pgn := `[Event "Game 1"]
[Result "1-0"]

1. e4 e5 1-0

[Event "Game 2"]
[Result "0-1"]

1. d4 d5 0-1
`

	p := NewParser(strings.NewReader(pgn), config.NewConfig())
	games, err := p.ParseAllGames()
	if err != nil {
		t.Fatalf("ParseAllGames error: %v", err)
	}

	if len(games) != 2 {
		t.Fatalf("len(games) = %d, want 2", len(games))
	}
	if got := games[0].GetTag("Event"); got != "Game 1" {
		t.Errorf("games[0].Event = %q, want %q", got, "Game 1")
	}
	if got := games[1].GetTag("Event"); got != "Game 2" {
		t.Errorf("games[1].Event = %q, want %q", got, "Game 2")
	}
}

func TestParseNAGs(t *testing.T) {
	pgn := `[Result "*"]

1. e4! e5? 2. Nf3!! Nc6?? *
`

	game := parseTestGame(t, pgn)

	if len(game.Moves.NAGs) == 0 {
		t.Error("Expected NAG on first move (e4!)")
	}
}

// variationDepth follows the first variation of the first move at each level.
func variationDepth(move *chess.Move) int {
	depth := 0
	for move != nil && len(move.Variations) > 0 {
		depth++
		move = move.Variations[0].Moves
	}
	return depth
}

func TestParseVariationNestingLimit(t *testing.T) {
	tests := []struct {
		name      string
		nesting   int
		wantDepth int
	}{
		{"at limit keeps every level", 500, 500},
		{"one above limit drops the deepest level", 501, 500},
		{"far above limit drops all excess levels", 20000, 500},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pgn := "1. e4 " + strings.Repeat("(1. d4 ", tt.nesting) + strings.Repeat(")", tt.nesting) + " e5 1-0\n"

			game := parseTestGame(t, pgn)

			if got := variationDepth(game.Moves); got != tt.wantDepth {
				t.Errorf("variation depth = %d, want %d", got, tt.wantDepth)
			}
			if game.Moves.Next == nil || game.Moves.Next.Text != "e5" {
				t.Errorf("main line move after variations = %v, want e5", game.Moves.Next)
			}
		})
	}
}

func TestParseUnclosedExcessVariationKeepsNextGame(t *testing.T) {
	pgn := "[Event \"A\"]\n\n1. e4 " + strings.Repeat("(1. d4 ", 501) + "\n\n[Event \"B\"]\n\n1. c4 1-0\n"

	games, err := NewParser(strings.NewReader(pgn), config.NewConfig()).ParseAllGames()
	if err != nil {
		t.Fatalf("ParseAllGames error: %v", err)
	}

	if len(games) != 2 {
		t.Fatalf("game count = %d, want 2", len(games))
	}
	if got := games[1].GetTag("Event"); got != "B" {
		t.Errorf("second game Event = %q, want %q", got, "B")
	}
}

func TestParseCheckSuffix(t *testing.T) {
	tests := []struct {
		name string
		move string
		want string
	}{
		{"check stays check", "Qh4+", "Qh4+"},
		{"mate stays mate", "Qh4#", "Qh4#"},
		{"double check symbol becomes one check", "Qh4++", "Qh4+"},
		{"check then mate becomes mate", "Qh4+#", "Qh4#"},
		{"separated check and mate becomes mate", "Qh4+ #", "Qh4#"},
		{"no suffix stays bare", "Qh4", "Qh4"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			game := parseTestGame(t, "1. f3 e5 2. g4 "+tt.move+" 0-1\n")
			if got := game.LastMove().Text; got != tt.want {
				t.Errorf("last move text = %q; want %q", got, tt.want)
			}
		})
	}
}

func TestLexer_MoveNumberValue(t *testing.T) {
	tests := []struct {
		name, input string
		want        uint
	}{
		{"single digit", "1. e4", 1},
		{"black move dots", "12... e5", 12},
		{"no dot", "300 e4", 300},
		{"too large for uint", "99999999999999999999. e4", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := NewLexer(strings.NewReader(tt.input), nil).NextToken()

			if token.Type != MoveNumber || token.MoveNum != tt.want {
				t.Errorf("token = {Type: %v, MoveNum: %d}; want {Type: %v, MoveNum: %d}",
					token.Type, token.MoveNum, MoveNumber, tt.want)
			}
		})
	}
}

func TestParseErrorsKeepOnlyTheFirstProblems(t *testing.T) {
	cfg := config.NewConfig()
	cfg.LogFile = io.Discard
	p := NewParser(strings.NewReader("[Event \"g\"]\n\n1. e4 "+strings.Repeat(") ", 1000)+"*\n"), cfg)

	game, err := p.ParseGame()
	if err != nil {
		t.Fatal(err)
	}

	want := slices.Repeat([]string{"Too many ')' found on line 3."}, 10)
	if !slices.Equal(game.ParseErrors, want) {
		t.Errorf("ParseErrors = %q, want %q", game.ParseErrors, want)
	}
}

func TestGameWithoutTagsKeepsTheProblemOfItsFirstMove(t *testing.T) {
	cfg := config.NewConfig()
	cfg.LogFile = io.Discard
	p := NewParser(strings.NewReader("1. x4 e5 2. Nf3 *\n"), cfg)

	game, err := p.ParseGame()
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"Unknown move text x4 on line 1."}
	if !slices.Equal(game.ParseErrors, want) {
		t.Errorf("ParseErrors = %q, want %q", game.ParseErrors, want)
	}
}

func TestGamesDoNotKeepOtherGamesInMemory(t *testing.T) {
	tests := []struct{ name, separator string }{
		{"with tags", "\n\n[Event \"?\"]\n\n"},
		{"without tags", " "}, // the parser reads the first move of a game together with the last game
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			games, err := NewParser(strings.NewReader(strings.Repeat("e4 {a} e5 {b} *"+tt.separator, 5)), nil).ParseAllGames()
			if err != nil {
				t.Fatal(err)
			}
			first, last := weak.Make(games[0].Moves), weak.Make(games[4].Moves)
			game := games[2]
			clear(games)

			runtime.GC()

			if first.Value() != nil || last.Value() != nil {
				t.Errorf("the moves of the first and the last game are in memory: %t, %t; want false, false", first.Value() != nil, last.Value() != nil)
			}
			runtime.KeepAlive(game)
		})
	}
}
