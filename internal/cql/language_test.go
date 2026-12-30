package cql

import (
	"strings"
	"testing"

	"github.com/lgbarn/pgn-extract-go/internal/engine"
)

// The groups come from https://gadycosteff.com/cql/precedence.html. The position has a
// different result for each other way to group the filters.
func TestPrecedence(t *testing.T) {
	checkPosition(t, "4k3/8/8/8/7P/8/8/R3K3 w - - 0 1", []matchCase{
		{"2+3*4 == 14", true},
		{"10-4-3 == 3", true},
		{"20/5/2 == 2", true},
		{"7%4*2 == 6", true},
		{"-2+5 == 3", true},
		{"2+3*4<4/2+1", false},
		{"sqrt 4 + 5 == 3", true}, // sqrt (4+5)
		{"abs 2 - 5 == 3", true},  // abs (2-5)
		{"3 > 1 < 2", true},       // 3 > (1 < 2)
		{"3 > 2 > 1", true},
		{"1 == 2 or 1 == 1", true},
		{"not R == 5", true}, // not (R == 5)
		{"false and false or true", true},
		{"true or false and false", true},
		{"not false and false", false},
		{"not true or true", true},
		{"up R|P == [a2-8,h4]", true}, // {up R}|P
		{"#R|P == 2", true},           // #(R|P)
		{"#~P|K == 63", true},         // #((~P)|K)
		{"R|K&e1 == [a1,e1]", true},   // R|(K&e1)
		{"K<-R|P == [e1,h4]", true},   // (K<-R)|P
		{"power R|P == 6", true},      // power (R|P)
		{"rank .&K == 1", true},       // rank (.&K)
		{"x=2+3 x == 5", true},        // x=(2+3)
		{"square x in A rank x>3", true},
		{"flipcolor K == [e1,e8]", false}, // flipcolor (K == [e1,e8])
		{"{flipcolor K} == [e1,e8]", true},
	})
	checkGame(t, checksGame, []matchCase{
		{"find all check>1", true},         // (find all check)>1
		{"find all Q&b3>0", true},          // find all ((Q&b3)>0)
		{"initial find mate or btm", true}, // find (mate or btm)
		{"position 0:Q == Q&b2", true},     // (position 0:Q) == (Q&b2)
	})
}

func TestNotAppliesToOneFilter(t *testing.T) {
	checkPosition(t, "4k3/8/8/8/7P/8/8/R3K3 w - - 0 1", []matchCase{
		{"not check mate", false}, // (not check) and mate
		{"not not wtm", true},
		{"not Ra3 or Bb5", true},
	})
}

func TestCommentsInQueries(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"// mate\nwtm", true},
		{"wtm // mate", true},
		{"wtm // mate\nbtm", false},
		{"/* mate */ wtm", true},
		{"wtm /* mate\n btm */ K", true},
		{"wtm /* mate */ btm", false},
		{"//// mate\nwtm", true},
		{"wtm//mate", true},
		{"cql() // mate\nwtm", true},
	})
}

func TestSpaceInQueries(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"  wtm  ", true},
		{"wtm\n\n\tKe1\r\n", true},
		{"wtm\r\nbtm", false},
		{"(and\n\twtm\n\tcheck)", false},
		{"#P==8", true},
		{"# P == 8", true},
		{"K&e1", true},
		{"{wtm}{Ke1}", true},
	})
}

func TestNestingLimit(t *testing.T) {
	// Each "(not" adds one level and the inner filter adds one more.
	nested := func(depth int) string {
		return strings.Repeat("(not ", depth-1) + "mate" + strings.Repeat(")", depth-1)
	}
	mustParse(t, nested(1000))
	checkErrors(t, map[string]string{nested(1001): "the nesting of the filters exceeds 1000 levels"})
}

