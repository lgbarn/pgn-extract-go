package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// inDir replaces DIR in each argument with dir.
func inDir(dir string, args []string) []string {
	replaced := make([]string, 0, len(args))
	for _, arg := range args {
		replaced = append(replaced, strings.ReplaceAll(arg, "DIR", dir))
	}
	return replaced
}

// writeFiles writes the files in a new temporary directory and returns its name.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(strings.ReplaceAll(content, "DIR", dir)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestAnInputFileIsNotOverwritten(t *testing.T) {
	game := pgnGame("a", "1. e4 *", `[ECO "C20"]`)
	tests := []struct {
		name  string
		args  []string
		input string
	}{
		{"output file", []string{"-o", "DIR/in.pgn", "DIR/in.pgn"}, "in.pgn"},
		{"output file with -a", []string{"-a", "-o", "DIR/in.pgn", "DIR/in.pgn"}, "in.pgn"},
		{"output file is the second input", []string{"-o", "DIR/in.pgn", "DIR/other.pgn", "DIR/in.pgn"}, "in.pgn"},
		{"output file is a link to the input", []string{"-o", "DIR/link.pgn", "DIR/in.pgn"}, "in.pgn"},
		{"output file is in the file list", []string{"-f", "DIR/list.txt", "-o", "DIR/in.pgn"}, "in.pgn"},
		{"output file is the file list", []string{"-f", "DIR/list.txt", "-o", "DIR/list.txt"}, "list.txt"},
		{"output file is the check file", []string{"-c", "DIR/in.pgn", "-o", "DIR/in.pgn", "DIR/other.pgn"}, "in.pgn"},
		{"output file is in the list of check files", []string{"-c", "DIR/list.txt", "-o", "DIR/in.pgn", "DIR/other.pgn"}, "in.pgn"},
		{"output file is the list of check files", []string{"-c", "DIR/list.txt", "-o", "DIR/list.txt", "DIR/other.pgn"}, "list.txt"},
		{"output file is the ECO file", []string{"-e", "DIR/in.pgn", "-o", "DIR/in.pgn", "DIR/other.pgn"}, "in.pgn"},
		{"output file is the tag file", []string{"-t", "DIR/tags.txt", "-o", "DIR/tags.txt", "DIR/in.pgn"}, "tags.txt"},
		{"output file is the first of two tag files", []string{"-t", "DIR/tags.txt", "-t", "DIR/more.txt", "-o", "DIR/tags.txt", "DIR/in.pgn"}, "tags.txt"},
		{"output file is the variation file", []string{"-v", "DIR/moves.txt", "-o", "DIR/moves.txt", "DIR/in.pgn"}, "moves.txt"},
		{"output file is the position file", []string{"-x", "DIR/moves.txt", "-o", "DIR/moves.txt", "DIR/in.pgn"}, "moves.txt"},
		{"output file is the material file of -z", []string{"-z", "DIR/material.txt", "-o", "DIR/material.txt", "DIR/in.pgn"}, "material.txt"},
		{"output file is the material file of -y", []string{"-y", "DIR/material.txt", "-o", "DIR/material.txt", "DIR/in.pgn"}, "material.txt"},
		{"output file is the tag roster", []string{"-R", "DIR/roster.txt", "-o", "DIR/roster.txt", "DIR/in.pgn"}, "roster.txt"},
		{"output file is the CQL file", []string{"-cql-file", "DIR/query.cql", "-o", "DIR/query.cql", "DIR/in.pgn"}, "query.cql"},
		{"output file is the argument file", []string{"-A", "DIR/args.txt", "-o", "DIR/args.txt", "DIR/in.pgn"}, "args.txt"},
		{"output file is the file that the argument file names", []string{"-A", "DIR/nested.txt", "-o", "DIR/args.txt", "DIR/in.pgn"}, "args.txt"},
		{"duplicate file", []string{"-D", "-d", "DIR/in.pgn", "DIR/in.pgn"}, "in.pgn"},
		{"file for games that do not match", []string{"--nonmatching", "DIR/in.pgn", "DIR/in.pgn"}, "in.pgn"},
		{"log file", []string{"-l", "DIR/in.pgn", "DIR/in.pgn"}, "in.pgn"},
		{"log file with append", []string{"-L", "DIR/in.pgn", "DIR/in.pgn"}, "in.pgn"},
		{"game count split file", []string{"-#", "1", "-o", "DIR/out.pgn", "DIR/out_1.pgn"}, "out_1.pgn"},
		{"ECO split file", []string{"-E", "1", "-o", "DIR/out.pgn", "DIR/out_C.pgn"}, "out_C.pgn"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeFiles(t, map[string]string{
				"in.pgn": game, "other.pgn": game, "out_1.pgn": game, "out_C.pgn": game,
				"nested.txt": "-A DIR/args.txt\n", "more.txt": "Event \"b\"\n",
				"list.txt": "DIR/in.pgn\n", "tags.txt": "Event \"a\"\n", "moves.txt": "e4\n", "query.cql": "wtm", "args.txt": "-7\n", "roster.txt": "White\n", "material.txt": "Q Q\n",
			})
			if err := os.Link(filepath.Join(dir, "in.pgn"), filepath.Join(dir, "link.pgn")); err != nil {
				t.Fatal(err)
			}
			before := readTestFile(t, filepath.Join(dir, tt.input))

			_, stderr, status := runForStatus(t, inDir(dir, tt.args)...)

			if after := readTestFile(t, filepath.Join(dir, tt.input)); after != before {
				t.Errorf("input file = %q, want it unchanged", after)
			}
			if status != 1 || !strings.Contains(stderr, "the program also reads this file") {
				t.Errorf("status %d, stderr %q; want status 1 and the reason", status, stderr)
			}
		})
	}
}

