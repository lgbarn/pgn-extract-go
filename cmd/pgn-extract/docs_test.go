package main

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	helpOption  = regexp.MustCompile(`(?m)^  -(\S+)`)
	guideOption = regexp.MustCompile("(?m)^\\| `--?([^ `]+)")
)

// Negative numbers are not permitted, so the help must not show one as the usual value.
func TestTheHelpShowsNoNegativeNumber(t *testing.T) {
	_, help, _ := runForStatus(t, "-h")

	if !strings.Contains(help, "  -exactply int\n") {
		t.Fatalf("no option -exactply in the help text:\n%s", help)
	}
	if strings.Contains(help, "(default -") {
		t.Errorf("a negative default in the help text:\n%s", help)
	}
}

// TestTheGuideDescribesAllOptions compares the help text of the program with the option
// tables in docs/README.md, in both directions.
func TestTheGuideDescribesAllOptions(t *testing.T) {
	_, help, _ := runForStatus(t, "-h")
	guide := readTestFile(t, filepath.Join("..", "..", "docs", "README.md"))

	inHelp := namesIn(helpOption, help)
	inGuide := namesIn(guideOption, guide)
	if len(inHelp) == 0 {
		t.Fatalf("no options in the help text:\n%s", help)
	}
	for _, name := range inHelp {
		if !slices.Contains(inGuide, name) {
			t.Errorf("docs/README.md has no table row for the option -%s", name)
		}
	}
	for _, name := range inGuide {
		if !slices.Contains(inHelp, name) {
			t.Errorf("docs/README.md describes the option -%s, which the program does not have", name)
		}
	}
}

func namesIn(pattern *regexp.Regexp, text string) []string {
	matches := pattern.FindAllStringSubmatch(text, -1)
	names := make([]string, 0, len(matches))
	for _, match := range matches {
		names = append(names, match[1])
	}
	return names
}
