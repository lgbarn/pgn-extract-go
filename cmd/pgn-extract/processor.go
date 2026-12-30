// processor.go - Game processing and output functions
package main

import (
	"container/list"
	"errors"
	"fmt"
	"io"
	"iter"
	"math"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/config"
	"github.com/lgbarn/pgn-extract-go/internal/cql"
	"github.com/lgbarn/pgn-extract-go/internal/eco"
	"github.com/lgbarn/pgn-extract-go/internal/hashing"
	"github.com/lgbarn/pgn-extract-go/internal/matching"
	"github.com/lgbarn/pgn-extract-go/internal/output"
	"github.com/lgbarn/pgn-extract-go/internal/parser"
	"github.com/lgbarn/pgn-extract-go/internal/processing"
	"github.com/lgbarn/pgn-extract-go/internal/worker"
)

// withOutputFile temporarily redirects output to a different writer, executes fn,
// then restores the original output file. This eliminates the repeated pattern of
// saving, swapping, and restoring the output file.
func withOutputFile(cfg *config.Config, w io.Writer, fn func()) {
	original := cfg.OutputFile
	cfg.OutputFile = w
	fn()
	cfg.OutputFile = original
}

// runFailed records that an input or output operation failed. main then exits with
// status 1 after it processes the remaining input.
var runFailed atomic.Bool

var firstWriteError sync.Once

// reportWriteError records a write error and prints the first one. The next errors
// usually have the same cause, such as a full disk.
func reportWriteError(err error) {
	if err == nil {
		return
	}
	runFailed.Store(true)
	firstWriteError.Do(func() {
		fmt.Fprintf(os.Stderr, "Error writing output: %v\n", err)
	})
}

// ProcessingContext holds all processing state
type ProcessingContext struct {
	cfg              *config.Config
	detector         hashing.DuplicateChecker
	setupDetector    *hashing.SetupDuplicateDetector
	ecoClassifier    *eco.ECOClassifier
	gameFilter       *matching.GameFilter
	query            *cql.Query
	variationMatcher *matching.VariationMatcher
	materialMatcher  *matching.MaterialMatcher
	ecoSplitWriter   *ECOSplitWriter
	unsorted         []foundGame // the games that a query with "sort" found
}

// foundGame is a game that the program writes after it has read all input files.
type foundGame struct {
	worker.ProcessResult
	inputFile string
}

// SplitWriter handles writing to multiple output files.
// NOT thread-safe: Only accessed from the single result-consumer goroutine in outputGamesParallel.
type SplitWriter struct {
	baseName     string
	pattern      string // filename pattern with %s for base and %d for number
	gamesPerFile int
	currentFile  *os.File
	fileNumber   int
	gameCount    int
	json         *output.JSONStream // JSON document in the current file, or nil
}

// defaultSplitPattern is the filename pattern of split files with games. Other files have
// another extension.
const defaultSplitPattern = "%s_%d.pgn"

// splitFileExtension returns the extension of the split files, which tells what they hold.
func splitFileExtension(cfg *config.Config) string {
	if cfg.Output.JSONFormat {
		return "json"
	}
	switch cfg.Output.Format {
	case config.FEN:
		return "fen"
	case config.EPD:
		return "epd"
	case config.CM:
		return "cm"
	default:
		return "pgn"
	}
}

// NewSplitWriter creates a new split writer with default pattern
func NewSplitWriter(baseName string, gamesPerFile int) *SplitWriter {
	return NewSplitWriterWithPattern(baseName, gamesPerFile, defaultSplitPattern)
}

// NewSplitWriterWithPattern creates a new split writer with a custom filename pattern
func NewSplitWriterWithPattern(baseName string, gamesPerFile int, pattern string) *SplitWriter {
	return &SplitWriter{
		baseName:     baseName,
		pattern:      pattern,
		gamesPerFile: gamesPerFile,
		fileNumber:   1,
	}
}

