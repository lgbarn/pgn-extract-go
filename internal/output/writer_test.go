package output

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/lgbarn/pgn-extract-go/internal/config"
	"github.com/lgbarn/pgn-extract-go/internal/testutil"
)

// TestPGNWriter_WriteGame verifies PGN writer outputs correct format
func TestPGNWriter_WriteGame(t *testing.T) {
	game := testutil.ParseTestGame(`
[Event "Test"]
[Site "Test"]
[Date "2024.01.01"]
[Round "1"]
[White "Fischer"]
[Black "Spassky"]
[Result "1-0"]

1. e4 e5 2. Nf3 1-0
`)
	if game == nil {
		t.Fatal("Failed to parse test game")
	}

	var buf bytes.Buffer
	cfg := config.NewConfig()
	cfg.SetOutput(&buf)

	writer := NewPGNWriter(&buf, cfg)
	err := writer.WriteGame(game)
	if err != nil {
		t.Fatalf("WriteGame failed: %v", err)
	}

	output := buf.String()

	// Verify PGN structure
	if !strings.Contains(output, `[Event "Test"]`) {
		t.Error("Missing Event tag")
	}
	if !strings.Contains(output, `[White "Fischer"]`) {
		t.Error("Missing White tag")
	}
	if !strings.Contains(output, "e4") {
		t.Error("Missing moves")
	}
}

// TestJSONWriter_WriteGame verifies JSON writer outputs correct format
func TestJSONWriter_WriteGame(t *testing.T) {
	game := testutil.ParseTestGame(`
[Event "Test"]
[Site "Test"]
[Date "2024.01.01"]
[Round "1"]
[White "Fischer"]
[Black "Spassky"]
[Result "1-0"]

1. e4 e5 2. Nf3 1-0
`)
	if game == nil {
		t.Fatal("Failed to parse test game")
	}

	var buf bytes.Buffer
	cfg := config.NewConfig()

	writer := NewJSONWriter(&buf, cfg)
	err := writer.WriteGame(game)
	if err != nil {
		t.Fatalf("WriteGame failed: %v", err)
	}

	// Flush to ensure all output is written
	err = writer.Flush()
	if err != nil {
		t.Fatalf("Flush failed: %v", err)
	}

	output := buf.String()

	// Verify JSON structure
	if !strings.Contains(output, `"tags"`) {
		t.Error("Missing tags field in JSON")
	}
	if !strings.Contains(output, `"Fischer"`) {
		t.Error("Missing player name in JSON")
	}
}

// TestGameWriter_Interface verifies that writers implement the interface
func TestGameWriter_Interface(t *testing.T) {
	cfg := config.NewConfig()
	var buf bytes.Buffer

	// Verify PGNWriter implements GameWriter
	var _ GameWriter = NewPGNWriter(&buf, cfg)

	// Verify JSONWriter implements GameWriter
	var _ GameWriter = NewJSONWriter(&buf, cfg)
}

// TestPGNWriter_Close verifies Close doesn't error
func TestPGNWriter_Close(t *testing.T) {
	var buf bytes.Buffer
	cfg := config.NewConfig()

	writer := NewPGNWriter(&buf, cfg)
	err := writer.Close()
	if err != nil {
		t.Errorf("Close failed: %v", err)
	}
}

// TestJSONWriter_Close verifies Close flushes pending games
func TestJSONWriter_Close(t *testing.T) {
	game := testutil.ParseTestGame(`
[Event "Test"]
[Site "Test"]
[Date "2024.01.01"]
[Round "1"]
[White "A"]
[Black "B"]
[Result "*"]

1. e4 *
`)

	var buf bytes.Buffer
	cfg := config.NewConfig()

	writer := NewJSONWriter(&buf, cfg)
	writer.WriteGame(game) //nolint:gosec // G104: test code
	err := writer.Close()
	if err != nil {
		t.Errorf("Close failed: %v", err)
	}

	// Output should have content after close
	if buf.Len() == 0 {
		t.Error("Expected output after Close")
	}
}

// TestPGNWriter_Flush verifies Flush works correctly
func TestPGNWriter_Flush(t *testing.T) {
	var buf bytes.Buffer
	cfg := config.NewConfig()

	writer := NewPGNWriter(&buf, cfg)
	err := writer.Flush()
	if err != nil {
		t.Errorf("Flush failed: %v", err)
	}
}

