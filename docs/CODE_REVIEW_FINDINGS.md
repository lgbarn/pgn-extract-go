# Code Review Findings — pgn-extract-go

**Date**: 2026-03-28
**Profile**: personal (OWASP + best practices)
**Scope**: Full codebase (56 Go source files, ~28K lines)
**Scanners**: golangci-lint (0 issues), gosec (89 integer overflow warnings)
**Verdict**: Needs changes — 3 critical, 9 high, 14 medium, 7 low

---

## Status on 2026-12-23

The findings below are the original text from 2026-03-28. Line numbers can be out of date.

| Finding | Status | Note |
|---------|--------|------|
| C1, C2, C3, H1, H2, H4, M11 | Fixed earlier | |
| H3, M8 | Fixed | `OutputGameTo` takes a writer and returns the first write error. The CLI logs the error. |
| H5 | Fixed | `-U` outputs duplicates only. |
| H6 | Fixed | An invalid `--plyrange` or `--moverange` stops the program with exit code 1. |
| H7 | No change | No code can reach the removed moves after truncation. |
| H8 | Fixed | The prefix was also wrong: it kept the move that the variation replaces. |
| H9 | Not a bug | The PGN standard does not permit a newline in a string. The C version also reports a missing quote. |
| M1 | Fixed | A maximum of 0 means no upper limit. |
| M2 | No change | The negative value converts back, and the writer then uses 80 columns. |
| M3 | Open | Unused code. |
| M4 | Open | If `-l` and `-L` are both set, `-L` applies. |
| M5 | Fixed | The log names the file and the game that has an invalid FEN tag. |
| M6 | Fixed | A comparison with a non-numeric operand does not match. |
| M7 | Open | Performance only. |
| M9 | Fixed | An invalid line in a `-t` file stops the program and shows the line number. |
| M10 | Fixed | `flipcolor` also mirrors the ranks, as `docs/CQL.md` states. |
| M12 | Fixed | `-v` matches from the first move. `--vanywhere` matches at any point. |
| M13 | No change | Only affects positions that are already corrupt. |
| M14 | No change | Only affects a FEN without a king. |
| L1 | Fixed | |
| L2 to L7 | Open | Code quality or documentation only. |

---

## Critical (3) — Must fix before any release

### C1. Truncated Zobrist table — castling/EP/side-to-move hash to zero

- **File**: `internal/hashing/zobrist.go:9`
- **Category**: [BUG]
- **Impact**: 5-fold repetition detection and duplicate game detection are fundamentally broken

The `Random64[781]` array literal provides only 344 values (lines 10-95). Go zero-initializes the remaining 437 entries. Since `castlingOffset=768`, `enPassantOffset=772`, `whiteToMoveOffset=780`, all of these indices are `0`. XOR with `0` is a no-op, so castling rights, en passant, and side-to-move produce no hash contribution. Two positions differing only in these factors hash identically.

**Fix**: Populate the full 781-entry Polyglot table from the specification.

---

### C2. `parseEnPassant` — unvalidated EP square triggers out-of-bounds panic

- **File**: `internal/engine/fen.go:193-200`
- **Category**: [BUG]
- **Impact**: Any malformed FEN with an invalid ep square (e.g., `z9`) crashes the program

```go
board.EPCol = chess.Col(parts[3][0])   // no range check
board.EPRank = chess.Rank(parts[3][1]) // no range check
```

A FEN with ep square `z9` sets `EPCol='z'`. In `hashEnPassant`, `int('z') - int('a') = 25`, indexing `Random64[772+25] = Random64[797]` — out of bounds of the 781-element array.

**Fix**:
```go
func parseEnPassant(board *chess.Board, parts []string) {
    board.EnPassant = false
    if len(parts) < 4 || parts[3] == "-" || len(parts[3]) != 2 {
        return
    }
    col := chess.Col(parts[3][0])
    rank := chess.Rank(parts[3][1])
    if col < 'a' || col > 'h' || (rank != '3' && rank != '6') {
        return
    }
    board.EnPassant = true
    board.EPCol = col
    board.EPRank = rank
}
```

---

### C3. CQL lexer panic on unclosed `[`

- **File**: `internal/cql/lexer.go:247`
- **Category**: [BUG]
- **Impact**: Any CQL expression with an unclosed bracket crashes the program

```go
inner := content[1 : len(content)-1] // panics when len(content) == 1
```

When input ends before a closing `]`, `content` is `"["` (length 1). `content[1:0]` triggers `slice bounds out of range`.

**Fix**:
```go
if len(content) < 2 {
    return Token{Type: ILLEGAL, Literal: content}
}
inner := content[1 : len(content)-1]
```

