// pgn-extract is a tool for searching, manipulating, and formatting chess games in PGN format.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/config"
	"github.com/lgbarn/pgn-extract-go/internal/cql"
	"github.com/lgbarn/pgn-extract-go/internal/eco"
	"github.com/lgbarn/pgn-extract-go/internal/hashing"
	"github.com/lgbarn/pgn-extract-go/internal/matching"
	"github.com/lgbarn/pgn-extract-go/internal/output"
)

// programVersion is a variable so that release builds can set it with -ldflags -X.
var programVersion = "0.1.0"

func main() {
	// The flag package calls this only after an error. The complete help would hide the message.
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Use -h for a list of the options. A value stands after a blank, such as -w 100.")
	}

	// First pass: check for -A flag to load arguments file
	// We need to do a quick scan of os.Args to find -A before full parsing
	argsFromFile := loadArgsFromFileIfSpecified()
	if len(argsFromFile) > 0 {
		// Prepend file args to os.Args (after program name, before user args)
		// This allows user args to override file args
		newArgs := make([]string, 0, 1+len(argsFromFile)+len(os.Args)-1)
		newArgs = append(newArgs, os.Args[0])
		newArgs = append(newArgs, argsFromFile...)
		newArgs = append(newArgs, os.Args[1:]...)
		os.Args = newArgs
	}

	files := parseArgs(os.Args[1:])

	if *help {
		usage()
		os.Exit(0)
	}

	if *version {
		fmt.Printf("pgn-extract-go version %s\n", programVersion)
		os.Exit(0)
	}

	cfg := config.NewConfig()
	applyFlags(cfg)
	if err := cfg.Filter.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if err := validateFlags(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if err := initSelection(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	for _, filename := range *fileListFiles {
		fileList, err := loadFileList(filename)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error loading file list %s: %v\n", filename, err)
			os.Exit(1)
		}
		files = append(files, fileList...)
	}
	var checkFiles []string
	for _, filename := range *checkFileNames {
		names, err := findCheckFiles(filename)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error opening check file %s: %v\n", filename, err)
			os.Exit(1)
		}
		checkFiles = append(checkFiles, names...)
	}
	recordInputFiles(files, checkFiles)
	cfg.Duplicate.NameFiles = max(len(files), 1)+len(checkFiles) > 1 // no files means the standard input

	cfg.Output.TagRoster = loadTagRoster(*rosterFiles)
	cfg.Annotation.EloRatings = loadPlayerList("addelotags", *eloFile)
	cfg.Annotation.FIDEIDs = loadPlayerList("addfideidtags", *fideIDFile)

	setupLogFile(cfg)

	// Create duplicate detector and load check file if needed
	detector := setupDuplicateDetector(cfg, checkFiles)

	// Load ECO classifier if specified
	ecoClassifier := loadECOClassifier(cfg)

	// Set up game filter with all criteria
	gameFilter := setupGameFilter()

	// Load variation matcher if specified
	variationMatcher := loadVariationMatcher()

	// Parse material match criteria
	materialMatcher := loadMaterialMatcher()

	// Parse CQL query
	query := parseCQLQuery()

	// Open the output files last, because this empties existing files. An error in a filter
	// must not do that.
	setupOutputFile(cfg)
	cfg.Duplicate.DuplicateFile = openGameFile(*duplicateFile, "duplicate file", cfg)

	// Set up output splitting
	var splitWriter *SplitWriter
	if splitGames > 0 {
		base := "output"
		if *outputFile != "" {
			base = strings.TrimSuffix(*outputFile, filepath.Ext(*outputFile))
		}
		pattern := *splitPattern
		if pattern == defaultSplitPattern {
			pattern = "%s_%d." + splitFileExtension(cfg)
		}
		splitWriter = NewSplitWriterWithPattern(base, splitGames, pattern)
		splitWriter.fileNumber = firstFile
		cfg.OutputFile = splitWriter
	}

	// Set up ECO-based output splitting
	var ecoSplitWriter *ECOSplitWriter
	if *ecoSplit > 0 {
		base := "output"
		if *outputFile != "" {
			base = strings.TrimSuffix(*outputFile, filepath.Ext(*outputFile))
		}
		ecoSplitWriter = NewECOSplitWriter(base, *ecoSplit, cfg, cfg.Output.ECOMaxHandles)
	}

	// Set up same-setup duplicate detection
	var setupDetector *hashing.SetupDuplicateDetector
	if *deleteSameSetup {
		setupDetector = hashing.NewSetupDuplicateDetector()
	}

	// Create processing context
	ctx := &ProcessingContext{
		cfg:              cfg,
		detector:         detector,
		setupDetector:    setupDetector,
		ecoClassifier:    ecoClassifier,
		gameFilter:       gameFilter,
		query:            query,
		variationMatcher: variationMatcher,
		materialMatcher:  materialMatcher,
		ecoSplitWriter:   ecoSplitWriter,
	}

	// All input files go into one JSON document. Split files have their own documents.
	if cfg.Output.JSONFormat && splitWriter == nil && ecoSplitWriter == nil && !*reportOnly {
		cfg.OutputFile = output.NewJSONStream(cfg.OutputFile, cfg)
	}
	cfg.NonMatchingFile = openNonMatchingFile(cfg, splitWriter != nil || ecoSplitWriter != nil)

	// Process input files or stdin
	totalGames, outputGames, duplicates := processAllInputs(ctx, files)
	sortedGames, sortedDuplicates := outputSortedGames(ctx)
	outputGames += sortedGames
	duplicates += sortedDuplicates
	if query != nil {
		for _, line := range query.Summary() {
			fmt.Fprintln(cfg.LogFile, line)
		}
	}

	// Report statistics
	if *summary || (!*quiet && !*reportOnly) {
		reportStatistics(cfg.LogFile, detector, outputGames, duplicates, totalGames)
	}

	closeOutputs(ctx, splitWriter)
	if runFailed.Load() {
		os.Exit(1)
	}
}