func TestPGNWriter_ExtraTagsAreSorted(t *testing.T) {
	game := testutil.MustParseGame(t, `[Event "E"]
[Zeta "1"]
[Alpha "2"]
[Mid "3"]
[Beta "4"]
[Omega "5"]
[Gamma "6"]

1. e4 *
`)
	var buf bytes.Buffer
	if err := NewPGNWriter(&buf, config.NewConfig()).WriteGame(game); err != nil {
		t.Fatalf("WriteGame: %v", err)
	}

	want := `[Alpha "2"]
[Beta "4"]
[Gamma "6"]
[Mid "3"]
[Omega "5"]
[Zeta "1"]
`
	if !strings.Contains(buf.String(), want) {
		t.Errorf("extra tags are not in sorted order:\n%s", buf.String())
	}
}

var errDiskFull = errors.New("disk full")

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errDiskFull }

func TestPGNWriter_WriteGameReturnsWriteError(t *testing.T) {
	game := testutil.MustParseGame(t, "[Event \"E\"]\n\n1. e4 *\n")

	err := NewPGNWriter(failingWriter{}, config.NewConfig()).WriteGame(game)

	if !errors.Is(err, errDiskFull) {
		t.Errorf("WriteGame error = %v; want %v", err, errDiskFull)
	}
}

func TestJSONWriter_FlushKeepsGamesAfterWriteError(t *testing.T) {
	game := testutil.MustParseGame(t, "[Event \"Kept\"]\n\n1. e4 *\n")
	jw := NewJSONWriter(failingWriter{}, config.NewConfig())
	if err := jw.WriteGame(game); err != nil {
		t.Fatalf("WriteGame: %v", err)
	}
	if err := jw.Flush(); !errors.Is(err, errDiskFull) {
		t.Fatalf("Flush error = %v; want %v", err, errDiskFull)
	}

	var buf bytes.Buffer
	jw.w = &buf
	if err := jw.Flush(); err != nil {
		t.Fatalf("second Flush: %v", err)
	}
	if !strings.Contains(buf.String(), "Kept") {
		t.Errorf("second Flush lost the buffered game; output = %q", buf.String())
	}
}

type countingWriter struct{ writes int }

func (cw *countingWriter) Write(p []byte) (int, error) {
	cw.writes++
	return len(p), nil
}

// The output file is unbuffered, so each write is one system call.
func TestOutputGameTo_UsesOneWritePerGame(t *testing.T) {
	game := testutil.MustParseGame(t, "[Event \"E\"]\n\n1. e4 e5 2. Nf3 {main} Nc6 *\n")
	cw := &countingWriter{}

	if err := OutputGameTo(game, config.NewConfig(), cw); err != nil {
		t.Fatalf("OutputGameTo: %v", err)
	}

	if cw.writes != 1 {
		t.Errorf("writes = %d; want 1", cw.writes)
	}
}

// JSONWriter encodes the complete document with encoding/json, so it is the
// reference for the bytes that JSONStream assembles game by game.
func TestJSONStream_MatchesSingleDocumentEncoding(t *testing.T) {
	const annotated = "[Event \"A <&> B\"]\n\n1. e4 (1. d4 d5) 1... e5 {good} *\n\n"
	const plain = "[Event \"Second\"]\n\n1. c4 1-0\n"
	for name, pgn := range map[string]string{"one game": annotated, "two games": annotated + plain} {
		t.Run(name, func(t *testing.T) {
			games := testutil.MustParseGames(t, pgn)
			cfg := config.NewConfig()
			var want, got bytes.Buffer
			jw := NewJSONWriter(&want, cfg)
			for _, game := range games {
				if err := jw.WriteGame(game); err != nil {
					t.Fatalf("WriteGame: %v", err)
				}
			}
			if err := jw.Flush(); err != nil {
				t.Fatalf("Flush: %v", err)
			}

			stream := NewJSONStream(&got, cfg)
			for _, game := range games {
				if err := stream.WriteGame(game); err != nil {
					t.Fatalf("WriteGame: %v", err)
				}
			}
			if err := stream.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}

			if got.String() != want.String() {
				t.Errorf("got:\n%s\nwant:\n%s", got.String(), want.String())
			}
		})
	}
}

func TestJSONStream_NoGamesWritesEmptyArray(t *testing.T) {
	var got bytes.Buffer

	if err := NewJSONStream(&got, config.NewConfig()).Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if want := "{\n  \"games\": []\n}\n"; got.String() != want {
		t.Errorf("got %q; want %q", got.String(), want)
	}
}
