package cql

import "testing"

func TestExchange(t *testing.T) {
	tests := []struct {
		name, fen string
		cases     []matchCase
	}{
		{"pawn without protection", "4k3/8/8/3p4/8/8/3R4/4K3 w - - 0 1", []matchCase{
			{"exchange d5 == 1", true},
			{"exchange . == 1", true},
			{"exchange R == 0", true},
			{"exchange e4", false}, // the square is empty
			{"exchange k == 0", true},
			{"hanging == d5", true},
		}},
		{"rook does not take a protected pawn", "4k3/8/4p3/3p4/8/8/3R4/4K3 w - - 0 1", []matchCase{
			{"exchange d5 == 0", true},
			{"hanging", false},
		}},
		{"pawn takes a protected rook", "4k3/8/4p3/3r4/2P5/8/8/4K3 b - - 0 1", []matchCase{
			{"exchange d5 == 4", true}, // 5 for the rook, 1 for the pawn
			{"hanging == d5", true},
		}},
		{"equal pieces", "4k3/8/4p3/3n4/2B5/8/8/4K3 w - - 0 1", []matchCase{
			{"exchange d5 == 0", true},
			{"hanging", false},
		}},
		{"the pawn takes first", "4k3/8/4p3/3p4/2P5/8/3R4/4K3 w - - 0 1", []matchCase{
			{"exchange d5 == 1", true},
			{"hanging == [c4, d5]", true}, // nothing protects c4
		}},
		{"second rook behind the first", "3rk3/8/8/3p4/8/8/3R4/3RK3 w - - 0 1", []matchCase{
			{"exchange d5 == 1", true},
		}},
		{"only one rook", "3rk3/8/8/3p4/8/8/3R4/4K3 w - - 0 1", []matchCase{
			{"exchange d5 == 0", true},
		}},
		{"the king takes", "8/8/8/8/6k1/3p4/3K4/8 w - - 0 1", []matchCase{
			{"hanging == d3", true},
		}},
		{"the king cannot take a protected pawn", "8/8/8/8/4k3/3p4/3K4/8 w - - 0 1", []matchCase{
			{"hanging", false},
		}},
		{"a knight takes", "5rk1/8/8/3p4/8/4N3/8/4K3 w - - 0 1", []matchCase{
			{"hanging == d5", true},
		}},
		{"a pinned knight cannot take", "4r1k1/8/8/3p4/8/4N3/8/4K3 w - - 0 1", []matchCase{
			{"hanging == e3", true},
		}},
		{"a pinned knight does not protect", "4k3/4n3/8/3p4/8/8/3R4/4R1K1 w - - 0 1", []matchCase{
			{"hanging == d5", true}, // the king protects e7
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { checkPosition(t, tt.fen, tt.cases) })
	}
}

func TestLoose(t *testing.T) {
	// Kings do not count, and the king on e1 protects the rook.
	checkPosition(t, "4k3/8/8/3p4/8/8/3R4/4K3 w - - 0 1", []matchCase{
		{"loose == d5", true},
		{"loose & R", false},
	})
	checkPosition(t, "4k3/3p4/8/8/8/8/3R4/4K3 w - - 0 1", []matchCase{{"loose", false}})
}

func TestFork(t *testing.T) {
	tests := []struct {
		name, fen, query string
		want             bool
	}{
		{"knight attacks king and rook", "r3k3/2N5/8/8/8/8/8/4K3 b - - 0 1", "fork == c7", true},
		{"the queen can take the knight", "r2qk3/2N5/8/8/8/8/8/4K3 b - - 0 1", "fork", false},
		{"a pawn protects the knight", "r2qk3/2N5/1P6/8/8/8/8/4K3 b - - 0 1", "fork == c7", true},
		{"pawn attacks two pieces", "6k1/8/2n1r3/3P4/8/8/8/6K1 b - - 0 1", "fork == d5", true},
		{"black pawn", "6k1/8/8/8/3p4/2N1R3/8/6K1 w - - 0 1", "fork == d4", true},
		{"rook attacks two loose knights", "4k3/8/8/8/n2R2n1/8/8/3K4 b - - 0 1", "fork == d4", true},
		{"pawns protect the knights", "4k3/8/8/1p3p2/n2R2n1/8/8/3K4 b - - 0 1", "fork", false},
		{"one of the two is protected", "4k3/8/8/1p6/n2R2n1/8/8/3K4 b - - 0 1", "fork", false},
		{"pawns do not count as targets", "4k3/8/8/8/p2R2p1/8/8/3K4 b - - 0 1", "fork", false},
		{"the king must leave the check first", "4k3/8/2n1r3/3P4/8/8/8/4K3 w - - 0 1", "fork", false},
		{"king attacks two loose pieces", "7k/8/8/2n1b3/3K4/8/8/8 w - - 0 1", "fork == d4", true},
		{"a pinned piece threatens nothing", "4k3/4r3/8/8/8/2b3b1/4R3/4K3 b - - 0 1", "fork & R", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { checkPosition(t, tt.fen, []matchCase{{tt.query, tt.want}}) })
	}
}

func TestSkewer(t *testing.T) {
	tests := []struct {
		name, fen string
		cases     []matchCase
	}{
		{"king in front of the queen", "3q4/8/8/3k4/8/8/8/3RK3 b - - 0 1", []matchCase{
			{"skewer == d5", true},
			{"skewer from R == d1", true},
			{"skewer to q == d8", true},
			{"skewer from . through . to . == d1", true},
			{"skewer through q", false},
			{"skewer from B", false},
			{"skewer to r", false},
		}},
		{"a pin is not a skewer", "3k4/8/8/3q4/8/8/8/3RK3 b - - 0 1", []matchCase{{"skewer", false}, {"pin == d5", true}}},
		{"bishop attacks two rooks", "4k3/6r1/8/4r3/8/8/1B6/4K3 b - - 0 1", []matchCase{{"skewer == e5", true}}},
		{"a lower value in front", "4k3/6r1/8/4n3/8/8/1B6/4K3 b - - 0 1", []matchCase{{"skewer", false}}},
		{"nothing protects the piece behind", "4k3/6n1/8/4r3/8/8/1B6/4K3 b - - 0 1", []matchCase{{"skewer == e5", true}}},
		{"the king protects the piece behind", "8/5kn1/8/4r3/8/8/1B6/4K3 b - - 0 1", []matchCase{{"skewer", false}}},
		{"a pawn behind does not count", "4k3/6p1/8/4r3/8/8/1B6/4K3 b - - 0 1", []matchCase{{"skewer", false}}},
		{"another piece in between", "4k3/6r1/5p2/4r3/8/8/1B6/4K3 b - - 0 1", []matchCase{{"skewer", false}}},
		{"black attacks", "3rk3/8/8/3K4/8/8/8/3Q4 w - - 0 1", []matchCase{{"skewer == d5", true}, {"skewer from r", true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { checkPosition(t, tt.fen, tt.cases) })
	}
}

func TestOverloaded(t *testing.T) {
	// The rook on d5 is the only piece that protects both knights.
	checkPosition(t, "7k/8/8/3r2n1/8/3n4/8/3R2RK w - - 0 1", []matchCase{{"overloaded == d5", true}})
	// A pawn protects the knight on g5 too.
	checkPosition(t, "7k/8/5p2/3r2n1/8/3n4/8/3R2RK w - - 0 1", []matchCase{{"overloaded", false}})
	// Nothing attacks the knight on g5.
	checkPosition(t, "7k/8/8/3r2n1/8/3n4/8/3R3K w - - 0 1", []matchCase{{"overloaded", false}})
}

func TestTrapped(t *testing.T) {
	// Three pawns catch the bishop, because it cannot go to a2.
	checkPosition(t, "4k3/8/p7/1p6/2p5/1B6/PPP5/4K3 w - - 0 1", []matchCase{{"trapped == b3", true}})
	checkPosition(t, "4k3/8/p7/1p6/2p5/1B6/1PP5/4K3 w - - 0 1", []matchCase{{"trapped", false}})
	// The bishop can take the rook on c4 for itself, but it only gets a pawn there above.
	checkPosition(t, "4k3/8/p7/1p6/2r5/1B6/PPP5/4K3 w - - 0 1", []matchCase{{"trapped", false}})
	// A protected bishop that nothing attacks is safe, although it has no free square.
	checkPosition(t, "4k3/8/8/8/8/1P6/B1P5/1K6 w - - 0 1", []matchCase{{"trapped", false}})
	// The knight gives check, but it cannot take the king, and it is lost on all squares.
	checkPosition(t, "7N/5k2/8/8/8/8/8/K5r1 b - - 0 1", []matchCase{{"trapped", false}})
}

func TestDiscoveries(t *testing.T) {
	const line = `[FEN "3qk3/8/8/3N4/8/8/8/3RK3 w - - 0 1"]` + "\n\n"
	checkGame(t, line+"1. Nc3 *", []matchCase{{"discoveredattack == d1", true}, {"discoveredcheck", false}})
	checkGame(t, line+"1. Rd2 *", []matchCase{{"discoveredattack", false}})
	checkGame(t, line+"1. Ke2 *", []matchCase{{"discoveredattack", false}})

	const file = `[FEN "4k3/8/8/8/4N3/8/8/4RK2 w - - 0 1"]` + "\n\n"
	checkGame(t, file+"1. Nc3+ *", []matchCase{
		{"discoveredcheck", true}, {"doublecheck", false}, {"discoveredattack == e1", true},
	})
	checkGame(t, file+"1. Nd6+ *", []matchCase{{"discoveredcheck", true}, {"doublecheck", true}})
	checkGame(t, `[FEN "4k3/8/8/8/8/8/8/3R1K2 w - - 0 1"]`+"\n\n1. Re1+ *", []matchCase{
		{"check", true}, {"discoveredcheck", false}, {"doublecheck", false}, {"discoveredattack", false},
	})
	// The rook moved too when the king castled.
	checkGame(t, `[FEN "5k2/8/8/8/8/8/8/4K2R w K - 0 1"]`+"\n\n1. O-O+ *", []matchCase{
		{"check", true}, {"discoveredcheck", false},
	})
	// The pawn that disappears from d5 opens the rank between the rook and the king.
	checkGame(t, `[FEN "8/3p4/8/k3P2R/8/8/8/4K3 b - - 0 1"]`+"\n\n1... d5 2. exd6+ *", []matchCase{
		{"discoveredcheck", true},
	})
	// The first position has no last move, so nothing shows who opened the line.
	checkPosition(t, "4k3/8/8/8/8/8/8/4RK2 b - - 0 1", []matchCase{{"check", true}, {"discoveredcheck", false}})
}

func TestMatesWithNames(t *testing.T) {
	tests := []struct {
		name, fen string
		cases     []matchCase
	}{
		{"rook on the last rank", "R5k1/5ppp/8/8/8/8/8/6K1 b - - 0 1", []matchCase{
			{"mate", true}, {"backrankmate", true}, {"smotheredmate", false},
		}},
		{"white king", "6k1/8/8/8/8/8/5PPP/3q2K1 w - - 0 1", []matchCase{{"backrankmate", true}}},
		{"the king has a free square", "R5k1/5pp1/7p/8/8/8/8/6K1 b - - 0 1", []matchCase{{"mate", false}, {"backrankmate", false}}},
		{"another rook guards the next rank", "R5k1/1R6/8/8/8/8/8/6K1 b - - 0 1", []matchCase{
			{"mate", true}, {"backrankmate", false},
		}},
		{"a rook can come between", "R5k1/1r3ppp/8/8/8/8/8/6K1 b - - 0 1", []matchCase{{"check", true}, {"backrankmate", false}}},
		{"a king that is not on its first rank", "8/8/8/8/8/ppp5/k6R/8 b - - 0 1", []matchCase{{"backrankmate", false}}},
		{"knight in the corner", "6rk/5Npp/8/8/8/8/8/6K1 b - - 0 1", []matchCase{
			{"mate", true}, {"smotheredmate", true}, {"backrankmate", false},
		}},
		{"a guarded square beside the king", "7k/5Npp/8/8/8/8/8/1K4R1 b - - 0 1", []matchCase{{"smotheredmate", false}}},
		{"the rook takes the knight", "5rrk/5Npp/8/8/8/8/8/6K1 b - - 0 1", []matchCase{{"check", true}, {"smotheredmate", false}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { checkPosition(t, tt.fen, tt.cases) })
	}
}

func TestSacrifice(t *testing.T) {
	tests := []struct {
		name, game string
		cases      []matchCase
	}{
		{"bishop takes a pawn", `[FEN "5rk1/5ppp/8/8/8/3B4/8/4K3 w - - 0 1"]` + "\n\n1. Bxh7+ *", []matchCase{
			{"sacrifice == 2", true}, // 3 for the bishop, 1 for the pawn
		}},
		{"knight goes to an attacked square", `[FEN "4k3/8/2p5/8/8/2N5/8/4K3 w - - 0 1"]` + "\n\n1. Nd5 *", []matchCase{
			{"sacrifice == 3", true},
		}},
		{"a pawn takes back", `[FEN "4k3/8/2p5/8/4P3/2N5/8/4K3 w - - 0 1"]` + "\n\n1. Nd5 *", []matchCase{
			{"sacrifice == 2", true}, // 3 for the knight, 1 for the pawn
		}},
		{"equal exchange", `[FEN "4k3/8/2p5/3n4/8/2N5/8/4K3 w - - 0 1"]` + "\n\n1. Nxd5 *", []matchCase{{"sacrifice", false}}},
		{"a quiet move", `[FEN "4k3/8/8/8/8/2N5/8/4K3 w - - 0 1"]` + "\n\n1. Nd5 *", []matchCase{{"sacrifice", false}}},
		{"a pawn loses only itself on the last rank", `[FEN "4k3/2P5/8/8/8/8/8/4K3 w - - 0 1"]` + "\n\n1. c8=Q+ *", []matchCase{
			{"sacrifice", false},
		}},
		{"the rook takes the new queen", `[FEN "3rk3/2P5/8/8/8/8/8/4K3 w - - 0 1"]` + "\n\n1. c8=Q *", []matchCase{
			{"sacrifice == 1", true},
		}},
		{"nobody can take after mate", `[FEN "6rk/6pp/7N/8/8/8/6Q1/6RK w - - 0 1"]` + "\n\n1. Nf7# *", []matchCase{
			{"mate", true}, {"sacrifice", false},
		}},
		{"queen sacrifice", `[FEN "5rk1/6pp/7N/8/2Q5/8/8/7K b - - 0 1"]` + "\n\n1... Kh8 2. Qg8+ Rxg8 3. Nf7# *", []matchCase{
			{"sacrifice == 7", true}, // the queen for the rook (9 - 5), and the king takes the knight (3)
			{"smotheredmate", true}, {"mate sacrifice", false},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { checkGame(t, tt.game, tt.cases) })
	}
}

func TestMateIn(t *testing.T) {
	tests := []struct {
		name, fen string
		cases     []matchCase
	}{
		{"mate in one", "6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1", []matchCase{
			{"matein 1 == 1", true}, {"matein 3 == 1", true},
		}},
		// 1. Kf7 Kh7 2. Rh1#
		{"mate in two", "7k/8/5K2/8/8/8/8/R7 w - - 0 1", []matchCase{
			{"matein 1", false}, {"matein 2 == 2", true},
		}},
		// 1. Nf7+ Kg8 2. Nh6+ Kh8 3. Qg8+ Rxg8 4. Nf7#
		{"philidor's mate in four", "5r1k/6pp/8/6N1/2Q5/8/8/7K w - - 0 1", []matchCase{
			{"matein 1", false}, {"matein 3", false}, {"matein 4 == 4", true},
		}},
		{"stalemate is not mate", "7k/5Q2/8/6K1/8/8/8/8 b - - 0 1", []matchCase{{"stalemate", true}, {"matein 1", false}}},
		{"the side that is mated", "R5k1/5ppp/8/8/8/8/8/6K1 b - - 0 1", []matchCase{{"mate", true}, {"matein 1", false}}},
		{"black to move", "r5k1/8/8/8/8/8/5PPP/6K1 b - - 0 1", []matchCase{{"matein 1", true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { checkPosition(t, tt.fen, tt.cases) })
	}
	checkErrors(t, map[string]string{
		"matein":     `"matein" needs a number of moves from 1 to 5`,
		"matein 0":   `"matein" needs a number of moves from 1 to 5`,
		"matein 6":   `"matein" needs a number of moves from 1 to 5`,
		"matein -- ": `"matein" needs a number of moves from 1 to 5`,
	})
}
