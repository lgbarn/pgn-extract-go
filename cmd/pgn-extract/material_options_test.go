package main

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// The expected values in this file come from the manual of the C version of pgn-extract and
// from runs of that version, unless a comment gives a different source.

// pawnEndings returns a game for each number of white and black pawns from 0 to 3. The game "2-1"
// has two white pawns and one black pawn.
func pawnEndings() string {
	rank := func(letter string, count int) string { return strings.Repeat(letter, count) + strconv.Itoa(8-count) }
	var sb strings.Builder
	for white := range 4 {
		for black := range 4 {
			fen := fmt.Sprintf("4k3/%s/8/8/8/8/%s/4K3 w - - 0 1", rank("p", black), rank("P", white))
			sb.WriteString(pgnGame(fmt.Sprintf("%d-%d", white, black), "1. Kf1 Kf8 2. Kg1 *", `[SetUp "1"]`, `[FEN "`+fen+`"]`))
		}
	}
	return sb.String()
}

// pieceEndings returns games with the pieces in their names, first the white pieces.
func pieceEndings() string {
	games := ""
	for _, ending := range []struct{ name, placement string }{
		{"BB-NN", "nn2k3/8/8/8/8/8/8/BB2K3"},
		{"BN-NN", "nn2k3/8/8/8/8/8/8/BN2K3"},
		{"B-N", "n3k3/8/8/8/8/8/8/B3K3"},
		{"B-", "4k3/8/8/8/8/8/8/B3K3"},
		{"-N", "n3k3/8/8/8/8/8/8/4K3"},
		{"RB-R", "r3k3/8/8/8/8/8/8/RB2K3"},
		{"NN-BB", "bb2k3/8/8/8/8/8/8/NN2K3"},
		{"-", "4k3/8/8/8/8/8/8/4K3"},
		{"RRNPP-RBBNP", "rbbnk3/7p/8/8/8/8/6PP/RRN1K3"},
		{"QRRNPP-RBBNP", "rbbnk3/7p/8/8/8/8/6PP/RRNQK3"},
	} {
		games += pgnGame(ending.name, "1. Kf2 Kf7 2. Kg1 *", `[SetUp "1"]`, `[FEN "`+ending.placement+` w - - 0 1"]`)
	}
	return games
}

func TestMaterialDescriptions(t *testing.T) {
	const all = "0-0 0-1 0-2 0-3 1-0 1-1 1-2 1-3 2-0 2-1 2-2 2-3 3-0 3-1 3-2 3-3"
	tests := []struct {
		option      string
		description string
		want        string
	}{
		// The first description is for White.
		{"--materialy", "P2 P", "2-1"},
		{"--materialy", "p2 p", "2-1"},
		{"--materialy", "KP2 KP", "2-1"},
		{"--materialy", "k p", "0-1"},
		{"--materialy", "p k", "1-0"},
		{"--materialy", "p", "1-0"}, // the 2021 version permits all material here
		{"--materialy", "P* P*", all},
		{"--materialy", "P+ P*", "1-0 1-1 1-2 1-3 2-0 2-1 2-2 2-3 3-0 3-1 3-2 3-3"},
		{"--materialy", "P2+ P2-", "2-0 2-1 2-2 3-0 3-1 3-2"},
		{"--materialy", "P1- P0", "0-0 1-0"},
		{"--materialy", "P? P*", "0-0 0-1 0-2 0-3 1-0 1-1 1-2 1-3"},
		{"--materialy", "P* P=", "0-0 1-1 2-2 3-3"},
		{"--materialy", "P* P#", "0-1 0-2 0-3 1-0 1-2 1-3 2-0 2-1 2-3 3-0 3-1 3-2"},
		{"--materialy", "P* P>", "0-1 0-2 0-3 1-2 1-3 2-3"},
		{"--materialy", "P* P2>", "0-2 0-3 1-3"},
		{"--materialy", "P* P>=", "0-1 1-2 2-3"},
		{"--materialy", "P* P2>=", "0-2 1-3"},
		{"--materialy", "P* P<", "1-0 2-0 2-1 3-0 3-1 3-2"},
		{"--materialy", "P* P2<", "2-0 3-0 3-1"},
		{"--materialy", "P* P<=", "1-0 2-1 3-2"},
		{"--materialy", "P* P2<=", "2-0 3-1"},
		{"--materialy", "P> P*", "1-0 2-0 2-1 3-0 3-1 3-2"},

		// The first description is for one of the two sides.
		{"--materialz", "P2 P", "1-2 2-1"},
		{"--materialz", "k p", "0-1 1-0"},
		{"--materialz", "P* P2>=", "0-2 1-3 2-0 3-1"},
		{"--materialz", "P* P=", "0-0 1-1 2-2 3-3"},
	}
	for _, tt := range tests {
		t.Run(tt.option+" "+tt.description, func(t *testing.T) {
			stdout, stderr, status := runForStatus(t, "-s", tt.option, tt.description, writeTestFile(t, "in.pgn", pawnEndings()))

			if got := strings.Join(eventsIn(stdout), " "); got != tt.want || status != 0 {
				t.Errorf("selected %q with status %d, want %q with status 0\nstderr: %s", got, status, tt.want, stderr)
			}
		})
	}
}

