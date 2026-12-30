// filters.go - Game filtering logic
package main

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/config"
	"github.com/lgbarn/pgn-extract-go/internal/cql"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
	"github.com/lgbarn/pgn-extract-go/internal/hashing"
	"github.com/lgbarn/pgn-extract-go/internal/matching"
	"github.com/lgbarn/pgn-extract-go/internal/output"
	"github.com/lgbarn/pgn-extract-go/internal/processing"
)

// Parsed selection flags (initialized once at startup)
var (
	selectedNumbers    gameNumbers // -selectonly
	lastSelectedNumber int
	skippedNumbers     gameNumbers // -skipmatching
	parsedPlyRange     [2]int      // [min, max]
	parsedMoveRange    [2]int      // [min, max]
)

// initSelection parses the selection flags. It returns an error if one is not valid.
func initSelection() error {
	var err error
	if selectedNumbers, err = parseGameNumbers(*selectOnly); err != nil {
		return fmt.Errorf("invalid -selectonly %q: %w", *selectOnly, err)
	}
	lastSelectedNumber = selectedNumbers.last()
	if skippedNumbers, err = parseGameNumbers(*skipMatching); err != nil {
		return fmt.Errorf("invalid -skipmatching %q: %w", *skipMatching, err)
	}
	if *plyRange != "" {
		if parsedPlyRange, err = parseRange(*plyRange); err != nil {
			return fmt.Errorf("invalid --plyrange %q: %w", *plyRange, err)
		}
	}
	if *moveRange != "" {
		if parsedMoveRange, err = parseRange(*moveRange); err != nil {
			return fmt.Errorf("invalid --moverange %q: %w", *moveRange, err)
		}
	}
	return nil
}

// gameNumbers is a list of ranges of game numbers, such as 1:10,15.
type gameNumbers [][2]int

// contains reports whether a range has the number.
func (ranges gameNumbers) contains(number int) bool {
	return slices.ContainsFunc(ranges, func(r [2]int) bool { return r[0] <= number && number <= r[1] })
}

// last returns the greatest number of the ranges, or 0 if there is no range.
func (ranges gameNumbers) last() int {
	last := 0
	for _, r := range ranges {
		last = max(last, r[1])
	}
	return last
}

// parseGameNumbers parses a comma-separated list of game numbers and ranges.
// An empty text gives an empty list.
func parseGameNumbers(list string) (gameNumbers, error) {
	if list == "" {
		return nil, nil
	}
	var ranges gameNumbers
	for part := range strings.SplitSeq(list, ",") {
		part = strings.TrimSpace(part)
		first, last, isRange := strings.Cut(part, ":")
		if !isRange {
			last = first
		}
		low, lowErr := strconv.Atoi(first)
		high, highErr := strconv.Atoi(last)
		if lowErr != nil || highErr != nil || low < 1 {
			return nil, fmt.Errorf("%q is not a game number or a range such as 1:10", part)
		}
		if low > high {
			return nil, fmt.Errorf("the range %q ends before it starts", part)
		}
		ranges = append(ranges, [2]int{low, high})
	}
	return ranges, nil
}

// parseRange parses a range string like "20-40" into [min, max].
// A maximum of 0 means no upper limit.
func parseRange(s string) ([2]int, error) {
	parts := strings.Split(s, "-")
	if len(parts) != 2 {
		return [2]int{}, errors.New("want MIN-MAX")
	}
	var bounds [2]int
	for i, part := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return [2]int{}, err
		}
		bounds[i] = n
	}
	if bounds[1] > 0 && bounds[0] > bounds[1] {
		return [2]int{}, errors.New("minimum is greater than maximum")
	}
	return bounds, nil
}

// FilterResult holds the result of applying all filters to a game.
type FilterResult struct {
	Matched      bool
	Board        *chess.Board
	GameInfo     *GameAnalysis
	PlyCount     int
	Positions    []matching.Match // positions that match a filter, for -markmatches and -addlabeltag
	Query        cql.Result       // what the CQL query found
	SkipOutput   bool             // True if validation failed (don't output anywhere)
	ErrorMessage string           // For logging validation errors
}