var splitPatternRegex = regexp.MustCompile(`^(?:[^%]|%%)*(?:%s(?:[^%]|%%)*)?%0?[0-9]*d(?:[^%]|%%)*$`)

// validateFlags reports flag values that the program cannot use.
func validateFlags() error {
	if _, _, err := parseOutputFormat(*outputFormat); err != nil {
		return err
	}
	if err := validateSplitFlags(); err != nil {
		return err
	}
	if err := validateFilterFlags(); err != nil {
		return err
	}
	if *fuzzyDepth < -1 {
		return fmt.Errorf("invalid -fuzzydepth %d: use the number of plies, or 0 for the last position", *fuzzyDepth)
	}
	if len(*rosterFiles) > 0 && *sevenTagOnly {
		return errors.New("-7 cannot be used with -R, because it has its own tags and order")
	}
	if *onlyRoster && len(*rosterFiles) == 0 {
		return errors.New("-xroster needs -R, the file with the tags to output")
	}
	for _, tag := range *removedTags {
		if err := validateTagName(tag); err != nil {
			return fmt.Errorf("invalid -detag: %w", err)
		}
	}
	if *firstGame < 1 {
		return fmt.Errorf("invalid -firstgame %d: the number of the first game is 1", *firstGame)
	}
	if *gameLimit < 0 {
		return fmt.Errorf("invalid -gamelimit %d: use the number of games to read, or 0 for no limit", *gameLimit)
	}
	if *gameLimit > 0 && *firstGame > *gameLimit {
		return fmt.Errorf("-firstgame %d is after -gamelimit %d, so there are no games", *firstGame, *gameLimit)
	}
	if *whiteToMove && *blackToMove {
		return errors.New("-wtm cannot be used with -btm, because no position has both sides to move")
	}
	if *matchPlyLimit < 0 {
		return fmt.Errorf("invalid -matchplylimit %d: use the number of plies to search, or 0 for no limit", *matchPlyLimit)
	}
	if strings.ContainsAny(*matchMark, "{}") {
		return fmt.Errorf("invalid -markmatches %q: a comment cannot have braces", *matchMark)
	}
	if strings.ContainsAny(*lineNumberMarker, "{}") {
		return fmt.Errorf("invalid -linenumbers %q: a comment cannot have braces", *lineNumberMarker)
	}
	if replacedComment != "" && *addFENComments {
		return fmt.Errorf("-F=%s cannot be used with -fencomments, which already adds a FEN after each move", replacedComment)
	}
	if *fenFormat != "" {
		if !addFinalFEN && replacedComment == "" && !*addFENComments {
			return errors.New("-fencommentformat needs -F or -fencomments")
		}
		if !fenFormatRegex.MatchString(*fenFormat) {
			return fmt.Errorf("invalid -fencommentformat %q: use one %%s for the FEN, %%%% for a percent sign, and no braces", *fenFormat)
		}
	}
	if *keepBroken && *validateMode {
		return errors.New("-keepbroken cannot be used with -validate, which skips the games with illegal moves")
	}
	if *quietPlies < 0 {
		return fmt.Errorf("invalid -quiescent %d: use the number of plies without a capture, check or promotion", *quietPlies)
	}
	if *quietPlies > 0 && *plyLimit <= 0 {
		return errors.New("-quiescent needs -plylimit, the number of plies to output")
	}
	if *jsonOutput && *appendOutput {
		return errors.New("-a cannot be used with -J, because a JSON file holds one document")
	}
	return validateNumbers()
}

