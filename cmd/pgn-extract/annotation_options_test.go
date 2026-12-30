package main

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// firstComments returns the first comment before the moves of each game.
func firstComments(stdout string) []string {
	var comments []string
	for line := range strings.Lines(stdout) {
		if text, ok := strings.CutPrefix(line, "{"); ok {
			comments = append(comments, text[:strings.IndexByte(text, '}')])
		}
	}
	return comments
}

// The numbers are the lines of the text. The C version of pgn-extract writes the same ones for
// the games with a result.
func TestLineNumbers(t *testing.T) {
	const games = `[Event "one"]
[Result "1-0"]

{pre} 1. e4 e5 (1... c5 {sharp}) 2. Nf3
Nc6 1-0

[Event "two"]

1. d4 *


; a comment before the tags
[Event "three"]

1. c4 c5
2. Nc3
*

[Event "no result"]

1. e4 {a comment
on two lines}

[Event "five"]

1. d4 *
`
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"all games", nil, []string{"MK:1:5", "MK:7:9", "MK:13:17", "MK:19:22", "MK:24:26"}},
		{"without the comments of the input", []string{"-C", "--stopafter", "2"}, []string{"MK:1:5", "MK:7:9"}},
		{"game without its first moves", []string{"--dropply", "2", "--stopafter", "1"}, []string{"MK:1:5"}},
		{"each game of a split variation", []string{"--splitvariants", "--stopafter", "1"}, []string{"MK:1:5", "MK:1:5"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{"-s", "--linenumbers", "MK"}, tt.args...), writeTestFile(t, "in.pgn", games))
			stdout, stderr, _ := runForStatus(t, args...)
			if got := firstComments(stdout); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("comments = %q, want %q\nstdout: %s\nstderr: %s", got, tt.want, stdout, stderr)
			}
		})
	}
}

func TestLineNumbersInOtherOutputs(t *testing.T) {
	game := writeTestFile(t, "in.pgn", "\n"+pgnGame("g", "{pre} 1. e4 *"))

	stdout, _, _ := runForStatus(t, "-s", "-J", "--linenumbers", "MK", game)
	if got, want := decodeJSON(t, stdout).Games[0].Comments, []string{"MK:2:4", "pre"}; !reflect.DeepEqual(got, want) {
		t.Errorf("JSON comments = %q, want %q", got, want)
	}
	stdout, _, _ = runForStatus(t, "-s", "-W", "cm", "--linenumbers", "MK", game)
	if want := "\n; MK:2:4 pre\n"; !strings.Contains(stdout, want) {
		t.Errorf("no %q in the Chessmaster output:\n%s", want, stdout)
	}
}

func TestLineNumbersNeedAMarkerWithoutBraces(t *testing.T) {
	stdout, stderr, status := runForStatus(t, "--linenumbers", "a}b", writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 *")))

	if status != 1 || stdout != "" || !strings.Contains(stderr, `invalid -linenumbers "a}b"`) {
		t.Errorf("status %d, stdout %q, stderr %q; want status 1 and a message about the marker", status, stdout, stderr)
	}
}

// The C version of pgn-extract writes the same lines, with an empty line more after the comments
// before the moves.
func TestCommentLines(t *testing.T) {
	const start = "rnbqkbnr/pppp1ppp/8/4p3/4P3/8/PPPP1PPP/RNBQKBNR w KQkq e6 0 2"
	tests := []struct {
		name  string
		args  []string
		moves string
		want  string
	}{
		{"comments of the main line", nil, "{pre one} {pre two} 1. e4 {c1} e5 {c2} {c3} 2. Nf3 *",
			"{pre one}\n{pre two}\n1. e4\n{c1}\n1... e5\n{c2}\n{c3}\n2. Nf3 *"},
		{"comments of a variation", nil, "1. e4 e5 ({v1} 1... d6 {v2} 2. d4 {v3}) {v4} 2. Nf3 $1 {n} Nc6 *",
			"1. e4 e5 (\n{v1}\n1... d6\n{v2}\n2. d4\n{v3}\n)\n{v4}\n2. Nf3 $1\n{n}\n2... Nc6 *"},
		{"variation without comments", nil, "1. e4 e5 (1... d6) 2. Nf3 *", "1. e4 e5 ( 1... d6) 2. Nf3 *"},
		{"comment after the last move", nil, "1. e4 {last} *", "1. e4\n{last}\n*"},
		{"no result after the last comment", []string{"--noresults"}, "1. e4 {last} *", "1. e4\n{last}"},
		{"comment that is longer than a line", []string{"-w", "20"}, "1. e4 {the quick brown fox jumps over it} e5 *",
			"1. e4\n{the quick brown fox\njumps over it}\n1... e5 *"},
		{"comments that other options add", []string{"-C", "--evaluation", "-F"}, "1. e4 {removed} e5 *",
			"1. e4\n{1.00}\n1... e5\n{0.00}\n{\"" + start + "\"}\n*"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{"-s", "--notags", "--commentlines"}, tt.args...), writeTestFile(t, "in.pgn", pgnGame("g", tt.moves)))
			stdout, stderr, _ := runForStatus(t, args...)
			if want := "\n" + tt.want + "\n\n"; stdout != want {
				t.Errorf("output:\n%q\nwant:\n%q\nstderr: %s", stdout, want, stderr)
			}
		})
	}
}

