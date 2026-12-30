// flags.go - Command-line flag definitions and configuration
package main

import (
	"errors"
	"flag"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/config"
)

var (
	// Output options
	outputFile   = flag.String("o", "", "Output file (default: stdout)")
	appendOutput = flag.Bool("a", false, "Append to output file instead of overwrite")
	sevenTagOnly = flag.Bool("7", false, "Output only the seven tag roster")
	noTags       = flag.Bool("notags", false, "Don't output any tags")
	rosterFiles  = fileFlag("R", "Output first the tags in this `file`, which has one name per line")
	onlyRoster   = flag.Bool("xroster", false, "Output only the tags in the -R file")
	removedTags  = listFlag("detag", "Don't output this `tag` (repeat the option for more tags)")
	lineLength   = flag.Int("w", 80, "Maximum line length")
	outputFormat = flag.String("W", "", "Output format: "+formatNames)
	jsonOutput   = flag.Bool("J", false, "Output in JSON format")
	splitGames   int // -#: the number of games in a file, or 0
	firstFile    int // -#: the number of the first file

	// Content options
	noComments   = flag.Bool("C", false, "Don't output comments")
	noNAGs       = flag.Bool("N", false, "Don't output NAGs")
	noVariations = flag.Bool("V", false, "Don't output variations")
	noResults    = flag.Bool("noresults", false, "Don't output results")
	noClocks     = flag.Bool("noclocks", false, "Strip clock annotations from comments")
	noNumbers    = flag.Bool("nomovenumbers", false, "Don't output move numbers")
	noChecks     = flag.Bool("nochecks", false, "Don't output check and mate signs (+ and #)")

	// Duplicate detection
	suppressDuplicates = flag.Bool("D", false, "Suppress duplicate games")
	duplicateFile      = flag.String("d", "", "Output duplicates to this file")
	outputDupsOnly     = flag.Bool("U", false, "Output only duplicates (suppress unique games)")
	checkFileNames     = fileFlag("c", "Check `file` for duplicate detection: a PGN file, or a list of PGN files with one name on each line")
	duplicateCapacity  = flag.Int("duplicate-capacity", 0, "Maximum duplicate hash table entries (0 = unlimited)")

	// ECO classification
	ecoFile = flag.String("e", "", "ECO classification file (PGN format)")

	// Filtering options
	tagFiles        = fileFlag("t", "Tag criteria `file` for filtering")
	playerFilter    = listFlag("p", "Filter by player `name` (either color; repeat the option for more names)")
	whiteFilter     = listFlag("Tw", "Filter by White player `name` (repeat the option for more names)")
	blackFilter     = listFlag("Tb", "Filter by Black player `name` (repeat the option for more names)")
	annotatorFilter = listFlag("Ta", "Filter by annotator `name` (repeat the option for more names)")
	dateFilter      = listFlag("Td", "Filter by the start of the `date`, or by a date after b (before) or a (after), such as 1962.03 or b1962")
	ecoFilter       = listFlag("Te", "Filter by the start of the ECO `code` (repeat the option for more codes)")
	resultFilter    = listFlag("Tr", "Filter by `result`: 1-0, 0-1 or 1/2 (repeat the option for more results)")
	timeFilter      = listFlag("Tt", "Filter by the start of the TimeControl tag `value` (repeat the option for more values)")
	hashCodeFilter  = listFlag("Th", "Filter by the start of the HashCode tag `value` (repeat the option for more values)")
	negateMatch     = flag.Bool("n", false, "Output games that DON'T match criteria")
	useSoundex      = flag.Bool("S", false, "Also match names that sound the same (players, annotators, events and sites)")
	tagSubstring    = flag.Bool("tagsubstr", false, "Match any part of the tag values in the -t file, not only the start")

	// Positions
	fenFilter          = listFlag("Tf", "Filter by `position`: a FEN, which can have wildcards (repeat the option for more positions)")
	invertedFENFilter  = listFlag("fenpatterni", "Filter by `position`, also with exchanged colors (repeat the option for more positions)")
	positionHashFilter = listFlag("H", "Filter by the Polyglot hash `code` of a position (repeat the option for more codes)")
	positionFiles      = fileFlag("x", "Match the positions in this `file`: a FEN, or the moves to the position")
	whiteToMove        = flag.Bool("wtm", false, "Match positions only with White to move")
	blackToMove        = flag.Bool("btm", false, "Match positions only with Black to move")
	matchPlyLimit      = flag.Int("matchplylimit", 0, "Look for positions only in the first N plies (0 = no limit)")
	matchStartPly      = flag.Int("matchstartply", 0, "Look for positions only from ply N on, such as 3 for the position after White's second move")
	matchMark          = flag.String("markmatches", "", "Add this comment at the position that matches. FEN adds the FEN of the position")
	addLabelTag        = flag.Bool("addlabeltag", false, "Add a MatchLabel tag with the label of the FENPattern line that matches")

	// Ply/move bounds
	minPly    = flag.Int("minply", 0, "Minimum ply count")
	maxPly    = flag.Int("maxply", 0, "Maximum ply count (0 = no limit)")
	minMoves  = flag.Int("minmoves", 0, "Minimum number of moves")
	maxMoves  = flag.Int("maxmoves", 0, "Maximum number of moves (0 = no limit)")
	exactPly  = numberFlag("exactply", "Exact ply count to match")
	exactMove = numberFlag("exactmoves", "Exact move count to match")
	plyRange  = flag.String("plyrange", "", "Ply range to match (e.g., '20-40')")
	moveRange = flag.String("moverange", "", "Move range to match (e.g., '10-20')")
	stopAfter = flag.Int("stopafter", 0, "Stop after matching N games")
	firstGame = flag.Int("firstgame", 1, "Start with game N of the input. The games before it don't match")
	gameLimit = flag.Int("gamelimit", 0, "Read only the first N games of the input (0 = no limit)")

	// Move truncation and range
	dropPly    = flag.Int("dropply", 0, "Remove first N plies from output. A negative number keeps only the last plies: -1 keeps the last one")
	plyLimit   = flag.Int("plylimit", 0, "Limit output to first N plies")
	quietPlies = flag.Int("quiescent", 0, "With -plylimit, continue until N plies have no capture, check or promotion")
	startPly   = flag.Int("startply", 0, "Begin output at ply N (skip earlier moves)")
	dropBefore = flag.String("dropbefore", "", "Drop moves before comment matching this string")

	// Game selection controls
	selectOnly   = flag.String("selectonly", "", "Output only the matched games with these numbers, such as 1:10,15")
	skipMatching = flag.String("skipmatching", "", "Don't output the matched games with these numbers, such as 1:10,15")

	// Games that don't match
	nonMatchingFile = flag.String("nonmatching", "", "Write the games that don't match to this file, or to the standard output for the name stdout")
	suppressMatched = flag.Bool("suppressmatched", false, "Don't output the games that match (see -nonmatching)")

	// Ending filters
	checkmateFilter = flag.Bool("checkmate", false, "Only output games ending in checkmate")
	stalemateFilter = flag.Bool("stalemate", false, "Only output games ending in stalemate")

	// Game feature filters
	fiftyMoveFilter      = flag.Bool("fifty", false, "Games with 50-move rule")
	repetitionFilter     = flag.Bool("repetition", false, "Games with 3-fold repetition")
	underpromotionFilter = flag.Bool("underpromotion", false, "Games with underpromotion")
	commentedFilter      = flag.Bool("commented", false, "Only games with comments")
	higherRatedWinner    = flag.Bool("higherratedwinner", false, "Higher-rated player won")
	lowerRatedWinner     = flag.Bool("lowerratedwinner", false, "Lower-rated player won")

	// Extended draw rules
	seventyFiveMoveFilter = flag.Bool("75", false, "Games with 75-move rule (automatic draw)")
	fiveFoldRepFilter     = flag.Bool("repetition5", false, "Games with 5-fold repetition")
	insufficientFilter    = flag.Bool("insufficient", false, "Games ending with insufficient mating material")

	// Material odds detection
	materialOddsFilter = flag.Bool("odds", false, "Games played at material odds (unequal starting material)")

	// Setup tag filtering
	noSetupTags   = flag.Bool("nosetuptags", false, "Exclude games with SetUp tag")
	onlySetupTags = flag.Bool("onlysetuptags", false, "Only match games with SetUp tag")

	// Same setup deletion
	deleteSameSetup = flag.Bool("deletesamesetup", false, "Remove games with identical starting positions")

	// CQL filter
	cqlQuery = flag.String("cql", "", "CQL query to filter games by position patterns")
	cqlFile  = flag.String("cql-file", "", "File containing CQL query")

	// Variation matching
	variationFiles = fileFlag("v", "Match the move sequences in this `file` from the first move, in any move order (see -P and -vanywhere)")

	// Material matching
	materialMatch        = listFlag("z", "Match positions with at least this `material`, such as QR:qrr (repeat the option for more material). A file has descriptions as in -materialz")
	materialMatchExact   = listFlag("y", "Match positions with exactly this `material`, such as QR:qrr (repeat the option for more material). A file has descriptions as in -materialy")
	materialForWhite     = listFlag("materialy", "Match positions with this `material`: first the white pieces and then the black pieces, such as \"QR2P+ QB1N1P=\" (repeat the option for more material)")
	materialForEachColor = listFlag("materialz", "Match positions with this `material` as in -materialy, also with exchanged colors (repeat the option for more material)")
	addMatchTag          = flag.Bool("addmatchtag", false, "Add a MaterialMatch tag with the side that has the first pieces of the material: White or Black")
	pieceCount           = flag.Int("piececount", 0, "Match games reaching exactly N pieces on board")

	// Variation matching options
	varAnywhere   = flag.Bool("vanywhere", false, "Match -v move sequences at any point in the game")
	varExactOrder = flag.Bool("P", false, "Match -v move sequences only in the given move order")

	// Annotations
	addPlyCount       = flag.Bool("plycount", false, "Add PlyCount tag")
	addTotalPlyCount  = flag.Bool("totalplycount", false, "Add a TotalPlyCount tag with the number of plies, also those in variations")
	addFENComments    = flag.Bool("fencomments", false, "Add FEN comment after each move")
	addHashComments   = flag.Bool("hashcomments", false, "Add position hash after each move")
	addEvaluation     = flag.Bool("evaluation", false, "Add a simple evaluation after each move: the values of the pieces, and 0.1 for each legal move, for White minus Black")
	addHashcodeTag    = flag.Bool("addhashcode", false, "Add HashCode tag")
	addFinalFEN       bool   // -F
	replacedComment   string // -F=TEXT
	fenFormat         = flag.String("fencommentformat", "", "Format of the comments with a FEN, such as [%s]: %s is the FEN and %% a percent sign")
	addFENCastling    = flag.Bool("addfencastling", false, "Add castling rights to a FEN tag that has none, if a king and a rook are on their usual start squares")
	legalEnPassant    = flag.Bool("nofauxep", false, "Don't output the en passant square in a FEN if no pawn can capture there")
	lineNumberMarker  = flag.String("linenumbers", "", "Add a comment with this `marker` and the first and last line of the game in its input file, such as {marker:1:20}")
	commentLines      = flag.Bool("commentlines", false, "Output each comment on its own line")
	lichessCommentFix = flag.Bool("lichesscommentfix", false, "Move the comments at the start of a variation behind its first move, because lichess.org studies lose them")
	eloFile           = flag.String("addelotags", "", "Add WhiteElo and BlackElo tags from a `file` with a player name, a tab and a rating on each line")
	fideIDFile        = flag.String("addfideidtags", "", "Add WhiteFideId and BlackFideId tags from a `file` with a player name, a tab and a FIDE number on each line")

	// Tag management
	fixResultTags = flag.Bool("fixresulttags", false, "Fix inconsistent result tags")
	fixTagStrings = flag.Bool("fixtagstrings", false, "Fix malformed tag strings")

	// Validation
	strictMode     = flag.Bool("strict", false, "Only output games that parse without errors")
	validateMode   = flag.Bool("validate", false, "Verify all moves are legal")
	fixableMode    = flag.Bool("fixable", false, "Attempt to fix common issues")
	keepBroken     = flag.Bool("keepbroken", false, "End a game before its first illegal move, and put the moves from there on in a comment")
	noBadResults   = flag.Bool("nobadresults", false, "Skip games with a Result tag that differs from the result after the moves")
	allowNullMoves = flag.Bool("allownullmoves", false, "Accept null moves (--) in the main line")

	// Logging
	logFile    = flag.String("l", "", "Write the messages about games and the game count to this file")
	appendLog  = flag.String("L", "", "Append the messages about games and the game count to this file")
	reportOnly = flag.Bool("r", false, "Report errors without extracting games")

	// Other options
	quiet   = flag.Bool("s", false, "Silent mode (no game count)")
	summary = flag.Bool("summary", false, "Print the game count, also with -s or -r")
	help    = flag.Bool("h", false, "Show help")
	version = flag.Bool("version", false, "Show version")

	// Performance options
	workers = flag.Int("workers", 0, "Number of worker threads (0 = auto-detect based on CPU cores)")

	// File input options
	fileListFiles = fileFlag("f", "Process the PGN files in this `file`, which has one name per line")
	// Note: -A flag is handled manually before flag.Parse() in loadArgsFromFileIfSpecified
	argsFiles = fileFlag("A", "Read command-line arguments from this `file` (one or more per line, # for comments)")

	// ECO-based output splitting
	ecoSplit      = flag.Int("E", 0, "Split output by the first N characters of the ECO code: 1=A-E, 2=A0-E9, 3=A00-E99, 4 to 10 for longer codes such as B12j1")
	ecoMaxHandles = flag.Int("eco-max-handles", 128, "Maximum open file handles for ECO splitting")

	// Split output filename pattern
	splitPattern = flag.String("splitpattern", defaultSplitPattern, "Filename pattern for split output (use %s for base, %d for number)")

	// Chess960 support
	chess960Mode = flag.Bool("chess960", false, "Write castling as in Chess960: UCI moves to the rook, and rook files in a FEN, such as HAha (Shredder-FEN)")

	// Nested comments
	nestedComments = flag.Bool("nestedcomments", false, "Allow nested comments in PGN parsing")

	// Fuzzy duplicate detection
	fuzzyDepth = numberFlag("fuzzydepth", "Match duplicates by the position at this ply depth, or by the last position for 0. Without this option all moves must be the same")

	// Variation splitting
	splitVariants = new(bool)
	splitDepth    int // the depth of the variations to split, or 0 for all variations

	// Commands of the C version can have this option. The C version then stores the table of games in a file.
	_ = flag.Bool("Z", false, "No effect. The table for duplicates always stays in memory")
)

