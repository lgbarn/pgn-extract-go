package cql

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/lgbarn/pgn-extract-go/internal/config"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
	pgn "github.com/lgbarn/pgn-extract-go/internal/parser"
	"github.com/lgbarn/pgn-extract-go/internal/testutil"
)

func TestVariables(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"x=#R x == 2", true},
		{"x=3 x+=2 x == 5", true},
		{"x=3 x-=5 x == -2", true},
		{"x=3 x*=4 x == 12", true},
		{"x=13 x/=4 x == 3", true},
		{"x=13 x%=4 x == 1", true},
		{"x=1 x/=0", false},
		{"x=R x == [a1,h1]", true},
		{"x=Ra2 x == []", true}, // a set always has a value
		{"x=?Ra2", false},
		{"x=?R x == [a1,h1]", true},
		{"y=R z=y|N z == [a-b1,g-h1]", true},
		{"$rook_1=R $rook_1 == 2", true},
		{"x=currentposition x: initial", true},
		{"x={find check}", false},
		{"piece x=K x == e1", true},
		{"piece x=N", false}, // two squares
		{"piece x=e4", false},
		{"[Aa]x=K x == e1", true},
		{"\u25edx=K x == e1", true},
	})
}

func TestVariablesKeepTheirValue(t *testing.T) {
	checkGame(t, italianGame, []matchCase{
		// The game has nine positions. The variable counts them.
		{"if initial i=0 i+=1 terminal i == 9", true},
		{"if initial i=0 i+=1 terminal i == 8", false},
		{"if initial x=Bf1 terminal x == f1", true}, // a set of squares does not move
		{"if initial piece x=Bf1 terminal x == c4", true},
		{"if initial piece x=Bf1 ply == 5 x == c4 parent: x == f1", true},
	})
	checkGame(t, enPassantGame, []matchCase{
		{"if initial piece x=Pe2 ply == 5 x == d6", true},
		{"if initial piece x=Pe2 terminal x == []", true}, // the queen took the pawn
	})
	checkGame(t, promotionGame, []matchCase{
		{"if initial piece x=Pa7 terminal x == a8", true}, // the pawn is a queen now
		{"initial id=pieceid a7 {child: pieceid a8} == id", true},
	})
}

func TestVariablesAreClearedForEachGame(t *testing.T) {
	query := mustParse(t, "if isunbound i i=0 i+=1 terminal i == 9")
	for range 3 {
		if !query.Match(parseGame(t, italianGame)).Matched {
			t.Error("the count of the positions did not start from 0")
		}
	}
}

func TestIsBound(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"x=1 isbound x", true},
		{"x=1 isunbound x", false},
		{"if isbound x x=2 else x=1 x == 1", true},
		{"x=1 unbind x isbound x", false},
		{"x=1 unbind x isunbound x", true},
	})
}

func TestIf(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"if wtm R", true},
		{"if wtm check", false},
		{"if btm check", true}, // the condition is false and there is no else
		{"if btm R else check", false},
		{"if btm check else R", true},
		{"if btm then check else R", true},
		{"{if wtm 3 else 4} == 3", true},
		{"{if btm 3 else 4} == 4", true},
		{"{if btm R else N} == [b1,g1]", true},
	})
}

func TestLoops(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"i=0 while (i < 5) i+=2 i == 6", true},
		{"i=0 while (i > 5) i+=2 i == 0", true}, // the filter always matches
		{"i=0 loop {i < 3 i+=1} i == 3", true},
		{"i=5 loop {i < 3 i+=1}", false}, // never true
		{`S="abc" T="" i=0 while (i < #S) {T=S[i]+T i+=1} T == "cba"`, true},
	})
}

func TestFunctions(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"function double(x) {2*x} double(#a-d1-8) == 64", true},
		{"function f() {mate or stalemate} f()", false},
		{"function PurePieces(z) {z&[RBNQrbnq]} PurePieces(a-h1) == [a-d1,f-h1]", true},
		{"function smaller(x y) {#x<#y} smaller(Q R)", true},
		{"function smaller(x y) {#x<#y} smaller(R Q)", false},
		// The function changes a variable, but not the value of another expression.
		{`function f(z) {z[0]="a" z} f("bfile") == "afile"`, true},
		{`function f(z) {z[0]="a" z} x="bfile" y=f(x) x == "afile"`, true},
		{`function f(z) {z[0]="a" z} x="bfile" y=f((x)) x == "bfile" y == "afile"`, true},
		{"function add(x y) {x+y} function twice(x) {add(x x)} twice(add(1 2)) == 6", true},
		// A transform changes the text of the call.
		{"function K1() {Ke1} flipcolor {K1() Qd1 wtm}", true},
		{"function kingOn(x) {K&x} kingOn(e8)", false},
		{"function kingOn(x) {K&x} {flipcolor kingOn(e1)} == [e1,e8]", true},
	})
	checkGame(t, italianGame, []matchCase{
		// A piece variable stays a piece variable inside a function.
		{"function atC4(x) {find {terminal x&c4}} initial piece y=Bf1 atC4(y)", true},
		{"function atC4(x) {find {terminal x&c4}} initial y=Bf1 atC4(y)", false},
	})
}

