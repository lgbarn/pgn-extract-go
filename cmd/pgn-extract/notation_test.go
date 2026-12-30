package main

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The expected values in this file come from runs of the C version of pgn-extract and from its
// manual, unless a comment gives a different source.

// allKindsOfMoves has castling to both sides, captures of all kinds, two promotions, an en
// passant capture, checks and a variation.
func allKindsOfMoves() string {
	return pgnGame("g", "1. exd6 O-O-O (1... O-O 2. O-O-O gxh1=Q) 2. O-O-O Bxc3 3. bxc3 gxh1=N 4. Rxh1 Nf6 5. d7+ Nxd7 "+
		"6. Kb1 Nf6 7. Nd4 Rhe8 8. Nb5 a6 9. Nd6+ Kc7 10. Nxe8+ *",
		`[SetUp "1"]`, `[FEN "r3k2r/pp1n1ppp/8/3pP3/1b6/2N2N2/PPP2PpP/R3K2R w KQkq d6 0 1"]`)
}

func TestLongNotationsWithCaptures(t *testing.T) {
	tests := []struct{ format, want string }{
		{"xlalg", "1. e5xd6ep e8-c8 ( 1... e8-g8 2. e1-c1 g2xh1Q) 2. e1-c1 Bb4xc3 3. b2xc3 g2xh1N 4. Rd1xh1 Nd7-f6 5. d6-d7+ Nf6xd7 " +
			"6. Kc1-b1 Nd7-f6 7. Nf3-d4 Rh8-e8 8. Nd4-b5 a7-a6 9. Nb5-d6+ Kc8-c7 10. Nd6xe8+ *"},
		{"xolalg", "1. e5xd6ep O-O-O ( 1... O-O 2. O-O-O g2xh1Q) 2. O-O-O Bb4xc3 3. b2xc3 g2xh1N 4. Rd1xh1 Nd7-f6 5. d6-d7+ Nf6xd7 " +
			"6. Kc1-b1 Nd7-f6 7. Nf3-d4 Rh8-e8 8. Nd4-b5 a7-a6 9. Nb5-d6+ Kc8-c7 10. Nd6xe8+ *"},
		// The manual of the C version defines the next two: the letter of a captured piece
		// follows the x, but not for a pawn.
		{"xlalgc", "1. e5xd6ep e8-c8 ( 1... e8-g8 2. e1-c1 g2xRh1Q) 2. e1-c1 Bb4xNc3 3. b2xBc3 g2xRh1N 4. Rd1xNh1 Nd7-f6 5. d6-d7+ Nf6xd7 " +
			"6. Kc1-b1 Nd7-f6 7. Nf3-d4 Rh8-e8 8. Nd4-b5 a7-a6 9. Nb5-d6+ Kc8-c7 10. Nd6xRe8+ *"},
		{"xolalgc", "1. e5xd6ep O-O-O ( 1... O-O 2. O-O-O g2xRh1Q) 2. O-O-O Bb4xNc3 3. b2xBc3 g2xRh1N 4. Rd1xNh1 Nd7-f6 5. d6-d7+ Nf6xd7 " +
			"6. Kc1-b1 Nd7-f6 7. Nf3-d4 Rh8-e8 8. Nd4-b5 a7-a6 9. Nb5-d6+ Kc8-c7 10. Nd6xRe8+ *"},
	}
	for _, tt := range tests {
		t.Run(tt.format, func(t *testing.T) {
			stdout, _, _ := runForStatus(t, "-s", "-w", "1000", "-W", tt.format, writeTestFile(t, "in.pgn", allKindsOfMoves()))
			if got := moveText(stdout); got != tt.want {
				t.Errorf("moves = %q\nwant    %q", got, tt.want)
			}
		})
	}
}

