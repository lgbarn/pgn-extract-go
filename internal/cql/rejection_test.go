package cql

import (
	"errors"
	"testing"

	pgnerrors "github.com/lgbarn/pgn-extract-go/internal/errors"
)

func TestParseRejectsInvalidQueries(t *testing.T) {
	queries := []string{
		"foo",
		"piece K",
		"piece K z9",
		"piece K e[-3]",
		"piece K e[1-]",
		"piece K e[1-8",
		"piece K e[1-0]",
		"piece K e[1-9]",
		"piece K e[8-1]",
		"piece K [a-h][",
		"mate)",
		"(and mate",
		"(< K 3)",
		"(> 3 K)",
		"(== mate 0)",
		"count K",
		"between Q K",
		"result 1-0",
	}
	for _, query := range queries {
		t.Run(query, func(t *testing.T) {
			if node, err := Parse(query); !errors.Is(err, pgnerrors.ErrCQLSyntax) {
				t.Errorf("Parse(%q) = %v, %v; want a CQL syntax error", query, node, err)
			}
		})
	}
}
