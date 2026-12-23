package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// These tests run the real program, so they check what a user of the command
// line sees. Expected values come from the rules of chess, the PGN standard,
// or the documentation in README.md and docs/.

var eventTag = regexp.MustCompile(`\[Event "([^"]*)"\]`)

// eventsIn returns the Event tag of each game in PGN output, in order.
func eventsIn(pgn string) []string {
	matches := eventTag.FindAllStringSubmatch(pgn, -1)
	events := make([]string, 0, len(matches))
	for _, match := range matches {
		events = append(events, match[1])
	}
	return events
}

// pgnGame returns a game with an Event tag, the given extra tag lines and moves.
func pgnGame(event, moves string, tags ...string) string {
	header := append([]string{`[Event "` + event + `"]`}, tags...)
	return strings.Join(header, "\n") + "\n\n" + moves + "\n\n"
}

// writeTestFile writes content to a file in a new temporary directory.
func writeTestFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// runForStatus runs the program and also returns its exit status.
func runForStatus(t *testing.T, args ...string) (stdout, stderr string, status int) {
	t.Helper()
	var outBuf, errBuf bytes.Buffer
	cmd := exec.Command(buildTestBinary(t), args...) //nolint:gosec,noctx // G204: test runs the built binary
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("cannot run the program: %v", err)
	}
	return outBuf.String(), errBuf.String(), cmd.ProcessState.ExitCode()
}

// moveText returns the output after the tag section of a single game.
func moveText(pgn string) string {
	_, moves, _ := strings.Cut(pgn, "\n\n")
	return strings.TrimSpace(moves)
}

