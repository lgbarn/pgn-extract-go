package main

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Commands of the C version can have the long names. Other tests check what the short ones do.
func TestLongOptionNames(t *testing.T) {
	const shuffle = "Nf3 Nf6 Ng1 Ng8 " // 25 times are 50 moves, 38 times are more than 75 moves
	input := writeTestFile(t, "in.pgn",
		pgnGame("a", "1. e4 $1 {comment} (1. d4) e5 *", `[ECO "B00"]`)+
			pgnGame("b", "1. e4 e5 *")+
			pgnGame("fifty", strings.Repeat(shuffle, 25)+"*")+
			pgnGame("seventyfive", strings.Repeat(shuffle, 38)+"*")+
			pgnGame("mate", "1. f3 e5 2. g4 Qh4# 0-1"))
	tests := []struct{ long, short []string }{
		{[]string{"--50"}, []string{"--fifty"}},
		{[]string{"--help"}, []string{"-h"}},
		{[]string{"--json"}, []string{"-J"}},
		{[]string{"--linelength", "20"}, []string{"-w", "20"}},
		{[]string{"--nocomments"}, []string{"-C"}},
		{[]string{"--noduplicates"}, []string{"-D"}},
		{[]string{"--nonags"}, []string{"-N"}},
		{[]string{"--nounique"}, []string{"-U"}},
		{[]string{"--novars"}, []string{"-V"}},
		{[]string{"--quiet"}, []string{"-s"}},
		{[]string{"--seven"}, []string{"-7"}},
		{[]string{"--seventyfive"}, []string{"--75"}},
		{[]string{"-M"}, []string{"--checkmate"}},
	}
	plainOut, plainErr, _ := runForStatus(t, input)
	for _, tt := range tests {
		t.Run(tt.long[0], func(t *testing.T) {
			stdout, stderr, status := runForStatus(t, append(tt.long, input)...)

			wantOut, wantErr, _ := runForStatus(t, append(tt.short, input)...)
			if stdout != wantOut || stderr != wantErr || status != 0 {
				t.Errorf("status %d, want the output of %s\nstdout:\n%s\nwant:\n%s\nstderr: %q, want %q", status, tt.short[0], stdout, wantOut, stderr, wantErr)
			}
			if stdout == plainOut && stderr == plainErr {
				t.Error("the option has no effect")
			}
		})
	}
}

func TestLongNamesOfOptionsWithFiles(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"check.pgn": pgnGame("old", "1. a4 *"),
		"in.pgn":    pgnGame("a", "1. a4 *") + pgnGame("b", "1. b4 *") + pgnGame("c", "1. b4 *"),
		"all.pgn":   pgnGame("before", "1. d4 *"),
		"new.pgn":   pgnGame("before", "1. d4 *"),
	})

	_, _, first := runForStatus(t, inDir(dir, []string{"--noduplicates", "--checkfile", "DIR/check.pgn", "--duplicates", "DIR/same.pgn", "--output", "DIR/new.pgn", "DIR/in.pgn"})...)
	_, _, second := runForStatus(t, inDir(dir, []string{"--append", "DIR/all.pgn", "DIR/in.pgn"})...)

	files := eventsInFiles(t, dir)
	want := map[string][]string{
		"check.pgn": {"old"}, "in.pgn": {"a", "b", "c"},
		"new.pgn": {"b"}, "same.pgn": {"a", "c"}, "all.pgn": {"before", "a", "b", "c"},
	}
	if !reflect.DeepEqual(files, want) || first != 0 || second != 0 {
		t.Errorf("status %d and %d, files %q, want %q", first, second, files, want)
	}
}

// -a has no value, so a person can think that the same is true for --append.
func TestAppendNeedsAFile(t *testing.T) {
	for _, value := range []string{"-o", ""} {
		_, stderr, status := runForStatus(t, "--append", value, filepath.Join(t.TempDir(), "out.pgn"))

		want := fmt.Sprintf("invalid value %q for flag -append: use the name of the output file", value)
		if status != 2 || !strings.HasPrefix(stderr, want) {
			t.Errorf("status %d, stderr %q; want status 2 and %q", status, preview200(stderr), want)
		}
	}
}

func TestSummary(t *testing.T) {
	const matched = "1 game(s) matched out of 3.\n"
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"silent mode", []string{"-s", "-Tw", "Tal"}, ""},
		{"silent mode with the summary", []string{"-s", "--summary", "-Tw", "Tal"}, matched},
		{"summary before the silent mode", []string{"--summary", "--quiet", "-Tw", "Tal"}, matched},
		{"summary without the silent mode", []string{"--summary", "-Tw", "Tal"}, matched},
		{"summary of duplicates", []string{"-s", "--summary", "-D"}, "2 game(s) output, 1 duplicate(s) out of 3.\n"},
		{"report mode", []string{"-r", "-Tw", "Tal"}, ""},
		{"report mode with the summary", []string{"-r", "--summary", "-D", "-Tw", "Tal"}, matched},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := writeTestFile(t, "in.pgn", pgnGame("a", "1. a4 *", `[White "Tal"]`)+pgnGame("b", "1. b4 *")+pgnGame("c", "1. a4 *"))

			_, stderr, status := runForStatus(t, append(tt.args, input)...)

			if stderr != tt.want || status != 0 {
				t.Errorf("status %d, stderr = %q, want %q", status, stderr, tt.want)
			}
		})
	}
}