func TestMaterialDescriptionsOfPieces(t *testing.T) {
	tests := []struct {
		option      string
		description string
		want        string
	}{
		{"--materialy", "B2 N2", "BB-NN"},
		{"--materialz", "B2 N2", "BB-NN NN-BB"},
		{"--materialy", "nb n2", "BN-NN"},
		{"--materialy", "rb r", "RB-R"},

		// L is a bishop or a knight.
		{"--materialy", "L2 L2", "BB-NN BN-NN NN-BB"},
		{"--materialy", "L* L=", "BB-NN BN-NN B-N NN-BB -"},
		{"--materialy", "L+ L-", "B-N B-"},
		{"--materialy", "L* L1>=", "-N"},
		{"--materialz", "l k", "B- -N"},
		{"--materialy", "rl r", "RB-R"},
		{"--materialy", "b* l>", "-N"},
		// This follows the letters. The C version does not check B and N if the side also has an L.
		{"--materialy", "B1L2 N2", "BN-NN"},

		// One side gave a rook and a pawn for two minor pieces. This example is from the manual.
		{"--materialy", "q*r+l*p+ q=r1<=l2>=p1<", "RRNPP-RBBNP"},
		{"--materialy", "q*r+l*p+ q*r1<=l2>=p1<", "RRNPP-RBBNP QRRNPP-RBBNP"},
	}
	for _, tt := range tests {
		t.Run(tt.option+" "+tt.description, func(t *testing.T) {
			stdout, stderr, status := runForStatus(t, "-s", tt.option, tt.description, writeTestFile(t, "in.pgn", pieceEndings()))

			if got := strings.Join(eventsIn(stdout), " "); got != tt.want || status != 0 {
				t.Errorf("selected %q with status %d, want %q with status 0\nstderr: %s", got, status, tt.want, stderr)
			}
		})
	}
}