func TestGameSelection(t *testing.T) {
	const (
		foolsMate   = "1. f3 e5 2. g4 Qh4# 0-1"
		kqkFEN      = `[FEN "8/8/8/4k3/8/8/8/KQ6 w - - 0 1"]`
		noPawnsFEN  = `[FEN "rnbqkbnr/8/8/8/8/8/8/RNBQKBNR w KQkq - 0 1"]`
		noQueenFEN  = `[FEN "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNB1KBNR w KQkq - 0 1"]`
		promoteFEN  = `[FEN "7k/P7/8/8/8/8/8/K7 w - - 0 1"]`
		rookPairFEN = `[FEN "4k3/8/8/8/8/8/8/R3K3 w - - 0 1"]`
		chess960FEN = `[FEN "bqnbrkrn/pppppppp/8/8/8/8/PPPPPPPP/BQNBRKRN w KQkq - 0 1"]`
		utf8BOM     = "\xef\xbb\xbf"
	)
	plain := pgnGame("plain", "1. e4 e5 *")
	tagged := pgnGame("tagged", "1. e4 e5 1-0", `[Date "1972.07.11"]`, `[White "Spassky, Boris"]`,
		`[Black "Fischer, Robert"]`, `[Result "1-0"]`, `[WhiteElo "2660"]`, `[BlackElo "2785"]`)

	allTags := []string{`[Site "a"]`, `[Date "1972.07.11"]`, `[Round "1"]`, `[White "b"]`, `[Black "c"]`, `[Result "1-0"]`}

	tests := []struct {
		name string
		args []string
		pgn  string
		want []string
	}{
		// Legal games.
		{"validate accepts a move through the square of an en passant victim", []string{"-validate"},
			pgnGame("ep", "1. e4 a6 2. e5 d5 3. exd6 Qxd6 4. Nc3 Qd4 *"), []string{"ep"}},
		{"validate accepts queenside castling when b1 is attacked", []string{"-validate"},
			pgnGame("g", "1. O-O-O *", `[FEN "1r2k3/8/8/8/8/8/8/R3K3 w Q - 0 1"]`), []string{"g"}},
		{"validate accepts KQkq for Chess960 rooks that are not in the corners", []string{"-validate"},
			pgnGame("a", "1. O-O e5 2. e4 d6 3. a3 *", chess960FEN) + pgnGame("b", "1. O-O h5 2. d4 a6 3. b3 *", chess960FEN), []string{"a", "b"}},
		{"validate accepts coordinate moves without piece letters", []string{"-validate"},
			pgnGame("uci", "1. e2e4 e7e5 2. g1f3 b8c6 3. f1c4 f8c5 4. e1g1 g8f6 5. f1e1 *") +
				pgnGame("hyphens", "1. e2-e4 d7-d5 2. e4xd5 d8xd5 3. b1-c3 d5-a5 *"), []string{"uci", "hyphens"}},
		{"validate accepts Chess960 castling written as king takes own rook", []string{"-validate"},
			pgnGame("g", "1. c1e1 c8e8 2. f1e1 *", `[Variant "Chess960"]`, `[FEN "2k1r3/3ppp2/8/8/8/8/3PPP2/2K1R3 w Ee - 0 1"]`), []string{"g"}},
		{"validate accepts a king step in Chess960", []string{"-validate"},
			pgnGame("g", "1. f1g1 *", `[Variant "Chess960"]`, `[FEN "4k3/8/8/8/8/8/8/5K1R w H - 0 1"]`), []string{"g"}},
		// Illegal games.
		{"validate rejects an illegal knight move without a piece letter", []string{"-validate"}, pgnGame("g", "1. g1g3 *"), []string{}},
		{"validate rejects a coordinate move of a piece of the other side", []string{"-validate"}, pgnGame("g", "1. b8c6 *"), []string{}},
		{"validate rejects a promotion of a knight", []string{"-validate"},
			pgnGame("g", "1. b6a8q *", `[FEN "4k3/8/1N6/8/8/8/8/4K3 w - - 0 1"]`), []string{}},
		{"validate rejects coordinate castling through a piece", []string{"-validate"}, pgnGame("g", "1. e1g1 *"), []string{}},
		{"validate rejects coordinate castling without the castling right", []string{"-validate"},
			pgnGame("g", "1. e1g1 *", `[FEN "4k3/8/8/8/8/8/8/4K2R w - - 0 1"]`), []string{}},
		{"validate rejects a king that takes an own rook without a castling right", []string{"-validate"},
			pgnGame("g", "1. e1f1 *", `[FEN "4k3/8/8/8/8/8/8/4KR1R w H - 0 1"]`), []string{}},
		{"validate rejects castling when the rook uncovers an attack", []string{"-validate"},
			pgnGame("g", "1. O-O-O *", `[FEN "4k3/8/8/8/8/8/8/rRK5 w B - 0 1"]`), []string{}},
		{"validate rejects castling with an inner rook when Q names the outer rook", []string{"-validate"},
			pgnGame("g", "1. O-O-O *", `[FEN "4k3/8/8/8/8/8/8/RR3K2 w Q - 0 1"]`), []string{}},
		{"validate rejects a promotion to a king", []string{"-validate"}, pgnGame("g", "1. a8=K *", promoteFEN), []string{}},
		{"validate rejects a pawn capture of an own piece", []string{"-validate"},
			pgnGame("g", "1. exd3 *", `[FEN "4k3/8/8/8/8/3N4/4P3/4K3 w - - 0 1"]`), []string{}},
		{"validate rejects a double pawn push from the third rank", []string{"-validate"},
			pgnGame("g", "1. e3e5 *", `[FEN "4k3/8/8/8/8/4P3/8/4K3 w - - 0 1"]`), []string{}},
		{"validate rejects castling across an attacked square", []string{"-validate"},
			pgnGame("g", "1. O-O *", `[FEN "4k3/8/8/8/8/5r2/8/4K2R w K - 0 1"]`), []string{}},
		{"validate rejects queenside castling when b1 is occupied", []string{"-validate"},
			pgnGame("g", "1. O-O-O *", `[FEN "4k3/8/8/8/8/8/8/RN2K3 w Q - 0 1"]`), []string{}},
		{"validate rejects a pawn push onto a piece", []string{"-validate"},
			pgnGame("g", "1. e3 *", `[FEN "4k3/8/8/8/8/4n3/4P3/K7 w - - 0 1"]`), []string{}},
		{"validate rejects a double pawn push over a piece", []string{"-validate"},
			pgnGame("g", "1. e2e4 *", `[FEN "4k3/8/8/8/8/4n3/4P3/K7 w - - 0 1"]`), []string{}},
		{"validate rejects a pawn on the last rank without a promotion", []string{"-validate"}, pgnGame("g", "1. a8 *", promoteFEN), []string{}},
		{"validate rejects an en passant capture that exposes the king", []string{"-validate"},
			pgnGame("g", "1. exd6 *", `[FEN "8/8/8/K2pP2r/8/8/8/7k w - d6 0 1"]`), []string{}},
		{"validate rejects castling through pieces", []string{"-validate"}, pgnGame("g", "1. e4 e5 2. O-O *"), []string{}},
		{"validate rejects castling after the king moved", []string{"-validate"},
			pgnGame("g", "1. e4 e5 2. Nf3 Nf6 3. Bc4 Bc5 4. Ke2 d6 5. Ke1 a6 6. O-O *"), []string{}},
		{"validate rejects castling out of check", []string{"-validate"},
			pgnGame("g", "1. e4 e5 2. Nf3 d6 3. Bc4 Qe7 4. d4 exd4 5. Nxd4 Qxe4+ 6. O-O *"), []string{}},
		{"validate rejects a capture of an own piece", []string{"-validate"}, pgnGame("g", "1. e4 e5 2. Nd2 *"), []string{}},
		{"validate rejects a move that ignores check", []string{"-validate"}, pgnGame("g", "1. e4 f5 2. Qh5+ a6 *"), []string{}},
		{"validate rejects a king move into check", []string{"-validate"},
			pgnGame("g", "1. e4 e5 2. Qh5 Ke7 3. Qxe5# Kd6 *"), []string{}},
		{"validate rejects a pawn capture of an empty square", []string{"-validate"}, pgnGame("g", "1. exd3 *"), []string{}},

		// Strict mode.
		{"strict rejects a game with an unterminated comment", []string{"-strict"},
			pgnGame("open", "1. e4 {no end e5 1-0", allTags...), []string{}},
		{"strict accepts a byte order mark at the start of the file", []string{"-strict"},
			utf8BOM + pgnGame("first", "1. e4 e5 1-0", allTags...) + pgnGame("second", "1. d4 d5 1-0", allTags...), []string{"first", "second"}},
		{"strict rejects a byte order mark in the moves", []string{"-strict"},
			pgnGame("first", "1. e4\n"+utf8BOM+"e5 1-0", allTags...), []string{}},
		{"strict accepts the en passant suffix", []string{"-strict"},
			pgnGame("dots", "1. e4 a6 2. e5 d5 3. exd6 e.p. Qxd6 1-0", allTags...) + pgnGame("plain", "1. e4 a6 2. e5 d5 3. exd6 ep Qxd6 1-0", allTags...), []string{"dots", "plain"}},
		{"strict rejects a word that starts with the en passant suffix", []string{"-strict"},
			pgnGame("g", "1. e4 a6 2. e5 d5 3. exd6 epic Qxd6 1-0", allTags...), []string{}},
		{"strict accepts a mate symbol after an annotation", []string{"-strict"},
			pgnGame("g", "1. e4 e5 2. Bc4 Nc6 3. Qh5 Nf6 4. Qxf7+!# 1-0", allTags...), []string{"g"}},
		{"strict ignores text after the result of the previous game", []string{"-strict"},
			pgnGame("first", "1. e4 e5 1-0 )", allTags...) + pgnGame("second", "1. d4 d5 1-0", allTags...), []string{"first", "second"}},
		{"strict ignores text before the first game", []string{"-strict"},
			"Games exported\n\n" + pgnGame("g", "1. e4 1-0", allTags...), []string{"g"}},
		{"strict ignores text between games", []string{"-strict"},
			pgnGame("first", "1. e4 1-0", allTags...) + "junk text here!\n\n" + pgnGame("second", "1. d4 1-0", allTags...), []string{"first", "second"}},
		{"strict rejects only the game that holds the problem", []string{"-strict"},
			pgnGame("bad", "1. e4 ) e5 1-0", allTags...) + pgnGame("good", "1. d4 1-0", allTags...), []string{"good"}},

		// Duplicates.
		{"deletesamesetup keeps the first game of each start position", []string{"-deletesamesetup"},
			plain + pgnGame("same", "1. d4 *") + pgnGame("other", "1. Kb2 *", kqkFEN), []string{"plain", "other"}},
		{"duplicates are games with the same moves", []string{"-D"}, pgnGame("a", "1. e4 e5 *") + pgnGame("b", "1. e4 e5 *"), []string{"a"}},
		{"a transposition is not a duplicate", []string{"-D"},
			pgnGame("a", "1. Nf3 Nc6 2. e4 e5 *") + pgnGame("b", "1. e4 e5 2. Nf3 Nc6 *"), []string{"a", "b"}},
		{"games without moves and with different tags are not duplicates", []string{"-D"}, pgnGame("a", "*") + pgnGame("b", "*"), []string{"a", "b"}},
		{"games without moves and with equal tags are duplicates", []string{"-D"}, pgnGame("a", "*") + pgnGame("a", "*"), []string{"a"}},
		{"fuzzydepth compares the position at the given ply", []string{"-D", "-fuzzydepth", "2"},
			pgnGame("a", "1. e4 e5 2. Nf3 *") + pgnGame("b", "1. e4 e5 2. Nc3 *") + pgnGame("c", "1. d4 d5 *"), []string{"a", "c"}},

		{"a repeated Chess960 game with castling is a duplicate only of itself", []string{"-D"},
			pgnGame("a", "1. O-O e5 2. e4 d6 3. a3 *", chess960FEN) + pgnGame("b", "1. O-O h5 2. d4 a6 3. b3 *", chess960FEN) +
				pgnGame("c", "1. O-O e5 2. e4 d6 3. a3 *", chess960FEN), []string{"a", "b"}},

		// CQL game filters and operators.
		{"cql result", []string{"-cql", `result "1-0"`}, plain + tagged, []string{"tagged"}},
		{"cql player", []string{"-cql", `player "Fischer"`}, plain + tagged, []string{"tagged"}},
		{"cql year", []string{"-cql", "(== year 1972)"}, plain + tagged, []string{"tagged"}},
		{"cql elo below the limit", []string{"-cql", `(> (elo "black") 2785)`}, plain + tagged, []string{}},
		{"cql elo above the limit", []string{"-cql", `(> (elo "black") 2784)`}, plain + tagged, []string{"tagged"}},
		{"cql not equal", []string{"-cql", "(!= (count P) 8)"},
			pgnGame("eight", "1. e4 e5 *") + pgnGame("none", "1. Kd2 Kd7 *", noPawnsFEN), []string{"none"}},
		{"cql count of pieces of both colors", []string{"-cql", "(<= (count ?) 3)"}, plain + pgnGame("kqk", "1. Kb2 *", kqkFEN), []string{"kqk"}},
		{"cql ray between pieces", []string{"-cql", `ray "horizontal" R K`},
			pgnGame("line", "1. Kf1 *", rookPairFEN) + pgnGame("no rook", "1. Kb2 *", kqkFEN), []string{"line"}},
		{"cql ray along any orthogonal line", []string{"-cql", "ray orthogonal R K"},
			pgnGame("line", "1. Kf1 *", rookPairFEN) + pgnGame("no rook", "1. Kb2 *", kqkFEN), []string{"line"}},
		{"cql between requires a square between the two squares", []string{"-cql", "(and (between a1 c3) (not (between a1 b2)))"}, pgnGame("g", "1. e4 e5 *"), []string{"g"}},

		// Position filters with a FEN start.
		{"exact material from a FEN start", []string{"-y", "KQ:k"}, plain + pgnGame("kqk", "1. Kb2 *", kqkFEN), []string{"kqk"}},
		{"exact material without king letters", []string{"-y", "Q:"}, plain + pgnGame("kqk", "1. Kb2 *", kqkFEN), []string{"kqk"}},
		{"piece count from a FEN start", []string{"-piececount", "3"}, plain + pgnGame("kqk", "1. Kb2 *", kqkFEN), []string{"kqk"}},
		{"underpromotion needs a promotion", []string{"-underpromotion"},
			plain + pgnGame("queen", "1. a8=Q+ Kg7 *", promoteFEN) + pgnGame("rook", "1. a8=R+ Kg7 *", promoteFEN), []string{"rook"}},
		{"odds needs unequal material", []string{"-odds"},
			plain + pgnGame("equal", "1. Kd2 Kd7 *", noPawnsFEN) + pgnGame("queen odds", "1. e4 e5 *", noQueenFEN), []string{"queen odds"}},

		// Soundex.
		{"soundex matches a surname", []string{"-S", "-p", "Fisher"}, plain + tagged, []string{"tagged"}},
		{"soundex does not match on an initial alone", []string{"-S", "-p", "Karpov, K"},
			pgnGame("g", "1. e4 e5 *", `[White "Kasparov"]`), []string{}},

		// Comments.
		{"commented finds a comment after a NAG", []string{"-commented"}, plain + pgnGame("nag", "1. e4 $1 {x} e5 *"), []string{"nag"}},
		{"commented finds a comment before the first move", []string{"-commented"}, plain + pgnGame("pre", "{x} 1. e4 e5 *"), []string{"pre"}},
		{"commented finds a comment in a variation", []string{"-commented"},
			plain + pgnGame("var", "1. e4 e5 (1... c5 {x}) 2. Nf3 *"), []string{"var"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{"-s"}, tt.args...), writeTestFile(t, "in.pgn", tt.pgn))
			stdout, stderr, status := runForStatus(t, args...)
			if got := eventsIn(stdout); !reflect.DeepEqual(got, tt.want) || status != 0 {
				t.Errorf("selected %q with status %d, want %q with status 0\nstderr: %s", got, status, tt.want, stderr)
			}
		})
	}
}