// noNumber is the value of an option that can have the number 0, if the command does not have the option.
const noNumber = -1

// longNames has the options with a second name in the C version, which is usually a long one.
var longNames = map[string]string{
	"50":           "fifty",
	"M":            "checkmate",
	"checkfile":    "c",
	"duplicates":   "d",
	"help":         "h",
	"json":         "J",
	"linelength":   "w",
	"nocomments":   "C",
	"noduplicates": "D",
	"nonags":       "N",
	"nounique":     "U",
	"novars":       "V",
	"output":       "o",
	"quiet":        "s",
	"seven":        "7",
	"seventyfive":  "75",
}

func init() {
	for long, short := range longNames {
		flag.Var(flag.Lookup(short).Value, long, "Same as -"+short)
	}
	flag.Func("append", "Add the games to the end of this `file`. Same as -a -o file", parseAppend)
	flag.Func("#", "Split output into files of `N` games each. A second number, such as 250,100, is the number of the first file", parseSplitGames)
	flag.BoolFunc("splitvariants", "Output each variation as a separate game. With a depth, such as -splitvariants 1, only the variations to this depth", parseSplitVariants)
	flag.Var(flag.Lookup("p").Value, "Tp", "Same as -p `name`")
	flag.Var(flag.Lookup("Tf").Value, "fenpattern", "Same as -Tf `position`")
	flag.BoolFunc("F", "Add the FEN of the final position as a comment. With text, such as -F=here, replace the comments that have this text by the FEN of their position", parseFinalFEN)
}