// Write implements io.Writer
func (sw *SplitWriter) Write(p []byte) (n int, err error) {
	if err := sw.openFile(); err != nil {
		return 0, err
	}
	return sw.currentFile.Write(p)
}

// openFile opens the first file, or the next file when the current one is full.
func (sw *SplitWriter) openFile() error {
	if sw.currentFile != nil {
		if sw.gameCount < sw.gamesPerFile {
			return nil
		}
		err := sw.Close()
		sw.currentFile = nil
		sw.fileNumber++
		if err != nil {
			return err
		}
	}
	file, err := openOutput(splitFilename(sw.pattern, sw.baseName, sw.fileNumber))
	if err != nil {
		return err
	}
	sw.currentFile = file
	sw.gameCount = 0
	return nil
}

// splitFilename fills in a filename pattern. The %s for the base name is optional.
func splitFilename(pattern, baseName string, number int) string {
	if strings.Contains(strings.ReplaceAll(pattern, "%%", ""), "%s") {
		return fmt.Sprintf(pattern, baseName, number)
	}
	return fmt.Sprintf(pattern, number)
}

// WriteGame writes a game to the current file. For JSON output, each file holds one
// complete document.
func (sw *SplitWriter) WriteGame(game *chess.Game, cfg *config.Config) error {
	if !cfg.Output.JSONFormat {
		err := output.OutputGameTo(game, cfg, sw)
		sw.IncrementGameCount()
		return err
	}
	if err := sw.openFile(); err != nil {
		return err
	}
	if sw.json == nil {
		sw.json = output.NewJSONStream(sw.currentFile, cfg)
	}
	sw.gameCount++
	return sw.json.WriteGame(game)
}

// IncrementGameCount should be called after each game is written
func (sw *SplitWriter) IncrementGameCount() {
	sw.gameCount++
}

// Close completes the JSON document, if there is one, and closes the current file.
func (sw *SplitWriter) Close() error {
	if sw.currentFile == nil {
		return nil
	}
	var jsonErr error
	if sw.json != nil {
		jsonErr = sw.json.Close()
		sw.json = nil
	}
	return errors.Join(jsonErr, sw.currentFile.Close())
}

// lruFileEntry represents an entry in the LRU file handle cache.
type lruFileEntry struct {
	ecoPrefix string
	file      *os.File
	element   *list.Element
	json      *output.JSONStream // JSON document in this file, or nil
}

// ECOSplitWriter writes games to different files based on ECO code.
// NOT thread-safe: Only accessed from the single result-consumer goroutine in outputGamesParallel.
type ECOSplitWriter struct {
	baseName   string
	level      int // the number of characters of the ECO code: 1=A-E, 2=A0-E9, 3=A00-E99
	files      map[string]*lruFileEntry
	cfg        *config.Config
	lruList    *list.List
	maxHandles int
}

// NewECOSplitWriter creates a new ECO-based split writer.
func NewECOSplitWriter(baseName string, level int, cfg *config.Config, maxHandles int) *ECOSplitWriter {
	if maxHandles <= 0 {
		maxHandles = 128
	}
	return &ECOSplitWriter{
		baseName:   baseName,
		level:      level,
		files:      make(map[string]*lruFileEntry),
		cfg:        cfg,
		lruList:    list.New(),
		maxHandles: maxHandles,
	}
}

// ecoOutput writes to the file of one ECO prefix. It opens the file again if the
// handle cache closed it.
type ecoOutput struct {
	writer    *ECOSplitWriter
	ecoPrefix string
}

// Write implements io.Writer
func (o ecoOutput) Write(p []byte) (int, error) {
	file, err := o.writer.getOrCreateFile(o.ecoPrefix)
	if err != nil {
		return 0, err
	}
	return file.Write(p)
}