func TestAnErrorInAnOptionKeepsTheOutputFile(t *testing.T) {
	const content = "[Event \"from the last run\"]\n\n1. d4 *\n\n"
	tests := []struct {
		name string
		args []string
	}{
		{"material", []string{"-z", "Q:x"}},
		{"description of material", []string{"--materialy", "x"}},
		{"file with move lines", []string{"-v", "DIR/bad.txt"}},
		{"file with positions", []string{"-x", "DIR/bad.txt"}},
		{"file with tags", []string{"-t", "DIR/bad.txt"}},
		{"position", []string{"-Tf", "x"}},
		{"hash code", []string{"-H", "x"}},
		{"date", []string{"-Td", "x"}},
		{"CQL query", []string{"-cql", "x"}},
		{"check file that does not exist", []string{"-c", "DIR/missing.pgn"}},
		{"list of check files that does not exist", []string{"-c", "DIR/missing.txt"}},
		{"ECO file that does not exist", []string{"-e", "DIR/missing.pgn"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeFiles(t, map[string]string{"in.pgn": pgnGame("a", "1. e4 *"), "out.pgn": content, "bad.txt": "?\n"})
			args := append(tt.args, "-o", "DIR/out.pgn", "DIR/in.pgn")

			_, stderr, status := runForStatus(t, inDir(dir, args)...)

			if got := readTestFile(t, filepath.Join(dir, "out.pgn")); got != content || status != 1 {
				t.Errorf("output file = %q with status %d, want it unchanged with status 1\nstderr: %s", got, status, stderr)
			}
		})
	}
}

func TestStandardInputFileIsNotOverwritten(t *testing.T) {
	game := pgnGame("a", "1. e4 *")
	path := writeTestFile(t, "in.pgn", game)
	stdin, err := os.Open(path) //nolint:gosec // G304: the test made the file
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	var stderr bytes.Buffer
	cmd := exec.Command(buildTestBinary(t), "-o", path) //nolint:gosec,noctx // G204: test runs the built binary
	cmd.Stdin = stdin
	cmd.Stderr = &stderr

	_ = cmd.Run() // the exit status is checked below

	if got := readTestFile(t, path); got != game {
		t.Errorf("input file = %q, want it unchanged", got)
	}
	if status := cmd.ProcessState.ExitCode(); status != 1 || !strings.Contains(stderr.String(), "the program also reads this file") {
		t.Errorf("status %d, stderr %q; want status 1 and the reason", status, stderr.String())
	}
}

// A device is not a file that a write can destroy. runForStatus gives the null device as
// standard input.
func TestTheNullDeviceCanBeInputAndOutput(t *testing.T) {
	_, stderr, status := runForStatus(t, "-o", os.DevNull)

	if want := "0 game(s) matched out of 0.\n"; status != 0 || stderr != want {
		t.Errorf("status %d, stderr %q; want status 0 and %q", status, stderr, want)
	}
}

