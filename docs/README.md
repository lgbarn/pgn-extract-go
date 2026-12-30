# pgn-extract-go

A command-line tool for searching, manipulating, and formatting chess games in PGN (Portable Game Notation) format.

## Table of Contents

- [Introduction](#introduction)
- [Installation](#installation)
- [Quick Start](#quick-start)
- [Basic Usage](#basic-usage)
- [Filtering Games](#filtering-games)
- [Output Options](#output-options)
- [Duplicate Detection](#duplicate-detection)
- [ECO Classification](#eco-classification)
- [CQL Queries](#cql-queries)
- [Material Matching](#material-matching)
- [Variation Matching](#variation-matching)
- [Game Feature Filters](#game-feature-filters)
- [Output Splitting](#output-splitting)
- [Validation and Fixing](#validation-and-fixing)
- [Command Reference](#command-reference)
- [Commands of the C Version](#commands-of-the-c-version)
- [Examples](#examples)
- [Development](#development)

---

## Introduction

### What is PGN?

PGN (Portable Game Notation) is a standard format for recording chess games. A PGN file contains one or more games, each with:

- **Tags**: Metadata like player names, date, event, and result
- **Moves**: The game's moves in algebraic notation
- **Comments**: Optional annotations explaining the moves
- **Variations**: Alternative move sequences

Here's a simple example:

```
[Event "Example Game"]
[Site "Internet"]
[Date "2024.01.15"]
[White "Player One"]
[Black "Player Two"]
[Result "1-0"]

1. e4 e5 2. Nf3 Nc6 3. Bb5 a6 4. Ba4 Nf6 5. O-O 1-0
```

### What Does pgn-extract-go Do?

pgn-extract-go helps you work with PGN files by:

- **Filtering**: Find games matching specific criteria (players, openings, positions)
- **Formatting**: Convert move notation between different formats
- **Cleaning**: Remove duplicates, strip comments, standardize tags
- **Searching**: Find games with specific positions using CQL queries
- **Classifying**: Add ECO codes to identify openings

### Relationship to pgn-extract

This tool is a Go implementation inspired by David J. Barnes' [pgn-extract](https://www.cs.kent.ac.uk/people/staff/djb/pgn-extract/), a widely-used C program for PGN manipulation. While not all features are identical, pgn-extract-go provides similar functionality with some additions like CQL support. [Commands of the C Version](#commands-of-the-c-version) lists the differences.

---

## Installation

### From Source

Requires Go 1.26 or later.

```bash
git clone https://github.com/lgbarn/pgn-extract-go.git
cd pgn-extract-go

# Using just (recommended)
just build

# Or using go directly
go build -o pgn-extract ./cmd/pgn-extract
```

### Verify Installation

```bash
./pgn-extract --version
```

---

## Quick Start

### View Games

Read a PGN file and output all games:

```bash
pgn-extract games.pgn
```

### Filter by Player

Find all games where Magnus Carlsen played:

```bash
pgn-extract -p "Carlsen" games.pgn
```

### Find Checkmates

Output only games that end in checkmate:

```bash
pgn-extract --checkmate games.pgn
```

### Remove Duplicates

Output unique games only:

```bash
pgn-extract -D games.pgn
```

### Save to File

Write output to a file instead of the screen:

```bash
pgn-extract -o output.pgn games.pgn
```

---

## Basic Usage

### Command Structure

```
pgn-extract [options] [input-files...]
```

- **options**: Flags that control behavior (start with `-` or `--`)
- **input-files**: One or more PGN files to process

Options and input files can be in any order. After `--`, the program reads all arguments as file names.

If no input files are given, the program reads from standard input.

### Reading from Standard Input

You can pipe PGN data into the program:

```bash
cat games.pgn | pgn-extract -p "Fischer"
```

Or use input redirection:

```bash
pgn-extract -p "Fischer" < games.pgn
```

### Processing Multiple Files

Process several files at once:

```bash
pgn-extract file1.pgn file2.pgn file3.pgn
```

All games from all files are processed together, which is useful for duplicate detection across files.

### Options in a File

`-A` reads options from a file, so that you can use them again:

```
# carlsen.txt
-p "Carlsen" --minmoves 20
-o carlsen.pgn
```

```bash
pgn-extract -A carlsen.txt games.pgn
```

A line can have more than one option, and it can also name input files. Put a value with blanks in quotes. A line that starts with `#` or `%` is a comment. The file can have an `-A` option for another file.

You can add options on the command line. If an option can have only one value, such as `-o`, the command line has priority.

### Silent Mode

By default, the program reports how many games were processed:

```
34 game(s) matched out of 100.
```

Use `-s` to suppress this message:

```bash
pgn-extract -s games.pgn
```

`-l` writes this number and all messages about games to a file, and `-L` adds them to a file:

```bash
pgn-extract -l log.txt --validate -o good.pgn games.pgn
```

---

## Filtering Games

Filters let you select games based on various criteria. Multiple filters can be combined—a game must match ALL filters to be included.

### By Player Name

Find games where a player appears as either White or Black:

```bash
pgn-extract -p "Kasparov" games.pgn
```

The search matches partial names and ignores case. Repeat the option to find the games of several players:

```bash
# Games of Kasparov or Karpov
pgn-extract -p "Kasparov" -p "Karpov" games.pgn
```

The options `-Tw`, `-Tb`, `-Ta` (annotator), `-Te`, `-Tr`, `-Td` and `-Tt` (time control) also accept more than one value in this way.

#### Filter by Color

Find games where a specific player had the white pieces:

```bash
pgn-extract -Tw "Kasparov" games.pgn
```

Find games where a specific player had the black pieces:

```bash
pgn-extract -Tb "Kasparov" games.pgn
```

### By Result

Find games with a specific result:

```bash
# White wins
pgn-extract -Tr "1-0" games.pgn

# Black wins
pgn-extract -Tr "0-1" games.pgn

# Draws
pgn-extract -Tr "1/2-1/2" games.pgn

# Games with a winner
pgn-extract -Tr "1-0" -Tr "0-1" games.pgn
```

### By Date

Give the start of the date, or a limit with `b` (before) or `a` (after):

```bash
# Games from July 1972
pgn-extract -Td 1972.07 games.pgn

# Games before 1972
pgn-extract -Td b1972 games.pgn

# Games after 11 July 1972 and before September 1972
pgn-extract -Td a1972.07.11 -Td b1972.09 games.pgn
```

A limit without a month or a day is the first day of that year or month. So `a1972` also finds the games from February 1972.

### By ECO Code

Filter by opening classification:

```bash
# Sicilian Defense (B20-B99)
pgn-extract -Te "B" games.pgn

# Sicilian Najdorf specifically
pgn-extract -Te "B90" games.pgn
```

The filter matches ECO codes that start with the given prefix.

### By Position (FEN)

Find games that pass through a specific position:

```bash
pgn-extract -Tf "rnbqkb1r/pppppppp/5n2/8/4P3/8/PPPP1PPP/RNBQKBNR w KQkq - 1 2" games.pgn
```

Only the pieces on the board count, so the first field of the FEN is sufficient. Add `--wtm` or `--btm` if White or Black must have the move. The program also searches the variations of a game, but not if you add `-V`.

#### Wildcards

The position can be a pattern:

| Symbol | Meaning |
|--------|---------|
| `?` | Any square |
| `!` | Any piece |
| `A` | Any white piece |
| `a` | Any black piece |
| `_` | An empty square |
| `1` to `8` | This number of empty squares |
| `*` | Any number of squares |
| `[BN]` | One of these contents: a white bishop or a white knight |
| `[^BN]` | Any other contents, also an empty square. Write `[^BN_]` for another piece |

Each of the 8 ranks needs a pattern, from rank 8 to rank 1:

```bash
# White pawns on d4 and e4
pgn-extract -Tf "*/*/*/*/???PP*/*/*/*" games.pgn

# White or Black castled kingside
pgn-extract --fenpatterni "*/*/*/*/*/*/*/*RK?" games.pgn
```

`--fenpatterni` also finds the position with exchanged colors.

#### Several Positions

A game needs only one of the positions that you give with `-Tf`, `--fenpatterni`, `-H`, `-x` or a tag file. It must also match all other filters.

`-H` finds a position by its Polyglot hash code. `--hashcomments` writes these codes:

```bash
# The position after 1. e4
pgn-extract -H 823c9b50fd114196 games.pgn
```

`--matchplylimit 20` looks for the positions only in the first 20 half-moves, and `--matchstartply 21` only from half-move 21 on. They count from move 1, also in a game that starts from a later position. They have no effect on `-y`, `-z`, `--piececount` and CQL queries.

#### Mark the Position

`--markmatches` adds a comment at the first position that matches:

```bash
pgn-extract -Tf "*/*/*/*/???PP*/*/*/*" --markmatches "center" games.pgn
```

A game in the output can then start with `1. e4 e6 2. d4 {center} 2... d5`. The text `FEN` stands for the FEN of the position. The option also marks the positions for `-y`, `-z`, `--piececount`, `--fifty`, `--75`, `--repetition` and `--repetition5`, but not for CQL queries, which have the filter [`comment`](CQL.md#comments-messages-and-sorting) for this.

### By Game Ending

Find games ending in checkmate:

```bash
pgn-extract --checkmate games.pgn
```

Find games ending in stalemate:

```bash
pgn-extract --stalemate games.pgn
```

### Using a Tag File

For complex filtering, create a file with tag criteria:

```
# tags.txt
White "Carlsen"
Date >= "2020"
Result "1-0"
```

Then use it:

```bash
pgn-extract -t tags.txt games.pgn
```

A line that starts with `#` or `%` is a comment. All other lines have the name of a tag, an operator if necessary, and a value in quotes:

| Operator | The game matches if |
|----------|---------------------|
| none | The tag value starts with this text. `White "Carlsen"` matches `Carlsen, Magnus`, and `Date "2024"` matches all games from 2024 |
| `=` | The tag value is equal to this text |
| `<>` or `!=` | The tag value does not start with this text. The program compares whole numbers as numbers, so `Round <> "1"` leaves out round 1, but not round 10 |
| `<`, `<=`, `>`, `>=` | The number or the date in the tag is in this range |
| `~` or `=~` | The tag value matches this regular expression, for example `White ~ "^(Carlsen\|Caruana)"` |

Only a regular expression makes a difference between capital and small letters. With `--tagsubstr`, a text can match any part of the tag value.

Some names have a special meaning:

| Name | Meaning |
|------|---------|
| `Player` | White or Black. `Player <> "Carlsen"` leaves out all games of this player |
| `Elo` | The rating of White or Black. One of the players must match all lines with this name |
| `EloDiff` | The difference between the two ratings. It needs an operator and a number |
| `TimeControl` | If you compare it with a number, the program uses the seconds of the first period: 300 for `300+5`, 9000 for `40/9000:20/3600`, and 180 for `*180` |

This file finds the games of at least 10 minutes in which one player has a rating from 2700 to 2799, and the ratings are not very different:

```
# strong.txt
Elo >= "2700"
Elo < "2800"
EloDiff < "50"
TimeControl >= "600"
```

A game must match the criteria for each tag in the file. You can also repeat `-t` for more than one file, which has the same effect as one file with all lines. If one tag has several values, one of them is sufficient. This file finds the games of two players with either color, from 2023 and 2024:

```
# players.txt
Player "Carlsen, Magnus"
Player "Nakamura, Hikaru"
Date >= "2023"
Date < "2025"
```

Criteria with `<`, `<=`, `>`, `>=` or `<>` must all match, also if they have the same tag.

The file can also have positions, with the wildcards of `-Tf`. The text after the quotes is a label:

```
# plans.txt
FENPattern "*/*/*/*/???PP*/*/*/*" center
FENPatternI "*/*/*/*/*/*/*/*RK?" castled
```

`FENPatternI` also finds the position with exchanged colors, and adds an `I` to its label. `FEN` means the same as `FENPattern`. A game must match the tags in the file and one of the positions. `--addlabeltag` writes the label into the games:

```bash
pgn-extract -t plans.txt --addlabeltag games.pgn
```

An unknown rating or date, such as `?`, is not less or greater than a number or a date. If only the year of a date is known, such as `1972.??.??`, the program compares it as the first day of that year.

### Combining Filters

Filters are combined with AND logic. This finds games where Kasparov played White and won:

```bash
pgn-extract -Tw "Kasparov" -Tr "1-0" games.pgn
```

---

## Output Options

### Output to File

Write results to a file:

```bash
pgn-extract -o output.pgn games.pgn
```

Without `-o`, output goes to standard output (the terminal).

The program does not write to a file that it also reads. It stops with exit status 1 and does not change the file. There is one exception: with `-a`, the output file can be the check file (`-c`), so that you can add only the new games to a collection:

```bash
pgn-extract -D -c collection.pgn -a -o collection.pgn new.pgn
```

### Move Notation Formats

Use `-W` to change how moves are written:

| Format | Flag | Example | Description |
|--------|------|---------|-------------|
| SAN | `-W san` | Nf3 | Standard Algebraic Notation (default) |
| Long Algebraic | `-W lalg` | g1f3 | Full from-to squares |
| Hyphenated | `-W halg` | g1-f3, f6xd5 | Long algebraic with a hyphen, or `x` for a capture |
| Enhanced | `-W elalg` | Ng1f3 | Piece letter + from-to |
| With captures | `-W xlalg` | Ng1-f3, Nf6xd5, e5xd6ep | Piece letter, `-` or `x`, `ep` for an en passant capture, and check signs. Castling is e1-g1 |
| | `-W xolalg` | O-O | The same as `xlalg`, but castling is O-O and O-O-O |
| | `-W xlalgc` | Bb4xNc3 | The same as `xlalg`, with the letter of a captured piece, but not of a pawn |
| | `-W xolalgc` | Bb4xNc3, O-O | The same as `xolalg`, with the letter of a captured piece, but not of a pawn |
| UCI | `-W uci` | g1f3 | Universal Chess Interface format. Chess960 castling names the rook square (e1h1) |
| EPD | `-W epd` | | One EPD position per line, from the start position to the last position |
| FEN | `-W fen` | | One FEN position per line, from the start position to the last position |
| Chessmaster | `-W cm` | | The format of the program Chessmaster: the two names, and one line for each pair of moves. It has no variations and no start position |
| Source | `-W source` | | The text of the moves in the input |

`lalg`, `halg`, `elalg` and `uci` have no check signs. The first three write castling as O-O and O-O-O, and a promotion as e7e8=Q.

The input can use any of these move formats, except the two with the letter of a captured piece. It can also use German or Dutch piece letters, and forms such as `e:d5`, `exd`, `Ngf3` or `0-0`. The SAN output has the standard form of each legal move, with the correct signs for a capture, a check and a mate. An illegal move and the moves after it keep their text. A game with other rules, such as King of the Hill, keeps its signs.

Examples:

```bash
# Output in UCI format (useful for chess engines)
pgn-extract -W uci games.pgn

# Output in long algebraic notation
pgn-extract -W lalg games.pgn
```

For piece letters in another language, add six letters after `san`, `elalg`, `xlalg`, `xolalg`, `xlalgc` or `xolalgc`. They are the letters for a pawn, knight, bishop, rook, queen and king, in this order. The chess symbols of Unicode also work:

```bash
# German piece letters, such as Sf3 and Lxc6
pgn-extract -W sanBSLTDK games.pgn

# A plus sign joins two characters for one piece, here Sp for the knight
pgn-extract -W sanBS+pLTDK games.pgn
```

### JSON Output

Output games in JSON format instead of PGN:

```bash
pgn-extract -J games.pgn
```

This produces structured data that's easy to process with other programs. One run writes one document, and all input files go into it. With `-#` or `-E`, each split file is one document. For this reason, `-J` does not accept `-a`.

### Tag Options

Output only the Seven Tag Roster (Event, Site, Date, Round, White, Black, Result):

```bash
pgn-extract -7 games.pgn
```

Output no tags at all (moves only):

```bash
pgn-extract --notags games.pgn
```

Leave out single tags. Repeat the option for each tag:

```bash
pgn-extract --detag CurrentPosition --detag Timezone games.pgn
```

Output the tags in your own order. The file has one tag name on each line:

```bash
printf 'White\nBlack\nResult\n' > roster.txt
pgn-extract -R roster.txt games.pgn
```

The other tags follow in alphabetical order. Add `--xroster` to leave them out. Keep the `FEN` tag if some games do not start from the normal position, because a program cannot read their moves without it. With `-J`, the tags have no order, so `-R` only has an effect together with `--xroster`.

Add ratings from your own list of players. Each line of the file has a name, a tab and a value:

```bash
printf 'Fischer, Robert J.\t2785\nSpassky, Boris V.\t2660\n' > ratings.tsv
pgn-extract --addelotags ratings.tsv games.pgn
```

This sets the `WhiteElo` and `BlackElo` tags of the players in the list, also in games that already have a rating. `--addfideidtags` does the same for FIDE numbers, with the `WhiteFideId` and `BlackFideId` tags. A name must be the same as in the `White` or `Black` tag. The filters still use the old tags.

### Content Options

Remove comments from output:

```bash
pgn-extract -C games.pgn
```

Remove NAGs (Numeric Annotation Glyphs like $1, $2):

```bash
pgn-extract -N games.pgn
```

Remove variations (alternative move sequences):

```bash
pgn-extract -V games.pgn
```

Write each variation as a separate game, for example for a program that cannot read variations:

```bash
# All variations
pgn-extract --splitvariants games.pgn

# Only the variations of the main line, not the variations in them
pgn-extract --splitvariants 1 games.pgn
```

A game from a variation has the tags of the original game and starts with the moves before the variation. The result of the original game does not belong to a variation, so the result of the new game is `*`. If the variation ends with its own result, the new game has this result.

Remove game results from the move text:

```bash
pgn-extract --noresults games.pgn
```

Strip clock annotations from comments:

```bash
pgn-extract --noclocks games.pgn
```

This removes `[%clk H:MM:SS]` annotations from comments while preserving other content like regular text comments and `[%eval]` annotations.

Write the moves without move numbers, or without the signs `+` and `#` for check and mate:

```bash
pgn-extract --nomovenumbers --nochecks games.pgn
```

A black move has a number if a comment or a variation stands before it: `1. e4 {comment} 1... e5`.

Write each comment on its own line:

```bash
pgn-extract --commentlines games.pgn
```

Show where each game is in its input file. This adds a comment such as `{line:1:20}`, with the first and the last line of the game:

```bash
pgn-extract --linenumbers line games.pgn
```

A study on lichess.org loses a comment that stands before the first move of a variation. Move it behind this move before you import the games:

```bash
pgn-extract --lichesscommentfix games.pgn
```

### Position Comments

Add the FEN of the last position to each game as a comment:

```bash
pgn-extract -F games.pgn
```

These options add a comment after each move, also in the variations:

```bash
# The FEN of the position
pgn-extract --fencomments games.pgn

# A simple evaluation of the position
pgn-extract --evaluation games.pgn

# The Polyglot hash code of the position
pgn-extract --hashcomments games.pgn
```

`--evaluation` adds the values of the pieces (pawn 1, knight 3, bishop 3, rook 5, queen 9) and 0.1 for each legal move, for White minus Black. After `1. e4` the evaluation is `1.00`, because White has 30 legal moves and Black 20. It does not look ahead as a chess engine does.

`-F=diagram` replaces each comment `{diagram}` by the FEN of its position. You can use any other text:

```bash
pgn-extract -F=diagram games.pgn
```

`--fencommentformat` changes the form of a comment with a FEN. `%s` stands for the FEN, and `%%` for a percent sign:

```bash
# Comments such as {[%fen 4k3/8/8/8/8/8/8/4K3 w - - 0 1]}
pgn-extract -F --fencommentformat "[%%fen %s]" games.pgn
```

`-C` removes the comments of the input, but not the comments of these options. An illegal move ends them, because the program does not know the later positions.

Two options change each FEN that the program writes:

- `--nofauxep` leaves out the en passant square if no pawn can capture there.
- `--chess960` writes the files of the rooks for the castling rights, for example `HAha` for `KQkq` (Shredder-FEN).

### Line Length

Control the maximum line length in output (default is 80):

```bash
pgn-extract -w 120 games.pgn
```

A comment that is longer than one line is divided at the spaces between its words.

---

## Duplicate Detection

When processing large collections, you often encounter the same game recorded multiple times. pgn-extract-go can identify and handle duplicates.

### How It Works

The program computes a hash of each game's start position and moves. Games with identical move sequences are considered duplicates, even if their tags differ. Games that reach the same final position through different moves are not duplicates. Games without moves are duplicates only if their tags are identical.

### Suppress Duplicates

Output only unique games (first occurrence of each):

```bash
pgn-extract -D games.pgn
```

### Save Duplicates Separately

Write duplicate games to a separate file:

```bash
pgn-extract -D -d duplicates.pgn games.pgn
```

This outputs unique games to stdout (or `-o` file) and duplicates to the specified file.

If the program reads more than one file, two comments before the moves of a duplicate name its file and the file with the first copy, for example `{From: b.pgn} {First found in: a.pgn}`. Add `-C` to leave out all comments.

### Compare with Other Files

Leave out the games that you already have in another file:

```bash
pgn-extract -D -c collection.pgn -o new.pgn games.pgn
```

For more than one file, write a list of the files, with one name on each line:

```bash
# files.txt has the lines classic.pgn and blitz.pgn
pgn-extract -D -c files.txt -o new.pgn games.pgn
```

A file is not a list if its name ends in `.pgn` or if it has PGN tags. The program then reads its games.

### Compare Positions

`--fuzzydepth` compares one position instead of all moves, so it also finds games that reach the position with other moves:

```bash
# Only the first game with each position after 20 half-moves
pgn-extract -D --fuzzydepth 20 games.pgn

# Only the first game with each last position
pgn-extract -D --fuzzydepth 0 games.pgn
```

The program compares a game that is shorter than the depth by its last position.

### Memory

The table of the games stays in memory. It needs about 130 bytes for each different game, so 130 MB for one million games. The C version can store this table in a file with `-Z`. For its commands, the program accepts `-Z`, but the option has no effect.

### Example Workflow

To deduplicate a large collection:

```bash
# Combine all files and remove duplicates
pgn-extract -D -o unique.pgn -d dups.pgn *.pgn

# Check results
echo "Unique games saved to unique.pgn"
echo "Duplicates saved to dups.pgn"
```

---

## ECO Classification

ECO (Encyclopaedia of Chess Openings) codes classify chess openings into categories A00-E99. pgn-extract-go can add ECO codes to games based on their opening moves.

### Using an ECO File

You need an ECO classification file in PGN format. Each game in this file represents an opening line:

```
[ECO "B20"]
[Opening "Sicilian Defense"]

1. e4 c5 *
```

Apply ECO classification:

```bash
pgn-extract -e eco.pgn games.pgn
```

This adds ECO and Opening tags to games that match known openings. It replaces the `ECO`, `Opening`, `Variation` and `SubVariation` tags that these games already have.

### How Matching Works

The program replays each game and finds the longest matching opening line from the ECO file. For example, if a game begins 1.e4 c5 2.Nf3 d6 3.d4, it will match against:

- 1.e4 (ECO B00)
- 1.e4 c5 (ECO B20)
- 1.e4 c5 2.Nf3 (ECO B27)
- 1.e4 c5 2.Nf3 d6 (ECO B50)

The longest match wins, so the game would be classified as B50.

The program compares the pieces on the board and the side to move. Thus it also finds an opening if a game reaches it with another order of moves.

---

## CQL Queries

CQL (Chess Query Language) finds games by what happens on the board: positions, moves, series of moves, and tactics.

### Basic Usage

```bash
# Find games with checkmate
pgn-extract --cql 'mate' games.pgn

# Find games with the white king on g1 and the black king on c8 in the same position
pgn-extract --cql 'Kg1 kc8' games.pgn

# Find games in which a white bishop takes on h7 with check
pgn-extract --cql 'B[x]h7(check)' games.pgn
```

### Using a CQL File

For complex queries, save them to a file:

```bash
echo 'flipcolor { mate [RQ]a-h8 -> k }' > last-rank.cql
pgn-extract --cql-file last-rank.cql games.pgn
```

### Learn More

See the [CQL guide](CQL.md) for the complete language:

- [Pieces, squares, and sets](CQL.md#pieces-and-squares)
- [Attacks, pins, and lines](CQL.md#attacks-and-lines)
- [Moves](CQL.md#moves) and [series of moves](CQL.md#series-of-moves)
- [Mirror images and shifted patterns](CQL.md#transformations)
- [Tags, comments, and text](CQL.md#tags-comments-and-text)
- [Tactics, pawn structure, clock times, and evaluations](CQL.md#more-filters)
- [Comments and sorted games in the output](CQL.md#comments-messages-and-sorting)

---

## Material Matching

Material matching lets you find games where a specific material balance occurs at any point during the game.

### Basic Material Pattern

Use `-z` for minimum material matching (at least these pieces exist):

```bash
# Find games where White gets a second queen
pgn-extract -z "QQ" games.pgn

# Find games where each side has two queens at the same time
pgn-extract -z "QQ:qq" games.pgn
```

The match includes the start position. A pattern that the start position satisfies, such as `Q:q`, matches every standard game. Use `-y` to find endgames.

### Exact Material Match

Use `-y` for exact material matching (exactly these pieces, no more):

```bash
# Find exact KQR vs KQR positions
pgn-extract -y "KQR:kqr" games.pgn

# Find king and pawn endgames
pgn-extract -y "KP:kp" games.pgn
```

### Pattern Format

Material patterns use `WhitePieces:BlackPieces` format:

- `K` = King, `Q` = Queen, `R` = Rook, `B` = Bishop, `N` = Knight, `P` = Pawn
- Use uppercase for White, lowercase for Black
- Repeat letters for multiple pieces: `RR` = two rooks
- Kings are optional: `-y "R:r"` and `-y "KR:kr"` are the same
- The program rejects other characters, unless the text is the name of a file with [material descriptions](#material-descriptions)

### Material Descriptions

`--materialz` accepts ranges, comparisons and both colors, in the notation of the C version. A description has two groups of pieces. White or Black has the first group, and the other side has the second group:

```bash
# Rook endgames: each side has one rook and any number of pawns
pgn-extract --materialz "RP* RP*" games.pgn

# A queen against two rooks, and each side has pawns
pgn-extract --materialz "QP+ R2P+" games.pgn

# One side has a rook and pawns for two bishops or knights
pgn-extract --materialz "Q*R+L*P+ Q=R1<=L2>=P1<" games.pgn
```

Each piece is a letter: `K`, `Q`, `R`, `B`, `N`, `P`, or `L` for a bishop or a knight. A digit and a sign can follow it:

| Text | Number of pieces |
|------|------------------|
| `P` | Exactly one |
| `P2` | Exactly two |
| `P2+`, `P2-` | At least two, at most two |
| `P*`, `P+`, `P?` | Any number, at least one, at most one |
| `P=`, `P#` | The same number as the other side, another number |
| `P2>`, `P2<` | At least two more than the other side, at least two less |
| `P2>=`, `P2<=` | Exactly two more than the other side, exactly two less |

- A side has none of the pieces that its group does not name. Without a second group, the other side has only a king.
- The last two rows also work without the digit. It is then 1.
- The material must last for two half-moves, so a position in the middle of an exchange does not match. A number before the pieces changes this: `"0 RP* RP*"` accepts every position, and `"10 RP* RP*"` needs ten half-moves.
- `--materialy` reads the same notation, but the first group is always for White.
- `-z file` and `-y file` read descriptions from a file, with one on each line. `-z` handles them like `--materialz`, and `-y` like `--materialy`. A line that starts with `%` or `#` is a comment.
- `-z`, `-y`, `--materialz` and `--materialy` can occur more than once. A game must have one of all these materials.
- `--markmatches` adds a comment at the position, and `--addmatchtag` adds the tag `MaterialMatch` with the side that has the first group: `White` or `Black`.

---

## Variation Matching

Variation matching finds games with specific moves, or with the positions after these moves.

### Move Sequence Matching

Use `-v` with a file containing move sequences:

```bash
# Create a file with opening moves
echo "1. e4 e5 2. Nf3 Nc6 3. Bb5" > italian.txt

# Find games with this opening
pgn-extract -v italian.txt games.pgn
```

A sequence must start at the first move of the game. Add `--vanywhere` to match it at any point in the game.

The move order does not matter: each side must make its moves of the sequence, but it can make them in any order. For example, `1. d4 Nf6 2. c4` also finds games that start with `1. c4 Nf6 2. d4`. Add `-P` to match only the given order. The program compares the text of the moves, so `Nd2` and `Nbd2` are different moves.

A sequence can also have these texts in place of a move:

| Text | Meaning |
|------|---------|
| `*` | Any move |
| `Nf3\|c3` | One of these moves |
| `!Nf3` | Any other move |
| `!Nf3\|c3` | None of these moves |

```bash
# Sicilian games without 2. Nf3 and 2. Nc3
echo "1. e4 c5 2. !Nf3|Nc3" > other.txt
pgn-extract -v other.txt games.pgn
```

Without `-P`, the side must not make a move after `!` at any of its moves in the length of the sequence. The moves can be in SAN, UCI or long algebraic notation. After one of these texts, only SAN is possible. A line that starts with `%` or `#` is a comment.

### Position Matching

Use `-x` with a file that has the moves to a position:

```bash
# Create a file with the moves to the position
echo "1. d4 Nf6 2. c4 e6 3. Nc3 Bb4" > nimzo.txt

# Find games that reach this position
pgn-extract -x nimzo.txt games.pgn
```

The program compares the position after these moves, so it finds a game with any move order. The position can also be in a variation of the game.

A line can have a FEN instead of moves, with the wildcards of [`-Tf`](#by-position-fen). FENs on lines that follow each other are positions that a game must reach in this order:

```
rnbqkb1r/pppp1ppp/5n2/4p3/2B1P3/5N2/PPPP1PPP/RNBQK2R
*/*/*/*/*/*/*/*RK?
```

An empty line starts a new list of positions.

### File Format

The files for `-v` and `-x` have one sequence of moves on each line:

```
1. e4 e5 2. Nf3 Nc6
1. d4 d5 2. c4
```

A game needs only one of the lines of a file. If you repeat an option for more than one file, a line of any of these files is sufficient. If you use both `-v` and `-x`, a game must match both. A line that starts with `#` or `%` is a comment.

---

## Game Feature Filters

These filters find games based on specific chess characteristics.

### Game Ending Filters

```bash
# Games ending in checkmate
pgn-extract --checkmate games.pgn

# Games ending in stalemate
pgn-extract --stalemate games.pgn
```

### Draw Condition Filters

```bash
# Games where 50-move rule could be claimed
pgn-extract --fifty games.pgn

# Games with threefold repetition
pgn-extract --repetition games.pgn
```

### Special Move Filters

```bash
# Games with underpromotion (to R, B, or N instead of Q)
pgn-extract --underpromotion games.pgn

# Games with comments/annotations
pgn-extract --commented games.pgn
```

### Rating-Based Filters

```bash
# Higher-rated player won
pgn-extract --higherratedwinner games.pgn

# Lower-rated player won (upsets)
pgn-extract --lowerratedwinner games.pgn
```

### Game Length Filters

```bash
# Games with at least 40 ply (20 full moves)
pgn-extract --minply 40 games.pgn

# Short games (at most 20 ply)
pgn-extract --maxply 20 games.pgn

# Alternative: filter by move count
pgn-extract --minmoves 20 --maxmoves 40 games.pgn

# Games without moves
pgn-extract --exactply 0 games.pgn
```

### Negated Matching

Use `-n` to invert any filter:

```bash
# Games NOT ending in checkmate
pgn-extract -n --checkmate games.pgn

# Non-draws
pgn-extract -n -Tr "1/2-1/2" games.pgn
```

---

## Output Splitting

Split large databases into smaller files for easier management.

### Split by Game Count

Create files with a fixed number of games:

```bash
# Split into files of 1000 games each
pgn-extract -# 1000 -o output.pgn games.pgn
# Creates: output_1.pgn, output_2.pgn, ...
```

The first file has the number 1. Choose another number after a comma, for example to continue the files of an earlier run:

```bash
pgn-extract -# 1000,25 -o output.pgn games.pgn
# Creates: output_25.pgn, output_26.pgn, ...
```

The extension of the split files shows their content: `.pgn`, `.json` with `-J`, and `.fen`, `.epd` or `.cm` with these formats of `-W`. Use `--splitpattern` for different names, for example `--splitpattern "%s_%03d.pgn"`.

With `-a`, a run adds its games to existing split files. It starts again at the first number, so a file can then hold more games than the `-#` value.

### Split by ECO Code

Organize games by opening classification:

```bash
# The level is the number of characters: 1 (A-E), 2 (A0-E9) or 3 (A00-E99)
pgn-extract -E 3 -e eco.pgn -o output.pgn games.pgn
# Creates: output_B20.pgn, output_C65.pgn, ...
```

Games without a valid ECO code go to `output_unknown.pgn`. Some databases divide the codes further, such as `B12j1`. For these codes, use a level from 4 to 10.

`-E` cannot be used together with `-#`.

### Limiting Output

Stop after a specific number of games:

```bash
# Output first 100 matching games
pgn-extract --stopafter 100 -p "Carlsen" games.pgn
```

Choose games by their number. `--selectonly` and `--skipmatching` count the games that match, and `--firstgame` and `--gamelimit` count all games of the input:

```bash
# The first ten games of Carlsen, and the 15th
pgn-extract --selectonly 1:10,15 -p "Carlsen" games.pgn

# The games of Carlsen in the games 1001 to 2000 of the file
pgn-extract --firstgame 1001 --gamelimit 2000 -p "Carlsen" games.pgn
```

### Split into Two Files

Write the games that match to one file and all other games to a second file:

```bash
pgn-extract -p "Carlsen" -o carlsen.pgn --nonmatching others.pgn games.pgn
```

`--nonmatching stdout` writes the other games to the standard output.

The second file does not get invalid games, for example the games that `--validate` or `--nobadresults` leaves out. It also does not get the duplicates that `-D` leaves out; use `-d` to write them to a file.

---

## Validation and Fixing

PGN files from various sources often contain errors: missing tags, illegal moves, encoding issues, or malformed data. pgn-extract-go provides tools to handle these problems.

### Strict Mode

Use `--strict` to only output games that parse without errors and have the required tags:

```bash
# Only output games without parse errors and with all 7 required tags
pgn-extract --strict games.pgn
```

The Seven Tag Roster (required tags) are:

- Event, Site, Date, Round, White, Black, Result

Games missing any of these tags are skipped in strict mode. Games with a parse error, such as a comment without an end, are also skipped.

### Move Validation

Use `--validate` to verify all moves are legal:

```bash
# Skip games with illegal moves
pgn-extract --validate games.pgn
```

This replays each game move-by-move and rejects games where any move is illegal according to chess rules. It also rejects a game with one of these problems:

- An ambiguous move, such as `Nd2` when two knights can go to d2
- A null move (`--`) in the main line, unless you use `--allownullmoves`. Null moves in variations are always accepted.
- A `FEN` tag with an impossible position, because the side that is not to move is in check

Useful for:

- Cleaning databases with corrupted games
- Verifying game integrity after format conversion
- Filtering out games with OCR or transcription errors

Without `--validate`, the program writes games with illegal moves and does not report them. Use `-r` to report them without output.

### Keep the Legal Part of a Game

Use `--keepbroken` to end a game before its first illegal move. The moves from there on become a comment, so that you can correct them later:

```bash
pgn-extract --keepbroken games.pgn
# Message: "games.pgn: game at line 1: illegal move at ply 7: Ba5; the moves from there on are in a comment"
```

```
1. e4 e5 2. Nf3 Nc6 3. Bb5 a6 {Ba5 Nf6 O-O Be7} 1-0
```

The result of the game stays, and the comments and variations of the moves in the comment are lost. A variation with an illegal move ends in the same way, and the main line continues after it. A variation that starts with an illegal move becomes the comment `{(Ba5 Nf6)}`. The filters see the game without the illegal moves.

### Unreadable Moves

If the program cannot read a part of the moves, it reports the text and the line. A move is then possibly missing, so the program checks the other moves of this game. If they are not legal, it leaves the game out:

```
Unknown move text foo on line 21.
games.pgn: skipping game at line 12: illegal move at ply 3: Nc6
```

If only a variation of this game has an illegal move, the program removes the variation and reports it.

With `--keepbroken`, the game or the variation ends before its first illegal move, as in other games.

### Different Results

The `Result` tag and the result after the moves can be different. Two options handle this:

- `--fixresulttags` corrects the game. Checkmate, stalemate or insufficient material on the board decides the result. In other positions, the result after the moves replaces the tag, unless it is `*`.
- `--nobadresults` leaves the game out and reports it. A game with `*` after the moves stays.

Insufficient material means that no legal moves lead to checkmate, for example with a king and a knight against a king. In a game with other rules, such as King of the Hill, it does not decide the result.

### Start Positions

A game from another start position needs a `FEN` tag, and with it the tag `[SetUp "1"]`. The program adds the `SetUp` tag if it is missing. It reports a `SetUp` tag with the value 1 without a `FEN` tag, and a `FEN` tag that is not valid.

### Auto-Fix Mode

Use `--fixable` to automatically repair common issues:

```bash
# Fix problems and output repaired games
pgn-extract --fixable games.pgn
```

This fixes:

- **Missing required tags**: Adds placeholder values (e.g., `[Event "?"]`)
- **Invalid results**: Normalizes to standard format (1-0, 0-1, 1/2-1/2, *)
- **Date format**: Converts `2024/01/15`, `2024-01-15` or `2024.1.15` to the PGN format `YYYY.MM.DD`
- **Whitespace**: Trims leading/trailing spaces from tag values
- **Control characters**: Removes non-printable characters from tags

#### Castling Rights in a FEN Tag

Some programs write a `FEN` tag without castling rights, although the players castle later. `--addfencastling` adds the rights if the tag has none, for each king and rook on the squares of the usual start position:

```bash
pgn-extract --addfencastling games.pgn
```

### Combining Options

Use `--fixable` with `--strict` to fix what can be fixed, then validate:

```bash
# Fix issues, then only output valid games
pgn-extract --fixable --strict games.pgn
```

Use `--fixable` with `--validate` for maximum cleanup:

```bash
# Fix tags and skip games with illegal moves
pgn-extract --fixable --validate games.pgn
```

### Example Workflow: Database Cleanup

```bash
# Step 1: See which games have problems
pgn-extract -r dirty.pgn
# Output: "dirty.pgn: game at line 11: illegal move at ply 3: Ke3"

# Step 2: Fix what can be fixed
pgn-extract --fixable --strict -o clean.pgn dirty.pgn

# Step 3: Validate moves too
pgn-extract --fixable --validate -o verified.pgn dirty.pgn
```

---

## Command Reference

### Output Options

| Flag | Description |
|------|-------------|
| `-o <file>` | Write output to file (default: stdout) |
| `-a` | Append to the output file or split files instead of overwriting (not with `-J`) |
| `-7` | Output only Seven Tag Roster |
| `--notags` | Don't output any tags |
| `--detag <tag>` | Don't output this tag (repeat the option for more tags) |
| `-R <file>` | Output first the tags in this file, in its order (one tag name per line). Repeat the option for more files |
| `--xroster` | Output only the tags in the `-R` file |
| `-w <n>` | Maximum line length (default: 80) |
| `-W <format>` | Output format: san, lalg, halg, elalg, xlalg, xolalg, xlalgc, xolalgc, uci, epd, fen, cm or source. See [Move Notation Formats](#move-notation-formats) |
| `-J` | Output in JSON format |
| `-# <n>` | Split output into files of n games each. A second number, such as `-# 250,100`, is the number of the first file |
| `--splitpattern <pattern>` | File names for `-#`: `%s` is the base name and `%d` the file number (default: `%s_%d.pgn`) |
| `-E <level>` | Split output by the first characters of the ECO code: 1 (A-E), 2 (A0-E9), 3 (A00-E99), or 4 to 10 for longer codes such as `B12j1` |
| `--eco-max-handles <n>` | Number of files that `-E` keeps open at the same time (default: 128) |
| `-l <file>` | Write the messages about games and the number of games to this file |
| `-L <file>` | Append the messages about games and the number of games to this file |
| `-r` | Report parse errors and illegal moves, with no game output |

### Content Options

| Flag | Description |
|------|-------------|
| `-C` | Don't output comments |
| `-N` | Don't output NAGs |
| `-V` | Don't output variations. The comments after a variation stay |
| `--noresults` | Don't output results in moves |
| `--noclocks` | Strip clock annotations (`[%clk ...]`) from comments |
| `--nomovenumbers` | Don't output move numbers |
| `--nochecks` | Don't output check and mate signs (`+` and `#`) |
| `--commentlines` | Write each comment on its own line |
| `--linenumbers <marker>` | Add a comment with the first and the last line of the game in its input file, such as `{marker:1:20}` |
| `--lichesscommentfix` | Move the comments at the start of a variation behind its first move, because studies on lichess.org lose them |
| `--plycount` | Add PlyCount tag to games |
| `--totalplycount` | Add a TotalPlyCount tag with the number of half-moves, also of those in variations |
| `--addelotags <file>` | Add WhiteElo and BlackElo tags. Each line of the file has a player name, a tab and a rating |
| `--addfideidtags <file>` | Add WhiteFideId and BlackFideId tags. Each line of the file has a player name, a tab and a FIDE number |
| `--addhashcode` | Add HashCode tag to games |
| `-F` | Add the FEN of the final position as a comment (`finalFEN` field with `-J`). `-F=TEXT` replaces the comments that have this text by the FEN of their position |
| `--fencomments` | Add the FEN after each move as a comment (`fen` field with `-J`) |
| `--fencommentformat <text>` | Form of the comments of `-F` and `--fencomments`. `%s` stands for the FEN and `%%` for a percent sign |
| `--evaluation` | Add a simple evaluation after each move as a comment (`evaluation` field with `-J`) |
| `--hashcomments` | Add the position hash after each move as a comment (`hash` field with `-J`) |
| `--nofauxep` | Leave out the en passant square of a FEN if no pawn can capture there |
| `--fixresulttags` | Correct a Result tag that disagrees with checkmate, stalemate or insufficient material on the board, or with the result after the moves |
| `--fixtagstrings` | Fix malformed tag strings |
| `--splitvariants` | Output each variation as a separate game. With a depth, such as `--splitvariants 1`, only the variations to this depth |
| `--chess960` | Write castling as in Chess960. In `-W uci` the king moves to its own rook, which Chess960 games have without the option. A FEN names the files of the rooks, such as `HAha` |

### Shortening Games

| Flag | Description |
|------|-------------|
| `--dropply <n>` | Leave out the first n half-moves. A negative number keeps only the last half-moves: `--dropply -1` keeps the last one, and `--dropply -100` the last 100, or the complete game if it is shorter |
| `--startply <n>` | Start at half-move n |
| `--dropbefore <text>` | Leave out the moves before the first move whose comment contains this text |
| `--plylimit <n>` | Output only the first n half-moves (after `--dropply`, `--startply` or `--dropbefore`) |
| `--quiescent <n>` | With `--plylimit`, continue until n half-moves in sequence have no capture, check or promotion |

If a game loses its first moves, its `FEN` tag has the new start position. The program also corrects the `PlyCount`, `TotalPlyCount` and `HashCode` tags of a game that loses moves.

### Validation Options

| Flag | Description |
|------|-------------|
| `--strict` | Only output games that parse without errors (all 7 required tags present) |
| `--validate` | Verify all moves are legal, skip games with illegal moves |
| `--allownullmoves` | Accept null moves (`--`) in the main line, not only in variations |
| `--keepbroken` | End a game before its first illegal move, and put the moves from there on in a comment (not with `--validate`) |
| `--nobadresults` | Leave out games with a `Result` tag that differs from the result after the moves |
| `--fixable` | Fix common issues (missing tags, result and date formats, spaces and control characters in tags) |
| `--addfencastling` | Add castling rights to a `FEN` tag that has none, for each king and rook on its usual start square |

### Filtering Options

| Flag | Description |
|------|-------------|
| `-t <file>` | Tag criteria file. Repeat the option for more files |
| `-p <name>` | Filter by player (either color). Repeat this option and the `-T` options for more values, of which one must match |
| `-Tp <name>` | Same as `-p` |
| `-Tw <name>` | Filter by White player |
| `-Tb <name>` | Filter by Black player |
| `-Ta <name>` | Filter by annotator |
| `-Td <date>` | Filter by the start of the date, such as `1972.07`, or by a limit, such as `b1972` (before) or `a1972` (after) |
| `-Te <code>` | Filter by ECO code prefix |
| `-Tr <result>` | Filter by result: `1-0`, `0-1` or `1/2` |
| `-Th <code>` | Filter by the start of the `HashCode` tag that `--addhashcode` writes |
| `-Tt <text>` | Filter by the start of the `TimeControl` tag, such as `300+` |
| `--tagsubstr` | Match any part of the tag values in the `-t` file, not only the start |
| `-S` | Also match names that sound the same (Soundex): players, annotators, and in the `-t` file also events and sites |
| `-n` | Negate match (output non-matching games) |
| `--stopafter <n>` | Stop after outputting n games |
| `--selectonly <list>` | Output only the matched games with these numbers, for example `1:10,15` for the first ten and the 15th |
| `--skipmatching <list>` | Don't output the matched games with these numbers |
| `--firstgame <n>` | Start with game n of the input. The games before it do not match |
| `--gamelimit <n>` | Read only the first n games of the input (default: 0, no limit) |
| `--nonmatching <file>` | Write the games that do not match to this file, or to the standard output for the name `stdout` |
| `--suppressmatched` | Don't output the games that match |

### Position Filters

| Flag | Description |
|------|-------------|
| `-Tf <fen>` | Games with this position. It can have [wildcards](#wildcards) |
| `--fenpattern <fen>` | Same as `-Tf` |
| `--fenpatterni <fen>` | Games with this position, or with the position with exchanged colors |
| `-H <code>` | Games with the position that has this Polyglot hash code |
| `-x <file>` | Games with one of the positions in this file: a FEN, or the moves to the position. Repeat the option for more files |
| `--wtm` | Match a position only if White has the move |
| `--btm` | Match a position only if Black has the move |
| `--matchplylimit <n>` | Look for positions only in the first n half-moves (default: 0, no limit) |
| `--matchstartply <n>` | Look for positions only from half-move n on. The start position of a game belongs to its first half-move |
| `--markmatches <text>` | Add this comment at the position that matches. `FEN` stands for the FEN of the position |
| `--addlabeltag` | Add a `MatchLabel` tag with the label of the position in the `-t` file |

### Game Length Filters

| Flag | Description |
|------|-------------|
| `--minply <n>` | Minimum ply count (half-moves) |
| `--maxply <n>` | Maximum ply count |
| `--minmoves <n>` | Minimum move count |
| `--maxmoves <n>` | Maximum move count |
| `--exactply <n>` | Exact ply count. 0 finds the games without moves |
| `--exactmoves <n>` | Exact move count |
| `--plyrange <min-max>` | Ply count in a range, for example `20-40`. With 0 as maximum, there is no upper limit |
| `--moverange <min-max>` | Move count in a range |

### Game Feature Filters

| Flag | Description |
|------|-------------|
| `--checkmate` | Only games ending in checkmate |
| `--stalemate` | Only games ending in stalemate |
| `--insufficient` | Games that end without sufficient material for checkmate |
| `--fifty` | Games with 50-move rule draw potential |
| `--75` | Games with 75 moves without a capture or pawn move (an automatic draw) |
| `--repetition` | Games with threefold repetition |
| `--repetition5` | Games with fivefold repetition (an automatic draw) |
| `--underpromotion` | Games with underpromotion |
| `--commented` | Only games with comments |
| `--higherratedwinner` | Higher-rated player won |
| `--lowerratedwinner` | Lower-rated player won (upset) |
| `--odds` | Games in which the two sides start with different material |
| `--onlysetuptags` | Only games with a `SetUp` tag, which each game with a `FEN` tag has |
| `--nosetuptags` | Only games without a `SetUp` tag |
| `--deletesamesetup` | Leave out games with the start position of an earlier game |

### Material Matching

| Flag | Description |
|------|-------------|
| `-z <pattern>` | Minimum material that a position must have (e.g., "QQ:q"), or a file with descriptions as in `--materialz` |
| `-y <pattern>` | Exact material match (e.g., "KQR:kqr"), or a file with descriptions as in `--materialy` |
| `--materialz <text>` | Games with this material for the two sides, such as `"RP* RP*"`. See [material descriptions](#material-descriptions) |
| `--materialy <text>` | Same as `--materialz`, but the first pieces are the white ones |
| `--addmatchtag` | Add a `MaterialMatch` tag with the side that has the first pieces: `White` or `Black` |
| `--piececount <n>` | Games with a position that has exactly n pieces, with pawns and kings |

### Variation Matching

| Flag | Description |
|------|-------------|
| `-v <file>` | Match games that start with a move sequence from file, in any move order. Repeat the option for more files |
| `-P` | Match the `-v` move sequences only in the given move order |
| `--vanywhere` | Match the `-v` move sequences at any point in the game |

### CQL Options

| Flag | Description |
|------|-------------|
| `--cql <query>` | CQL query string |
| `--cql-file <file>` | File containing CQL query |

### Duplicate Detection

| Flag | Description |
|------|-------------|
| `-D` | Suppress duplicate games |
| `-d <file>` | Write duplicates to file. If the program reads more than one file, comments name the file of the game and the file with the first copy |
| `-U` | Output only duplicate games |
| `-c <file>` | Check against games in file (don't output those). The file is a PGN file, or a list of PGN files with one name on each line. Repeat the option for more files |
| `--fuzzydepth <n>` | Two games are duplicates if they have the same position after n half-moves, or the same last position for 0 (with `-D`, `-d`, `-U` or `-c`) |
| `--duplicate-capacity <n>` | Remember at most n different games, to limit the memory (default: 0, no limit). The program does not find duplicates of the other games |
| `-Z` | No effect. In the C version, the table of the games is then in a file. Here it always stays in memory |

### ECO Classification

| Flag | Description |
|------|-------------|
| `-e <file>` | ECO classification file (PGN format) |

### Performance Options

| Flag | Description |
|------|-------------|
| `--workers N` | Number of parallel worker threads (0 = auto-detect based on CPU cores, default: 0) |

### Other Options

| Flag | Description |
|------|-------------|
| `-f <file>` | Read the PGN files in this list, one file name per line. Repeat the option for more lists |
| `-A <file>` | Read [options from this file](#options-in-a-file). It can also have [the format of the C version](#argument-files). Repeat the option for more files |
| `--nestedcomments` | Read comments that contain other comments, such as `{a {b} c}` |
| `-s` | Silent mode (no statistics) |
| `--summary` | Print the number of games at the end, also with `-s` or `-r` |
| `-h` | Show help |
| `--version` | Show version |

### Long Names

These options have a second name, as in the C version:

| Flag | Description |
|------|-------------|
| `-M` | Same as `--checkmate` |
| `--50` | Same as `--fifty` |
| `--append <file>` | Same as `-a -o <file>` |
| `--checkfile <file>` | Same as `-c` |
| `--duplicates <file>` | Same as `-d` |
| `--help` | Same as `-h` |
| `--json` | Same as `-J` |
| `--linelength <n>` | Same as `-w` |
| `--nocomments` | Same as `-C` |
| `--noduplicates` | Same as `-D` |
| `--nonags` | Same as `-N` |
| `--nounique` | Same as `-U` |
| `--novars` | Same as `-V` |
| `--output <file>` | Same as `-o` |
| `--quiet` | Same as `-s` |
| `--seven` | Same as `-7` |
| `--seventyfive` | Same as `--75` |

---

## Commands of the C Version

This program has the options of the C version 26-08, but its commands are not always the same.

### Values of Options

A value follows its option after a blank or after `=`, such as `-w 100` or `-w=100`. In the C version, the value follows a letter directly, such as `-w100`. This program does not know an option `-w100`, so it stops with a message.

### Different Names

Some letters have another meaning here. Use these options instead:

| Purpose | C version | This program |
|---------|-----------|--------------|
| Append the games to a file | `-aout.pgn` | `--append out.pgn` |
| Exact, lowest and highest number of moves | `-b20`, `-bl20`, `-bu20` | `--exactmoves 20`, `--minmoves 20`, `--maxmoves 20` |
| Exact, lowest and highest number of half-moves | `-p40`, `-pl40`, `-pu40` | `--exactply 40`, `--minply 40`, `--maxply 40` |
| File for the games that do not match | `-nothers.pgn` | `--nonmatching others.pgn` |
| Look for positions from a half-move on | `--startply 20` | `--matchstartply 20` |
| ECO file with the usual name | `-e` | `-e eco.pgn` |
| FEN after a move with this text in a comment | `-Fcenter` | `-F=center` |
| Moves with the text of the input | `-W` | `-W source` |

### Argument Files

`-A` also reads the argument files of the C version. If the first option in the file has a colon before it, the program reads all options in the file as the C version does, with their meaning in the table above:

```
% Games that Tal won with White in the Caro-Kann Defense
:-t
White "Tal"
Result "1-0"
:-x
e4 c6 d4 d5 exd5 cxd5
:-otalwins.pgn
:caro.pgn
```

Each option and each input file has its own line, which starts with a colon. The lines without a colon after `-t`, `-v`, `-x`, `-y`, `-z` or `-R` are what the file of this option would have.

### Other Differences

| Subject | C version | This program |
|---------|-----------|--------------|
| Tags after the first seven | In an order of its own | In alphabetical order |
| Longest line without `-w` | 75 characters | 80 characters |
| Comments | `{ text }` | `{text}` |
| `-W lalg`, `halg`, `elalg` | Castling is `e1g1`, a promotion is `e7e8Q`, and there are check signs | Castling is `O-O`, a promotion is `e7e8=Q`, and there are no check signs. `halg` has an `x` for a capture |
| `-W uci` | Moves without numbers, comments and variations | `-C -N -V --nomovenumbers` leaves them out |
| `-W fen` | Also the tags | Only the positions |
| `-W epd` | Names, event and result after each position | Only the positions |
| `--addhashcode` | 8 characters | 16 characters of another code |
| `--plylimit` | A shortened game ends with `*` | A shortened game keeps its result |
| `--startply 20` | Also limits `--repetition`, `--fifty`, `--underpromotion` and `--fuzzydepth` | `--matchstartply 20` limits only the search for positions with a FEN, moves or a hash code |
| Split files | `1.pgn`, or `B12.pgn` with `-E` | `output_1.pgn`, or `output_B12.pgn` with `-E`. The first part is the name of the `-o` file |
| `-l`, `-L` | The log also has the name of each file and game | The log has only messages and the number of games |

---

## Examples

### Extract a Player's Games

Get all of Bobby Fischer's games as White where he won:

```bash
pgn-extract -Tw "Fischer" -Tr "1-0" -o fischer-wins.pgn megabase.pgn
```

### Clean Up a PGN File

Remove comments, variations, and duplicates:

```bash
pgn-extract -C -V -D games.pgn > clean.pgn
```

### Remove Clock Annotations

Clean up online games by removing clock annotations while keeping other comments:

```bash
# Remove only clock annotations
pgn-extract --noclocks games.pgn

# Clean lichess/chess.com games
pgn-extract --noclocks -o clean.pgn lichess-games.pgn
```

### Process Large Databases

Use parallel processing to speed up large database operations:

```bash
# Auto-detect CPU cores (default behavior)
pgn-extract -D -o unique.pgn megabase.pgn

# Explicitly use 8 workers
pgn-extract --workers 8 -D -o unique.pgn megabase.pgn

# Use one thread to leave the other CPU cores free
pgn-extract --workers 1 games.pgn
```

### Convert to UCI Format

For use with chess engines:

```bash
pgn-extract -W uci --notags games.pgn
```

### Find Tactical Patterns

Games with a knight that forks the king and another piece:

```bash
pgn-extract --cql 'flipcolor { fork & N -> k }' games.pgn
```

### Process Tournament Results

Extract decisive games from a tournament:

```bash
pgn-extract -Tr "1-0" -o white-wins.pgn tournament.pgn
pgn-extract -Tr "0-1" -o black-wins.pgn tournament.pgn
pgn-extract -Tr "1/2-1/2" -o draws.pgn tournament.pgn
```

### Create a Checkmate Collection

Find all back-rank mates:

```bash
pgn-extract --cql 'backrankmate' -o back-rank-mates.pgn games.pgn
```

### Combine Multiple Databases

Merge files and remove duplicates:

```bash
pgn-extract -D -o combined.pgn db1.pgn db2.pgn db3.pgn
```

### Export for Analysis

Create JSON output for processing with other tools:

```bash
pgn-extract -J -p "Carlsen" games.pgn > carlsen.json
```

### Find Opening Transpositions

Search for games reaching the King's Indian setup:

```bash
pgn-extract --cql 'pd6 pg6 bg7 nf6' games.pgn
```

### Find Upsets

Games where the lower-rated player won:

```bash
pgn-extract --lowerratedwinner -o upsets.pgn tournament.pgn
```

### Endgame Study

Find exact queen endgames without pawns (only K+Q vs K+Q):

```bash
pgn-extract -y "KQ:kq" -o queen-endgames.pgn games.pgn
```

Find exact rook endgames (only K+R vs K+R):

```bash
pgn-extract -y "KR:kr" -o pure-rook-endings.pgn games.pgn
```

### Find Similar Names

Use Soundex to find players with similar-sounding names. It compares each part of the name, so a surname also matches "Surname, First name":

```bash
# Find both "Fischer" and "Fisher"
pgn-extract -S -p "Fischer" games.pgn
```

### Split Large Database

Divide a database into manageable chunks:

```bash
# Split into files of 500 games each
pgn-extract -# 500 -o output.pgn megabase.pgn
```

### Sample Games

Get a quick sample of games:

```bash
# First 10 games matching criteria
pgn-extract --stopafter 10 --checkmate games.pgn
```

### Add Analysis Annotations

Add the FEN and a simple evaluation after each move:

```bash
pgn-extract --fencomments --evaluation games.pgn > annotated.pgn
```

### Report Errors

Find parse errors and illegal moves without outputting games:

```bash
pgn-extract -r games.pgn
```

### Exclude Known Games

Filter out games already in your database:

```bash
pgn-extract -c existing.pgn -o truly-new.pgn new-games.pgn
```

---

## Tips and Best Practices

### Performance

- The program reads and processes games in parallel on multiple CPU cores by default. For example, 26,000 games with 68 MB take about 0.3 seconds on a computer with 18 cores
- Use `--workers N` to control parallelism (0 = auto-detect, which is the default). `--workers 1` does all work in one thread
- The output order is the input order for every number of workers
- Process files in batches rather than one at a time when doing duplicate detection
- Use `-s` (silent mode) when processing large files to avoid output overhead
- Some CQL filters need much more time than others: see [Speed](CQL.md#speed) in the CQL guide

### Combining with Unix Tools

pgn-extract works well with standard Unix tools:

```bash
# Count games matching criteria
pgn-extract -s -p "Kasparov" games.pgn | grep -c "^\[Event"

# Extract just the results
pgn-extract -7 games.pgn | grep "Result"

# Process files in parallel
ls *.pgn | xargs -P 4 -I {} pgn-extract --checkmate {}
```

### Exit Status

The program returns 0 on success. It returns 1 if an option is invalid, if a line of a tag, variation or position file is incorrect, or if it cannot read an input file or write an output file. If one input file fails, the program still processes the other files.

### Common Workflows

**Building a training database:**

```bash
# Get decisive games from strong players
pgn-extract -D \
  --cql 'elo white > 2600 elo black > 2600' \
  -Tr "1-0" -o training.pgn megabase.pgn
```

**Preparing for opening study:**

```bash
# Extract Sicilian Najdorf games
pgn-extract -Te "B90" -e eco.pgn -o najdorf.pgn games.pgn
```

**Quality control:**

```bash
# Find potentially problematic games (ended in mate but result is draw)
pgn-extract --checkmate -Tr "1/2-1/2" suspicious.pgn
```

---

## Development

This project uses [just](https://github.com/casey/just) as a command runner for common development tasks.

### Quick Reference

```bash
just --list         # Show all available commands
just build          # Build the binary
just test           # Run all tests
just test-race      # Run tests with race detector
just test-coverage  # Generate HTML coverage report
just check          # Format, lint, and test
just run -h         # Build and run with arguments
```

### Build Commands

| Command | Description |
|---------|-------------|
| `just build` | Build binary to `./pgn-extract` |
| `just build-release` | Build optimized release binary |
| `just install` | Install to `$GOPATH/bin` |
| `just clean` | Remove build artifacts |

### Test Commands

| Command | Description |
|---------|-------------|
| `just test` | Run all tests |
| `just test-verbose` | Run tests with verbose output |
| `just test-race` | Run with race detector |
| `just test-coverage` | Generate HTML coverage report |
| `just test-golden` | Run golden tests only |
| `just test-cql` | Run CQL tests only |
| `just test-pkg <pkg>` | Run tests for specific package |
| `just test-run <name>` | Run specific test by name |

### Development Commands

| Command | Description |
|---------|-------------|
| `just fmt` | Format all Go code |
| `just lint` | Run go vet |
| `just check` | Format, lint, and test |
| `just watch` | Rebuild on file changes (requires watchexec) |
| `just bench` | Run benchmarks |
| `just loc` | Count lines of code |

---

## See Also

- [CQL Documentation](CQL.md) - Complete Chess Query Language reference
- [pgn-extract](https://www.cs.kent.ac.uk/people/staff/djb/pgn-extract/) - Original C implementation by David J. Barnes
- [PGN Specification](https://www.thechessdrum.net/PGN_Reference.txt) - Official PGN format standard
