package cql

import (
	"testing"

	"github.com/lgbarn/pgn-extract-go/internal/engine"
)

const taggedGame = `[Event "Wijk aan Zee"]
[Site "Wijk aan Zee NED"]
[Date "1999.01.20"]
[EventDate "1999.01.16"]
[White "Kasparov, Garry"]
[Black "Topalov, Veselin"]
[Result "1-0"]
[WhiteElo "2812"]
[BlackElo "2700"]
[ECO "B07"]
[Source "a book"]

{A famous game} 1. e4 d6 $5 {Eval: 43, a surprise} 2. d4 $1 Nf6 1-0`

func TestTextOperators(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{`"pin" + "mate" == "pinmate"`, true},
		{`"The file h1" > "The file H1"`, true},
		{`"" < "a"`, true},
		{`"A" < "a"`, true},
		{`"Ab" > "A"`, true},
		{`"b" <= "a"`, false},
		{`"a" <= "k" <= "z"`, true},
		{`"a" <= "K" <= "z"`, false},
		{`"a" != "b"`, true},
		{`#"pin" == 3`, true},
		{`#"" == 0`, true},
		{`#("pin" + \n) == 4`, true},
		{`#"pin\n" == 5`, true}, // a backslash has no meaning inside quotation marks
		{`"pin\n"[3] == \\`, true},
		{`"et" in "Reti"`, true},
		{`"Et" in "Reti"`, false},
		{`indexof("n" "pin") == 2`, true},
		{`indexof("mate" "pin" + "mate") == 3`, true},
		{`indexof("x" "pin")`, false},
		{`lowercase "Kasparov 1987" == "kasparov 1987"`, true},
		{`uppercase "Tal" == "TAL"`, true},
		{`uppercase "Karpov" + "Kasparov" == "KARPOVKasparov"`, true},
		{`max("a" "c" "b") == "c"`, true},
		{`min("b" "a") == "a"`, true},
	})
}

func TestTextConversions(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{`int "32" == 32`, true},
		{`int "-2" == -2`, true},
		{`int "xy"`, false},
		{`int ""`, false},
		{`int "32" + "1" == 321`, true}, // the texts are joined first
		{`int "32" + 1 == 33`, true},    // but a number is not a part of a text
		{`int "3" + int "4" + 5 == 12`, true},
		{`ascii "A" == 65`, true},
		{`ascii "a" == 97`, true},
		{`ascii 65 == "A"`, true},
		{`ascii \" == 34`, true},
		{`ascii 34 == \"`, true},
		{`ascii 65 + 2 == "C"`, true},
		{`ascii 65 + "C" == "AC"`, true},
		{`ascii "zug"`, false},
		{`ascii 0`, false},
		{`ascii 256`, false},
		{`C="K" ascii ascii C - ascii "A" + ascii "a" == "k"`, true},
		{`str("pin" "mate" 43) == "pinmate43"`, true},
		{`str(2<1 K) == "<false>e1"`, true},
		{`str(1<2) == "1"`, true},
		{`str(check) == "<false>"`, true},
		{`str(not check) == "<true>"`, true},
		{`str("pin" \n "mate") == "pin" + \n + "mate"`, true},
		{`X="pin" str X == "pin"`, true},
		{`str(R) == "[a1,h1]"`, true},
		{`str([]) == "[]"`, true},
		{`piece x=K str(x) == "Ke1"`, true},
		{`x=K str(x) == "e1"`, true},
	})
}

func TestTextIndex(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{`"hello"[0] == "h"`, true},
		{`"hello"[4] == "o"`, true},
		{`"hello"[-1] == "o"`, true},
		{`"hello"[-2] == "l"`, true},
		{`"hello"[5]`, false},
		{`"hello"[-5] == "h"`, true},
		{`"hello"[-6]`, false},
		{`("hello" + "goodbye")[5] == "g"`, true},
		{`("hello" + "goodbye")[#"hello"+3] == "d"`, true},
		{`"filename.cql"[-4:] == ".cql"`, true},
		{`"mate"[0:2] == "ma"`, true},
		{`"mate"[1:2] == "a"`, true},
		{`"mate"[1:100] == "ate"`, true},
		{`"mate"[1:1] == ""`, true},
		{`"mate"[1:-1] == "at"`, true},
		{`"mate"[-2:-1] == "t"`, true},
		{`"mate"[2:1] == ""`, true},
		{`"mate"[:3] == "mat"`, true},
		{`"mate"[:] == "mate"`, true},
	})
}