// validateNumbers reports a negative number. Only -dropply can have one.
func validateNumbers() error {
	var err error
	flag.Visit(func(option *flag.Flag) {
		value, hasGet := option.Value.(flag.Getter)
		if !hasGet || option.Name == "dropply" {
			return
		}
		if number, isNumber := value.Get().(int); isNumber && number < 0 {
			err = fmt.Errorf("invalid -%s %d: use 0 or more", option.Name, number)
		}
	})
	return err
}

// validateFilterFlags reports filters that no game can pass.
func validateFilterFlags() error {
	for _, options := range []struct {
		first, second string
		both          bool
	}{
		{"checkmate", "stalemate", *checkmateFilter && *stalemateFilter},
		{"higherratedwinner", "lowerratedwinner", *higherRatedWinner && *lowerRatedWinner},
		{"nosetuptags", "onlysetuptags", *noSetupTags && *onlySetupTags},
	} {
		if options.both {
			return fmt.Errorf("-%s cannot be used with -%s, because no game has both", options.first, options.second)
		}
	}
	if *maxPly > 0 && *minPly > *maxPly {
		return fmt.Errorf("-minply %d is above -maxply %d, so there are no games", *minPly, *maxPly)
	}
	if *pieceCount == 1 {
		return errors.New("invalid -piececount 1: a position has at least 2 pieces, the kings")
	}
	return nil
}

// validateSplitFlags reports values of -#, -splitpattern and -E that the program cannot use.
func validateSplitFlags() error {
	if *ecoSplit < 0 || *ecoSplit > maxECOLevel {
		return fmt.Errorf("invalid -E %d: use a number from 1 to %d", *ecoSplit, maxECOLevel)
	}
	if splitGames > 0 && *ecoSplit > 0 {
		return errors.New("-# cannot be used with -E, because both choose the output file")
	}
	if splitGames > 0 && !splitPatternRegex.MatchString(*splitPattern) {
		return fmt.Errorf("invalid -splitpattern %q: use one %%d for the number, and optionally %%s before it for the base name", *splitPattern)
	}
	return nil
}

// fenFormatRegex matches a -fencommentformat with one %s and no other verb.
var fenFormatRegex = regexp.MustCompile(`^(?:[^%{}]|%%)*%s(?:[^%{}]|%%)*$`)

// validateTagName reports a text that cannot be the name of a tag in a PGN file.
func validateTagName(name string) error {
	isOther := func(r rune) bool { return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) }
	if name == "" || strings.ContainsFunc(name, isOther) {
		return fmt.Errorf("%q is not a tag name", name)
	}
	return nil
}

// loadTagRoster returns the tag names in the -R files, which have one name on each line. The
// comments of the C version, which start with %, are also permitted.
func loadTagRoster(filenames []string) []string {
	var roster []string
	addNames := func(r io.Reader) error {
		lines, err := readFileList(r)
		if err != nil {
			return err
		}
		names := slices.DeleteFunc(lines, matching.IsComment)
		if len(names) == 0 {
			return errors.New("it has no tag names")
		}
		for _, name := range names {
			if err := validateTagName(name); err != nil {
				return err
			}
			if !slices.Contains(roster, name) {
				roster = append(roster, name)
			}
		}
		return nil
	}
	for _, filename := range filenames {
		if err := loadLines("-R", filename, addNames); err != nil {
			fmt.Fprintf(os.Stderr, "Error loading tag roster %s: %v\n", filename, err)
			os.Exit(1)
		}
	}
	return roster
}

