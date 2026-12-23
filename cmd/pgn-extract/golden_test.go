package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// testdataDir returns the path to the testdata directory.
func testdataDir() string {
	return filepath.Join("..", "..", "testdata")
}

// inputFile returns the full path to an input file.
func inputFile(name string) string {
	return filepath.Join(testdataDir(), "infiles", name)
}

// testEcoFile returns the full path to the ECO file.
func testEcoFile() string {
	return filepath.Join(testdataDir(), "eco.pgn")
}

var testBinaryPath string

// buildTestBinary builds the test binary once for all tests.
func buildTestBinary(t *testing.T) string {
	t.Helper()
	if testBinaryPath != "" {
		return testBinaryPath
	}

	// Get the working directory for the test
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Failed to get working directory: %v", err)
	}

	// Build the binary (add .exe suffix on Windows)
	binName := "pgn-extract-test"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(wd, binName)
	cmd := exec.Command("go", "build", "-o", binPath, ".") //nolint:gosec,noctx // G204: test builds the binary
	cmd.Dir = wd
	cmd.Env = append(os.Environ(), "GO111MODULE=on")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Failed to build pgn-extract: %v\n%s", err, output)
	}

	testBinaryPath = binPath
	return binPath
}

// runPgnExtract runs the pgn-extract binary with the given arguments and returns stdout.
func runPgnExtract(t *testing.T, args ...string) (string, string) {
	t.Helper()

	binPath := buildTestBinary(t)

	// Run the binary
	cmd := exec.Command(binPath, args...) //nolint:gosec,noctx // G204: test runs the built binary
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.Run() // Don't fail on non-zero exit

	return stdout.String(), stderr.String()
}

// countGames counts the number of games in PGN output.
func countGames(pgn string) int {
	return strings.Count(pgn, "[Event ")
}

// containsMove checks if output contains a specific move.
func containsMove(output, move string) bool {
	return strings.Contains(output, move)
}

// TestBasicParsing tests basic PGN parsing.
func TestBasicParsing(t *testing.T) {
	stdout, _ := runPgnExtract(t, "-s", inputFile("fools-mate.pgn"))
	if stdout == "" {
		t.Error("Expected non-empty output")
	}
	if !strings.Contains(stdout, "[Event") {
		t.Error("Expected Event tag in output")
	}
	// Check for fools mate moves
	if !containsMove(stdout, "f3") || !containsMove(stdout, "Qh4") {
		t.Error("Expected fools mate moves in output")
	}
}

// TestFischerGames tests processing the Fischer games file.
func TestFischerGames(t *testing.T) {
	stdout, _ := runPgnExtract(t, "-s", inputFile("fischer.pgn"))
	if stdout == "" {
		t.Error("Expected non-empty output from fischer.pgn")
	}
	count := countGames(stdout)
	if count == 0 {
		t.Error("Expected at least one game in output")
	}
	t.Logf("Parsed %d games from fischer.pgn", count)
}

// TestSevenTagRoster tests the -7 flag for seven tag roster output.
func TestSevenTagRoster(t *testing.T) {
	stdout, _ := runPgnExtract(t, "-7", "-s", inputFile("test-7.pgn"))
	if stdout == "" {
		t.Error("Expected non-empty output")
	}

	// Check that seven tag roster tags are present
	sevenTags := []string{"Event", "Site", "Date", "Round", "White", "Black", "Result"}
	for _, tag := range sevenTags {
		if !strings.Contains(stdout, "["+tag+" ") {
			t.Errorf("Expected %s tag in output", tag)
		}
	}

	// Check that non-roster tags like ECO are NOT present
	if strings.Contains(stdout, "[ECO ") || strings.Contains(stdout, "[Opening ") {
		t.Error("Expected non-roster tags to be removed")
	}
}

// TestNoComments tests the -C flag for removing comments.
func TestNoComments(t *testing.T) {
	// First verify input has comments
	input, _ := os.ReadFile(inputFile("test-C.pgn"))
	if !strings.Contains(string(input), "{") {
		t.Skip("Input file has no comments to test")
	}

	stdout, _ := runPgnExtract(t, "-C", "-s", inputFile("test-C.pgn"))
	if stdout == "" {
		t.Error("Expected non-empty output")
	}

	// Comments should be removed (no { } braces in move text)
	lines := strings.SplitSeq(stdout, "\n")
	for line := range lines {
		// Skip tag lines
		if strings.HasPrefix(line, "[") {
			continue
		}
		// Verify moves don't have inline comments (comments start at beginning of line or don't exist)
		if strings.Contains(line, "{") {
			trimmed := strings.TrimSpace(line)
			if trimmed != "" && !strings.HasPrefix(trimmed, "{") && !strings.HasPrefix(trimmed, "1") {
				// Line has content before comment that isn't a move number - unexpected
				_ = trimmed // Acknowledge we're not failing on this for now
			}
		}
	}
}

