package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Positions of the tests. python-chess gives the same FEN texts, hash codes and evaluations.
const (
	fenE4   = "rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b KQkq e3 0 1"
	fenE4E5 = "rnbqkbnr/pppp1ppp/8/4p3/4P3/8/PPPP1PPP/RNBQKBNR w KQkq e6 0 2"
	fenD4   = "rnbqkbnr/pppppppp/8/8/3P4/8/PPP1PPPP/RNBQKBNR b KQkq d3 0 1"
	fenD4D5 = "rnbqkbnr/ppp1pppp/8/3p4/3P4/8/PPP1PPPP/RNBQKBNR w KQkq d6 0 2"
	fenOpen = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
)

// movesOf runs the program on one game and returns the moves of the output, with single spaces.
func movesOf(t *testing.T, game string, args ...string) string {
	t.Helper()
	args = append(append([]string{"-s", "-w", "1000"}, args...), writeTestFile(t, "in.pgn", game))
	stdout, stderr, status := runForStatus(t, args...)
	if status != 0 {
		t.Fatalf("status %d: %s", status, stderr)
	}
	return strings.Join(strings.Fields(moveText(stdout)), " ")
}

func TestCommentsForPositions(t *testing.T) {
	const line = "1. e4 {a} (1. d4 {b} d5) {c} e5 *"
	tests := []struct {
		name string
		args []string
		pgn  string
		want string
	}{
		{"FEN after each move, also in variations", []string{"--fencomments"}, line,
			"1. e4 {a} {" + fenE4 + "} ( 1. d4 {b} {" + fenD4 + "} 1... d5 {" + fenD4D5 + "}) {c} 1... e5 {" + fenE4E5 + "} *"},
		{"hash code after each move, also in variations", []string{"--hashcomments"}, line,
			"1. e4 {a} {823c9b50fd114196} ( 1. d4 {b} {830eb9b20758d1de} 1... d5 {06649ba69b8c9ff8}) {c} 1... e5 {0844931a6ef4b9a0} *"},
		{"all comments for a move", []string{"--hashcomments", "--fencomments", "--evaluation"}, "1. e4 $1 {nag} {a} *",
			"1. e4 $1 {nag} {a} {1.00} {" + fenE4 + "} {823c9b50fd114196} *"},
		{"no comment after an illegal move, because its position is not known", []string{"--fencomments", "--evaluation", "--hashcomments", "-F"},
			"1. e4 Ke4 2. d4 *", "1. e4 {1.00} {" + fenE4 + "} {823c9b50fd114196} 1... Ke4 2. d4 *"},

		{"final position", []string{"-F"}, "1. e4 e5 *", `1. e4 e5 {"` + fenE4E5 + `"} *`},
		{"final position after the comments and variations", []string{"-F"}, "1. e4 {a} (1. d4 d5) {c} 1-0", `1. e4 {a} ( 1. d4 d5) {c} {"` + fenE4 + `"} 1-0`},
		{"final position without the comments of the game", []string{"-F", "-C"}, "1. e4 {a} e5 {b} *", `1. e4 e5 {"` + fenE4E5 + `"} *`},
		{"final position without a result", []string{"-F", "--noresults"}, "1. e4 *", `1. e4 {"` + fenE4 + `"}`},
		{"final position of a game without moves", []string{"-F"}, "{a} *", "{a} *"},
		{"final position after the last of the other comments", []string{"-F", "--hashcomments"}, "1. e4 *", `1. e4 {823c9b50fd114196} {"` + fenE4 + `"} *`},
		{"the last -F counts", []string{"-F=here", "-F"}, "1. e4 {here} *", `1. e4 {here} {"` + fenE4 + `"} *`},
		{"final position is already there", []string{"-F", "--fencomments"}, "1. e4 *", "1. e4 {" + fenE4 + "} *"},
		{"final position of a shortened game", []string{"-F", "--plylimit", "1"}, "1. e4 e5 *", `1. e4 {"` + fenE4 + `"} *`},

		{"format of the final position", []string{"-F", "--fencommentformat", "[%%fen %s] 100%%"}, "1. e4 *", "1. e4 {[%fen " + fenE4 + "] 100%} *"},
		{"format of all positions", []string{"--fencomments", "--fencommentformat", "<%s>"}, "1. e4 *", "1. e4 {<" + fenE4 + ">} *"},
		{"format of replaced comments", []string{"-F=here", "--fencommentformat", "<%s>"}, "1. e4 {here} *", "1. e4 {<" + fenE4 + ">} *"},

		{"replaced comment after a move", []string{"-F=here"}, "1. e4 {here} e5 {there} *", "1. e4 {" + fenE4 + "} 1... e5 {there} *"},
		{"replaced comment before the first move", []string{"-F=here"}, "{here} 1. e4 *", "{" + fenOpen + "} 1. e4 *"},
		{"replaced comment after a NAG", []string{"-F=here"}, "1. e4 $1 {here} *", "1. e4 $1 {" + fenE4 + "} *"},
		{"replaced comments in a variation and after it", []string{"-F=here"}, "1. e4 ({here} 1. d4 {here} d5) {here} *",
			"1. e4 ({" + fenOpen + "} 1. d4 {" + fenD4 + "} 1... d5) {" + fenE4 + "} *"},
		{"all equal comments are replaced, and no other", []string{"-F=put it here"}, "1. e4 {put it here} {put it} {put it here} {Put it here} *",
			"1. e4 {" + fenE4 + "} {put it} {" + fenE4 + "} {Put it here} *"},
		{"spaces and line breaks in the text", []string{"-F= put  it here "}, "1. e4 {put it\nhere} *", "1. e4 {" + fenE4 + "} *"},
		{"comment after an illegal move is not replaced", []string{"-F=here"}, "1. e4 {here} Ke4 {here} 2. d4 {here} *",
			"1. e4 {" + fenE4 + "} 1... Ke4 {here} 2. d4 {here} *"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := movesOf(t, pgnGame("g", tt.pgn), tt.args...); got != tt.want {
				t.Errorf("moves:\n got %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestFinalPositionOfEachSplitVariation(t *testing.T) {
	stdout, _, _ := runForStatus(t, "-s", "--notags", "-w", "1000", "-F", "--splitvariants", writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 (1. d4) e5 *")))

	want := "\n1. e4 e5 {\"" + fenE4E5 + "\"} *\n\n\n1. d4 {\"" + fenD4 + "\"} *\n\n"
	if stdout != want {
		t.Errorf("output:\n got %q\nwant %q", stdout, want)
	}
}

// Shannon's evaluation: the values of the pieces (1, 3, 3, 5, 9), and 0.1 for each legal move of
// White, minus the same for Black. The numbers of moves are from python-chess.
func TestEvaluation(t *testing.T) {
	tests := []struct{ name, fen, moves, want string }{
		{"pieces and moves", "", "1. e4 d5 2. exd5 Qxd5 3. Nc3 *", "1. e4 {1.00} 1... d5 {0.20} 2. exd5 {1.20} 2... Qxd5 {-1.80} 3. Nc3 {-1.50} *"},
		{"variations from the same position", "", "1. e4 (1. d4 d5) (1. d4 e5) *",
			"1. e4 {1.00} ( 1. d4 {0.80} 1... d5 {0.00}) ( 1. d4 {0.80} 1... e5 {-0.20}) *"},
		{"knight", "4k3/8/8/8/8/8/8/4KN2 b - - 0 1", "1... Kd7 *", "1... Kd7 {3.00} *"},
		{"bishop", "4k3/8/8/8/8/8/8/4KB2 b - - 0 1", "1... Kd7 *", "1... Kd7 {3.30} *"},
		{"mate leaves no moves", "", "1. f3 e5 2. g4 Qh4# *", "1. f3 {-0.10} 1... e5 {-1.10} 2. g4 {-1.00} 2... Qh4# {-3.90} *"},
		{"a promotion counts as one move", "4k3/P7/8/8/8/8/8/4K2R w K - 0 1", "1. O-O Kd7 2. a8=Q *", "1. O-O {7.40} 1... Kd7 {6.90} 2. a8=Q {17.30} *"},
		{"castling to the kingside counts as a move", "4k3/8/8/8/8/8/8/R3K2R w KQ - 0 1", "1. Ra2 Kd7 *", "1. Ra2 {12.40} 1... Kd7 {12.10} *"},
		{"castling to the queenside counts as a move", "4k3/8/8/8/8/8/8/R3K3 b Q - 0 1", "1... Kd7 *", "1... Kd7 {5.80} *"},
		{"no castling without the right", "4k3/8/8/8/8/8/8/R3K3 b - - 0 1", "1... Kd7 *", "1... Kd7 {5.70} *"},
		{"only the opponent can capture en passant", "4k3/8/8/8/5p2/8/4P3/4K3 w - - 0 1", "1. e4 fxe3 *", "1. e4 {-0.10} 1... fxe3 {-1.30} *"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var tags []string
			if tt.fen != "" {
				tags = []string{`[FEN "` + tt.fen + `"]`}
			}
			if got := movesOf(t, pgnGame("g", tt.moves, tags...), "--evaluation", "-C"); got != tt.want {
				t.Errorf("moves:\n got %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestJSONPositions(t *testing.T) {
	stdout, _, _ := runForStatus(t, "-s", "-J", "-F", "--fencomments", "--hashcomments", "--evaluation", "--fencommentformat", "<%s>",
		writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 (1. d4) e5 *")+pgnGame("no moves", "*")))

	games := decodeJSON(t, stdout).Games
	type position struct {
		FEN, Hash  string
		Evaluation json.Number
	}
	inVariation := games[0].Moves[0].Variations[0][0]
	got := []position{
		{games[0].Moves[0].FEN, games[0].Moves[0].Hash, games[0].Moves[0].Evaluation},
		{games[0].Moves[1].FEN, games[0].Moves[1].Hash, games[0].Moves[1].Evaluation},
		{inVariation.FEN, inVariation.Hash, inVariation.Evaluation},
	}
	want := []position{{fenE4, "823c9b50fd114196", "1.00"}, {fenE4E5, "0844931a6ef4b9a0", "0.00"}, {fenD4, "830eb9b20758d1de", "0.80"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("positions:\n got %v\nwant %v", got, want)
	}
	if got, want := []string{games[0].FinalFEN, games[1].FinalFEN}, []string{fenE4E5, ""}; !reflect.DeepEqual(got, want) {
		t.Errorf("final positions = %q, want %q", got, want)
	}
}

func TestJSONHasPositionsOnlyWithAnOption(t *testing.T) {
	stdout, _, _ := runForStatus(t, "-s", "-J", writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 e5 *")))

	doc := decodeJSON(t, stdout)
	want := []jsonMove{{MoveNumber: 1, SAN: "e4", UCI: "e2e4", Piece: "pawn"}, {SAN: "e5", UCI: "e7e5", Piece: "pawn"}}
	if got := doc.Games[0].Moves; !reflect.DeepEqual(got, want) || doc.Games[0].FinalFEN != "" {
		t.Errorf("moves = %+v, final position %q; want %+v and no position", got, doc.Games[0].FinalFEN, want)
	}
}

func TestJSONHasNoPositionAfterAnIllegalMove(t *testing.T) {
	stdout, _, _ := runForStatus(t, "-s", "-J", "-F", "--fencomments", "--hashcomments", "--evaluation",
		writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 Ke4 2. d4 *")))

	game := decodeJSON(t, stdout).Games[0]
	for _, move := range game.Moves[1:] {
		if move.FEN != "" || move.Hash != "" || move.Evaluation != "" {
			t.Errorf("%s has the position %q, the hash code %q and the evaluation %q, want nothing", move.SAN, move.FEN, move.Hash, move.Evaluation)
		}
	}
	if game.Moves[0].FEN != fenE4 || game.FinalFEN != "" {
		t.Errorf("first position %q and final position %q, want %q and nothing", game.Moves[0].FEN, game.FinalFEN, fenE4)
	}
}

func TestInvalidPositionCommentOptions(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"replaced comments and all positions", []string{"-F=here", "--fencomments"}, "-F=here cannot be used with -fencomments"},
		{"format without a comment", []string{"--fencommentformat", "<%s>"}, "-fencommentformat needs -F or -fencomments"},
		{"format without the FEN", []string{"-F", "--fencommentformat", "fen"}, `invalid -fencommentformat "fen"`},
		{"format with two FENs", []string{"-F", "--fencommentformat", "%s %s"}, `invalid -fencommentformat "%s %s"`},
		{"format with another verb", []string{"-F", "--fencommentformat", "%s %d"}, `invalid -fencommentformat "%s %d"`},
		{"format with a single percent sign at the end", []string{"-F", "--fencommentformat", "%s 5%"}, `invalid -fencommentformat "%s 5%"`},
		{"format with a brace", []string{"-F", "--fencommentformat", "%s}"}, `invalid -fencommentformat "%s}"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "out.pgn")

			_, stderr, status := runForStatus(t, append(tt.args, "-o", output, writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 *")))...)

			if status != 1 || !strings.Contains(stderr, tt.want) {
				t.Errorf("status %d, stderr %q; want status 1 and %q", status, stderr, tt.want)
			}
			if _, err := os.Stat(output); err == nil {
				t.Error("the program made an output file")
			}
		})
	}
}

func TestReplacedCommentsNeedAText(t *testing.T) {
	stdout, stderr, status := runForStatus(t, "-F= ", writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 *")))

	if status != 2 || stdout != "" || !strings.Contains(stderr, "for -F: the text of the comments is empty") {
		t.Errorf("status %d, stdout %q, stderr %q; want status 2 and a message about the empty text", status, stdout, stderr)
	}
}

// PGN standard, section 8.2.2.2: a black move has a number after a comment or a variation.
func TestNumberBeforeABlackMove(t *testing.T) {
	tests := []struct {
		name string
		args []string
		pgn  string
		want string
	}{
		{"after a comment", nil, "1. e4 {a} e5 2. Nf3 Nc6 *", "1. e4 {a} 1... e5 2. Nf3 Nc6 *"},
		{"after a variation", nil, "1. e4 (1. d4) e5 *", "1. e4 ( 1. d4) 1... e5 *"},
		{"after a comment of a NAG", nil, "1. e4 $1 {a} e5 *", "1. e4 $1 {a} 1... e5 *"},
		{"not after a NAG", nil, "1. e4 $1 e5 *", "1. e4 $1 e5 *"},
		{"in a variation", nil, "1. e4 e5 (1... c5 2. Nf3 {a} d6 3. d4 cxd4) 2. Nf3 *", "1. e4 e5 ( 1... c5 2. Nf3 {a} 2... d6 3. d4 cxd4) 2. Nf3 *"},
		{"not after a removed comment", []string{"-C"}, "1. e4 {a} e5 *", "1. e4 e5 *"},
		{"not after a removed variation", []string{"-V"}, "1. e4 (1. d4) e5 *", "1. e4 e5 *"},
		{"not after a clock that the output leaves out", []string{"--noclocks"}, "1. e4 {[%clk 0:03:00]} e5 *", "1. e4 e5 *"},
		{"not without move numbers", []string{"--nomovenumbers"}, "1. e4 {a} e5 *", "e4 {a} e5 *"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := movesOf(t, pgnGame("g", tt.pgn), tt.args...); got != tt.want {
				t.Errorf("moves:\n got %s\nwant %s", got, tt.want)
			}
		})
	}
}

// The comment after a variation belongs to the moves that contain the variation.
func TestCommentAfterAVariationStaysWithoutTheVariation(t *testing.T) {
	game := pgnGame("g", "1. e4 (1. d4 {b}) {a} e5 *")

	if got, want := movesOf(t, game, "-V"), "1. e4 {a} 1... e5 *"; got != want {
		t.Errorf("moves = %q, want %q", got, want)
	}

	stdout, _, _ := runForStatus(t, "-s", "-J", "-V", writeTestFile(t, "in.pgn", game))
	if got, want := decodeJSON(t, stdout).Games[0].Moves[0].Comments, []string{"a"}; !reflect.DeepEqual(got, want) {
		t.Errorf("JSON comments = %q, want %q", got, want)
	}
}

// The options --nofauxep and --chess960 apply to each FEN that the program writes.
func TestFENFormInAllOutputs(t *testing.T) {
	const (
		e4     = "rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b HAha - 0 1"
		start  = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w HAha - "
		opened = "1. e4 {here} e5 *"
	)
	tests := []struct {
		name  string
		moves string
		args  []string
		want  string
	}{
		{"final position", opened, []string{"-F", "--plylimit", "1"}, `1. e4 {here} {"` + e4 + `"} *`},
		{"position after a move", opened, []string{"--fencomments"}, "1. e4 {here} {" + e4 + "} 1... e5"},
		{"replaced comment", opened, []string{"-F=here"}, "1. e4 {" + e4 + "} 1... e5"},
		{"mark at a position", opened, []string{"--markmatches", "FEN", "-Tf", "*/*/*/*/????P???/*/*/*"}, "1. e4 {here} {" + e4 + "} 1... e5"},
		{"mark at a number of pieces", opened, []string{"--markmatches", "FEN", "--piececount", "32"}, "{" + start + "0 1} 1. e4"},
		{"mark at a repeated position", "1. Nf3 Nf6 2. Ng1 Ng8 3. Nf3 Nf6 4. Ng1 Ng8 *", []string{"--markmatches", "FEN", "--repetition"}, "4. Ng1 Ng8 {" + start + "8 5} *"},
		{"FEN tag", opened, []string{"--dropply", "1"}, `[FEN "` + e4 + `"]`},
		{"FEN output", opened, []string{"-W", "fen"}, "\n" + e4 + "\n"},
		{"EPD output", opened, []string{"-W", "epd"}, "\n" + strings.TrimSuffix(e4, " 0 1") + "\n"},
		{"JSON position after a move", opened, []string{"-J", "--fencomments"}, `"fen": "` + e4 + `"`},
		{"JSON final position", opened, []string{"-J", "-F", "--plylimit", "1"}, `"finalFEN": "` + e4 + `"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"-s", "-w", "1000", "--nofauxep", "--chess960"}, tt.args...)
			stdout, _, _ := runForStatus(t, append(args, writeTestFile(t, "in.pgn", pgnGame("g", tt.moves)))...)
			if !strings.Contains(stdout, tt.want) {
				t.Errorf("no %q in the output:\n%s", tt.want, stdout)
			}
		})
	}
}

// finalEPD returns the position after the moves, as the output -W epd gives it.
func finalEPD(t *testing.T, fen, moves string, args ...string) string {
	t.Helper()
	input := writeTestFile(t, "in.pgn", pgnGame("g", moves+" *", `[FEN "`+fen+`"]`))
	stdout, _, _ := runForStatus(t, append(append([]string{"-s", "-W", "epd"}, args...), input)...)
	positions := strings.Split(strings.TrimSpace(stdout), "\n")
	return positions[len(positions)-1]
}

// python-chess finds the same en passant squares.
func TestEnPassantSquareWithoutALegalCapture(t *testing.T) {
	tests := []struct{ name, fen, move, want string }{
		{"no pawn", "4k3/8/8/8/8/8/4P3/4K3 w - - 0 1", "1. e4", "4k3/8/8/8/4P3/8/8/4K3 b - -"},
		{"pawn on the left", "4k3/8/8/8/3p4/8/4P3/4K3 w - - 0 1", "1. e4", "4k3/8/8/8/3pP3/8/8/4K3 b - e3"},
		{"pawn on the right", "4k3/8/8/8/5p2/8/4P3/4K3 w - - 0 1", "1. e4", "4k3/8/8/8/4Pp2/8/8/4K3 b - e3"},
		{"white pawn", "4k3/3p4/8/4P3/8/8/8/4K3 b - - 0 1", "1... d5", "4k3/8/8/3pP3/8/8/8/4K3 w - d6"},
		{"other piece", "4k3/8/8/8/3n4/8/4P3/4K3 w - - 0 1", "1. e4", "4k3/8/8/8/3nP3/8/8/4K3 b - -"},
		{"own pawn", "4k3/8/8/8/3P4/8/4P3/4K3 w - - 0 1", "1. e4", "4k3/8/8/8/3PP3/8/8/4K3 b - -"},
		{"a file", "4k3/8/8/8/1p6/8/P7/4K3 w - - 0 1", "1. a4", "4k3/8/8/8/Pp6/8/8/4K3 b - a3"},
		{"h file", "4k3/8/8/8/6p1/8/7P/4K3 w - - 0 1", "1. h4", "4k3/8/8/8/6pP/8/8/4K3 b - h3"},
		{"pawn on the other side of the board", "4k3/8/8/8/p7/8/7P/4K3 w - - 0 1", "1. h4", "4k3/8/8/8/p6P/8/8/4K3 b - -"},
		{"capture opens the file of the king", "4k3/8/8/8/4p3/8/3P4/3KR3 w - - 0 1", "1. d4", "4k3/8/8/8/3Pp3/8/8/3KR3 b - -"},
		{"capture opens the rank of the king", "4k3/4p3/8/K2P3r/8/8/8/8 b - - 0 1", "1... e5", "4k3/8/8/K2Pp2r/8/8/8/8 w - -"},
		{"one of two pawns can capture", "4k3/8/8/8/2p1p3/8/3P4/3KR3 w - - 0 1", "1. d4", "4k3/8/8/8/2pPp3/8/8/3KR3 b - d3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := finalEPD(t, tt.fen, tt.move, "--nofauxep"); got != tt.want {
				t.Errorf("position = %q, want %q", got, tt.want)
			}
		})
	}
}

// Shredder-FEN names the files of the rooks: https://www.chessprogramming.org/Forsyth-Edwards_Notation#Shredder-FEN
func TestCastlingRightsWithRookFiles(t *testing.T) {
	tests := []struct{ name, fen, want string }{
		{"usual squares", "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1", "HAha"},
		{"one right for each side", "r3k2r/8/8/8/8/8/8/R3K2R w Qk - 0 1", "Ah"},
		{"no rights", "r3k2r/8/8/8/8/8/8/R3K2R w - - 0 1", "-"},
		{"Chess960 squares", "1r2k1r1/8/8/8/8/8/8/1R2K1R1 w KQkq - 0 1", "GBgb"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			position := finalEPD(t, tt.fen, "", "--chess960")
			if got := strings.Fields(position)[2]; got != tt.want {
				t.Errorf("castling rights in %q = %q, want %q", position, got, tt.want)
			}
		})
	}
}

func TestAddCastlingRightsToAFENTag(t *testing.T) {
	const allRooks = "r3k2r/8/8/8/8/8/8/R3K2R w - - 3 9"
	tests := []struct {
		name, fen string
		tags      []string
		want      string // the tags that belong to the start position
	}{
		{"kings and rooks on their squares", allRooks, nil, `[FEN "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 3 9"] [SetUp "1"]`},
		{"one rook for each side", "4k2r/8/8/8/8/8/8/R3K3 b - - 0 1", nil, `[FEN "4k2r/8/8/8/8/8/8/R3K3 b Qk - 0 1"] [SetUp "1"]`},
		{"other rook for each side", "r3k3/8/8/8/8/8/8/4K2R b - - 0 1", nil, `[FEN "r3k3/8/8/8/8/8/8/4K2R b Kq - 0 1"] [SetUp "1"]`},
		{"white king on another square", "r3k2r/8/8/8/8/8/8/R2K3R w - - 0 1", nil, `[FEN "r3k2r/8/8/8/8/8/8/R2K3R w kq - 0 1"] [SetUp "1"]`},
		{"black king on another square", "r2k3r/8/8/8/8/8/8/R3K2R w - - 0 1", nil, `[FEN "r2k3r/8/8/8/8/8/8/R3K2R w KQ - 0 1"] [SetUp "1"]`},
		{"rooks of the other side in the corners", "R3k2R/8/8/8/8/8/8/r3K2r w - - 0 1", nil, `[FEN "R3k2R/8/8/8/8/8/8/r3K2r w - - 0 1"]`},
		{"FEN with a castling right", "r3k2r/8/8/8/8/8/8/R3K2R w q - 0 1", nil, `[FEN "r3k2r/8/8/8/8/8/8/R3K2R w q - 0 1"]`},
		{"game of a variant", allRooks, []string{`[Variant "Atomic"]`}, `[FEN "` + allRooks + `"] [Variant "Atomic"]`},
		{"existing SetUp tag", allRooks, []string{`[SetUp "1"]`}, `[FEN "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 3 9"] [SetUp "1"]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			roster := writeTestFile(t, "tags.txt", "FEN\nSetUp\nVariant\n")
			input := writeTestFile(t, "in.pgn", pgnGame("g", "*", append(tt.tags, `[FEN "`+tt.fen+`"]`)...))

			stdout, _, _ := runForStatus(t, "-s", "--addfencastling", "-R", roster, "--xroster", input)

			tags, _, _ := strings.Cut(stdout, "\n\n")
			if got := strings.ReplaceAll(tags, "\n", " "); got != tt.want {
				t.Errorf("tags = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestAddCastlingRightsWithRookFiles(t *testing.T) {
	input := writeTestFile(t, "in.pgn", pgnGame("g", "*", `[FEN "r3k2r/8/8/8/8/8/8/R3K2R w - - 3 9"]`))

	stdout, _, _ := runForStatus(t, "-s", "--addfencastling", "--chess960", input)

	if want := `[FEN "r3k2r/8/8/8/8/8/8/R3K2R w HAha - 3 9"]`; !strings.Contains(stdout, want) {
		t.Errorf("no %s in the output:\n%s", want, stdout)
	}
}

func TestAddedCastlingRightsMakeCastlingLegal(t *testing.T) {
	input := writeTestFile(t, "in.pgn", pgnGame("g", "1. O-O O-O-O *", `[FEN "r3k2r/8/8/8/8/8/8/R3K2R w - - 0 1"]`))

	without, _, _ := runForStatus(t, "-s", "--validate", input)
	with, _, _ := runForStatus(t, "-s", "--validate", "--addfencastling", input)

	if got := [][]string{eventsIn(without), eventsIn(with)}; !reflect.DeepEqual(got, [][]string{{}, {"g"}}) {
		t.Errorf("legal games without and with the option = %q, want none and g", got)
	}
}

func TestAddCastlingRightsAlsoInTheCheckFile(t *testing.T) {
	old := pgnGame("old", "1. Ke2 Ke7 *", `[FEN "r3k2r/8/8/8/8/8/8/R3K2R w - - 0 1"]`)

	stdout, _, _ := runForStatus(t, "-s", "-D", "--addfencastling", "-c", writeTestFile(t, "check.pgn", old),
		writeTestFile(t, "in.pgn", old+pgnGame("new", "1. e4 *")))

	if got, want := eventsIn(stdout), []string{"new"}; !reflect.DeepEqual(got, want) {
		t.Errorf("games = %q, want %q", got, want)
	}
}

func TestNoCastlingRightsForAGameWithoutAFEN(t *testing.T) {
	stdout, _, _ := runForStatus(t, "-s", "--addfencastling", writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 *")))

	if !strings.Contains(stdout, "1. e4 *") || strings.Contains(stdout, "FEN") {
		t.Errorf("want 1. e4 without a FEN tag in the output:\n%s", stdout)
	}
}
