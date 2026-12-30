package main

import (
	"reflect"
	"strings"
	"testing"
)

// ratedGames returns games with different players, dates, ratings and time controls.
func ratedGames() string {
	return pgnGame("g1", "1. e4 c5 1-0", `[White "Tal, Mihail"]`, `[Black "Keres, Paul"]`, `[Date "1961.05.04"]`, `[Result "1-0"]`,
		`[WhiteElo "2700"]`, `[BlackElo "2600"]`, `[TimeControl "40/9000"]`, `[Annotator "Kasparov, Garry"]`, `[HashCode "0123abcd"]`, `[ECO "B90"]`) +
		pgnGame("g2", "1. e4 e5 0-1", `[White "Keres, Paul"]`, `[Black "Mihail Tal"]`, `[Date "1962.??.??"]`, `[Result "0-1"]`,
			`[WhiteElo "2400"]`, `[BlackElo "2710"]`, `[TimeControl "300+5"]`, `[Annotator "Nunn, John"]`, `[HashCode "0123ffff"]`, `[ECO "C42"]`) +
		pgnGame("g3", "1. d4 d5 1/2-1/2", `[White "Fischer, Robert"]`, `[Black "Spassky, Boris"]`, `[Date "1972.07.11"]`, `[Result "1/2-1/2"]`,
			`[WhiteElo "2785"]`, `[BlackElo "?"]`, `[TimeControl "*180"]`) +
		pgnGame("g4", "1. c4 c5 *", `[White "Petrosian, Tigran"]`, `[Black "Botvinnik, Mikhail"]`, `[Date "????.??.??"]`, `[Result "*"]`,
			`[TimeControl "?"]`) +
		pgnGame("g5", "1. d4 Nf6 1-0", `[White "Botvinnik, Mikhail"]`, `[Black "Tal, Mihail"]`, `[Date "1962.03.15"]`, `[Result "1-0"]`,
			`[WhiteElo "2720"]`, `[BlackElo "2700"]`, `[TimeControl "40/7200:20/3600"]`, `[Annotator "Kasparov, Garry"]`)
}

// The expected games come from the manual of the C version of pgn-extract and from runs of
// that version. Names that an option gives can match any part of the tag value here.
func TestTagOptions(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"player with either color", []string{"-Tp", "Tal"}, []string{"g1", "g2", "g5"}},
		{"one of several players", []string{"-Tp", "Keres", "-Tp", "Botvinnik"}, []string{"g1", "g2", "g4", "g5"}},
		{"-p and -Tp are the same option", []string{"-p", "Keres", "-Tp", "Botvinnik"}, []string{"g1", "g2", "g4", "g5"}},
		{"one of several White players", []string{"-Tw", "tal", "-Tw", "Fischer"}, []string{"g1", "g3"}},
		{"one of several Black players", []string{"-Tb", "Keres", "-Tb", "Spassky"}, []string{"g1", "g3"}},
		{"White and Black player", []string{"-Tw", "Tal", "-Tb", "Tal"}, []string{}},
		{"an empty name is ignored", []string{"-Tw", "", "-Tw", "Fischer"}, []string{"g3"}},

		{"annotator", []string{"-Ta", "kasparov"}, []string{"g1", "g5"}},
		{"one of several annotators", []string{"-Ta", "Kasparov", "-Ta", "Nunn"}, []string{"g1", "g2", "g5"}},

		{"start of a hash code", []string{"-Th", "0123"}, []string{"g1", "g2"}},
		{"longer start of a hash code", []string{"-Th", "0123a"}, []string{"g1"}},
		{"end of a hash code", []string{"-Th", "ffff"}, []string{}},

		{"start of an ECO code", []string{"-Te", "b"}, []string{"g1"}},
		{"end of an ECO code", []string{"-Te", "90"}, []string{}},
		{"one of several ECO codes", []string{"-Te", "B9", "-Te", "C42"}, []string{"g1", "g2"}},

		{"one of several results", []string{"-Tr", "1-0", "-Tr", "0-1"}, []string{"g1", "g2", "g5"}},
		{"short form of a draw", []string{"-Tr", "1/2"}, []string{"g3"}},

		{"start of a time control", []string{"-Tt", "40/"}, []string{"g1", "g5"}},
		{"end of a time control", []string{"-Tt", "9000"}, []string{}},
		{"one of several time controls", []string{"-Tt", "300", "-Tt", "*180"}, []string{"g2", "g3"}},

		{"year", []string{"-Td", "1962"}, []string{"g2", "g5"}},
		{"year and month", []string{"-Td", "1962.03"}, []string{"g5"}},
		{"one of several years", []string{"-Td", "1961", "-Td", "1972"}, []string{"g1", "g3"}},
		{"before a year", []string{"-Td", "b1962"}, []string{"g1"}},
		{"before a month", []string{"-Td", "b1962.03"}, []string{"g1", "g2"}},
		{"after a day", []string{"-Td", "a1961.05.04"}, []string{"g2", "g3", "g5"}},
		{"between two dates", []string{"-Td", "a1961", "-Td", "b1972"}, []string{"g1", "g2", "g5"}},
		{"an empty date is ignored", []string{"-Td", "", "-Td", "1961"}, []string{"g1"}},
		{"a year and a limit must both match", []string{"-Td", "1961", "-Td", "1962", "-Td", "a1962.01.01"}, []string{"g5"}},

		{"White name that sounds the same", []string{"-S", "-Tw", "Tahl"}, []string{"g1"}},
		{"Black name that sounds the same", []string{"-S", "-Tb", "Tahl"}, []string{"g2", "g5"}},
		{"annotator that sounds the same", []string{"-S", "-Ta", "Kasparow"}, []string{"g1", "g5"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{"-s"}, tt.args...), writeTestFile(t, "in.pgn", ratedGames()))

			stdout, stderr, status := runForStatus(t, args...)

			if got := eventsIn(stdout); !reflect.DeepEqual(got, tt.want) || status != 0 {
				t.Errorf("selected %q with status %d, want %q with status 0\nstderr: %s", got, status, tt.want, stderr)
			}
		})
	}
}