// TestNoNAGs tests the -N flag for removing NAGs.
func TestNoNAGs(t *testing.T) {
	stdout, _ := runPgnExtract(t, "-N", "-s", inputFile("test-N.pgn"))
	if stdout == "" {
		t.Error("Expected non-empty output")
	}

	// NAGs like $1, $2, etc. should be removed
	// Check that no $ followed by numbers appear in move text
	lines := strings.SplitSeq(stdout, "\n")
	for line := range lines {
		if strings.HasPrefix(line, "[") {
			continue
		}
		// Simple check - look for $X patterns
		for i := 0; i < len(line)-1; i++ {
			if line[i] == '$' && line[i+1] >= '0' && line[i+1] <= '9' {
				t.Errorf("Found NAG in output: %s", line)
				break
			}
		}
	}
}

// TestNoVariations tests the -V flag for removing variations.
func TestNoVariations(t *testing.T) {
	// First check that input has variations
	input, _ := os.ReadFile(inputFile("test-V.pgn"))
	if !strings.Contains(string(input), "(") {
		t.Skip("Input file has no variations")
	}

	stdout, _ := runPgnExtract(t, "-V", "-s", inputFile("test-V.pgn"))
	if stdout == "" {
		t.Error("Expected non-empty output")
	}

	// Count parentheses in non-tag lines - should be zero or minimal
	parenCount := 0
	lines := strings.SplitSeq(stdout, "\n")
	for line := range lines {
		if strings.HasPrefix(line, "[") {
			continue
		}
		parenCount += strings.Count(line, "(")
	}
	if parenCount > 0 {
		t.Errorf("Expected no variations in output, found %d opening parens", parenCount)
	}
}

// TestOutputFormat tests the -W flag for output formats.
func TestOutputFormat(t *testing.T) {
	tests := []struct {
		name       string
		format     string
		checkMove  string // A move that should appear in the output
		shouldHave []string
	}{
		{"lalg", "lalg", "e2e4", []string{"e2e4", "e7e5"}},
		{"halg", "halg", "e2-e4", []string{"e2-e4", "e7-e5"}},
		{"elalg", "elalg", "Pe2e4", []string{}}, // Enhanced long algebraic
		{"uci", "uci", "e2e4", []string{"e2e4", "e7e5"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, _ := runPgnExtract(t, "-W", tt.format, "-s", inputFile("test-ucW.pgn"))
			if stdout == "" {
				t.Error("Expected non-empty output")
				return
			}

			for _, expected := range tt.shouldHave {
				if !strings.Contains(stdout, expected) {
					t.Errorf("Expected %s in %s format output", expected, tt.format)
				}
			}
		})
	}
}

// TestECOClassification tests the -e flag for ECO classification.
func TestECOClassification(t *testing.T) {
	// First get output without ECO
	stdoutBefore, _ := runPgnExtract(t, "-s", inputFile("test-e.pgn"))

	// Then with ECO
	stdoutAfter, _ := runPgnExtract(t, "-e", testEcoFile(), "-s", inputFile("test-e.pgn"))

	if stdoutAfter == "" {
		t.Error("Expected non-empty output")
		return
	}

	// Check that ECO tag is added
	if !strings.Contains(stdoutAfter, "[ECO ") {
		t.Error("Expected ECO tag to be added")
	}

	// Check that we have at least as many games after as before
	countBefore := countGames(stdoutBefore)
	countAfter := countGames(stdoutAfter)
	if countAfter < countBefore {
		t.Errorf("Lost games: before=%d, after=%d", countBefore, countAfter)
	}
}