// The series of changes comes from https://gadycosteff.com/cql/strings.html.
func TestTextIndexAssignment(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{`x="a" x[0]="b" x == "b"`, true},
		{`x="b" x[0]="hello" x == "hello"`, true},
		{`x="hello" x[-2]="c" x == "helco"`, true},
		{`x="helco" x[5]="z"`, false},
		{`x="helco" not {x[5]="z"} x == "helco"`, true},
		{`x="a" x[0:0]="b" x == "ba"`, true},
		{`x="ba" x[2:2]="This" x == "baThis"`, true},
		{`x="bahis" x[-3:-1]="HEY" x == "baHEYs"`, true},
		{`x="baHEYs" x[2:4]="Z" x == "baZYs"`, true},
		{`x="baZYs" x[:2]="VV" x == "VVZYs"`, true},
		{`x="VVZYs" x[2:]="" x == "VV"`, true},
		{`X="zug" X+="zwang" X == "zugzwang"`, true},
	})
}

func TestRegularExpressions(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{`"football" ~~ "f.*l"`, true},
		{`"football" ~~ "[otba]+ll"`, true},
		{`"football" ~~ "z"`, false},
		{`x={"football" ~~ "otb"} x == "otb"`, true},
		{`x={"football" ~~ "[otba]+"} x == "ootba"`, true},
		{`"hello" ~~ "z*" == ""`, true}, // an empty text is a match
		{`"hello" ~~ "z+"`, false},
		{`"football" ~~ "(o+)tba(l+)" \0 == "ootball" \1 == "oo" \2 == "ll"`, true},
		{`"football" ~~ "(o+)tba(l+)" \-0 == 1 \-1 == 1 \-2 == 6`, true},
		{`"mate: 23" ~~ "mate: (\d+)" \-0 == 0 \-1 == 6 \1 in "1234"`, true},
		{`"hello23" ~~ "ello(\d+)" int \1 == 23`, true},
		{`X="foot" Y="ball" X+Y ~~ "tba" == "tba"`, false}, // ~~ comes before +
		{`X="foot" Y="ball" (X+Y) ~~ "tba" == "tba"`, true},
		{`T="Tal said: " + \" + "mate" + \" T ~~ "\x22mate\x22"`, true},
		{`"Borrgov" ~~ "Bor{2,3}gov"`, true},
		{`"Borgov" ~~ "Bor{2,3}gov"`, false},
	})
}

func TestWhileWithRegularExpression(t *testing.T) {
	const countSquares = `function CountSquares(Arg){
	  NumSquares=0
	  while(Arg~~"[a-h][1-8]")
	    NumSquares+=1
	  NumSquares
	}
	`
	checkPosition(t, engine.InitialFEN, []matchCase{
		{countSquares + `CountSquares("No squares")==0`, true},
		{countSquares + `CountSquares("One c6 square")==1`, true},
		{countSquares + `CountSquares("Foura1d3squae8c7")==4`, true},
		{`S=[] T="Two: a2a1a1a2" while(T~~"[a-h][1-8]") S = S | makesquare \0 S == [a1,a2]`, true},
		{`S="a" + \n + "b" + \n while(S~~\n) S[\-0]=" " S == "a b "`, true},
		{`L=0 S="pin" + \n + "mate" + \n while(S~~".+") {L+=1 Last=\0} L == 2 Last == "mate"`, true},
	})
}

func TestTagFilters(t *testing.T) {
	checkGame(t, taggedGame, []matchCase{
		{`event == "Wijk aan Zee"`, true},
		{`event "aan"`, true},
		{`event "Aan"`, false},
		{`site ~~ "NED$"`, true},
		{`site "Linares"`, false},
		{`date == "1999.01.20"`, true},
		{`date "1999"`, true},
		{`date ~~ "(\d{4})\.(\d{2})\.(\d{2})" int \1 == year int \3 == 20`, true},
		{`eventdate == "1999.01.16"`, true},
		{`eco == "B07"`, true},
		{`year == 1999`, true},
		{`player white == "Kasparov, Garry"`, true},
		{`player white "Topalov"`, false},
		{`player black "Topalov"`, true},
		{`player "Topalov"`, true},
		{`"Topalov" in player`, true},
		{`player == player white + \n + player black`, true},
		{`player ~~ "K(ot|aspar)ov"`, true},
		{`elo white == 2812`, true},
		{`elo black == 2700`, true},
		{`elo == 2812`, true}, // the higher one
		{`result 1-0`, true},
		{`result 0-1`, false},
		{`result 1/2-1/2`, false},
		{`tag "Source" == "a book"`, true},
		{`tag "source"`, false}, // the name must have the same case
		{`tag "Missing"`, false},
		{`not tag "Missing"`, true},
	})
}

