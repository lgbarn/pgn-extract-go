package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestKeepBroken(t *testing.T) {
	const afterMain = "; the moves from there on are in a comment"
	tests := []struct {
		name    string
		moves   string
		want    string
		message string
	}{
		{"illegal move in the main line", "1. e4 {a} e5 2. Nf6 {b} (2. Nf3 Nc6) Nc6 $1 3. d4 1-0",
			"1. e4 {a} 1... e5 {Nf6 Nc6 d4} 1-0", "illegal move at ply 3: Nf6" + afterMain},
		{"illegal last move", "1. e4 e5 2. Ke3 0-1", "1. e4 e5 {Ke3} 0-1", "illegal move at ply 3: Ke3" + afterMain},
		{"illegal first move", "{pre} 1. e5 e5 2. d4 0-1", "{pre} {e5 e5 d4} 0-1", "illegal move at ply 1: e5" + afterMain},
		{"comment after the variations of the last legal move", "1. e4 e5 $2 {a} (1... c5) {b} (1... e6) {c} 2. Ke5 Nc6 1/2-1/2",
			"1. e4 e5 $2 {a} ( 1... c5) {b} ( 1... e6) {c} {Ke5 Nc6} 1/2-1/2", "illegal move at ply 3: Ke5" + afterMain},
		{"illegal move in a variation", "1. e4 e5 (1... c5 2. Ke5 {x} Nc6) 2. Nf3 Nc6 *",
			"1. e4 e5 ( 1... c5 {Ke5 Nc6}) 2. Nf3 Nc6 *", "1 variation(s) with illegal moves" + afterMain},
		{"illegal first move of a nested variation", "1. e4 e5 (1... c5 2. Nf3 (2. Ke5 a6) d6) 2. Nf3 Nc6 *",
			"1. e4 e5 ( 1... c5 2. Nf3 {(Ke5 a6)} 2... d6) 2. Nf3 Nc6 *", "1 variation(s) with illegal moves" + afterMain},
		{"variation without a legal move between two others", "1. e4 (1. d4) ({v} 1. Ke5) {s} (1. c4) e5 *",
			"1. e4 ( 1. d4) {v} {(Ke5)} {s} ( 1. c4) 1... e5 *", "1 variation(s) with illegal moves" + afterMain},
		{"first variation without a legal move", "1. e4 $1 {a} ({v} 1. Ke5) {s} (1. c4) e5 *",
			"1. e4 $1 {a} {v} {(Ke5)} {s} ( 1. c4) 1... e5 *", "1 variation(s) with illegal moves" + afterMain},
		{"illegal moves in the main line and in two variations", "1. e4 (1. d4 Ke5) (1. c4 Ke6) e5 2. Ke4 *",
			"1. e4 ( 1. d4 {Ke5}) ( 1. c4 {Ke6}) 1... e5 {Ke4} *", "illegal move at ply 3: Ke4, 2 variation(s) with illegal moves" + afterMain},
		{"game that lost a move", "1. e4 e5 2. Xyz Nc6 3. d4 *", "1. e4 e5 {Nc6 d4} *", "illegal move at ply 3: Nc6" + afterMain},
		{"move of two knights to a square of a pawn", "1. Nf3 d5 2. e3 e5 3. Nd2 *", "1. Nf3 d5 2. e3 e5 {Nd2} *", "illegal move at ply 5: Nd2" + afterMain},
		{"move that two knights can make", "1. Nf3 d5 2. d3 e5 3. Nd2 Nc6 *", "1. Nf3 d5 2. d3 e5 {Nd2 Nc6} *", "ambiguous move at ply 5: Nd2" + afterMain},
		{"legal game", "1. e4 e5 (1... c5) 2. Nf3 *", "1. e4 e5 ( 1... c5) 2. Nf3 *", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, status := runForStatus(t, "--keepbroken", "-w", "1000", writeTestFile(t, "in.pgn", pgnGame("g", tt.moves)))

			if got := strings.Join(strings.Fields(moveText(stdout)), " "); got != tt.want || status != 0 {
				t.Errorf("status %d, moves = %q, want %q", status, got, tt.want)
			}
			if tt.message == "" && strings.Contains(stderr, "in.pgn") {
				t.Errorf("message for a legal game: %s", stderr)
			}
			if want := "in.pgn: game at line 1: " + tt.message + "\n"; tt.message != "" && !strings.Contains(stderr, want) {
				t.Errorf("no %q in the messages:\n%s", want, stderr)
			}
		})
	}
}

