package main

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// The expected values in this file come from the manual of the C version of pgn-extract and
// from runs of that version, unless a comment gives a different source.

// positionGames returns games with different positions. Two of them reach the same position with
// a different move order, and one has a position only in a variation.
func positionGames() string {
	return pgnGame("sicilian", "1. e4 c5 2. Nf3 d6 3. d4 cxd4 4. Nxd4 *") +
		pgnGame("transposed", "1. Nf3 c5 2. e4 d6 3. d4 cxd4 4. Nxd4 *") +
		pgnGame("in a variation", "1. d4 d5 (1... c5 2. e4) 2. c4 *") +
		pgnGame("queen", "1. d4 d5 2. c4 e6 3. Nc3 Nf6 *") +
		pgnGame("castled", "1. e4 d5 2. exd5 Nf6 3. Nf3 Nxd5 4. Be2 e6 5. O-O *") +
		pgnGame("Black castled", "1. d3 Nf6 2. c3 g6 3. b3 Bg7 4. a3 O-O *")
}

const (
	broadCenter = "*/*/*/*/???PP*/*/*/*" // White pawns on d4 and e4
	queenside   = "*/*/*/*/??PP*/*/*/*"  // White pawns on c4 and d4
	castledKing = "*/*/*/*/*/*/*/*RK?"   // White castled kingside
	afterE4     = "rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR"
	afterD4     = "rnbqkbnr/pppppppp/8/8/3P4/8/PPP1PPPP/RNBQKBNR"
	startBoard  = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR"

	// Published Polyglot keys.
	hashAfterE4   = "823c9b50fd114196"
	hashAfterE4d5 = "0756b94461c50fb0"
)

func TestPositionOptions(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"hash code", []string{"-H", hashAfterE4}, []string{"sicilian", "castled"}},
		{"hash code with capital letters", []string{"-H", strings.ToUpper(hashAfterE4)}, []string{"sicilian", "castled"}},
		{"hash code that starts with 0", []string{"-H", hashAfterE4d5}, []string{"castled"}},
		{"hash code without its first 0", []string{"-H", hashAfterE4d5[1:]}, []string{"castled"}},
		{"one of several hash codes", []string{"-H", "0", "-H", hashAfterE4d5}, []string{"castled"}},
		{"unknown hash code", []string{"-H", "1"}, []string{}},

		{"pattern", []string{"-Tf", broadCenter}, []string{"sicilian", "transposed", "in a variation"}},
		{"one of several patterns", []string{"-Tf", queenside, "-Tf", castledKing}, []string{"in a variation", "queen", "castled"}},
		{"-Tf and --fenpattern are the same option", []string{"-Tf", queenside, "--fenpattern", castledKing}, []string{"in a variation", "queen", "castled"}},
		{"pattern for both colors", []string{"--fenpatterni", castledKing}, []string{"castled", "Black castled"}},
		{"one of several patterns for both colors", []string{"--fenpatterni", castledKing, "--fenpatterni", queenside},
			[]string{"in a variation", "queen", "castled", "Black castled"}},

		// Only the board of a FEN counts.
		{"board without the other fields", []string{"-Tf", afterE4}, []string{"sicilian", "castled"}},
		{"FEN with the wrong side to move and castling rights", []string{"-Tf", afterE4 + " w - - 0 1"}, []string{"sicilian", "castled"}},

		{"position with Black to move", []string{"--btm", "-Tf", queenside}, []string{"in a variation", "queen"}},
		{"position with White to move", []string{"--wtm", "-Tf", queenside}, []string{"queen"}},
		{"FEN with White to move that occurs only with Black to move", []string{"--wtm", "-Tf", afterE4}, []string{}},
		{"start position with Black to move", []string{"--btm", "-Tf", startBoard}, []string{}},
		{"hash code of a position with the other side to move", []string{"--wtm", "-H", hashAfterE4}, []string{}},

		{"position after the last ply of the limit", []string{"--matchplylimit", "5", "-Tf", broadCenter}, []string{"sicilian", "transposed", "in a variation"}},
		{"position after the limit", []string{"--matchplylimit", "4", "-Tf", broadCenter}, []string{"in a variation"}},
		// This follows the manual. The C version itself has no limit in variations.
		{"position in a variation after the limit", []string{"--matchplylimit", "2", "-Tf", broadCenter}, []string{}},
		{"start position with a limit", []string{"--matchplylimit", "1", "-Tf", startBoard},
			[]string{"sicilian", "transposed", "in a variation", "queen", "castled", "Black castled"}},

		{"position after the first ply of the search", []string{"--matchstartply", "5", "-Tf", broadCenter}, []string{"sicilian", "transposed"}},
		{"position before the start of the search", []string{"--matchstartply", "6", "-Tf", broadCenter}, []string{}},
		{"start position with a search from the first ply", []string{"--matchstartply", "1", "-Tf", startBoard},
			[]string{"sicilian", "transposed", "in a variation", "queen", "castled", "Black castled"}},
		{"start position with a search from the second ply", []string{"--matchstartply", "2", "-Tf", startBoard}, []string{}},
		{"first and last ply of the search", []string{"--matchstartply", "3", "--matchplylimit", "4", "-Tf", broadCenter}, []string{"in a variation"}},

		{"a position in a variation does not count without the variations", []string{"-V", "-Tf", broadCenter}, []string{"sicilian", "transposed"}},
		{"negated position", []string{"-n", "-Tf", broadCenter}, []string{"queen", "castled", "Black castled"}},
		{"empty values are ignored", []string{"-H", "", "-Tf", "", "--fenpatterni", "", "-Tf", castledKing}, []string{"castled"}},
		{"position and tag must both match", []string{"-Tf", broadCenter, "-Tw", "nobody"}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{"-s"}, tt.args...), writeTestFile(t, "in.pgn", positionGames()))

			stdout, stderr, status := runForStatus(t, args...)

			if got := eventsIn(stdout); !reflect.DeepEqual(got, tt.want) || status != 0 {
				t.Errorf("selected %q with status %d, want %q with status 0\nstderr: %s", got, status, tt.want, stderr)
			}
		})
	}
}

