package cql

import (
	"slices"
	"testing"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
)

// movesWithComments writes the main line with the comments, for example "{start} e4 e5 {a} {b}".
func movesWithComments(game *chess.Game) string {
	text := ""
	add := func(word string) {
		if text != "" {
			text += " "
		}
		text += word
	}
	for _, comment := range game.PrefixComment {
		add("{" + comment.Text + "}")
	}
	for move := game.Moves; move != nil; move = move.Next {
		add(move.Text)
		for _, comment := range move.Comments {
			add("{" + comment.Text + "}")
		}
	}
	return text
}

func TestCommentsInTheOutput(t *testing.T) {
	const start = "1. e4 e5 {solid} 2. Nf3 Nc6 *"
	tests := []struct{ name, query, want string }{
		{"text", `ply == 1 comment("best by test")`, "e4 {best by test} e5 {solid} Nf3 Nc6"},
		{"without parentheses", `ply == 1 comment "best"`, "e4 {best} e5 {solid} Nf3 Nc6"},
		{"initial position", `initial comment "start"`, "{start} e4 e5 {solid} Nf3 Nc6"},
		{"after an old comment", `ply == 2 comment "new"`, "e4 e5 {solid} {new} Nf3 Nc6"},
		{"several arguments", `ply == 3 comment("N on " N&f3 ", ply " ply)`, "e4 e5 {solid} Nf3 {N on f3, ply 3} Nc6"},
		{"condition", `ply == 3 comment("check: " check)`, "e4 e5 {solid} Nf3 {check: <false>} Nc6"},
		{"position", `ply == 3 comment(position 2)`, "e4 e5 {solid} Nf3 {move 2 (wtm)} Nc6"},
		{"piece variable", "ply == 3 piece x=Nf3 comment x", "e4 e5 {solid} Nf3 {Nf3} Nc6"},
		{"three slashes", "ply == 3 /// \"N on \" N&f3\nN&f3", "e4 e5 {solid} Nf3 {N on f3} Nc6"},
		{"four slashes", "ply == 3 //// \"N on \" N&f3\nN&f3", "e4 e5 {solid} Nf3 Nc6"},
		{"filter that does not match", `ply == 1 {{comment "no" check} or comment "yes"}`, "e4 {yes} e5 {solid} Nf3 Nc6"},
		{"position that does not match", `comment "no" ply == 3`, "e4 e5 {solid} Nf3 {no} Nc6"},
		{"inside find", `initial find {N&f3 comment "here"}`, "e4 e5 {solid} Nf3 {here} Nc6"},
		{"inside a target", `initial --(comment "first")`, "e4 {first} e5 {solid} Nf3 Nc6"},
		{"after a move", `initial move from P comment "first"`, "e4 {first} e5 {solid} Nf3 Nc6"},
		{"after a possible move", `ply == 2 legal Q--g4(comment(to))`, "e4 e5 {solid} {g4} Nf3 Nc6"},
		{"after a possible first move", `initial legal P--f4(comment(to))`, "{f4} e4 e5 {solid} Nf3 Nc6"},
		{"path", "initial path -- /// \"one\"\n-- /// \"two\"\n", "e4 {one} e5 {solid} {two} Nf3 Nc6"},
		{"path that does not match", "path -- /// \"one\"\n-- check /// \"two\"\n\n or ply == 1", "e4 e5 {solid} Nf3 Nc6"},
		{"same text twice", `initial comment "a" comment "a"`, "{a} e4 e5 {solid} Nf3 Nc6"},
		{"remove", `ply == 2 removecomment`, "e4 e5 Nf3 Nc6"},
		{"remove and add", `ply == 2 removecomment comment "new"`, "e4 e5 {new} Nf3 Nc6"},
		{"matchstring", `cql(matchstring "here") ply == 2 or ply == 4`, "e4 e5 {solid} {here} Nf3 Nc6 {here}"},
		{"silent", `cql(silent) ply == 1 comment "no"`, "e4 e5 {solid} Nf3 Nc6"},
		{"title of a path", `initial path title "T" verbose -- --`, "e4 {T: move 1 of 2} e5 {solid} {T: move 2 of 2} Nf3 Nc6"},
		{"path without a title", "initial path verbose -- --", "e4 {path: move 1 of 2} e5 {solid} {path: move 2 of 2} Nf3 Nc6"},
		{"piece path", "initial path focus P piecepath --", "{Focus path: Pe2-e4} e4 e5 {solid} Nf3 Nc6"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			game := parseGame(t, start)
			result := mustParse(t, tt.query).Match(game)
			if !result.Matched {
				t.Fatalf("%q does not match", tt.query)
			}
			result.Annotate(game)
			if got := movesWithComments(game); got != tt.want {
				t.Errorf("%q writes %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}

func TestMatchDoesNotChangeTheGame(t *testing.T) {
	game := parseGame(t, "1. e4 e5 {solid} 2. Nf3 Nc6 *")
	mustParse(t, `comment "x" removecomment settag("Mark" "1")`).Match(game)
	if got, want := movesWithComments(game), "e4 e5 {solid} Nf3 Nc6"; got != want || game.HasTag("Mark") {
		t.Errorf("Match changed the game to %q with the tags %v", got, game.Tags)
	}
}

func TestRemoveCommentAfterAnnotationSign(t *testing.T) {
	game := parseGame(t, "1. e4 $1 {strong} e5 *")
	query := mustParse(t, "removecomment ply == 1")
	query.Match(game).Annotate(game)
	if query := mustParse(t, "originalcomment"); query.Match(game).Matched {
		t.Error("the comment after the sign is still there")
	}
	if query := mustParse(t, `originalcomment "$1"`); !query.Match(game).Matched {
		t.Error("removecomment removed the sign")
	}
}

func TestRemoveCommentAroundVariation(t *testing.T) {
	game := parseGame(t, "1. e4 {one} $1 {two} (1. d4 {other} d5) {three} e5 {four} *")
	mustParse(t, "removecomment ply == 1").Match(game).Annotate(game)
	var texts []string
	for _, move := range []*chess.Move{game.Moves, game.Moves.Variations[0].Moves, game.Moves.Next} {
		for _, comment := range move.AllComments() {
			texts = append(texts, comment.Text)
		}
	}
	if want := []string{"other", "four"}; !slices.Equal(texts, want) {
		t.Errorf("the comments that remain are %q, want %q", texts, want)
	}
}

func TestSetTag(t *testing.T) {
	game := parseGame(t, "[Mark \"old\"]\n\n1. e4 e5 *")
	query := mustParse(t, `terminal settag("Mark" str("ply " ply)) tag "Mark" == "old"`)
	result := query.Match(game)
	if !result.Matched {
		t.Fatal("a filter saw the new value of the tag")
	}
	result.Annotate(game)
	if got := game.GetTag("Mark"); got != "ply 2" {
		t.Errorf("the tag is %q, want %q", got, "ply 2")
	}
}

func TestMessages(t *testing.T) {
	tests := []struct {
		name, query string
		want        []string
	}{
		{"with the place", `ply == 3 message("N: " N&f3)`, []string{"game 7, move 2 (btm): N: f3"}},
		{"quiet", `ply == 3 message quiet ("N: " N&f3)`, []string{"N: f3"}},
		{"game that does not match", `ply == 3 message quiet "x" check`, []string{"x"}},
		{"assertion", "\ninitial assert check", []string{"game 7, move 1 (wtm): the assertion in line 2 of the query is false"}},
		{"assertion that is true", "initial assert wtm", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			game := parseGame(t, "1. e4 e5 2. Nf3 Nc6 *")
			game.Number = 7
			if got := mustParse(t, tt.query).Match(game).Messages; !slices.Equal(got, tt.want) {
				t.Errorf("%q reports %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}

func TestSummary(t *testing.T) {
	query := mustParse(t, `terminal
		persistent Games+=1
		persistent Moves+=ply
		persistent Names+="x"
		persistent Squares=K
		persistent quiet Hidden+=1`)
	for range 2 {
		query.Match(parseGame(t, "1. e4 e5 2. Ke2 *"))
	}
	want := []string{"Games: 2", "Moves: 6", "Names: xx", "Squares: e2"}
	if got := query.Summary(); !slices.Equal(got, want) {
		t.Errorf("Summary() = %q, want %q", got, want)
	}
}

func TestSort(t *testing.T) {
	games := []string{
		"[White \"Tal\"]\n\n1. e4 e5 2. Nf3 *",       // 3 moves
		"[White \"Anand\"]\n\n1. e4 e5 2. Nf3 Nc6 *", // 4 moves
		"[White \"Carlsen\"]\n\n1. d4 *",             // 1 move
	}
	tests := []struct {
		name, query string
		want        []int // the places of the games in the input
	}{
		{"number", "sort ply", []int{1, 0, 2}},
		{"smallest first", "terminal sort min ply", []int{2, 0, 1}},
		{"text", "sort player white", []int{0, 2, 1}},
		{"text from the start of the alphabet", "sort min player white", []int{1, 2, 0}},
		{"set", "sort Pe4", []int{0, 1, 2}},
		{"games without a value come last", "if Pe4 sort min ply", []int{0, 1, 2}},
		{"second key", "terminal sort Pe4 sort min ply", []int{0, 1, 2}},
		{"first key decides", "terminal sort Pd4 sort ply", []int{2, 1, 0}},
		{"limit", "sort ply >= 3", []int{1, 0}},
		{"the same name makes one key", `sort "x" #Pd4 sort "x" ply`, []int{1, 0, 2}},
		{"matchcount", "cql(sort matchcount 1 100) Pe4", []int{1, 0}},
		{"inside a transform", `flipcolor sort "p" #{P & e5}`, []int{0, 1, 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			query := mustParse(t, tt.query)
			if !query.Sorts() {
				t.Fatalf("Sorts() of %q = false", tt.query)
			}
			type match struct {
				place  int
				result Result
			}
			var matches []match
			for i, text := range games {
				if result := query.Match(parseGame(t, text)); result.Matched {
					matches = append(matches, match{i, result})
				}
			}
			slices.SortStableFunc(matches, func(a, b match) int { return query.Compare(a.result, b.result) })
			got := make([]int, 0, len(matches))
			for _, m := range matches {
				got = append(got, m.place)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("%q gives the order %v, want %v", tt.query, got, tt.want)
			}
		})
	}
}

func TestSortComments(t *testing.T) {
	tests := []struct{ name, query, want string }{
		{"name of the value", `sort "length" ply`, "{length: 4} e4 e5 Nf3 Nc6"},
		{"quiet", `sort quiet "length" ply`, "e4 e5 Nf3 Nc6"},
		{"text", `sort "FEN" fen[:4]`, "{FEN: rnbq} e4 e5 Nf3 Nc6"},
		{"only the comments of the best value", `sort {comment(ply) min(ply 3)}`, "e4 e5 Nf3 {3} Nc6"},
		{"silent", `cql(silent) sort "length" ply`, "e4 e5 Nf3 Nc6"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			game := parseGame(t, "1. e4 e5 2. Nf3 Nc6 *")
			mustParse(t, tt.query).Match(game).Annotate(game)
			if got := movesWithComments(game); got != tt.want {
				t.Errorf("%q writes %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}

func TestHeader(t *testing.T) {
	checkGame(t, taggedGame, []matchCase{ // four moves
		{"cql() wtm", true},
		{"cql(input games.pgn output \"my games.pgn\" quiet) wtm", true},
		{"cql(matchcount 3) wtm", true},
		{"cql(matchcount 2) wtm", false},
		{"cql(matchcount 2 5) wtm", true},
		{"cql(matchcount 4 5) wtm", false},
		{"cql(matchcount 0) mate", true},
		{"cql(result 1-0) wtm", true},
		{"cql(result 0-1) wtm", false},
	})
}

func TestGameNumbers(t *testing.T) {
	tests := []struct {
		query  string
		number int
		want   bool
	}{
		{"cql(gamenumber 5) .", 5, true},
		{"cql(gamenumber 5) .", 6, false},
		{"cql(gamenumber 5 10) .", 4, false},
		{"cql(gamenumber 5 10) .", 5, true},
		{"cql(gamenumber 5 10) .", 10, true},
		{"cql(gamenumber 5 10) .", 11, false},
		{"gamenumber == 3", 3, true},
		{"gamenumber == 3", 4, false},
		{"gamenumber % 2 == 0", 4, true},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			game := parseGame(t, "1. e4 *")
			game.Number = tt.number
			if got := mustParse(t, tt.query).Match(game).Matched; got != tt.want {
				t.Errorf("%q for game %d = %v, want %v", tt.query, tt.number, got, tt.want)
			}
		})
	}
}

func TestQueriesThatNeedTheOrderOfTheGames(t *testing.T) {
	tests := []struct {
		query string
		want  bool
	}{
		{"check", false},
		{"x=1", false},
		{"sort ply", false},
		{"local dictionary D D[1]=2", false},
		{"dictionary D D[1]=2", true},
		{"persistent x=1", true},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			if got := mustParse(t, tt.query).InOrder(); got != tt.want {
				t.Errorf("InOrder() of %q = %v, want %v", tt.query, got, tt.want)
			}
		})
	}
}