// WriteGame writes a game to the appropriate ECO-based file. For JSON output, each
// file holds one document, which Close completes.
func (ew *ECOSplitWriter) WriteGame(game *chess.Game) error {
	dst := ecoOutput{ew, ew.getECOPrefix(game)}
	if !ew.cfg.Output.JSONFormat {
		return output.OutputGameTo(game, ew.cfg, dst)
	}

	if _, err := ew.getOrCreateFile(dst.ecoPrefix); err != nil {
		return err
	}
	entry := ew.files[dst.ecoPrefix]
	if entry.json == nil {
		entry.json = output.NewJSONStream(dst, ew.cfg)
	}
	return entry.json.WriteGame(game)
}

// maxECOLevel is the highest level of an ECOSplitWriter, as in the C version.
const maxECOLevel = 10

// ecoPrefixRegex matches an ECO code or the start of one. Some databases divide the codes further,
// such as B12j1.
var ecoPrefixRegex = regexp.MustCompile(`^(?:[a-e][0-9]{2}[0-9a-z]*|[a-e][0-9]?$)`)

// getECOPrefix returns the first characters of the ECO code: one for level 1 (A to E),
// two for level 2 (A0 to E9), three for level 3 (A00 to E99), and more for the longer codes of
// some databases. The prefix becomes part of a file name, so it has only letters and digits, and
// the result for text that is not a code is "unknown".
func (ew *ECOSplitWriter) getECOPrefix(game *chess.Game) string {
	eco := strings.ToLower(game.ECO())
	prefix := ecoPrefixRegex.FindString(eco[:min(len(eco), ew.level)])
	if prefix == "" {
		return "unknown"
	}
	return strings.ToUpper(prefix[:1]) + prefix[1:]
}

// getOrCreateFile gets an existing file or creates a new one for the given ECO prefix.
// Uses LRU cache to limit open file handles.
func (ew *ECOSplitWriter) getOrCreateFile(ecoPrefix string) (*os.File, error) {
	entry, exists := ew.files[ecoPrefix]

	// Case 1: Entry exists and file is open
	if exists && entry.file != nil {
		// Move to front (most recently used)
		ew.lruList.MoveToFront(entry.element)
		return entry.file, nil
	}

	filename := fmt.Sprintf("%s_%s.%s", ew.baseName, ecoPrefix, splitFileExtension(ew.cfg))

	// Case 2: Entry exists but file was evicted (closed) - reopen in append mode
	if exists && entry.file == nil {
		file, err := os.OpenFile(filename, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644) //nolint:gosec // G304: filename is derived from user-specified base name, G302: 0644 is appropriate for user-created output files
		if err != nil {
			return nil, err
		}
		entry.file = file
		// Re-add to LRU list (element was removed during eviction)
		entry.element = ew.lruList.PushFront(entry)
		ew.evictIfNeeded()
		return file, nil
	}

	// Case 3: New entry - open file
	file, err := openOutput(filename)
	if err != nil {
		return nil, err
	}

	// Create new entry and add to front of LRU list
	newEntry := &lruFileEntry{
		ecoPrefix: ecoPrefix,
		file:      file,
	}
	newEntry.element = ew.lruList.PushFront(newEntry)
	ew.files[ecoPrefix] = newEntry

	// Evict least recently used if we've exceeded maxHandles
	ew.evictIfNeeded()

	return file, nil
}

// evictIfNeeded evicts the least recently used file handle if we've exceeded maxHandles.
func (ew *ECOSplitWriter) evictIfNeeded() {
	if ew.lruList.Len() <= ew.maxHandles {
		return
	}

	// Evict from back (least recently used)
	back := ew.lruList.Back()
	if back == nil {
		return
	}

	entry, ok := back.Value.(*lruFileEntry)
	if !ok {
		return
	}
	if entry.file != nil {
		_ = entry.file.Close() // cleanup on eviction
		entry.file = nil
	}

	// Remove from LRU list but keep entry in map for potential reopen
	ew.lruList.Remove(back)
	entry.element = nil // Defensive: element is no longer in the list
}