func TestSpecialMovesInLongNotation(t *testing.T) {
	const (
		castling  = `[FEN "5k2/8/8/8/8/8/8/4K2R w K - 0 1"]`
		mate      = `[FEN "r6k/1P4pp/8/8/8/8/8/K7 w - - 0 1"]`
		chess960  = `[FEN "1r2k1r1/pppppppp/8/8/8/8/PPPPPPPP/1R2K1R1 w GBgb - 0 1"]`
		noCastles = `[FEN "4k3/8/8/8/8/8/8/8 w - - 0 1"]`
	)
	tests := []struct {
		name string
		args []string
		pgn  string
		want string
	}{
		{"castling with check", []string{"-W", "xlalg"}, pgnGame("g", "1. O-O+ Kg7 *", castling), "1. e1-g1+ Kf8-g7 *"},
		{"castling with check and the letter O", []string{"-W", "xolalg"}, pgnGame("g", "1. O-O+ Kg7 *", castling), "1. O-O+ Kf8-g7 *"},
		{"promotion with mate", []string{"-W", "xlalg"}, pgnGame("g", "1. bxa8=Q# *", mate), "1. b7xa8Q# *"},
		{"no check signs", []string{"-W", "xlalg", "--nochecks"}, pgnGame("g", "1. O-O+ Kg7 *", castling), "1. e1-g1 Kf8-g7 *"},
		{"null move", []string{"-W", "xlalg"}, pgnGame("g", "1. e4 e5 (1... -- 2. d4) *"), "1. e2-e4 e7-e5 ( 1... -- 2. d2-d4) *"},
		{"input in UCI format", []string{"-W", "xlalg"}, pgnGame("g", "1. g1f3 d7d5 2. f3e5 f7f6 3. e5f7 e8f7 *"),
			"1. Ng1-f3 d7-d5 2. Nf3-e5 f7-f6 3. Ne5-f7 Ke8xf7 *"},
		// The C version writes e1xg1 here, although the king takes nothing.
		{"Chess960 castling names the squares of the king and the rook", []string{"-W", "xlalg"},
			pgnGame("g", "1. O-O O-O-O *", `[Variant "Chess960"]`, chess960), "1. e1-g1 e8-b8 *"},
		// The C version does not write a game with an illegal move.
		{"an illegal move keeps its text", []string{"-W", "xlalg"}, pgnGame("g", "1. e4 e5 2. Ke3 *"), "1. e2-e4 e7-e5 2. Ke3 *"},
		{"illegal castling keeps its text", []string{"-W", "xlalg"}, pgnGame("g", "1. O-O *", noCastles), "1. O-O *"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{"-s", "-w", "1000"}, tt.args...), writeTestFile(t, "in.pgn", tt.pgn))
			stdout, _, _ := runForStatus(t, args...)
			if got := moveText(stdout); got != tt.want {
				t.Errorf("moves = %q\nwant    %q", got, tt.want)
			}
		})
	}
}