// listFlag defines an option that can occur more than once. It returns all values.
func listFlag(name, usage string) *[]string {
	var values []string
	flag.Func(name, usage, func(value string) error {
		values = append(values, value)
		return nil
	})
	return &values
}

// numberFlag defines an option for a number from 0 on. Without the option, the number is noNumber.
func numberFlag(name, usage string) *int {
	number := flag.Int(name, noNumber, usage)
	flag.Lookup(name).DefValue = "0" // so that the help does not name noNumber, which is not permitted
	return number
}

// fileFlag defines an option for a file that can occur more than once. It returns all names. An
// empty name means no file.
func fileFlag(name, usage string) *[]string {
	var names []string
	flag.Func(name, usage, func(value string) error {
		if value != "" {
			names = append(names, value)
		}
		return nil
	})
	return &names
}

// parseAppend stores the value of -append. The option -a has no value, so the next option can be
// here by mistake.
func parseAppend(filename string) error {
	if filename == "" || strings.HasPrefix(filename, "-") {
		return errors.New("use the name of the output file")
	}
	*outputFile, *appendOutput = filename, true
	return nil
}

// parseSplitGames stores the value of -#: the number of games in a file, and optionally the
// number of the first file.
func parseSplitGames(value string) error {
	first := "1"
	games, second, hasSecond := strings.Cut(value, ",")
	if hasSecond {
		first = second
	}
	var err1, err2 error
	splitGames, err1 = strconv.Atoi(games)
	firstFile, err2 = strconv.Atoi(first)
	if err1 != nil || err2 != nil || splitGames < 0 || firstFile < 0 {
		return errors.New("use the number of games in a file, and optionally a comma and the number of the first file, such as 250,100")
	}
	return nil
}