// applyFilters applies all game filters and returns the result.
// This is the shared filter logic used by both sequential and parallel processing.
func applyFilters(game *chess.Game, ctx *ProcessingContext) FilterResult {
	result := FilterResult{Matched: true}

	if *keepBroken && !*reportOnly {
		result.ErrorMessage = cutIllegalMoves(game)
	}
	if *fixableMode {
		fixGame(game)
	}
	if ctx.cfg.Annotation.FixResultTags {
		fixResultTag(game)
		reconcileResult(game)
	}
	if ctx.cfg.Annotation.FixTagStrings {
		cleanAllTags(game)
	}

	if failed := applyValidation(game); failed != nil {
		return *failed
	}
	if *reportOnly {
		if validResult := validateGame(game); !validResult.Valid {
			result.ErrorMessage = validResult.ErrorMsg
		}
	} else if game.DoubtfulMoves {
		if count := processing.RemoveIllegalVariations(game); count > 0 {
			result.ErrorMessage = fmt.Sprintf("removed %d variation(s) with illegal moves, because some move text is unreadable", count)
		}
	}
	processing.ConvertToSAN(game)

	if ctx.ecoClassifier != nil {
		ctx.ecoClassifier.AddECOTags(game)
	}

	// Apply tag and pattern filters
	result.Matched = applyTagFilters(&result, game, ctx, result.Matched)
	result.Matched = applyPatternFilters(game, ctx, result.Matched)

	// Calculate and check ply/move bounds
	result.PlyCount = processing.CountPlies(game)
	result.Matched = checkPlyBounds(result.PlyCount, result.Matched)
	result.Matched = checkMoveBounds(result.PlyCount, result.Matched)

	// Analyze game if needed for feature filters
	if needsGameAnalysis(ctx) {
		result.Board, result.GameInfo = analyzeGame(game)
	}

	// Apply game feature filters
	result.Matched = applyFeatureFilters(&result, game, result.Matched)

	if *negateMatch {
		result.Matched = !result.Matched
		result.Positions = nil
		result.Query = cql.Result{Messages: result.Query.Messages}
	}

	if result.Matched || ctx.cfg.NonMatchingFile != nil {
		processing.CorrectSigns(game)
		addAnnotations(game, &result, ctx.cfg)
	}

	return result
}

// applyValidation checks validation modes and returns a failure result if validation fails.
// It also rejects a game that lost a move, because its other moves have no meaning.
func applyValidation(game *chess.Game) *FilterResult {
	if *noBadResults {
		if problem := resultConflict(game); problem != "" {
			return &FilterResult{SkipOutput: true, ErrorMessage: problem}
		}
	}
	if *validateMode && !*allowNullMoves {
		if ply := nullMovePly(game); ply > 0 {
			return &FilterResult{SkipOutput: true, ErrorMessage: fmt.Sprintf("null move at ply %d", ply)}
		}
	}

	needsLegalMoves := *validateMode || (game.DoubtfulMoves && !*reportOnly)
	if !*strictMode && !needsLegalMoves {
		return nil
	}

	validResult := validateGame(game)

	if *strictMode && len(validResult.ParseErrors) > 0 {
		return &FilterResult{
			Matched:      false,
			SkipOutput:   true,
			ErrorMessage: validResult.ParseErrors[0],
		}
	}

	if needsLegalMoves && !validResult.Valid {
		return &FilterResult{
			Matched:      false,
			SkipOutput:   true,
			ErrorMessage: validResult.ErrorMsg,
		}
	}

	return nil
}

// cutIllegalMoves puts the illegal moves of a game, and the moves after them, in comments. It
// returns a message about them, or no text if all moves are legal or the start position is not
// known.
func cutIllegalMoves(game *chess.Game) string {
	mainLine := validateGame(game)
	if !mainLine.Valid && mainLine.ErrorPly == 0 {
		return ""
	}
	var problems []string
	variations := processing.CutIllegalMoves(game)
	if !mainLine.Valid {
		problems = append(problems, mainLine.ErrorMsg)
		variations--
	}
	if variations > 0 {
		problems = append(problems, fmt.Sprintf("%d variation(s) with illegal moves", variations))
	}
	if len(problems) == 0 {
		return ""
	}
	return strings.Join(problems, ", ") + "; the moves from there on are in a comment"
}

