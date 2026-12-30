package cql

import (
	"errors"
	"strings"
	"testing"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
	perrors "github.com/lgbarn/pgn-extract-go/internal/errors"
)

// mustParse parses a query that must be valid.
func mustParse(t *testing.T, text string) *Query {
	t.Helper()
	query, err := Parse(text)
	if err != nil {
		t.Fatalf("Parse(%q): %v", text, err)
	}
	return query
}

// matchesBoard reports whether the query matches a game that has only the position on
// the board.
func matchesBoard(query *Query, board *chess.Board) bool {
	game := chess.NewGame()
	game.SetTag("FEN", engine.BoardToFEN(board))
	return query.Match(game).Matched
}

// matchCase is a query with the answer for one position or one game.
type matchCase struct {
	query string
	want  bool
}

// checkPosition evaluates each query at the position of a FEN text.
func checkPosition(t *testing.T, fen string, cases []matchCase) {
	t.Helper()
	board := engine.MustBoardFromFEN(fen)
	for _, tt := range cases {
		t.Run(tt.query, func(t *testing.T) {
			if got := matchesBoard(mustParse(t, tt.query), board); got != tt.want {
				t.Errorf("%q at %s = %v, want %v", tt.query, fen, got, tt.want)
			}
		})
	}
}

// checkGame evaluates each query for a game in PGN format.
func checkGame(t *testing.T, pgnText string, cases []matchCase) {
	t.Helper()
	for _, tt := range cases {
		t.Run(tt.query, func(t *testing.T) {
			if got := mustParse(t, tt.query).Match(parseGame(t, pgnText)).Matched; got != tt.want {
				t.Errorf("%q for the game %s = %v, want %v", tt.query, pgnText, got, tt.want)
			}
		})
	}
}

// checkErrors parses queries that are not valid. Each error must contain the given text.
func checkErrors(t *testing.T, messages map[string]string) {
	t.Helper()
	for text, want := range messages {
		t.Run(text, func(t *testing.T) {
			query, err := Parse(text)
			if !errors.Is(err, perrors.ErrCQLSyntax) {
				t.Fatalf("Parse(%q) = %v, %v; want a CQL syntax error", text, query, err)
			}
			if got := err.Error(); !strings.Contains(got, want) {
				t.Errorf("Parse(%q) = %q, want an error with %q", text, got, want)
			}
		})
	}
}