// Each pattern is for rank 1. The games start from a position with this rank.
func TestPatternWithACharacterClass(t *testing.T) {
	games := ""
	for _, rank := range []string{"R3K3", "RB2K3", "RN2K3", "Rr2K3"} {
		games += pgnGame(rank, "1. Kf2 *", `[FEN "4k3/8/8/8/8/8/8/`+rank+` w - - 0 1"]`)
	}
	tests := []struct {
		pattern string
		want    []string
	}{
		{"R[BN]*", []string{"RB2K3", "RN2K3"}},
		{"R[Ar]*", []string{"RB2K3", "RN2K3", "Rr2K3"}},
		{"R[^BN]*", []string{"R3K3", "Rr2K3"}},
		{"R[^BN_]*", []string{"Rr2K3"}},
		{"R[^a]*", []string{"R3K3", "RB2K3", "RN2K3"}},
		{"*[n]?*", []string{}},
		{"[Rr][Bb]2K3", []string{"RB2K3"}},
	}
	for _, tt := range tests {
		t.Run(tt.pattern, func(t *testing.T) {
			stdout, stderr, status := runForStatus(t, "-s", "-Tf", "*/*/*/*/*/*/*/"+tt.pattern, writeTestFile(t, "in.pgn", games))

			if got := eventsIn(stdout); !reflect.DeepEqual(got, tt.want) || status != 0 {
				t.Errorf("selected %q with status %d, want %q with status 0\nstderr: %s", got, status, tt.want, stderr)
			}
		})
	}
}

