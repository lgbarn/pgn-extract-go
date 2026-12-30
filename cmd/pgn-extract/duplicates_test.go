package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestCheckFiles(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"PGN file", []string{"-c", "DIR/a.pgn"}, []string{"b", "c"}},
		{"list of PGN files", []string{"-c", "DIR/list.txt"}, []string{"c"}},
		{"list of PGN files with a depth", []string{"-c", "DIR/list.txt", "-fuzzydepth", "1"}, []string{"c"}},
		{"list without files", []string{"-c", "DIR/empty.txt"}, []string{"a", "b", "c"}},
		{"games in a file with another extension", []string{"-c", "DIR/games.txt"}, []string{"b", "c"}},
		{"PGN file that starts with a move", []string{"-c", "DIR/MOVES.PGN"}, []string{"b", "c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeFiles(t, map[string]string{
				"a.pgn":     pgnGame("old a", "1. a4 *"),
				"b.pgn":     pgnGame("old b", "1. b4 *"),
				"games.txt": "\n" + pgnGame("old a", "1. a4 *"),
				"MOVES.PGN": "1. a4 *\n",
				"empty.txt": "# no files\n",
				"list.txt":  "# the files of the collection\n\nDIR/a.pgn\n  DIR/b.pgn  \n",
				"in.pgn":    pgnGame("a", "1. a4 *") + pgnGame("b", "1. b4 *") + pgnGame("c", "1. c4 *"),
			})

			stdout, stderr, status := runForStatus(t, inDir(dir, append([]string{"-s", "-D"}, append(tt.args, "DIR/in.pgn")...))...)

			if got := eventsIn(stdout); !reflect.DeepEqual(got, tt.want) || status != 0 {
				t.Errorf("status %d, games = %q, want %q\nstderr: %s", status, got, tt.want, stderr)
			}
		})
	}
}

func TestNumberOfGamesInTheCheckFiles(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"a.pgn":    pgnGame("a", "1. a4 *") + pgnGame("b", "1. b4 *"),
		"b.pgn":    pgnGame("c", "1. c4 *"),
		"in.pgn":   pgnGame("a", "1. a4 *") + pgnGame("d", "1. d4 *"),
		"list.txt": "DIR/a.pgn\nDIR/b.pgn\n",
	})

	_, stderr, _ := runForStatus(t, inDir(dir, []string{"-D", "-c", "DIR/list.txt", "DIR/in.pgn"})...)

	if want := "Loaded 3 games from check file\n1 game(s) output, 1 duplicate(s) out of 2.\n"; stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
}

func TestCheckFileFromTheStandardInput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no /dev/stdin")
	}
	old := pgnGame("old", "1. a4 *")
	file, err := os.Open(writeTestFile(t, "old.pgn", old))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	tests := []struct {
		name  string
		stdin io.ReadSeeker
	}{
		{"pipe", strings.NewReader(old)},
		{"file", file},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := writeTestFile(t, "in.pgn", pgnGame("a", "1. a4 *")+pgnGame("b", "1. b4 *"))
			run := func() (stdout, stderr string) {
				if _, err := tt.stdin.Seek(0, io.SeekStart); err != nil {
					t.Fatal(err)
				}
				var outBuf, errBuf strings.Builder
				cmd := exec.Command(buildTestBinary(t), "-s", "-D", "-c", "/dev/stdin", input) //nolint:gosec,noctx // G204: test runs the built binary
				cmd.Stdin, cmd.Stdout, cmd.Stderr = tt.stdin, &outBuf, &errBuf
				_ = cmd.Run() // a failure has a message in stderr
				return outBuf.String(), errBuf.String()
			}

			stdout, stderr := run()
			// macOS sometimes gives an error, or the data of the wrong process, if two processes
			// open /dev/stdin at the same moment. An error of the program stays after 20 runs.
			for i := 1; i < 20 && stderr != ""; i++ {
				stdout, stderr = run()
			}

			if got, want := eventsIn(stdout), []string{"b"}; !reflect.DeepEqual(got, want) || stderr != "" {
				t.Errorf("games = %q, stderr %q; want %q and no message", got, stderr, want)
			}
		})
	}
}