func TestNestingLimitOfGroups(t *testing.T) {
	for _, tt := range []struct{ start, inner string }{{"path ", "--"}, {"line --> ", "check --> mate"}} {
		t.Run(tt.start, func(t *testing.T) {
			// The word before the groups adds one level, each group one more, and the filter in it too.
			nested := func(depth int) string {
				return tt.start + strings.Repeat("(", depth-2) + tt.inner + strings.Repeat(")", depth-2)
			}
			mustParse(t, nested(1000))
			checkErrors(t, map[string]string{nested(1001): "the nesting of the filters exceeds 1000 levels"})
		})
	}
}

// The table of the characters is at https://gadycosteff.com/cql/unicode.html.
func TestSigns(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"\u2654 == Ke1", true},
		{"\u2655 == Qd1", true},
		{"\u2656 == R[a1,h1]", true},
		{"\u2657 == B[c1,f1]", true},
		{"\u2658 == N[b1,g1]", true},
		{"\u2659 == Pa-h2", true},
		{"\u265a == ke8", true},
		{"\u265b == qd8", true},
		{"\u265c == r[a8,h8]", true},
		{"\u265d == b[c8,f8]", true},
		{"\u265e == n[b8,g8]", true},
		{"\u265f == pa-h7", true},
		{"\u25b3 == a-h1-2", true},
		{"\u25b2 == a-h7-8", true},
		{"\u25ed == [a-h1-2,a-h7-8]", true},
		{"\u25a1 == a-h3-6", true},
		{"\u25a6 == a-h1-8", true},
		{"\u2656a1 == a1", true},
		{"\u2656\u2657 == [a1,c1,f1,h1]", true}, // brackets are not necessary
		{"\u2656\u2657[a-c1] == [a1,c1]", true},
		{"{\u2735 a1} == [a1,a8,h1,h8]", true}, // flip
		{"{\u2b13 K} == [e1,e8]", true},        // flipcolor
		{"\u2656\u2192\u2658 == [a1,h1]", true},
		{"\u2658\u2190\u2656 == [b1,g1]", true},
		{"\u2219 == position 0", true}, // currentposition
		{"\u2659 \u2264 8", true},
		{"\u2659 \u2264 7", false},
		{"\u2659 \u2265 8", true},
		{"\u2659 \u2265 9", false},
		{"\u2659 \u2260 8", false},
		{"\u2659 \u2260 9", true},
		{"K \u222a Q == d-e1", true},
		{"K \u2229 Q == []", true},
		{"x\u220aP file x == 8", true},
		{"x\u2208P file x == 8", true},
		{"\u2200x\u220aP rank x == 2", true},
		{"\u2200x\u220aA rank x == 2", false},
	})
	checkGame(t, "1. e4 d5 2. exd5 *", []matchCase{
		{"position 0 \u227a position 1", true}, // [<]
		{"position 1 \u227a position 1", false},
		{"position 1 \u227b position 0", true}, // [>]
		{"position 1 \u227b position 1", false},
		{"position 1 \u227c position 1", true}, // [<=]
		{"position 1 \u227c position 0", false},
		{"position 1 \u227d position 1", true}, // [>=]
		{"position 0 \u227d position 1", false},
		{"P\u2015\u2015e4", true}, // P--e4
		{"P\u2015\u2015d4", false},
		{"P\u00d7d5", true}, // P[x]d5
		{"P\u00d7e4", false},
		{"initial \u22a2 \u2015\u2015 \u2015\u2015 \u2015\u2015 terminal", true}, // path -- -- --
		{"initial 2 == \u22a2 \u25ce Pe2 max pathcount \u2015\u2015 \u2015\u2015 terminal", true}, // focus
	})
}

