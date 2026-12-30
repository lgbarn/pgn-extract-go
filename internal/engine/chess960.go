// Package engine provides chess move validation and board manipulation.
package engine

import (
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
)

// IsChess960Game returns true if the Variant tag names Chess960.
func IsChess960Game(game *chess.Game) bool {
	variant := strings.ToLower(game.GetTag("Variant"))
	return strings.Contains(variant, "960") || strings.Contains(variant, "fischerandom")
}