// Close completes the JSON documents, if there are any, and closes all open files.
func (ew *ECOSplitWriter) Close() error {
	var lastErr error
	for _, entry := range ew.files {
		if entry.json != nil {
			if err := entry.json.Close(); err != nil {
				lastErr = err
			}
			entry.json = nil
		}
	}
	for _, entry := range ew.files {
		if entry.file != nil {
			if err := entry.file.Close(); err != nil {
				lastErr = err
			}
		}
	}
	return lastErr
}

// FileCount returns the number of files created.
func (ew *ECOSplitWriter) FileCount() int {
	return len(ew.files)
}

// OpenHandleCount returns the number of currently open file handles.
func (ew *ECOSplitWriter) OpenHandleCount() int {
	return ew.lruList.Len()
}

// processInput parses games from a reader
func processInput(r io.Reader, name string, cfg *config.Config) []*chess.Game {
	cfg.CurrentInputFile = name

	p := newGameParser(r, cfg)
	defer p.Close()
	games, _ := parseBatch(p, name, cfg, 0, math.MaxInt)
	return games
}

// parseBatchSize is the number of games that processStream holds in memory.
const parseBatchSize = 512

// maxParsers limits the number of goroutines that parse games. The other work on the games takes
// longer, so more parsers would need more memory and not save time.
const maxParsers = 8

// gameParser returns the games of an input one after the other, and nil after the last one.
type gameParser interface {
	ParseGame() (*chess.Game, error)
	Close()
}

// newGameParser returns a parser for r. It parses in the background if there is more than one worker.
func newGameParser(r io.Reader, cfg *config.Config) gameParser {
	if n := numWorkers(); n > 1 {
		return parser.NewParallelParser(r, cfg, min(n, maxParsers))
	}
	return simpleParser{parser.NewParser(r, cfg)}
}

// simpleParser is a gameParser without goroutines.
type simpleParser struct{ *parser.Parser }

func (simpleParser) Close() {}

// numWorkers returns the value of -workers, or the number of processor cores.
func numWorkers() int {
	if *workers > 0 {
		return *workers
	}
	return runtime.NumCPU()
}

// processStream parses and outputs the games from r in batches. It stops
// at the -gamelimit, or when it has all games that -stopafter or -selectonly
// asks for, so total counts only the games up to there. The parser can have read a little more of r.
// Split output uses a single batch, because a split file can replace the input file.
func processStream(r io.Reader, name string, ctx *ProcessingContext) (total, outputGames, duplicates int) {
	cfg := ctx.cfg
	cfg.CurrentInputFile = name

	limit := parseBatchSize
	_, split := cfg.OutputFile.(*SplitWriter)
	input, canBatch := snapshotInput(r)
	if split || ctx.ecoSplitWriter != nil || !canBatch {
		limit = math.MaxInt
	}

	p := newGameParser(input, cfg)
	defer p.Close()
	for more := true; more && gamesLeft() > 0; {
		var games []*chess.Game
		games, more = parseBatch(p, name, cfg, total, min(limit, gamesLeft()))
		total += len(games)

		out, dup := outputGamesWithProcessing(games, ctx)
		outputGames += out
		duplicates += dup

		if stopRequested() {
			break
		}
	}
	return total, outputGames, duplicates
}

// stopRequested reports whether the run found all games that -stopafter or -selectonly
// asks for.
func stopRequested() bool {
	matched := GetMatchedCount()
	return (*stopAfter > 0 && matched >= int64(*stopAfter)) ||
		(lastSelectedNumber > 0 && matched >= int64(lastSelectedNumber))
}

// snapshotInput prevents the parser from reading the output of this run. It
// stops a regular file at its current size, because output can go to that file.
// It returns false for a pipe, which the caller must read to the end before it
// writes, because "cat *.pgn" can send the output file back as input.
func snapshotInput(r io.Reader) (io.Reader, bool) {
	file, ok := r.(*os.File)
	if !ok {
		return r, true
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return r, false
	}
	offset, err := file.Seek(0, io.SeekCurrent)
	if err != nil {
		return r, false
	}
	return io.LimitReader(file, info.Size()-offset), true
}