func TestPositionFile(t *testing.T) {
	afterVariation := "rnbqkbnr/pp1ppppp/8/2p5/3PP3/8/PPP2PPP/RNBQKBNR" // after 1. d4 c5 2. e4
	tests := []struct {
		name    string
		content string
		args    []string
		want    []string
	}{
		{"moves find the position after any move order", "e4 c5 Nf3 d6 d4 cxd4 Nxd4", nil, []string{"sicilian", "transposed"}},
		{"moves with numbers, and a result", "1. e4 c5 2. Nf3 d6 3.d4 cxd4 4.Nxd4 *", nil, []string{"sicilian", "transposed"}},
		{"UCI moves", "g1f3 c7c5 e2e4 d7d6", nil, []string{"sicilian", "transposed"}},
		{"moves find a position in a variation", "1. d4 c5 2. e4", nil, []string{"in a variation"}},
		{"each line with moves is a separate position", "1. d4 c5 2. e4\n1. d4 d5 2. c4 e6", nil, []string{"in a variation", "queen"}},
		{"comments", "% comment of the C version\n# comment\n1. d4 c5 2. e4", nil, []string{"in a variation"}},

		// The rules for several FEN lines are from docs/README.md. The C version has only moves here.
		{"one FEN", afterE4, nil, []string{"sicilian", "castled"}},
		{"complete FEN", afterE4 + " b KQkq - 0 1", nil, []string{"sicilian", "castled"}},
		{"FEN lines are positions in this order", startBoard + "\n" + afterE4, nil, []string{"sicilian", "castled"}},
		{"FEN lines in the wrong order", afterE4 + "\n" + startBoard, nil, []string{}},
		{"FEN lines with a position that does not follow", afterE4 + "\n" + afterD4, nil, []string{}},
		{"a position counts once", afterE4 + "\n" + afterE4, nil, []string{}},
		{"empty lines separate the lists", afterE4 + "\n\n\n" + afterD4 + "\n", nil, []string{"sicilian", "in a variation", "queen", "castled"}},
		{"a comment does not separate a list", startBoard + "\n# comment\n" + afterD4, nil, []string{"in a variation", "queen"}},
		{"a list that ends in a variation", afterD4 + "\n" + afterVariation, nil, []string{"in a variation"}},
		{"a line with moves ends a list", afterE4 + "\n1. d4 c5 2. e4\n" + startBoard + "\n" + afterD4, nil,
			[]string{"sicilian", "in a variation", "queen", "castled"}},

		{"a position of another option is an alternative", "1. d4 d5 2. c4 e6", []string{"-Tf", castledKing}, []string{"queen", "castled"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{"-s", "-x", writeTestFile(t, "positions.txt", tt.content+"\n")}, tt.args...),
				writeTestFile(t, "in.pgn", positionGames()))

			stdout, stderr, status := runForStatus(t, args...)

			if got := eventsIn(stdout); !reflect.DeepEqual(got, tt.want) || status != 0 {
				t.Errorf("selected %q with status %d, want %q with status 0\nstderr: %s", got, status, tt.want, stderr)
			}
		})
	}
}

func TestPositionsAfterAFENStart(t *testing.T) {
	games := pgnGame("endgame", "50. e4 *", `[FEN "4k3/8/8/8/8/8/4P3/4K3 w - - 0 50"]`) +
		pgnGame("endgame, Black to move", "50... Kd8 51. e4 *", `[FEN "4k3/8/8/8/8/8/4P3/4K3 b - - 0 50"]`) +
		pgnGame("other", "1. e4 *")
	positions := writeTestFile(t, "positions.txt", "4k3/8/8/8/4P3/8/8/4K3\n3k4/8/8/8/4P3/8/8/4K3\n\n"+
		"4k3/8/8/8/4P3/8/8/4K3\n\n3k4/8/8/8/4P3/8/8/4K3\n")
	tests := []struct {
		name  string
		limit string
		want  []string
	}{
		// The limit counts from move 1, also in a game that starts later: 50. e4 is ply 99.
		{"no limit", "0", []string{"endgame", "endgame, Black to move"}},
		{"limit after both", "101", []string{"endgame", "endgame, Black to move"}},
		{"limit before the second position", "100", []string{"endgame"}},
		{"limit at the first position", "99", []string{"endgame"}},
		{"limit before the first position", "98", []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, _ := runForStatus(t, "-s", "-x", positions, "--matchplylimit", tt.limit, writeTestFile(t, "in.pgn", games))

			if got := eventsIn(stdout); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("selected %q, want %q\nstderr: %s", got, tt.want, stderr)
			}
		})
	}
}

func TestPositionAndMoveFileMustBothMatch(t *testing.T) {
	positions := writeTestFile(t, "positions.txt", "1. d4 d5 2. c4\n")
	lines := writeTestFile(t, "lines.txt", "1. d4 d5 2. c4 e6\n1. e4\n")

	stdout, _, _ := runForStatus(t, "-s", "-x", positions, "-v", lines, writeTestFile(t, "in.pgn", positionGames()))

	if got, want := eventsIn(stdout), []string{"queen"}; !reflect.DeepEqual(got, want) {
		t.Errorf("selected %q, want %q", got, want)
	}
}

