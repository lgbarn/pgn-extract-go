package parser

import "io"

// blockSize is the size of the parts in which the lexer reads the input.
const blockSize = 64 << 10

// input gives the text for a lexer in parts.
type input interface {
	// next returns the next part of the text. At the end of the input it returns no text and an
	// error, which is io.EOF if there was no problem. The lexer tells it whether the text so far
	// ends between two games: it has the result of a game, and no comment or other token after it.
	next(betweenGames bool) (string, error)
}

// maxEmptyReads limits the calls of a reader that returns neither text nor an error.
const maxEmptyReads = 100

// blockReader is an input that takes its text from a reader.
type blockReader struct {
	reader io.Reader
	buffer []byte
	err    error // the error that ended the text
}

func (b *blockReader) next(bool) (string, error) {
	for range maxEmptyReads {
		if b.err != nil {
			return "", b.err
		}
		var n int
		if n, b.err = b.reader.Read(b.buffer); n > 0 {
			return string(b.buffer[:n]), nil
		}
	}
	return "", io.ErrNoProgress
}
