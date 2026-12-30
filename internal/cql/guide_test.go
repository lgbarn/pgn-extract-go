package cql

import (
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func readGuide(t *testing.T) string {
	t.Helper()
	text, err := os.ReadFile("../../docs/CQL.md")
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(text), "\r\n", "\n") // Git writes \r\n on Windows
}

var (
	guideBlocks  = regexp.MustCompile("(?s)```.*?```")
	guideBlock   = regexp.MustCompile("(?s)```cql\n(.*?)```")
	guideCommand = regexp.MustCompile(`--cql '([^']*)'`)
	guideCode    = regexp.MustCompile("`([^`]+)`")
	guideWord    = regexp.MustCompile(`[a-z0-9]+(-[a-z0-9]+)*`)
)

// guideQueries returns the queries of the guide: the cql blocks, the arguments of --cql,
// and the code in the columns of the tables that have the name "Query".
func guideQueries(guide string) []string {
	var queries []string
	for _, pattern := range []*regexp.Regexp{guideBlock, guideCommand} {
		for _, match := range pattern.FindAllStringSubmatch(guide, -1) {
			queries = append(queries, match[1])
		}
	}
	column := -1
	for line := range strings.Lines(strings.ReplaceAll(guide, `\|`, "\x00")) {
		cells := strings.Split(line, "|")
		for i, cell := range cells {
			if strings.TrimSpace(cell) == "Query" {
				column = i
			}
		}
		if len(cells) == 1 {
			column = -1 // the end of the table
		}
		if column >= 0 {
			for _, match := range guideCode.FindAllStringSubmatch(cells[column], -1) {
				queries = append(queries, strings.ReplaceAll(match[1], "\x00", "|"))
			}
		}
	}
	return queries
}

func TestTheGuideHasValidQueries(t *testing.T) {
	queries := guideQueries(readGuide(t))
	if len(queries) < 80 {
		t.Fatalf("the test finds only %d queries in the guide", len(queries))
	}
	for _, query := range queries {
		if _, err := Parse(query); err != nil {
			t.Errorf("Parse(%q): %v", query, err)
		}
	}
}

func TestTheGuideDescribesAllFilters(t *testing.T) {
	described := map[string]bool{}
	text := guideBlocks.ReplaceAllString(readGuide(t), "")
	for _, match := range guideCode.FindAllStringSubmatch(text, -1) {
		for _, word := range guideWord.FindAllString(match[1], -1) {
			described[word] = true
		}
	}
	for _, name := range slices.Sorted(maps.Keys(builtins)) {
		if !described[name] {
			t.Errorf("the guide does not describe the filter %q", name)
		}
	}
}