// Many files leave out the signs for a check, a mate or a capture, or have them in the wrong place.
func TestSignsForCheckMateAndCapture(t *testing.T) {
	const (
		castling  = `[FEN "5k2/8/8/8/8/8/8/4K2R w K - 0 1"]`
		promotion = `[FEN "7k/P7/8/8/8/8/8/K7 w - - 0 1"]`
		discovery = `[FEN "4k3/8/8/8/4N3/8/8/K3R3 w - - 0 1"]`
	)
	tests := []struct {
		name string
		args []string
		pgn  string
		want string
	}{
		{"missing mate", nil, pgnGame("g", "1. f3 e5 2. g4 Qh4 0-1"), "1. f3 e5 2. g4 Qh4# 0-1"},
		{"missing check", nil, pgnGame("g", "1. e4 f5 2. Qh5 g6 *"), "1. e4 f5 2. Qh5+ g6 *"},
		{"check instead of mate", nil, pgnGame("g", "1. f3 e5 2. g4 Qh4+ 0-1"), "1. f3 e5 2. g4 Qh4# 0-1"},
		{"mate instead of check", nil, pgnGame("g", "1. e4 f5 2. Qh5# g6 *"), "1. e4 f5 2. Qh5+ g6 *"},
		{"neither check nor mate", nil, pgnGame("g", "1. e4+ e5# 2. Nf3+ *"), "1. e4 e5 2. Nf3 *"},
		{"two signs for a double check", nil, pgnGame("g", "1. Nd6++ Kf8 *", discovery), "1. Nd6+ Kf8 *"},
		{"castling with check", nil, pgnGame("g", "1. O-O Kg7 *", castling), "1. O-O+ Kg7 *"},
		{"promotion with check", nil, pgnGame("g", "1. a8=Q Kg7 *", promotion), "1. a8=Q+ Kg7 *"},
		{"missing capture", nil, pgnGame("g", "1. e4 e5 2. Nf3 Nc6 3. Ne5 Ne5 *"), "1. e4 e5 2. Nf3 Nc6 3. Nxe5 Nxe5 *"},
		{"no capture", nil, pgnGame("g", "1. Nxf3 Nxc6 *"), "1. Nf3 Nc6 *"},
		{"missing capture and check", nil, pgnGame("g", "1. e4 e5 2. Qh5 Nc6 3. Qf7 *"), "1. e4 e5 2. Qh5 Nc6 3. Qxf7+ *"},
		{"variation", nil, pgnGame("g", "1. e4 f5 (1... e5 2. Qh5 g6 3. Qe5) 2. Qh5 *"),
			"1. e4 f5 ( 1... e5 2. Qh5 g6 3. Qxe5+) 2. Qh5+ *"},
		{"null move", nil, pgnGame("g", "1. e4 f5 2. Qh5 g6 (2... -- 3. -- Nf6) *"), "1. e4 f5 2. Qh5+ g6 ( 2... -- 3. -- Nf6) *"},
		{"captures of a pawn", nil, pgnGame("g", "1. e4 Nf6 2. e5 d5 3. exd6 Nc6 4. dxc7 Rg8 5. cxd8=Q *"),
			"1. e4 Nf6 2. e5 d5 3. exd6 Nc6 4. dxc7 Rg8 5. cxd8=Q+ *"},
		{"long notation", []string{"-W", "xlalg"}, pgnGame("g", "1. f3 e5 2. g4 Qh4 0-1"), "1. f2-f3 e7-e5 2. g2-g4 Qd8-h4# 0-1"},
		{"without signs for check and mate", []string{"--nochecks"}, pgnGame("g", "1. e4 e5 2. Qh5 Nc6 3. Qf7 *"), "1. e4 e5 2. Qh5 Nc6 3. Qxf7 *"},
		// The C version does not write a game with an illegal move. The position after it is not known.
		{"moves from an illegal move on", nil, pgnGame("g", "1. e4 f5 2. Qh5 g6 3. Ke3 h6 4. Qg6 *"), "1. e4 f5 2. Qh5+ g6 3. Ke3 h6 4. Qg6 *"},
		{"FEN that is not valid", nil, pgnGame("g", "1. Nf3+ Nxc6 *", `[FEN "4k3/8/8/8/8/8/4K3 w - - 0 1"]`), "1. Nf3+ Nxc6 *"},
		// The C version uses the rules of chess for each game. In Antichess there is no check, and
		// databases use # for the king that wins in the center in King of the Hill.
		{"rules without check", nil, pgnGame("g", "1. e4 f5 2. Qh5 g6 *", `[Variant "Antichess"]`), "1. e4 f5 2. Qh5 g6 *"},
		{"rules with another way to win", nil, pgnGame("g", "1. e4 e5 2. Ke2 a6 3. Kd3 a5 4. Kc4 a4 5. Kd5# 1-0", `[Variant "King of the Hill"]`),
			"1. e4 e5 2. Ke2 a6 3. Kd3 a5 4. Kc4 a4 5. Kd5# 1-0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{"-s"}, tt.args...), writeTestFile(t, "in.pgn", tt.pgn))
			stdout, _, _ := runForStatus(t, args...)
			if got := moveText(stdout); got != tt.want {
				t.Errorf("moves = %q\nwant    %q", got, tt.want)
			}
		})
	}
}

