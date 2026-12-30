package main

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The expected values in this file come from the manual of the C version of pgn-extract, which
// describes the files of -A, and from runs of that version, unless a comment gives a different
// source.

// caroKannGames returns games with the opening of the example in the manual. Tal has White in
// three of them, and Black in one.
func caroKannGames() string {
	const exchange, advance = "1. e4 c6 2. d4 d5 3. exd5 cxd5 ", "1. e4 c6 2. d4 d5 3. e5 Bf5 "
	game := func(event, white, black, moves, result string) string {
		return pgnGame(event, moves+result, `[White "`+white+`"]`, `[Black "`+black+`"]`, `[Result "`+result+`"]`)
	}
	return game("win", "Tal", "Smyslov", exchange, "1-0") +
		game("loss", "Tal", "Botvinnik", exchange, "0-1") +
		game("advance", "Tal", "Botvinnik", advance, "1-0") +
		game("Black", "Smyslov", "Tal", exchange, "1-0") +
		game("without Tal", "Smyslov", "Botvinnik", advance, "1/2-1/2")
}

func TestArgumentFilesOfTheManual(t *testing.T) {
	const gameFiles = "% Where to output the matched games.\n:-oDIR/talgames.pgn\n% The game files to be read.\n:DIR/caro.pgn\n"
	tests := []struct {
		name      string
		arguments string
		want      []string
	}{
		{"value directly after the option", "% Select games by Tal.\n:-TpTal\n" + gameFiles,
			[]string{"win", "loss", "advance", "Black"}},
		{"criteria on the lines after the option", ":-t\nPlayer \"Tal\"\n" + gameFiles,
			[]string{"win", "loss", "advance", "Black"}},
		{"criteria and a position", ":-t\nWhite \"Tal\"\nResult \"1-0\"\n:-x\ne4 c6 d4 d5 exd5 cxd5\n" + gameFiles,
			[]string{"win"}},
		{"names of files with the criteria and the position", ":-tDIR/tags\n:-xDIR/positions\n" + gameFiles,
			[]string{"win"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeFiles(t, map[string]string{
				"caro.pgn": caroKannGames(), "args": tt.arguments,
				"tags": "White \"Tal\"\nResult \"1-0\"\n", "positions": "e4 c6 d4 d5 exd5 cxd5\n",
			})

			stdout, stderr, status := runForStatus(t, "-s", "-A", filepath.Join(dir, "args"))

			got := eventsIn(readTestFile(t, filepath.Join(dir, "talgames.pgn")))
			if !reflect.DeepEqual(got, tt.want) || stdout != "" || stderr != "" || status != 0 {
				t.Errorf("status %d, games %q, want %q\nstdout: %s\nstderr: %s", status, got, tt.want, stdout, stderr)
			}
		})
	}
}

func TestLinesAfterAnOptionInAnArgumentFile(t *testing.T) {
	tests := []struct {
		name      string
		arguments string
		want      []string
	}{
		{"-v", ":-v\ne4 c6 d4 d5 e5\n", []string{"advance", "without Tal"}},
		{"-x with two lines", ":-x\ne4 c6 d4 d5 exd5\ne4 c6 d4 d5 e5\n", []string{"win", "loss", "advance", "Black", "without Tal"}},
		{"-y", ":-y\nB2 N2\n", []string{"BB-NN"}},
		{"-z", ":-z\nB2 N2\n", []string{"BB-NN", "NN-BB"}},
		{"comments and empty lines", ":-t\n\n% comment\nWhite \"Tal\"\n\n% comment\nResult \"1-0\"\n", []string{"win", "advance"}},
		{"after the name of a file", ":-tDIR/tags\nResult \"0-1\"\n", []string{"loss"}},
		{"the same option again", ":-t\nWhite \"Tal\"\n:-C\n:-t\nResult \"0-1\"\n", []string{"loss"}},
		// Consecutive positions are a list, as in a file. This comes from the guide.
		{"list of positions with a comment in it",
			":-x\nrnbqkbnr/pp1ppppp/2p5/8/4P3/8/PPPP1PPP/RNBQKBNR\n% then\nrn1qkbnr/pp2pppp/2p5/3pPb2/3P4/8/PPP2PPP/RNBQKBNR\n",
			[]string{"advance", "without Tal"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeFiles(t, map[string]string{
				"in.pgn": caroKannGames() + pieceEndings(), "args": tt.arguments, "tags": "White \"Tal\"\n",
			})

			stdout, stderr, status := runForStatus(t, "-s", "-A", filepath.Join(dir, "args"), filepath.Join(dir, "in.pgn"))

			if got := eventsIn(stdout); !reflect.DeepEqual(got, tt.want) || stderr != "" || status != 0 {
				t.Errorf("status %d, stderr %q, games %q, want %q", status, stderr, got, tt.want)
			}
		})
	}
}