// parseBatch parses up to limit games.
// parsed is the number of games already read from this input.
// It returns false when the input has no more games.
func parseBatch(p gameParser, name string, cfg *config.Config, parsed, limit int) ([]*chess.Game, bool) {
	var games []*chess.Game
	for len(games) < limit {
		game, err := p.ParseGame()
		if err != nil {
			runFailed.Store(true)
			fmt.Fprintf(os.Stderr, "Error parsing %s: %v\n", name, err)
			return games, false
		}
		if game == nil {
			return games, false
		}
		games = append(games, game)

		if err := checkStartPosition(game, cfg); err != nil {
			fmt.Fprintf(cfg.LogFile, "%s: game %d: %v\n", name, parsed+len(games), err)
		}
	}
	return games, true
}

// outputGamesWithProcessing outputs games with optional filtering, ECO classification, and duplicate detection.
// Returns the number of games output and the number of duplicates found.
func outputGamesWithProcessing(games []*chess.Game, ctx *ProcessingContext) (int, int) {
	// Use parallel processing for multiple workers and enough games
	inOrder := ctx.query != nil && ctx.query.InOrder()
	if n := numWorkers(); n > 1 && len(games) > 2 && !inOrder {
		return outputGamesParallel(games, ctx, n)
	}

	return outputGamesSequential(games, ctx)
}

// outputGamesSequential processes games sequentially (single-threaded).
func outputGamesSequential(games []*chess.Game, ctx *ProcessingContext) (int, int) {
	outputCount := 0
	duplicateCount := 0

	for i, game := range games {
		if stopRequested() {
			break
		}

		item, ok := newWorkItem(game, i, ctx.cfg)
		if !ok {
			continue
		}

		out, dup := consumeResult(processGameWorker(item, ctx), ctx)
		outputCount += out
		duplicateCount += dup
	}

	return outputCount, duplicateCount
}

// newWorkItem counts a game of the input and prepares it for a worker. It returns false
// if -firstgame excludes the game and no file wants the games that do not match.
func newWorkItem(game *chess.Game, index int, cfg *config.Config) (worker.WorkItem, bool) {
	position := IncrementGamePosition()
	game.Number = int(position)
	excluded := position < int64(*firstGame)
	return worker.WorkItem{Game: game, Index: index, Excluded: excluded}, !excluded || cfg.NonMatchingFile != nil
}

// consumeResult handles one filtered game: it reports problems, detects duplicates
// and writes the game. The sequential and the parallel path call it from one
// goroutine and in input order, so both give the same output.
// Returns (output count, duplicate count).
func consumeResult(result worker.ProcessResult, ctx *ProcessingContext) (int, int) {
	game := result.Game

	if result.Skipped {
		if !*quiet && result.Error != nil {
			fmt.Fprintf(ctx.cfg.LogFile, "%s: skipping game at line %d: %v\n", ctx.cfg.CurrentInputFile, game.StartLine, result.Error)
		}
		return 0, 0
	}
	if !*quiet && result.Error != nil {
		fmt.Fprintf(ctx.cfg.LogFile, "%s: game at line %d: %v\n", ctx.cfg.CurrentInputFile, game.StartLine, result.Error)
	}
	for _, message := range result.Query.Messages {
		fmt.Fprintln(ctx.cfg.LogFile, message)
	}

	// The first game with a setup is the first matched one in input order, so this check
	// cannot be in a worker.
	sameSetup := result.Matched && ctx.setupDetector != nil && ctx.setupDetector.CheckAndAdd(game)

	if !result.Matched || sameSetup {
		outputNonMatchingGame(game, ctx.cfg)
		return 0, 0
	}

	if *reportOnly {
		matchedCount.Add(1)
		return 1, 0
	}

	if ctx.query != nil && ctx.query.Sorts() {
		ctx.unsorted = append(ctx.unsorted, foundGame{result, ctx.cfg.CurrentInputFile})
		return 0, 0
	}
	return handleGameOutput(game, result.Board, ctx)
}

