package cql

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lgbarn/pgn-extract-go/internal/config"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
	pgn "github.com/lgbarn/pgn-extract-go/internal/parser"
)

// TestPositionsFollowTheGame compares all positions of the games in the test data with
// those of the engine package.
func TestPositionsFollowTheGame(t *testing.T) {
	names, err := filepath.Glob("../../testdata/infiles/*.pgn")
	if err != nil || len(names) == 0 {
		t.Fatalf("no test data: %v", err)
	}
	for _, name := range names {
		t.Run(filepath.Base(name), func(t *testing.T) { comparePositions(t, name) })
	}
}

func comparePositions(t *testing.T, name string) {
	t.Helper()
	file, err := os.Open(name) //nolint:gosec // G304: the test data has a fixed place
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close() //nolint:errcheck // the test only reads the file
	parser := pgn.NewParser(file, config.NewConfig())
	var tree gameTree
	for number := 1; ; number++ {
		game, err := parser.ParseGame()
		if game == nil {
			if err != nil {
				t.Fatal(err)
			}
			return
		}
		tree.load(game, false)
		tree.loadAll(false)
		board := engine.NewBoardForGame(game)
		for i, m := 0, game.Moves; ; i, m = i+1, m.Next {
			if want, got := engine.BoardToFEN(board), engine.BoardToFEN(tree.positions[i].chessBoard()); got != want {
				t.Errorf("game %d, position %d is %s, want %s", number, i, got, want)
			}
			if m == nil || !engine.ApplyMove(board, m) {
				if last := len(tree.positions) - 1; last != i {
					t.Errorf("game %d has %d positions, want %d", number, last+1, i+1)
				}
				break
			}
		}
	}
}