// The output of --keepbroken has only legal moves, so the program can read it again and
// changes nothing.
func TestKeepBrokenWritesLegalGames(t *testing.T) {
	broken := writeTestFile(t, "in.pgn",
		pgnGame("a", "1. e4 (1. d4 Ke5) ({v} 1. Ke5) e5 (1... c5 2. Nf3 (2. Ke5) d6) 2. Ke4 Ke5 *", `[Result "*"]`)+
			pgnGame("b", "1. e5 e5 1-0", `[Result "1-0"]`))
	first, _, _ := runForStatus(t, "-s", "--keepbroken", broken)

	second, stderr, _ := runForStatus(t, "--validate", "--keepbroken=false", writeTestFile(t, "kept.pgn", first))

	if want := "2 game(s) matched out of 2.\n"; second != first || stderr != want {
		t.Errorf("the second run changed the games or has a message\nfirst:\n%s\nsecond:\n%s\nmessages: %q, want %q", first, second, stderr, want)
	}
}

func TestOtherOptionsUseTheGameThatKeepBrokenShortened(t *testing.T) {
	input := writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 e5 2. Ke3 Nc6 1-0", `[Result "1-0"]`))
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"filter for the length", []string{"--exactply", "2"}, []string{"g"}},
		{"filter for the length of the damaged game", []string{"--exactply", "4"}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, _ := runForStatus(t, append(append([]string{"--keepbroken"}, tt.args...), input)...)
			if got := eventsIn(stdout); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("events = %q, want %q\nstderr: %s", got, tt.want, stderr)
			}
		})
	}

	stdout, _, _ := runForStatus(t, "--keepbroken", "--plycount", input)
	if got, want := tagsIn(stdout, "PlyCount", "Result"), []string{`Result "1-0"`, `PlyCount "2"`}; !reflect.DeepEqual(got, want) {
		t.Errorf("tags = %q, want %q", got, want)
	}
}

// The start position of this game is not known, so each move can be legal.
func TestKeepBrokenDoesNotChangeAGameWithAnInvalidStartPosition(t *testing.T) {
	const moves = "1. Ke2 Kd7 *"
	for _, fen := range []string{"4k3/8/8/8/8/8/4K3 w - - 0 1", "4kR2/8/8/8/8/8/8/4K3 w - - 0 1"} {
		if got := movesOf(t, pgnGame("g", moves, `[FEN "`+fen+`"]`), "--keepbroken"); got != moves {
			t.Errorf("FEN %s: moves = %q, want %q", fen, got, moves)
		}
	}
}