---

## High (9) — Should fix soon

### H1. `board.Zobrist` never updated by `ApplyMove`

- **File**: `internal/engine/rules.go:61`
- **Category**: [BUG]
- **Impact**: 5-fold repetition check uses the same hash for every position

`ApplyMove` modifies the board but never recomputes `board.Zobrist`. The repetition detector tracks `positionCounts[board.Zobrist]`, which stays at the initial value for every position. Every game with 5+ moves is incorrectly flagged.

**Fix**: Call `hashing.GenerateZobristHash(board)` after each `ApplyMove` in `AnalyzeDrawRules`:
```go
if !ApplyMove(board, move) {
    break
}
board.Zobrist = hashing.GenerateZobristHash(board)
```

---

### H2. `AnalyzeDrawRules` ignores game's FEN tag

- **File**: `internal/engine/rules.go:29`
- **Category**: [BUG]
- **Impact**: Draw analysis for games with custom starting positions is computed against the wrong position

Always starts from `InitialFEN` regardless of the game's `FEN` tag.

**Fix**:
```go
func AnalyzeDrawRules(game *chess.Game) DrawRuleResult {
    result := DrawRuleResult{}

    board := NewBoardForGame(game) // respects FEN tag

    if game.FEN() != "" {
        result.HasMaterialOdds = !isStandardMaterial(board)
    }
    // ... rest unchanged
}
```

---

### H3. Data race in `PGNWriter.WriteGame`

- **File**: `internal/output/writer.go:41-46`
- **Category**: [BUG]
- **Impact**: Concurrent worker pool usage creates unsynchronized writes to `cfg.OutputFile`

```go
func (pw *PGNWriter) WriteGame(game *chess.Game) error {
    originalOutput := pw.cfg.OutputFile
    pw.cfg.OutputFile = pw.w          // write to shared struct
    OutputGame(game, pw.cfg)
    pw.cfg.OutputFile = originalOutput // write to shared struct
    return nil
}
```

**Fix**: Refactor `OutputGame` to accept an explicit `io.Writer` parameter instead of reading from `cfg`:
```go
func OutputGameTo(game *chess.Game, cfg *config.Config, w io.Writer) {
    outputTags(game, cfg, w)
    fmt.Fprintln(w)
    outputMoves(game, cfg, w)
}

func (pw *PGNWriter) WriteGame(game *chess.Game) error {
    OutputGameTo(game, pw.cfg, pw.w)
    return nil
}
```

---

### H4. `cfg.OutputFile = nil` with `-n -o` flags

- **File**: `cmd/pgn-extract/main.go:62-65`
- **Category**: [BUG]
- **Impact**: Panic when a negated-match game is output via `OutputGame` with nil writer

```go
if *negateMatch && *outputFile != "" {
    cfg.NonMatchingFile = cfg.OutputFile
    cfg.OutputFile = nil // OutputGame will panic writing to nil
}
```

**Fix**:
```go
if *negateMatch && *outputFile != "" {
    cfg.NonMatchingFile = cfg.OutputFile
    cfg.OutputFile = os.Stdout // negated matches go to stdout
}
```

---

### H5. `shouldOutputUnique` boolean logic inverted for `-U` flag

- **File**: `cmd/pgn-extract/processor.go:408-409`
- **Category**: [BUG]
- **Impact**: `-U` (output duplicates only) never suppresses unique games

```go
func shouldOutputUnique(cfg *config.Config) bool {
    return !cfg.Duplicate.Suppress || !cfg.Duplicate.SuppressOriginals
    // !false || !false == true always — unique games always output
}
```

**Fix**:
```go
func shouldOutputUnique(cfg *config.Config) bool {
    return !cfg.Duplicate.SuppressOriginals
}
```

---

### H6. `parseRange` silently returns zeros on bad input

- **File**: `cmd/pgn-extract/filters.go:54-62`
- **Category**: [BUG]
- **Impact**: Malformed `--plyrange=abc` silently disables the filter with no diagnostic

`strconv.Atoi` on invalid input returns 0, which means "no bound".

**Fix**: Make `parseRange` return an error, or validate at startup:
```go
if *plyRange != "" {
    parsedPlyRange = parseRange(*plyRange)
    if parsedPlyRange[0] <= 0 && parsedPlyRange[1] <= 0 {
        fmt.Fprintf(os.Stderr, "Error: invalid plyrange '%s'\n", *plyRange)
        os.Exit(1)
    }
}
```

---

### H7. `truncateMoveList` leaves stale `Prev` back-pointer

