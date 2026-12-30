# pgn-extract-go

A Go implementation of the classic [pgn-extract](https://www.cs.kent.ac.uk/people/staff/djb/pgn-extract/) tool for searching, manipulating, and formatting chess games in PGN format.

## Overview

pgn-extract-go is a complete rewrite of David J. Barnes' pgn-extract tool from C to Go. It provides comprehensive functionality for working with chess games stored in Portable Game Notation (PGN) format, including:

- **Filtering** games by player, opening, position, result, or custom criteria
- **Searching** with Chess Query Language (CQL) for complex positional patterns
- **Converting** move notation between formats (SAN, UCI, Long Algebraic, etc.)
- **Cleaning** databases by removing duplicates, stripping content, or fixing tags
- **Classifying** openings using ECO codes
- **Validating** game integrity and move legality

## Features

### Filtering & Matching

- Filter by player name (with optional Soundex fuzzy matching)
- Filter by ECO code prefix
- Filter by game result
- Filter by FEN position
- Material balance matching (exact, minimum, or with ranges)
- Move sequence/variation matching
- Game feature detection (checkmate, stalemate, fifty-move rule, repetition, underpromotion)
- Rating-based filters (higher/lower rated winner)
- Ply and move count bounds

### Chess Query Language (CQL)

The language of [CQL 6.2](https://gadycosteff.com/cql/), with some filters of its own:

- Pieces, attacks, pins, and lines (`Kg1`, `R -> k`, `pin`)
- Moves of the game, and moves that a player could have played (`N--e5`, `legal --(mate)`)
- Series of moves and positions (`path`, `line`, `find`)
- Mirror images and shifted patterns (`flipcolor`, `flip`, `shift`)
- Tactics (`fork`, `hanging`, `sacrifice >= 5`, `matein 2`)
- Pawn structure, repetitions, clock times, and evaluations (`outposts`, `repetition >= 3`, `clock < 10`)
- Tags, variables, functions, comments in the output, and sorted output

See [docs/CQL.md](docs/CQL.md) for the complete guide.

### Output Formats

- **PGN** - Standard Portable Game Notation
- **JSON** - Structured JSON format
- **EPD** - Extended Position Description
- **FEN** - Forsyth-Edwards Notation sequence
- **Chessmaster** - Moves in columns, for the program Chessmaster

### Move Notation Formats

- SAN - Standard Algebraic Notation (default)
- LALG - Long Algebraic (e2e4)
- HALG - Hyphenated Long Algebraic (e2-e4)
- ELALG - Enhanced Long Algebraic (Ng1f3)
- XLALG, XOLALG, XLALGC, XOLALGC - Long Algebraic with captures (Ng1-f3, Nf6xd5, Bb4xNc3)
- Other piece letters for SAN and long algebraic, such as Sf3 for Nf3
- UCI - Universal Chess Interface format

### Duplicate Detection

- Move sequence hashing
- Zobrist position hashing
- Configurable output for duplicates vs. unique games
- Check file support for cross-database deduplication

### Game Validation & Fixing

- Strict mode for PGN compliance
- Move legality validation
- Keep the legal part of a game with an illegal move
- Automatic fixing of common issues (missing tags, invalid results, date formats)

## Installation

```bash
go install github.com/lgbarn/pgn-extract-go/cmd/pgn-extract@latest
```

Or build from source:

```bash
git clone git@github.com:lgbarn/pgn-extract-go.git
cd pgn-extract-go
just build        # Requires 'just' command runner
# Or: go build -o pgn-extract ./cmd/pgn-extract
```

## Quick Start

### Basic Usage

```bash
# Process games and output to stdout
pgn-extract games.pgn

# Write output to a file
pgn-extract -o output.pgn games.pgn

# Filter by player name
pgn-extract -p Fischer games.pgn

# Filter by ECO code
pgn-extract -Te B90 games.pgn

# Find checkmate games
pgn-extract --checkmate games.pgn

# Use CQL to find specific positions
pgn-extract --cql "mate" games.pgn
```

### Common Operations

```bash
# Remove comments and variations
pgn-extract -C -V games.pgn

# Convert to JSON format
pgn-extract -J games.pgn

# Convert to UCI notation
pgn-extract -W uci games.pgn

# Remove duplicate games
pgn-extract -D games.pgn

# Add ECO classification
pgn-extract -e eco.pgn games.pgn

# Validate all moves
pgn-extract --validate games.pgn
```

## Command-Line Reference

These are the most important options. The [guide](docs/README.md#command-reference) describes all options.

### Output Options

| Flag | Description |
|------|-------------|
| `-o file` | Output file (default: stdout) |
| `-a` | Append to the output file or split files instead of overwrite (not with `-J`) |
| `-7` | Output only the Seven Tag Roster |
| `--notags` | Don't output any tags |
| `--detag tag` | Don't output this tag (repeat the option for more tags) |
| `-R file` | Output first the tags in this file, in its order (one tag name per line) |
| `--xroster` | Output only the tags in the `-R` file |
| `-w N` | Maximum line length (default: 80) |
| `-W format` | Output format: san, lalg, halg, elalg, xlalg, xolalg, xlalgc, xolalgc, uci, epd, fen, cm, source |
| `-J` | Output in JSON format |
| `-# N` | Split output into files of N games each |
| `-E level` | Split output by ECO level (1-3) |

### Content Options

| Flag | Description |
|------|-------------|
| `-C` | Don't output comments |
| `-N` | Don't output NAGs (Numeric Annotation Glyphs) |
| `-V` | Don't output variations |
| `--noresults` | Don't output results |
| `--noclocks` | Strip clock annotations (`[%clk ...]`) from comments |
| `--nomovenumbers` | Don't output move numbers |
| `--nochecks` | Don't output check and mate signs (`+` and `#`) |
| `--commentlines` | Write each comment on its own line |
| `--lichesscommentfix` | Move the comments at the start of a variation behind its first move |

### Filtering Options

| Flag | Description |
|------|-------------|
| `-t file` | Tag criteria file for filtering |
| `-p name` | Filter by player name (either color) |
| `-Tw name` | Filter by White player |
| `-Tb name` | Filter by Black player |
| `-Ta name` | Filter by annotator |
| `-Td date` | Filter by date: `1972.07`, `b1972` (before) or `a1972` (after) |
| `-Te code` | Filter by ECO code prefix |
| `-Tr result` | Filter by result (1-0, 0-1, 1/2-1/2) |
| `-Tf fen` | Games with this position, which can have wildcards, such as `*/*/*/*/???PP*/*/*/*` |
| `-H code` | Games with the position that has this Polyglot hash code |
| `-n` | Negate match (output games that DON'T match) |
| `-S` | Also match names that sound the same (Soundex) |
| `--tagsubstr` | Match any part of the tag values in the `-t` file, not only the start |
| `--stopafter N` | Stop after matching N games |
| `--selectonly list` | Output only the matched games with these numbers, for example `1:10,15` |
| `--nonmatching file` | Write the games that don't match to this file |

### Game Feature Filters

| Flag | Description |
|------|-------------|
| `--checkmate` | Only output games ending in checkmate |
| `--stalemate` | Only output games ending in stalemate |
| `--fifty` | Games with fifty-move rule |
| `--repetition` | Games with threefold repetition |
| `--underpromotion` | Games with underpromotion |
| `--commented` | Only games with comments |
| `--higherratedwinner` | Higher-rated player won |
| `--lowerratedwinner` | Lower-rated player won |

### Ply/Move Bounds

| Flag | Description |
|------|-------------|
| `--minply N` | Minimum ply count |
| `--maxply N` | Maximum ply count |
| `--minmoves N` | Minimum number of moves |
| `--maxmoves N` | Maximum number of moves |

### CQL (Chess Query Language)

| Flag | Description |
|------|-------------|
| `--cql query` | CQL query to filter games by position patterns |
| `--cql-file file` | File containing CQL query |

### Material & Variation Matching

| Flag | Description |
|------|-------------|
| `-z pattern` | Minimum material that a position must have (e.g., 'QR:qrr') |
| `-y pattern` | Exact material that a position must have (kings are optional in the pattern) |
| `--materialz text` | Material with ranges for the two sides, in any color, such as `"RP* RP*"` for rook endgames |
| `--materialy text` | Same as `--materialz`, but the first pieces are the white ones |
| `-v file` | File with move sequences to match from the first move, in any move order. `*` is any move, `Nf3\|c3` one of two moves, and `!Nf3` any other move |
| `-P` | Match the `-v` move sequences only in the given move order |
| `--vanywhere` | Match the `-v` move sequences at any point in the game |
| `-x file` | File with positions to match: a FEN, or the moves to the position |
| `--markmatches text` | Add this comment at the position that matches |

### Duplicate Detection

| Flag | Description |
|------|-------------|
| `-D` | Suppress duplicate games |
| `-d file` | Output duplicates to this file |
| `-U` | Output only duplicates (suppress unique games) |
| `-c file` | Check file for duplicate detection |

### ECO Classification

| Flag | Description |
|------|-------------|
| `-e file` | ECO classification file (PGN format) |

### Annotations

| Flag | Description |
|------|-------------|
| `--plycount` | Add PlyCount tag |
| `--totalplycount` | Add a TotalPlyCount tag, which also counts the moves in variations |
| `--addelotags file` | Add WhiteElo and BlackElo tags from lines with a name, a tab and a rating |
| `--addfideidtags file` | Add WhiteFideId and BlackFideId tags from lines with a name, a tab and a FIDE number |
| `--linenumbers marker` | Add a comment with the first and the last line of the game in its input file, such as `{marker:1:20}` |
| `-F` | Add the FEN of the final position as a comment (`finalFEN` field with `-J`). `-F=text` replaces the comments with this text by the FEN of their position |
| `--fencomments` | Add a FEN comment after each move (`fen` field with `-J`) |
| `--fencommentformat text` | Form of the comments with a FEN, such as `[%s]` |
| `--evaluation` | Add a simple evaluation after each move (`evaluation` field with `-J`) |
| `--hashcomments` | Add the position hash after each move (`hash` field with `-J`) |
| `--nofauxep` | Leave out the en passant square of a FEN if no pawn can capture there |
| `--addfencastling` | Add castling rights to a FEN tag that has none |
| `--addhashcode` | Add HashCode tag |

### Tag Management

| Flag | Description |
|------|-------------|
| `--fixresulttags` | Correct result tags that disagree with the final position or the result after the moves |
| `--fixtagstrings` | Fix malformed tag strings |

### Validation

| Flag | Description |
|------|-------------|
| `--strict` | Only output games that parse without errors and have the 7 required tags |
| `--validate` | Verify all moves are legal |
| `--allownullmoves` | Accept null moves (`--`) in the main line |
| `--keepbroken` | End a game before its first illegal move, and put the moves from there on in a comment |
| `--nobadresults` | Skip games with a Result tag that differs from the result after the moves |
| `--fixable` | Fix missing tags, result and date formats, and tag strings |

### Logging & Other

| Flag | Description |
|------|-------------|
| `-l file` | Write diagnostics to log file |
| `-L file` | Append diagnostics to log file |
| `-r` | Report parse errors and illegal moves without extracting games |
| `-s` | Silent mode (no game count) |
| `--workers N` | Number of parallel worker threads (0 = auto-detect from CPU cores) |
| `-h` | Show help |
| `--version` | Show version |

## Usage Examples

### Filtering Games

```bash
# Find all Fischer games
pgn-extract -p "Fischer" games.pgn

# Find Fischer's wins as White
pgn-extract -Tw "Fischer" -Tr "1-0" games.pgn

# Find Sicilian Najdorf games
pgn-extract -Te "B90" games.pgn

# Find short games (under 20 moves)
pgn-extract --maxmoves 20 games.pgn

# Find games with underpromotion
pgn-extract --underpromotion games.pgn
```

### Using CQL

```bash
# Find games that end in checkmate
pgn-extract --cql 'mate' games.pgn

# Find games where White castled kingside
pgn-extract --cql 'castled o-o & K' games.pgn

# Find back-rank mates
pgn-extract --cql 'backrankmate' games.pgn

# Find positions with more than 2 queens
pgn-extract --cql '[Qq] > 2' games.pgn

# Find games in which a player misses a mate in one
pgn-extract --cql 'legal --(mate) not --(mate)' games.pgn
```

### Database Cleaning

```bash
# Remove duplicate games
pgn-extract -D -o unique.pgn games.pgn

# Separate duplicates
pgn-extract -D -d duplicates.pgn -o unique.pgn games.pgn

# Fix common issues and validate
pgn-extract --fixable --validate games.pgn

# Add ECO codes to games
pgn-extract -e eco.pgn -o classified.pgn games.pgn
```

### Format Conversion

```bash
# Convert to JSON
pgn-extract -J -o games.json games.pgn

# Convert to UCI notation
pgn-extract -W uci games.pgn

# Output only positions (EPD)
pgn-extract -W epd games.pgn

# Strip to seven tag roster only
pgn-extract -7 games.pgn
```

### Material Matching

```bash
# Find games where White gets a second queen
pgn-extract -z "QQ" games.pgn

# Find queen vs rook+bishop endgames without pawns
pgn-extract -y "Q:rb" games.pgn

# Find rook endgames with any number of pawns
pgn-extract --materialz "RP* RP*" games.pgn
```

## Output Formats

### PGN (Default)

Standard PGN format with configurable tag and move output:

```
[Event "World Championship"]
[Site "Reykjavik"]
[Date "1972.07.11"]
[Round "1"]
[White "Spassky, Boris"]
[Black "Fischer, Robert"]
[Result "1-0"]

1. d4 Nf6 2. c4 e6 3. Nf3 d5 4. Nc3 Bb4 1-0
```

### JSON

Structured JSON with full game data. One run writes one document, and all input files go into it. With `-#` or `-E`, each split file is one document. For this reason, `-J` does not accept `-a`:

```json
{
  "games": [
    {
      "tags": {
        "Event": "World Championship",
        "White": "Spassky, Boris",
        "Black": "Fischer, Robert"
      },
      "moves": [
        {"moveNumber": 1, "color": "white", "san": "d4", "uci": "d2d4", "from": "d2", "to": "d4", "piece": "pawn"},
        {"color": "black", "san": "Nf6", "uci": "g8f6", "from": "g8", "to": "f6", "piece": "knight"}
      ],
      "result": "1-0",
      "plyCount": 2
    }
  ]
}
```

## Project Structure

```
pgn-extract-go/
├── cmd/pgn-extract/     # Command-line application
│   ├── main.go          # Entry point and initialization
│   ├── flags.go         # CLI flag definitions
│   ├── processor.go     # Game processing and worker pool
│   ├── filters.go       # Game filtering logic
│   └── analysis.go      # Game analysis and validation
├── internal/
│   ├── chess/           # Core chess types (Board, Game, Move)
│   ├── config/          # Configuration management
│   ├── cql/             # Chess Query Language implementation
│   ├── eco/             # ECO classification system
│   ├── engine/          # Move validation and board operations
│   ├── hashing/         # Zobrist hashing and duplicate detection
│   ├── matching/        # Game filtering and matching
│   ├── output/          # Output formatting (PGN, JSON)
│   ├── parser/          # PGN lexer and parser
│   └── worker/          # Worker pool for parallel processing
├── docs/
│   └── CQL.md           # CQL documentation
├── testdata/            # Test files and golden outputs
├── justfile             # Build automation (just command runner)
└── go.mod
```

## Development

This project uses [just](https://github.com/casey/just) as a command runner. Run `just --list` to see all available recipes.

### Building

```bash
just build          # Build the binary
just build-release  # Build optimized release binary
just install        # Install to $GOPATH/bin
just clean          # Remove build artifacts
```

### Testing

```bash
just test           # Run all tests
just test-verbose   # Run with verbose output
just test-race      # Run with race detector
just test-coverage  # Generate coverage report
just test-golden    # Run golden tests only
just test-cql       # Run CQL tests only
just test-pkg internal/parser  # Test specific package
```

### Other Commands

```bash
just fmt            # Format code
just lint           # Run go vet
just check          # Format, lint, and test
just run -h         # Build and run with arguments
just loc            # Count lines of code
just bench          # Run benchmarks
```

If you don't have `just` installed, you can use Go commands directly:

```bash
go test ./...
go test -v ./...
go test ./internal/cql/...
```

## Credits

This is a Go port of [pgn-extract](https://www.cs.kent.ac.uk/people/staff/djb/pgn-extract/) by David J. Barnes.

The original pgn-extract has been an invaluable tool for the chess community since its creation. This port aims to provide the same functionality with the benefits of Go's cross-platform compilation and modern tooling.

CQL (Chess Query Language) was created by Gady Costeff and Lewis Stiller.

## License

This program is free software under the [GNU General Public License](LICENSE), version 3 or (at your option) any later version. It comes without any warranty.

- The original pgn-extract, with the test files in `testdata/`: Copyright (C) 1994-2026 David J. Barnes
- The Go version: Copyright (C) 2025-2026 the authors of pgn-extract-go

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