// loadPlayerList loads the file of an option that adds a tag for each player. It returns nil
// without a file name.
func loadPlayerList(option, filename string) map[string]string {
	if filename == "" {
		return nil
	}
	values, err := readPlayerList(filename)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading -%s %s: %v\n", option, filename, err)
		os.Exit(1)
	}
	return values
}

// readPlayerList reads a file with a player name, a tab and a value on each line. The last line
// of a player counts.
func readPlayerList(filename string) (map[string]string, error) {
	file, err := os.Open(filename) // #nosec G304 -- the user names the file
	if err != nil {
		return nil, err
	}
	defer file.Close()

	values := make(map[string]string)
	scanner := bufio.NewScanner(file)
	for number := 1; scanner.Scan(); number++ {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		name, value, _ := strings.Cut(line, "\t")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if name == "" || value == "" || strings.Contains(value, "\t") {
			return nil, fmt.Errorf("line %d: want a name, a tab and a value", number)
		}
		values[name] = value
	}
	return values, scanner.Err()
}

// closeOutputs completes the JSON documents and closes the output files. A close
// error can mean that data was not written, so it makes the run fail.
func closeOutputs(ctx *ProcessingContext, splitWriter *SplitWriter) {
	cfg := ctx.cfg
	if stream, ok := cfg.OutputFile.(*output.JSONStream); ok {
		reportWriteError(stream.Close())
	}
	if splitWriter != nil {
		reportWriteError(splitWriter.Close())
	}
	if ctx.ecoSplitWriter != nil {
		reportWriteError(ctx.ecoSplitWriter.Close())
	}
	for _, w := range []io.Writer{cfg.Duplicate.DuplicateFile, cfg.NonMatchingFile} {
		if stream, ok := w.(*output.JSONStream); ok && w != cfg.OutputFile {
			reportWriteError(stream.Close())
		}
	}
	for _, file := range openedFiles {
		reportWriteError(file.Close())
	}
}

// openedFiles holds the log, output and other files that main opened.
var openedFiles []*os.File

// setupLogFile configures the log file based on command-line flags.
func setupLogFile(cfg *config.Config) {
	if *logFile != "" {
		file, err := openForWriting(*logFile, false)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error creating log file %s: %v\n", *logFile, err)
			os.Exit(1)
		}
		cfg.LogFile = file
		openedFiles = append(openedFiles, file)
	}

	if *appendLog != "" {
		file, err := openForWriting(*appendLog, true)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error opening log file %s: %v\n", *appendLog, err)
			os.Exit(1)
		}
		cfg.LogFile = file
		openedFiles = append(openedFiles, file)
	}
}

// setupOutputFile configures the output file based on command-line flags.
func setupOutputFile(cfg *config.Config) {
	// Split output writes only to its own files, and -r writes no games, so an
	// existing file with this name must stay as it is.
	if *outputFile == "" || splitGames > 0 || *ecoSplit > 0 || *reportOnly {
		return
	}

	file, err := openOutput(*outputFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating output file %s: %v\n", *outputFile, err)
		os.Exit(1)
	}
	cfg.OutputFile = file
	openedFiles = append(openedFiles, file)
}

// openOutput opens an output file or a split file. With -a, it keeps the content of
// an existing file and appends to it.
func openOutput(filename string) (*os.File, error) {
	return openForWriting(filename, *appendOutput)
}

// gameInputs and optionInputs describe the files that the program reads. It reads the
// option inputs, such as the check file, completely before it writes a game.
var gameInputs, optionInputs []os.FileInfo

// recordInputFiles records the files that openForWriting must not change.
func recordInputFiles(files, checkFiles []string) {
	for _, filename := range files {
		if info, err := os.Stat(filename); err == nil {
			gameInputs = append(gameInputs, info)
		}
	}
	if len(files) == 0 {
		if info, err := os.Stdin.Stat(); err == nil {
			gameInputs = append(gameInputs, info)
		}
	}
	optionFiles := []string{*ecoFile, *cqlFile, *eloFile, *fideIDFile}
	optionFiles = slices.Concat(optionFiles, *argsFiles, *fileListFiles, *checkFileNames, checkFiles, *rosterFiles, *tagFiles, *variationFiles, *positionFiles)
	for _, material := range slices.Concat(*materialMatch, *materialMatchExact) {
		if isMaterialFile(material) {
			optionFiles = append(optionFiles, material)
		}
	}
	for _, filename := range optionFiles {
		if info, err := os.Stat(filename); err == nil {
			optionInputs = append(optionInputs, info)
		}
	}
}