func TestTheDateOptionNeedsADate(t *testing.T) {
	for _, value := range []string{"b", "March", "bMarch", "62", "?"} {
		t.Run(value, func(t *testing.T) {
			stdout, stderr, status := runForStatus(t, "-Td", value, writeTestFile(t, "in.pgn", ratedGames()))

			want := `Error: -Td "` + value + `" is not a date such as 1962.03.15, b1962 or a1962`
			if stdout != "" || !strings.HasPrefix(stderr, want+"\n") || status != 1 {
				t.Errorf("stdout %q, stderr %q, status %d; want no output, the message %q and status 1", stdout, stderr, status, want)
			}
		})
	}
}

// The expected games come from the manual of the C version of pgn-extract and from runs of
// that version, with one difference: Date <> "1962" leaves out the complete year here.
func TestTagCriteriaFile(t *testing.T) {
	rounds := pgnGame("round 1", "1. e4 *", `[Round "1"]`) + pgnGame("board 2 of round 1", "1. e4 *", `[Round "1.2"]`) +
		pgnGame("round 10", "1. e4 *", `[Round "10"]`)
	twoRatings := pgnGame("both in the range", "1. e4 *", `[WhiteElo "2500"]`, `[BlackElo "2550"]`) +
		pgnGame("one above and one below", "1. e4 *", `[WhiteElo "2700"]`, `[BlackElo "2300"]`) +
		pgnGame("Black in the range", "1. e4 *", `[WhiteElo "2300"]`, `[BlackElo "2500"]`)
	places := pgnGame("Tilburg", "1. e4 *", `[Site "Linares"]`) + pgnGame("Moscow", "1. e4 *", `[Site "Riga"]`)
	unrated := pgnGame("White", "1. e4 *", `[WhiteElo "0"]`, `[BlackElo "2500"]`) + pgnGame("Black", "1. e4 *", `[WhiteElo "2500"]`, `[BlackElo "0"]`)
	times := pgnGame("30 minutes", "1. e4 *", `[TimeControl "1800+10"]`) + pgnGame("5 minutes", "1. e4 *", `[TimeControl "300"]`) +
		pgnGame("3 days for a move", "1. e4 *", `[TimeControl "1/259200"]`) + pgnGame("moves and increment", "1. e4 *", `[TimeControl "40/7200+30"]`) +
		pgnGame("no time control", "1. e4 *", `[TimeControl "-"]`)

	tests := []struct {
		name    string
		args    []string
		content string
		pgn     string
		want    []string
	}{
		{"a value matches the start of the tag", nil, `White "tal"`, ratedGames(), []string{"g1"}},
		{"a year matches the start of the date", nil, `Date "1962"`, ratedGames(), []string{"g2", "g5"}},
		{"a value does not match the end of the tag", nil, `Player "Tal"`, ratedGames(), []string{"g1", "g5"}},
		{"with = the complete value must match", nil, `White = "Tal"`, ratedGames(), []string{}},
		{"with = the letter case is not important", nil, `White = "tal, mihail"`, ratedGames(), []string{"g1"}},
		{"with tagsubstr a value matches any part", []string{"--tagsubstr"}, `Player "Tal"`, ratedGames(), []string{"g1", "g2", "g5"}},

		{"<> leaves out the values with this start", nil, `White <> "Tal"`, ratedGames(), []string{"g2", "g3", "g4", "g5"}},
		{"<> leaves out a complete year", nil, `Date <> "1962"`, ratedGames(), []string{"g1", "g3", "g4"}},
		{"<> keeps the games without the tag", nil, `WhiteElo <> "2700"`, ratedGames(), []string{"g2", "g3", "g4", "g5"}},
		{"<> compares whole numbers", nil, `Round <> "1"`, rounds, []string{"round 10"}},
		{"<> with an empty value keeps the games with a value", nil, `WhiteElo <> ""`, pgnGame("no rating", "1. e4 *", `[WhiteElo ""]`) + twoRatings,
			[]string{"both in the range", "one above and one below", "Black in the range"}},
		{"with tagsubstr <> leaves out the values with this part", []string{"--tagsubstr"}, `Black <> "Tal"`, ratedGames(), []string{"g1", "g3", "g4"}},

		{"the rating of one player is above a limit", nil, `Elo > "2700"`, ratedGames(), []string{"g2", "g3", "g5"}},
		{"the rating of one player is at a limit", nil, `Elo >= "2700"`, ratedGames(), []string{"g1", "g2", "g3", "g5"}},
		{"the rating of one player has this start", nil, `Elo "271"`, ratedGames(), []string{"g2"}},
		{"with tagsubstr the rating of one player has this part", []string{"--tagsubstr"}, `Elo "71"`, ratedGames(), []string{"g2"}},
		{"the same player must match both limits", nil, "Elo > \"2400\"\nElo < \"2600\"", twoRatings, []string{"both in the range", "Black in the range"}},
		{"limits for one player and for White", nil, "Elo > \"2400\"\nWhiteElo < \"2400\"", twoRatings, []string{"Black in the range"}},

		{"difference above a limit", nil, `EloDiff > "100"`, ratedGames(), []string{"g2"}},
		{"difference at a limit", nil, `EloDiff >= "100"`, ratedGames(), []string{"g1", "g2"}},
		{"difference below a limit", nil, `EloDiff < "100"`, ratedGames(), []string{"g5"}},
		{"exact difference", nil, `EloDiff = "20"`, ratedGames(), []string{"g5"}},
		{"a rating of 0 is unknown", nil, `EloDiff > "100"`, unrated, []string{}},
		{"difference between two limits", nil, "EloDiff > \"20\"\nEloDiff < \"310\"", ratedGames(), []string{"g1"}},

		{"time at a limit", nil, `TimeControl >= "300"`, ratedGames(), []string{"g1", "g2", "g5"}},
		{"time of a sandclock", nil, `TimeControl < "300"`, ratedGames(), []string{"g3"}},
		{"time of the first period", nil, `TimeControl = "7200"`, ratedGames(), []string{"g5"}},
		{"time between two limits", nil, "TimeControl > \"200\"\nTimeControl < \"8000\"", ratedGames(), []string{"g2", "g5"}},
		{"other time", nil, `TimeControl <> "300"`, ratedGames(), []string{"g1", "g3", "g4", "g5"}},
		{"start of the time control", nil, `TimeControl "40/"`, ratedGames(), []string{"g1", "g5"}},
		{"a number without an operator is the start of the time control", nil, `TimeControl "40"`, ratedGames(), []string{"g1", "g5"}},
		{"regular expression that is a number", nil, `TimeControl ~ "5"`, ratedGames(), []string{"g2"}},
		{"complete time control", nil, `TimeControl = "300+5"`, ratedGames(), []string{"g2"}},
		{"time is compared as a number", nil, `TimeControl >= "600"`, times, []string{"30 minutes", "3 days for a move", "moves and increment"}},
		{"time after the number of moves", nil, `TimeControl = "7200"`, times, []string{"moves and increment"}},

		{"regular expression as in the C version", nil, `White =~ "^F.*t$"`, ratedGames(), []string{"g3"}},
		{"comment as in the C version", nil, "% Games of Fischer\nWhite \"Fischer\"", ratedGames(), []string{"g3"}},
		{"names that sound the same", []string{"-S"}, `Player "Tahl"`, ratedGames(), []string{"g1", "g2", "g5"}},
		{"annotator that sounds the same", []string{"-S"}, `Annotator "Kasparow"`, ratedGames(), []string{"g1", "g5"}},
		{"site that sounds the same", []string{"-S"}, `Site "Linarez"`, places, []string{"Tilburg"}},
		{"event that sounds the same", []string{"-S"}, `Event "Tillburg"`, places, []string{"Tilburg"}},
		{"<> leaves out the names that sound the same", []string{"-S"}, `White <> "Tahl"`, ratedGames(), []string{"g2", "g3", "g4", "g5"}},
		{"an ECO code is not a name with a sound", []string{"-S"}, `ECO "B91"`, ratedGames(), []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append(append([]string{"-s"}, tt.args...), "-t", writeTestFile(t, "criteria.txt", tt.content+"\n"), writeTestFile(t, "in.pgn", tt.pgn))

			stdout, stderr, status := runForStatus(t, args...)

			if got := eventsIn(stdout); !reflect.DeepEqual(got, tt.want) || status != 0 {
				t.Errorf("selected %q with status %d, want %q with status 0\nstderr: %s", got, status, tt.want, stderr)
			}
		})
	}
}