// parseSplitVariants stores the value of -splitvariants, which is a depth or, for the option
// alone, "true".
func parseSplitVariants(value string) error {
	*splitVariants, splitDepth = value != "false", 0
	if value == "true" || value == "false" {
		return nil
	}
	var err error
	if splitDepth, err = strconv.Atoi(value); err != nil || splitDepth < 0 {
		return errors.New("use the depth of the variations, or 0 for all variations")
	}
	return nil
}

// parseFinalFEN stores the value of -F, which is a text or, for -F alone, "true".
func parseFinalFEN(value string) error {
	text := strings.Join(strings.Fields(value), " ")
	if text == "" {
		return errors.New("the text of the comments is empty")
	}
	addFinalFEN = text == "true"
	replacedComment = ""
	if !addFinalFEN {
		replacedComment = text
	}
	return nil
}

// applyFlags applies command-line flags to the configuration.
func applyFlags(cfg *config.Config) {
	applyTagOutputFlags(cfg)
	applyContentFlags(cfg)
	applyOutputFormatFlags(cfg)
	applyMoveBoundsFlags(cfg)
	applyAnnotationFlags(cfg)
	applyFilterFlags(cfg)
	applyPhase4Flags(cfg)
	applyDuplicateFlags(cfg)

	if *quiet {
		cfg.Verbosity = 0
	}
	cfg.CheckOnly = *reportOnly
}