- **File**: `cmd/pgn-extract/filters.go:549-552`
- **Category**: [BUG]
- **Impact**: Backward traversal from the truncation point follows dangling pointers

After `current.Next = nil`, the orphaned node still has `Prev` pointing back into the retained list.

**Fix**:
```go
if current.Next != nil {
    current.Next.Prev = nil // sever the back-link
}
current.Next = nil
```

---

### H8. Slice aliasing in `extractVariations`

- **File**: `internal/processing/analyzer.go:329-333`
- **Category**: [BUG]
- **Impact**: Prefix list corrupted across recursive calls when slices share backing array

Two `append` calls share the same backing array:
```go
extractVariations(variation.Moves, original, games, append(prefix, copyMoveWithoutVariations(m)))
prefix = append(prefix, m)
```

**Fix**: Create a fresh slice for the recursive call:
```go
prefixForRecurse := make([]*chess.Move, len(prefix)+1)
copy(prefixForRecurse, prefix)
prefixForRecurse[len(prefix)] = copyMoveWithoutVariations(m)
extractVariations(variation.Moves, original, games, prefixForRecurse)
```

---

### H9. `gatherString` doesn't span lines

- **File**: `internal/parser/lexer.go:362-391`
- **Category**: [BUG]
- **Impact**: Multi-line PGN tag values silently truncated; next line misinterpreted

Unlike `gatherComment`, `gatherString` loops only within `l.line` and never calls `readLine()`. PGN spec allows strings to span lines.

**Fix**: Add a `readLine()` call when the current line is exhausted without finding a closing `"`, matching the pattern used by `gatherComment` (lines 420-423).

---

## Medium (14) — Should address

### M1. `FilterConfig.Validate()` defined but never called

- **File**: `internal/config/filter.go:50-56`
- **Category**: [ERR]
- **Impact**: `--minmoves=50 --maxmoves=10` silently matches no games with no diagnostic

**Fix**: Call `cfg.Filter.Validate()` in `applyMoveBoundsFlags`.

---

### M2. `uint(*lineLength)` wraps on negative input

- **File**: `cmd/pgn-extract/flags.go:210`
- **Category**: [BUG]
- **Impact**: `-w -1` wraps to a very large uint, producing erratic output

**Fix**: Validate `*lineLength >= 1` before conversion.

---

### M3. `GlobalConfig`/`init()` is dead code

- **File**: `internal/config/config.go:150-179`
- **Category**: [QUAL]
- **Impact**: Unused global state initialized on every package import

**Fix**: Remove `GlobalConfig`, `Init()`, and the `init()` function.

---

### M4. `-l` and `-L` flags not mutually exclusive

- **File**: `cmd/pgn-extract/main.go:136-153`
- **Category**: [QUAL]
- **Impact**: First file opened is leaked when both flags are set

**Fix**: Add mutual exclusion check at startup.

---

### M5. `NewBoardForGame` silently swallows FEN parse errors

- **File**: `internal/engine/fen.go:322-329`
- **Category**: [ERR]
- **Impact**: Malformed FEN tag silently falls back to initial position; move replay produces wrong results

**Fix**: Return an error or at minimum log the parse failure.

---

### M6. `evalComparison` treats non-numeric CQL nodes as 0

- **File**: `internal/cql/evaluator.go:124-142`
- **Category**: [BUG]
- **Impact**: `(< K 3)` silently evaluates as `(< 0 3)` → true, causing false positive matches

**Fix**: Change `evalNumeric` to return `(int, bool)` and have `evalComparison` return false when either operand fails.

---

### M7. `MaterialMatcher` allocates 2 maps per board position

- **File**: `internal/matching/material.go:97-100`
- **Category**: [PERF]
- **Impact**: 2N heap allocations per game with N moves; hot path in filtering pipeline

**Fix**: Use fixed-size arrays indexed by piece type instead of maps.

---

### M8. `WriteGame` always returns nil, ignoring I/O errors

- **File**: `internal/output/writer.go:41-47`
- **Category**: [QUAL]
- **Impact**: Disk full or broken pipe errors silently swallowed

**Fix**: Refactor `OutputGame` to return errors via an error-capturing writer.

---

### M9. `LoadFromFile` silently swallows parse errors

- **Files**: `internal/matching/filter.go:58`, `internal/matching/variation.go:44`
- **Category**: [ERR]
- **Impact**: Typo in filter file silently ignored; filter doesn't apply, tool appears to work normally

**Fix**: Log a warning with the line number and error.

---

### M10. `evalShift` zero-offset incorrectly triggers color-swap

- **File**: `internal/cql/transform_eval.go:85-96`
- **Category**: [BUG]
- **Impact**: Zero-shift iteration matches color-swapped positions, producing incorrect CQL match results