func TestDictionaries(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{`dictionary D D["up"]="down" D["up"] == "down"`, true},
		{`dictionary D D["up"]="down" D["left"]`, false},
		{`dictionary D["tmp"]="none" D["tmp"] == "none"`, true},
		{`local dictionary D D[3]=R D[3] == [a1,h1]`, true},
		{`local dictionary D D[R]=7 D[a1|h1] == 7`, true},
		{`local dictionary D D["a"]=1 D["b"]=2 D["a"]=3 #D == 2 D["a"] == 3`, true},
		{`local dictionary D D["a"]=1 unbind D["a"] #D == 0`, true},
		{`local dictionary D D["a"]=1 D["b"]=2 unbind D #D == 0`, true},
		{`local dictionary D D["a"]=1 D["b"]=5 S=0 key[element]D S+=D[key] S == 6`, true},
		{`local dictionary D not D["a"] D["a"]=1 D["a"] == 1`, true}, // the value comes after the first use
		{`local dictionary D not D["a"] D["a"]="b" D["a"] == "b"`, true},
		{`local dictionary D not D["a"] D["a"]=currentposition D["a"] == currentposition`, true},
		{`local dictionary D D[ a2 ]=45 D[ b1-8 ]=4 D[a2|a2] == 45`, true},
	})
	checkGame(t, italianGame, []matchCase{
		{"local dictionary D if initial D[currentposition]=5 terminal D[initialposition] == 5", true},
		// Each position has its own FEN, so none of them is there twice.
		{"local dictionary D D[fen]=ply terminal #D == 9", true},
	})
}

func TestValuesBetweenGames(t *testing.T) {
	tests := []struct {
		name, text string
		want       []bool
	}{
		{"persistent number", "persistent i+=1 terminal i == 18", []bool{false, true, false}},
		{"persistent text", `initial persistent s+="x" s == "xx"`, []bool{false, true, false}},
		{"dictionary", `initial dictionary D D[gamenumber]="x" #D == 2`, []bool{false, true, false}},
		{"local dictionary", `initial local dictionary D D[gamenumber]="x" #D == 1`, []bool{true, true, true}},
		{"normal variable", "if initial i=0 i+=1 terminal i == 9", []bool{true, true, true}},
		// The first game matches at its first position, but its other eight positions count too.
		{"number after a match", "persistent i+=1 {gamenumber == 1 or i == 18}", []bool{true, true, false}},
		{"dictionary after a match", `dictionary D D[10*gamenumber+ply]="x" {gamenumber == 1 or #D == 18}`, []bool{true, true, false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			query := mustParse(t, tt.text)
			for i, want := range tt.want {
				game := parseGame(t, italianGame)
				game.Number = i + 1
				if got := query.Match(game).Matched; got != want {
					t.Errorf("%q for game %d = %v, want %v", tt.text, i+1, got, want)
				}
			}
		})
	}
}

// The parser returns texts that are parts of the input. The comments are so long that the
// texts of each game are in another part, and all parts together have 13 million bytes.
func TestDictionaryDoesNotKeepTheInputInMemory(t *testing.T) {
	const games = 200
	comment := strings.Repeat("x", 64<<10)
	var input strings.Builder
	for i := range games {
		fmt.Fprintf(&input, "[White \"player %d\"]\n\n1. e4 {%s} *\n\n", i, comment)
	}
	query := mustParse(t, `initial dictionary D D[player white]=player white #D == 200`)
	p := pgn.NewParser(strings.NewReader(input.String()), config.NewConfig())

	before := testutil.HeapSize()
	for i := range games {
		game, err := p.ParseGame()
		if err != nil || game == nil {
			t.Fatalf("game %d = %v, %v; want a game", i+1, game, err)
		}
		if got, want := query.Match(game).Matched, i == games-1; got != want {
			t.Errorf("the query matches game %d = %v; want %v", i+1, got, want)
		}
	}
	if added := testutil.HeapSize() - before; added > 1_000_000 {
		t.Errorf("a dictionary with %d names needs %d bytes; want less than a million", games, added)
	}
	runtime.KeepAlive(&input)
	runtime.KeepAlive(query)
}

// The two queries come from https://gadycosteff.com/cql/atomic.html. The game has a main
// line of four moves and eight positions in variations.
func TestAtomicVariables(t *testing.T) {
	checkGame(t, variationGame, []matchCase{
		{"cql(variations) Count=0 initial path -- Count+=1 * \n\n Count == 12", true},
		{"cql(variations) atomic Count=0 initial path -- Count+=1 * \n\n Count == 5", true},
		{"cql(variations) atomic Count=0 initial path -- Count+=1 * \n\n Count == 12", false},
	})
}

func TestArithmetic(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"2+3*5 == 17", true},
		{"(2+3)*5 == 25", true},
		{"2+3*4 < 4/2+1", false},
		{"4/2+1 < 2+3*4", true},
		{"7/2 == 3", true},
		{"-7/2 == -3", true},
		{"7%3 == 1", true},
		{"1/0", false},
		{"1%0", false},
		{"10-3-2 == 5", true},
		{"-3 == 0-3", true},
		{"2 * -3 == -6", true},
		{"abs -5 == 5", true},
		{"sqrt 17 == 4", true},
		{"sqrt 16 == 4", true},
		{"sqrt -1", false},
		{"sqrt 4 + 8 < 9 + 5", true},
		{"max(1 7 3) == 7", true},
		{"min(4 2 3) == 2", true},
		{"max(#Ra2 5) == 5", true},
		{"max({check 3} 2) == 2", true},    // the first argument has no value
		{"max({check 3} {mate 2})", false}, // no argument has a value
		{"#A + #a == 32", true},
		{"true", true},
		{"false", false},
		{"not false", true},
	})
}