func TestKeepBrokenWithValidateIsAnError(t *testing.T) {
	stdout, stderr, status := runForStatus(t, "--keepbroken", "--validate", writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 *")))

	if status != 1 || stdout != "" || !strings.Contains(stderr, "-keepbroken cannot be used with -validate") {
		t.Errorf("status %d, stdout %q, stderr %q; want status 1 and a message about the two options", status, stdout, stderr)
	}
}

func TestReportOnlyNamesTheIllegalMoveOfABrokenGame(t *testing.T) {
	stdout, stderr, _ := runForStatus(t, "-r", "--keepbroken", writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 e5 2. Ke3 *")))

	if want := "in.pgn: game at line 1: illegal move at ply 3: Ke3\n"; stdout != "" || !strings.HasSuffix(stderr, want) {
		t.Errorf("stdout %q, stderr %q; want no output and the message %q", stdout, stderr, want)
	}
}

// The text of a move must show which piece moves if more than one piece can make it legally.
func TestValidateFindsAmbiguousMoves(t *testing.T) {
	tests := []struct {
		name, fen, move string
		ambiguous       bool
	}{
		{"two knights", "4k3/8/8/8/8/2N5/8/4K1N1 w - - 0 1", "Ne2", true},
		{"one of two knights in a pin", "4k3/8/8/8/1b6/2N5/8/4K1N1 w - - 0 1", "Ne2", false},
		{"first of three knights in a pin", "4k3/8/8/8/1b6/2N3N1/8/4K1N1 w - - 0 1", "Ne2", true},
		{"second of three knights in a pin", "4k3/8/8/8/1b6/2N5/8/2N1K1N1 w - - 0 1", "Ne2", true},
		{"last of three knights in a pin", "4k3/8/8/8/7b/2N3N1/8/2N1K3 w - - 0 1", "Ne2", true},
		{"two of three knights in a pin", "4k3/8/8/8/1b5b/2N3N1/8/4K1N1 w - - 0 1", "Ne2", false},
		{"file of the knight", "4k3/8/8/8/8/2N5/8/4K1N1 w - - 0 1", "Nge2", false},
		{"file with two knights", "4k3/8/8/8/8/2N5/8/2N1K3 w - - 0 1", "Nce2", true},
		{"rank of the knight", "4k3/8/8/8/8/2N5/8/2N1K3 w - - 0 1", "N1e2", false},
		{"square of the knight", "4k3/8/8/8/8/2N5/8/2N1K1N1 w - - 0 1", "Nc1e2", false},
		{"two black rooks", "r6r/4k3/8/8/8/8/8/4K3 b - - 0 1", "Rd8", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := writeTestFile(t, "in.pgn", pgnGame("g", tt.move+" *", `[FEN "`+tt.fen+`"]`))

			stdout, stderr, _ := runForStatus(t, "--validate", input)

			message := "in.pgn: skipping game at line 1: ambiguous move at ply 1: " + tt.move + "\n"
			if got := strings.Contains(stderr, message); got != tt.ambiguous || got == (len(eventsIn(stdout)) == 1) {
				t.Errorf("ambiguous: %t, want %t\nstdout: %s\nstderr: %s", got, tt.ambiguous, stdout, stderr)
			}
		})
	}
}

func TestNoBadResults(t *testing.T) {
	game := func(tag, moves string) string { return pgnGame("g", moves, `[Result "`+tag+`"]`) }
	tests := []struct {
		name string
		args []string
		pgn  string
		want string // the message, or empty if the output has the game
	}{
		{"same results", nil, game("1-0", "1. e4 1-0"), ""},
		{"unknown result after the moves", nil, game("1-0", "1. e4 *"), ""},
		{"no result after the moves", nil, game("1-0", "1. e4"), ""},
		{"no Result tag", nil, pgnGame("g", "1. e4 1-0"), ""},
		{"short form of a draw", nil, game("1/2", "1. e4 1/2-1/2"), ""},
		{"short form of a draw and another result", nil, game("1/2", "1. e4 1-0"), `the Result tag "1/2" and the result after the moves, 1-0, are not the same`},
		{"no moves", nil, game("1-0", "0-1"), ""},
		{"other result", nil, game("1-0", "1. e4 0-1"), `the Result tag "1-0" and the result after the moves, 0-1, are not the same`},
		{"unknown result in the tag", nil, game("*", "1. e4 1/2-1/2"), `the Result tag "*" and the result after the moves, 1/2-1/2, are not the same`},
		{"text that is not a result", nil, game("White", "1. e4 1-0"), `the Result tag "White" and the result after the moves, 1-0, are not the same`},
		{"corrected before the check", []string{"--fixresulttags"}, game("1-0", "1. e4 0-1"), ""},
		{"result after a move that is illegal", []string{"--keepbroken"}, game("1-0", "1. e4 Ke4 0-1"), `the Result tag "1-0" and the result after the moves, 0-1, are not the same`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, status := runForStatus(t, append(append([]string{"--nobadresults"}, tt.args...), writeTestFile(t, "in.pgn", tt.pgn))...)

			if keeps := len(eventsIn(stdout)) == 1; keeps != (tt.want == "") || status != 0 {
				t.Errorf("status %d, the output has the game: %t\nstderr: %s", status, keeps, stderr)
			}
			if want := "in.pgn: skipping game at line 1: " + tt.want + "\n"; tt.want != "" && !strings.Contains(stderr, want) {
				t.Errorf("no %q in the messages:\n%s", want, stderr)
			}
		})
	}
}