func TestMatchLabels(t *testing.T) {
	matchLabel := regexp.MustCompile(`\[MatchLabel "([^"]*)"\]`)
	criteria := `FENPattern "` + broadCenter + `" broad center
FENPatternI "` + castledKing + `" castled
FENPattern "` + queenside + `"
`
	tests := []struct {
		name string
		args []string
		want []string // the labels of the games in the output
	}{
		{"labels of the matching patterns", []string{"--addlabeltag"},
			[]string{"broad center", "broad center", "broad center", "", "castled", "castledI"}},
		{"no labels without the option", nil, []string{"", "", "", "", "", ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"-s", "-t", writeTestFile(t, "criteria.txt", criteria)}, tt.args...)

			stdout, stderr, _ := runForStatus(t, append(args, writeTestFile(t, "in.pgn", positionGames()))...)

			got := []string{}
			for game := range strings.SplitSeq(strings.TrimPrefix(stdout, "[Event "), "\n[Event ") {
				label := ""
				if match := matchLabel.FindStringSubmatch(game); match != nil {
					label = match[1]
				}
				got = append(got, label)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("labels %q, want %q\nstderr: %s", got, tt.want, stderr)
			}
		})
	}
}

func TestTheLabelOfTheMainLineIsPreferred(t *testing.T) {
	criteria := writeTestFile(t, "criteria.txt", "FENPattern \""+broadCenter+"\" variation\nFENPattern \""+queenside+"\" main line\n")
	game := writeTestFile(t, "in.pgn", pgnGame("g", "1. d4 d5 (1... c5 2. e4) 2. c4 *"))

	stdout, _, _ := runForStatus(t, "-s", "-t", criteria, "--addlabeltag", game)

	if want := `[MatchLabel "main line"]`; !strings.Contains(stdout, want) {
		t.Errorf("no %s in the output:\n%s", want, stdout)
	}
}

func TestMarkMatches(t *testing.T) {
	const (
		clock97  = `[FEN "4k3/8/8/8/8/8/4P3/R3K3 w - - 97 80"]`
		clock147 = `[FEN "4k3/8/8/8/8/8/4P3/R3K3 w - - 147 105"]`
		center   = "1. e4 e5 2. Nf3 (2. d4 exd4) 2... Nc6 3. d4 (3. Bc4 Bc5 4. d4 d6 (4... Bxd4)) 3... exd4 4. Nxd4 (4. c3 d5) *"
		repeats  = "1. Nf3 Nf6 2. Ng1 Ng8 3. Nf3 Nf6 4. Ng1 Ng8 5. Nf3 *"

		// The start position occurs at the start, and after each second move of Black.
		repeats5 = "1. Nf3 Nf6 2. Ng1 Ng8 3. Nf3 Nf6 4. Ng1 Ng8 5. Nf3 Nf6 6. Ng1 Ng8 7. Nf3 Nf6 8. Ng1 Ng8"
	)
	tests := []struct {
		name string
		args []string
		tags []string
		pgn  string
		want string
	}{
		{"first position that matches", []string{"-Tf", "*/*/*/*/????P*/*/*/*"}, nil, "1. d4 d5 2. e4 dxe4 3. Nc3 *", "1. d4 d5 2. e4 {HERE} 2... dxe4 3. Nc3 *"},
		{"start position", []string{"-Tf", startBoard}, nil, "{old} 1. d4 d5 *", "{HERE} {old} 1. d4 d5 *"},
		{"after the other comments of the move", []string{"-Tf", afterD4}, nil, "1. d4 {old} d5 *", "1. d4 {old} {HERE} 1... d5 *"},

		// The C version does not mark the main line here if a variation before it has a mark.
		{"main line, and the variations before the match", []string{"-Tf", broadCenter}, nil, center,
			"1. e4 e5 2. Nf3 ( 2. d4 {HERE} 2... exd4) 2... Nc6 3. d4 {HERE} ( 3. Bc4 Bc5 4. d4 {HERE} 4... d6 ( 4... Bxd4)) 3... exd4 4. Nxd4 ( 4. c3 d5) *"},

		// The C version adds two comments here.
		{"two filters that match at one move give one mark", []string{"-Tf", "3k4/*/*/*/*/*/*/R3K3", "--fifty"}, []string{clock97},
			"80. Rb1 Kd8 81. Ra1 *", "80. Rb1 Kd8 81. Ra1 {HERE} *"},
		{"fifty moves without a capture or pawn move", []string{"--fifty"}, []string{clock97}, "80. Rb1 Kd8 81. Ra1 Ke8 82. e4 Kd8 *",
			"80. Rb1 Kd8 81. Ra1 {HERE} 81... Ke8 {HERE} 82. e4 Kd8 *"},
		{"75 moves without a capture or pawn move", []string{"--75"}, []string{clock147}, "105. Rb1 Kd8 106. Ra1 Ke8 107. e4 Kd8 *",
			"105. Rb1 Kd8 106. Ra1 {HERE} 106... Ke8 {HERE} 107. e4 Kd8 *"},
		{"five times the same position", []string{"--repetition5"}, nil, repeats5, repeats5 + " {HERE} *"},
		{"repeated positions", []string{"--repetition"}, nil, repeats, "1. Nf3 Nf6 2. Ng1 Ng8 3. Nf3 Nf6 4. Ng1 Ng8 {HERE} 5. Nf3 {HERE} *"},
		{"position and repetition", []string{"--repetition", "-Tf", "*/*/*/*/*/?????N*/*/*"}, nil, repeats,
			"1. Nf3 {HERE} 1... Nf6 2. Ng1 Ng8 3. Nf3 Nf6 4. Ng1 Ng8 {HERE} 5. Nf3 {HERE} *"},
		{"first position with a number of pieces", []string{"--piececount", "31"}, nil, "1. e4 d5 2. exd5 c6 3. d4 *", "1. e4 d5 2. exd5 {HERE} 2... c6 3. d4 *"},
		{"number of pieces in the start position", []string{"--piececount", "32"}, nil, "1. e4 d5 *", "{HERE} 1. e4 d5 *"},
		{"first position with the material", []string{"-y", "QRRBBNNPPPPPPPP:qrrbbnnppppppp"}, nil, "1. e4 d5 2. exd5 c6 3. d4 *",
			"1. e4 d5 2. exd5 {HERE} 2... c6 3. d4 *"},

		{"no mark without a filter for positions", []string{"-Tw", "Tal"}, []string{`[White "Tal"]`}, "1. e4 d5 *", "1. e4 d5 *"},
		{"no mark in a game that does not match the tags", []string{"-n", "-Tf", broadCenter, "-Tw", "nobody"}, nil, "1. e4 e5 2. d4 *", "1. e4 e5 2. d4 *"},
		{"no mark in a game that does not match another filter", []string{"-n", "-Tf", broadCenter, "--checkmate"}, nil, "1. e4 e5 2. d4 *", "1. e4 e5 2. d4 *"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{"-s", "--markmatches", "HERE"}, tt.args...), writeTestFile(t, "in.pgn", pgnGame("g", tt.pgn, tt.tags...)))

			stdout, stderr, _ := runForStatus(t, args...)

			if got := strings.ReplaceAll(moveText(stdout), "\n", " "); got != tt.want {
				t.Errorf("moves:\n%s\nwant:\n%s\nstderr: %s", got, tt.want, stderr)
			}
		})
	}
}