func TestTagRosterInAnArgumentFile(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"in.pgn": pgnGame("a", "1. e4 *", `[White "Tal"]`, `[Black "Keres"]`),
		"args":   ":-R\nBlack\n% comment\nWhite\n:--xroster\n",
	})

	stdout, stderr, status := runForStatus(t, "-s", "-A", filepath.Join(dir, "args"), filepath.Join(dir, "in.pgn"))

	if want := "[Black \"Keres\"]\n[White \"Tal\"]\n\n1. e4 *\n\n"; stdout != want || stderr != "" || status != 0 {
		t.Errorf("status %d, stderr %q, stdout = %q, want %q", status, stderr, stdout, want)
	}
}

// Other tests check what the options on the right do.
func TestOptionsOfTheCVersionInAnArgumentFile(t *testing.T) {
	input := writeTestFile(t, "in.pgn",
		pgnGame("mate", "1. f3 e5 2. g4 Qh4# 0-1", `[White "Tal"]`, `[Black "Euwe"]`, `[Result "0-1"]`, `[Date "1962.03.15"]`,
			`[ECO "B12"]`, `[Annotator "Kotov"]`, `[TimeControl "300+5"]`, `[HashCode "ab12"]`)+
			pgnGame("notes", "1. e4 $1 {here} (1. d4) e5 2. Nf3 *", `[White "Keres"]`, `[Date "1980.01.01"]`)+
			pgnGame("long", "1. e2-e4 e7-e5 2. Ng1-f3 Nb8-c6 3. Bf1-b5 a7-a6 *")+
			pgnGame("long again", "1. e4 e5 2. Nf3 Nc6 3. Bb5 a6 *"))
	moves := writeTestFile(t, "moves.txt", "Nf3 e5 e4\n")
	tests := []struct {
		lines string
		want  []string
	}{
		{":-7", []string{"-7"}},
		{":-C", []string{"-C"}},
		{":-D", []string{"-D"}},
		{":-F", []string{"-F"}},
		{":-Fhere", []string{"-F=here"}},
		{":-H" + hashAfterE4, []string{"-H", hashAfterE4}},
		{":-M", []string{"--checkmate"}},
		{":-N", []string{"-N"}},
		{":-P\n:-v" + moves, []string{"-P", "-v", moves}},
		{":-S\n:-TwTall", []string{"-S", "-Tw", "Tall"}},
		{":-U", []string{"-U"}},
		{":-V", []string{"-V"}},
		{":-w20", []string{"-w", "20"}},
		{":-w 20", []string{"-w", "20"}},
		{":-Wuci", []string{"-W", "uci"}},
		{":-W", []string{"-W", "source"}},
		{":-r", []string{"-r"}},
		{":-s", []string{"-s"}},
		{":-h", []string{"-h"}},
		{":-?", []string{"-h"}}, // from the source of the newest C version

		{":-b3", []string{"--exactmoves", "3"}},
		{":-be3", []string{"--exactmoves", "3"}},
		{":-bl3", []string{"--minmoves", "3"}},
		{":-bu2", []string{"--maxmoves", "2"}},
		{":-p4", []string{"--exactply", "4"}},
		{":-pe4", []string{"--exactply", "4"}},
		{":-pl4", []string{"--minply", "4"}},
		{":-pu4", []string{"--maxply", "4"}},

		{":-TaKotov", []string{"-Ta", "Kotov"}},
		{":-TbEuwe", []string{"-Tb", "Euwe"}},
		{":-Td1962", []string{"-Td", "1962"}},
		{":-Tda1970", []string{"-Td", "a1970"}},
		{":-TeB1", []string{"-Te", "B1"}},
		{":-Tf" + afterE4, []string{"-Tf", afterE4}},
		{":-Thab", []string{"-Th", "ab"}},
		{":-TpTal", []string{"-p", "Tal"}},
		{":-Tr0-1", []string{"-Tr", "0-1"}},
		{":-Tt300", []string{"-Tt", "300"}},
		{":-TwTal", []string{"-Tw", "Tal"}},
		{":-Tw Tal", []string{"-Tw", "Tal"}}, // the C version finds no game, because the blank is a part of the name

		{":--novars", []string{"-V"}},
		{":--dropply 2", []string{"--dropply", "2"}},
		{":--dropply   -1 ", []string{"--dropply", "-1"}},
		{":--splitvariants 1", []string{"--splitvariants", "1"}},
		{":-H" + hashAfterE4 + "\n:--markmatches two words", []string{"-H", hashAfterE4, "--markmatches", "two words"}},
		{":-Tf*/*/*/*/*/*/*/*\n:--markmatches X\n:--startply 3", []string{"-Tf", "*/*/*/*/*/*/*/*", "--markmatches", "X", "--matchstartply", "3"}},
	}
	plainOut, plainErr, _ := runForStatus(t, input)
	for _, tt := range tests {
		t.Run(tt.lines, func(t *testing.T) {
			stdout, stderr, status := runForStatus(t, "-A", writeTestFile(t, "args", tt.lines), input)

			wantOut, wantErr, _ := runForStatus(t, append(tt.want, input)...)
			if stdout != wantOut || stderr != wantErr || status != 0 {
				t.Errorf("status %d, want the output of %q\nstdout:\n%s\nwant:\n%s\nstderr: %q, want %q", status, tt.want, stdout, wantOut, stderr, wantErr)
			}
			if stdout == plainOut && stderr == plainErr {
				t.Error("the option has no effect")
			}
		})
	}
}

