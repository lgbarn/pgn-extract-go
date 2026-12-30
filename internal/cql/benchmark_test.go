package cql

import (
	"os"
	"testing"

	"github.com/lgbarn/pgn-extract-go/internal/config"
	pgn "github.com/lgbarn/pgn-extract-go/internal/parser"
)

// BenchmarkMatch measures queries without the time for reading the games. The first query
// looks at all positions and does nothing else.
func BenchmarkMatch(b *testing.B) {
	file, err := os.Open("../../testdata/infiles/fischer.pgn")
	if err != nil {
		b.Fatal(err)
	}
	defer file.Close() //nolint:errcheck // the benchmark only reads the file
	games, err := pgn.NewParser(file, config.NewConfig()).ParseAllGames()
	if err != nil || len(games) == 0 {
		b.Fatalf("ParseAllGames() = %d games, %v", len(games), err)
	}

	for _, text := range []string{
		"[]",
		"mate",
		"N->k N->q",
		"pin to k == 5",
		"flip shift {Kh8 Qa1 Rb1}",
		"path [x] [x] [x] (-- check)+",
		"line --> check --> . --> check+",
		"hanging == 9",
		"fork == 5",
		"matein 1 Kh8",
	} {
		query, err := Parse(text)
		if err != nil {
			b.Fatal(err)
		}
		b.Run(text, func(b *testing.B) {
			for b.Loop() {
				for _, game := range games {
					query.Match(game)
				}
			}
		})
	}
}