// writtenFiles describes the files that openForWriting opened.
var writtenFiles []os.FileInfo

// openForWriting creates or replaces a file, or opens it to append to it. It returns an
// error for an input file, because the write would destroy the input, and for a file that
// the program already writes to. It permits an append to an option input, so that -a can
// add new games to the check file.
func openForWriting(filename string, appendTo bool) (*os.File, error) {
	if info, err := os.Stat(filename); err == nil && info.Mode().IsRegular() {
		isSame := func(other os.FileInfo) bool { return os.SameFile(other, info) }
		if slices.ContainsFunc(gameInputs, isSame) || (!appendTo && slices.ContainsFunc(optionInputs, isSame)) {
			return nil, &os.PathError{Op: "write", Path: filename, Err: errors.New("the program also reads this file")}
		}
		if slices.ContainsFunc(writtenFiles, isSame) {
			return nil, &os.PathError{Op: "write", Path: filename, Err: errors.New("the program already writes to this file")}
		}
	}
	var file *os.File
	var err error
	if appendTo {
		file, err = os.OpenFile(filename, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644) // #nosec G302 G304 -- the user names the output file, and other users may read it
	} else {
		file, err = os.Create(filename) // #nosec G304 -- the user names the output file
	}
	if err != nil {
		return nil, err
	}
	if info, err := file.Stat(); err == nil {
		writtenFiles = append(writtenFiles, info)
	}
	return file, nil
}

// openGameFile opens an additional output file for games, such as the duplicate file. It
// returns nil without a name. With -r it also returns nil, because that mode writes no games.
func openGameFile(filename, description string, cfg *config.Config) io.Writer {
	if filename == "" || *reportOnly {
		return nil
	}

	file, err := openForWriting(filename, false)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating %s %s: %v\n", description, filename, err)
		os.Exit(1)
	}
	openedFiles = append(openedFiles, file)
	return gameWriter(file, cfg)
}

// gameWriter returns the writer for the games in a file. In JSON, one document has all of them.
func gameWriter(file *os.File, cfg *config.Config) io.Writer {
	if cfg.Output.JSONFormat {
		return output.NewJSONStream(file, cfg)
	}
	return file
}

// openNonMatchingFile opens the file for the games that don't match. As in the C version, the name
// stdout stands for the standard output. The games that match can be there too. split reports
// that they go into split files.
func openNonMatchingFile(cfg *config.Config, split bool) io.Writer {
	switch {
	case *nonMatchingFile != "stdout" || *reportOnly:
		return openGameFile(*nonMatchingFile, "file for the games that don't match", cfg)
	case *outputFile == "" && !split:
		return cfg.OutputFile
	default:
		return gameWriter(os.Stdout, cfg)
	}
}

// setupDuplicateDetector creates and configures the duplicate detector.
func setupDuplicateDetector(cfg *config.Config, checkFiles []string) hashing.DuplicateChecker {
	if !*suppressDuplicates && *duplicateFile == "" && !*outputDupsOnly && len(*checkFileNames) == 0 {
		return nil
	}

	cfg.Duplicate.Suppress = *suppressDuplicates
	cfg.Duplicate.SuppressOriginals = *outputDupsOnly

	// The positional check has no thread-safe form, because one goroutine does all
	// duplicate detection.
	if *fuzzyDepth >= 0 {
		detector := hashing.NewPlyDepthChecker(*fuzzyDepth, cfg.Duplicate.MaxCapacity)
		loadCheckFiles(checkFiles, cfg, func(game *chess.Game) { detector.CheckAndAdd(game, nil) })
		return detector
	}

	// Load the check files into a temporary non-thread-safe detector
	if len(*checkFileNames) > 0 {
		tempDetector := hashing.NewDuplicateDetector(false, cfg.Duplicate.MaxCapacity)
		loadCheckFiles(checkFiles, cfg, func(game *chess.Game) { tempDetector.CheckAndAdd(game, replayGame(game)) })

		// Create thread-safe detector and load from temporary detector
		detector := hashing.NewThreadSafeDuplicateDetector(false, cfg.Duplicate.MaxCapacity)
		detector.LoadFromDetector(tempDetector)
		return detector
	}

	// No check file - create empty thread-safe detector
	return hashing.NewThreadSafeDuplicateDetector(false, cfg.Duplicate.MaxCapacity)
}

