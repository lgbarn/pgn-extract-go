package parser

import (
	"io"
	"slices"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/config"
)

// maxVariationDepth limits variation nesting. A Go stack overflow is fatal and
// cannot be recovered, so the parser discards deeper variations.
const maxVariationDepth = 500

// Parser parses PGN input into Game structures.
type Parser struct {
	lexer        *Lexer
	currentToken *Token
	lastLine     uint             // Line on which the token before currentToken ends
	ravDepth     int              // Current parseVariant recursion depth
	nextComments []*chess.Comment // Comments that belong to the next game
	commentLists pool[*chess.Comment]
	cfg          *config.Config
}

// NewParser creates a new parser for the given reader.
// If cfg is nil, a default config is created.
func NewParser(r io.Reader, cfg *config.Config) *Parser {
	return newParser(&blockReader{reader: r, buffer: make([]byte, blockSize)}, cfg)
}

func newParser(text input, cfg *config.Config) *Parser {
	if cfg == nil {
		cfg = config.NewConfig()
	}
	return &Parser{
		lexer:        newLexer(text, cfg),
		commentLists: pool[*chess.Comment]{size: 64},
		cfg:          cfg,
	}
}

// nextToken gets the next token from the lexer.
func (p *Parser) nextToken() {
	p.lastLine = p.lexer.LineNumber()
	p.currentToken = p.lexer.NextToken()
}

// ParseGame parses a single game from the input.
// Returns nil if no more games are available. The error is the read error that
// ended the input, if any.
func (p *Parser) ParseGame() (*chess.Game, error) {
	// An unclosed variation in the last game must not affect this one
	p.ravDepth = 0
	p.lexer.RestartForNewGame()

	// Get first token if we haven't yet
	if p.currentToken == nil {
		p.nextToken()
	}

	game := chess.NewGame()

	// Skip to next game
	game.PrefixComment = append(p.nextComments, p.skipToNextGame()...)
	p.nextComments = nil
	game.StartLine = p.currentToken.Line

	// Text before the tags of a game is not a problem of that game. Without tags, the
	// text can be a bad first move, so the game keeps the problem.
	if p.currentToken.Type == TagToken {
		p.lexer.takeProblems()
	}

	// Parse tags
	p.parseOptTagList(game)

	// Parse moves
	moves, comments := p.parseMoveList()
	game.Moves = moves
	game.PrefixComment = append(game.PrefixComment, comments...)

	// Parse result
	game.EndLine = p.lastLine
	if p.currentToken.Type == TerminatingResult {
		game.EndLine = p.currentToken.Line
	}
	result := p.parseGameResult(game)

	// Store result in tags if not present
	if result != "" {
		if game.GetTag("Result") == "" || game.GetTag("Result") == "?" {
			game.SetTag("Result", result)
		}
	}

	// Check if we got anything
	if p.currentToken.Type == EOFToken && game.Moves == nil && len(game.Tags) == 0 {
		return nil, p.lexer.Err()
	}

	return game, nil
}

// parseGameResult parses the result at the end of a game and the comments that
// follow it. A comment belongs to this game if it starts on the line of the
// result or if no other game follows. Other comments belong to the next game.
func (p *Parser) parseGameResult(game *chess.Game) string {
	p.lexer.EndMoves()
	if p.currentToken.Type != TerminatingResult {
		game.ParseErrors, game.DoubtfulMoves = p.lexer.takeProblems()
		return ""
	}

	result := p.currentToken.TokenString
	resultLine := p.currentToken.Line
	game.ParseErrors, game.DoubtfulMoves = p.lexer.takeProblems()
	p.lexer.betweenGames = true
	p.nextToken()
	p.lexer.betweenGames = false

	var comments []*chess.Comment
	for p.currentToken.Type == CommentToken {
		if p.currentToken.Line == resultLine {
			comments = append(comments, p.currentToken.Comment)
		} else {
			p.nextComments = append(p.nextComments, p.currentToken.Comment)
		}
		p.nextToken()
	}
	if p.currentToken.Type == EOFToken {
		comments = append(comments, p.nextComments...)
		p.nextComments = nil
	}

	if lastMove := game.LastMove(); lastMove != nil {
		lastMove.AppendCommentsAfter(comments)
		lastMove.TerminatingResult = result
	} else {
		game.PrefixComment = append(game.PrefixComment, comments...)
	}
	return result
}

// skipToNextGame skips tokens until the start of a game is found.
// It returns the comments that it passes.
func (p *Parser) skipToNextGame() []*chess.Comment {
	var comments []*chess.Comment
	for {
		switch p.currentToken.Type {
		case EOFToken, TagToken, MoveToken, TerminatingResult:
			return comments
		case CommentToken:
			comments = append(comments, p.currentToken.Comment)
		}
		p.nextToken()
	}
}