// applyPhase4Flags applies Phase 4 feature flags.
func applyPhase4Flags(cfg *config.Config) {
	cfg.AllowNestedComments = *nestedComments
	cfg.AllowNullMoves = *allowNullMoves
	cfg.LichessCommentFix = *lichessCommentFix
	cfg.LineNumberMarker = *lineNumberMarker
	cfg.Output.SeparateCommentLines = *commentLines
	cfg.SplitVariants = *splitVariants
	cfg.SplitDepthLimit = splitDepth
	cfg.Chess960Mode = *chess960Mode
	cfg.SuppressRedundantEPInfo = *legalEnPassant
	cfg.FuzzyDepth = *fuzzyDepth
}

// applyTagOutputFlags configures tag output settings.
func applyTagOutputFlags(cfg *config.Config) {
	switch {
	case *noTags:
		cfg.Output.TagFormat = config.NoTags
	case *sevenTagOnly:
		cfg.Output.TagFormat = config.SevenTagRoster
	}
	cfg.Output.OnlyTagRoster = *onlyRoster
	cfg.Output.RemovedTags = *removedTags
}

// applyContentFlags configures content output settings.
func applyContentFlags(cfg *config.Config) {
	cfg.Output.KeepComments = !*noComments
	cfg.Output.KeepNAGs = !*noNAGs
	cfg.Output.KeepVariations = !*noVariations
	cfg.Output.KeepResults = !*noResults
	cfg.Output.StripClockAnnotations = *noClocks
	cfg.Output.KeepMoveNumbers = !*noNumbers
	cfg.Output.KeepChecks = !*noChecks
	cfg.Output.JSONFormat = *jsonOutput
	cfg.Output.MaxLineLength = uint(*lineLength)
	cfg.Output.ECOMaxHandles = *ecoMaxHandles
}

// formatNames lists the names of the output formats for messages.
const formatNames = "san, lalg, halg, elalg, xlalg, xolalg, xlalgc, xolalgc, uci, epd, fen, cm or source"