func TestSignsInTheOtherOutputFiles(t *testing.T) {
	const want = "1. f3 e5 2. g4 Qh4# 0-1"
	wrong := pgnGame("g", "1. f3 e5 2. g4 Qh4+ 0-1")
	for _, tt := range []struct {
		options []string
		input   string
	}{
		{[]string{"-p", "Tal", "--nonmatching"}, wrong},
		{[]string{"-D", "-d"}, pgnGame("g", want) + wrong}, // the signs make no difference for duplicates
	} {
		file := filepath.Join(t.TempDir(), "out.pgn")
		runForStatus(t, append(tt.options, file, "-s", writeTestFile(t, "in.pgn", tt.input))...)
		if got := moveText(readTestFile(t, file)); got != want {
			t.Errorf("%v: moves = %q, want %q", tt.options, got, want)
		}
	}
}

func TestOtherPieceLetters(t *testing.T) {
	const line = "1. e4 d5 2. exd5 Qxd5 3. Nc3 Qd8 4. Nf3 Bg4 5. Bc4 Nc6 6. O-O Qd7 7. Re1 O-O-O 8. Kf1 b5 9. Bxb5 *"
	const german = "1. e4 d5 2. exd5 Dxd5 3. Sc3 Dd8 4. Sf3 Lg4 5. Lc4 Sc6 6. O-O Dd7 7. Te1 O-O-O 8. Kf1 b5 9. Lxb5 *"
	tests := []struct{ name, format, pgn, want string }{
		{"German", "sanBSLTDK", pgnGame("g", line), german},
		{"the letters of the input stay the same", "sanPNBRQK", pgnGame("g", line), line},
		{"promotions and variations", "sanBSLTDK", allKindsOfMoves(),
			"1. exd6 O-O-O ( 1... O-O 2. O-O-O gxh1=D) 2. O-O-O Lxc3 3. bxc3 gxh1=S 4. Txh1 Sf6 5. d7+ Sxd7 " +
				"6. Kb1 Sf6 7. Sd4 The8 8. Sb5 a6 9. Sd6+ Kc7 10. Sxe8+ *"},
		{"two characters for a piece", "sanBS+pLTDK+g", pgnGame("g", "1. Nf3 Nf6 2. Ng1 Ng8 3. e4 e5 4. Ke2 Bc5 *"),
			"1. Spf3 Spf6 2. Spg1 Spg8 3. e4 e5 4. Kge2 Lc5 *"},
		{"letters in the enhanced long notation", "elalgBSLTDK", pgnGame("g", line),
			"1. e2e4 d7d5 2. e4d5 Dd8d5 3. Sb1c3 Dd5d8 4. Sg1f3 Lc8g4 5. Lf1c4 Sb8c6 6. O-O Dd8d7 7. Tf1e1 O-O-O 8. Kg1f1 b7b5 9. Lc4b5 *"},
		{"letters for captured pieces and promotions", "xolalgcBSLTDK", allKindsOfMoves(),
			"1. e5xd6ep O-O-O ( 1... O-O 2. O-O-O g2xTh1D) 2. O-O-O Lb4xSc3 3. b2xLc3 g2xTh1S 4. Td1xSh1 Sd7-f6 5. d6-d7+ Sf6xd7 " +
				"6. Kc1-b1 Sd7-f6 7. Sf3-d4 Th8-e8 8. Sd4-b5 a7-a6 9. Sb5-d6+ Kc8-c7 10. Sd6xTe8+ *"},
		// The C version has only letters of one byte. These are the letters of a Russian book, in
		// which the king has two letters, and the chess symbols of Unicode.
		{"Cyrillic letters", "san\u041f\u041a\u0421\u041b\u0424\u041a+\u0440", pgnGame("g", "1. Nf3 e5 2. Rg1 Ke7 3. Nxe5 *"),
			"1. \u041af3 e5 2. \u041bg1 \u041a\u0440e7 3. \u041axe5 *"},
		{"chess symbols", "san\u2659\u2658\u2657\u2656\u2655\u2654", pgnGame("g", "1. Nf3 e5 2. Rg1 Ke7 3. Nxe5 *"),
			"1. \u2658f3 e5 2. \u2656g1 \u2654e7 3. \u2658xe5 *"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, _, _ := runForStatus(t, "-s", "-w", "1000", "-W", tt.format, writeTestFile(t, "in.pgn", tt.pgn))
			if got := moveText(stdout); got != tt.want {
				t.Errorf("moves = %q\nwant    %q", got, tt.want)
			}
		})
	}
}