// tagLineRegex matches a line with a tag, such as [Event "x"].
var tagLineRegex = regexp.MustCompile(`(?m)^\s*\[\s*\w+\s*"`)

// findCheckFiles returns the PGN files that the -c option names: the file itself, or the files in
// a list with one name on each line. As in the C version, a file that ends in .pgn is not a list.
// A file with tags is not a list either. A pipe is no list, because the program can read it only once.
func findCheckFiles(filename string) ([]string, error) {
	info, err := os.Stat(filename)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(filepath.Ext(filename), ".pgn") || !info.Mode().IsRegular() {
		return []string{filename}, nil
	}
	file, err := os.Open(filename) // #nosec G304 -- the user names the file
	if err != nil {
		return nil, err
	}
	defer file.Close()

	hasTags := tagLineRegex.MatchReader(bufio.NewReader(file))
	// /dev/stdin can keep its offset when the program opens it again.
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	if hasTags {
		return []string{filename}, nil
	}
	return loadFileList(filename)
}

// loadCheckFiles calls add for each game in the check files. It has the games of only one file in
// memory.
func loadCheckFiles(files []string, cfg *config.Config, add func(*chess.Game)) {
	if len(files) == 0 {
		return
	}
	count := 0
	for _, filename := range files {
		file, err := os.Open(filename) // #nosec G304 -- the user names the file
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error opening check file %s: %v\n", filename, err)
			os.Exit(1)
		}
		for _, game := range processInput(file, filename, cfg) {
			game.SourceFile = filename
			add(game)
			count++
		}
		_ = file.Close() // the program only read it
	}
	if cfg.Verbosity > 0 {
		fmt.Fprintf(cfg.LogFile, "Loaded %d games from check file\n", count)
	}
}

// loadECOClassifier loads the ECO classification file if specified.
func loadECOClassifier(cfg *config.Config) *eco.ECOClassifier {
	if *ecoFile == "" {
		return nil
	}

	classifier := eco.NewECOClassifier()
	if err := classifier.LoadFromFile(*ecoFile); err != nil {
		fmt.Fprintf(os.Stderr, "Error loading ECO file %s: %v\n", *ecoFile, err)
		os.Exit(1)
	}

	if cfg.Verbosity > 0 {
		fmt.Fprintf(cfg.LogFile, "Loaded %d ECO entries\n", classifier.EntriesLoaded())
	}
	cfg.AddECO = true

	return classifier
}

// setupGameFilter creates and configures the game filter with all criteria.
func setupGameFilter() *matching.GameFilter {
	filter := matching.NewGameFilter()
	filter.SetUseSoundex(*useSoundex)
	filter.SetSubstringMatch(*tagSubstring)

	// Load tag criteria files if specified
	for _, filename := range *tagFiles {
		if err := loadLines("-t", filename, filter.LoadTags); err != nil {
			fmt.Fprintf(os.Stderr, "Error loading tag file %s: %v\n", filename, err)
			os.Exit(1)
		}
	}

	// Add individual filter criteria
	filter.AddPlayerFilter(*playerFilter...)
	filter.AddWhiteFilter(*whiteFilter...)
	filter.AddBlackFilter(*blackFilter...)
	filter.AddAnnotatorFilter(*annotatorFilter...)
	filter.AddECOFilter(*ecoFilter...)
	filter.AddResultFilter(*resultFilter...)
	filter.AddTimeControlFilter(*timeFilter...)
	filter.AddHashCodeFilter(*hashCodeFilter...)
	if err := filter.AddDateFilters(*dateFilter...); err != nil {
		fmt.Fprintf(os.Stderr, "Error: -Td %v\n", err)
		os.Exit(1)
	}
	if err := addPositionFilters(filter); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	return filter
}

// addValues calls add for each value of an option that is not empty. An error names the option.
func addValues(option string, values []string, add func(string) error) error {
	for _, value := range values {
		if value == "" {
			continue
		}
		if err := add(value); err != nil {
			return fmt.Errorf("%s %w", option, err)
		}
	}
	return nil
}