func TestOptionsWithFilesInAnArgumentFile(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"a.pgn":     pgnGame("a", "1. a4 *", `[White "Tal"]`),
		"b.pgn":     pgnGame("b", "1. b4 *", `[White "Tal"]`) + pgnGame("same as b", "1. b4 *", `[White "Tal"]`),
		"c.pgn":     pgnGame("c", "1. c4 *"),
		"check.pgn": pgnGame("same as a", "1. a4 *"),
		"eco.pgn":   "[ECO \"A00\"]\n[Opening \"Polish\"]\n\n1. b4 *\n",
		"all.pgn":   pgnGame("before", "1. d4 *"),
		"all.txt":   "before\n",
		"list":      "DIR/a.pgn\nDIR/b.pgn\n",
		"first":     ":-TwTal\n:-cDIR/check.pgn\n:-dDIR/same.pgn\n:-eDIR/eco.pgn\n:-fDIR/list\n:-lDIR/log.txt\n:-nDIR/others.pgn\n:-oDIR/new.pgn\n:DIR/c.pgn\n",
		"second":    ":-aDIR/all.pgn\n:-LDIR/all.txt\n:DIR/c.pgn\n",
		"third":     ":-oDIR/split.pgn\n:-#1,7\n:DIR/b.pgn\n",
	})

	for _, name := range []string{"first", "second", "third"} {
		stdout, stderr, status := runForStatus(t, "-A", filepath.Join(dir, name))

		if stdout != "" || (stderr != "" && name != "third") || status != 0 {
			t.Errorf("%s: status %d, stdout %q, stderr %q", name, status, stdout, stderr)
		}
	}
	for name, want := range map[string][]string{
		"all.pgn": {"before", "c"}, "new.pgn": {"b"}, "others.pgn": {"c"}, "same.pgn": {"a", "same as b"},
		"split_7.pgn": {"b"}, "split_8.pgn": {"same as b"},
	} {
		if got := eventsIn(readTestFile(t, filepath.Join(dir, name))); !reflect.DeepEqual(got, want) {
			t.Errorf("%s has the games %q, want %q", name, got, want)
		}
	}
	if got := readTestFile(t, filepath.Join(dir, "new.pgn")); !strings.Contains(got, `[Opening "Polish"]`) {
		t.Errorf("the game has no opening from the file of -e:\n%s", got)
	}
	if got, want := readTestFile(t, filepath.Join(dir, "log.txt")), "1 game(s) output, 2 duplicate(s) out of 4.\n"; !strings.HasSuffix(got, want) {
		t.Errorf("log = %q, want %q at its end", got, want)
	}
	if got, want := readTestFile(t, filepath.Join(dir, "all.txt")), "before\n1 game(s) matched out of 1.\n"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestUsualNameOfTheECOFileInAnArgumentFile(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"in.pgn": pgnGame("a", "1. b4 *"), "args": ":-e\n", "eco.pgn": "[ECO \"A00\"]\n[Opening \"Polish\"]\n\n1. b4 *\n",
	})
	cmd := exec.Command(buildTestBinary(t), "-s", "-A", "args", "in.pgn") //nolint:gosec,noctx // G204: test runs the built binary
	cmd.Dir = dir

	stdout, err := cmd.Output()

	if want := `[Opening "Polish"]`; !strings.Contains(string(stdout), want) || err != nil {
		t.Errorf("%v, output:\n%s\nwant the tag %s", err, stdout, want)
	}
}