**Fix**: Use a struct with explicit transform kind rather than runtime probe of `transform(0,0)`.

---

### M11. Unbounded RAV recursion depth

- **File**: `internal/parser/parser.go:268`
- **Category**: [QUAL]
- **Impact**: Crafted PGN with deeply nested variations exhausts the Go stack

**Fix**: Add `maxRAVDepth` guard (e.g., 500) checked before recursive `parseVariant` call.

---

### M12. `matchAnywhere` field set but never read

- **File**: `internal/matching/variation.go:19,222`
- **Category**: [QUAL]
- **Impact**: `SetMatchAnywhere(false)` has no effect; callers requesting anchored matching get wrong behavior

**Fix**: Implement the start-anchor check, or remove the field.

---

### M13. Pawn byte arithmetic underflows on malformed input

- **File**: `internal/engine/pawn.go:22-26`
- **Category**: [BUG]
- **Impact**: Corrupted input causes silent wrong board state (pawn not removed on en passant)

**Fix**: Use signed integer arithmetic: `chess.Rank(int(toRank) - 1)`.

---

### M14. `parseCastling960` uses king column before it's set

- **File**: `internal/engine/fen.go:174-190`
- **Category**: [BUG]
- **Impact**: Malformed FEN without a king assigns all castling to kingside

**Fix**: Validate that king columns were found before parsing Chess960 castling.

---

## Low (7) — Nice to have

### L1. `JSONWriter.Flush` clears buffer even on encode error

- **File**: `internal/output/writer.go:115-118`
- **Category**: [ERR]
- **Fix**: Only clear `jw.games` after successful encode.

### L2. `applyPatternFilters` is a permanent no-op

- **File**: `cmd/pgn-extract/filters.go:177-179`
- **Category**: [QUAL]
- **Fix**: Remove or add a `// TODO` with concrete plan.

### L3. Unimplemented `AnnotationConfig` fields

- **File**: `internal/config/annotation.go:18-28`
- **Category**: [QUAL]
- **Fix**: Implement or remove `AddTotalPlyCount`, `AddMatchTag`, `AddMatchLabelTag`, `MatchCommentText`, `AddMatchComments`.

### L4. Non-standard 6-char Soundex undocumented

- **File**: `internal/matching/soundex.go:35`
- **Category**: [QUAL]
- **Fix**: Add a comment documenting the deviation from standard 4-char Soundex.

### L5. `abs`/`sign` duplicated across 3+ packages

- **Files**: `internal/cql/evaluator.go:310`, `internal/output/output.go:561`, `internal/eco/eco.go:237`
- **Category**: [QUAL]
- **Fix**: Consolidate into a shared internal package or use Go builtins.

### L6. `splitPattern` accepts arbitrary fmt verbs

- **File**: `cmd/pgn-extract/processor.go:79`
- **Category**: [SEC]
- **Fix**: Validate pattern contains exactly one `%s` and one `%d`.

### L7. `gamePositionCounter` never reset between files

- **File**: `cmd/pgn-extract/filters.go:439`
- **Category**: [BUG]
- **Fix**: Document that `--selectonly` is global across files, or reset per file.

---

## Scanner Results

### golangci-lint
0 issues — clean pass.

### gosec
89 findings, all integer overflow conversion warnings:
- `rune → byte`: 13 instances (mostly in `fen.go`, `cql/evaluator.go`, `pawn.go`) — safe for valid chess data, but M13/C2 show malformed input can trigger issues
- `int → byte`: 14 instances (`output/output.go`, `pawn.go`) — safe within chess coordinate ranges
- `uint → int`: 2 instances (`output/output.go`, `output/json.go`) — safe for expected game sizes
- `int → uint`: 2 instances (`flags.go`, `zobrist.go`) — M2 (`flags.go:210`) is exploitable via negative CLI input
- `rune → uint64`, `int → uint64`: 3 instances (`hashing/`) — safe

---

## Suggested Remediation Order

1. **C1 + H1** together (Zobrist table + ApplyMove hash update) — these are the same root cause
2. **C2** (en passant validation) — one-line fix prevents panic
3. **C3** (CQL bracket panic) — one-line fix prevents panic
4. **H2** (draw rules FEN) — correctness for all non-standard games
5. **H3** (data race in PGNWriter) — required for safe parallel processing
6. **H4** (nil OutputFile) — prevents panic with `-n -o`
7. **H5** (shouldOutputUnique logic) — correctness for `-U` flag
8. Remaining High items (H6-H9)
9. Medium items by impact
10. Low items as time permits