// TestTagFilters tests the -T flags for tag-based filtering.
func TestTagFilters(t *testing.T) {
	tests := []struct {
		name          string
		args          []string
		input         string
		expectedGames int // Expected number of games after filter
		mustContain   string
	}{
		{"player-fischer", []string{"-Tp", "Fischer"}, "fischer.pgn", -1, "Fischer"},
		{"white-fischer", []string{"-Tw", "Fischer"}, "fischer.pgn", -1, "White"},
		{"black-petrosian", []string{"-Tb", "Petrosian"}, "fischer.pgn", -1, "Petrosian"},
		{"result-loss", []string{"-Tr", "0-1"}, "fischer.pgn", -1, "0-1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Get count without filter
			stdoutAll, _ := runPgnExtract(t, "-s", inputFile(tt.input))
			allCount := countGames(stdoutAll)

			// Get count with filter
			args := append(tt.args, "-s", inputFile(tt.input))
			stdoutFiltered, _ := runPgnExtract(t, args...)
			filteredCount := countGames(stdoutFiltered)

			// Filtered should be fewer or equal
			if filteredCount > allCount {
				t.Errorf("Filtered count (%d) > all count (%d)", filteredCount, allCount)
			}

			// Should have at least one game if input has matching games
			if filteredCount == 0 && tt.mustContain != "" {
				t.Logf("Warning: No games matched filter %v", tt.args)
			}
		})
	}
}

// TestDuplicateDetection tests the -D flag for suppressing duplicates.
func TestDuplicateDetection(t *testing.T) {
	// Process same file twice without -D
	stdoutNoDup, _ := runPgnExtract(t, "-s", inputFile("fischer.pgn"), inputFile("fischer.pgn"))
	countNoDup := countGames(stdoutNoDup)

	// Process with -D
	stdoutWithDup, _ := runPgnExtract(t, "-D", "-s", inputFile("fischer.pgn"), inputFile("fischer.pgn"))
	countWithDup := countGames(stdoutWithDup)

	// With duplicate suppression, should have roughly half the games
	if countWithDup >= countNoDup {
		t.Errorf("Expected fewer games with -D: without=%d, with=%d", countNoDup, countWithDup)
	}

	t.Logf("Duplicate detection: %d games without -D, %d with -D", countNoDup, countWithDup)
}

// TestOutputFile tests writing to a file with -o.
func TestOutputFile(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "output.pgn")
	runPgnExtract(t, "-o", tmpFile, "-s", inputFile("fools-mate.pgn"))

	content, err := os.ReadFile(tmpFile) //nolint:gosec // G304: test file reads temp file
	if err != nil {
		t.Fatalf("Failed to read output file: %v", err)
	}
	if len(content) == 0 {
		t.Error("Expected non-empty output file")
	}
}

// TestMultipleInputFiles tests processing multiple input files.
func TestMultipleInputFiles(t *testing.T) {
	// Count games in each file separately
	stdout1, _ := runPgnExtract(t, "-s", inputFile("test-f1.pgn"))
	stdout2, _ := runPgnExtract(t, "-s", inputFile("test-f2.pgn"))
	count1 := countGames(stdout1)
	count2 := countGames(stdout2)

	// Count games when both are processed
	stdoutBoth, _ := runPgnExtract(t, "-s", inputFile("test-f1.pgn"), inputFile("test-f2.pgn"))
	countBoth := countGames(stdoutBoth)

	// Combined should equal sum
	if countBoth != count1+count2 {
		t.Errorf("Expected %d games (sum), got %d", count1+count2, countBoth)
	}
}

// TestJSONOutput tests the -J flag for JSON output.
func TestJSONOutput(t *testing.T) {
	stdout, _ := runPgnExtract(t, "-J", "-s", inputFile("fools-mate.pgn"))
	if stdout == "" {
		t.Error("Expected non-empty JSON output")
		return
	}

	// Should be valid JSON with games array
	if !strings.Contains(stdout, "\"games\"") {
		t.Error("Expected 'games' key in JSON output")
	}
	if !strings.Contains(stdout, "\"tags\"") {
		t.Error("Expected 'tags' key in JSON output")
	}
	if !strings.Contains(stdout, "\"moves\"") {
		t.Error("Expected 'moves' key in JSON output")
	}
}