// addPositionFilters adds the positions of the options to the positions of the tag file. A
// game must have one of all these positions.
func addPositionFilters(filter *matching.GameFilter) error {
	err := errors.Join(
		addValues("-Tf", *fenFilter, filter.AddFENFilter),
		addValues("-fenpatterni", *invertedFENFilter, func(fen string) error { return filter.AddPatternFilter(fen, true) }),
		addValues("-H", *positionHashFilter, filter.PositionMatcher.AddHashCode),
	)
	if err != nil {
		return err
	}
	positions := filter.PositionMatcher
	for _, filename := range *positionFiles {
		if err := loadLines("-x", filename, positions.Load); err != nil {
			return fmt.Errorf("position file %s: %w", filename, err)
		}
	}

	switch {
	case *whiteToMove:
		positions.SideToMove = chess.WhiteToMove
	case *blackToMove:
		positions.SideToMove = chess.BlackToMove
	}
	positions.StartPly = *matchStartPly
	positions.PlyLimit = *matchPlyLimit
	positions.MainLineOnly = *noVariations
	return nil
}

// loadVariationMatcher loads the variation file if specified.
func loadVariationMatcher() *matching.VariationMatcher {
	if len(*variationFiles) == 0 {
		return nil
	}

	matcher := matching.NewVariationMatcher()

	// Set matchAnywhere option if specified
	if *varAnywhere {
		matcher.SetMatchAnywhere(true)
	}
	matcher.SetExactOrder(*varExactOrder)

	for _, filename := range *variationFiles {
		if err := loadLines("-v", filename, matcher.Load); err != nil {
			fmt.Fprintf(os.Stderr, "Error loading variation file %s: %v\n", filename, err)
			os.Exit(1)
		}
	}

	return matcher
}