// The manual of the C version: -W without a name keeps the text of the moves in the input.
func TestSourceNotation(t *testing.T) {
	const line = "1. e2-e4 e7e5 2. Sg1-f3 Sb8-c6 3. Lb5 a6 4. 0-0 Nge7 5. d4 ed ( 5... e:d4 6. S:d4) 6. Nxd4 h6 7. N:c6 *"
	for _, moves := range []string{
		line,
		"1. e4 a6 2. e5 d5 3. e5:d6e.p. Qxd6 4. d4 e5 5. dxe6ep+ *",
		"1. f2f3 e7e5 2. g2g4 d8h4# *",
		"1. e4+ e5 2. Qh5 Nc6 3. Qf7# *",
		"1. e4 e5 2. Qh5 Nc6 3. Q:f7 *",
		"1. f4 e5 2. fxe5 Ke7 3. Nh3 Ke6 4. g3 Kf5 5. Bg2 d6 6. 0-0 *", // castling with check
		"1. e4 e5 2. Sf6 0-0 3. d2-d4 *",                               // an illegal move
	} {
		stdout, _, _ := runForStatus(t, "-s", "-w", "1000", "-W", "source", writeTestFile(t, "in.pgn", pgnGame("g", moves)))
		if got := moveText(stdout); got != moves {
			t.Errorf("moves = %q\nwant    %q", got, moves)
		}
	}
}

func TestSourceNotationChangesOnlyTheOutput(t *testing.T) {
	const line = "1. e2-e4 e7e5 2. Sg1-f3 Sb8-c6 3. Lb5 a6 4. 0-0 *"
	input := writeTestFile(t, "in.pgn", pgnGame("g", line))
	stdout, _, _ := runForStatus(t, "-s", "-W", "source", "-v", writeTestFile(t, "lines.txt", "e4 e5 Nf3 Nc6 Bb5 a6 O-O"), input)
	if got := moveText(stdout); got != line {
		t.Errorf("moves of the game with the line = %q\nwant %q", got, line)
	}
}

func TestSourceNotationInSplitVariations(t *testing.T) {
	input := writeTestFile(t, "in.pgn", pgnGame("g", "1. e2-e4 e7e5 (1... c7c5 2. Sf3) 2. Lc4 *"))
	stdout, _, _ := runForStatus(t, "-s", "--notags", "-W", "source", "--splitvariants", input)
	want := []string{"1. e2-e4 e7e5 2. Lc4 *", "1. e2-e4 c7c5 2. Sf3 *"}
	if got := strings.FieldsFunc(stdout, func(r rune) bool { return r == '\n' }); !reflect.DeepEqual(got, want) {
		t.Errorf("games = %q, want %q", got, want)
	}
}

func TestErrorsInTheNameOfANotation(t *testing.T) {
	const letters = "use six piece letters, for a pawn, knight, bishop, rook, queen and king, such as sanBSLTDK"
	const names = "use san, lalg, halg, elalg, xlalg, xolalg, xlalgc, xolalgc, uci, epd, fen, cm or source"
	tests := []struct{ format, want string }{
		{"xyz", names},
		{"lalgBSLTDK", names},
		{"cmBSLTDK", names},
		{"sanBSLTD", letters},
		{"sanBSLTDKX", letters},
		{"sanB+SLTDK", letters},  // five pieces, the first is BS
		{"sanBSLTDK+", letters},  // no character after the +
		{"san+BSLTDK", letters},  // no character before the +
		{"sanBSLT4K", letters},   // a digit is the number of a rank
		{"sanBSLT K", letters},   // a space ends a move
		{"sanBSLTD\"", letters},  // a quote ends a JSON string
		{"xlalgcSLTDK", letters}, // the name is xlalgc
	}
	for _, tt := range tests {
		t.Run(tt.format, func(t *testing.T) {
			stdout, stderr, status := runForStatus(t, "-W", tt.format, writeTestFile(t, "in.pgn", pgnGame("g", "1. e4 *")))
			if status != 1 || stdout != "" || !strings.Contains(stderr, tt.want) || !strings.Contains(stderr, "invalid -W ") {
				t.Errorf("status %d, output %q, message %q; want status 1 and %q", status, stdout, stderr, tt.want)
			}
		})
	}
}

