package cql

import "testing"

func TestClock(t *testing.T) {
	// The clock of the first move of each side does not run on Lichess.
	const lichess = `[TimeControl "300+3"]` + "\n\n" +
		"1. d4 { [%eval 0.15] [%clk 0:05:00] } 1... d5 { [%eval 0.27] [%clk 0:05:00] } " +
		"2. Nc3 { [%clk 0:05:02] } 2... Nf6 { [%clk 0:04:21] } 3. Bf4 { D01 } 3... c5 { [%clk 0:03:00] } *"
	checkGame(t, lichess, []matchCase{
		{"position 0 : clock", false},
		{"position 1 : clock == 300", true},
		{"position 1 : timespent == 0", true},
		{"position 2 : timespent == 0", true},
		{"position 3 : clock == 302", true},
		{"position 3 : clock white == 302", true},
		{"position 3 : clock black == 300", true},
		{"position 1 : clock black", false}, // Black has not moved
		{"position 3 : timespent == 1", true},
		{"position 4 : timespent == 42", true}, // 300 + 3 - 261
		{"position 5 : clock", false},
		{"position 5 : timespent", false},
		{"position 6 : clock white", false},
		{"position 6 : timespent == 84", true}, // 261 + 3 - 180
		{"flipcolor {clock white == 180}", true},
		{"clock white == 180", false},
	})

	// Chess.com adds the increment to the first move too, and writes tenths of a second.
	const chessCom = `[TimeControl "900+10"]` + "\n\n1. e4 {[%clk 0:14:21.9]} 1... c5 {[%clk 0:14:58.1]} 2. f4 {[%clk 0:14:29.8]} *"
	checkGame(t, chessCom, []matchCase{
		{"position 1 : clock == 861", true},
		{"position 1 : timespent == 48", true}, // 900 + 10 - 861.9 = 48.1
		{"position 2 : timespent == 11", true}, // 900 + 10 - 898.1 = 11.9
		{"position 3 : timespent == 2", true},  // 861.9 + 10 - 869.8 = 2.1
	})
}

func TestTimeControls(t *testing.T) {
	tests := []struct {
		name, game string
		cases      []matchCase
	}{
		{"moves in a period", `[TimeControl "40/7200:1800"]` + "\n\n1. e4 {[%clk 1:59:00]} *", []matchCase{{"timespent == 60", true}}},
		{"days for each move", `[TimeControl "1/259200"]` + "\n\n1. e4 {[%clk 71:00:00]} e5 {[%clk 72:00:00]} 2. d4 {[%clk 70:00:00]} *", []matchCase{
			{"position 1 : timespent == 3600", true},
			{"position 3 : timespent == 7200", true},
		}},
		{"unknown", `[TimeControl "?"]` + "\n\n1. e4 {[%clk 1:59:00]} e5 {[%clk 1:58:00]} 2. d4 {[%clk 1:57:00]} *", []matchCase{
			{"position 1 : timespent", false},
			{"position 3 : timespent == 120", true},
		}},
		{"more time than before", "1. e4 {[%clk 0:01:00]} e5 {[%clk 0:01:00]} 2. d4 {[%clk 0:31:00]} *", []matchCase{{"timespent", false}}},
		{"time for the move", "1. e4 {[%emt 0:05:42]} e5 {[%emt 0:00:01.5] [%clk 0:10:00]} *", []matchCase{
			{"position 1 : timespent == 342", true},
			{"position 2 : timespent == 1", true},
			{"position 1 : clock", false},
		}},
		{"comment after a sign", "1. e4 $1 {[%clk 0:01:00]} *", []matchCase{{"clock == 60", true}}},
		{"second comment", "1. e4 {Best by test} {[%clk 0:01:00]} *", []matchCase{{"clock == 60", true}}},
		{"not a time", "1. e4 {[%clk x]} e5 {[%clk]} 2. d4 {[%clk 0:-1:00]} d5 {[%clk 0:01:00} 3. e5 {[%clock 0:01:00]} *", []matchCase{
			{"clock", false},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { checkGame(t, tt.game, tt.cases) })
	}
}

func TestEvaluation(t *testing.T) {
	const game = "1. e4 {[%eval 0.18]} e5 {[%eval 0.31]} 2. Nf3 {[%eval -6.05,24]} f6 {[%eval #3]} " +
		"3. Nxe5 {[%eval #-1]} fxe5 {[%eval 12.5]} 4. Qh5+ {[%eval 80.01]} *"
	checkGame(t, game, []matchCase{
		{"position 0 : eval", false},
		{"position 1 : eval == 18", true},
		{"position 1 : eval white == 18", true},
		{"position 1 : eval black == -18", true},
		{"position 3 : eval == -605", true},
		{"position 4 : eval == 9997", true},
		{"position 4 : eval black == -9997", true},
		{"position 5 : eval == -9999", true},
		{"flipcolor {eval white == 605}", true},

		{"position 1 : evalloss", false}, // the first evaluation is not known
		{"position 2 : evalloss == 13", true},
		{"position 3 : evalloss == 636", true},
		{"position 4 : evalloss == 1605", true}, // from 605 to a lost position, which counts as -1000
		{"position 5 : evalloss == 2000", true},
		{"position 6 : evalloss == 2000", true},
		{"position 7 : evalloss == 0", true}, // both positions are won
	})
	checkGame(t, "1. e4 {[%eval 0.18]} e5 {no evaluation} 2. Nf3 {[%eval 0.2]} f6 {[%eval x]} 3. d4 {[%eval #x]} *", []matchCase{
		{"evalloss", false},
		{"position 4 : eval", false},
		{"position 5 : eval", false},
	})
}

func TestOwnNamesAreFree(t *testing.T) {
	// A query that uses one of the new names for a variable or a function has priority, so
	// queries for the official program stay valid.
	checkGame(t, "1. e4 e5 *", []matchCase{
		{"fork=3 fork==3", true},
		{"function trapped(x){x==2} trapped(ply)", true},
		{"piece loose in N loose & b1", true},
		{"dictionary clock clock[1]=7 clock[1]==7", true},
	})
}