// loadMaterialMatcher returns the material of the options, or nil without them. A position
// must have the material of one of them.
func loadMaterialMatcher() *matching.MaterialMatcher {
	matcher := matching.NewMaterialMatcher()
	addPatternOrFile := func(option string, exact bool) func(string) error {
		load := func(r io.Reader) error { return matcher.Load(r, !exact) }
		return func(value string) error {
			if !isMaterialFile(value) {
				return matcher.AddPattern(value, exact)
			}
			if err := loadLines(option, value, load); err != nil {
				return fmt.Errorf("file %s: %w", value, err)
			}
			return nil
		}
	}
	err := errors.Join(
		addValues("-z", *materialMatch, addPatternOrFile("-z", false)),
		addValues("-y", *materialMatchExact, addPatternOrFile("-y", true)),
		addValues("-materialy", *materialForWhite, func(text string) error { return matcher.AddDescription(text, false) }),
		addValues("-materialz", *materialForEachColor, func(text string) error { return matcher.AddDescription(text, true) }),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if !matcher.HasCriteria() {
		return nil
	}
	return matcher
}

// isMaterialFile reports whether the value of -y or -z names a file with material
// descriptions, as in the C version, and is not a pattern such as QR:qrr.
func isMaterialFile(value string) bool {
	if matching.ValidateMaterialPattern(value) == nil {
		return false
	}
	_, err := os.Stat(value)
	return err == nil
}

// parseCQLQuery parses the CQL query from file or command line.
func parseCQLQuery() *cql.Query {
	queryStr := *cqlQuery

	if *cqlFile != "" {
		content, err := os.ReadFile(*cqlFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading CQL file %s: %v\n", *cqlFile, err)
			os.Exit(1)
		}
		queryStr = strings.TrimSpace(string(content))
	}

	if queryStr == "" {
		return nil
	}

	query, err := cql.Parse(queryStr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing CQL query: %v\n", err)
		os.Exit(1)
	}

	return query
}

// processAllInputs processes the input files, or stdin when there are none.
func processAllInputs(ctx *ProcessingContext, files []string) (totalGames, outputGames, duplicates int) {
	if len(files) == 0 {
		totalGames, outputGames, duplicates = processStream(os.Stdin, "stdin", ctx)
	} else {
		for _, filename := range files {
			if stopRequested() || gamesLeft() <= 0 {
				break
			}

			file, err := os.Open(filename) //nolint:gosec // G304: CLI tool opens user-specified files
			if err != nil {
				runFailed.Store(true)
				fmt.Fprintf(os.Stderr, "Error opening file %s: %v\n", filename, err)
				continue
			}

			total, out, dup := processStream(file, filename, ctx)
			totalGames += total
			outputGames += out
			duplicates += dup

			_ = file.Close() // cleanup on exit
		}
	}

	return totalGames, outputGames, duplicates
}

// reportStatistics writes the final statistics.
func reportStatistics(w io.Writer, detector hashing.DuplicateChecker, outputGames, duplicates, totalGames int) {
	if detector != nil && !*reportOnly {
		fmt.Fprintf(w, "%d game(s) output, %d duplicate(s) out of %d.\n", outputGames, duplicates, totalGames)
	} else {
		fmt.Fprintf(w, "%d game(s) matched out of %d.\n", GetMatchedCount(), totalGames)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, "Usage: pgn-extract [options] [input-files...]\n\n")
	fmt.Fprintf(os.Stderr, "A tool for manipulating chess games in PGN format.\n\n")
	fmt.Fprintf(os.Stderr, "Options:\n")
	flag.PrintDefaults()
	fmt.Fprintf(os.Stderr, "\nOutput formats (-W):\n")
	fmt.Fprintf(os.Stderr, "  san      Standard Algebraic Notation (default)\n")
	fmt.Fprintf(os.Stderr, "  lalg     Long algebraic (e2e4)\n")
	fmt.Fprintf(os.Stderr, "  halg     Hyphenated long algebraic (e2-e4)\n")
	fmt.Fprintf(os.Stderr, "  elalg    Enhanced long algebraic (Ng1f3)\n")
	fmt.Fprintf(os.Stderr, "  xlalg    Enhanced long algebraic with - or x (Ng1-f3, Nf6xd5, e5xd6ep)\n")
	fmt.Fprintf(os.Stderr, "  xolalg   The same as xlalg, but O-O and O-O-O for castling\n")
	fmt.Fprintf(os.Stderr, "  xlalgc   The same as xlalg, but with the letter of a captured piece (Bb4xNc3)\n")
	fmt.Fprintf(os.Stderr, "  xolalgc  The same as xolalg, but with the letter of a captured piece\n")
	fmt.Fprintf(os.Stderr, "  uci      UCI format\n")
	fmt.Fprintf(os.Stderr, "  epd      Extended Position Description\n")
	fmt.Fprintf(os.Stderr, "  fen      FEN sequence\n")
	fmt.Fprintf(os.Stderr, "  cm       Chessmaster format\n")
	fmt.Fprintf(os.Stderr, "  source   The moves as they are in the input\n")
	fmt.Fprintf(os.Stderr, "After san, elalg, xlalg, xolalg, xlalgc and xolalgc you can add the letters for a pawn,\n")
	fmt.Fprintf(os.Stderr, "knight, bishop, rook, queen and king in your language, for example sanBSLTDK.\n")
}

// parseArgs sets the options and returns the input files. The flag package stops at the
// first file name, so parseArgs continues after each one. All arguments after "--" are
// file names.
func parseArgs(args []string) []string {
	var files []string
	for {
		if err := flag.CommandLine.Parse(args); err != nil {
			os.Exit(2)
		}
		rest := flag.Args()
		if len(rest) == 0 {
			return files
		}
		last := ""
		if parsed := len(args) - len(rest); parsed > 0 {
			last = args[parsed-1]
		}
		if last == "--" {
			return append(files, rest...)
		}
		// In commands of the C version, the depth is the next argument after -splitvariants.
		isDepth := (last == "-splitvariants" || last == "--splitvariants") && parseSplitVariants(rest[0]) == nil
		if !isDepth {
			files = append(files, rest[0])
		}
		args = rest[1:]
	}
}

// loadFileList reads a list of PGN file paths from a file.
// Returns the list of file paths, skipping empty lines.
func loadFileList(filename string) ([]string, error) {
	file, err := os.Open(filename) //nolint:gosec // G304: CLI tool opens user-specified files
	if err != nil {
		return nil, err
	}
	defer file.Close()

	return readFileList(file)
}

// readFileList returns the lines of a list, without empty lines and comments.
func readFileList(r io.Reader) ([]string, error) {
	var files []string
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		// Skip empty lines and comments
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		files = append(files, line)
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return files, nil
}