// applyTagFilters applies tag-based filters (game filter, CQL, variation, material).
func applyTagFilters(result *FilterResult, game *chess.Game, ctx *ProcessingContext, matched bool) bool {
	if !matched {
		return false
	}

	if ctx.gameFilter != nil {
		positions, found := ctx.gameFilter.FindMatches(game)
		if !found {
			return false
		}
		result.Positions = append(result.Positions, positions...)
	}

	if ctx.query != nil {
		result.Query = ctx.query.Match(game)
		if !result.Query.Matched {
			return false
		}
	}

	if ctx.variationMatcher != nil && !ctx.variationMatcher.MatchGame(game) {
		return false
	}

	if ctx.materialMatcher != nil {
		position := ctx.materialMatcher.FindMatch(game)
		if position == nil {
			return false
		}
		result.Positions = append(result.Positions, *position)
	}

	return true
}

// applyPatternFilters is kept for extensibility but currently a no-op.
func applyPatternFilters(_ *chess.Game, _ *ProcessingContext, matched bool) bool {
	return matched
}

// checkPlyBounds checks if the game meets ply count requirements.
func checkPlyBounds(plyCount int, matched bool) bool {
	if !matched {
		return false
	}

	// Exact ply match takes precedence
	if *exactPly != noNumber && plyCount != *exactPly {
		return false
	}

	// Determine effective min/max from range or individual bounds
	minBound := max(parsedPlyRange[0], *minPly)

	maxBound := *maxPly
	if parsedPlyRange[1] > 0 && (maxBound == 0 || parsedPlyRange[1] < maxBound) {
		maxBound = parsedPlyRange[1]
	}

	if minBound > 0 && plyCount < minBound {
		return false
	}
	if maxBound > 0 && plyCount > maxBound {
		return false
	}

	return true
}

// checkMoveBounds checks if the game meets move count requirements.
func checkMoveBounds(plyCount int, matched bool) bool {
	if !matched {
		return false
	}
	moveCount := (plyCount + 1) / 2

	// Exact move match takes precedence
	if *exactMove != noNumber && moveCount != *exactMove {
		return false
	}

	// Determine effective min/max from range or individual bounds
	minBound := max(parsedMoveRange[0], *minMoves)

	maxBound := *maxMoves
	if parsedMoveRange[1] > 0 && (maxBound == 0 || parsedMoveRange[1] < maxBound) {
		maxBound = parsedMoveRange[1]
	}

	if minBound > 0 && moveCount < minBound {
		return false
	}
	if maxBound > 0 && moveCount > maxBound {
		return false
	}

	return true
}

// needsGameAnalysis returns true if game analysis is required for any enabled filter.
func needsGameAnalysis(ctx *ProcessingContext) bool {
	cfg := ctx.cfg
	return *checkmateFilter || *stalemateFilter || ctx.detector != nil ||
		*fiftyMoveFilter || *repetitionFilter || *underpromotionFilter ||
		*higherRatedWinner || *lowerRatedWinner ||
		*seventyFiveMoveFilter || *fiveFoldRepFilter ||
		*insufficientFilter || *materialOddsFilter ||
		cfg.Annotation.AddFENComments || cfg.Annotation.AddHashComments || cfg.Annotation.AddHashTag
}

// applyFeatureFilters applies game feature filters (checkmate, stalemate, etc).
func applyFeatureFilters(result *FilterResult, game *chess.Game, matched bool) bool {
	if !matched {
		return false
	}

	// Board-based ending filters
	if !applyEndingFilters(result.Board) {
		return false
	}

	// GameInfo-based filters
	if !applyGameInfoFilters(result.GameInfo) {
		return false
	}
	result.Positions = append(result.Positions, drawPositions(result.GameInfo)...)

	// Game-based filters
	if *commentedFilter && !processing.HasComments(game) {
		return false
	}

	if (*higherRatedWinner || *lowerRatedWinner) && !checkRatingWinner(game) {
		return false
	}

	if *pieceCount > 0 {
		position := matching.FindPosition(game, func(board *chess.Board) bool { return countPieces(board) == *pieceCount })
		if position == nil {
			return false
		}
		result.Positions = append(result.Positions, *position)
	}

	// Setup tag filtering
	if *noSetupTags && game.HasTag("SetUp") {
		return false
	}

	if *onlySetupTags && !game.HasTag("SetUp") {
		return false
	}

	return true
}