func TestArgumentFileThatNamesAnotherFile(t *testing.T) {
	const game = "1. e4 {comment} e5 $1 (1... c5) 2. Nf3 Nc6 3. Bb5 *"
	tests := []struct {
		name  string
		files map[string]string
		args  []string
		want  []string // the same options without files
	}{
		{"format of the C version", map[string]string{"args": ":-ADIR/more\n:-C\n", "more": ":-N\n:-V\n"},
			[]string{"-A", "DIR/args"}, []string{"-C", "-N", "-V"}},
		{"format of this program", map[string]string{"args": "-A DIR/more\n-C", "more": "-A=DIR/last -N", "last": "# comment\n-V\n"},
			[]string{"-A", "DIR/args"}, []string{"-C", "-N", "-V"}},
		{"both formats", map[string]string{"args": "% comment\n--A DIR/more\n-C", "more": ":-N\n:-V\n"},
			[]string{"-A", "DIR/args"}, []string{"-C", "-N", "-V"}},
		{"two files", map[string]string{"args": "-C\n", "more": ":-N\n:-V\n"},
			[]string{"-A", "DIR/args", "-A", "DIR/more"}, []string{"-C", "-N", "-V"}},
		{"the same file twice", map[string]string{"args": "-A DIR/more\n-A DIR/more\n", "more": "-C -N -V\n"},
			[]string{"-A", "DIR/args"}, []string{"-C", "-N", "-V"}},
		{"an empty name before the file", map[string]string{"args": "-C -N -V\n"},
			[]string{"-A", "", "-A", "DIR/args"}, []string{"-C", "-N", "-V"}},
		{"a file after an equals sign", map[string]string{"args": "-C -N -V\n"},
			[]string{"-A=DIR/args"}, []string{"-C", "-N", "-V"}},

		// The options of a file stand at the place of its name, and the last one wins.
		{"option after the name of the file", map[string]string{"args": "-A DIR/more\n-w 30\n", "more": "-w 20\n"},
			[]string{"-A", "DIR/args"}, []string{"-w", "30"}},
		{"option before the name of the file", map[string]string{"args": "-w 30\n-A DIR/more\n", "more": "-w 20\n"},
			[]string{"-A", "DIR/args"}, []string{"-w", "20"}},
		{"option in the second file", map[string]string{"args": "-w 30\n", "more": "-w 20\n"},
			[]string{"-A", "DIR/args", "-A", "DIR/more"}, []string{"-w", "20"}},
		// This comes from the guide: the options of the command line always win.
		{"option of the command line", map[string]string{"args": "-w 30\n-A DIR/more\n", "more": "-w 20\n"},
			[]string{"-w", "25", "-A", "DIR/args"}, []string{"-w", "25"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.files["in.pgn"] = pgnGame("a", game)
			dir := writeFiles(t, tt.files)
			input := filepath.Join(dir, "in.pgn")

			stdout, stderr, status := runForStatus(t, append(inDir(dir, tt.args), input)...)

			wantOut, wantErr, _ := runForStatus(t, append(tt.want, input)...)
			if stdout != wantOut || stderr != wantErr || status != 0 {
				t.Errorf("status %d, stderr %q, stdout:\n%s\nwant the output of %q:\n%s", status, stderr, stdout, tt.want, wantOut)
			}
		})
	}
}

