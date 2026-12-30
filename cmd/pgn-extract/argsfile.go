// argsfile.go - Files with command-line arguments (-A)
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/matching"
)

// optionsWithLines are the options whose value is a file with one criterion or tag name on each
// line. In an argument file of the C version, these lines can follow the option itself.
const optionsWithLines = "tvxyzR"

// linesInArgsFile has the lines that follow such an option. The key is the option and the name of
// the argument file, such as "-t args.txt".
var linesInArgsFile = map[string]string{}

// loadArgsFromFileIfSpecified returns the arguments in the files of all -A options.
// This must happen before flag.Parse() to inject file arguments.
func loadArgsFromFileIfSpecified() []string {
	var args []string
	for _, filename, rest := cutArgsFile(os.Args[1:]); filename != ""; _, filename, rest = cutArgsFile(rest) {
		fileArgs, err := expandArgsFile(filename, nil)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error loading arguments file %v\n", err)
			os.Exit(1)
		}
		args = append(args, fileArgs...)
	}
	return args
}

// cutArgsFile returns the name of the file of the first -A option in args, and the arguments
// before and after this option. Without such an option, the name is empty and all arguments are
// before it.
func cutArgsFile(args []string) (before []string, filename string, after []string) {
	for i, arg := range args {
		if arg == "--" {
			break
		}
		option, value, hasValue := strings.Cut(arg, "=")
		// The flag package accepts one or two hyphens
		if option != "-A" && option != "--A" {
			continue
		}
		next := i + 1
		if !hasValue && next < len(args) {
			value = args[next]
			next++
		}
		if value != "" {
			return args[:i], value, args[next:]
		}
	}
	return args, "", nil
}

// expandArgsFile returns the arguments in a file. The arguments of a file that it names stand
// at the place of that name. open has the names of the files that the program is reading.
func expandArgsFile(filename string, open []string) ([]string, error) {
	if slices.Contains(open, filename) {
		return nil, fmt.Errorf("%s: the file reads itself", filename)
	}
	open = append(open, filename)
	rest, err := loadArgsFile(filename)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filename, err)
	}

	var args []string
	for {
		before, nested, after := cutArgsFile(rest)
		args = append(args, before...)
		if nested == "" {
			return args, nil
		}
		nestedArgs, err := expandArgsFile(nested, open)
		if err != nil {
			return nil, err
		}
		args = append(args, "-A="+nested)
		args = append(args, nestedArgs...)
		rest = after
	}
}

// loadArgsFile reads command-line arguments from a file.
// Empty lines and lines that start with # or % are comments.
// If the first other line starts with a colon, the file has the format of the C version.
func loadArgsFile(filename string) ([]string, error) {
	file, err := os.Open(filename) // #nosec G304 G703 -- the user names the file
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var lines []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		lines = append(lines, strings.TrimSpace(scanner.Text()))
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	isArgument := func(line string) bool { return line != "" && !matching.IsComment(line) }
	if first := slices.IndexFunc(lines, isArgument); first >= 0 && strings.HasPrefix(lines[first], ":") {
		return parseCArgs(filename, lines)
	}
	var args []string
	for _, line := range lines {
		if isArgument(line) {
			// Split line into individual arguments (handles quoted strings)
			args = append(args, splitArgsLine(line)...)
		}
	}
	return args, nil
}