// applyEndingFilters checks board-based ending conditions.
func applyEndingFilters(board *chess.Board) bool {
	if *checkmateFilter && !engine.IsCheckmate(board) {
		return false
	}
	if *stalemateFilter && !engine.IsStalemate(board) {
		return false
	}
	return true
}

// applyGameInfoFilters checks GameInfo-based conditions.
func applyGameInfoFilters(info *GameAnalysis) bool {
	if info == nil {
		// If any GameInfo filter is enabled but info is nil, fail
		if *fiftyMoveFilter || *repetitionFilter || *underpromotionFilter ||
			*seventyFiveMoveFilter || *fiveFoldRepFilter ||
			*insufficientFilter || *materialOddsFilter {
			return false
		}
		return true
	}

	if *fiftyMoveFilter && !info.HasFiftyMoveRule {
		return false
	}
	if *repetitionFilter && !info.HasRepetition {
		return false
	}
	if *underpromotionFilter && !info.HasUnderpromotion {
		return false
	}
	if *seventyFiveMoveFilter && !info.Has75MoveRule {
		return false
	}
	if *fiveFoldRepFilter && !info.Has5FoldRepetition {
		return false
	}
	if *insufficientFilter && !info.HasInsufficientMaterial {
		return false
	}
	if *materialOddsFilter && !info.HasMaterialOdds {
		return false
	}
	return true
}

// drawPositions returns the positions for which one of the draw filters is true.
func drawPositions(info *GameAnalysis) []matching.Match {
	if info == nil {
		return nil
	}
	var positions []matching.Match
	for _, draw := range info.DrawPositions {
		halfmoves := draw.Board.HalfmoveClock
		if (*fiftyMoveFilter && halfmoves >= 100) || (*seventyFiveMoveFilter && halfmoves >= 150) ||
			(*repetitionFilter && draw.Count >= 3) || (*fiveFoldRepFilter && draw.Count >= 5) {
			positions = append(positions, matching.Match{Move: draw.Move, Board: draw.Board})
		}
	}
	return positions
}

// countPieces counts the total number of pieces on the board (including kings).
func countPieces(board *chess.Board) int {
	count := 0
	for rank := chess.Rank(chess.FirstRank); rank <= chess.Rank(chess.LastRank); rank++ {
		for col := chess.Col(chess.FirstCol); col <= chess.Col(chess.LastCol); col++ {
			piece := board.Get(col, rank)
			if piece != chess.Empty && piece != chess.Off {
				count++
			}
		}
	}
	return count
}

// checkRatingWinner checks if the game result matches the rating-based winner filter.
func checkRatingWinner(game *chess.Game) bool {
	whiteElo := parseElo(game.Tags["WhiteElo"])
	blackElo := parseElo(game.Tags["BlackElo"])

	if whiteElo <= 0 || blackElo <= 0 {
		return false
	}

	result := game.Tags["Result"]
	whiteWon := result == "1-0"
	blackWon := result == "0-1"

	if *higherRatedWinner {
		higherWon := (whiteElo > blackElo && whiteWon) || (blackElo > whiteElo && blackWon)
		if !higherWon {
			return false
		}
	}

	if *lowerRatedWinner {
		lowerWon := (whiteElo < blackElo && whiteWon) || (blackElo < whiteElo && blackWon)
		if !lowerWon {
			return false
		}
	}

	return true
}