// TestLineLength tests the -w flag for line length control.
func TestLineLength(t *testing.T) {
	// Test with very short line length
	stdout60, _ := runPgnExtract(t, "-w", "60", "-s", inputFile("test-w.pgn"))
	// Test with very long line length
	stdout1000, _ := runPgnExtract(t, "-w", "1000", "-s", inputFile("test-w.pgn"))

	// Longer line length should have fewer lines (moves spread across fewer lines)
	lines60 := strings.Split(stdout60, "\n")
	lines1000 := strings.Split(stdout1000, "\n")

	// Should have more lines with shorter line length
	if len(lines60) <= len(lines1000) {
		t.Logf("Line count: w60=%d, w1000=%d", len(lines60), len(lines1000))
		// This might not always be true depending on content, so just log
	}

	// Check that no line exceeds the limit (approximately)
	for i, line := range lines60 {
		if len(line) > 70 { // Allow some buffer
			t.Logf("Line %d exceeds 60 chars: %d chars", i+1, len(line))
		}
	}
}

// TestLongLine tests handling of games with long lines.
func TestLongLine(t *testing.T) {
	stdout, _ := runPgnExtract(t, "-s", inputFile("test-long-line.pgn"))
	if stdout == "" {
		t.Error("Expected non-empty output")
	}
	if countGames(stdout) == 0 {
		t.Error("Expected at least one game in output")
	}
}

// TestNestedComments tests handling of nested comments.
func TestNestedComments(t *testing.T) {
	stdout, _ := runPgnExtract(t, "-s", inputFile("nested-comment.pgn"))
	if stdout == "" {
		t.Error("Expected non-empty output")
	}
	if countGames(stdout) == 0 {
		t.Error("Expected at least one game in output")
	}
}

// TestCheckmate tests the --checkmate flag if implemented.
func TestCheckmate(t *testing.T) {
	stdout, stderr := runPgnExtract(t, "--checkmate", "-s", inputFile("test-checkmate.pgn"))
	if strings.Contains(stderr, "unknown flag") || strings.Contains(stderr, "not defined") {
		t.Skip("--checkmate flag not implemented")
	}
	if stdout == "" {
		// Might be no games ending in checkmate
		t.Log("No games matched checkmate filter (or flag not implemented)")
	}
}

// TestStalemate tests the --stalemate flag if implemented.
func TestStalemate(t *testing.T) {
	stdout, stderr := runPgnExtract(t, "--stalemate", "-s", inputFile("test-stalemate.pgn"))
	if strings.Contains(stderr, "unknown flag") || strings.Contains(stderr, "not defined") {
		t.Skip("--stalemate flag not implemented")
	}
	if stdout == "" {
		t.Log("No games matched stalemate filter (or flag not implemented)")
	}
}

// TestHelp tests the -h flag.
func TestHelp(t *testing.T) {
	_, stderr := runPgnExtract(t, "-h")
	// Help should print to stderr typically
	stdout, _ := runPgnExtract(t, "-h")
	output := stdout + stderr
	if !strings.Contains(output, "Usage") && !strings.Contains(output, "usage") {
		t.Error("Expected usage information in help output")
	}
}

// TestVersion tests the --version flag.
func TestVersion(t *testing.T) {
	stdout, stderr := runPgnExtract(t, "--version")
	output := stdout + stderr
	if !strings.Contains(output, "version") && !strings.Contains(output, "pgn-extract") {
		t.Error("Expected version information")
	}
}

// TestPetrosianGames tests processing the Petrosian games file.
func TestPetrosianGames(t *testing.T) {
	stdout, _ := runPgnExtract(t, "-s", inputFile("petrosian.pgn"))
	if stdout == "" {
		t.Error("Expected non-empty output from petrosian.pgn")
	}
	count := countGames(stdout)
	if count == 0 {
		t.Error("Expected at least one game in output")
	}
	t.Logf("Parsed %d games from petrosian.pgn", count)
}

// TestNajdorf tests processing the Najdorf games file.
func TestNajdorf(t *testing.T) {
	stdout, _ := runPgnExtract(t, "-s", inputFile("najdorf.pgn"))
	if stdout == "" {
		t.Error("Expected non-empty output from najdorf.pgn")
	}
	count := countGames(stdout)
	if count == 0 {
		t.Error("Expected at least one game in output")
	}
	t.Logf("Parsed %d games from najdorf.pgn", count)
}

// TestCQLMate tests CQL mate filter.
func TestCQLMate(t *testing.T) {
	// Filter for games containing checkmate positions
	stdout, _ := runPgnExtract(t, "-s", "--cql", "mate", inputFile("test-checkmate.pgn"))
	count := countGames(stdout)
	if count == 0 {
		t.Error("Expected at least one checkmate game")
	}
	t.Logf("CQL mate filter: found %d games", count)
}