func TestChessmasterFormat(t *testing.T) {
	const names = "WHITE: Tal\nBLACK: Botvinnik\n\n"
	players := []string{`[White "Tal"]`, `[Black "Botvinnik"]`}
	tests := []struct {
		name  string
		args  []string
		moves string
		want  []string
	}{
		{"comments and a result after a white move", nil,
			"{Before the game there is a long comment with many words, so that it does not fit on one line.} " +
				"1. e4 e5 {A comment.} 2. Nf3 {This comment after a white move is so long that it needs three lines " +
				"in this format, and each of the lines starts in the same column.} Nc6 3. Bb5 a6 (3... Nf6 4. O-O) 4. Ba4 1-0",
			[]string{
				"; Before the game there is a long comment with many words, so that it does",
				"; not fit on one line.",
				"  1. e4             e5             ; A comment.",
				"  2. Nf3            ...            ; This comment after a white move is so",
				"                                   ; long that it needs three lines in this",
				"                                   ; format, and each of the lines starts",
				"                                   ; in the same column.",
				"     ...            Nc6            ",
				"  3. Bb5            a6             ",
				"  4. Ba4            ...            ; and black resigns",
				"     ...            ",
			}},
		{"comment as long as the line", []string{"-w", "21"}, "{aaaa bbbbb cccccccc d} 1. e4 e5 0-1", []string{
			"; aaaa bbbbb cccccccc",
			"; d",
			"  1. e4             e5             ; and white resigns",
		}},
		{"comment longer than the line", []string{"-w", "20"}, "{aaaa bbbbb cccccccc d} 1. e4 e5 0-1", []string{
			"; aaaa bbbbb",
			"; cccccccc d",
			"  1. e4             e5             ; and white resigns",
		}},
		{"evaluation after each move, up to an illegal move", []string{"--evaluation"}, "1. e4 {first} e5 2. Nf3 Ke4 3. d4 d5 1-0", []string{
			"  1. e4             ...            ; first 1.00",
			"     ...            e5             ; 0.00",
			"  2. Nf3            ...            ; -0.20",
			"     ...            Ke4            ",
			"  3. d4             d5             ; and black resigns",
		}},
		{"final position after the last move", []string{"-F", "-w", "200"}, "1. e4 e5 2. Nf3 1-0", []string{
			"  1. e4             e5             ",
			`  2. Nf3            ...            ; "rnbqkbnr/pppp1ppp/8/4p3/4P3/5N2/PPPP1PPP/RNBQKB1R b KQkq - 1 2"`,
			"     ...                           ; and black resigns",
		}},
		{"mate has no other result", nil, "1. f3 e5 2. g4 Qh4# 0-1", []string{
			"  1. f3             e5             ",
			"  2. g4             Qh4++          ",
		}},
		{"result after a comment for a black move", nil, "1. e4 e5 {agreed} 1/2-1/2", []string{
			"  1. e4             e5             ; agreed",
			"                                   ; draw",
		}},
		{"result after a comment for a white move", nil, "1. e4 e5 2. Nf3 {end} *", []string{
			"  1. e4             e5             ",
			"  2. Nf3            ...            ; end",
			"     ...                           ; incomplete result",
		}},
		{"result after a black move", nil, "1. e4 e5 0-1", []string{"  1. e4             e5             ; and white resigns"}},
		// The C version forgets the comment after a NAG.
		{"comment after a NAG", nil, "1. e4 e5 $1 {good} 0-1", []string{
			"  1. e4             e5             ; good",
			"                                   ; and white resigns",
		}},
		// The C version writes no empty line after the next two games.
		{"mate by White", nil, "1. e4 e5 2. Bc4 Nc6 3. Qh5 Nf6 4. Qxf7# 1-0", []string{
			"  1. e4             e5             ",
			"  2. Bc4            Nc6            ",
			"  3. Qh5            Nf6            ",
			"  4. Qxf7++         ",
		}},
		{"mate by White with a comment", nil, "1. e4 e5 2. Bc4 Nc6 3. Qh5 Nf6 4. Qxf7# {mate} 1-0", []string{
			"  1. e4             e5             ",
			"  2. Bc4            Nc6            ",
			"  3. Qh5            Nf6            ",
			"  4. Qxf7++         ...            ; mate",
			"     ...            ",
		}},
		{"no comments", []string{"-C"}, "{before} 1. e4 e5 {after} 0-1", []string{"  1. e4             e5             ; and white resigns"}},
		// The C version ignores the next three options.
		{"no result", []string{"--noresults"}, "1. e4 e5 {after} 0-1", []string{"  1. e4             e5             ; after"}},
		{"no check signs", []string{"--nochecks"}, "1. f3 e5 2. g4 Qh4# 0-1", []string{
			"  1. f3             e5             ",
			"  2. g4             Qh4            ",
		}},
		{"no clocks", []string{"--noclocks"}, "1. e4 {[%clk 0:03:00]} e5 {[%clk 0:02:59] good} 0-1", []string{
			"  1. e4             e5             ; good",
			"                                   ; and white resigns",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{"-s", "-W", "cm", "-w", "75"}, tt.args...), writeTestFile(t, "in.pgn", pgnGame("g", tt.moves, players...)))
			stdout, stderr, status := runForStatus(t, args...)
			if want := names + strings.Join(tt.want, "\n") + "\n\n"; stdout != want {
				t.Errorf("output:\n%s\nwant:\n%s", stdout, want)
			}
			if stderr != "" || status != 0 {
				t.Errorf("status %d, message %q; want status 0 and no message", status, stderr)
			}
		})
	}
}