func TestTagFiltersWithoutValue(t *testing.T) {
	checkGame(t, `[Date "????.??.??"]
[WhiteElo "?"]
[BlackElo "2100"]

1. e4 *`, []matchCase{
		{"year", false},
		{"not year", true},
		{"elo white", false},
		{"elo black == 2100", true},
		{"elo == 2100", true},
	})
}

func TestFlipColorOfTags(t *testing.T) {
	checkGame(t, taggedGame, []matchCase{
		{`flipcolor {player white "Topalov" result 0-1}`, true},
		{`flipcolor {player white "Topalov" result 1-0}`, false},
		{`flipcolor {player white "Topalov" elo white == 2700}`, true},
		{`flipcolor {player white "Topalov" elo black == 2812}`, true},
	})
}

func TestComments(t *testing.T) {
	checkGame(t, taggedGame, []matchCase{
		{`cql(matchcount 2) originalcomment`, true},
		{`initial originalcomment == "A famous game"`, true},
		{`originalcomment "surprise" ply == 2`, true},
		{`hascomment "surprise"`, true},
		{`originalcomment "Surprise"`, false},
		{`originalcomment ~~ "Eval: (\d+)" int \1 == 43`, true},
		{`originalcomment "$5" ply == 2`, true},
		{`originalcomment "!?" ply == 2`, true},
		{`originalcomment "!" ply == 3`, true},
		{`originalcomment "?"`, false},
		{`cql(matchcount 1) originalcomment "$1"`, true},
	})
}

func TestCommentsAroundSignsAndVariations(t *testing.T) {
	const game = "1. e4 {one} $1 {two [%clk 0:01:00]} (1. d4 {other} d5) {three [%eval 0.5]} e5 *"
	checkGame(t, game, []matchCase{
		{`ply == 1 originalcomment == "one two [%clk 0:01:00] three [%eval 0.5]"`, true},
		{`originalcomment "other"`, false},
		{`cql(variations) variation originalcomment == "other"`, true},
		{`ply == 1 clock white == 60 eval == 50`, true},
	})
}

func TestFEN(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{`fen == "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"`, true},
		{`fen "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR"`, true},
		{`fen "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR b - - 5 9"`, true}, // only the pieces count
		{`fen "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKB1R"`, false},
		{`fen "aa..kbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBAA"`, true},
		{`fen "Aa..kbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBAA"`, false},
		{`fen "rnbqkbnr/pppppppp/8/8/___5/8/PPPPPPPP/RNBQKBNR"`, true},
		{`fen "rnb1kbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR"`, false},
	})
	// The numbers for the halfmove clock and the move are always 0 and 1.
	checkPosition(t, "4k3/8/8/8/8/8/8/4K2R b K - 12 40", []matchCase{
		{`fen == "4k3/8/8/8/8/8/8/4K2R b K - 0 1"`, true},
		{`fen "4k3/8/8/8/8/8/8/R3K3"`, false},
		{`flipvertical fen "3k4/8/8/8/8/8/8/R2K4"`, true},
		{`flipcolor fen "4k2r/8/8/8/8/8/8/4K3"`, true},
	})
	checkGame(t, "1. e4 *", []matchCase{
		{`terminal fen == "rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b KQkq e3 0 1"`, true},
	})
}

func TestTextArguments(t *testing.T) {
	// A text after a filter with a search text is an argument of its own in a list.
	checkGame(t, taggedGame, []matchCase{
		{`initial str(player white " plays") == "Kasparov, Garry plays"`, true},
		{`initial str(player white "Kasparov") == "<true>"`, false},
		{`initial str({player white "Kasparov"}) == "<true>"`, true},
		{`initial str(event ", " site) == "Wijk aan Zee, Wijk aan Zee NED"`, true},
	})
}