func TestNullMovesInTheMainLine(t *testing.T) {
	const message = "Null move (--) on line 10 is not in a variation; use -allownullmoves to accept it."
	roster := []string{`[Site "a"]`, `[Date "2024.01.02"]`, `[Round "1"]`, `[White "b"]`, `[Black "c"]`, `[Result "*"]`}
	mainLine := pgnGame("g", "1. e4\n--\n2. d4 *", roster...)
	variation := pgnGame("g", "1. e4 e5 (1... -- 2. d4) *")
	tests := []struct {
		name        string
		args        []string
		pgn         string
		wantGame    bool
		wantMessage string
	}{
		{"default", nil, mainLine, true, message},
		{"with the option", []string{"--allownullmoves"}, mainLine, true, ""},
		{"strict", []string{"--strict"}, mainLine, false, message},
		{"strict with the option", []string{"--strict", "--allownullmoves"}, mainLine, true, ""},
		{"validate", []string{"--validate"}, mainLine, false, "skipping game at line 1: null move at ply 2"},
		{"validate with the option", []string{"--validate", "--allownullmoves"}, mainLine, true, ""},
		{"validate with a null move in a variation", []string{"--validate"}, variation, true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, _ := runForStatus(t, append(tt.args, writeTestFile(t, "in.pgn", tt.pgn))...)

			if got := len(eventsIn(stdout)) == 1; got != tt.wantGame {
				t.Errorf("the output has the game: %t, want %t\nstderr: %s", got, tt.wantGame, stderr)
			}
			if tt.wantMessage == "" && strings.Contains(strings.ToLower(stderr), "null move") {
				t.Errorf("message about a null move: %s", stderr)
			}
			if !strings.Contains(stderr, tt.wantMessage) {
				t.Errorf("no %q in the messages:\n%s", tt.wantMessage, stderr)
			}
		})
	}
}

// FIDE rule 5.2.2: a game is drawn when no sequence of legal moves can lead to mate. With two
// knights, or with a piece on each side, a mate is possible, so a player can win on time.
func TestFixResultTagsForInsufficientMaterial(t *testing.T) {
	tests := []struct{ name, fen, variant, want string }{
		{"two kings", "8/8/4k3/8/8/4K3/8/8 w - - 0 1", "", "1/2-1/2"},
		{"bishop", "8/8/4k3/8/8/4K3/5B2/8 w - - 0 1", "", "1/2-1/2"},
		{"black knight", "8/5n2/4k3/8/8/4K3/8/8 w - - 0 1", "", "1/2-1/2"},
		{"bishops on squares of one color", "8/5b2/4k3/8/8/4K3/4B3/8 w - - 0 1", "", "1/2-1/2"},
		{"bishops on squares of different colors", "8/5b2/4k3/8/8/4K3/5B2/8 w - - 0 1", "", "1-0"},
		{"knight on each side", "8/5n2/4k3/8/8/4K3/5N2/8 w - - 0 1", "", "1-0"},
		{"two knights", "8/8/4k3/8/8/4K3/4NN2/8 w - - 0 1", "", "1-0"},
		{"pawn", "8/8/4k3/8/8/4K3/5P2/8 w - - 0 1", "", "1-0"},
		{"start from another position", "8/8/4k3/8/8/4K3/8/8 w - - 0 1", "From Position", "1/2-1/2"},
		{"standard chess", "8/8/4k3/8/8/4K3/8/8 w - - 0 1", "Standard", "1/2-1/2"},
		{"another name of standard chess", "8/8/4k3/8/8/4K3/8/8 w - - 0 1", "normal", "1/2-1/2"},
		{"Chess960", "8/8/4k3/8/8/4K3/8/8 w - - 0 1", "Chess960", "1/2-1/2"},
		{"rules that permit a win without mate", "8/8/4k3/8/8/4K3/8/8 w - - 0 1", "King of the Hill", "1-0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tags := []string{`[FEN "` + tt.fen + `"]`, `[Result "1-0"]`}
			if tt.variant != "" {
				tags = append(tags, `[Variant "`+tt.variant+`"]`)
			}
			input := writeTestFile(t, "in.pgn", pgnGame("g", "1. Kd3 1-0", tags...))
			stdout, stderr, _ := runForStatus(t, "-s", "--fixresulttags", input)

			got := append(tagsIn(stdout, "Result"), moveText(stdout))
			if want := []string{`Result "` + tt.want + `"`, "1. Kd3 " + tt.want}; !reflect.DeepEqual(got, want) {
				t.Errorf("results = %q, want %q\nstderr: %s", got, want, stderr)
			}
		})
	}
}