// addAnnotations adds the tags and comments that the options ask for to a game for output.
func addAnnotations(game *chess.Game, result *FilterResult, cfg *config.Config) {
	if cfg.Annotation.AddPlyCount {
		game.Tags["PlyCount"] = strconv.Itoa(result.PlyCount)
	}
	if cfg.Annotation.AddTotalPlyCount {
		game.Tags["TotalPlyCount"] = totalPlyCount(game, cfg)
	}
	if cfg.Annotation.AddHashTag && result.Board != nil {
		game.Tags["HashCode"] = hashCode(result.Board)
	}
	setPlayerTags(game, cfg.Annotation.EloRatings, "WhiteElo", "BlackElo")
	setPlayerTags(game, cfg.Annotation.FIDEIDs, "WhiteFideId", "BlackFideId")

	if cfg.Annotation.ReplacedComment != "" {
		output.ReplaceComments(game, cfg)
	}
}

// updateAnnotations corrects the tags that describe the moves of a game, because the moves
// changed after the filters. The tags can come from the options or from the input.
func updateAnnotations(game *chess.Game, cfg *config.Config) {
	if _, ok := game.Tags["PlyCount"]; ok {
		game.Tags["PlyCount"] = strconv.Itoa(processing.CountPlies(game))
	}
	if _, ok := game.Tags["TotalPlyCount"]; ok {
		game.Tags["TotalPlyCount"] = totalPlyCount(game, cfg)
	}
	if _, ok := game.Tags["HashCode"]; ok {
		game.Tags["HashCode"] = hashCode(replayGame(game))
	}
}

// totalPlyCount returns the value of the TotalPlyCount tag: the number of half-moves in the
// output, also of those in variations.
func totalPlyCount(game *chess.Game, cfg *config.Config) string {
	if !cfg.Output.KeepVariations {
		return strconv.Itoa(processing.CountPlies(game))
	}
	return strconv.Itoa(processing.CountAllPlies(game.Moves))
}

// hashCode returns the value of the HashCode tag for the final position of a game.
func hashCode(board *chess.Board) string {
	return fmt.Sprintf("%016x", hashing.GenerateZobristHash(board))
}

// setPlayerTags sets the tags of the players that have a value in a list.
func setPlayerTags(game *chess.Game, values map[string]string, whiteTag, blackTag string) {
	if value, ok := values[game.Tags["White"]]; ok {
		game.Tags[whiteTag] = value
	}
	if value, ok := values[game.Tags["Black"]]; ok {
		game.Tags[blackTag] = value
	}
}

// addMatchInfo adds the comments of -markmatches and the tags of -addlabeltag and
// -addmatchtag to a game.
func addMatchInfo(game *chess.Game, positions []matching.Match, cfg *config.Config) {
	if *addLabelTag {
		hasLabel := func(position matching.Match) bool { return position.Label != "" }
		if i := slices.IndexFunc(positions, hasLabel); i >= 0 {
			game.SetTag("MatchLabel", positions[i].Label)
		}
	}
	if *addMatchTag {
		hasMaterial := func(position matching.Match) bool { return position.FirstSide != "" }
		if i := slices.IndexFunc(positions, hasMaterial); i >= 0 {
			game.SetTag("MaterialMatch", positions[i].FirstSide)
		}
	}
	if *matchMark == "" {
		return
	}
	marked := make(map[*chess.Move]bool)
	for _, position := range positions {
		if marked[position.Move] {
			continue
		}
		marked[position.Move] = true
		text := *matchMark
		if text == "FEN" {
			text = output.FEN(position.Board, cfg)
		}
		if position.Move == nil {
			game.PrefixComment = slices.Insert(game.PrefixComment, 0, &chess.Comment{Text: text})
		} else {
			position.Move.AppendComment(text)
		}
	}
}

// parseElo parses an Elo rating string to int
func parseElo(s string) int {
	if s == "" || s == "-" || s == "?" {
		return 0
	}
	elo, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return elo
}

// Global state for stopAfter (atomic for thread safety)
var matchedCount atomic.Int64

// gamePositionCounter counts the games of all input files
var gamePositionCounter atomic.Int64

// IncrementMatchedCount atomically increments the matched game counter
func IncrementMatchedCount() int64 {
	return matchedCount.Add(1)
}

