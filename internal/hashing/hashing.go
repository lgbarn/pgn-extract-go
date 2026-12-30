// Package hashing provides duplicate detection for chess games.
package hashing

import (
	"hash/fnv"
	"io"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
)

// DuplicateChecker defines the interface for duplicate detection implementations.
type DuplicateChecker interface {
	// CheckAndAdd checks if a game is a duplicate and adds it to the hash table.
	// Replay the game first (processing.ReplayGame or AnalyzeGame): DuplicateDetector
	// and ThreadSafeDuplicateDetector read the final position and the
	// CumulativeHashValue that the replay sets. PlyDepthChecker replays the game itself
	// and ignores the board.
	// Returns true if the game is a duplicate, and then also sets its FirstFile.
	CheckAndAdd(game *chess.Game, board *chess.Board) bool
	// DuplicateCount returns the number of duplicates detected.
	DuplicateCount() int
	// UniqueCount returns the number of unique games.
	UniqueCount() int
}

// DuplicateDetector finds games that have the same moves and the same final
// position. Games without moves are duplicates only when their tags are equal.
type DuplicateDetector struct {
	hashTable      map[uint64][]GameSignature
	useExactMatch  bool
	duplicateCount int
	maxCapacity    int // 0 = unlimited
}

// GameSignature stores identifying information about a game.
type GameSignature struct {
	Hash      uint64
	MoveCount int
	WeakHash  chess.HashCode
	Content   uint64 // hash of the position sequence, or of the tags without moves
	File      string // name of the input file
}

// NewDuplicateDetector creates a new duplicate detector.
// maxCapacity of 0 means unlimited capacity.
func NewDuplicateDetector(exactMatch bool, maxCapacity int) *DuplicateDetector {
	return &DuplicateDetector{
		hashTable:     make(map[uint64][]GameSignature),
		useExactMatch: exactMatch,
		maxCapacity:   maxCapacity,
	}
}

// CheckAndAdd checks if a game is a duplicate and adds it to the hash table.
// Replay the game first and pass its final board: the check also compares the
// CumulativeHashValue that the replay sets.
// Returns true if the game is a duplicate.
func (d *DuplicateDetector) CheckAndAdd(game *chess.Game, board *chess.Board) bool {
	if board == nil {
		return false
	}

	hash := GenerateZobristHash(board)
	weakHash := WeakHash(board)
	moveCount := countMoves(game)

	sig := GameSignature{
		Hash:      hash,
		MoveCount: moveCount,
		WeakHash:  weakHash,
		Content:   contentHash(game),
		File:      game.SourceFile,
	}
	hash ^= sig.Content // table key

	// Check for duplicates
	if existing, ok := d.hashTable[hash]; ok {
		for _, existingSig := range existing {
			if d.signaturesMatch(sig, existingSig) {
				d.duplicateCount++
				game.FirstFile = existingSig.File
				return true
			}
		}
	}

	// Add to hash table if not at capacity
	if d.maxCapacity <= 0 || len(d.hashTable) < d.maxCapacity {
		d.hashTable[hash] = append(d.hashTable[hash], sig)
	}
	return false
}

// signaturesMatch checks if two game signatures match.
func (d *DuplicateDetector) signaturesMatch(a, b GameSignature) bool {
	if a.Hash != b.Hash || a.WeakHash != b.WeakHash || a.Content != b.Content {
		return false
	}
	return !d.useExactMatch || a.MoveCount == b.MoveCount
}

// DuplicateCount returns the number of duplicates detected.
func (d *DuplicateDetector) DuplicateCount() int {
	return d.duplicateCount
}

// UniqueCount returns the number of unique games.
func (d *DuplicateDetector) UniqueCount() int {
	count := 0
	for _, sigs := range d.hashTable {
		count += len(sigs)
	}
	return count
}

// Reset clears the hash table.
func (d *DuplicateDetector) Reset() {
	d.hashTable = make(map[uint64][]GameSignature)
	d.duplicateCount = 0
}

// IsFull returns true if the detector has reached its capacity limit.
// Always returns false for unlimited capacity (maxCapacity = 0).
func (d *DuplicateDetector) IsFull() bool {
	return d.maxCapacity > 0 && len(d.hashTable) >= d.maxCapacity
}

// countMoves counts the number of half-moves in a game.
func countMoves(game *chess.Game) int {
	count := 0
	for move := game.Moves; move != nil; move = move.Next {
		count++
	}
	return count
}

// contentHash returns the hash of the position sequence that a replay of the game
// stored in CumulativeHashValue. Without moves it returns a hash of the tags.
func contentHash(game *chess.Game) uint64 {
	if game.Moves != nil {
		return uint64(game.CumulativeHashValue)
	}

	h := fnv.New64a()
	for _, name := range slices.Sorted(maps.Keys(game.Tags)) {
		io.WriteString(h, name+"\x00"+game.Tags[name]+"\x00") //nolint:errcheck,gosec // hash writes do not fail
	}
	return h.Sum64()
}