func TestAMissingFileInACheckListStopsTheProgram(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.pgn")
	list := writeTestFile(t, "list.txt", missing+"\n")

	stdout, stderr, status := runForStatus(t, "-D", "-c", list, writeTestFile(t, "in.pgn", pgnGame("a", "1. a4 *")))

	if want := "Error opening check file " + missing; status != 1 || stdout != "" || !strings.HasPrefix(stderr, want) {
		t.Errorf("status %d, stdout %q, stderr %q; want status 1, no games and %q", status, stdout, stderr, want)
	}
}

func TestFuzzyDepthZeroComparesTheLastPosition(t *testing.T) {
	const games = "1. Nf3 Nf6 2. Nc3 Nc6 *"
	input := writeTestFile(t, "in.pgn",
		pgnGame("first", games)+pgnGame("other order", "1. Nc3 Nc6 2. Nf3 Nf6 *")+pgnGame("shorter", "1. Nf3 Nf6 2. Nc3 *"))
	check := writeTestFile(t, "check.pgn", pgnGame("old", games))
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"no depth", []string{"-D"}, []string{"first", "other order", "shorter"}},
		{"depth 0", []string{"-D", "-fuzzydepth", "0"}, []string{"first", "shorter"}},
		{"depth 0 with a check file", []string{"-D", "-fuzzydepth", "0", "-c", check}, []string{"shorter"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, _, _ := runForStatus(t, append(append([]string{"-s"}, tt.args...), input)...)

			if got := eventsIn(stdout); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("games = %q, want %q", got, tt.want)
			}
		})
	}
}

// The option -Z of the C version stores the table of games in a file. It does not change the
// games that the program finds.
func TestTheOptionForAnExternalTableChangesNoGame(t *testing.T) {
	input := writeTestFile(t, "in.pgn", pgnGame("a", "1. a4 *")+pgnGame("b", "1. a4 *")+pgnGame("c", "1. c4 *"))

	stdout, stderr, status := runForStatus(t, "-Z", "-D", input)

	if got, want := eventsIn(stdout), []string{"a", "c"}; !reflect.DeepEqual(got, want) || status != 0 {
		t.Errorf("status %d, games = %q, want %q", status, got, want)
	}
	if want := "2 game(s) output, 1 duplicate(s) out of 3.\n"; stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
}

