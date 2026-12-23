// processor.go - Game processing and output functions
package main

import (
	"container/list"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/config"
	"github.com/lgbarn/pgn-extract-go/internal/cql"
	"github.com/lgbarn/pgn-extract-go/internal/eco"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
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
	cqlNode          cql.Node
	variationMatcher *matching.VariationMatcher
	materialMatcher  *matching.MaterialMatcher
	ecoSplitWriter   *ECOSplitWriter
	jsonOut          *output.JSONStream // JSON document of the run; nil for one document per input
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

// defaultSplitPattern is the filename pattern of split files. JSON output replaces .pgn
// with .json.
const defaultSplitPattern = "%s_%d.pgn"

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
	if strings.Contains(pattern, "%s") {
		return fmt.Sprintf(pattern, baseName, number)
	}
	return fmt.Sprintf(pattern, number)
}

// WriteJSONGame adds a game to the JSON document in the current file. Each file
// holds one complete document.
func (sw *SplitWriter) WriteJSONGame(game *chess.Game, cfg *config.Config) error {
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
	level      int // 1=A-E, 2=A0-E9, 3=A00-E99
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

// getECOPrefix extracts the ECO prefix based on the configured level.
func (ew *ECOSplitWriter) getECOPrefix(game *chess.Game) string {
	eco := game.ECO()
	if eco == "" || strings.ContainsAny(eco, "/\\") { // the prefix becomes part of a filename
		return "unknown"
	}

	switch ew.level {
	case 1:
		// Just the letter: A, B, C, D, E
		if len(eco) >= 1 {
			return string(eco[0])
		}
	case 2:
		// Letter + first digit: A0, A1, ..., E9
		if len(eco) >= 2 {
			return eco[:2]
		}
	case 3:
		// Full code: A00, A01, ..., E99
		if len(eco) >= 3 {
			return eco[:3]
		}
	}

	return eco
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

	extension := "pgn"
	if ew.cfg.Output.JSONFormat {
		extension = "json"
	}
	filename := fmt.Sprintf("%s_%s.%s", ew.baseName, ecoPrefix, extension)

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

	games, _ := parseBatch(parser.NewParser(r, cfg), name, cfg, 0, 0)
	return games
}

// parseBatchSize is the number of games that processStream holds in memory.
const parseBatchSize = 512

// processStream parses and outputs the games from r in batches. It stops
// reading when -stopafter is satisfied, so total counts only the games read.
// Split output uses a single batch, because a split file can replace the input file.
func processStream(r io.Reader, name string, ctx *ProcessingContext) (total, outputGames, duplicates int) {
	cfg := ctx.cfg
	cfg.CurrentInputFile = name

	limit := parseBatchSize
	_, split := cfg.OutputFile.(*SplitWriter)
	input, canBatch := snapshotInput(r)
	if split || ctx.ecoSplitWriter != nil || !canBatch {
		limit = 0
	}

	if cfg.Output.JSONFormat && ctx.jsonOut == nil && !split && ctx.ecoSplitWriter == nil && !*reportOnly {
		ctx.jsonOut = output.NewJSONStream(cfg.OutputFile, cfg)
		defer func() {
			reportWriteError(ctx.jsonOut.Close())
			ctx.jsonOut = nil
		}()
	}

	p := parser.NewParser(input, cfg)
	for more := true; more; {
		var games []*chess.Game
		games, more = parseBatch(p, name, cfg, total, limit)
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

// stopRequested reports whether the run found the number of games in -stopafter.
func stopRequested() bool {
	return *stopAfter > 0 && matchedCount.Load() >= int64(*stopAfter)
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

// parseBatch parses up to limit games, or all games when limit is 0.
// parsed is the number of games already read from this input.
// It returns false when the input has no more games.
func parseBatch(p *parser.Parser, name string, cfg *config.Config, parsed, limit int) ([]*chess.Game, bool) {
	var games []*chess.Game
	for limit == 0 || len(games) < limit {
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

		if fen, ok := game.Tags["FEN"]; ok {
			if _, err := engine.NewBoardFromFEN(fen); err != nil {
				fmt.Fprintf(cfg.LogFile, "%s: game %d: invalid FEN tag, using the standard initial position: %v\n", name, parsed+len(games), err)
			}
		}
	}
	return games, true
}

// outputGamesWithProcessing outputs games with optional filtering, ECO classification, and duplicate detection.
// Returns the number of games output and the number of duplicates found.
func outputGamesWithProcessing(games []*chess.Game, ctx *ProcessingContext) (int, int) {
	numWorkers := *workers
	if numWorkers <= 0 {
		numWorkers = runtime.NumCPU()
	}

	// Use parallel processing for multiple workers and enough games
	if numWorkers > 1 && len(games) > 2 {
		return outputGamesParallel(games, ctx, numWorkers)
	}

	return outputGamesSequential(games, ctx)
}

// outputGamesSequential processes games sequentially (single-threaded).
func outputGamesSequential(games []*chess.Game, ctx *ProcessingContext) (int, int) {
	outputCount := 0
	duplicateCount := 0

	var jsonGames []*chess.Game

	for i, game := range games {
		if stopRequested() {
			break
		}

		// Track game position (1-indexed) and check if it should be processed
		position := int(IncrementGamePosition())
		if !checkGamePosition(position) {
			continue
		}

		out, dup := consumeResult(processGameWorker(worker.WorkItem{Game: game, Index: i}, ctx), ctx, &jsonGames)
		outputCount += out
		duplicateCount += dup
	}

	outputJSONGames(jsonGames, ctx)

	return outputCount, duplicateCount
}

// consumeResult handles one filtered game: it reports problems, detects duplicates
// and writes the game. The sequential and the parallel path call it from one
// goroutine and in input order, so both give the same output.
// Returns (output count, duplicate count).
func consumeResult(result worker.ProcessResult, ctx *ProcessingContext, jsonGames *[]*chess.Game) (int, int) {
	game := result.Game

	if result.Skipped {
		if !*quiet && result.Error != nil {
			fmt.Fprintf(os.Stderr, "Skipping game: %v\n", result.Error)
		}
		return 0, 0
	}
	if !*quiet && result.Error != nil {
		fmt.Fprintf(ctx.cfg.LogFile, "%s: game at line %d: %v\n", ctx.cfg.CurrentInputFile, game.StartLine, result.Error)
	}

	// The first game with a setup is the one in input order, so this check cannot
	// be in a worker.
	sameSetup := ctx.setupDetector != nil && ctx.setupDetector.CheckAndAdd(game)

	if !result.Matched || sameSetup {
		outputNonMatchingGame(game, ctx.cfg)
		return 0, 0
	}

	if *reportOnly {
		matchedCount.Add(1)
		return 1, 0
	}

	gameInfo, _ := result.GameInfo.(*GameAnalysis) //nolint:errcheck // type assertion ok-bool, nil is valid fallback
	return handleGameOutput(game, result.Board, gameInfo, ctx, jsonGames)
}

// outputJSONGames writes the collected games to the JSON output.
func outputJSONGames(games []*chess.Game, ctx *ProcessingContext) {
	if len(games) == 0 {
		return
	}
	cfg := ctx.cfg
	sw, split := cfg.OutputFile.(*SplitWriter)
	switch {
	case split:
		for _, game := range games {
			reportWriteError(sw.WriteJSONGame(game, cfg))
		}
	case ctx.jsonOut != nil:
		for _, game := range games {
			reportWriteError(ctx.jsonOut.WriteGame(game))
		}
	default:
		reportWriteError(output.OutputGamesJSON(games, cfg, cfg.OutputFile))
	}
}

// outputNonMatchingGame outputs a game to the non-matching file if configured.
func outputNonMatchingGame(game *chess.Game, cfg *config.Config) {
	if cfg.NonMatchingFile == nil {
		return
	}
	withOutputFile(cfg, cfg.NonMatchingFile, func() {
		reportWriteError(writeGame(game, cfg))
	})
}

// writeGame writes one game to cfg.OutputFile. For JSON output, it adds the game to
// the document of the file, or writes a single object if there is no document.
func writeGame(game *chess.Game, cfg *config.Config) error {
	if stream, ok := cfg.OutputFile.(*output.JSONStream); ok {
		return stream.WriteGame(game)
	}
	if cfg.Output.JSONFormat {
		return output.OutputGameJSON(game, cfg)
	}
	return output.OutputGameTo(game, cfg, cfg.OutputFile)
}

// handleGameOutput handles duplicate detection and game output.
// Returns (output count, duplicate count).
func handleGameOutput(game *chess.Game, board *chess.Board, gameInfo *GameAnalysis, ctx *ProcessingContext, jsonGames *[]*chess.Game) (int, int) {
	cfg := ctx.cfg

	// Detection uses the complete game, so it comes before the changes for output.
	isDuplicate := false
	if ctx.detector != nil {
		if board == nil {
			board = replayGame(game)
		}
		isDuplicate = ctx.detector.CheckAndAdd(game, board)
	}

	games := gamesToOutput(game, cfg)
	duplicates := 0
	if isDuplicate {
		duplicates = 1
		for _, g := range games {
			outputDuplicateGame(g, cfg)
		}
	}

	// -U outputs only the duplicates. All other modes output only the unique games.
	if ctx.detector != nil && isDuplicate == shouldOutputUnique(cfg) {
		return 0, duplicates
	}

	for _, g := range games {
		outputGameWithECOSplit(g, cfg, gameInfo, jsonGames, ctx.ecoSplitWriter)
	}
	matchedCount.Add(1)
	return 1, duplicates
}

// gamesToOutput applies the move truncation and -splitvariants options to a game.
// The first game returned is the main line.
func gamesToOutput(game *chess.Game, cfg *config.Config) []*chess.Game {
	changed := truncateMoves(game)
	games := []*chess.Game{game}
	if cfg.SplitVariants {
		games = processing.SplitVariations(game)
		changed = true
	}
	if changed {
		for _, g := range games {
			updateAnnotations(g, cfg)
		}
	}
	return games
}

// shouldOutputUnique returns true if unique (non-duplicate) games should be output.
func shouldOutputUnique(cfg *config.Config) bool {
	return !cfg.Duplicate.SuppressOriginals
}

// outputDuplicateGame outputs a game to the duplicate file if configured.
func outputDuplicateGame(game *chess.Game, cfg *config.Config) {
	if cfg.Duplicate.DuplicateFile == nil {
		return
	}
	withOutputFile(cfg, cfg.Duplicate.DuplicateFile, func() {
		reportWriteError(writeGame(game, cfg))
	})
}

// outputGamesParallel processes games using a worker pool for parallel execution.
//
// Concurrency model: Multiple worker goroutines process games in parallel, but all results
// are consumed by a single goroutine (the main function body below). This ensures that
// non-thread-safe components (jsonGames slice, ECOSplitWriter, SplitWriter) are only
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

			// Track game position (1-indexed) and check if it should be processed
			position := int(IncrementGamePosition())
			if !checkGamePosition(position) {
				continue
			}

			pool.Submit(worker.WorkItem{Game: game, Index: submitted})
			submitted++
		}
		pool.Close()
	}()

	// jsonGames is only appended to from this single consumer goroutine (not thread-safe).
	var jsonGames []*chess.Game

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

			out, dup := consumeResult(ready, ctx, &jsonGames)
			outputCount += out
			duplicateCount += dup
		}
	}

	outputJSONGames(jsonGames, ctx)

	return outputCount, duplicateCount
}