// The program reads the whole check file before it writes, so this is a safe way to add
// only the new games to a collection.
func TestAppendToTheCheckFileAddsTheNewGames(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"have.pgn": pgnGame("old", "1. d4 *"),
		"in.pgn":   pgnGame("same", "1. d4 *") + pgnGame("new", "1. e4 *"),
	})

	_, stderr, status := runForStatus(t, inDir(dir, []string{"-D", "-c", "DIR/have.pgn", "-a", "-o", "DIR/have.pgn", "DIR/in.pgn"})...)

	got := eventsIn(readTestFile(t, filepath.Join(dir, "have.pgn")))
	if want := []string{"old", "new"}; !reflect.DeepEqual(got, want) || status != 0 {
		t.Errorf("check file holds %q with status %d, want %q with status 0\nstderr: %s", got, status, want, stderr)
	}
}

func TestOptionsAndInputFilesInAnyOrder(t *testing.T) {
	won := pgnGame("won", "1. e4 1-0", `[Result "1-0"]`)
	lost := pgnGame("lost", "1. d4 0-1", `[Result "0-1"]`)
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"option after the file", []string{"DIR/a.pgn", "-Tr", "1-0"}, []string{"won"}},
		{"option between two files", []string{"DIR/a.pgn", "-Tr", "1-0", "DIR/b.pgn"}, []string{"won", "won"}},
		{"options on both sides", []string{"-Tr", "0-1", "DIR/a.pgn", "-n"}, []string{"won"}},
		{"file in the argument file and option on the command line", []string{"-A", "DIR/args.txt", "-Tr", "1-0"}, []string{"won"}},
		{"names after two hyphens are files", []string{"-Tr", "1-0", "--", "DIR/a.pgn", "DIR/b.pgn"}, []string{"won", "won"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeFiles(t, map[string]string{"a.pgn": won + lost, "b.pgn": lost + won, "args.txt": "'DIR/a.pgn'\n"})

			stdout, stderr, status := runForStatus(t, inDir(dir, tt.args)...)

			if got := eventsIn(stdout); !reflect.DeepEqual(got, tt.want) || status != 0 {
				t.Errorf("games = %q with status %d, want %q with status 0\nstderr: %s", got, status, tt.want, stderr)
			}
		})
	}
}

func TestATextAfterTwoHyphensIsNotAnOption(t *testing.T) {
	input := writeTestFile(t, "in.pgn", pgnGame("a", "1. e4 *"))
	for _, name := range []string{"-n", "-A"} {
		_, stderr, status := runForStatus(t, "--", name, input)

		if want := "Error opening file " + name + ": "; status != 1 || !strings.HasPrefix(stderr, want) {
			t.Errorf("status %d, stderr %q; want status 1 and %q", status, stderr, want)
		}
	}
}

func TestTagSubstringMatch(t *testing.T) {
	games := pgnGame("full", "1. e4 *", `[White "Fischer, Robert"]`) + pgnGame("short", "1. e4 *", `[White "Fischer"]`) +
		pgnGame("other", "1. e4 *", `[White "Spassky, Boris"]`)
	tests := []struct {
		name string
		args []string
		tags string
		want []string
	}{
		{"without the option the start of the value must match", nil, `White "sky, b"`, []string{}},
		{"with the option a part of the value matches", []string{"-tagsubstr"}, `White "fischer"`, []string{"full", "short"}},
		{"a part in the middle matches", []string{"-tagsubstr"}, `White = "SKY, B"`, []string{"other"}},
		{"a text that is in no value matches nothing", []string{"-tagsubstr"}, `White "Tal"`, []string{}},
		{"not equal leaves out the games with this part", []string{"-tagsubstr"}, `White != "SKY, B"`, []string{"full", "short"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{}, tt.args...), "-t", writeTestFile(t, "tags.txt", tt.tags+"\n"), writeTestFile(t, "in.pgn", games))

			stdout, stderr, _ := runForStatus(t, args...)

			if got := eventsIn(stdout); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("games = %q, want %q\nstderr: %s", got, tt.want, stderr)
			}
		})
	}
}