func TestErrorMessages(t *testing.T) {
	checkErrors(t, map[string]string{
		"":                          "the query is empty",
		" \n\t":                     "the query is empty",
		"// mate":                   "the query is empty",
		"(":                         "expected a filter, got the end of the query",
		"(and":                      "expected a filter, got the end of the query",
		"(and mate":                 "expected a filter, got the end of the query",
		"(and )":                    `"and" requires at least one operand at position 2`,
		"(> )":                      `expected a filter, got ")" at position 4`,
		")":                         `expected a filter, got ")" at position 1`,
		"mate)":                     `expected a filter, got ")" at position 5`,
		"{mate":                     "expected a filter, got the end of the query",
		"(K R)":                     `expected ")", got "R" at position 4`,
		"mate and":                  "expected a filter, got the end of the query",
		"and mate":                  `expected a filter, got "and" at position 1`,
		"wtm\n  foo":                `unknown filter "foo" at line 2, position 3`,
		`"abc`:                      "a closing quotation mark is missing for the text at position 1",
		"wtm /* mate":               `"*/" is missing for the comment at position 5`,
		"P == 99999999999999999999": "the number 99999999999999999999 is too large at position 6",
		"P;":                        `expected a filter, got ";" at position 2`,
		"P == \u00e9":               "expected a filter, got \"\u00e9\" at position 6",
		"K + 1":                     `"+" needs a number or a text before it, but "K" is a set of squares at position 3`,
		"mate -> K":                 `"->" needs a set of squares before it, but "mate" is a condition at position 6`,
		"3 in K":                    `"in" needs a set of squares or a text before it, but "3" is a number at position 3`,
		"K == mate":                 `expected a number or a set of squares, but "mate" is a condition at position 6`,
		"1 + K":                     `expected a number, but "K" is a set of squares at position 5`,
		"function f(p) {p}":         `"p" stands for pieces or squares, so it cannot be the name of a parameter at position 12`,
		"function f(x) {x} f(1 2)":  `the function "f" takes 1 arguments, got 2`,
		"function f(x) {f(x)} f(1)": `the function "f" calls itself`,
		"function kingOn(x) {K&x} position kingOn(e8)": `expected a number, but "kingOn(e8)" is a set of squares at position 35`,
		"function f() {mate} f() + 1":                  `"+" needs a number or a text before it, but "f()" is a condition at position 25`,
		"position (R  )":                               `expected a number, but "(R  )" is a set of squares at position 10`,
		`x=1 x="a"`:                                    `the variable "x" already holds a number at position 5`,
		"up 5 2 K":                                     "the range 5 2 ends before it starts at position 4",
		"legal K":                                      `"legal" needs a move such as R--a8 at position 7`,
		`"a" ~~ "("`:                                   `the regular expression "(" is not valid`,
		`settag("White" "x")`:                          `"settag" cannot change the tag "White"`,
		`settag("My Tag" "x")`:                         `the name of a tag can have only letters, digits, and _, not "My Tag" at position 8`,
		`settag("Mark$" "x")`:                          `the name of a tag can have only letters, digits, and _, not "Mark$" at position 8`,
		`settag("" "x")`:                               "expected a tag in quotes",
		"x=1 persistent x=2":                           `"persistent" must come before the first use of the variable "x"`,
		"dictionary D not D[1] D[1]=2 D[2]=K":          `the dictionary "D" needs a number here, not a set of squares`,
		"dictionary D D[1]=2 D[2]=K":                   `the dictionary "D" needs a number here, not a set of squares`,
		"cql(foo) wtm":                                 `unknown parameter "foo" in the header at position 5`,
		"cql(matchcount 5 2) wtm":                      "the range 5 2 ends before it starts at position 16",
		`readfile "games.txt"`:                         `pgn-extract does not support the filter "readfile" at position 1`,
		"path -- {1001}":                               "a path cannot repeat a part more than 1000 times",
		"line 3 check --> mate":                        `expected "-->" or "<--", got "check" at position 8`,
		"line 3 4 5 --> mate":                          `expected "-->" or "<--", got "5" at position 10`,
		"line check":                                   `expected "-->" or "<--", got "check" at position 6`,
		`fen "8/8/8/8"`:                                `"8/8/8/8" does not describe the squares of a board as FEN does`,
		"between(K)":                                   `"between" takes 2 or more sets of squares, got 1`,
		"lca(K k)":                                     `"lca" takes two positions, such as lca(parent currentposition)`,
	})
}