// parseCArgs returns the arguments in the lines of a file with the format of the C version. Each
// argument has its own line and a colon before it:
//
//	:-TpTal              an option of one letter, with its value directly after it
//	:--dropply 2         an option with a long name
//	:games.pgn           an input file
//
// The lines without a colon after an option of optionsWithLines are the lines of its file.
func parseCArgs(filename string, lines []string) ([]string, error) {
	var args []string
	current := ""                    // the option that a line without a colon belongs to
	linesOf := map[string][]string{} // the other lines are empty, so that messages have the right line numbers
	for i, line := range lines {
		argument, hasColon := strings.CutPrefix(line, ":")
		switch {
		case hasColon:
			name, value := parseCArgument(argument)
			current = ""
			if strings.Contains(optionsWithLines, name) {
				current = name
			}
			switch {
			case name == "":
				args = append(args, value)
			case flag.Lookup(name) == nil:
				return nil, fmt.Errorf("line %d: unknown option -%s", i+1, name)
			case value != "":
				args = append(args, "-"+name+"="+value)
			case isSwitch(name):
				args = append(args, "-"+name)
			case current == "":
				return nil, fmt.Errorf("line %d: -%s needs a value", i+1, name)
			}
		case current != "" && linesOf[current] != nil:
			linesOf[current][i] = line
		case line == "" || matching.IsComment(line):
		case current == "":
			return nil, fmt.Errorf("line %d: %q has no colon, and it does not follow an option such as :-t", i+1, line)
		default:
			linesOf[current] = make([]string, len(lines))
			linesOf[current][i] = line
			args = append(args, "-"+current+"="+filename)
		}
	}
	for name, lines := range linesOf {
		linesInArgsFile["-"+name+" "+filename] = strings.Join(lines, "\n")
	}
	return args, nil
}

// parseCArgument returns the name that an option of the C version has in this program, and its
// value. For an input file, the name is empty.
func parseCArgument(argument string) (name, value string) {
	if long, isLong := strings.CutPrefix(argument, "--"); isLong {
		name, value, _ = strings.Cut(long, " ")
		if name == "startply" {
			name = "matchstartply"
		}
		return name, strings.TrimSpace(value)
	}
	option, isOption := strings.CutPrefix(argument, "-")
	if !isOption || option == "" {
		return "", argument
	}

	name, value = option[:1], strings.TrimSpace(option[1:])
	switch {
	case name == "a":
		name = "append"
	case name == "b" || name == "p":
		return parseCBound(name, value)
	case name == "e" && value == "":
		value = "eco.pgn"
	case name == "n":
		name = "nonmatching"
	case name == "T" && value != "":
		name, value = "T"+value[:1], strings.TrimSpace(value[1:])
	case name == "W" && value == "":
		value = "source"
	case name == "?":
		name = "h"
	}
	return name, value
}

// parseCBound returns the option for a number of moves (b) or plies (p). The letter before the
// number is l for the lower limit, u for the upper limit, or e for the exact number.
func parseCBound(option, value string) (name, number string) {
	unit := "ply"
	if option == "b" {
		unit = "moves"
	}
	if number, found := strings.CutPrefix(value, "l"); found {
		return "min" + unit, number
	}
	if number, found := strings.CutPrefix(value, "u"); found {
		return "max" + unit, number
	}
	return "exact" + unit, strings.TrimPrefix(value, "e")
}

// isSwitch reports whether an option can stand without a value.
func isSwitch(name string) bool {
	value, ok := flag.Lookup(name).Value.(interface{ IsBoolFlag() bool })
	return ok && value.IsBoolFlag()
}

// loadLines calls load with the lines of the file of an option, or with the lines that follow the
// option in an argument file.
func loadLines(option, filename string, load func(io.Reader) error) error {
	if lines, found := linesInArgsFile[option+" "+filename]; found {
		return load(strings.NewReader(lines))
	}
	file, err := os.Open(filename) // #nosec G304 -- the user names the file
	if err != nil {
		return err
	}
	defer file.Close()
	return load(file)
}

// splitArgsLine splits a line into individual arguments, respecting quotes.
func splitArgsLine(line string) []string {
	var args []string
	var current strings.Builder
	inQuote := false
	quoteChar := rune(0)

	for _, r := range line {
		switch {
		case !inQuote && (r == '"' || r == '\''):
			inQuote = true
			quoteChar = r
		case inQuote && r == quoteChar:
			inQuote = false
			quoteChar = 0
		case !inQuote && (r == ' ' || r == '\t'):
			if current.Len() > 0 {
				args = append(args, current.String())
				current.Reset()
			}
		default:
			current.WriteRune(r)
		}
	}

	if current.Len() > 0 {
		args = append(args, current.String())
	}

	return args
}
