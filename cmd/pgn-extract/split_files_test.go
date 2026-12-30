package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// filesIn returns the names of the files in a folder, in alphabetical order.
func filesIn(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// eventsInFiles returns the events of the games in each file of a folder.
func eventsInFiles(t *testing.T, dir string) map[string][]string {
	t.Helper()
	events := map[string][]string{}
	for _, name := range filesIn(t, dir) {
		events[name] = eventsIn(readTestFile(t, filepath.Join(dir, name)))
	}
	return events
}

func TestNumbersOfSplitFiles(t *testing.T) {
	input := writeTestFile(t, "in.pgn", pgnGame("a", "1. a4 *")+pgnGame("b", "1. b4 *")+pgnGame("c", "1. c4 *"))
	tests := []struct {
		name string
		args []string
		want map[string][]string
	}{
		{"games in a file", []string{"-#", "2"}, map[string][]string{"out_1.pgn": {"a", "b"}, "out_2.pgn": {"c"}}},
		{"number of the first file", []string{"-#", "2,100"}, map[string][]string{"out_100.pgn": {"a", "b"}, "out_101.pgn": {"c"}}},
		{"first file is number 0", []string{"-#", "1,0"}, map[string][]string{"out_0.pgn": {"a"}, "out_1.pgn": {"b"}, "out_2.pgn": {"c"}}},
		{"number of the first file in a pattern", []string{"-#", "2,7", "-splitpattern", "PATTERN"}, map[string][]string{"part-007.txt": {"a", "b"}, "part-008.txt": {"c"}}},
		{"no games in a file is no split", []string{"-#", "0,5"}, map[string][]string{"out.pgn": {"a", "b", "c"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			args := []string{"-s", "-o", filepath.Join(dir, "out.pgn")}
			for _, arg := range tt.args {
				args = append(args, strings.Replace(arg, "PATTERN", filepath.Join(dir, "part-%03d.txt"), 1))
			}

			_, stderr, status := runForStatus(t, append(args, input)...)

			if got := eventsInFiles(t, dir); !reflect.DeepEqual(got, tt.want) || status != 0 {
				t.Errorf("status %d, files %q, want %q\nstderr: %s", status, got, tt.want, stderr)
			}
		})
	}
}

func TestSplitNeedsUnsignedNumbers(t *testing.T) {
	for _, value := range []string{"x", "", "1,", ",5", "1,2,3", "-1", "1,-2", "1.5", "2 ,3"} {
		t.Run(value, func(t *testing.T) {
			dir := t.TempDir()

			_, stderr, status := runForStatus(t, "-#", value, "-o", filepath.Join(dir, "out.pgn"),
				writeTestFile(t, "in.pgn", pgnGame("a", "1. a4 *")))

			want := `invalid value "` + value + `" for flag -#: use the number of games in a file, and optionally a comma and the number of the first file, such as 250,100`
			if status != 2 || !strings.Contains(stderr, want) {
				t.Errorf("status %d, want 2 and %q\nstderr: %s", status, want, preview200(stderr))
			}
			if files := filesIn(t, dir); len(files) != 0 {
				t.Errorf("the program wrote %q", files)
			}
		})
	}
}

// The extension of a split file tells what it holds. The names are the ones of the C version.
func TestExtensionsOfSplitFiles(t *testing.T) {
	tests := []struct {
		name   string
		format []string
		want   string
	}{
		{"san", nil, "pgn"},
		{"uci", []string{"-W", "uci"}, "pgn"},
		{"fen", []string{"-W", "fen"}, "fen"},
		{"epd", []string{"-W", "epd"}, "epd"},
		{"cm", []string{"-W", "cm"}, "cm"},
		{"json", []string{"-J"}, "json"},
		{"json has its own moves", []string{"-J", "-W", "fen"}, "json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			args := append([]string{"-s", "-o", filepath.Join(dir, "out.txt")}, tt.format...)
			input := writeTestFile(t, "in.pgn", pgnGame("a", "1. a4 *", `[ECO "A00"]`))

			runForStatus(t, append(args, "-#", "1", input)...)
			runForStatus(t, append(args, "-E", "3", input)...)

			if got, want := filesIn(t, dir), []string{"out_1." + tt.want, "out_A00." + tt.want}; !reflect.DeepEqual(got, want) {
				t.Errorf("files = %q, want %q", got, want)
			}
		})
	}
}

// The events are the ECO codes of the games. Some databases divide the codes further.
func TestECOFilesWithLongCodes(t *testing.T) {
	codes := []string{"B12", "B12j", "B12j1", "b12J2", "B12abcdefgh", "B12/7", "B12/../../x", "B1j", "F12j", "none"}
	var games strings.Builder
	for _, code := range codes {
		games.WriteString(pgnGame(code, "1. e4 *", `[ECO "`+code+`"]`))
	}
	games.WriteString(pgnGame("no code", "1. e4 *"))
	unknown := []string{"B1j", "F12j", "none", "no code"}
	tests := []struct {
		level string
		want  map[string][]string
	}{
		{"3", map[string][]string{
			"out_B12.pgn":     {"B12", "B12j", "B12j1", "b12J2", "B12abcdefgh", "B12/7", "B12/../../x"},
			"out_unknown.pgn": unknown,
		}},
		{"4", map[string][]string{
			"out_B12.pgn": {"B12", "B12/7", "B12/../../x"}, "out_B12j.pgn": {"B12j", "B12j1", "b12J2"}, "out_B12a.pgn": {"B12abcdefgh"},
			"out_unknown.pgn": unknown,
		}},
		{"5", map[string][]string{
			"out_B12.pgn": {"B12", "B12/7", "B12/../../x"}, "out_B12j.pgn": {"B12j"}, "out_B12j1.pgn": {"B12j1"}, "out_B12j2.pgn": {"b12J2"},
			"out_B12ab.pgn": {"B12abcdefgh"}, "out_unknown.pgn": unknown,
		}},
		{"10", map[string][]string{
			"out_B12.pgn": {"B12", "B12/7", "B12/../../x"}, "out_B12j.pgn": {"B12j"}, "out_B12j1.pgn": {"B12j1"}, "out_B12j2.pgn": {"b12J2"},
			"out_B12abcdefg.pgn": {"B12abcdefgh"}, "out_unknown.pgn": unknown,
		}},
	}
	for _, tt := range tests {
		t.Run("level "+tt.level, func(t *testing.T) {
			dir := t.TempDir()

			_, stderr, status := runForStatus(t, "-s", "-E", tt.level, "-o", filepath.Join(dir, "out.pgn"), writeTestFile(t, "in.pgn", games.String()))

			if got := eventsInFiles(t, dir); !reflect.DeepEqual(got, tt.want) || status != 0 {
				t.Errorf("status %d, files %q, want %q\nstderr: %s", status, got, tt.want, stderr)
			}
		})
	}
}

// linesIn returns the move sections of the games in the output.
func linesIn(stdout string) []string {
	var lines []string
	for i, part := range strings.Split(strings.TrimSpace(stdout), "\n\n") {
		if i%2 == 1 { // each game is a tag section and a move section
			lines = append(lines, part)
		}
	}
	return lines
}

// The C version writes the same games for the depths 0 to 3.
func TestSplitVariationsDepth(t *testing.T) {
	const (
		game     = "1. e4 e5 (1... c5 2. Nf3 (2. c3 d5 (2... Nf6 3. e5) 3. exd5) 2... d6) (1... e6 2. d4) 2. Nf3 1-0"
		mainLine = "1. e4 e5 2. Nf3 1-0"
		sicilian = "1. e4 c5 2. Nf3 d6 *"
		alapin   = "1. e4 c5 2. c3 d5 3. exd5 *"
		attack   = "1. e4 c5 2. c3 Nf6 3. e5 *"
		french   = "1. e4 e6 2. d4 *"
	)
	all := []string{mainLine, sicilian, alapin, attack, french}
	firstLevel := []string{mainLine, sicilian, french}
	input := writeTestFile(t, "in.pgn", pgnGame("g", game, `[Result "1-0"]`))
	argsFile := writeTestFile(t, "args.txt", "--splitvariants 1\n")
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"no depth", []string{"-splitvariants", input}, all},
		{"no depth and the option at the end", []string{input, "-splitvariants"}, all},
		{"depth 0", []string{"-splitvariants=0", input}, all},
		{"depth 1", []string{"-splitvariants=1", input}, firstLevel},
		{"depth 2", []string{"-splitvariants=2", input}, []string{mainLine, sicilian, alapin, french}},
		{"depth 3", []string{"-splitvariants=3", input}, all},
		{"depth as the next argument", []string{"-splitvariants", "1", input}, firstLevel},
		{"depth as the next argument after two hyphens", []string{"--splitvariants", "1", input}, firstLevel},
		{"depth as the last argument", []string{input, "--splitvariants", "1"}, firstLevel},
		{"depth in a file with arguments", []string{"-A", argsFile, input}, firstLevel},
		{"off", []string{"-splitvariants", "-splitvariants=false", input}, []string{strings.ReplaceAll(game, "(", "( ")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, status := runForStatus(t, append([]string{"-s", "-w", "1000"}, tt.args...)...)

			if got := linesIn(stdout); !reflect.DeepEqual(got, tt.want) || status != 0 {
				t.Errorf("status %d, games = %q, want %q\nstderr: %s", status, got, tt.want, stderr)
			}
		})
	}
}

