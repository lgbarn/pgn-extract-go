package main

import (
	"strings"
	"testing"
)

// openingGames returns games with different first moves.
func openingGames() string {
	return pgnGame("najdorf", "1. e4 c5 2. Nf3 d6 3. d4 cxd4 4. Nxd4 Nf6 5. Nc3 a6 *") +
		pgnGame("alapin", "1. e4 c5 2. c3 d5 *") +
		pgnGame("Ne2", "1. e4 c5 2. Ne2 Nc6 *") +
		pgnGame("queen", "1. d4 d5 2. c4 e6 *") +
		pgnGame("english", "1. c4 b6 2. d4 Bb7 *") +
		pgnGame("owen", "1. e4 b6 2. d4 Bb7 *") +
		pgnGame("reti", "1. Nf3 d5 2. d4 Nf6 3. c4 e6 *") +
		pgnGame("short", "1. e4 *")
}

// The expected games come from runs of the C version of pgn-extract, unless a comment gives a
// different source.
func TestMoveLinesWithAlternatives(t *testing.T) {
	tests := []struct {
		name string
		args []string
		line string
		want string
	}{
		{"any first move", nil, "* b6", "english owen"},
		{"any move at the end", nil, "e4 *", "najdorf alapin Ne2 owen"},
		{"any moves of Black", nil, "d4 * c4 *", "queen english"},
		{"one move of any kind", nil, "*", "najdorf alapin Ne2 queen english owen reti short"},
		{"at least six half-moves", nil, "* * * * * *", "najdorf reti"},
		{"any move after a move number", nil, "1. e4 1... c5 2.*", "najdorf alapin Ne2"},

		{"one of two moves", nil, "e4 c5 Nf3|c3", "najdorf alapin"},
		{"two notations of one move", nil, "e4 c5 Nf3 d6 d4 cxd4|cd Nxd4|Nd4", "najdorf"},

		{"not this move", nil, "e4 c5 !Nf3", "alapin Ne2"},
		{"not one of two moves", nil, "e4 c5 !Nf3|Ne2", "alapin"},
		{"not one of two moves in parentheses", nil, "e4 c5 !(Nf3|Ne2)", "alapin"},
		{"not this first move", nil, "!e4", "queen english reti"},
		{"not this move of Black", nil, "e4 !c5", "owen"},

		// Without -P, the side must not make the move anywhere in the length of the line.
		{"no Nf3 in the first moves", nil, "* * !Nf3", "alapin Ne2 queen english owen"},
		{"no Nf3 as the second move", []string{"-P"}, "* * !Nf3", "alapin Ne2 queen english owen reti"},
		{"no Nf6 in the first moves", nil, "* !Nf6 * * d4", "najdorf"},
		{"no Nf6 as the first move", []string{"-P"}, "* !Nf6 * * c4|d4 *", "najdorf reti"},
		{"a move that only Black must not make", nil, "* !d4 *", "najdorf alapin Ne2 queen english owen reti"},
		{"a move that must be there and must not be there", nil, "!d4 * d4", ""},
		{"a move that must not be the first move", []string{"-P"}, "!d4 * d4", "english owen reti"},

		{"any move and a move, any order", nil, "* * d4 *", "queen english owen reti"},
		{"any move and a move, same order", []string{"-P"}, "* * d4 *", "english owen reti"},
		{"one of two moves, same order", []string{"-P"}, "d4|c4 * d4", "english"},
		// 1. d4 d5 2. c4 also has these moves, with d4 as the second one of the line. The C version does
		// not find it, because it uses the first d4 for the first place of the line.
		{"one of two moves, any order", nil, "d4|c4 * d4", "queen english"},

		// The games make these moves, and the games also have the necessary length after them.
		{"later in the game, same order", []string{"-vanywhere", "-P"}, "d4 * !Nc3", "najdorf queen reti"},
		{"later in the game, any order", []string{"-vanywhere"}, "d4 * !Nc3", "najdorf queen english owen reti"},
		{"any move later in the game", []string{"-vanywhere"}, "Nf3 * d4", "najdorf reti"},

		// The program converts UCI and long algebraic moves to SAN.
		{"alternatives in UCI", nil, "e2e4 c7c5 g1f3|c2c3", "najdorf alapin"},
		{"move to exclude in UCI", nil, "e2e4 c7c5 !g1f3", "alapin Ne2"},
		{"UCI after two notations of one move", nil, "e4|e2e4 c7c5 g1f3", "najdorf"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines := writeTestFile(t, "lines.txt", "% comment of the C version\n"+tt.line+"\n")
			args := append([]string{"-s", "-v", lines}, tt.args...)

			stdout, stderr, status := runForStatus(t, append(args, writeTestFile(t, "in.pgn", openingGames()))...)

			if got := strings.Join(eventsIn(stdout), " "); got != tt.want || status != 0 {
				t.Errorf("selected %q with status %d, want %q with status 0\nstderr: %s", got, status, tt.want, stderr)
			}
		})
	}
}
