---
name: pgn-extract
description: Run the pgn-extract program on PGN chess files. Use when the user wants to find games by player, result, opening or position, convert games to UCI, FEN or JSON, remove duplicate games, add ECO codes, split a PGN file, or check games for illegal moves.
---

# pgn-extract

## Run

1. Run `pgn-extract` from any folder. If the shell does not find it, or the source code changed after the last installation, run `go install ./cmd/pgn-extract` from the repository root.

   The paths `docs/` and `testdata/` in this skill start at the repository root. To find the root from another folder, run `realpath "<base directory of this skill>/../../.."`.

2. Write to a new file with `-o`. The program refuses to write to a file that it also reads.
3. Read the count on stderr, for example `16 game(s) matched out of 34.` The task is complete when the exit status is 0 and the count agrees with the request. A count of 0, or of all games, usually means that a filter is wrong. `-s` hides the count and the reports about skipped games.

## Commands

```bash
pgn-extract -Tw Fischer -Tr 1-0 -o wins.pgn games.pgn           # White player and result
pgn-extract -e testdata/eco.pgn -Te B9 -o najdorf.pgn games.pgn # opening, by ECO prefix
pgn-extract --cql 'mate N -> k' -o out.pgn games.pgn            # position
pgn-extract -D -d dups.pgn -o unique.pgn a.pgn b.pgn            # remove duplicates
pgn-extract -D -c have.pgn -o new.pgn games.pgn                 # games that are not in have.pgn
pgn-extract -D -c have.pgn -a -o have.pgn games.pgn             # add those games to have.pgn
pgn-extract -J -o games.json games.pgn                          # JSON
pgn-extract -s -W uci -nomovenumbers -notags -C -N -V -w 100000 games.pgn # UCI moves and the result, one line for each game
pgn-extract -# 100 -o part.pgn games.pgn                        # part_1.pgn, part_2.pgn, ...
pgn-extract -r games.pgn                                        # report illegal moves, write no games
pgn-extract -validate -o clean.pgn games.pgn                    # drop games with illegal moves
pgn-extract -keepbroken -o clean.pgn games.pgn                  # end these games before the illegal move
```

For other options, run `pgn-extract -h`. For details of an option, search `docs/README.md`. Commands for the C version of pgn-extract need changes: a value follows after a blank (`-w 100`, not `-w100`), and `-p`, `-n` and `-a` have another meaning. See "Commands of the C Version" in that file.

## Filters

- A game must match all filters. `-n` gives the games that do not match the full set.
- `-p`, `-Tw`, `-Tb` and `-Ta` (annotator) match part of a name and ignore case. `-S` matches names that sound the same.
- `-Td 1972.07` matches the start of the date, `-Td b1972` the dates before, and `-Td a1972` the dates after 1 January 1972.
- Repeat `-p` or a `-T` option for more values, of which one must match, for example `-Tr 1-0 -Tr 0-1`.
- `-Te` reads the `ECO` tag. If the games have no `ECO` tag, add `-e testdata/eco.pgn`.
- `-Tf` needs only the pieces of a FEN. They can have wildcards: `-Tf '*/*/*/*/???PP*/*/*/*'` finds white pawns on d4 and e4 (`?` any square, `*` any number of squares, `!` any piece, `_` an empty square, `[BN]` one of these). Add `-wtm` or `-btm` for the side to move, and `-markmatches here` to mark the position with a comment.
- `-x file` finds the position after the moves on a line of the file, with any move order. `-v file` compares the text of the moves. Its lines can have `*` for any move, `Nf3|c3` for one of two moves, and `!Nf3` for any other move.
- `--materialz 'RP* RP*'` finds endgames in which each side has one rook, any number of pawns and nothing else. After a letter, `2` means exactly two, `+` at least one, `*` any number, and `=` as many as the other side. `L` is a bishop or a knight. `-y 'KRP:kr'` finds exactly these pieces, with the white ones first.
- `-t file` reads one criterion on each line: `Tag "value"` (the start of the tag value), `Tag = "value"` (the full value), `Tag >= "value"` (also `>`, `<`, `<=`, `!=`), or `Tag ~ "regex"` (case-sensitive). For any part of a value, add `-tagsubstr`. If one tag has several values, one of them is sufficient. `Player "value"` means White or Black, `Elo >= "2700"` the rating of one of them, and `EloDiff < "50"` the difference. `TimeControl >= "600"` compares seconds.
- Two games are duplicates when they have the same start position and the same moves. Tags do not matter. `--fuzzydepth 20` compares only the position after 20 half-moves, and `--fuzzydepth 0` only the last position.
- `-c` also reads a text file with the names of PGN files, one on each line.

## Position queries (CQL)

Read `docs/CQL.md` before you write a query that is not a small change to one of these:

```text
Kg1 kc8                               kings on g1 and c8 in the same position
not [QBNqbn]                          only rooks, pawns and kings
power A > power a                     White has more material
player "Fischer" year >= 1970         tags
B[x]ph7(check)                        a white bishop takes a pawn on h7 with check
flipcolor { fork & N -> k }           a knight forks the king and another piece, for both colors
legal --(mate) not --(mate)           a player misses a mate in one
currentmove Q-- sacrifice >= 5        a queen sacrifice by White
```

- Capital letters are White pieces. Small letters are Black pieces. `A` is any white piece, `a` any black one.
- A game matches when **one position** in it matches. Thus `not check` matches almost all games. For games without a check, use `-n --cql check`.
- `P--e4` looks at the next move, and `currentmove P--e4` at the last one. A move has no spaces between its parts.
- `player` is case-sensitive, but `-p` is not.
- Put the query in single quotes in the shell.

## Output

- `-r` exits with status 0 when it finds illegal moves, so read its text. Do not add `-s`.
- `-strict` also drops games that lack one of the seven standard tags.
- `-J` ignores `-W`, because JSON contains SAN and UCI. `-J` does not accept `-a`.
- `-W fen` and `-W epd` write one position on each line, without tags.
- `--addelotags FILE` and `--addfideidtags FILE` add ratings and FIDE numbers. Each line of the file has a player name, a tab and a value.
- `--splitvariants` writes each variation as a separate game, and `--splitvariants 1` only the variations of the main line. `--dropply -1` writes only the last half-move of each game.
- `--linenumbers MARK` adds the comment `{MARK:1:20}`, with the first and the last line of a game in its input file.
- `-F` adds the FEN of the final position as a comment. `--fencomments` and `--evaluation` add the FEN and a simple evaluation (pieces and legal moves, no engine) after each move.
- `-W xlalg` shows captures and en passant (`Nf6xd5`, `e5xd6ep`). `-W xlalgc` also names the captured piece (`Bb4xNc3`), but the program cannot read that format again.
- For other piece letters, add six letters for a pawn, knight, bishop, rook, queen and king to `san`: `-W sanBSLTDK` gives `Sf3`.