func TestVariationFileAcceptsAttachedMoveNumbers(t *testing.T) {
	variations := writeTestFile(t, "lines.txt", "1.e4 e5 2.Nf3\n")
	games := writeTestFile(t, "in.pgn", pgnGame("king", "1. e4 e5 2. Nf3 *")+pgnGame("queen", "1. d4 d5 *"))

	stdout, _, _ := runForStatus(t, "-s", "-v", variations, games)

	if got, want := eventsIn(stdout), []string{"king"}; !reflect.DeepEqual(got, want) {
		t.Errorf("selected %q, want %q", got, want)
	}
}

func TestVanywhereFindsALineThatRepeatsItsOwnStart(t *testing.T) {
	variations := writeTestFile(t, "lines.txt", "Nf3 Nf6 Ng1 Ng8 Nf3 d5\n")
	games := writeTestFile(t, "in.pgn",
		pgnGame("found", "1. Nf3 Nf6 2. Ng1 Ng8 3. Nf3 Nf6 4. Ng1 Ng8 5. Nf3 d5 *")+
			pgnGame("not found", "1. Nf3 Nf6 2. Ng1 Ng8 3. Nf3 Nf6 4. Ng1 Ng8 5. Nf3 c5 *"))

	stdout, _, _ := runForStatus(t, "-s", "-v", variations, "--vanywhere", games)

	if got, want := eventsIn(stdout), []string{"found"}; !reflect.DeepEqual(got, want) {
		t.Errorf("selected %q, want %q", got, want)
	}
}