// The mark shows the position at which the material has lasted for the given number of half-moves.
func TestTheMaterialMustLast(t *testing.T) {
	game := pgnGame("trade", "1. exd5 Kd7 2. d6 Kxd6 3. Ke2 Ke5 4. Kd2 *", `[FEN "4k3/8/8/3p4/4P3/8/8/4K3 w - - 0 1"]`)
	tests := []struct {
		name        string
		description string
		want        string // empty if the game does not match
	}{
		{"only at the start", "0 p p", "{HERE} 1. exd5 Kd7 2. d6 Kxd6 3. Ke2 Ke5 4. Kd2 *"},
		{"too short for the default", "p p", ""},
		{"no half-move", "0 p k", "1. exd5 {HERE} 1... Kd7 2. d6 Kxd6 3. Ke2 Ke5 4. Kd2 *"},
		{"one half-move", "1 p k", "1. exd5 Kd7 {HERE} 2. d6 Kxd6 3. Ke2 Ke5 4. Kd2 *"},
		{"the default is two half-moves", "p k", "1. exd5 Kd7 2. d6 {HERE} 2... Kxd6 3. Ke2 Ke5 4. Kd2 *"},
		{"two half-moves", "2 p k", "1. exd5 Kd7 2. d6 {HERE} 2... Kxd6 3. Ke2 Ke5 4. Kd2 *"},
		{"one half-move too long", "3 p k", ""},
		// The 2021 version does not look at the last position of a game. The source code of the 2026 version does.
		{"up to the end of the game", "3 k k", "1. exd5 Kd7 2. d6 Kxd6 3. Ke2 Ke5 4. Kd2 {HERE} *"},
		{"longer than the game", "10 k k", ""},
		{"spaces", "  2   p   k  ", "1. exd5 Kd7 2. d6 {HERE} 2... Kxd6 3. Ke2 Ke5 4. Kd2 *"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, _ := runForStatus(t, "-s", "--markmatches", "HERE", "--materialz", tt.description, writeTestFile(t, "in.pgn", game))

			got := ""
			if stdout != "" {
				got = strings.ReplaceAll(moveText(stdout), "\n", " ")
			}
			if got != tt.want {
				t.Errorf("moves %q, want %q\nstderr: %s", got, tt.want, stderr)
			}
		})
	}
}

// The knights are 2-2 at the start and 1-1 after move 1, but not for two half-moves in a row.
func TestTheMaterialMustLastWithoutABreak(t *testing.T) {
	games := writeTestFile(t, "in.pgn", pgnGame("exchanges", "1. Nxc6 bxc6 2. Nxf6+ gxf6 *", `[FEN "4k3/1p4p1/2n2n2/8/3N2N1/8/8/4K3 w - - 0 1"]`))

	stdout, stderr, _ := runForStatus(t, "-s", "--materialz", "2 N*P* N=P*", games)

	if stdout != "" || stderr != "" {
		t.Errorf("stdout %q, stderr %q; want no games and no message", stdout, stderr)
	}
}

func TestMaterialFile(t *testing.T) {
	const endings = "% comment of the C version\nP* P2>= # comment\n\n# comment\n k p % comment\n"
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"-z finds the material for both colors", []string{"-z", "FILE"}, "0-1 0-2 1-0 1-3 2-0 3-1"},
		{"-y finds the material as it is in the file", []string{"-y", "FILE"}, "0-1 0-2 1-3"},
		{"a pattern is an alternative", []string{"-y", "FILE", "-z", "PPP:ppp"}, "0-1 0-2 1-3 3-3"},

		// Alternatives without a file.
		{"several patterns", []string{"-y", "P:", "-y", ":p"}, "0-1 1-0"},
		{"minimum and exact material", []string{"-z", "PPP:p", "-y", "P:"}, "1-0 3-1 3-2 3-3"},
		{"several descriptions", []string{"--materialy", "p k", "--materialz", "p2 p3"}, "1-0 2-3 3-2"},
		{"pattern and description", []string{"-y", ":p", "--materialy", "p k"}, "0-1 1-0"},
		{"empty values are ignored", []string{"-y", "", "-z", "", "--materialy", "", "--materialz", "p k"}, "0-1 1-0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := writeTestFile(t, "endings.txt", endings)
			args := []string{"-s"}
			for _, arg := range tt.args {
				args = append(args, strings.ReplaceAll(arg, "FILE", file))
			}

			stdout, stderr, status := runForStatus(t, append(args, writeTestFile(t, "in.pgn", pawnEndings()))...)

			if got := strings.Join(eventsIn(stdout), " "); got != tt.want || status != 0 {
				t.Errorf("selected %q with status %d, want %q with status 0\nstderr: %s", got, status, tt.want, stderr)
			}
		})
	}
}

func TestMaterialPatternWithTheNameOfAFile(t *testing.T) {
	games := writeTestFile(t, "in.pgn", pawnEndings())
	dir := writeFiles(t, map[string]string{"PP": "p3 p3\n"})
	buildTestBinary(t) // before the change of the directory, because it needs the source files
	t.Chdir(dir)

	stdout, stderr, _ := runForStatus(t, "-s", "-y", "PP", games)

	if got, want := strings.Join(eventsIn(stdout), " "), "2-0"; got != want {
		t.Errorf("selected %q, want %q as for the pattern\nstderr: %s", got, want, stderr)
	}
}