// processGameWorker applies the filters to one game. The parallel path calls it in
// a worker goroutine, so it must not change shared state.
func processGameWorker(item worker.WorkItem, ctx *ProcessingContext) worker.ProcessResult {
	filterResult := applyFilters(item.Game, ctx)

	result := worker.ProcessResult{
		Game:         item.Game,
		Index:        item.Index,
		Matched:      filterResult.Matched && !filterResult.SkipOutput,
		Skipped:      filterResult.SkipOutput,
		Board:        filterResult.Board,
		GameInfo:     filterResult.GameInfo,
		ShouldOutput: filterResult.Matched && !filterResult.SkipOutput && !*reportOnly,
	}
	if filterResult.ErrorMessage != "" {
		result.Error = errors.New(filterResult.ErrorMessage)
	}
	return result
}

// outputGameWithECOSplit writes a game to its ECO file or to the output file. For JSON
// output without ECO files, it adds the game to jsonGames.
func outputGameWithECOSplit(game *chess.Game, cfg *config.Config, _ *GameAnalysis, jsonGames *[]*chess.Game, ecoWriter *ECOSplitWriter) {
	switch {
	case ecoWriter != nil:
		reportWriteError(ecoWriter.WriteGame(game))
	case cfg.Output.JSONFormat:
		*jsonGames = append(*jsonGames, game)
	default:
		reportWriteError(writeGame(game, cfg))
		if sw, ok := cfg.OutputFile.(*SplitWriter); ok {
			sw.IncrementGameCount()
		}
	}
}