// parseOptTagList parses zero or more tags and the comments near them.
func (p *Parser) parseOptTagList(game *chess.Game) {
	for {
		for p.parseTag(game) {
		}
		comments := p.parseOptCommentList()
		game.PrefixComment = append(game.PrefixComment, comments...)
		if len(comments) == 0 || p.currentToken.Type != TagToken {
			return
		}
		// A repeated tag after a comment starts the next game
		if _, repeated := game.Tags[p.currentToken.TokenString]; repeated {
			return
		}
	}
}

// parseTag parses a single tag.
func (p *Parser) parseTag(game *chess.Game) bool {
	if p.currentToken.Type == TagToken {
		tagName := p.currentToken.TokenString
		p.nextToken()

		if p.currentToken.Type == StringToken {
			tagValue := p.currentToken.TokenString
			game.SetTag(tagName, tagValue)
			p.nextToken()
		} else {
			p.lexer.report("Missing tag string for %s.", tagName)
		}
		return true
	}

	if p.currentToken.Type == StringToken {
		p.lexer.report("Missing tag name for %q.", p.currentToken.TokenString)
		p.nextToken()
		return true
	}

	return false
}

// parseMoveList parses a list of moves. It also returns the comments before
// the first move. It stops at a result, a tag, the end of a variation, or the
// end of the input.
func (p *Parser) parseMoveList() (*chess.Move, []*chess.Comment) {
	var head, tail *chess.Move
	var prefix []*chess.Comment

	for {
		comments := p.skipToMove()
		if tail == nil {
			prefix = append(prefix, comments...)
		} else {
			tail.AppendCommentsAfter(comments)
		}

		move := p.parseMoveAndVariants()
		if move == nil {
			return head, prefix
		}
		if tail == nil {
			head = move
		} else {
			tail.Next = move
			move.Prev = tail
		}
		tail = move
	}
}

// skipToMove passes move numbers and comments before a move, and returns the
// comments. It reports and discards a token that cannot occur there, because
// the end of the move list there would divide the game into two games.
func (p *Parser) skipToMove() []*chess.Comment {
	var comments []*chess.Comment
	for {
		switch p.currentToken.Type {
		case MoveToken, TerminatingResult, TagToken, EOFToken:
			return comments
		case CommentToken:
			comments = append(comments, p.currentToken.Comment)
		case MoveNumber, NAGToken:
			// Not needed: the move list gives the number, and a NAG needs a move
		case RAVStart:
			p.lexer.report("Variation without a move before it on line %d; variation skipped.", p.currentToken.Line)
			p.skipVariant()
			continue
		case RAVEnd:
			if p.ravDepth > 0 {
				return comments
			}
			p.lexer.report("Unexpected ')' on line %d.", p.currentToken.Line)
		default:
			p.lexer.report("Unexpected text in the moves on line %d.", p.currentToken.Line)
		}
		p.nextToken()
	}
}

// insertCommentsBehind puts comments directly behind a move, before its NAGs and other comments.
func insertCommentsBehind(move *chess.Move, comments []*chess.Comment) {
	if len(move.NAGs) > 0 {
		move.NAGs = slices.Insert(move.NAGs, 0, &chess.NAG{Comments: comments})
		return
	}
	move.Comments = append(comments, move.Comments...)
}

// parseMoveAndVariants parses a move with its NAGs, comments and variations.
func (p *Parser) parseMoveAndVariants() *chess.Move {
	move := p.parseMoveUnit()
	if move == nil {
		return nil
	}

	for {
		switch p.currentToken.Type {
		case NAGToken:
			p.parseOptNAGList(move)
		case CheckSymbol:
			p.parseCheckSymbols(move)
		case CommentToken:
			move.AppendCommentsAfter(p.parseOptCommentList())
		case RAVStart:
			move.Variations = append(move.Variations, p.parseOptVariantList()...)
		default:
			return move
		}
	}
}

// parseMoveUnit parses the move itself.
func (p *Parser) parseMoveUnit() *chess.Move {
	if p.currentToken.Type != MoveToken {
		return nil
	}

	move := p.currentToken.MoveDetails
	line := p.currentToken.Line
	p.nextToken()

	p.parseCheckSymbols(move)

	// Check for null move restriction
	if move.Class == chess.NullMove && p.ravDepth == 0 && !p.cfg.AllowNullMoves {
		p.lexer.report("Null move (--) on line %d is not in a variation; use -allownullmoves to accept it.", line)
	}

	return move
}

// parseCheckSymbols adds the check or mate symbol to the move. Some files write a +
// and then a #, also with an annotation between them.
func (p *Parser) parseCheckSymbols(move *chess.Move) {
	for ; p.currentToken.Type == CheckSymbol; p.nextToken() {
		move.Text = withCheckSymbol(move.Text, p.currentToken.TokenString)
		if move.SourceText != "" {
			move.SourceText = withCheckSymbol(move.SourceText, p.currentToken.TokenString)
		}
	}
}