func TestMaterialMatchTag(t *testing.T) {
	game := pgnGame("white pawn", "1. Kf1 Kf8 2. Kg1 *", `[FEN "4k3/8/8/8/8/8/P7/4K3 w - - 0 1"]`)
	tests := []struct {
		name string
		args []string
		want []string // the tags in the output
	}{
		{"White has the first material", []string{"--addmatchtag", "--materialz", "p k"}, []string{`[MaterialMatch "White"]`}},
		{"Black has the first material", []string{"--addmatchtag", "--materialz", "k p"}, []string{`[MaterialMatch "Black"]`}},
		{"description for White", []string{"--addmatchtag", "--materialy", "p k"}, []string{`[MaterialMatch "White"]`}},
		{"pattern", []string{"--addmatchtag", "-y", "P:"}, []string{`[MaterialMatch "White"]`}},
		{"position and material", []string{"--addmatchtag", "-Tf", "4k3/8/8/8/8/8/P7/4K3", "--materialz", "p k"}, []string{`[MaterialMatch "White"]`}},
		{"without the option", []string{"--materialz", "p k"}, nil},
		{"without material", []string{"--addmatchtag"}, nil},
		{"game that does not match", []string{"--addmatchtag", "-n", "--materialz", "p k", "--checkmate"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, _, _ := runForStatus(t, append(append([]string{"-s"}, tt.args...), writeTestFile(t, "in.pgn", game))...)

			var got []string
			for line := range strings.Lines(stdout) {
				if strings.HasPrefix(line, "[MaterialMatch ") {
					got = append(got, strings.TrimSpace(line))
				}
			}
			if !reflect.DeepEqual(got, tt.want) || !strings.Contains(stdout, `[Event "white pawn"]`) {
				t.Errorf("tags %q, want %q\nstdout: %s", got, tt.want, stdout)
			}
		})
	}
}

func TestMaterialErrors(t *testing.T) {
	file := writeTestFile(t, "endings.txt", "% endings\nr k\nrx k\n")
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"unknown letter", []string{"--materialy", "qx r"}, `-materialy "qx r" has 'x' where a piece must be: use K, Q, R, B, N, P or L`},
		{"number with two digits", []string{"--materialz", "p12 k"}, `-materialz "p12 k" has '2' where a piece must be`},
		{"number of kings", []string{"--materialz", "k2 p"}, `-materialz "k2 p" has k2, but each side always has one king`},
		{"number that has no effect", []string{"--materialz", "p* p2="}, `-materialz "p* p2=" has p2=, but the sign = does not use a number`},
		{"number without pieces", []string{"--materialz", "10"}, `-materialz "10" has no pieces`},
		{"piece without a number and with one", []string{"--materialz", "pp2 k"}, `-materialz "pp2 k" has the piece p two times in one group`},
		{"negative number of half-moves", []string{"--materialz", "-2 p"}, `-materialz "-2 p" has '-' where a piece must be`},
		{"three groups of pieces", []string{"--materialz", "r2 p r3"}, `-materialz "r2 p r3" has more than two groups of pieces`},
		{"pattern with a colon", []string{"--materialz", "Q:q"}, `-materialz "Q:q" has ':' where a piece must be`},
		{"line of a file", []string{"-z", file}, `-z file ` + file + `: line 3: "rx k" has 'x' where a piece must be`},
		{"file that does not exist", []string{"-z", "endings.txt"}, `-z material pattern "endings.txt" has an invalid character 'e': use K, Q, R, B, N, P and one colon, or the name of a file`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, status := runForStatus(t, append(append([]string{"-s"}, tt.args...), writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 *")))...)

			if status != 1 || !strings.Contains(stderr, tt.want) || stdout != "" {
				t.Errorf("status %d, stderr %q, stdout %q; want status 1, %q and no output", status, stderr, stdout, tt.want)
			}
		})
	}
}