// The Chessmaster format cannot give the start position. The C version writes the moves and a
// message too, but no number before the first black move.
func TestChessmasterFormatWithAStartPosition(t *testing.T) {
	input := writeTestFile(t, "in.pgn", pgnGame("one", "1. e4 *")+
		pgnGame("two", "7... Kd7 8. e4 *", `[SetUp "1"]`, `[FEN "4k3/8/8/8/8/8/4P3/4K3 b - - 0 7"]`)+
		pgnGame("three", "1. d4 *", `[SetUp "1"]`, `[FEN "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"]`)+
		pgnGame("four", "*", `[SetUp "1"]`, `[FEN "4k3/8/8/8/8/8/4P3/4K3 b - - 0 7"]`))
	stdout, stderr, status := runForStatus(t, "-s", "-W", "cm", "--noresults", input)

	want := strings.Join([]string{
		"WHITE: ", "BLACK: ", "", "  1. e4             ", "",
		"WHITE: ", "BLACK: ", "", "  7. ...            Kd7            ", "  8. e4             ", "",
		"WHITE: ", "BLACK: ", "", "  1. d4             ", "",
		"WHITE: ", "BLACK: ", "", "", "",
	}, "\n")
	if stdout != want {
		t.Errorf("output:\n%s\nwant:\n%s", stdout, want)
	}
	const message = ": the Chessmaster format has no place for the start position of this game\n"
	if want := input + ": game at line 5" + message + input + ": game at line 17" + message; stderr != want || status != 0 {
		t.Errorf("status %d, message %q; want status 0 and %q", status, stderr, want)
	}
}

// Each of these notations is legal input, but the C manual says that this is not so for the
// notations that name the captured piece.
func TestTheProgramReadsTheLongNotationsWithCaptures(t *testing.T) {
	input := writeTestFile(t, "in.pgn", allKindsOfMoves())
	want, _, _ := runForStatus(t, "-s", input)
	for _, format := range []string{"xlalg", "xolalg", "xlalgBSLTDK", "sanBSLTDK", "elalgBSLTDK"} {
		t.Run(format, func(t *testing.T) {
			converted, _, _ := runForStatus(t, "-s", "-W", format, input)
			got, stderr, _ := runForStatus(t, "-s", writeTestFile(t, "converted.pgn", converted))
			if !reflect.DeepEqual(got, want) || stderr != "" {
				t.Errorf("the converted game = %q\nwant %q\nmessage: %q", got, want, stderr)
			}
		})
	}
}