func TestDuplicateFileNamesTheInputFiles(t *testing.T) {
	const game = "{old} 1. a4 *"
	tests := []struct {
		name string
		args []string
		want []string // the move sections of the duplicate file
	}{
		{"two files", []string{"DIR/a.pgn", "DIR/b.pgn"}, []string{
			"{From: DIR/b.pgn} {First found in: DIR/a.pgn} {old} 1. a4 *",
			"{From: DIR/b.pgn} {First found in: DIR/b.pgn} 1. c4 *",
		}},
		{"two files and a depth", []string{"-fuzzydepth", "1", "DIR/a.pgn", "DIR/b.pgn"}, []string{
			"{From: DIR/b.pgn} {First found in: DIR/a.pgn} {old} 1. a4 *",
			"{From: DIR/b.pgn} {First found in: DIR/b.pgn} 1. c4 *",
		}},
		{"check file", []string{"-c", "DIR/a.pgn", "DIR/copy.pgn"}, []string{"{From: DIR/copy.pgn} {First found in: DIR/a.pgn} {old} 1. a4 *"}},
		{"check file and a depth", []string{"-fuzzydepth", "0", "-c", "DIR/a.pgn", "DIR/copy.pgn"},
			[]string{"{From: DIR/copy.pgn} {First found in: DIR/a.pgn} {old} 1. a4 *"}},
		{"list of files", []string{"-f", "DIR/list.txt"}, []string{"{From: DIR/copy.pgn} {First found in: DIR/a.pgn} {old} 1. a4 *"}},
		{"one file", []string{"DIR/twice.pgn"}, []string{"{old} 1. a4 *"}},
		{"no comments", []string{"-C", "DIR/a.pgn", "DIR/copy.pgn"}, []string{"1. a4 *"}},
		{"name with braces", []string{"DIR/a{1}.pgn", "DIR/copy.pgn"}, []string{"{From: DIR/copy.pgn} {First found in: DIR/a(1).pgn} {old} 1. a4 *"}},
		{"split variations", []string{"-splitvariants", "DIR/a.pgn", "DIR/variation.pgn"}, []string{
			"{From: DIR/variation.pgn} {First found in: DIR/a.pgn} 1. a4 *",
			"{From: DIR/variation.pgn} {First found in: DIR/a.pgn} 1. b4 *",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeFiles(t, map[string]string{
				"a.pgn":         pgnGame("a", game),
				"a{1}.pgn":      pgnGame("a", game),
				"copy.pgn":      pgnGame("copy", game),
				"b.pgn":         pgnGame("a", game) + pgnGame("c", "1. c4 *") + pgnGame("c", "1. c4 *"),
				"twice.pgn":     pgnGame("a", game) + pgnGame("a", game),
				"variation.pgn": pgnGame("a", "1. a4 (1. b4) *"),
				"list.txt":      "DIR/a.pgn\nDIR/copy.pgn\n",
			})

			stdout, stderr, status := runForStatus(t, inDir(dir, append([]string{"-s", "-w", "1000", "-D", "-d", "DIR/out.pgn"}, tt.args...))...)

			got := linesIn(strings.ReplaceAll(readTestFile(t, filepath.Join(dir, "out.pgn")), dir, "DIR"))
			if !reflect.DeepEqual(got, tt.want) || status != 0 {
				t.Errorf("status %d, duplicates = %q, want %q\nstderr: %s", status, got, tt.want, stderr)
			}
			if strings.Contains(stdout, "ound in") {
				t.Errorf("the output has a comment of the duplicate file:\n%s", stdout)
			}
		})
	}
}

func TestDuplicateFileNamesTheStandardInput(t *testing.T) {
	check := writeTestFile(t, "check.pgn", pgnGame("a", "1. a4 *"))
	duplicates := filepath.Join(t.TempDir(), "out.pgn")
	cmd := exec.Command(buildTestBinary(t), "-s", "-D", "-w", "1000", "-d", duplicates, "-c", check) //nolint:gosec,noctx // G204: test runs the built binary
	cmd.Stdin = strings.NewReader(pgnGame("a", "1. a4 *"))
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}

	want := []string{"{From: stdin} {First found in: " + check + "} 1. a4 *"}
	if got := linesIn(readTestFile(t, duplicates)); !reflect.DeepEqual(got, want) {
		t.Errorf("duplicates = %q, want %q", got, want)
	}
}

// With -U the output has the duplicates. The comments belong only to the duplicate file.
func TestOutputOfOnlyDuplicatesHasNoFileNames(t *testing.T) {
	first, second := writeTestFile(t, "a.pgn", pgnGame("a", "1. a4 *")), writeTestFile(t, "b.pgn", pgnGame("b", "1. a4 *"))
	duplicates := filepath.Join(t.TempDir(), "out.pgn")

	stdout, _, _ := runForStatus(t, "-s", "-U", "-w", "1000", "-d", duplicates, first, second)

	if got, want := linesIn(stdout), []string{"1. a4 *"}; !reflect.DeepEqual(got, want) {
		t.Errorf("output = %q, want %q", got, want)
	}
	want := []string{"{From: " + second + "} {First found in: " + first + "} 1. a4 *"}
	if got := linesIn(readTestFile(t, duplicates)); !reflect.DeepEqual(got, want) {
		t.Errorf("duplicates = %q, want %q", got, want)
	}
}
