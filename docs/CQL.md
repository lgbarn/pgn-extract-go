# CQL: Chess Query Language

CQL (Chess Query Language) finds games by what happens on the board. You describe a position, a move, or a series of moves, and the program writes the games that contain it.

Gady Costeff and Lewis Stiller created CQL. pgn-extract reads the language of [CQL 6.2](https://gadycosteff.com/cql/) and adds [filters of its own](#more-filters), for example for forks, hanging pieces, missed mates, and clock times. This guide describes all of them.

## Table of Contents

- [Quick Start](#quick-start)
- [Queries to Start With](#queries-to-start-with)
- [Pieces and Squares](#pieces-and-squares)
- [Combining Filters](#combining-filters)
- [Numbers and Comparisons](#numbers-and-comparisons)
- [The Position](#the-position)
- [Attacks and Lines](#attacks-and-lines)
- [Moves](#moves)
- [Other Positions of the Game](#other-positions-of-the-game)
- [Series of Moves](#series-of-moves)
- [Transformations](#transformations)
- [Tags, Comments, and Text](#tags-comments-and-text)
- [More Filters](#more-filters)
- [Variables, Functions, and Loops](#variables-functions-and-loops)
- [Comments, Messages, and Sorting](#comments-messages-and-sorting)
- [Query Files](#query-files)
- [Longer Examples](#longer-examples)
- [Older Forms](#older-forms)
- [Differences from the Official Program](#differences-from-the-official-program)
- [Errors](#errors)
- [Speed](#speed)
- [Sources](#sources)

---

## Quick Start

```bash
# Games that end in checkmate
pgn-extract --cql 'mate' games.pgn

# Games with the white king on g1 and the black king on c8 in the same position
pgn-extract --cql 'Kg1 kc8' games.pgn

# Games in which a white knight forks the king and another piece
pgn-extract --cql 'fork & N -> k' -o forks.pgn games.pgn

# A query in a file
pgn-extract --cql-file query.cql games.pgn
```

Put the query in single quotes, so that the shell does not change it. Capital letters are white pieces, and small letters are black pieces.

### How a Query Works

1. The program plays through each game and looks at each position, from the initial one to the last one. A game matches if **at least one position** matches.
2. A query is a list of **filters**, such as `mate` or `Kg1`. A position matches if **all** the filters match in this position.
3. A query looks at the main line only. To include the variations, start the query with `cql(variations)`.

Because of the first rule, `not check` finds almost all games: one position without a check is enough. To find the games that have no check at all, use the option `-n`, which gives the games that do not match:

```bash
pgn-extract -n --cql 'check' games.pgn
```

### Values

Many filters also have a value, which other filters can use:

- A **set of squares**: the value of `R` is the set of the squares with a white rook.
- A **number**: the value of `#R` is the number of white rooks.
- A **position**: the value of `child` is the next position of the game.
- A **text**: the value of `player white` is the name of the player.

`#R == 2 player white == "Tal, Mihail"` compares two of these values.

---

## Queries to Start With

| Games in which... | Query |
|---|---|
| the game ends in checkmate | `mate` |
| there is a smothered mate | `smotheredmate` |
| a player misses a mate in one | `legal --(mate) not --(mate)` |
| a white bishop takes a pawn on h7 with check | `B[x]ph7(check)` |
| White sacrifices the queen for at least five points | `currentmove Q-- sacrifice >= 5` |
| both kings castled, on opposite sides | `oppositecastling` |
| a pawn becomes a knight, a bishop, or a rook | `--=[NBR]` |
| a pawn takes another one en passant | `enpassant` |
| White was five points of material behind and won | `result 1-0 power a - power A >= 5` |
| each side has one rook, and all other pieces are pawns | `R == 1 r == 1 not [QBNqbn]` |
| only bishops of opposite colors and pawns are left | `oppositebishops not [QRNqrn]` |
| the white king goes to the other half while both queens are on the board | `Ka-h5-8 Q q` |
| a position occurs for the third time | `repetition >= 3` |
| White has less than 10 seconds left | `clock white < 10` |
| a move loses three pawns or more, by the evaluations in the comments | `evalloss >= 300` |
| both ratings are above 2600 | `elo white > 2600 elo black > 2600` |

To find the same thing for the other color too, put the query into `flipcolor { }`. For example, `flipcolor {B[x]ph7(check)}` also finds a black bishop that takes on h2.

---

## Pieces and Squares

A **designator** is a short text for pieces, for squares, or for pieces on squares.

| Designator | Meaning |
|---|---|
| `K` `Q` `R` `B` `N` `P` | white king, queen, rook, bishop, knight, pawn |
| `k` `q` `r` `b` `n` `p` | the same black pieces |
| `A`, `a` | any white piece, any black piece |
| `_` | an empty square |
| `[RQ]`, `[Rr]` | a white rook or queen, a rook of one of the colors |
| `e4` | the square e4 |
| `a-h1`, `e1-8`, `c-f3-6` | the first rank, the e-file, the 16 squares in the center |
| `[a1,h8]`, `[f1-8,h1-8]` | the squares of a list |
| `.` | all squares |
| `Kg1`, `Pa-h5`, `[Rr]d1-8` | a white king on g1, a white pawn on the fifth rank, a rook on the d-file |

A designator matches if at least one square fits it. Its value is the set of all squares that fit: in the initial position, the value of `N` is b1 and g1.

These operators make new sets:

| Operator | Meaning | Query |
|---|---|---|
| `&` | the squares that are in both sets | `R & a1-8` |
| `\|` | the squares that are in at least one set | `N \| B` |
| `~` | the squares that are not in the set | `P & ~a-h2` |
| `[]` | the empty set | `R & openfiles == []` |
| `in` | the first set is a part of the second one | `P in a-h2-3` |
| `#` | the number of squares in the set | `#P <= 3` |

A filter with an empty set as its value does not match. Thus `R & a1-8` matches only if there is a white rook on the a-file.

A designator can also use the chess symbols of Unicode, U+2654 to U+265F.

### Each Piece or Square of a Set

`piece x in S F` looks at the pieces on the squares of the set S one after the other. For each piece, it gives it the name `x` and tests the filter F. `square x in S F` does the same for all squares of S, also for the empty ones.

| Filter | Matches if | Value |
|---|---|---|
| `piece x in S F` | F matches for at least one piece | the squares of the pieces for which F matches |
| `piece all x in S F` | F matches for all pieces | none |
| `square x in S F` | F matches for at least one square | these squares |
| `square all x in S F` | F matches for all squares | none |

```cql
// One knight attacks the king and the queen
piece x in N { x -> k  x -> q }
```

```cql
// Each black pawn is on a light square
#p >= 4
square all s in p light s
```

---

## Combining Filters

| Form | Matches if |
|---|---|
| `F G` | F and G match |
| `F or G` | at least one of them matches |
| `F and G` | both match, the same as `F G` |
| `not F` | F does not match |
| `{F G H}` | all filters in the braces match; the value is the value of the last one |
| `(F)` | F matches; the parentheses contain exactly one filter |
| `if F then G else H` | F and G match, or F does not match and H does; you can leave out `then`, and without `else H`, the filter also matches if F does not |

`not` belongs to the next filter only, and comes before `and` and `or`. Thus `not Ra1 or Kg1` means the same as `(not Ra1) or Kg1`. Use braces if you are not sure.

```cql
// Mate by a knight or a pawn, for both colors
flipcolor {
  mate
  [NP] -> k
}
```

---

## Numbers and Comparisons

The comparisons are `<`, `<=`, `>`, `>=`, `==` (equal), and `!=` (not equal). `4 <= #P < 7` tests two limits at once.

If you compare a set with a number, the program compares the number of squares in the set: `P >= 5` is a short form of `#P >= 5`. Between two sets, `==` tests whether they contain the same squares.

| Filter | Value |
|---|---|
| `#S` | the number of squares in the set S, of characters in a text, or of entries in a dictionary |
| `power S` | the material of the pieces on S: pawn 1, knight 3, bishop 3, rook 5, queen 9, king 0 |
| `x + y`, `x - y`, `x * y`, `x / y`, `x % y` | the result of the calculation; `/` gives a whole number, and `%` the remainder |
| `abs x`, `sqrt x` | the value without its sign, the whole part of the square root |
| `min(x y ...)`, `max(x y ...)` | the lowest or the highest of the numbers or texts |
| `true`, `false` | no value; the first always matches, the second never |

```cql
// White has two rooks for a queen, and nobody has another piece
R == 2  Q == 0
r == 0  q == 1
not [BNbn]
```

If a part of a comparison has no value, the comparison does not match. For example, `elo white > 2000` does not match if the rating is not known. The exception is `!=`, which matches when `==` does not.

---

## The Position

| Filter | Matches if |
|---|---|
| `check` | the king of the side to move is in check |
| `mate`, `stalemate` | the game is over by checkmate, or by stalemate |
| `wtm`, `btm` | White is to move, Black is to move |

| Filter | Value |
|---|---|
| `sidetomove` | 1 for White and -1 for Black; you can compare it with `white` and `black` |
| `passedpawns` | the pawns of both colors that have no enemy pawn before them on their file or on the files beside it |
| `isolatedpawns`, `connectedpawns` | the pawns without, or with, a pawn of their side on a file beside them |
| `doubledpawns` | the pawns that share a file with another pawn of their side |
| `light S`, `dark S` | the squares of S with this color |
| `rank S`, `file S` | the number of the rank or the file, 1 to 8, if S has exactly one square |
| `makesquare(f r)`, `makesquare "e4"` | the square on file f and rank r, or with this name |
| `fen` | the position as a FEN text |

`P & passedpawns` gives the white passed pawns. `fen "r1bqkbnr/pppp1ppp/2n5/4p3/4P3/5N2/PPPP1PPP/RNBQKB1R"` matches if the pieces stand like this. In this text, `.` is a square with any content, `A` any white piece, and `a` any black piece.

These filters need a set with exactly one square, for example a piece variable:

| Filter | Value |
|---|---|
| `type s` | 0 for an empty square, then 1 to 6 for pawn, knight, bishop, rook, queen, king |
| `colortype s` | the same, but negative for a black piece |
| `piecename s`, `typename s` | a text: the letter of the piece, such as `k`, or without its color, `K` |
| `pieceid s` | a number that a piece keeps during the whole game, also after a promotion |

The next filters are for patterns that composers of chess problems use. Each of them has the pieces that take part as its value.

| Filter | Matches if |
|---|---|
| `puremate` | it is mate, and each square beside the king is blocked or attacked only once |
| `modelmate` | it is a pure mate with all pieces of the winning side, its king and pawns not counted |
| `idealmate` | it is a pure mate with all pieces of both sides |
| `purestalemate`, `modelstalemate`, `idealstalemate` | it is a stalemate that follows the same rules |

---

## Attacks and Lines

| Filter | Value |
|---|---|
| `S -> T` | the squares of S with a piece that attacks a square of T |
| `T <- S` | the squares of T that a piece on S attacks |
| `S attacks T`, `T attackedby S` | the same, in words |
| `S -> T -> U` | the squares of S with a piece that moves along a line and has first T and then U before it, with nothing else between them |
| `xray(S T U)` | the same line, but the value is the set of the squares of U at its end |
| `pin from S through T to U` | the squares of T with a piece that is pinned to U by a piece on S |
| `between(S T)` | the squares between S and T on a rank, a file, or a diagonal |

An attack does not depend on the side to move, on pins, or on the color of the target. Thus `R -> R` matches if one white rook protects another one. A pawn attacks the squares where it can take.

All parts of `pin` are optional. `pin` alone gives all pieces of both sides that are pinned to their king. The value is the set after the first of the words `from`, `through`, and `to` that you write.

```cql
// A white rook or queen attacks the queen through a knight
[RQ] -> n -> q
```

```cql
// A piece that is pinned to the king and attacked by a pawn
P -> pin through a
```

### Directions

`up`, `down`, `left`, `right`, `northeast`, `northwest`, `southeast`, and `southwest` give the squares in this direction from a set. `vertical`, `horizontal`, `orthogonal`, `diagonal`, and `anydirection` join two, four, or eight of them. White plays up the board, so `up 1 e4` is e5.

A number before the set is the exact distance. Two numbers are the shortest and the longest distance. Without numbers, the distance is 1 to 7. Pieces do not stop a direction.

| Query | Meaning |
|---|---|
| `up 1 P & p` | a black pawn stops a white pawn |
| `#(A -> anydirection 0 1 k) >= 4` | four white pieces attack the king or a square beside it |
| `n & orthogonal 1 3 K` | a black knight is one to three squares from the king on a rank or a file |

`ray(S T U)` matches if squares of these sets are on one line, in this order, with only empty squares between them. A direction can stand before the parenthesis: `ray diagonal (B P k)`. The value is the set of the squares at the end of the line.

---

## Moves

A **move filter** is two hyphens with a set on each side: `P--e4` matches in the position before a white pawn moves to e4. Write it without spaces between its parts.

| Filter | Matches if the next move of the game is |
|---|---|
| `--` | any move, captures included |
| `N--` | a move of a white knight |
| `--e4` | a move to e4 |
| `e2--e4` | a move from e2 to e4 |
| `Q[x]r` | a capture of a black rook by the white queen |
| `P--=Q`, `P--h8=Q` | a promotion to a queen, on any square or on h8 |
| `--=A`, `--=[NBR]` | a promotion to any piece, or to one of these pieces |
| `N--(check)` | a move of a white knight, and the filters in the parentheses match after it |

The program looks at both sets before the move. `K--g1` and `R--f1` both match when White castles, because castling is a move of the king and of the rook.

These words before a move filter change its meaning:

| Filter | Meaning |
|---|---|
| `currentmove N--f3` | the move that led to this position was such a move |
| `legal N--f3` | the side to move can play such a move, whether it did so in the game or not |
| `pseudolegal N--f3` | the same, but the king can be in check after the move |
| `countmoves legal N--` | the number of such moves |

The next filters are about the move that led to the position:

| Filter | Matches if the last move was |
|---|---|
| `castle`, `o-o`, `o-o-o` | castling, castling on the king side, castling on the queen side |
| `enpassant` | an en passant capture |
| `nullmove` | a null move (`--` in the game) |
| `primary`, `secondary` | the main continuation, or the first move of a variation |

`from` and `to` are the squares of the last move, and `enpassantsquare` is the square of the pawn that it captured en passant.

```cql
// The side to move has only one legal move
countmoves legal -- == 1
```

```cql
// A pawn moves to d5 and is taken there at once
P--d5(--[x]d5)
```

The parentheses after a `legal` move can contain any filters, too. They test the position after the move, as if the game had gone on with it. Thus a query can find what a player could have done:

```cql
// A player misses a fork
legal --(fork & to)
not --(fork & to)
```

```cql
// All moves except one allow a mate in one
countmoves legal -- >= 5
countmoves legal --(not legal --(mate)) == 1
```

The older filter `move` says the same with words, in any order: `move from N to e5 capture p`. Its other words are `promote`, `enpassant`, `enpassantsquare`, `castle`, `o-o`, `o-o-o`, `null`, `primary`, `secondary`, `previous` (the last move), `legal`, `pseudolegal`, and `count`. In `move from . to e4`, the value is the set of the squares after the first word.

---

## Other Positions of the Game

| Filter | Value |
|---|---|
| `initial`, `terminal` | match in the first position, and in the last position of a line |
| `ply`, `movenumber` | the number of half-moves from the start, and the number of the current move |
| `child`, `parent` | the next position, and the position before |
| `child(1)` | the position after the first move of the first variation |
| `currentposition`, `initialposition` | this position, and the first one |
| `position 20` | the position with this number; without variations, the number is the number of half-moves |
| `positionid` | the number of the position |
| `mainline`, `variation`, `depth` | match in the main line, or in a variation; the depth is 0 in the main line |
| `virtualmainline`, `try` | match if none, or exactly one, of the moves of White before this position is the start of a variation; this is for studies, where only Black has a choice |
| `lca(x y)` | the last position that is before x and y |
| `distance(x y)` | the number of half-moves from x to y |
| `ancestor(x y)`, `descendant(x y)` | match if x is before y, or after y |

A colon tests a filter in another position: `child: check` matches if the next position is a check. `x [<] y`, `x [<=] y`, `x [>] y`, and `x [>=] y` compare the places of two positions in the same line.

`find F` looks for a position from here on, this one included, in which F matches. Its value is this position.

| Query | Meaning |
|---|---|
| `initial not find check` | the game has no check |
| `Qd1 find q -> K` | White's queen is on d1, and here or later the black queen attacks the king |
| `initial find all check >= 10` | at least ten positions are a check |
| `initial find 3 5 check` | three, four, or five positions are a check |
| `kg8 find <-- kf7` | the black king is on g8, and was on f7 before |

`<--` after `find` searches backward.

`echo (x y) F` compares the current position x with each other position y of the game. It tests F at y:

```cql
// The same position with the other side to move
echo (x y) {
  x < y
  sidetomove != x: sidetomove
  {x & y} == .
}
```

---

## Series of Moves

### path

`path` follows the moves of the game from the current position. It contains move filters and other filters. A move filter goes on to the next position, and the others test the position that the path has reached.

```cql
// The bishop sacrifice on h7: Bxh7+ Kxh7 Ng5+
path B[x]ph7 check k[x]h7 N--g5 check
```

You can repeat a part of a path with `*` (any number of times), `+` (at least once), `?` (once or not at all), `{3}`, `{2,}`, `{,4}`, or `{2,4}`. Parentheses put several filters together. A repeat after a filter that is not a move filter includes the move before it.

```cql
// At least five checks in a row by White, whatever Black plays
path (A-- check a--){5,}
```

A path takes the longest series of moves that fits. Its value is the number of its moves: `{path (A-- check a--)+} >= 10` finds series of five checks.

With `focus S`, the path looks only at the moves of the pieces on S, and skips all others:

```cql
// One knight makes four moves in a row and then takes the queen
piece x in N path focus x -- -- -- -- [x]q
```

| Word after `path` | Meaning |
|---|---|
| `focus S`, `focus capture S` | only moves of the pieces on S; with `capture`, also the captures of these pieces |
| `max x` | take the path with the highest value of x, not the longest one |
| `firstmatch` | take the first path that fits |
| `lastposition` | the value is the last position of the path |
| `primary` | do not enter variations |
| `nestban` | do not start inside another match of this path |
| `verbose`, `piecepath`, `title "T"` | write comments into the output: the number of each move, the way of each piece in focus, and a title |
| `keepallbest`, `quiet` | accepted for official queries |

`pathstart`, `pathlastposition`, `pathcount`, and `pathcountunfocused` give the first position of the path, its last one, the number of its moves, and the number of the moves that `focus` skipped. A path ends at a blank line or at the end of the braces around it.

### line

`line` is the older form. It describes positions, not moves, with an arrow before each one:

```cql
// Two discovered checks with three positions between them, as in a windmill
line --> discoveredcheck --> .{3} --> discoveredcheck
```

`line 10 100 --> ...` sets the lowest and the highest number of positions. The repeats are the same as for `path`. With `<--` instead of `-->`, the line goes back toward the start of the game. The words `singlecolor` (look only at each second position), `firstmatch`, `lastposition`, `nestban`, `primary`, and `secondary` stand after `line`.

`consecutivemoves(x y)` is the length of the longest series of moves that occurs in the lines to both positions.

---

## Transformations

A transformation tests a filter and also its mirror images, or the same pattern on other squares. It matches if one of these versions matches.

| Filter | Versions |
|---|---|
| `flipcolor F` | F, and F with the colors of the pieces changed, the ranks mirrored, and `wtm`, `white` and `result` changed |
| `flipvertical F` | F, and F with the files mirrored: a1 becomes h1 |
| `fliphorizontal F` | F, and F with the ranks mirrored: a1 becomes a8 |
| `flip F` | the 8 rotations and mirror images of the board |
| `rotate90 F`, `rotate45 F` | the 4 rotations of the board; the 8 rotations of the directions |
| `shift F` | F moved in all directions, as far as its squares stay on the board |
| `shifthorizontal F`, `shiftvertical F` | F moved to the left and to the right, or up and down |
| `reversecolor F` | only the version of `flipcolor` that is not F itself |
| `notransform F` | F without the transformation around it |

```cql
// A battery of queen and bishop against the castled king, for both colors
flipcolor {
  Q -> B -> ph7
  kg8
}
```

```cql
// Two knights side by side, anywhere on the board
shifthorizontal shiftvertical {Na1 Nb1}
```

The value is the union of the sets, or the highest number, of all versions. `flip count F` gives the number of versions that match. `currenttransform` is a text with the name of the version.

A transformation can contain another one. The program does not accept a query that needs more than 4096 versions of one filter, for example `shift {Ka1 shift Qa1}`.

---

## Tags, Comments, and Text

| Filter | Value |
|---|---|
| `player white`, `player black` | the name of the player |
| `player` | both names |
| `elo white`, `elo black` | the rating of the player |
| `elo` | the higher rating |
| `year` | the year in the tag `Date` |
| `event`, `site`, `date`, `eventdate`, `eco` | the text of this tag |
| `tag "Opening"` | the text of any tag |
| `result 1-0` | matches if this is the result; also `0-1`, `1/2-1/2`, and `*` |
| `gamenumber` | the number of the game in the input |
| `originalcomment` | the comment after the move that led to the position; `hascomment` is another name |

A text in quotes after such a filter is searched in the value: `player "Carlsen"` matches if one of the names contains Carlsen. Capital and small letters are different. If a tag is missing or is not a number that the filter can read, the filter does not match.

`originalcomment "$6"` and `originalcomment "?!"` find the annotation signs of the move.

| Query | Meaning |
|---|---|
| `player white "Fischer" result 1-0` | Fischer wins with White |
| `1970 <= year < 1980` | games of the seventies |
| `eco "B9"` | games with an ECO code that contains B9, such as B90 |
| `tag "ECOUrl" "Sicilian-Defense"` | games from Chess.com with a Sicilian Defense |
| `abs(elo white - elo black) <= 50` | games between players of about the same strength |

These filters work with all texts:

| Filter | Value |
|---|---|
| `"abc"`, `\n`, `\t`, `\"`, `\\` | a text, a line end, a tab, a quotation mark, a backslash |
| `s + t` | both texts in one |
| `s[0]`, `s[-1]`, `s[1:3]`, `s[2:]` | the first character, the last one, the second and the third one, all except the first two |
| `s in t`, `indexof(s t)` | matches if t contains s; the place of s in t, from 0 |
| `lowercase s`, `uppercase s` | the text in small letters, in capital letters |
| `str(x y ...)` | a text with all values |
| `int s`, `ascii s` | the number that the text contains, the code of the character; `ascii 65` is `"A"` |
| `s ~~ "regex"` | the first part of s that fits the regular expression |
| `\0`, `\1`, `\-1` | the text that fits, the text that fits the first group, and the place of this group |

```cql
// Games with at least ten minutes for each player, such as 600 or 900+10
tag "TimeControl" ~~ "^(\d+)"
int \1 >= 600
```

The regular expressions have the [syntax of Go](https://pkg.go.dev/regexp/syntax), which is almost the same as that of Perl.

---

## More Filters

Official CQL does not have the filters of this section, and it does not have other filters than `castle`, `o-o`, `o-o-o`, and `enpassant` in the parentheses after a [`legal` move](#moves). A query that uses them does not work with the official program.

### Tactics

These filters look at the position on the board. Only `matein` searches moves. A piece has the value that `power` gives it.

| Filter | Value |
|---|---|
| `hanging` | the pieces that the opponent can win with captures on their square |
| `exchange S` | the most material that the opponent can win with captures on one square of S; 0 if there is nothing to win |
| `loose` | the pieces, except kings, that no piece of their side protects |
| `fork` | the pieces that threaten two or more enemy pieces |
| `skewer` | the pieces that a rook, a bishop or a queen threatens and that have a piece of the same or a lower value behind them |
| `overloaded` | the pieces that protect two or more others, which the opponent could win without this protection |
| `trapped` | the knights, bishops, rooks, and queens that lose material where they are and on all squares where they can go |
| `discoveredattack` | the pieces that threaten a piece because the last move of another piece opened the line |
| `sacrifice` | the material that the last move offers to the opponent, without the value of what it captured |
| `matein N` | the number of moves in which the side to move can force mate, if it is not more than N |

| Filter | Matches if |
|---|---|
| `discoveredcheck` | a piece that did not move gives check |
| `doublecheck` | two pieces give check |
| `backrankmate` | a rook or a queen gives mate on the first rank of the king, and the king's own pieces are on all squares in front of it |
| `smotheredmate` | a knight gives mate, and the king's own pieces are on all squares beside it |

How the program calculates them:

- `exchange` lets both sides capture on the same square, always with the piece of the lowest value that can legally do so. A side stops when the next capture would lose material. Thus a pinned piece does not capture, and a protected pawn does not hang. The value of a king is 0. The filter does not match if S has no piece.
- `fork`, `skewer`, and `discoveredattack` count a threat only if the capture is legal and would win material, or if it is a check. In a fork, pawns do not count as targets, and a piece that the opponent can win by capturing it does not fork.
- `skewer` can have the words of `pin`: `skewer from B through q to r`. The value is then the set after the first of these words.
- N in `matein N` is a number from 1 to 5. Each move more takes much longer: see [Speed](#speed).

| Query | Meaning |
|---|---|
| `fork & N -> k` | a white knight forks the king and another piece |
| `wtm hanging & q` | White can win the black queen |
| `matein 2 child: {not mate child: {not matein 1}}` | a player misses a mate in two |
| `trapped & [Qq]` | a queen is trapped |
| `mate find <-- sacrifice >= 5` | a sacrifice of a rook or more, and a mate at the end |
| `initial find all doublecheck >= 2` | two double checks in one game |

### Pawns and Pieces

| Filter | Value |
|---|---|
| `backwardpawns` | the pawns that are behind the pawns of their side on the files beside them, and that cannot go forward because an enemy pawn attacks the square in front of them |
| `hangingpawns` | two pawns side by side on half-open files, without other pawns of their side on their files or beside them |
| `pawnislands white` | the number of groups of white pawns, with a file without white pawns between them |
| `openfiles` | all squares of the files without pawns |
| `halfopenfiles white` | all squares of the files that have a black pawn, but no white one |
| `outposts` | the pieces on the fourth to the seventh rank of their side that an own pawn protects, and that no enemy pawn can attack now or later |
| `bishoppair` | the bishops of a side that has one on each color |
| `mobility S` | the number of squares where the pieces on S can go, each piece counted alone |
| `signature` | a text with the pieces of both sides, such as `KRPvKR`, White first |

| Filter | Matches if |
|---|---|
| `oppositebishops` | each side has one bishop, and the two are on opposite colors |
| `symmetrical` | both sides have the same pieces on the same squares, such as e4 and e5 |

`halfopenfiles` and `pawnislands` need `white` or `black` after the name. `mobility` does not test whether a move leaves the king in check, and it does not count castling.

| Query | Meaning |
|---|---|
| `outposts & N & c-f5-6` | a white knight has an outpost in the center |
| `R & openfiles == 2` | both white rooks are on open files |
| `signature == "KRPvKR"` | the endgame of rook and pawn against rook |
| `Q mobility Q == 0 ply > 40` | the white queen cannot move, late in the game |

### The Course of the Game

| Filter | Value |
|---|---|
| `castled` | the kings that castled before; `castled o-o` and `castled o-o-o` give only those that castled on this side |
| `repetition` | how often the position has occurred until now, 1 the first time |
| `halfmoveclock` | the number of half-moves since the last capture or pawn move |

`oppositecastling` matches after both kings have castled, one on the king side and one on the queen side. For `repetition`, two positions are the same if the same pieces are on the same squares, the same side is to move, and the same moves are possible, as in article 9.2 of the FIDE Laws of Chess.

| Query | Meaning |
|---|---|
| `repetition >= 3` | a draw by threefold repetition was possible |
| `halfmoveclock >= 100` | a draw by the fifty-move rule was possible |
| `terminal K & castled == [] Q q` | White never castled, and the queens were on the board until the end |

### Clock Times and Evaluations

Lichess, Chess.com, and other programs write clock times and engine evaluations into comments, such as `{[%eval 0.35] [%clk 0:04:57]}`. These filters read them. They do not match if the comment is missing.

| Filter | Value |
|---|---|
| `clock white`, `clock black` | the time left on this clock, in seconds |
| `clock` | the time left for the side that made the last move |
| `timespent` | the time that the last move took, in seconds |
| `eval`, `eval white`, `eval black` | the evaluation in centipawns (100 is one pawn), for White or for Black; without a side, for White |
| `evalloss` | how many centipawns the last move lost for the side that made it |

- `timespent` reads `[%emt]`. If there is none, it calculates the time from two clock times and the increment in the tag `TimeControl`.
- A mate in 3 has the evaluation 9997, and -9997 for the side that is mated.
- `evalloss` treats all evaluations above 1000 as 1000, as Lichess does for its average centipawn loss. Thus a slower win is not a mistake.

| Query | Meaning |
|---|---|
| `evalloss >= 300 clock < 10` | a blunder with less than ten seconds left |
| `result 1-0 eval < -500` | White wins a lost position |
| `timespent > 60 evalloss >= 200` | a mistake after a long think |

---

## Variables, Functions, and Loops

`x = F` stores the value of a filter under the name x: a set, a number, a position, or a text. A name can contain letters, digits, `_`, and `$`. It cannot be a designator, such as `R` or `b3`, or the name of an official filter.

A variable keeps its value in all later positions of the game. The program clears it before the next game.

```cql
// White takes at least five pawns
if initial taken = 0
if currentmove A[x]p taken += 1
terminal
taken >= 5
```

`piece x = S` stores a piece, if S has exactly one square. The variable follows this piece through the game: `if initial piece x = Ng1` gives the name x to the knight from g1, wherever it goes. Its value is the empty set after the piece is captured.

```cql
// The knight from g1 takes the queen
if initial piece x = Ng1
currentmove [x]q
to & x
```

| Form | Meaning |
|---|---|
| `x = F` | matches if F has a value; for a set, always |
| `x =? S` | matches only if the set is not empty |
| `x += 1`, `-=`, `*=`, `/=`, `%=` | changes the number; `+=` also adds a text |
| `isbound x`, `isunbound x`, `unbind x` | the variable has a value, has no value, loses its value |
| `persistent x += 1` | keeps the value for all games, and prints it at the end; `persistent quiet` does not print it |
| `atomic x = 4` | when a `path` tries another way, the variable gets its earlier value again |
| `while (F) G` | repeats G as long as F matches |
| `while (s ~~ "regex") G` | repeats G for each part of the text that fits |
| `loop G` | repeats G until it does not match |
| `assert F` | writes a message and does not match if F does not match |

`function name(x y) { F }` defines a filter with parameters. The program puts the text of the function in the place of each call:

```cql
function onLongDiagonal(bishop) { bishop & [a1,b2,c3,d4,e5,f6,g7,h8] }
onLongDiagonal(B)
onLongDiagonal(b)
```

A dictionary stores values under keys, which can be numbers, texts, sets, or positions:

| Form | Meaning |
|---|---|
| `dictionary D` | declares D; it keeps its entries for all games |
| `local dictionary D` | declares D; the program clears it before each game |
| `D["a"] = 5`, `D["a"]`, `unbind D["a"]` | stores, reads, and removes an entry |
| `#D` | the number of entries |
| `key[element]D F` | tests F for each key; also for the characters of a text |

```cql
// Write only the first game of each pair of players
terminal
dictionary Seen
not Seen[player]
Seen[player] = 1
```

A query with `persistent` variables, or with a dictionary that is not local, handles the games one after the other. Thus it is slower.

---

## Comments, Messages, and Sorting

A query can also change the output:

| Filter | Effect |
|---|---|
| `comment "text"`, `comment(x " text " y)` | writes a comment after the move that led to the position |
| `/// "text" x` | the same; the comment ends at the end of the line |
| `removecomment` | removes the comments after this move |
| `settag("Name" x)` | sets a tag of the game |
| `message "text"`, `message(x y)` | writes a line to the log, with the number of the game and the move; `message quiet` writes only the text |
| `sort x` | writes the games in the order of the highest value of x, the best game first |
| `sort min x` | the same, but the lowest value comes first |
| `sort "name" x` | also writes the value into a comment before the first move; `sort quiet "name" x` does not |

The program writes a comment only if the filters around it match, and only if the game matches. A message always appears. The log is standard error, or the file of the option `-l`.

```cql
// Mark each queen sacrifice
currentmove [Qq]--
sacrifice >= 5
comment("sacrifice: " sacrifice " points")
```

```cql
// The games with the longest series of checks by one side come first
sort "checks" { path (-- check -- not check)+ }
```

If there are several `sort` filters, the first one decides, and the next ones decide between equal games. A query with `sort` keeps all games that match in memory until it has read all input files. With `-stopafter 10`, it writes the ten best games.

`settag` cannot change the standard tags, such as `Event`, `Date`, and `Result`, or tags whose names start with `White` or `Black`.

---

## Query Files

A long query is easier to read in a file:

```bash
pgn-extract --cql-file windmill.cql -o windmills.pgn games.pgn
```

A line can end with a comment that starts with `//`. A comment in `/* */` can have several lines. Spaces and line ends have no meaning, with two exceptions: a blank line ends a `path`, and `///` is a filter that ends with its line.

A query can start with a header:

```cql
cql(variations matchcount 3 100)
// The positions that match, at least three of them, can also be in variations.
check
```

| Parameter of the header | Meaning |
|---|---|
| `variations` | looks at the variations too |
| `matchcount 3`, `matchcount 3 100` | the number of positions that must match; without it, one or more |
| `sort matchcount 1 100` | the same, and the games with the most positions come first |
| `gamenumber 5 10` | looks only at these games of the input |
| `result 1-0` | looks only at games with this result |
| `matchstring "text"` | writes this comment after each position that matches |
| `silent` | writes no comments |
| `quiet`, `input file`, `output file` | accepted for official queries, but without effect: pgn-extract has its own options for files, and it writes only the comments that a query asks for |

---

## Longer Examples

**Windmill**: a rook gives check again and again, and each second one is a discovered check by the piece behind it.

```cql
flipcolor {
  path (R-- check discoveredcheck k-- R-- check k--){2,}
}
```

**Rook on the seventh rank**: White keeps two rooks on the seventh rank for five moves.

```cql
{line --> (Ra-h7 == 2)+} >= 10
```

**Knight tour**: one knight visits more than 20 squares.

```cql
if initial { piece x = Ng1  visited = [] }
visited = visited | x
terminal
#visited > 20
```

**Exchange sacrifice**: White gives a rook for a knight or a bishop and wins.

```cql
result 1-0
currentmove R[x][nb]
sacrifice == 2
```

**Missed mates**: write a comment at each place where a player could have given mate.

```cql
legal --(mate comment("mate was possible on " to))
not --(mate)
```

**Missed win**: White had an advantage of a queen, but did not win.

```cql
not result 1-0
terminal
find <-- power A - power a >= 9
```

**Advantage of the two bishops**: two bishops against a bishop and a knight, with the same number of pawns, after move 30.

```cql
movenumber > 30
flipcolor {
  B & bishoppair
  signature ~~ "^KBBP*vKBNP*$"
  #P == #p
}
```

**Long maneuvers**: 20 half-moves without a capture or a pawn move, while each side has more than 20 points of material.

```cql
halfmoveclock >= 20
power A > 20
power a > 20
```

---

## Older Forms

pgn-extract had a smaller language before, with parentheses around each operator and its operands. These forms are still valid. The official program does not accept most of them.

| Older form | Form in CQL 6 |
|---|---|
| `(and mate wtm)`, `(or mate stalemate)`, `(not check)` | `mate wtm`, `mate or stalemate`, `not check` |
| `(> (count P) 5)` | `#P > 5` |
| `(count ?)`, `(count _)` | `#[Aa]`, `#_` |
| `(> (material "white") (material "black"))` | `power A > power a` |
| `piece K g1` | `Kg1` |
| `piece ? e4` | `[Aa_]e4`, which always matches |
| `attack R k` | `R -> k` |
| `(pin N b K)` | `b -> N -> K` |
| `ray "horizontal" R K` | the two pieces are on the same rank, with any pieces between them |
| `(between a1 e1)` | `between(a1 e1)` |
| `(== (year) 1972)`, `elo "white"`, `result "1-0"` | `year == 1972`, `elo white`, `result 1-0` |

The transformation `flip` had another meaning before: it mirrored the files only. `flip` now has its official meaning, all 8 rotations and mirror images. `flipvertical` mirrored the ranks, and now it mirrors the files. For the old results, use `flipvertical` instead of `flip`, and `fliphorizontal` instead of `flipvertical`.

---

## Differences from the Official Program

pgn-extract accepts the queries of the official program with these exceptions:

- It does not have the filters `hhdb` (the Harold van der Heijden study database), `similarposition`, `readfile`, `writefile`, and `lastgamenumber`.
- It writes comments only where the query asks for them. The official program marks each position that matches with a comment; `matchstring "text"` does this here.
- `message` and `persistent` variables write to the log, not to standard output, because standard output contains the games.
- `legal` and `countmoves legal` use the castling rights and the en passant square of a `FEN` tag.
- After an `assert` that fails, the program goes on with the next position.
- The input and output files come from the command line, not from the header.
- The filters under [More Filters](#more-filters) do not exist there. If an official query uses one of their names for a variable or a function, the query keeps its meaning.

---

## Errors

The program rejects a query that is not valid and stops with exit status 1. The message gives the place of the error:

```text
Error parsing CQL query: unknown filter "foo" at position 6: CQL syntax error
```

Queries that are longer than one line get the line and the column. Common errors:

- `#` gives the size of a set or a text, so `#5` is not valid.
- `(F G)` is not valid, because parentheses contain one filter. Write `{F G}`.
- `[f,h][1-8]` is not valid. Write `[f1-8,h1-8]`.
- `N -- e5` has spaces, and thus three parts: any move, with other filters around it. Write `N--e5`.
- `P--` looks at the next move, and `currentmove P--` at the last one.

---

## Speed

A normal query needs little more time than reading the PGN file. The program uses all processor cores for both. For example, `mate` takes 0.15 seconds for 26,000 games with 68 MB, on a computer with 18 cores. Some filters need more time:

- `matein 1` is fast, but each move more takes about 30 times longer. For 6,000 games on the same computer, `matein 2` takes 0.6 seconds, and `matein 3` takes about 25 seconds. Put other filters before it, so that it has fewer positions to look at: `result 1-0 #a <= 3 matein 3` takes 0.1 seconds.
- `echo` compares each position with all others of the game.
- `sort`, `persistent` variables, and dictionaries need the games in order.

The filters of a query are tested from left to right, and the program stops at the first one that does not match. Thus a query is faster if the filters that seldom match come first.

---

## Sources

- [CQL 6.2](https://gadycosteff.com/cql/) by Gady Costeff and Lewis Stiller: the official program, its documentation, and many example queries
- [Lichess puzzle themes](https://lichess.org/training/themes) and the [Chess Programming Wiki](https://www.chessprogramming.org/Main_Page): the definitions of the tactical and positional terms
- [PGN specification with its supplement](https://github.com/mliebelt/pgn-spec-commented): the comments with clock times and evaluations
- [FIDE Laws of Chess](https://handbook.fide.com/chapter/E012023): repetition and the fifty-move rule
- [pgn-extract](https://www.cs.kent.ac.uk/people/staff/djb/pgn-extract/) by David J. Barnes: the program that this one follows