func TestLichessCommentFix(t *testing.T) {
	tests := []struct{ name, moves, want string }{
		{"comments before the first move of a variation", "1. e4 e5 ({v1} {v2} 1... d6 {v3} 2. d4) 2. Nf3 *",
			"1. e4 e5 ( 1... d6 {v1} {v2} {v3} 2. d4) 2. Nf3 *"},
		{"first move with a NAG", "1. e4 e5 ({v1} 1... d6 $1 {v2}) *", "1. e4 e5 ( 1... d6 {v1} $1 {v2}) *"},
		{"nested variation", "1. e4 e5 (1... d6 2. d4 ({v1} 2. Nf3 Nf6)) *", "1. e4 e5 ( 1... d6 2. d4 ( 2. Nf3 {v1} 2... Nf6)) *"},
		{"variation without moves", "1. e4 ({v1}) e5 *", "1. e4 ({v1}) 1... e5 *"},
		{"comments of the game stay", "{pre} 1. e4 {after} e5 *", "{pre} 1. e4 {after} 1... e5 *"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := movesOf(t, pgnGame("g", tt.moves), "--lichesscommentfix"); got != tt.want {
				t.Errorf("moves = %q, want %q", got, tt.want)
			}
		})
	}
}

// tagsIn returns the tags with these names in the output, without their brackets.
func tagsIn(stdout string, names ...string) []string {
	tags := []string{}
	for line := range strings.Lines(stdout) {
		tag := strings.Trim(line, "[]\n")
		if name, _, _ := strings.Cut(tag, " "); strings.HasPrefix(line, "[") && slices.Contains(names, name) {
			tags = append(tags, tag)
		}
	}
	return tags
}