func TestErrorsInArgumentFiles(t *testing.T) {
	tests := []struct {
		name      string
		arguments string
		want      string
	}{
		{"unknown option", ":-C\n:-qfile\n", "Error loading arguments file DIR/args: line 2: unknown option -q"},
		{"unknown long option", "\n% comment\n:--nosuch 1\n", "Error loading arguments file DIR/args: line 3: unknown option -nosuch"},
		{"unknown tag option", ":-TxTal\n", "Error loading arguments file DIR/args: line 1: unknown option -Tx"},
		{"option without its value", ":-o\n", "Error loading arguments file DIR/args: line 1: -o needs a value"},
		{"long option without its value", ":--dropply\n", "Error loading arguments file DIR/args: line 1: -dropply needs a value"},
		{"line without an option", ":-C\nWhite \"Tal\"\n", `Error loading arguments file DIR/args: line 2: "White \"Tal\"" has no colon, and it does not follow an option such as :-t`},
		{"line after an option that has its value", ":-t\nWhite \"Tal\"\n:-w20\nBlack \"Tal\"\n", "Error loading arguments file DIR/args: line 4: "},
		{"wrong criterion", ":-C\n:-t\nWhite \"Tal\"\nBlack ~ \"[bad\"\n", "Error loading tag file DIR/args: line 4: "},
		{"wrong moves", ":-v\ne4 e5\ne4 xyz\n", "Error loading variation file DIR/args: line 3: "},
		{"missing file", ":-ADIR/none\n", "Error loading arguments file DIR/none: "},
		{"file that names itself", "-A DIR/args\n", "Error loading arguments file DIR/args: the file reads itself"},
		{"files that name each other", ":-ADIR/other\n", "Error loading arguments file DIR/args: the file reads itself"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeFiles(t, map[string]string{
				"in.pgn": caroKannGames(), "args": tt.arguments, "other": "-A DIR/args\n",
			})

			stdout, stderr, status := runForStatus(t, inDir(dir, []string{"-A", "DIR/args", "DIR/in.pgn"})...)

			if want := strings.ReplaceAll(tt.want, "DIR", dir); status != 1 || !strings.HasPrefix(stderr, want) || stdout != "" {
				t.Errorf("status %d, stderr %q, stdout %q; want status 1, %q and no output", status, stderr, preview200(stdout), want)
			}
		})
	}
}

func TestOptionsWithFilesCanBeRepeated(t *testing.T) {
	files := map[string]string{
		"in.pgn": caroKannGames(), "more.pgn": pgnGame("more", "1. a4 *"),
		"tal.txt": "White \"Tal\"\n", "loss.txt": "Result \"0-1\"\n", "euwe.txt": "White \"Euwe\"\n",
		"exchange.txt": "e4 c6 d4 d5 exd5\n", "advance.txt": "e4 c6 d4 d5 e5\n",
		"list1.txt": "DIR/in.pgn\n", "list2.txt": "DIR/more.pgn\n",
		"exchange.pgn": pgnGame("old", "1. e4 c6 2. d4 d5 3. exd5 cxd5 *"), "advance.pgn": pgnGame("old", "1. e4 c6 2. d4 d5 3. e5 Bf5 *"),
	}
	all := []string{"win", "loss", "advance", "Black", "without Tal"}
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"-t with different tags", []string{"-t", "DIR/tal.txt", "-t", "DIR/loss.txt", "DIR/in.pgn"}, []string{"loss"}},
		{"-t with the same tag", []string{"-t", "DIR/tal.txt", "-t", "DIR/euwe.txt", "DIR/in.pgn"}, []string{"win", "loss", "advance"}},
		{"-v", []string{"-v", "DIR/exchange.txt", "-v", "DIR/advance.txt", "DIR/in.pgn"}, all},
		{"-x", []string{"-x", "DIR/exchange.txt", "-x", "DIR/advance.txt", "DIR/in.pgn"}, all},
		{"-f", []string{"-f", "DIR/list1.txt", "-f", "DIR/list2.txt"}, slices.Concat(all, []string{"more"})},
		{"an empty name", []string{"-t", "", "-t", "DIR/tal.txt", "DIR/in.pgn"}, []string{"win", "loss", "advance"}},
		{"-c", []string{"-D", "-c", "DIR/exchange.pgn", "-c", "DIR/advance.pgn", "DIR/in.pgn", "DIR/more.pgn"}, []string{"more"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, status := runForStatus(t, append([]string{"-s"}, inDir(writeFiles(t, files), tt.args)...)...)

			if got := eventsIn(stdout); !reflect.DeepEqual(got, tt.want) || stderr != "" || status != 0 {
				t.Errorf("status %d, stderr %q, games %q, want %q", status, stderr, got, tt.want)
			}
		})
	}
}

func TestTagRosterOfTwoFiles(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"in.pgn": pgnGame("a", "1. e4 *", `[White "Tal"]`, `[Black "Keres"]`, `[Round "3"]`),
		"r1":     "Round\nBlack\n", "r2": "Black\nWhite\n",
	})

	stdout, stderr, status := runForStatus(t, inDir(dir, []string{"-s", "-R", "DIR/r1", "-R", "DIR/r2", "--xroster", "DIR/in.pgn"})...)

	want := "[Round \"3\"]\n[Black \"Keres\"]\n[White \"Tal\"]\n\n1. e4 *\n\n"
	if stdout != want || stderr != "" || status != 0 {
		t.Errorf("status %d, stderr %q, stdout = %q, want %q", status, stderr, stdout, want)
	}
}