// HashType specifies what to hash for duplicate detection.
type HashType int

const (
	// HashFinalPosition hashes only the final position
	HashFinalPosition HashType = iota
	// HashAllPositions hashes all positions throughout the game
	HashAllPositions
	// HashMoveSequence hashes the actual move sequence
	HashMoveSequence
)

// GameHasher provides different hashing strategies for games.
type GameHasher struct {
	hashType HashType
}

// NewGameHasher creates a new game hasher with the specified strategy.
func NewGameHasher(ht HashType) *GameHasher {
	return &GameHasher{hashType: ht}
}

// HashGame generates a hash for the game based on the hash type.
func (gh *GameHasher) HashGame(game *chess.Game, board *chess.Board) uint64 {
	switch gh.hashType {
	case HashAllPositions:
		// This would require replaying the game
		// For now, fall back to final position
		return GenerateZobristHash(board)
	case HashMoveSequence:
		return gh.hashMoveSequence(game)
	default:
		return GenerateZobristHash(board)
	}
}

// hashMoveSequence creates a hash from the move texts.
func (gh *GameHasher) hashMoveSequence(game *chess.Game) uint64 {
	var hash uint64
	const multiplier = 31

	for move := game.Moves; move != nil; move = move.Next {
		for _, c := range move.Text {
			hash = hash*multiplier + uint64(c)
		}
	}

	return hash
}

// PlyDepthChecker is a DuplicateChecker that compares games by their position at
// one ply. A game that ends before that ply is compared by its final position.
type PlyDepthChecker struct {
	depth          int
	seen           map[uint64]string // The file with the first game for each position hash
	duplicateCount int
	maxCapacity    int // 0 = unlimited
}

// NewPlyDepthChecker creates a checker for the position after depth plies. A depth of 0
// means the final position. maxCapacity of 0 means unlimited capacity.
func NewPlyDepthChecker(depth, maxCapacity int) *PlyDepthChecker {
	if depth == 0 {
		depth = math.MaxInt
	}
	return &PlyDepthChecker{depth: depth, seen: make(map[uint64]string), maxCapacity: maxCapacity}
}

// CheckAndAdd replays the game to the configured ply and checks that position.
func (c *PlyDepthChecker) CheckAndAdd(game *chess.Game, _ *chess.Board) bool {
	board := engine.NewBoardForGame(game)
	move := game.Moves
	for ply := 0; ply < c.depth && move != nil && engine.ApplyMove(board, move); ply++ {
		move = move.Next
	}

	hash := GenerateZobristHash(board)
	if file, duplicate := c.seen[hash]; duplicate {
		c.duplicateCount++
		game.FirstFile = file
		return true
	}
	if c.maxCapacity <= 0 || len(c.seen) < c.maxCapacity {
		c.seen[hash] = game.SourceFile
	}
	return false
}

// DuplicateCount returns the number of duplicates detected.
func (c *PlyDepthChecker) DuplicateCount() int {
	return c.duplicateCount
}

// UniqueCount returns the number of positions stored.
func (c *PlyDepthChecker) UniqueCount() int {
	return len(c.seen)
}

// SetupDuplicateDetector tracks seen starting positions for same-setup deletion.
type SetupDuplicateDetector struct {
	seenSetups     map[setup]bool
	duplicateCount int
}

// setup identifies a starting position: by its hash, or by the text of an invalid FEN.
type setup struct {
	positionHash uint64
	invalidFEN   string
}

func setupOf(game *chess.Game) setup {
	if fen := game.FEN(); fen != "" {
		if _, err := engine.NewBoardFromFEN(fen); err != nil {
			// The text can be a part of a larger text, which would stay in memory with it
			return setup{invalidFEN: strings.Clone(fen)}
		}
	}
	return setup{positionHash: GenerateZobristHash(engine.NewBoardForGame(game))}
}

// NewSetupDuplicateDetector creates a new setup duplicate detector.
func NewSetupDuplicateDetector() *SetupDuplicateDetector {
	return &SetupDuplicateDetector{
		seenSetups: make(map[setup]bool),
	}
}

// CheckAndAdd checks if a game's starting position is a duplicate and tracks it.
// Returns true if this starting position was already seen.
func (d *SetupDuplicateDetector) CheckAndAdd(game *chess.Game) bool {
	start := setupOf(game)

	// Check if we've seen this setup before
	if d.seenSetups[start] {
		d.duplicateCount++
		return true
	}

	// Mark as seen
	d.seenSetups[start] = true
	return false
}

// DuplicateCount returns the number of same-setup duplicates detected.
func (d *SetupDuplicateDetector) DuplicateCount() int {
	return d.duplicateCount
}

// Reset clears the setup tracker.
func (d *SetupDuplicateDetector) Reset() {
	d.seenSetups = make(map[setup]bool)
	d.duplicateCount = 0
}