// withCheckSymbol adds a check or mate symbol to the text of a move, which can already have
// one.
func withCheckSymbol(text, symbol string) string {
	move := strings.TrimRight(text, "+#")
	if strings.Contains(text[len(move):]+symbol, "#") {
		return move + "#"
	}
	return move + "+"
}

// parseOptCommentList parses zero or more comments.
func (p *Parser) parseOptCommentList() []*chess.Comment {
	if p.currentToken.Type != CommentToken {
		return nil
	}

	comments := p.commentLists.nextList() // most lists have only one comment
	comments[0] = p.currentToken.Comment
	p.nextToken()
	for p.currentToken.Type == CommentToken {
		comments = append(comments, p.currentToken.Comment)
		p.nextToken()
	}
	return comments
}

// parseOptNAGList parses zero or more NAGs.
func (p *Parser) parseOptNAGList(move *chess.Move) {
	// Output writes the NAGs before the comments of the move and before the variations. A comment
	// between the move and the NAG keeps its place as a NAG without a text.
	if len(move.Comments) > 0 {
		move.NAGs = append(move.NAGs, &chess.NAG{Comments: move.Comments})
		move.Comments = nil
	}
	for p.currentToken.Type == NAGToken {
		nag := &chess.NAG{
			Text: []string{p.currentToken.TokenString},
		}
		p.nextToken()

		// Gather multiple consecutive NAGs
		for p.currentToken.Type == NAGToken {
			nag.Text = append(nag.Text, p.currentToken.TokenString)
			p.nextToken()
		}

		comments := p.parseOptCommentList()
		if len(move.Variations) == 0 {
			nag.Comments = comments
		} else {
			move.AppendCommentsAfter(comments)
		}
		move.NAGs = append(move.NAGs, nag)
	}
}

// parseOptVariantList parses zero or more variations.
func (p *Parser) parseOptVariantList() []*chess.Variation {
	var variations []*chess.Variation

	for {
		if p.currentToken.Type == RAVStart && p.ravDepth >= maxVariationDepth {
			p.lexer.report("Variation nesting exceeds %d levels on line %d; variation skipped.", maxVariationDepth, p.lexer.LineNumber())
			p.skipVariant()
			continue
		}
		variation := p.parseVariant()
		if variation == nil {
			break
		}
		variations = append(variations, variation)
	}

	return variations
}

// skipVariant discards a variation and everything nested in it without recursion.
// It stops at the next tag so that an unclosed variation does not consume the next game.
func (p *Parser) skipVariant() {
	depth := 0
	for {
		switch p.currentToken.Type {
		case EOFToken, TagToken:
			return
		case RAVStart:
			depth++
		case RAVEnd:
			depth--
		}
		p.nextToken()
		if depth == 0 {
			return
		}
	}
}

// parseVariant parses a single variation.
func (p *Parser) parseVariant() *chess.Variation {
	if p.currentToken.Type != RAVStart {
		return nil
	}

	p.ravDepth++
	defer func() { p.ravDepth-- }()
	p.nextToken()

	moves, comments := p.parseMoveList()
	variation := &chess.Variation{PrefixComment: comments, Moves: moves}
	if variation.Moves == nil {
		p.lexer.report("Missing move list in variation.")
	} else if p.cfg.LichessCommentFix && len(comments) > 0 {
		// A study on lichess.org loses a comment before the first move of a variation
		variation.PrefixComment = nil
		insertCommentsBehind(moves, comments)
	}

	// Attach result and trailing comments to last move
	if p.currentToken.Type == TerminatingResult {
		result := p.currentToken.TokenString
		p.nextToken()
		comments := p.parseOptCommentList()
		if variation.Moves == nil {
			variation.PrefixComment = append(variation.PrefixComment, comments...)
		} else {
			lastMove := variation.Moves
			for lastMove.Next != nil {
				lastMove = lastMove.Next
			}
			lastMove.TerminatingResult = result
			lastMove.AppendCommentsAfter(comments)
		}
	}

	if p.currentToken.Type == RAVEnd {
		p.nextToken()
	} else {
		p.lexer.report("Missing ')' to close variation.")
	}

	variation.SuffixComment = p.parseOptCommentList()
	return variation
}

// ParseAllGames parses all games from the input.
func (p *Parser) ParseAllGames() ([]*chess.Game, error) {
	// Pre-allocate with reasonable initial capacity to reduce reallocations
	games := make([]*chess.Game, 0, 100)

	for {
		game, err := p.ParseGame()
		if err != nil {
			return games, err
		}
		if game == nil {
			break
		}
		games = append(games, game)
	}

	return games, nil
}
