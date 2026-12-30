package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// threeGames returns games with 4, 1 and 4 half-moves. The last game ends with mate.
func threeGames() string {
	return pgnGame("four", "1. e4 e5 2. Nf3 Nc6 *", `[White "Tal"]`) +
		pgnGame("one", "1. d4 *", `[White "Anand"]`) +
		pgnGame("mate", "1. f3 e5 2. g4 {a blunder} Qh4# 0-1", `[White "Tal"]`)
}

func TestCQLSort(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"greatest first, and equal games in the order of the input", []string{"-cql", "sort ply"}, []string{"four", "mate", "one"}},
		{"smallest first", []string{"-cql", "terminal sort min ply"}, []string{"one", "four", "mate"}},
		{"only games that match", []string{"-cql", "sort ply >= 4"}, []string{"four", "mate"}},
		{"with another filter", []string{"-cql", "sort ply", "-p", "Tal"}, []string{"four", "mate"}},
		{"best game", []string{"-cql", "terminal sort min ply", "-stopafter", "1"}, []string{"one"}},
		{"one worker", []string{"-cql", "sort ply", "-workers", "1"}, []string{"four", "mate", "one"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, _ := runPgnExtract(t, append(tt.args, "-s", writeTestFile(t, "in.pgn", threeGames()))...)
			if got := eventsIn(stdout); !slices.Equal(got, tt.want) {
				t.Errorf("the output has the games %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCQLSortsTheGamesOfAllFiles(t *testing.T) {
	first := writeTestFile(t, "first.pgn", pgnGame("one", "1. d4 *"))
	second := writeTestFile(t, "second.pgn", pgnGame("two", "1. e4 e5 *"))
	stdout, stderr := runPgnExtract(t, "-cql", "sort ply", first, second)
	if got, want := eventsIn(stdout), []string{"two", "one"}; !slices.Equal(got, want) {
		t.Errorf("the output has the games %v, want %v", got, want)
	}
	if !strings.Contains(stderr, "2 game(s) matched out of 2") {
		t.Errorf("the report is %q, want 2 games", stderr)
	}
}

func TestCQLSortKeepsTheFileNamesForWarnings(t *testing.T) {
	const start = `[SetUp "1"]
[FEN "4k3/8/8/8/8/8/8/4K2R w K - 0 1"]`
	first := writeTestFile(t, "first.pgn", pgnGame("one", "1. Kd2 *", start))
	second := writeTestFile(t, "second.pgn", pgnGame("two", "1. Kd2 Kd7 *", start))
	_, stderr := runPgnExtract(t, "-s", "-W", "cm", "-cql", "sort ply", first, second)
	const warning = ": game at line 1: the Chessmaster format has no place for the start position of this game\n"
	if want := second + warning + first + warning; stderr != want {
		t.Errorf("the program reports %q, want %q", stderr, want)
	}
}

func TestCQLChangesTheOutput(t *testing.T) {
	const query = `mate comment("mate by " a->K) settag("Length" ply)`
	stdout, _ := runPgnExtract(t, "-s", "-cql", query, writeTestFile(t, "in.pgn", threeGames()))
	if want := "1. f3 e5 2. g4 {a blunder} 2... Qh4# {mate by h4} 0-1"; moveText(stdout) != want {
		t.Errorf("the moves are %q, want %q", moveText(stdout), want)
	}
	if !strings.Contains(stdout, `[Length "4"]`) {
		t.Errorf("the output has no Length tag:\n%s", stdout)
	}
}

func TestNegatedCQLAddsNoComments(t *testing.T) {
	// The query matches all games, and the other filter only one of them.
	stdout, _ := runPgnExtract(t, "-s", "-n", "-cql", `comment "found"`, "-p", "Anand", writeTestFile(t, "in.pgn", threeGames()))
	if got, want := eventsIn(stdout), []string{"four", "mate"}; !slices.Equal(got, want) {
		t.Errorf("the output has the games %v, want %v", got, want)
	}
	if strings.Contains(stdout, "found") {
		t.Errorf("the output has a comment of the query:\n%s", stdout)
	}
}

func TestCQLMessages(t *testing.T) {
	const query = `terminal persistent Games+=1 message("power " power .) mate`
	stdout, stderr := runPgnExtract(t, "-s", "-cql", query, writeTestFile(t, "in.pgn", threeGames()))
	if got, want := eventsIn(stdout), []string{"mate"}; !slices.Equal(got, want) {
		t.Errorf("the output has the games %v, want %v", got, want)
	}
	want := "game 1, move 3 (wtm): power 78\ngame 2, move 1 (btm): power 78\ngame 3, move 3 (wtm): power 78\nGames: 3\n"
	if stderr != want {
		t.Errorf("the program reports %q, want %q", stderr, want)
	}
}

func TestCQLRemembersGamesInTheOrderOfTheInput(t *testing.T) {
	var input strings.Builder
	for i := range 100 {
		input.WriteString(pgnGame(fmt.Sprint(i), "1. e4 *", fmt.Sprintf(`[White "Player %d"]`, i%3)))
	}
	const query = `dictionary Seen initial not Seen[player white] Seen[player white]=1`
	stdout, _ := runPgnExtract(t, "-s", "-workers", "8", "-cql", query, writeTestFile(t, "in.pgn", input.String()))
	if got, want := eventsIn(stdout), []string{"0", "1", "2"}; !slices.Equal(got, want) {
		t.Errorf("the output has the games %v, want %v", got, want)
	}
}

func TestCQLFileWithHeaderAndComments(t *testing.T) {
	const query = `cql(input other.pgn output other-out.pgn matchcount 1)
// The king moves to the middle.
mate  // at the end
/// "the end"
`
	stdout, _ := runPgnExtract(t, "-s", "-cql-file", writeTestFile(t, "query.cql", query), writeTestFile(t, "in.pgn", threeGames()))
	if want := "1. f3 e5 2. g4 {a blunder} 2... Qh4# {the end} 0-1"; moveText(stdout) != want {
		t.Errorf("the moves are %q, want %q", moveText(stdout), want)
	}
}