// outputSortedGames writes the games of a query with "sort", the best ones first.
// Returns (output count, duplicate count).
func outputSortedGames(ctx *ProcessingContext) (outputCount, duplicateCount int) {
	slices.SortStableFunc(ctx.unsorted, func(a, b foundGame) int { return ctx.query.Compare(a.Query, b.Query) })
	for _, found := range ctx.unsorted {
		if stopRequested() {
			break
		}
		ctx.cfg.CurrentInputFile = found.inputFile
		out, dup := handleGameOutput(found.Game, found.Board, ctx)
		outputCount += out
		duplicateCount += dup
	}
	return outputCount, duplicateCount
}

// outputNonMatchingGame outputs a game to the non-matching file if configured.
func outputNonMatchingGame(game *chess.Game, cfg *config.Config) {
	if cfg.NonMatchingFile == nil {
		return
	}
	withOutputFile(cfg, cfg.NonMatchingFile, func() {
		for g := range gamesToOutput(game, cfg) {
			reportWriteError(writeGame(g, cfg))
		}
	})
}

// writeGame writes one game to cfg.OutputFile. For JSON output, that is a JSONStream
// or a SplitWriter, which add the game to the document of the file.
func writeGame(game *chess.Game, cfg *config.Config) error {
	switch dst := cfg.OutputFile.(type) {
	case *output.JSONStream:
		return dst.WriteGame(game)
	case *SplitWriter:
		return dst.WriteGame(game, cfg)
	default:
		return output.OutputGameTo(game, cfg, dst)
	}
}

// handleGameOutput handles duplicate detection and game output.
// Returns (output count, duplicate count).
func handleGameOutput(game *chess.Game, board *chess.Board, ctx *ProcessingContext) (int, int) {
	cfg := ctx.cfg

	// Detection uses the complete game, so it comes before the changes for output.
	isDuplicate := false
	if ctx.detector != nil {
		if board == nil {
			board = replayGame(game)
		}
		game.SourceFile = cfg.CurrentInputFile
		isDuplicate = ctx.detector.CheckAndAdd(game, board)
	}

	// -U outputs only the duplicates. All other modes output only the unique games.
	selected := ctx.detector == nil || isDuplicate != shouldOutputUnique(cfg)
	if selected {
		selected = isNumberSelected(int(IncrementMatchedCount()))
	}

	if !*suppressMatched && (selected || isDuplicate) {
		for g := range gamesToOutput(game, cfg) {
			if isDuplicate {
				outputDuplicateGame(g, cfg)
			}
			if selected {
				outputGameWithECOSplit(g, cfg, ctx.ecoSplitWriter)
			}
		}
	}

	outputs, duplicates := 0, 0
	if isDuplicate {
		duplicates = 1
	}
	if selected && !*suppressMatched {
		outputs = 1
	}
	return outputs, duplicates
}

// gamesToOutput applies the -splitvariants option, and then the move truncation to
// each game. The first game is the main line. It makes one game at a time, because
// the games of a split repeat their moves and can be much larger than the input.
func gamesToOutput(game *chess.Game, cfg *config.Config) iter.Seq[*chess.Game] {
	return func(yield func(*chess.Game) bool) {
		if !cfg.SplitVariants {
			if truncateMoves(game, cfg) {
				updateAnnotations(game, cfg)
			}
			yield(game)
			return
		}
		for g := range processing.SplitVariations(game, cfg.SplitDepthLimit) {
			truncateMoves(g, cfg)
			updateAnnotations(g, cfg)
			if !yield(g) {
				return
			}
		}
	}
}

// withoutBraces makes a text that can be in a comment.
var withoutBraces = strings.NewReplacer("{", "(", "}", ")")