func TestMarkMatchesWithTheFEN(t *testing.T) {
	stdout, _, _ := runForStatus(t, "-s", "--markmatches", "FEN", "-Tf", broadCenter,
		writeTestFile(t, "in.pgn", pgnGame("g", "1. d4 d5 (1... c5 2. e4) 2. e4 *")))

	want := "1. d4 d5 ( 1... c5 2. e4 {rnbqkbnr/pp1ppppp/8/2p5/3PP3/8/PPP2PPP/RNBQKBNR b KQkq e3 0 2}) " +
		"2. e4 {rnbqkbnr/ppp1pppp/8/3p4/3PP3/8/PPP2PPP/RNBQKBNR b KQkq e3 0 2} *"
	if got := strings.ReplaceAll(moveText(stdout), "\n", " "); got != want {
		t.Errorf("moves:\n%s\nwant:\n%s", got, want)
	}
}

// The games in this file did not pass all filters, so they must stay as they are.
func TestMarksAndLabelsAreOnlyInGamesThatMatch(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"in.pgn":       pgnGame("g", "1. e4 e5 2. d4 *", `[White "Tal"]`),
		"criteria.txt": "White \"Tal\"\nFENPattern \"" + broadCenter + "\" center\n",
	})

	runForStatus(t, inDir(dir, []string{"-s", "-t", "DIR/criteria.txt", "--checkmate", "--markmatches", "HERE", "--addlabeltag",
		"--nonmatching", "DIR/others.pgn", "DIR/in.pgn"})...)

	others := readTestFile(t, dir+"/others.pgn")
	if got, want := moveText(others), "1. e4 e5 2. d4 *"; got != want || strings.Contains(others, "MatchLabel") {
		t.Errorf("the file for the other games has\n%s\nwant the moves %q and no label", others, want)
	}
}