func TestStartPositionWithTheWrongSideToMove(t *testing.T) {
	const problem = "the side that is not to move is in check"
	tests := []struct {
		name, fen string
		wrong     bool
	}{
		{"black king attacked and White to move", "5k2/8/8/8/8/8/8/4KR2 w - - 0 1", true},
		{"white king attacked and Black to move", "5kr1/8/8/8/8/8/8/6K1 b - - 0 1", true},
		{"the side to move is in check", "5k2/8/8/8/8/8/8/4KR2 b - - 0 1", false},
		{"no check", "4k3/8/8/8/8/8/8/4KR2 w - - 0 1", false},
		{"no black king", "8/8/8/8/8/8/8/4KR2 w - - 0 1", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := writeTestFile(t, "in.pgn", pgnGame("g", "1. Ke2 *", `[FEN "`+tt.fen+`"]`))
			wantMessage := "in.pgn: game 1: invalid FEN tag: \"" + tt.fen + "\": " + problem + "\n"

			stdout, stderr, _ := runForStatus(t, input)
			if len(eventsIn(stdout)) != 1 || strings.Contains(stderr, problem) != tt.wrong || (tt.wrong && !strings.Contains(stderr, wantMessage)) {
				t.Errorf("output %q, messages %q; want the game, and the message %q: %t", stdout, stderr, wantMessage, tt.wrong)
			}
			_, stderr, _ = runForStatus(t, "--validate", input)
			if skipped := strings.Contains(stderr, "skipping game at line 1: invalid FEN: \""+tt.fen+"\": "+problem+"\n"); skipped != tt.wrong {
				t.Errorf("-validate skips the game: %t, want %t\nstderr: %s", skipped, tt.wrong, stderr)
			}
		})
	}
}

// The C version of pgn-extract also adds the SetUp tag.
func TestSetUpTag(t *testing.T) {
	const (
		fen     = `[FEN "4k3/8/8/8/8/8/8/4K3 w - - 0 1"]`
		badFEN  = `[FEN "4k3/8/8/8/8/8/4K3 w - - 0 1"]`
		message = "in.pgn: game 1: SetUp tag without a FEN tag, using the standard initial position\n"
	)
	tests := []struct {
		name        string
		tags        []string
		want        []string
		isSetUp     bool
		wantMessage bool
	}{
		{"FEN without SetUp", []string{fen}, []string{`SetUp "1"`}, true, false},
		{"both tags", []string{fen, `[SetUp "1"]`}, []string{`SetUp "1"`}, true, false},
		{"other value stays", []string{fen, `[SetUp "0"]`}, []string{`SetUp "0"`}, true, false},
		{"invalid FEN", []string{badFEN}, []string{}, false, false},
		{"no FEN", nil, []string{}, false, false},
		{"SetUp without FEN", []string{`[SetUp "1"]`}, []string{`SetUp "1"`}, true, true},
		{"usual start position", []string{`[SetUp "0"]`}, []string{`SetUp "0"`}, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := writeTestFile(t, "in.pgn", pgnGame("g", "*", tt.tags...))

			stdout, stderr, _ := runForStatus(t, input)
			if got := tagsIn(stdout, "SetUp"); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("tags = %q, want %q", got, tt.want)
			}
			if got := strings.Contains(stderr, message); got != tt.wantMessage {
				t.Errorf("message about the missing FEN tag: %t, want %t\nstderr: %s", got, tt.wantMessage, stderr)
			}
			only, _, _ := runForStatus(t, "--onlysetuptags", input)
			without, _, _ := runForStatus(t, "--nosetuptags", input)
			if inOnly, inWithout := len(eventsIn(only)) == 1, len(eventsIn(without)) == 1; inOnly != tt.isSetUp || inWithout == tt.isSetUp {
				t.Errorf("found by -onlysetuptags: %t, by -nosetuptags: %t; want %t and %t", inOnly, inWithout, tt.isSetUp, !tt.isSetUp)
			}
		})
	}
}