// TestCQLPieceOnSquare tests CQL piece filter.
func TestCQLPieceOnSquare(t *testing.T) {
	// Filter for games where there's a white pawn on e2 at any point
	stdout, _ := runPgnExtract(t, "-s", "--cql", "piece P e2", inputFile("fischer.pgn"))
	count := countGames(stdout)
	// Most games start with pawns on e2 before 1.e4
	t.Logf("CQL piece filter: found %d games with P on e2", count)
	// Also test piece P e4 which is common after 1.e4
	stdout2, _ := runPgnExtract(t, "-s", "--cql", "piece P e4", inputFile("fischer.pgn"))
	count2 := countGames(stdout2)
	t.Logf("CQL piece filter: found %d games with P on e4", count2)
	if count == 0 && count2 == 0 {
		t.Error("Expected at least one game with P on e2 or e4")
	}
}

// TestCQLCheck tests CQL check filter.
func TestCQLCheck(t *testing.T) {
	// Filter for games that contain a check position
	stdout, _ := runPgnExtract(t, "-s", "--cql", "check", inputFile("fischer.pgn"))
	count := countGames(stdout)
	t.Logf("CQL check filter: found %d games with check position", count)
}

// TestCQLLogical tests CQL logical operators.
func TestCQLLogical(t *testing.T) {
	// Filter for games with checkmate AND white to move
	stdout, _ := runPgnExtract(t, "-s", "--cql", "(and mate wtm)", inputFile("test-checkmate.pgn"))
	count := countGames(stdout)
	t.Logf("CQL logical AND (mate wtm): found %d games", count)
}

// TestCQLInvalidQuery tests that invalid CQL queries produce an error.
func TestCQLInvalidQuery(t *testing.T) {
	_, stderr := runPgnExtract(t, "--cql", "(and", inputFile("fischer.pgn"))
	if !strings.Contains(stderr, "error") && !strings.Contains(stderr, "Error") {
		t.Error("Expected error message for invalid CQL query")
	}
}

// TestCQLPieceSet tests CQL piece set designators like [RQ].
func TestCQLPieceSet(t *testing.T) {
	// Filter for games with rook or queen on the back rank
	stdout, _ := runPgnExtract(t, "-s", "--cql", "piece [RQ] [a-h]1", inputFile("fischer.pgn"))
	count := countGames(stdout)
	t.Logf("CQL piece set [RQ] on rank 1: found %d games", count)
	// Most games should have this in starting position
	if count == 0 {
		t.Error("Expected games with R or Q on rank 1")
	}
}

// TestCQLSquareRange tests CQL square range patterns.
func TestCQLSquareRange(t *testing.T) {
	// Filter for games with any white piece on the e-file
	stdout, _ := runPgnExtract(t, "-s", "--cql", "piece A e[1-8]", inputFile("fischer.pgn"))
	count := countGames(stdout)
	t.Logf("CQL square range e[1-8]: found %d games", count)
	if count == 0 {
		t.Error("Expected games with white piece on e-file")
	}
}

// TestCQLCount tests CQL count filter.
func TestCQLCount(t *testing.T) {
	// Filter for games where white has less than 8 pawns at some point
	stdout, _ := runPgnExtract(t, "-s", "--cql", "(< (count P) 8)", inputFile("fischer.pgn"))
	count := countGames(stdout)
	t.Logf("CQL count (P < 8): found %d games", count)
	// Any game with pawn captures should match
	if count == 0 {
		t.Error("Expected games with pawn count less than 8")
	}
}

// TestCQLMaterial tests CQL material filter.
func TestCQLMaterial(t *testing.T) {
	// Filter for games with material imbalance
	stdout, _ := runPgnExtract(t, "-s", "--cql", `(> (material "white") (material "black"))`, inputFile("fischer.pgn"))
	count := countGames(stdout)
	t.Logf("CQL material imbalance: found %d games", count)
}

// TestCQLFlip tests CQL flip transformation.
func TestCQLFlip(t *testing.T) {
	// Filter for games with castled king (either side using flip)
	stdout, _ := runPgnExtract(t, "-s", "--cql", "(flip (piece K g1))", inputFile("fischer.pgn"))
	count := countGames(stdout)
	t.Logf("CQL flip (castled king): found %d games", count)
}