// python-chess gives the same UCI text for these games. It runs in Chess960 mode
// for the last five.
func TestUCICastling(t *testing.T) {
	const chess960 = `[Variant "Chess960"]`
	const usualSquares = `[FEN "4k2r/5p2/8/8/8/8/5P2/4K2R w Kk - 0 1"]`
	tests := []struct {
		name string
		args []string
		pgn  string
		want string
	}{
		{"standard game names the target square of the king", nil,
			pgnGame("g", "1. O-O O-O-O *", `[FEN "r3k3/3p4/8/8/8/8/3P1P2/4K2R w Kq - 0 1"]`), "1. e1g1 e8c8 *"},
		{"standard game with the other king away from its start square", nil,
			pgnGame("g", "1. O-O Kg7 *", `[FEN "6k1/5p2/8/8/8/8/5P2/4K2R w K - 0 1"]`), "1. e1g1 g8g7 *"},
		{"Chess960 game names the rook on the usual squares", nil,
			pgnGame("g", "1. O-O O-O *", chess960, usualSquares), "1. e1h1 e8h8 *"},
		{"Chess960 kingside with the king on the c file", nil,
			pgnGame("g", "1. O-O O-O *", chess960, `[FEN "2k1r3/3ppp2/8/8/8/8/3PPP2/2K1R3 w Ee - 0 1"]`), "1. c1e1 c8e8 *"},
		{"Chess960 queenside with the king on the d file", nil,
			pgnGame("g", "1. O-O-O O-O-O *", chess960, `[FEN "r2k4/3p4/8/8/8/8/3P4/R2K4 w Aa - 0 1"]`), "1. d1a1 d8a8 *"},
		{"Chess960 squares without a Variant tag", nil,
			pgnGame("g", "1. O-O O-O *", `[FEN "2k1r3/3ppp2/8/8/8/8/3PPP2/2K1R3 w Ee - 0 1"]`), "1. c1e1 c8e8 *"},
		{"chess960 option without a Variant tag", []string{"-chess960"},
			pgnGame("g", "1. O-O O-O *", usualSquares), "1. e1h1 e8h8 *"},
		{"chess960 option with a FEN tag that omits the castling right", []string{"-chess960"},
			pgnGame("g", "1. O-O *", `[FEN "4k3/8/8/8/8/8/8/4K2R w - - 0 1"]`), "1. e1h1 *"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{"-s", "-W", "uci"}, tt.args...), writeTestFile(t, "in.pgn", tt.pgn))
			stdout, _, _ := runForStatus(t, args...)
			if got := moveText(stdout); got != tt.want {
				t.Errorf("moves = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestJSONNamesTheRookForChess960Castling(t *testing.T) {
	input := writeTestFile(t, "in.pgn", pgnGame("g", "1. O-O O-O *", `[Variant "Chess960"]`,
		`[FEN "4k2r/5p2/8/8/8/8/5P2/4K2R w Hh - 0 1"]`))

	stdout, _, _ := runForStatus(t, "-s", "-J", input)

	moves := decodeJSON(t, stdout).Games[0].Moves
	if got, want := []string{moves[0].UCI, moves[1].UCI}, []string{"e1h1", "e8h8"}; !reflect.DeepEqual(got, want) {
		t.Errorf("uci = %q, want %q", got, want)
	}
}

func TestMoveTextOutput(t *testing.T) {
	tests := []struct {
		name string
		args []string
		pgn  string
		want string
	}{
		{"comment between a move number and its move stays in one game", nil,
			pgnGame("g", "1. e4 e5 2. {b} Nf3 Nc6 *"), "1. e4 e5 {b} 2. Nf3 Nc6 *"},
		{"comments before the first move and after a NAG stay", nil,
			pgnGame("g", "{pre} 1. e4 $1 {after nag} e5 {plain} *"), "{pre} 1. e4 $1 {after nag} e5 {plain} *"},
		{"semicolon comment with braces stays one comment", nil,
			pgnGame("g", "1. e4 e5 ; old {move} [x] } 2. d4 d5\n2. Nf3 Nc6 *"), "1. e4 e5 {old move [x] 2. d4 d5} 2. Nf3 Nc6 *"},
		{"uci keeps the text of a castling move without a king", []string{"-W", "uci"},
			pgnGame("g", "1. O-O *", `[FEN "4k3/8/8/8/8/8/8/7R w K - 0 1"]`), "1. O-O *"},
		{"en passant suffix is not part of the move", nil,
			pgnGame("g", "1. e4 a6 2. e5 d5 3. exd6e.p. Qxd6 4. d4 e5 5. dxe6ep+ *"), "1. e4 a6 2. e5 d5 3. exd6 Qxd6 4. d4 e5 5. dxe6+ *"},
		{"variation before the first move is skipped", nil, pgnGame("g", "(1. d4 d5) 1. e4 e5 *"), "1. e4 e5 *"},
		{"mate symbol after an annotation belongs to the move", nil,
			pgnGame("g", "1. e4 e5 2. Bc4 Nc6 3. Qh5 Nf6 4. Qxf7+!# 1-0", `[Result "1-0"]`), "1. e4 e5 2. Bc4 Nc6 3. Qh5 Nf6 4. Qxf7# $1 1-0"},
		{"semicolon comment ends at the end of the line", nil,
			pgnGame("g", "1. e4 e5 ; e4 is good\n2. Nf3 Nc6 *"), "1. e4 e5 {e4 is good} 2. Nf3 Nc6 *"},
		{"uci uses the knight that is not pinned", []string{"-W", "uci"},
			pgnGame("g", "1. d4 Nf6 2. c4 e6 3. Nc3 Bb4 4. e3 O-O 5. Ne2 *"), "1. d2d4 g8f6 2. c2c4 e7e6 3. b1c3 f8b4 4. e2e3 e8g8 5. g1e2 *"},
		{"splitvariants keeps the result of the moves", []string{"-splitvariants", "-stopafter", "1"},
			pgnGame("g", "1. e4 e5 1-0", `[Result "*"]`), "1. e4 e5 1-0"},
		{"comment on the line after the last result stays", nil, pgnGame("g", "1. e4 *\n{last}"), "1. e4 {last} *"},
		{"dropbefore starts at the move with the comment", []string{"-dropbefore", "drop2"},
			pgnGame("g", "1. e4 e5 2. Nf3 {drop2} Nc6 *"), "2. Nf3 {drop2} Nc6 *"},
		{"dropply keeps all moves when a skipped move is illegal", []string{"-dropply", "3"},
			pgnGame("g", "1. e4 e5 2. Ke4 Nc6 3. d4 *"), "1. e4 e5 2. Ke4 Nc6 3. d4 *"},
		{"fencomments", []string{"-fencomments"}, pgnGame("g", "1. Nf3 Nf6 *"),
			"1. Nf3 {rnbqkbnr/pppppppp/8/8/8/5N2/PPPPPPPP/RNBQKB1R b KQkq - 1 1} Nf6 {rnbqkb1r/pppppppp/5n2/8/8/5N2/PPPPPPPP/RNBQKB1R w KQkq - 2 2} *"},
		// Published Polyglot keys for the positions after 1. e4 and 1. e4 d5.
		{"hashcomments", []string{"-hashcomments"}, pgnGame("g", "1. e4 d5 *"),
			"1. e4 {823c9b50fd114196} d5 {0756b94461c50fb0} *"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{"-s", "-w", "1000"}, tt.args...), writeTestFile(t, "in.pgn", tt.pgn))
			stdout, _, _ := runForStatus(t, args...)
			if got := strings.Join(strings.Fields(moveText(stdout)), " "); got != tt.want {
				t.Errorf("moves = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMultiLineCommentIsStableWhenOutputIsProcessedAgain(t *testing.T) {
	first, _, _ := runForStatus(t, "-s", writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 {line one\nline two} e5 *")))
	second, _, _ := runForStatus(t, "-s", writeTestFile(t, "again.pgn", first))

	if second != first || eventsIn(first)[0] != "g" {
		t.Errorf("second pass = %q, want the first output %q", second, first)
	}
}

func TestPositionFormatsWriteOnePositionPerLine(t *testing.T) {
	input := writeTestFile(t, "in.pgn", pgnGame("g", "1. Nf3 Nf6 *"))
	tests := []struct{ format, want string }{
		{"fen", "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1\n" +
			"rnbqkbnr/pppppppp/8/8/8/5N2/PPPPPPPP/RNBQKB1R b KQkq - 1 1\n" +
			"rnbqkb1r/pppppppp/5n2/8/8/5N2/PPPPPPPP/RNBQKB1R w KQkq - 2 2"},
		{"epd", "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq -\n" +
			"rnbqkbnr/pppppppp/8/8/8/5N2/PPPPPPPP/RNBQKB1R b KQkq -\n" +
			"rnbqkb1r/pppppppp/5n2/8/8/5N2/PPPPPPPP/RNBQKB1R w KQkq -"},
	}
	for _, tt := range tests {
		t.Run(tt.format, func(t *testing.T) {
			stdout, _, _ := runForStatus(t, "-s", "-W", tt.format, input)
			if got := strings.TrimSpace(stdout); got != tt.want {
				t.Errorf("output = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPositionAfterCoordinateMovesWithoutPieceLetters(t *testing.T) {
	const chess960 = `[Variant "Chess960"]`
	tests := []struct{ name, pgn, want string }{
		{"castling moves the rook", pgnGame("g", "1. e2e4 e7e5 2. g1f3 b8c6 3. f1c4 f8c5 4. e1g1 *"),
			"r1bqk1nr/pppp1ppp/2n5/2b1p3/2B1P3/5N2/PPPP1PPP/RNBQ1RK1 b kq - 5 4"},
		{"queenside castling", pgnGame("g", "1. e1c1 *", `[FEN "4k3/8/8/8/8/8/8/R3K3 w Q - 0 1"]`), "4k3/8/8/8/8/8/8/2KR4 b - - 1 1"},
		{"Chess960 king takes own rook to castle", pgnGame("g", "1. f1g1 *", chess960, `[FEN "4k3/8/8/8/8/8/8/5KR1 w G - 0 1"]`),
			"4k3/8/8/8/8/8/8/5RK1 b - - 1 1"},
		{"Chess960 king step to g1 is not castling", pgnGame("g", "1. f1g1 *", chess960, `[FEN "4k3/8/8/8/8/8/8/5K1R w H - 0 1"]`),
			"4k3/8/8/8/8/8/8/6KR b - - 1 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, _, _ := runForStatus(t, "-s", "-W", "fen", writeTestFile(t, "in.pgn", tt.pgn))
			lines := strings.Split(strings.TrimSpace(stdout), "\n")
			if got := lines[len(lines)-1]; got != tt.want {
				t.Errorf("last position = %q, want %q", got, tt.want)
			}
		})
	}
}

// Each notation is legal input, so a legal game stays legal after the conversion.
func TestValidateAcceptsTheOutputOfEachNotation(t *testing.T) {
	const moves = "1. e4 d5 2. exd5 Nf6 3. Nf3 Nxd5 4. Bc4 e6 5. O-O Be7 6. d4 O-O 7. Re1 *"
	input := writeTestFile(t, "in.pgn", pgnGame("standard", moves)+
		pgnGame("chess960", "1. O-O O-O 2. Re1 *", `[Variant "Chess960"]`, `[FEN "2k1r3/3ppp2/8/8/8/8/3PPP2/2K1R3 w Ee - 0 1"]`))
	for _, notation := range []string{"san", "lalg", "halg", "elalg", "uci"} {
		t.Run(notation, func(t *testing.T) {
			converted, _, _ := runForStatus(t, "-s", "-W", notation, input)
			stdout, stderr, _ := runForStatus(t, "-validate", writeTestFile(t, "converted.pgn", converted))
			if got, want := eventsIn(stdout), []string{"standard", "chess960"}; !reflect.DeepEqual(got, want) {
				t.Errorf("legal games = %q, want %q\nstderr: %s", got, want, stderr)
			}
		})
	}
}

func TestCaptureOfRookInCornerRemovesItsCastlingRight(t *testing.T) {
	input := writeTestFile(t, "in.pgn", pgnGame("g", "1. gxh8=Q *",
		`[FEN "rnbqkbnr/ppppp1P1/8/8/8/8/PPPPPP1P/RNBQKBNR w KQkq - 0 1"]`))

	stdout, _, _ := runForStatus(t, "-s", "-W", "fen", input)

	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	want := "rnbqkbnQ/ppppp3/8/8/8/8/PPPPPP1P/RNBQKBNR b KQq - 0 1"
	if got := lines[len(lines)-1]; got != want {
		t.Errorf("last position = %q, want %q", got, want)
	}
}

func TestTagOutput(t *testing.T) {
	const setupFEN = `[FEN "7k/P7/8/8/8/8/8/K7 w - - 0 1"]`
	tests := []struct {
		name string
		args []string
		pgn  string
		want string
	}{
		{"dropply adds the position where the output starts", []string{"-dropply", "2"}, pgnGame("g", "1. Nf3 Nf6 2. Ng1 *"),
			`[FEN "rnbqkb1r/pppppppp/5n2/8/8/5N2/PPPPPPPP/RNBQKB1R w KQkq - 2 2"]`},
		{"startply starts at the named ply", []string{"-startply", "3"}, pgnGame("g", "1. Nf3 Nf6 2. Ng1 *"),
			`[FEN "rnbqkb1r/pppppppp/5n2/8/8/5N2/PPPPPPPP/RNBQKB1R w KQkq - 2 2"]`},
		{"dropply uses the letters KQkq for the outer rooks of a Chess960 game", []string{"-dropply", "2"},
			pgnGame("g", "1. a3 e6 2. O-O d6 *", `[FEN "bqnbrkrn/pppppppp/8/8/8/8/PPPPPPPP/BQNBRKRN w GEge - 0 1"]`),
			`[FEN "bqnbrkrn/pppp1ppp/4p3/8/8/P7/1PPPPPPP/BQNBRKRN w KQkq - 0 2"]`},
		{"dropply names the file of an inner castling rook", []string{"-dropply", "2"},
			pgnGame("g", "1. a3 Ke7 2. O-O *", `[FEN "4k3/8/8/8/8/8/P7/5KRR w G - 0 1"]`), `[FEN "8/4k3/8/8/8/P7/8/5KRR w G - 1 2"]`},
		{"dropply adds the SetUp tag", []string{"-dropply", "2"}, pgnGame("g", "1. Nf3 Nf6 2. Ng1 *"), `[SetUp "1"]`},
		{"dropply names the file of an inner castling rook of Black", []string{"-dropply", "1"},
			pgnGame("g", "1. a3 Ke7 *", `[FEN "5krr/8/8/8/8/8/P7/4K3 w g - 0 1"]`), `[FEN "5krr/8/8/8/8/P7/8/4K3 b g - 0 1"]`},
		// Published Polyglot key for the position after 1. e4.
		{"addhashcode uses the last position in the output", []string{"-addhashcode", "-plylimit", "1"},
			pgnGame("g", "1. e4 d5 *"), `[HashCode "823c9b50fd114196"]`},
		{"dropply keeps standard castling letters after a king moved", []string{"-dropply", "3"}, pgnGame("g", "1. d4 d5 2. Kd2 a6 *"),
			`[FEN "rnbqkbnr/ppp1pppp/8/3p4/3P4/8/PPPKPPPP/RNBQ1BNR b kq - 1 2"]`},
		{"seven tag roster keeps the start position", []string{"-7"}, pgnGame("g", "1. Kb2 *", setupFEN), setupFEN},
		{"fixresulttags uses the result of the moves", []string{"-fixresulttags"}, pgnGame("g", "1. e4 e5 1-0", `[Result "*"]`), `[Result "1-0"]`},
		{"fixtagstrings removes outer spaces", []string{"-fixtagstrings"}, pgnGame("g", "1. e4 *", `[White "  Tal "]`), `[White "Tal"]`},
		{"fixable converts a result with a colon", []string{"-fixable"}, pgnGame("g", "1. e4 *", `[Result "1:0"]`), `[Result "1-0"]`},
		{"fixable pads the date", []string{"-fixable"}, pgnGame("g", "1. e4 *", `[Date "2024/1/5"]`), `[Date "2024.01.05"]`},
		{"plycount counts the plies in the output", []string{"-plycount", "-plylimit", "3"}, pgnGame("g", "1. e4 e5 2. Nf3 Nc6 *"), `[PlyCount "3"]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{"-s"}, tt.args...), writeTestFile(t, "in.pgn", tt.pgn))
			stdout, _, _ := runForStatus(t, args...)
			if !strings.Contains(stdout, tt.want+"\n") {
				t.Errorf("output does not contain %s:\n%s", tt.want, stdout)
			}
		})
	}
}

// The expected file is reference output in testdata/golden. Each
// game ends in checkmate, and the input gives each game a wrong result.
func TestFixResultTagsUsesTheOutcomeOnTheBoard(t *testing.T) {
	stdout, _, _ := runForStatus(t, "-s", "-fixresulttags", inputFile("test-fixresulttags-in.pgn"))

	want := readTestFile(t, filepath.Join(testdataDir(), "golden", "test-fixresulttags-out.pgn"))
	if got := strings.Fields(stdout); !reflect.DeepEqual(got, strings.Fields(want)) {
		t.Errorf("output differs from the expected file:\n%s", stdout)
	}
}

func TestStartPlyKeepsTheNamedPly(t *testing.T) {
	stdout, _, _ := runForStatus(t, "-s", "-startply", "3", writeTestFile(t, "in.pgn", pgnGame("g", "1. Nf3 Nf6 2. Ng1 Ng8 *")))

	if got, want := moveText(stdout), "2. Ng1 Ng8 *"; got != want {
		t.Errorf("moves = %q, want %q", got, want)
	}
}

// The expected lines come from testdata/golden/test-splitvariants-out.pgn. That
// file has "1..." after a comment and spaces inside the comment braces.
func TestSplitVariantsKeepsCommentsWithTheirLine(t *testing.T) {
	stdout, _, _ := runForStatus(t, "-s", "-splitvariants", inputFile("test-splitvariants.pgn"))

	var got []string
	for line := range strings.Lines(stdout) {
		if strings.HasPrefix(line, "1.") {
			got = append(got, strings.TrimSpace(line))
		}
	}
	want := []string{
		"1. e4 {comment1} e5 {comment2} {comment5} 2. Nf3 *",
		"1. e4 {comment1} {comment3} e6 2. d4 {comment4} *",
		"1. e4 {comment1} {comment3} d6 *",
		"1. e4 {comment1} {comment3} e6 2. Nf3 *",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
}

func TestSplitVariantsWritesEachLineAsAGame(t *testing.T) {
	stdout, _, _ := runForStatus(t, "-s", "-splitvariants",
		writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 e5 (1... c5 {sharp} 2. Nf3) 2. Nc3 *")))

	parts := strings.Split(strings.TrimSpace(stdout), "\n\n")
	if len(parts) != 4 {
		t.Fatalf("got %d sections, want tags and moves of 2 games:\n%s", len(parts), stdout)
	}
	if got, want := []string{parts[1], parts[3]}, []string{"1. e4 e5 2. Nc3 *", "1. e4 c5 {sharp} 2. Nf3 *"}; !reflect.DeepEqual(got, want) {
		t.Errorf("moves = %q, want %q", got, want)
	}
}

func TestCastlingWhenTheKingAndTheRookExchangeSquares(t *testing.T) {
	stdout, _, _ := runForStatus(t, "-s", "-W", "fen", writeTestFile(t, "in.pgn", pgnGame("g", "1. O-O *", `[FEN "4k3/8/8/8/8/8/8/5KR1 w G - 0 1"]`)))

	want := []string{"4k3/8/8/8/8/8/8/5KR1 w K - 0 1", "4k3/8/8/8/8/8/8/5RK1 b - - 1 1"}
	if got := strings.Split(strings.TrimSpace(stdout), "\n"); !reflect.DeepEqual(got, want) {
		t.Errorf("positions = %q, want %q", got, want)
	}
}

func TestDropPlyOfAChess960GameIsStillLegal(t *testing.T) {
	const fen = `[FEN "bqnbrkrn/pppppppp/8/8/8/8/PPPPPPPP/BQNBRKRN w GEge - 0 1"]`
	dropped, _, _ := runForStatus(t, "-s", "-dropply", "2", writeTestFile(t, "in.pgn", pgnGame("g", "1. a3 e5 2. O-O d6 3. h3 *", fen)))

	stdout, stderr, _ := runForStatus(t, "-s", "-validate", writeTestFile(t, "dropped.pgn", dropped))

	if got, want := moveText(stdout), "2. O-O d6 3. h3 *"; got != want {
		t.Errorf("valid moves = %q, want %q\nstderr: %s", got, want, stderr)
	}
}

func TestPlyOptionsApplyToEachSplitVariation(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"plylimit", []string{"-plylimit", "4"}, []string{"1. e4 e5 2. Nf3 Nc6 *", "1. e4 e5 2. Bc4 Bc5 *"}},
		{"startply after the start of the variation", []string{"-startply", "4"}, []string{"2... Nc6 *", "2... Bc5 3. Qh5 *"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 e5 2. Nf3 (2. Bc4 Bc5 3. Qh5) 2... Nc6 *"))

			stdout, _, _ := runForStatus(t, append(append([]string{"-s", "-splitvariants"}, tt.args...), input)...)

			var got []string
			for i, part := range strings.Split(strings.TrimSpace(stdout), "\n\n") {
				if i%2 == 1 { // each game is a tag section and a move section
					got = append(got, part)
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("moves = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFuzzyDepthFindsADuplicateOfACheckFileGame(t *testing.T) {
	check := writeTestFile(t, "check.pgn", pgnGame("old", "1. e4 e5 2. Nf3 *"))

	stdout, _, _ := runForStatus(t, "-s", "-D", "-fuzzydepth", "2", "-c", check,
		writeTestFile(t, "in.pgn", pgnGame("same", "1. e4 e5 2. Nc3 *")+pgnGame("new", "1. d4 d5 *")))

	if got, want := eventsIn(stdout), []string{"new"}; !reflect.DeepEqual(got, want) {
		t.Errorf("selected %q, want %q", got, want)
	}
}

// jsonDocument is the part of the documented JSON shape that the tests read.
type jsonDocument struct {
	Games []struct {
		Tags     map[string]string `json:"tags"`
		Comments []string          `json:"comments"`
		Moves    []jsonMove        `json:"moves"`
	} `json:"games"`
}

type jsonMove struct {
	SAN            string       `json:"san"`
	UCI            string       `json:"uci"`
	Captured       string       `json:"captured"`
	FEN            string       `json:"fen"`
	Hash           string       `json:"hash"`
	Comments       []string     `json:"comments"`
	CommentsBefore []string     `json:"commentsBefore"`
	Variations     [][]jsonMove `json:"variations"`
}

// decodeJSON fails the test unless text is exactly one JSON document.
func decodeJSON(t *testing.T, text string) jsonDocument {
	t.Helper()
	var doc jsonDocument
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatalf("not one JSON document: %v\n%s", err, text)
	}
	return doc
}

func TestJSONOutputIsOneDocument(t *testing.T) {
	first := writeTestFile(t, "a.pgn", pgnGame("a", "1. e4 *"))
	second := writeTestFile(t, "b.pgn", pgnGame("b", "1. d4 *"))

	stdout, _, _ := runForStatus(t, "-s", "-J", first, second)

	doc := decodeJSON(t, stdout)
	if len(doc.Games) != 2 || doc.Games[0].Tags["Event"] != "a" || doc.Games[1].Tags["Event"] != "b" {
		t.Errorf("games = %+v, want a then b", doc.Games)
	}
}

func TestJSONOutputWithoutMatchesHasAnEmptyGameList(t *testing.T) {
	stdout, _, _ := runForStatus(t, "-s", "-J", "-p", "Nobody", writeTestFile(t, "in.pgn", pgnGame("a", "1. e4 *")))

	var doc map[string][]any
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("not a JSON document: %v\n%q", err, stdout)
	}
	if want := (map[string][]any{"games": {}}); !reflect.DeepEqual(doc, want) {
		t.Errorf("document = %v, want %v", doc, want)
	}
}

func TestJSONTagOptions(t *testing.T) {
	input := writeTestFile(t, "in.pgn", pgnGame("a", "1. e4 *", `[ECO "B00"]`))

	roster, _, _ := runForStatus(t, "-s", "-J", "-7", input)
	none, _, _ := runForStatus(t, "-s", "-J", "-notags", input)

	rosterTags := decodeJSON(t, roster).Games[0].Tags
	if _, hasECO := rosterTags["ECO"]; hasECO || rosterTags["Event"] != "a" {
		t.Errorf("-7 tags = %v, want Event and no ECO", rosterTags)
	}
	if tags := decodeJSON(t, none).Games[0].Tags; len(tags) != 0 {
		t.Errorf("-notags tags = %v, want none", tags)
	}
}

func TestJSONMoveOptions(t *testing.T) {
	stdout, _, _ := runForStatus(t, "-s", "-J", "-noclocks", "-fencomments", "-hashcomments",
		writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 {[%clk 0:05:00] good} *")))

	move := decodeJSON(t, stdout).Games[0].Moves[0]
	if want := []string{"good"}; !reflect.DeepEqual(move.Comments, want) {
		t.Errorf("comments = %q, want %q", move.Comments, want)
	}
	if want := "rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b KQkq e3 0 1"; move.FEN != want {
		t.Errorf("fen = %q, want %q", move.FEN, want)
	}
	// Published Polyglot key for the position after 1. e4.
	if want := "823c9b50fd114196"; move.Hash != want {
		t.Errorf("hash = %q, want %q", move.Hash, want)
	}
}

func TestJSONCommentsBeforeMoves(t *testing.T) {
	stdout, _, _ := runForStatus(t, "-s", "-J", writeTestFile(t, "in.pgn",
		pgnGame("a", "{start} 1. e4 e5 ({before} 1... c5) *")+"{for b}\n"+pgnGame("b", "1. d4 *")))

	games := decodeJSON(t, stdout).Games
	if len(games) != 2 {
		t.Fatalf("got %d games, want 2", len(games))
	}
	got := [][]string{games[0].Comments, games[0].Moves[1].Variations[0][0].CommentsBefore, games[1].Comments}
	if want := [][]string{{"start"}, {"before"}, {"for b"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("comments = %q, want %q", got, want)
	}
}

func TestJSONCommentsAfterMoves(t *testing.T) {
	stdout, _, _ := runForStatus(t, "-s", "-J", writeTestFile(t, "in.pgn",
		pgnGame("nag", "1. e4 $1 {after} *")+pgnGame("variation", "1. e4 (1. d4) {after} *")))

	games := decodeJSON(t, stdout).Games
	if len(games) != 2 {
		t.Fatalf("got %d games, want 2", len(games))
	}
	got := [][]string{games[0].Moves[0].Comments, games[1].Moves[0].Comments}
	if want := [][]string{{"after"}, {"after"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("comments = %q, want %q", got, want)
	}
}

func TestRepeatedTagAfterACommentStartsANewGame(t *testing.T) {
	input := writeTestFile(t, "in.pgn", "[Event \"first\"]\n\n{no moves}\n"+pgnGame("second", "1. e4 *"))

	stdout, _, _ := runForStatus(t, "-s", input)

	if got, want := eventsIn(stdout), []string{"first", "second"}; !reflect.DeepEqual(got, want) {
		t.Errorf("games = %q, want %q", got, want)
	}
}

func TestJSONHasNoCaptureForABishopMoveToTheEnPassantSquare(t *testing.T) {
	stdout, _, _ := runForStatus(t, "-s", "-J", writeTestFile(t, "in.pgn", pgnGame("g", "1. d2d4 a7a6 2. c1f4 d7d5 3. f4d6 *")))

	moves := decodeJSON(t, stdout).Games[0].Moves
	if got := moves[4].Captured; got != "" {
		t.Errorf("captured by f4d6 = %q, want nothing", got)
	}
}

func TestJSONNamesThePawnCapturedEnPassant(t *testing.T) {
	stdout, _, _ := runForStatus(t, "-s", "-J", writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 a6 2. e5 d5 3. exd6 *")))

	moves := decodeJSON(t, stdout).Games[0].Moves
	if got := []string{moves[3].Captured, moves[4].Captured}; !reflect.DeepEqual(got, []string{"", "pawn"}) {
		t.Errorf("captured by d5 and exd6 = %q, want nothing and pawn", got)
	}
}

func TestJSONSplitVariationsAreGamesInOneDocument(t *testing.T) {
	stdout, _, _ := runForStatus(t, "-s", "-J", "-splitvariants", writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 (1. d4) *")))

	games := decodeJSON(t, stdout).Games
	if len(games) != 2 || games[0].Moves[0].SAN != "e4" || games[1].Moves[0].SAN != "d4" {
		t.Errorf("games = %+v, want e4 then d4", games)
	}
}

func TestJSONECOFilesAreDocuments(t *testing.T) {
	base := filepath.Join(t.TempDir(), "out")
	runForStatus(t, "-s", "-J", "-E", "1", "-o", base+".json", writeTestFile(t, "in.pgn",
		pgnGame("a", "1. e4 *", `[ECO "C20"]`)+pgnGame("b", "1. d4 *", `[ECO "D00"]`)+pgnGame("c", "1. e4 e5 *", `[ECO "C20"]`)))

	c, d := decodeJSON(t, readTestFile(t, base+"_C.json")), decodeJSON(t, readTestFile(t, base+"_D.json"))
	if len(c.Games) != 2 || c.Games[0].Tags["Event"] != "a" || c.Games[1].Tags["Event"] != "c" || len(d.Games) != 1 || d.Games[0].Tags["Event"] != "b" {
		t.Errorf("files hold %+v and %+v, want a and c, then b", c.Games, d.Games)
	}
}

func TestJSONSplitFilesAreDocuments(t *testing.T) {
	base := filepath.Join(t.TempDir(), "out.json")
	runForStatus(t, "-s", "-J", "-#", "2", "-o", base,
		writeTestFile(t, "in.pgn", pgnGame("a", "1. e4 *")+pgnGame("b", "1. d4 *")+pgnGame("c", "1. c4 *")))

	first := decodeJSON(t, readTestFile(t, strings.TrimSuffix(base, ".json")+"_1.json"))
	second := decodeJSON(t, readTestFile(t, strings.TrimSuffix(base, ".json")+"_2.json"))
	if len(first.Games) != 2 || len(second.Games) != 1 || second.Games[0].Tags["Event"] != "c" {
		t.Errorf("files hold %+v and %+v, want a and b, then c", first.Games, second.Games)
	}
}

func TestJSONDuplicateFileIsADocument(t *testing.T) {
	duplicates := filepath.Join(t.TempDir(), "dup.json")
	runForStatus(t, "-s", "-J", "-D", "-d", duplicates,
		writeTestFile(t, "in.pgn", pgnGame("a", "1. e4 *")+pgnGame("b", "1. e4 *")+pgnGame("c", "1. e4 *")))

	doc := decodeJSON(t, readTestFile(t, duplicates))
	if len(doc.Games) != 2 || doc.Games[0].Tags["Event"] != "b" || doc.Games[1].Tags["Event"] != "c" {
		t.Errorf("duplicates = %+v, want b then c", doc.Games)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // G304: path is in the test's temporary directory
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestSplitOutputKeepsAnExistingOutputFile(t *testing.T) {
	base := filepath.Join(t.TempDir(), "out.pgn")
	if err := os.WriteFile(base, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}

	runForStatus(t, "-s", "-#", "1", "-o", base, writeTestFile(t, "in.pgn", pgnGame("a", "1. e4 *")))

	if got := readTestFile(t, base); got != "keep" {
		t.Errorf("existing file = %q, want it unchanged", got)
	}
	if got := eventsIn(readTestFile(t, strings.TrimSuffix(base, ".pgn")+"_1.pgn")); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("split file holds %q, want a", got)
	}
}

func TestRunsWithoutAMainOutputKeepAnExistingOutputFile(t *testing.T) {
	for name, args := range map[string][]string{"report mode": {"-r"}, "ECO split": {"-E", "1"}} {
		t.Run(name, func(t *testing.T) {
			base := filepath.Join(t.TempDir(), "out.pgn")
			if err := os.WriteFile(base, []byte("keep"), 0o600); err != nil {
				t.Fatal(err)
			}

			_, stderr, status := runForStatus(t, append(args, "-o", base, writeTestFile(t, "in.pgn", pgnGame("a", "1. e4 *", `[ECO "C20"]`)))...)

			if got := readTestFile(t, base); got != "keep" || status != 0 {
				t.Errorf("existing file = %q with status %d, want it unchanged with status 0\nstderr: %s", got, status, stderr)
			}
		})
	}
}

func TestSplitPatternWithAnEscapedPercentSign(t *testing.T) {
	dir := t.TempDir()

	runForStatus(t, "-s", "-#", "1", "-splitpattern", filepath.Join(dir, "%%s_%d.pgn"), writeTestFile(t, "in.pgn", pgnGame("a", "1. e4 *")))

	if got := eventsIn(readTestFile(t, filepath.Join(dir, "%s_1.pgn"))); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("file holds %q, want a", got)
	}
}

func TestSplitOutputWithAnExistingSplitFile(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		split string
		want  []string
	}{
		{"game count split replaces the file", []string{"-#", "5"}, "out_1.pgn", []string{"new"}},
		{"game count split with -a keeps the games", []string{"-#", "5", "-a"}, "out_1.pgn", []string{"old", "new"}},
		{"ECO split replaces the file", []string{"-E", "1"}, "out_C.pgn", []string{"new"}},
		{"ECO split with -a keeps the games", []string{"-E", "1", "-a"}, "out_C.pgn", []string{"old", "new"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			split := filepath.Join(dir, tt.split)
			if err := os.WriteFile(split, []byte(pgnGame("old", "1. d4 *")), 0o600); err != nil {
				t.Fatal(err)
			}
			input := writeTestFile(t, "in.pgn", pgnGame("new", "1. e4 *", `[ECO "C20"]`))

			runForStatus(t, append(append([]string{"-s", "-o", filepath.Join(dir, "out.pgn")}, tt.args...), input)...)

			if got := eventsIn(readTestFile(t, split)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("split file holds %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReportModeNamesIllegalMoveAndWritesNoGame(t *testing.T) {
	stdout, stderr, status := runForStatus(t, "-r", writeTestFile(t, "in.pgn", pgnGame("bad", "1. e4 e5 2. Ke3 *")))

	if stdout != "" || status != 0 {
		t.Errorf("stdout = %q with status %d, want no output with status 0", stdout, status)
	}
	if want := "in.pgn: game at line 1: illegal move at ply 3: Ke3\n"; !strings.HasSuffix(stderr, want) {
		t.Errorf("stderr = %q, want suffix %q", stderr, want)
	}
}

func TestValidateReportsTheReasonWithManyWorkers(t *testing.T) {
	_, stderr, _ := runForStatus(t, "-validate", "-workers", "4",
		writeTestFile(t, "in.pgn", strings.Repeat(pgnGame("bad", "1. e4 e5 2. Ke3 *"), 50)))

	if got := strings.Count(stderr, "illegal move at ply 3: Ke3"); got != 50 {
		t.Errorf("reported %d illegal games, want 50\nstderr: %s", got, preview200(stderr))
	}
}

func TestInvalidRequestsFail(t *testing.T) {
	input := writeTestFile(t, "in.pgn", pgnGame("a", "1. e4 *"))
	blocked := filepath.Join(t.TempDir(), "out.pgn")
	if err := os.Mkdir(strings.TrimSuffix(blocked, ".pgn")+"_1.pgn", 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(strings.TrimSuffix(blocked, ".pgn")+"_unknown.pgn", 0o750); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"missing input file", []string{input + ".missing"}, "Error opening file " + input + ".missing"},
		{"directory as input file", []string{filepath.Dir(input)}, "Error parsing " + filepath.Dir(input)},
		{"unknown output format", []string{"-W", "xyz", input}, `invalid -W "xyz": use san,`},
		{"unknown ECO level", []string{"-E", "9", input}, "invalid -E 9: use 1, 2 or 3"},
		{"negative ECO level", []string{"-E", "-1", input}, "invalid -E -1: use 1, 2 or 3"},
		{"ECO file has the name of a directory", []string{"-E", "1", "-o", blocked, input}, "Error writing output"},
		{"cql not with two operands", []string{"-cql", "(not mate check)", input}, `"not" takes one operand, got 2`},
		{"JSON output with append", []string{"-J", "-a", input}, "-a cannot be used with -J"},
		{"selectonly is not a number", []string{"-selectonly", "abc", input}, `invalid -selectonly "abc": "abc" is not a game number`},
		{"skipmatching has a zero", []string{"-skipmatching", "1,0", input}, `invalid -skipmatching "1,0": "0" is not a game number`},
		{"splitpattern without a number", []string{"-#", "1", "-splitpattern", "same.pgn", input}, `invalid -splitpattern "same.pgn"`},
		{"material pattern with an unknown piece", []string{"-z", "Q:x", input}, "invalid character 'x'"},
		{"material pattern with two colons", []string{"-y", "Q:q:q", input}, "more than one colon"},
		{"split file has the name of a directory", []string{"-#", "1", "-o", blocked, input}, "Error writing output"},
		{"cql unknown filter", []string{"-cql", "foo", input}, `unknown filter "foo"`},
		{"cql square off the board", []string{"-cql", "piece K z9", input}, `expected a square, got "z9"`},
		{"cql extra parenthesis", []string{"-cql", "mate)", input}, `expected a filter, got ")"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, status := runForStatus(t, tt.args...)
			if status != 1 || !strings.Contains(stderr, tt.wantErr) || stdout != "" {
				t.Errorf("status %d, stderr %q, stdout %q; want status 1, %q and no output", status, stderr, stdout, tt.wantErr)
			}
		})
	}
}

// manyGames returns count games named g1, g2, ... that have the same moves and
// different start positions.
func manyGames(count int, moves string) string {
	var sb strings.Builder
	for i := 1; i <= count; i++ {
		n := strconv.Itoa(i)
		sb.WriteString(pgnGame("g"+n, moves, `[SetUp "1"]`, `[FEN "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 `+n+`"]`))
	}
	return sb.String()
}

func TestParallelRunsMatchASequentialRun(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		pgn       string
		wantGames int
	}{
		{"order", nil, manyGames(600, "1. e4 e5 *"), 600},
		{"stopafter", []string{"-stopafter", "5"}, manyGames(600, "1. e4 e5 *"), 5},
		{"duplicates", []string{"-D"}, duplicatePairs(200), 200},
		{"same setup", []string{"-deletesamesetup"}, strings.Repeat(manyGames(1250, "1. e4 e5 *"), 2), 1250},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := writeTestFile(t, "in.pgn", tt.pgn)
			sequential, _, _ := runForStatus(t, append(append([]string{"-s", "-workers", "1"}, tt.args...), input)...)
			parallel, stderr, status := runForStatus(t, append(append([]string{"-s", "-workers", "8"}, tt.args...), input)...)
			if got := len(eventsIn(sequential)); got != tt.wantGames || status != 0 {
				t.Fatalf("got %d games with status %d, want %d with status 0: %s", got, status, tt.wantGames, preview200(stderr))
			}
			if parallel != sequential {
				t.Errorf("parallel events = %q, want %q", firstEvents(parallel), firstEvents(sequential))
			}
		})
	}
}

// duplicatePairs returns count pairs of adjacent games. The two games of a pair
// have the same moves and different Event tags.
func duplicatePairs(count int) string {
	var sb strings.Builder
	for i := 1; i <= count; i++ {
		moves := strings.Repeat("Nf3 Nf6 Ng1 Ng8 ", i) + "*"
		sb.WriteString(pgnGame("first"+strconv.Itoa(i), moves))
		sb.WriteString(pgnGame("second"+strconv.Itoa(i), moves))
	}
	return sb.String()
}

func preview200(s string) string { return s[:min(len(s), 200)] }

func firstEvents(pgn string) []string {
	events := eventsIn(pgn)
	return events[:min(len(events), 10)]
}