// shouldOutputUnique returns true if unique (non-duplicate) games should be output.
func shouldOutputUnique(cfg *config.Config) bool {
	return !cfg.Duplicate.SuppressOriginals
}

// outputDuplicateGame outputs a game to the duplicate file if configured. If the program reads
// several files, comments name the file of the game and the file with its first copy.
func outputDuplicateGame(game *chess.Game, cfg *config.Config) {
	if cfg.Duplicate.DuplicateFile == nil {
		return
	}
	if cfg.Duplicate.NameFiles {
		comments := game.PrefixComment
		game.PrefixComment = append([]*chess.Comment{
			{Text: "From: " + withoutBraces.Replace(game.SourceFile)},
			{Text: "First found in: " + withoutBraces.Replace(game.FirstFile)},
		}, comments...)
		defer func() { game.PrefixComment = comments }()
	}
	withOutputFile(cfg, cfg.Duplicate.DuplicateFile, func() {
		reportWriteError(writeGame(game, cfg))
	})
}

// outputGamesParallel processes games using a worker pool for parallel execution.
//
// Concurrency model: Multiple worker goroutines process games in parallel, but all results
// are consumed by a single goroutine (the main function body below). This ensures that
// non-thread-safe components (JSONStream, ECOSplitWriter, SplitWriter) are only
// accessed from one goroutine, avoiding data races without requiring synchronization.
// The consumer holds a result until all earlier games are complete, so the output has
// the order of the input.
func outputGamesParallel(games []*chess.Game, ctx *ProcessingContext, numWorkers int) (int, int) {
	outputCount := 0
	duplicateCount := 0

	processFunc := func(item worker.WorkItem) worker.ProcessResult {
		return processGameWorker(item, ctx)
	}

	bufferSize := min(len(games), 100)
	pool := worker.NewPool(numWorkers, bufferSize, processFunc)
	pool.Start()

	go func() {
		submitted := 0
		for _, game := range games {
			if stopRequested() {
				break
			}

			item, ok := newWorkItem(game, submitted, ctx.cfg)
			if !ok {
				continue
			}

			pool.Submit(item)
			submitted++
		}
		pool.Close()
	}()

	early := make(map[int]worker.ProcessResult) // results that wait for an earlier game
	next := 0                                   // index of the next game to consume

	for result := range pool.Results() {
		if stopRequested() {
			pool.Stop()
			continue
		}

		early[result.Index] = result
		for !stopRequested() {
			ready, ok := early[next]
			if !ok {
				break
			}
			delete(early, next)
			next++

			out, dup := consumeResult(ready, ctx)
			outputCount += out
			duplicateCount += dup
		}
	}

	return outputCount, duplicateCount
}

// processGameWorker applies the filters to one game. The parallel path calls it in
// a worker goroutine, so it must not change shared state.
func processGameWorker(item worker.WorkItem, ctx *ProcessingContext) worker.ProcessResult {
	filterResult := applyFilters(item.Game, ctx)
	matched := filterResult.Matched && !filterResult.SkipOutput && !item.Excluded
	if matched {
		addMatchInfo(item.Game, filterResult.Positions, ctx.cfg)
		filterResult.Query.Annotate(item.Game)
	}

	result := worker.ProcessResult{
		Game:         item.Game,
		Index:        item.Index,
		Matched:      matched,
		Skipped:      filterResult.SkipOutput,
		Board:        filterResult.Board,
		Query:        filterResult.Query,
		ShouldOutput: matched && !*reportOnly,
	}
	if filterResult.ErrorMessage != "" {
		result.Error = errors.New(filterResult.ErrorMessage)
	}
	return result
}

// outputGameWithECOSplit writes a game to its ECO file or to the output file.
func outputGameWithECOSplit(game *chess.Game, cfg *config.Config, ecoWriter *ECOSplitWriter) {
	if ecoWriter != nil {
		reportWriteError(ecoWriter.WriteGame(game))
		return
	}
	reportWriteError(writeGame(game, cfg))
}
