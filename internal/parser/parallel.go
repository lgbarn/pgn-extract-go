package parser

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/config"
)

// chunksPerWorker is the number of chunks that wait for ParseGame for each worker.
const chunksPerWorker = 2

// ParallelParser parses the games of an input on several processor cores. It returns the same
// games as a Parser, in the same order, and writes the same messages at the same time.
//
// One goroutine cuts the input into chunks, before lines that look like the start of a game, and
// the workers parse the chunks. Such a line can also be a part of a comment, for example. So the
// games of a chunk are valid only if the text before the chunk ends between two games. If a chunk
// does not end there, ParseGame parses it again, together with the chunks after it.
type ParallelParser struct {
	cfg      *config.Config
	chunks   chan *chunk   // In the order of the input
	stop     chan struct{} // Closed when the caller does not need more games
	games    []parsedGame  // Games of the current chunk that ParseGame did not return yet
	reparser *Parser       // Parses a chunk that does not end between two games, or nil
	err      error         // The read error that ended the input
}

// chunk is a part of the input.
type chunk struct {
	text       string
	line       uint  // Number of lines before the text
	err        error // The error that ended the input after the text, or nil
	beforeGame bool  // Whether the text after this chunk looks like the start of a game

	parsed chan struct{} // Closed when a worker has parsed the text and set the fields below
	games  []parsedGame
	valid  bool // Whether the text ends between two games
}

// parsedGame is a result of Parser.ParseGame and the messages of that call.
type parsedGame struct {
	game     *chess.Game
	messages string
}

// NewParallelParser creates a parser with the given number of workers. The caller must call Close
// when it does not need more games.
func NewParallelParser(r io.Reader, cfg *config.Config, workers int) *ParallelParser {
	p := &ParallelParser{
		cfg:    cfg,
		chunks: make(chan *chunk, workers*chunksPerWorker),
		stop:   make(chan struct{}),
	}
	jobs := make(chan *chunk, workers*chunksPerWorker)
	go p.cutInput(r, jobs)
	workerConfig := *cfg // the caller can change cfg while the workers run
	for range workers {
		go func() {
			for c := range jobs {
				c.parse(workerConfig)
			}
		}()
	}
	return p
}

// Close stops the goroutines of the parser. It does not wait for them, because one of them can be
// in a call that reads the input, and a pipe can be silent for a long time.
func (p *ParallelParser) Close() {
	close(p.stop)
}

// ParseGame parses a single game from the input, as ParseGame of a Parser does.
func (p *ParallelParser) ParseGame() (*chess.Game, error) {
	for {
		if p.reparser != nil {
			if game, err := p.reparser.ParseGame(); game != nil || err != nil {
				return game, err
			}
			p.reparser = nil
		}
		for len(p.games) > 0 {
			next := p.games[0]
			p.games = p.games[1:]
			if next.messages != "" {
				fmt.Fprint(p.cfg.LogFile, next.messages)
			}
			if next.game != nil {
				return next.game, nil
			}
		}

		c, ok := <-p.chunks
		if !ok {
			return nil, p.err
		}
		<-c.parsed
		if c.valid {
			p.games = c.games
			if !errors.Is(c.err, io.EOF) {
				p.err = c.err
			}
		} else {
			p.reparser = newParser(&chunkInput{parser: p, chunk: c}, p.cfg)
			p.reparser.lexer.lineNum = c.line
		}
	}
}

// cutInput reads the input and cuts it into chunks for ParseGame and for the workers.
func (p *ParallelParser) cutInput(r io.Reader, jobs chan<- *chunk) {
	defer close(p.chunks)
	defer close(jobs)

	blocks := blockReader{reader: r, buffer: make([]byte, blockSize)}
	line := uint(0)
	rest := ""
	for {
		block, err := blocks.next(false)
		text := rest + block
		end := len(text)
		start := 0
		if err == nil {
			start = lastGameStart(text)
		}
		if start > 0 {
			end = start
		}
		c := &chunk{text: text[:end], line: line, err: err, beforeGame: start > 0, parsed: make(chan struct{})}
		rest = text[end:]
		line += uint(strings.Count(c.text, "\n")) // #nosec G115 -- a count is not negative

		for _, receiver := range []chan<- *chunk{p.chunks, jobs} {
			select {
			case receiver <- c:
			case <-p.stop:
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// lastGameStart returns the position of the last line that looks like the first tag of a game,
// because the line before it is not a tag. It returns 0 if there is no such line.
func lastGameStart(text string) int {
	for end := len(text); ; {
		start := strings.LastIndex(text[:end], "\n[") + 1
		if start == 0 {
			return 0
		}
		lineBefore := strings.LastIndexByte(text[:start-1], '\n') + 1
		if text[lineBefore] != '[' && start+1 < len(text) && chTab[text[start+1]] == Alpha {
			return start
		}
		end = start
	}
}

// parse parses the games of the chunk as if the input ended after it.
func (c *chunk) parse(cfg config.Config) {
	defer close(c.parsed)
	if !c.beforeGame && c.err == nil {
		return
	}

	var messages bytes.Buffer
	cfg.LogFile = &messages
	text := &textInput{text: c.text, err: c.err}
	p := newParser(text, &cfg)
	p.lexer.lineNum = c.line
	for {
		game, err := p.ParseGame()
		c.games = append(c.games, parsedGame{game, messages.String()})
		messages.Reset()
		if game == nil || err != nil {
			break
		}
	}
	c.valid = text.endsBetweenGames
}

// textInput is an input with one part.
type textInput struct {
	text             string
	err              error // The error at the end of the text, or nil for io.EOF
	endsBetweenGames bool
}

func (t *textInput) next(betweenGames bool) (string, error) {
	if t.text != "" {
		text := t.text
		t.text = ""
		return text, nil
	}
	t.endsBetweenGames = betweenGames
	if t.err != nil {
		return "", t.err
	}
	return "", io.EOF
}

// chunkInput is an input that starts with a chunk and ends after the first chunk that ends
// between two games.
type chunkInput struct {
	parser  *ParallelParser
	chunk   *chunk
	started bool
}

func (c *chunkInput) next(betweenGames bool) (string, error) {
	switch {
	case !c.started:
		c.started = true
	case c.chunk.err != nil:
		return "", c.chunk.err
	case betweenGames && c.chunk.beforeGame:
		return "", io.EOF
	default:
		c.chunk = <-c.parser.chunks
	}
	return c.chunk.text, nil
}