func TestTheOutputEndsAtAQuietPosition(t *testing.T) {
	const (
		moves     = "1. e4 d5 2. exd5 Qxd5 3. Nc3 Qa5 4. d4 Nf6 5. Bd2 c6 6. Nd5 Qd8 7. Nxf6+ gxf6 8. Nf3 *"
		promotion = `[FEN "8/P6k/8/2p5/8/8/1P6/K7 w - - 0 1"]`
		queening  = "1. b4 c4 2. a8=Q c3 3. Qa7+ Kg6 4. Qb6+ Kg5 5. Kb1 Kg4 *"
		passant   = `[FEN "4k3/3p4/8/4P3/8/8/8/4K3 b - - 0 1"]`
	)
	tests := []struct {
		name string
		args []string
		tags []string
		pgn  string
		want string
	}{
		{"no quiet moves needed", []string{"--plylimit", "3"}, nil, moves, "1. e4 d5 2. exd5 *"},
		{"already quiet at the limit", []string{"--plylimit", "2", "--quiescent", "2"}, nil, moves, "1. e4 d5 *"},
		{"one quiet move after captures", []string{"--plylimit", "3", "--quiescent", "1"}, nil, moves, "1. e4 d5 2. exd5 Qxd5 3. Nc3 *"},
		{"two quiet moves after captures", []string{"--plylimit", "3", "--quiescent", "2"}, nil, moves, "1. e4 d5 2. exd5 Qxd5 3. Nc3 Qa5 *"},
		{"three quiet moves need more than the moves before the captures", []string{"--plylimit", "2", "--quiescent", "3"}, nil, moves,
			"1. e4 d5 2. exd5 Qxd5 3. Nc3 Qa5 4. d4 *"},
		{"quiet only at the end of the game", []string{"--plylimit", "13", "--quiescent", "2"}, nil, moves, moves},
		{"after a promotion", []string{"--plylimit", "3", "--quiescent", "1"}, []string{promotion}, queening, "1. b4 c4 2. a8=Q c3 *"},
		{"after checks", []string{"--plylimit", "5", "--quiescent", "2"}, []string{promotion}, queening, "1. b4 c4 2. a8=Q c3 3. Qa7+ Kg6 4. Qb6+ Kg5 5. Kb1 *"},
		{"after an en passant capture", []string{"--plylimit", "2", "--quiescent", "1"}, []string{passant}, "1... d5 2. exd6 Kd7 3. Kd2 *", "1... d5 2. exd6 Kd7 *"},

		// The limit counts the moves after -dropply, as docs/README.md says. The C version counts from the first move of the game.
		{"the count starts at the first move of the output", []string{"--dropply", "4", "--plylimit", "1", "--quiescent", "2"}, nil, moves, "3. Nc3 Qa5 *"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{"-s"}, tt.args...), writeTestFile(t, "in.pgn", pgnGame("g", tt.pgn, tt.tags...)))

			stdout, stderr, _ := runForStatus(t, args...)

			if got := strings.ReplaceAll(moveText(stdout), "\n", " "); got != tt.want {
				t.Errorf("moves:\n%s\nwant:\n%s\nstderr: %s", got, tt.want, stderr)
			}
		})
	}
}

func TestPositionOptionErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"hash code with a wrong letter", []string{"-H", "823g"}, `-H "823g" is not a hash code of 1 to 16 hexadecimal digits`},
		{"hash code that is too long", []string{"-H", "0823c9b50fd114196"}, `-H "0823c9b50fd114196" is not a hash code of 1 to 16 hexadecimal digits`},
		{"pattern with 7 ranks", []string{"-Tf", "*/*/*/*/*/*/*"}, `-Tf pattern "*/*/*/*/*/*/*" has 7 ranks instead of 8`},
		{"pattern for both colors with 7 ranks", []string{"--fenpatterni", "*/*/*/*/*/*/*"}, `-fenpatterni pattern "*/*/*/*/*/*/*" has 7 ranks instead of 8`},
		{"White and Black to move", []string{"--wtm", "--btm", "-Tf", afterE4}, "-wtm cannot be used with -btm"},
		{"negative depth", []string{"--matchplylimit", "-1", "-Tf", afterE4}, "invalid -matchplylimit -1"},
		{"text that ends a comment", []string{"--markmatches", "a}b", "-Tf", afterE4}, `invalid -markmatches "a}b"`},
		{"quiet moves without a limit", []string{"--quiescent", "2"}, "-quiescent needs -plylimit"},
		{"negative number of quiet moves", []string{"--plylimit", "3", "--quiescent", "-2"}, "invalid -quiescent -2"},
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