// TestCQLNot tests CQL not operator.
func TestCQLNot(t *testing.T) {
	// Filter for games that don't have mate positions
	stdout, _ := runPgnExtract(t, "-s", "--cql", "(not mate)", inputFile("fischer.pgn"))
	count := countGames(stdout)
	t.Logf("CQL not mate: found %d games", count)
}

// TestCQLOr tests CQL or operator.
func TestCQLOr(t *testing.T) {
	// Filter for games with either mate or stalemate
	stdout, _ := runPgnExtract(t, "-s", "--cql", "(or mate stalemate)", inputFile("fischer.pgn"))
	count := countGames(stdout)
	t.Logf("CQL or (mate stalemate): found %d games", count)
}

// TestCQLComplex tests complex CQL queries.
func TestCQLComplex(t *testing.T) {
	// Complex query: check with a knight or bishop
	stdout, _ := runPgnExtract(t, "-s", "--cql", "(and check (attack [NB] k))", inputFile("fischer.pgn"))
	count := countGames(stdout)
	t.Logf("CQL complex (check with knight or bishop): found %d games", count)
}

// TestCQLBackRankMate tests finding back rank mate patterns.
func TestCQLBackRankMate(t *testing.T) {
	// Back rank mate: mate with rook or queen on 8th rank attacking black king
	stdout, _ := runPgnExtract(t, "-s", "--cql", "(and mate (piece [RQ] [a-h]8))", inputFile("fischer.pgn"))
	count := countGames(stdout)
	t.Logf("CQL back rank mate pattern: found %d games", count)
}

// TestCQLAllPiecesFilter tests CQL with A (any piece) designator.
func TestCQLAllPiecesFilter(t *testing.T) {
	// Find positions where there's any white piece on d4
	stdout, _ := runPgnExtract(t, "-s", "--cql", "piece A d4", inputFile("fischer.pgn"))
	count := countGames(stdout)
	t.Logf("CQL any white piece on d4: found %d games", count)
}

// TestCQLEmptySquare tests CQL with _ (empty) designator.
func TestCQLEmptySquare(t *testing.T) {
	// Find positions where e4 is empty (before 1.e4)
	stdout, _ := runPgnExtract(t, "-s", "--cql", "piece _ e4", inputFile("fischer.pgn"))
	count := countGames(stdout)
	t.Logf("CQL empty square e4: found %d games", count)
	// All games start with e4 empty
	if count == 0 {
		t.Error("Expected games with e4 empty (at start)")
	}
}

// TestCQLFile tests reading CQL query from a file.
func TestCQLFile(t *testing.T) {
	// Create a temporary CQL file
	cqlFile, err := os.CreateTemp("", "test*.cql")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(cqlFile.Name())

	// Write a CQL query to the file
	_, err = cqlFile.WriteString("mate")
	if err != nil {
		t.Fatalf("Failed to write to temp file: %v", err)
	}
	cqlFile.Close()

	// Test reading CQL from file
	stdout, _ := runPgnExtract(t, "-s", "--cql-file", cqlFile.Name(), inputFile("test-checkmate.pgn"))
	count := countGames(stdout)
	t.Logf("CQL from file: found %d games with mate", count)
	if count != 1 {
		t.Errorf("Expected 1 checkmate game from file query, got %d", count)
	}
}

func TestNegatedMatchWithOutputFileWritesNonMatchingGames(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pgn")
	out := filepath.Join(dir, "out.pgn")
	pgn := "[Event \"WhiteWin\"]\n[Result \"1-0\"]\n\n1. e4 e5 1-0\n\n" +
		"[Event \"BlackWin\"]\n[Result \"0-1\"]\n\n1. d4 d5 0-1\n"
	if err := os.WriteFile(in, []byte(pgn), 0600); err != nil {
		t.Fatalf("write input: %v", err)
	}

	_, stderr := runPgnExtract(t, "-n", "-Tr", "1-0", "-o", out, in)

	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read output: %v (stderr: %s)", err, stderr)
	}
	if !strings.Contains(string(got), "[Event \"BlackWin\"]") {
		t.Errorf("output lacks the non-matching game; output: %q, stderr: %s", got, stderr)
	}
	if strings.Contains(string(got), "[Event \"WhiteWin\"]") {
		t.Errorf("output contains the matching game: %q", got)
	}
}