func TestTotalPlyCount(t *testing.T) {
	// The main line has 3 half-moves, its variation 2, and the variation in it 2.
	const moves = "1. e4 e5 (1... c5 2. Nf3 (2. c3 d5)) 2. Nc3 *"
	const oldCounts = `[PlyCount "90"]` + "\n" + `[TotalPlyCount "91"]`
	tests := []struct {
		name string
		args []string
		tags string
		want []string
	}{
		{"moves of the variations too", []string{"--totalplycount"}, "", []string{`TotalPlyCount "7"`}},
		{"both counts", []string{"--totalplycount", "--plycount"}, "", []string{`PlyCount "3"`, `TotalPlyCount "7"`}},
		{"output without variations", []string{"--totalplycount", "-V"}, "", []string{`TotalPlyCount "3"`}},
		{"shortened game", []string{"--totalplycount", "--plylimit", "2"}, "", []string{`TotalPlyCount "6"`}},
		{"split variations", []string{"--totalplycount", "--splitvariants"}, "",
			[]string{`TotalPlyCount "3"`, `TotalPlyCount "3"`, `TotalPlyCount "4"`}},
		{"the option replaces an old count", []string{"--totalplycount"}, oldCounts, []string{`PlyCount "90"`, `TotalPlyCount "7"`}},
		{"a shortened game corrects its old counts", []string{"--dropply", "2"}, oldCounts, []string{`PlyCount "1"`, `TotalPlyCount "1"`}},
		{"split variations correct the old counts", []string{"--splitvariants"}, oldCounts,
			[]string{`PlyCount "3"`, `TotalPlyCount "3"`, `PlyCount "3"`, `TotalPlyCount "3"`, `PlyCount "4"`, `TotalPlyCount "4"`}},
		{"a shortened game without counts", []string{"--dropply", "2"}, "", []string{}},
		{"other games keep their old counts", nil, oldCounts, []string{`PlyCount "90"`, `TotalPlyCount "91"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, _ := runForStatus(t, append(append([]string{"-s"}, tt.args...), writeTestFile(t, "in.pgn", pgnGame("g", moves, tt.tags)))...)
			if got := tagsIn(stdout, "PlyCount", "TotalPlyCount"); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("counts = %q, want %q\nstderr: %s", got, tt.want, stderr)
			}
		})
	}
}

// The code of the position after 1. e4 is an example in the description of the Polyglot format.
func TestAShortenedGameCorrectsItsHashCode(t *testing.T) {
	input := writeTestFile(t, "in.pgn", pgnGame("without a code", "1. e4 e5 *")+pgnGame("g", "1. e4 e5 *", `[HashCode "0844931a6ef4b9a0"]`))

	stdout, _, _ := runForStatus(t, "-s", "--plylimit", "1", input)

	if got, want := tagsIn(stdout, "HashCode"), []string{`HashCode "823c9b50fd114196"`}; !reflect.DeepEqual(got, want) {
		t.Errorf("tags = %q, want %q", got, want)
	}
}

func TestTagsFromPlayerLists(t *testing.T) {
	ratings := writeTestFile(t, "ratings.tsv", "Tal, Mihail\t1111\n\nBotvinnik\t2690\r\n Fischer \t 2785 \nTal, Mihail\t2700\n")
	numbers := writeTestFile(t, "numbers.tsv", "Fischer\t2000016\nTal, Mihail\t4100018\n")
	allTags := []string{"BlackElo", "BlackFideId", "WhiteElo", "WhiteFideId"}
	tests := []struct {
		name string
		args []string
		tags []string
		want []string
	}{
		{"ratings, and the last line of a player counts", []string{"--addelotags", ratings},
			[]string{`[White "Tal, Mihail"]`, `[Black "Botvinnik"]`}, []string{`BlackElo "2690"`, `WhiteElo "2700"`}},
		{"FIDE numbers", []string{"--addfideidtags", numbers},
			[]string{`[White "Tal, Mihail"]`, `[Black "Fischer"]`}, []string{`BlackFideId "2000016"`, `WhiteFideId "4100018"`}},
		{"both lists", []string{"--addfideidtags", numbers, "--addelotags", ratings},
			[]string{`[White "Botvinnik"]`, `[Black "Fischer"]`}, []string{`BlackElo "2785"`, `BlackFideId "2000016"`, `WhiteElo "2690"`}},
		{"old values", []string{"--addelotags", ratings},
			[]string{`[White "Fischer"]`, `[WhiteElo "2600"]`, `[Black "Spassky"]`, `[BlackElo "2660"]`}, []string{`BlackElo "2660"`, `WhiteElo "2785"`}},
		{"only complete names match", []string{"--addelotags", ratings},
			[]string{`[White "Tal"]`, `[Black "botvinnik"]`}, []string{}},
		{"games of split variations", []string{"--addelotags", ratings, "--splitvariants"},
			[]string{`[White "Fischer"]`}, []string{`WhiteElo "2785"`, `WhiteElo "2785"`}},
		{"filters use the old values", []string{"--addelotags", ratings, "-t", writeTestFile(t, "tags.txt", `WhiteElo >= "2700"`)},
			[]string{`[White "Fischer"]`, `[WhiteElo "2600"]`}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, status := runForStatus(t, append(append([]string{"-s"}, tt.args...),
				writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 (1. d4) *", tt.tags...)))...)
			if got := tagsIn(stdout, allTags...); !reflect.DeepEqual(got, tt.want) || status != 0 {
				t.Errorf("tags = %q, want %q\nstatus %d, stderr: %s", got, tt.want, status, stderr)
			}
		})
	}
}

func TestTagsFromAPlayerListInTheGamesThatDoNotMatch(t *testing.T) {
	other := filepath.Join(t.TempDir(), "other.pgn")
	runForStatus(t, "-s", "--addelotags", writeTestFile(t, "ratings.tsv", "Tal\t2700\n"), "-Tb", "Fischer", "--nonmatching", other,
		writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 *", `[White "Tal"]`)))

	text, err := os.ReadFile(other)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := tagsIn(string(text), "WhiteElo"), []string{`WhiteElo "2700"`}; !reflect.DeepEqual(got, want) {
		t.Errorf("tags = %q, want %q", got, want)
	}
}

func TestInvalidPlayerLists(t *testing.T) {
	tests := []struct{ name, list, want string }{
		{"no tab", "Tal\t2700\n\nFischer 2785\n", "line 3: want a name, a tab and a value"},
		{"no value", "Tal\t\n", "line 1: want a name, a tab and a value"},
		{"no name", "\t2700\n", "line 1: want a name, a tab and a value"},
		{"two values", "Tal\t2700\t4100018\n", "line 1: want a name, a tab and a value"},
	}
	for _, option := range []string{"addelotags", "addfideidtags"} {
		for _, tt := range tests {
			t.Run(option+": "+tt.name, func(t *testing.T) {
				list := writeTestFile(t, "list.tsv", tt.list)
				output := writeTestFile(t, "out.pgn", "old text")

				_, stderr, status := runForStatus(t, "--"+option, list, "-o", output, writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 *")))

				if want := "Error loading -" + option + " " + list + ": " + tt.want + "\n"; status != 1 || stderr != want {
					t.Errorf("status %d, message %q; want status 1 and %q", status, stderr, want)
				}
				if text, err := os.ReadFile(output); err != nil || string(text) != "old text" {
					t.Errorf("output file = %q, %v; want no change", text, err)
				}
			})
		}
	}
}

func TestAPlayerListIsNotAnOutputFile(t *testing.T) {
	const text = "Tal\t2700\n"
	for _, option := range []string{"--addelotags", "--addfideidtags"} {
		t.Run(option, func(t *testing.T) {
			list := writeTestFile(t, "list.tsv", text)

			_, stderr, status := runForStatus(t, option, list, "-o", list, writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 *")))

			if status != 1 || !strings.Contains(stderr, "the program also reads this file") {
				t.Errorf("status %d, message %q; want status 1 and a message about the file", status, stderr)
			}
			if got, err := os.ReadFile(list); err != nil || string(got) != text {
				t.Errorf("list = %q, %v; want no change", got, err)
			}
		})
	}
}
