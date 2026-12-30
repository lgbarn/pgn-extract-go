package parser

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/config"
)

// partReader returns a text in parts of a fixed size, and then an error.
type partReader struct {
	text string
	size int
	err  error
}

func (r *partReader) Read(p []byte) (int, error) {
	if r.text == "" {
		return 0, r.err
	}
	n := copy(p[:min(len(p), r.size)], r.text)
	r.text = r.text[n:]
	return n, nil
}

// call is what one call of ParseGame returned and wrote.
type call struct {
	game     *chess.Game
	err      string
	messages string
}

// parseAll calls ParseGame until there are no more games. The parser must write to messages.
func parseAll(p interface{ ParseGame() (*chess.Game, error) }, messages *bytes.Buffer) []call {
	var calls []call
	for {
		game, err := p.ParseGame()
		calls = append(calls, call{game, fmt.Sprint(err), messages.String()})
		messages.Reset()
		if game == nil || err != nil {
			return calls
		}
	}
}

// The simple parser reads the whole text at once, and the other one in parts of each possible
// size. So the text is cut at each place where a cut is possible.
func TestParallelParserReturnsTheSameAsTheSimpleParser(t *testing.T) {
	game := "[Event \"a\"]\n[Site \"b\"]\n\n1. e4 {c} e5 (1... c5 $1) *\n\n"
	tests := []struct {
		name  string
		text  string
		games int
	}{
		{"no text", "", 0},
		{"one game", game, 1},
		{"games after each other", strings.Repeat(game, 4), 4},
		{"games with Windows line ends", strings.ReplaceAll(strings.Repeat(game, 3), "\n", "\r\n"), 3},
		{"games without tags", "1. e4 *\n\n1. d4 *\n\n1. c4 1-0\n", 3},
		{"games without an empty line between them", "[Event \"a\"]\n1. e4 *\n[Event \"b\"]\n1. d4 *\n", 2},
		{"several empty lines", "\n\n" + game + "\n\n\n" + game + "\n\n", 2},
		{"tag-like lines in a comment", "[Event \"a\"]\n\n1. e4 {see\n\n[Event \"no game\"]\n\n1. d4 *\n\n[Event \"x\"]\n} e5 *\n\n" + game, 2},
		{"tag-like lines in a comment after the result", "[Event \"a\"]\n\n1. e4 *\n\n{see\n\n[Event \"no game\"]\n\n1. d4 *}\n\n" + game, 2},
		{"tag-like lines in a comment before the tags", game + "{see\n\n[Event \"no game\"]\n\n}\n\n" + game, 2},
		{"games without a result", "[Event \"a\"]\n\n1. e4 e5\n\n[Event \"b\"]\n\n1. d4\n\n" + game, 3},
		{"a variation without an end", "[Event \"a\"]\n\n1. e4 (1. d4\n\n[Event \"b\"]\n\n1. c4 *\n\n" + game, 3},
		{"a comment without an end", game + "[Event \"b\"]\n\n1. e4 {c\n\n" + game, 2},
		{"empty lines between the tags", strings.Repeat("[Event \"a\"]\n\n[Site \"b\"]\n\n1. e4 *\n\n", 3), 3},
		{"brackets without a tag name", strings.Repeat(game+"[-]\n\n[]\n\n", 3), 3},
		{"a last line without a line end", game + game + "~", 2},
		{"byte order marks", "\ufeff" + game + "\ufeff" + game, 2},
		{"problems with a message", strings.Repeat("[Event \"a\"]\n\n1. e4 @ e5\n~ 2. Nf3 } *\n\n", 3), 3},
		{"text without games", "a\n\n[b\n\n[c]\n\n(d)\n\n[", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, end := range []error{io.EOF, errors.New("read error")} {
				var messages bytes.Buffer
				cfg := config.NewConfig()
				cfg.LogFile = &messages
				want := parseAll(NewParser(&partReader{tt.text, len(tt.text), end}, cfg), &messages)
				if len(want) != tt.games+1 {
					t.Fatalf("the simple parser found %d games; want %d", len(want)-1, tt.games)
				}
				for size := 1; size <= len(tt.text); size++ {
					got := parseAll(NewParallelParser(&partReader{tt.text, size, end}, cfg, 2), &messages)
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("with %q in parts of %d bytes, the calls of ParseGame gave\n%+v; want\n%+v", tt.text, size, got, want)
					}
				}
			}
		})
	}
}

// synctest reports an error if a goroutine still waits at the end of its function.
func TestCloseEndsTheGoroutinesOfTheParallelParser(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		text := strings.Repeat("[Event \"a\"]\n\n1. e4 *\n\n", 100_000)
		p := NewParallelParser(strings.NewReader(text), newSilentConfig(), 4)

		game, err := p.ParseGame()
		p.Close()

		if err != nil || game == nil {
			t.Errorf("ParseGame() = %v, %v; want a game", game, err)
		}
	})
}
