package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// sixGames has the games g1 to g6. Tal has the white pieces in g2, g4 and g6.
func sixGames() string {
	const moves = "1. e4 e5 2. Nf3 *"
	return pgnGame("g1", moves, `[White "Keres"]`) + pgnGame("g2", moves, `[White "Tal"]`) +
		pgnGame("g3", moves, `[White "Keres"]`) + pgnGame("g4", moves, `[White "Tal"]`) +
		pgnGame("g5", moves, `[White "Keres"]`) + pgnGame("g6", moves, `[White "Tal"]`)
}

func TestGameNumbers(t *testing.T) {
	// The second game with the moves e4 e5 Nf3 is a duplicate.
	withDuplicate := pgnGame("a", "1. e4 e5 2. Nf3 *") + pgnGame("a2", "1. e4 e5 2. Nf3 *") + pgnGame("b", "1. d4 *") + pgnGame("c", "1. c4 *")
	tests := []struct {
		name string
		args []string
		pgn  string
		want []string
	}{
		{"selectonly counts the matched games", []string{"-Tw", "Tal", "--selectonly", "1"}, sixGames(), []string{"g2"}},
		{"selectonly with the last matched game", []string{"-Tw", "Tal", "--selectonly", "3"}, sixGames(), []string{"g6"}},
		{"selectonly with a range", []string{"--selectonly", "2:3"}, sixGames(), []string{"g2", "g3"}},
		{"selectonly with a range of one game", []string{"--selectonly", "2:2"}, sixGames(), []string{"g2"}},
		{"selectonly with numbers and ranges in any order", []string{"--selectonly", "6,3:4,1"}, sixGames(), []string{"g1", "g3", "g4", "g6"}},
		{"selectonly with a number after the last game", []string{"--selectonly", "5:9"}, sixGames(), []string{"g5", "g6"}},
		{"selectonly counts only the unique games", []string{"-D", "--selectonly", "2:3"}, withDuplicate, []string{"b", "c"}},
		{"skipmatching counts the matched games", []string{"-Tw", "Tal", "--skipmatching", "2"}, sixGames(), []string{"g2", "g6"}},
		{"skipmatching with a range", []string{"--skipmatching", "1:2,6"}, sixGames(), []string{"g3", "g4", "g5"}},
		{"skipmatching leaves out a selected game", []string{"--selectonly", "2:5", "--skipmatching", "3"}, sixGames(), []string{"g2", "g4", "g5"}},
		{"firstgame counts the games of the input", []string{"-Tw", "Tal", "--firstgame", "3"}, sixGames(), []string{"g4", "g6"}},
		{"firstgame with the first game", []string{"--firstgame", "1"}, sixGames(), []string{"g1", "g2", "g3", "g4", "g5", "g6"}},
		{"firstgame after the last game", []string{"--firstgame", "7"}, sixGames(), []string{}},
		{"firstgame with selectonly", []string{"-Tw", "Tal", "--firstgame", "3", "--selectonly", "1"}, sixGames(), []string{"g4"}},
		{"gamelimit counts the games of the input", []string{"-Tw", "Tal", "--gamelimit", "4"}, sixGames(), []string{"g2", "g4"}},
		{"gamelimit of zero is no limit", []string{"--gamelimit", "0"}, sixGames(), []string{"g1", "g2", "g3", "g4", "g5", "g6"}},
		{"gamelimit after the last game", []string{"--gamelimit", "7"}, sixGames(), []string{"g1", "g2", "g3", "g4", "g5", "g6"}},
		{"firstgame with gamelimit", []string{"--firstgame", "2", "--gamelimit", "3"}, sixGames(), []string{"g2", "g3"}},
		{"firstgame equal to gamelimit", []string{"--firstgame", "3", "--gamelimit", "3"}, sixGames(), []string{"g3"}},
		{"deletesamesetup compares only the matched games", []string{"-Tw", "Tal", "--deletesamesetup"}, sixGames(), []string{"g2"}},
	}
	for _, tt := range tests {
		for _, workers := range []string{"1", "4"} {
			t.Run(tt.name+" with "+workers+" workers", func(t *testing.T) {
				args := append([]string{"-s", "--workers", workers}, tt.args...)
				stdout, stderr, status := runForStatus(t, append(args, writeTestFile(t, "in.pgn", tt.pgn))...)
				if got := eventsIn(stdout); !reflect.DeepEqual(got, tt.want) || status != 0 {
					t.Errorf("games = %v with status %d, want %v with status 0\nstderr: %s", got, status, tt.want, stderr)
				}
			})
		}
	}
}