func TestSplitVariationsNeedsAnUnsignedDepth(t *testing.T) {
	for _, value := range []string{"x", "-1", "1.5"} {
		stdout, stderr, status := runForStatus(t, "-splitvariants="+value, writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 (1. d4) *")))

		want := fmt.Sprintf("invalid boolean value %q for -splitvariants: use the depth of the variations, or 0 for all variations", value)
		if status != 2 || stdout != "" || !strings.HasPrefix(stderr, want) {
			t.Errorf("status %d, stdout %q, stderr %q; want status 2, no games and %q", status, stdout, preview200(stderr), want)
		}
	}
}

// Only the argument directly after -splitvariants can be its depth.
func TestInputFileWithANumberAsName(t *testing.T) {
	dir := writeFiles(t, map[string]string{"1": pgnGame("g", "1. e4 (1. d4 (1. c4)) *")})
	cmd := exec.Command(buildTestBinary(t), "-splitvariants", "-s", "1") //nolint:gosec,noctx // G204: test runs the built binary
	cmd.Dir = dir

	stdout, err := cmd.Output()

	if got, want := linesIn(string(stdout)), []string{"1. e4 *", "1. d4 *", "1. c4 *"}; !reflect.DeepEqual(got, want) || err != nil {
		t.Errorf("games = %q, %v; want %q", got, err, want)
	}
}

// The result of a game does not belong to its variations.
func TestResultsOfSplitVariations(t *testing.T) {
	input := writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 e5 (1... c5 2. Nf3) (1... e6 0-1) 2. Nf3 1-0", `[Result "1-0"]`))

	stdout, _, _ := runForStatus(t, "-s", "-splitvariants", input)
	document, _, _ := runForStatus(t, "-s", "-splitvariants", "-J", input)

	wantTags := []string{`Result "1-0"`, `Result "*"`, `Result "0-1"`}
	if got := tagsIn(stdout, "Result"); !reflect.DeepEqual(got, wantTags) {
		t.Errorf("tags = %q, want %q", got, wantTags)
	}
	wantLines := []string{"1. e4 e5 2. Nf3 1-0", "1. e4 c5 2. Nf3 *", "1. e4 e6 0-1"}
	if got := linesIn(stdout); !reflect.DeepEqual(got, wantLines) {
		t.Errorf("games = %q, want %q", got, wantLines)
	}
	games := decodeJSON(t, document).Games
	inJSON := make([]string, 0, len(games))
	for _, game := range games {
		inJSON = append(inJSON, `Result "`+game.Tags["Result"]+`"`)
	}
	if !reflect.DeepEqual(inJSON, wantTags) {
		t.Errorf("results in JSON = %q, want %q", inJSON, wantTags)
	}
}