// outputFormats has the output format for each name in -W.
var outputFormats = map[string]config.OutputFormat{
	"":        config.SAN,
	"san":     config.SAN,
	"lalg":    config.LALG,
	"halg":    config.HALG,
	"elalg":   config.ELALG,
	"xlalg":   config.XLALG,
	"xolalg":  config.XOLALG,
	"xlalgc":  config.XLALGC,
	"xolalgc": config.XOLALGC,
	"uci":     config.UCI,
	"epd":     config.EPD,
	"fen":     config.FEN,
	"cm":      config.CM,
	"source":  config.Source,
}

// formatsWithLetters lists the names that can have piece letters after them. A name stands
// before the names that are the start of it.
var formatsWithLetters = []string{"xolalgc", "xolalg", "xlalgc", "xlalg", "elalg", "san"}

// pieceLetterRegex matches the letter of one piece. A plus sign joins two characters.
var pieceLetterRegex = regexp.MustCompile(`[\pL\p{So}](?:\+[\pL\p{So}])?`)

// parseOutputFormat returns the output format of a -W value. The replacer changes the English
// piece letters to the letters after the name, and is nil if there are none.
func parseOutputFormat(value string) (config.OutputFormat, *strings.Replacer, error) {
	if format, ok := outputFormats[value]; ok {
		return format, nil, nil
	}
	for _, name := range formatsWithLetters {
		text, ok := strings.CutPrefix(value, name)
		if !ok {
			continue
		}
		const pieces = "PNBRQK"
		letters := pieceLetterRegex.FindAllString(text, -1)
		if len(letters) != len(pieces) || strings.Join(letters, "") != text {
			return 0, nil, fmt.Errorf("invalid -W %q: use six piece letters, for a pawn, knight, bishop, rook, queen and king, such as sanBSLTDK", value)
		}
		var changes []string
		for i, letter := range letters {
			changes = append(changes, pieces[i:i+1], strings.Replace(letter, "+", "", 1))
		}
		return outputFormats[name], strings.NewReplacer(changes...), nil
	}
	return 0, nil, fmt.Errorf("invalid -W %q: use %s", value, formatNames)
}

// applyOutputFormatFlags configures the output format. validateFlags reports an invalid name.
func applyOutputFormatFlags(cfg *config.Config) {
	if format, letters, err := parseOutputFormat(*outputFormat); err == nil {
		cfg.Output.Format, cfg.Output.PieceLetters = format, letters
	}
}

// applyMoveBoundsFlags configures ply and move bounds.
func applyMoveBoundsFlags(cfg *config.Config) {
	hasMoveBounds := *minPly > 0 || *maxPly > 0 || *minMoves > 0 || *maxMoves > 0
	if !hasMoveBounds {
		return
	}

	cfg.Filter.CheckMoveBounds = true
	if *minMoves > 0 {
		cfg.Filter.LowerMoveBound = uint(*minMoves)
	}
	if *maxMoves > 0 {
		cfg.Filter.UpperMoveBound = uint(*maxMoves)
	}
}

// applyAnnotationFlags configures annotation and tag fixing settings.
func applyAnnotationFlags(cfg *config.Config) {
	cfg.Annotation.AddPlyCount = *addPlyCount
	cfg.Annotation.AddTotalPlyCount = *addTotalPlyCount
	cfg.Annotation.AddFENComments = *addFENComments
	cfg.Annotation.AddHashComments = *addHashComments
	cfg.Annotation.AddFinalFEN = addFinalFEN
	cfg.Annotation.ReplacedComment = replacedComment
	cfg.Annotation.FENCommentFormat = *fenFormat
	cfg.Annotation.AddEvaluation = *addEvaluation
	cfg.Annotation.AddFENCastling = *addFENCastling
	cfg.Annotation.AddHashTag = *addHashcodeTag
	cfg.Annotation.FixResultTags = *fixResultTags
	cfg.Annotation.FixTagStrings = *fixTagStrings
}

// applyFilterFlags configures game filter settings.
func applyFilterFlags(cfg *config.Config) {
	cfg.Filter.MatchCheckmate = *checkmateFilter
	cfg.Filter.MatchStalemate = *stalemateFilter
	cfg.Filter.CheckFiftyMoveRule = *fiftyMoveFilter
	cfg.Filter.CheckRepetition = *repetitionFilter
	cfg.Filter.MatchUnderpromotion = *underpromotionFilter
	cfg.Filter.UseSoundex = *useSoundex
}

// applyDuplicateFlags configures duplicate detection settings.
func applyDuplicateFlags(cfg *config.Config) {
	cfg.Duplicate.MaxCapacity = *duplicateCapacity
}