func TestGameNumbersContinueInTheNextFile(t *testing.T) {
	second := pgnGame("h1", "1. e4 *") + pgnGame("h2", "1. d4 *") + pgnGame("h3", "1. c4 *")
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"firstgame", []string{"--firstgame", "6"}, []string{"g6", "h1", "h2", "h3"}},
		{"gamelimit", []string{"--firstgame", "5", "--gamelimit", "7"}, []string{"g5", "g6", "h1"}},
		{"selectonly", []string{"--selectonly", "6:8"}, []string{"g6", "h1", "h2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"-s"}, tt.args...)
			stdout, _, _ := runForStatus(t, append(args, writeTestFile(t, "a.pgn", sixGames()), writeTestFile(t, "b.pgn", second))...)
			if got := eventsIn(stdout); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("games = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGameLimitDoesNotReadTheRestOfTheInput(t *testing.T) {
	input := writeTestFile(t, "in.pgn", pgnGame("a", "1. e4 *")+pgnGame("b", "1. d4 *")+pgnGame("c", "1. nonsense *"))

	stdout, stderr, status := runForStatus(t, "--gamelimit", "2", input, input+".missing")

	if want := "2 game(s) matched out of 2.\n"; stderr != want || status != 0 {
		t.Errorf("stderr = %q with status %d, want %q with status 0", stderr, status, want)
	}
	if got, want := eventsIn(stdout), []string{"a", "b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("games = %v, want %v", got, want)
	}
}

func TestSelectOnlyStopsAfterTheLastSelectedGame(t *testing.T) {
	input := writeTestFile(t, "in.pgn", sixGames())

	_, stderr, status := runForStatus(t, "-s", "--selectonly", "5:6,1", input, input+".missing")

	if stderr != "" || status != 0 {
		t.Errorf("stderr = %q with status %d, want no message, because the program does not need the second file", stderr, status)
	}
}

func TestTheCountIncludesMatchedGamesWithoutOutput(t *testing.T) {
	input := writeTestFile(t, "in.pgn", sixGames())

	stdout, stderr, _ := runForStatus(t, "-Tw", "Tal", "--skipmatching", "1:2", input)

	if got, want := eventsIn(stdout), []string{"g6"}; !reflect.DeepEqual(got, want) {
		t.Errorf("games = %v, want %v", got, want)
	}
	if want := "3 game(s) matched out of 6.\n"; stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
}

func TestFileForGamesThatDoNotMatch(t *testing.T) {
	illegal := pgnGame("bad", "1. e4 e5 2. Ke3 *", `[White "Keres"]`)
	tests := []struct {
		name      string
		args      []string
		pgn       string
		wantMatch []string
		wantOther []string
	}{
		{"tag filter", []string{"-Tw", "Tal"}, sixGames(), []string{"g2", "g4", "g6"}, []string{"g1", "g3", "g5"}},
		{"negated tag filter", []string{"-Tw", "Tal", "-n"}, sixGames(), []string{"g1", "g3", "g5"}, []string{"g2", "g4", "g6"}},
		{"no filter", nil, sixGames(), []string{"g1", "g2", "g3", "g4", "g5", "g6"}, []string{}},
		{"games before firstgame", []string{"-Tw", "Tal", "--firstgame", "3"}, sixGames(), []string{"g4", "g6"}, []string{"g1", "g2", "g3", "g5"}},
		{"games after gamelimit", []string{"-Tw", "Tal", "--gamelimit", "3"}, sixGames(), []string{"g2"}, []string{"g1", "g3"}},
		{"matched games without output", []string{"-Tw", "Tal", "--skipmatching", "1"}, sixGames(), []string{"g4", "g6"}, []string{"g1", "g3", "g5"}},
		{"invalid game", []string{"-Tw", "Tal", "--validate"}, sixGames() + illegal, []string{"g2", "g4", "g6"}, []string{"g1", "g3", "g5"}},
		{"suppressmatched", []string{"-Tw", "Tal", "--suppressmatched"}, sixGames(), []string{}, []string{"g1", "g3", "g5"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			other := filepath.Join(t.TempDir(), "other.pgn")
			args := append([]string{"-s", "--nonmatching", other}, tt.args...)

			stdout, stderr, status := runForStatus(t, append(args, writeTestFile(t, "in.pgn", tt.pgn))...)

			if status != 0 {
				t.Fatalf("status %d, stderr %q", status, stderr)
			}
			if got := eventsIn(stdout); !reflect.DeepEqual(got, tt.wantMatch) {
				t.Errorf("games that match = %v, want %v", got, tt.wantMatch)
			}
			if got := eventsIn(readTestFile(t, other)); !reflect.DeepEqual(got, tt.wantOther) {
				t.Errorf("games that do not match = %v, want %v", got, tt.wantOther)
			}
		})
	}
}

func TestOutputOptionsApplyToGamesThatDoNotMatch(t *testing.T) {
	other := filepath.Join(t.TempDir(), "other.pgn")
	input := writeTestFile(t, "in.pgn", pgnGame("a", "1. e4 (1. d4 d5) e5 2. Nf3 *", `[White "Keres"]`))

	runForStatus(t, "-s", "-Tw", "Tal", "--nonmatching", other, "-7", "--detag", "Site", "--plylimit", "2", "-V", "--nomovenumbers", input)

	want := "[Event \"a\"]\n[Date \"????.??.??\"]\n[Round \"?\"]\n[White \"Keres\"]\n[Black \"?\"]\n[Result \"*\"]\n\ne4 e5 *\n\n"
	if got := readTestFile(t, other); got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestTagsAreAddedToGamesThatDoNotMatch(t *testing.T) {
	other := filepath.Join(t.TempDir(), "other.pgn")
	input := writeTestFile(t, "in.pgn", pgnGame("a", "1. e4 e5 2. Nf3 *", `[White "Keres"]`))

	runForStatus(t, "-s", "-Tw", "Tal", "--nonmatching", other, "--plycount", input)

	if got := readTestFile(t, other); !strings.Contains(got, `[PlyCount "3"]`) {
		t.Errorf("file = %q, want the tag PlyCount with 3", got)
	}
}

func TestJSONFileForGamesThatDoNotMatch(t *testing.T) {
	other := filepath.Join(t.TempDir(), "other.json")

	stdout, _, _ := runForStatus(t, "-s", "-J", "-Tw", "Tal", "--nonmatching", other, writeTestFile(t, "in.pgn", sixGames()))

	for name, document := range map[string]struct {
		text string
		want []string
	}{
		"games that match":        {stdout, []string{"g2", "g4", "g6"}},
		"games that do not match": {readTestFile(t, other), []string{"g1", "g3", "g5"}},
	} {
		events := []string{}
		for _, game := range decodeJSON(t, document.text).Games {
			events = append(events, game.Tags["Event"])
		}
		if !reflect.DeepEqual(events, document.want) {
			t.Errorf("%s = %v, want %v", name, events, document.want)
		}
	}
}

func TestStandardOutputForGamesThatDoNotMatch(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		want       []string
		wantInFile []string // the games in the file of -o
	}{
		{"instead of the games that match", []string{"--suppressmatched"}, []string{"g1", "g3", "g5"}, nil},
		{"with the games that match", nil, []string{"g1", "g2", "g3", "g4", "g5", "g6"}, nil},
		{"with a file for the games that match", []string{"-o", "DIR/out.pgn"}, []string{"g1", "g3", "g5"}, []string{"g2", "g4", "g6"}},
		{"with split files for the games that match", []string{"-#", "9", "--splitpattern", "DIR/%d.pgn"}, []string{"g1", "g3", "g5"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeFiles(t, map[string]string{"in.pgn": sixGames(), "out.pgn": ""})
			args := append(tt.args, "-Tw", "Tal", "--nonmatching", "stdout", "DIR/in.pgn")

			stdout, stderr, status := runForStatus(t, inDir(dir, append([]string{"-s"}, args...))...)
			inJSON, _, _ := runForStatus(t, inDir(dir, append([]string{"-s", "-J"}, args...))...)

			if got := eventsIn(stdout); !reflect.DeepEqual(got, tt.want) || stderr != "" || status != 0 {
				t.Errorf("status %d, stderr %q, games %q, want %q", status, stderr, got, tt.want)
			}
			var events []string
			for _, game := range decodeJSON(t, inJSON).Games {
				events = append(events, game.Tags["Event"])
			}
			if !reflect.DeepEqual(events, tt.want) {
				t.Errorf("games in JSON %q, want %q", events, tt.want)
			}
		})
	}
}

func TestReportModeKeepsTheFilesForGames(t *testing.T) {
	dir := writeFiles(t, map[string]string{"in.pgn": sixGames(), "same.pgn": "keep", "other.pgn": "keep"})

	runForStatus(t, inDir(dir, []string{"-r", "-Tw", "Tal", "-D", "-d", "DIR/same.pgn", "--nonmatching", "DIR/other.pgn", "DIR/in.pgn"})...)

	for _, name := range []string{"same.pgn", "other.pgn"} {
		if got := readTestFile(t, filepath.Join(dir, name)); got != "keep" {
			t.Errorf("%s = %q, want it unchanged", name, got)
		}
	}
}

func TestReportModeWritesNoGamesToTheStandardOutput(t *testing.T) {
	stdout, _, status := runForStatus(t, "-r", "-Tw", "Tal", "--nonmatching", "stdout", writeTestFile(t, "in.pgn", sixGames()))

	if stdout != "" || status != 0 {
		t.Errorf("status %d, stdout %q; want status 0 and no output", status, stdout)
	}
}

func TestAnOutputFileReplacesALongerFile(t *testing.T) {
	const want = "[Event \"a\"]\n\n1. e4 *\n\n"
	dir := writeFiles(t, map[string]string{
		"in.pgn":  pgnGame("a", "1. e4 *", `[White "Tal"]`) + pgnGame("a", "1. e4 *", `[White "Keres"]`),
		"out.pgn": strings.Repeat("old text\n", 100), "other.pgn": strings.Repeat("old text\n", 100), "tags.txt": "Event\n",
	})

	runForStatus(t, inDir(dir, []string{"-s", "-Tw", "Tal", "-R", "DIR/tags.txt", "--xroster", "-o", "DIR/out.pgn", "--nonmatching", "DIR/other.pgn", "DIR/in.pgn"})...)

	for _, name := range []string{"out.pgn", "other.pgn"} {
		if got := readTestFile(t, filepath.Join(dir, name)); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

// Two outputs in one file would destroy parts of each other.
func TestOneFileForTwoOutputsIsAnError(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"output and duplicates", []string{"-D", "-o", "DIR/x.pgn", "-d", "DIR/x.pgn"}},
		{"output and games that do not match", []string{"-o", "DIR/x.pgn", "--nonmatching", "DIR/x.pgn"}},
		{"output with another name of the same file", []string{"-o", "DIR/x.pgn", "--nonmatching", "DIR/./x.pgn"}},
		{"log and output", []string{"-l", "DIR/x.pgn", "-o", "DIR/x.pgn"}},
		{"split file and duplicates", []string{"-D", "-#", "1", "-o", "DIR/x.pgn", "-d", "DIR/x_1.pgn"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeFiles(t, map[string]string{"in.pgn": sixGames()})

			_, stderr, status := runForStatus(t, inDir(dir, append(tt.args, "DIR/in.pgn"))...)

			if want := "the program already writes to this file"; status != 1 || !strings.Contains(stderr, want) {
				t.Errorf("status %d, stderr %q; want status 1 and %q", status, stderr, want)
			}
		})
	}
}

func TestTheNullDeviceCanHaveTwoOutputs(t *testing.T) {
	input := writeTestFile(t, "in.pgn", sixGames())

	_, stderr, status := runForStatus(t, "-s", "-D", "-d", os.DevNull, "--nonmatching", os.DevNull, input)

	if status != 0 || stderr != "" {
		t.Errorf("status %d, stderr %q; want status 0 and no message", status, stderr)
	}
}