// GetMatchedCount returns the current matched game count
func GetMatchedCount() int64 {
	return matchedCount.Load()
}

// IncrementGamePosition atomically increments the game position counter and returns the new position
func IncrementGamePosition() int64 {
	return gamePositionCounter.Add(1)
}

// gamesLeft returns how many more games the program can read with -gamelimit.
func gamesLeft() int {
	if *gameLimit == 0 {
		return math.MaxInt
	}
	return *gameLimit - int(gamePositionCounter.Load())
}

// isNumberSelected reports whether -selectonly and -skipmatching permit the output of
// a game. The number counts the matched games.
func isNumberSelected(number int) bool {
	return (len(selectedNumbers) == 0 || selectedNumbers.contains(number)) && !skippedNumbers.contains(number)
}

// truncateMoves applies the -dropply, -startply, -dropbefore, -plylimit and -quiescent options.
// When it removes moves from the start, it stores the new start position in the FEN
// tag. It returns true if it changed the game.
func truncateMoves(game *chess.Game, cfg *config.Config) bool {
	skip := max(*dropPly, *startPly-1, 0)
	if *dropPly < 0 {
		skip = max(processing.CountPlies(game)+*dropPly, skip)
	}
	if *dropBefore != "" {
		skip = max(skip, findCommentPly(game, *dropBefore)-1)
	}
	limit := max(*plyLimit, 0)
	if (skip == 0 && limit == 0) || game.Moves == nil {
		return false
	}
	if limit > 0 && *quietPlies > 0 {
		limit = quietLimit(game, skip, limit, *quietPlies)
	}

	if skip > 0 {
		board := engine.NewBoardForGame(game)
		for move, ply := game.Moves, 0; move != nil && ply < skip; move, ply = move.Next, ply+1 {
			if !engine.ApplyMove(board, move) {
				skip = 0 // the start position is not known, so keep the moves
				break
			}
		}
		if skip > 0 {
			game.Tags["SetUp"] = "1"
			game.Tags["FEN"] = output.FEN(board, cfg)
		}
	}
	game.Moves = truncateMoveList(game.Moves, skip, limit)
	return true
}

// quietLimit returns how many moves the output needs after the skipped moves, so that it has at
// least limit moves and the last moves before its end have no capture, check or promotion. quiet
// is the number of these moves. The result is 0, no limit, if the game does not have such a place.
func quietLimit(game *chess.Game, skip, limit, quiet int) int {
	board := engine.NewBoardForGame(game)
	quietMoves := 0
	for move, ply := game.Moves, 1; move != nil; move, ply = move.Next, ply+1 {
		quietMoves++
		if move.IsPromotion() || engine.CapturedPiece(board, move) != chess.Empty {
			quietMoves = 0
		}
		if !engine.ApplyMove(board, move) {
			break
		}
		if engine.IsInCheck(board, board.ToMove) {
			quietMoves = 0
		}
		if ply-skip >= limit && quietMoves >= quiet {
			return ply - skip
		}
	}
	return 0
}

// findCommentPly finds the ply number of the first move in the main line with a comment that
// contains the given string. Returns 0 if not found.
func findCommentPly(game *chess.Game, pattern string) int {
	ply := 0
	for move := game.Moves; move != nil; move = move.Next {
		ply++
		for _, comment := range move.AllComments() {
			if strings.Contains(comment.Text, pattern) {
				return ply
			}
		}
	}
	return 0
}

// truncateMoveList truncates the move list, skipping the first 'skip' plies
// and limiting to 'limit' plies (0 = no limit).
func truncateMoveList(moves *chess.Move, skip, limit int) *chess.Move {
	if moves == nil {
		return nil
	}

	// Skip first N plies
	current := moves
	skipped := 0
	for current != nil && skipped < skip {
		current = current.Next
		skipped++
	}

	if current == nil {
		return nil
	}

	// Create new head
	newHead := current
	newHead.Prev = nil

	// Apply limit if specified
	if limit > 0 {
		count := 1
		for current.Next != nil && count < limit {
			current = current.Next
			count++
		}
		current.Next = nil
	}

	return newHead
}
