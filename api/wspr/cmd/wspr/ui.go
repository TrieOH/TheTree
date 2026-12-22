package main

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"
)

// style colors text for a terminal. The zero one leaves it alone, for pipes,
// files and people who set NO_COLOR. All but wine red and rose are the terminal's
// own colors, so they fit light and dark themes.
type style struct {
	on   bool
	full bool // the terminal has 24-bit color
}

func styleFor(f *os.File) style {
	depth := os.Getenv("COLORTERM")
	return style{
		on:   term.IsTerminal(int(f.Fd())) && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb",
		full: depth == "truecolor" || depth == "24bit",
	}
}

func (s style) wrap(code, text string) string {
	if !s.on || text == "" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s style) bold(text string) string   { return s.wrap("1", text) }
func (s style) dim(text string) string    { return s.wrap("2", text) }
func (s style) red(text string) string    { return s.wrap("1;31", text) }
func (s style) green(text string) string  { return s.wrap("32", text) }
func (s style) rose(text string) string   { return s.wrap(s.fit("38;2;236;128;156"), text) }
func (s style) accent(text string) string { return s.wrap(s.fit("1;38;2;206;70;104"), text) } // wine red

// say is for people. It goes to stderr, so stdout has only results.
func (*app) say(format string, args ...any) { fmt.Fprintf(os.Stderr, format+"\n", args...) }

// done says something worked.
func (a *app) done(format string, args ...any) {
	a.say("%s %s", a.err.green("✓"), fmt.Sprintf(format, args...))
}

// heading goes above a list, on stderr: where it's from and how long it is.
func (a *app) heading(size string) {
	a.say("%s  %s", a.where(), a.err.dim(size))
	if a.err.on {
		a.say("")
	}
}

// where is the target, for messages.
func (a *app) where() string {
	return strings.TrimSpace(a.err.accent(a.target.project) + " " + a.err.bold(a.target.environment))
}

// fail is how main shows an error.
func fail(s style, err error) string {
	first, rest, more := strings.Cut(err.Error(), "\n")
	text := s.red("✗") + " " + first
	if more {
		text += "\n" + paintHelp(s, rest)
	}
	return text
}

var (
	helpEntry   = regexp.MustCompile(`^  ([a-z]+)( {2,})(.*)$`)
	helpExample = regexp.MustCompile(`^  (wspr .*?)(  +.*)?$`)
)

// paintHelp colors a help text: its titles, its commands and its examples.
func paintHelp(s style, text string) string {
	if !s.on {
		return text
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if m := helpExample.FindStringSubmatch(line); m != nil {
			lines[i] = "  " + s.rose(m[1]) + s.dim(m[2])
		} else if m := helpEntry.FindStringSubmatch(line); m != nil {
			lines[i] = "  " + s.rose(m[1]) + m[2] + m[3]
		} else if strings.HasPrefix(line, "To ") && !strings.HasSuffix(line, ":") {
			lines[i] = s.dim(line)
		} else if title, ok := strings.CutSuffix(line, ":"); ok {
			lines[i] = s.bold(title)
		}
	}
	return strings.Join(lines, "\n")
}

func printHelp(out io.Writer, s style, text string) error {
	if s.on {
		text = "\n" + paintHelp(s, text) + "\n"
	}
	_, err := fmt.Fprint(out, text)
	return err
}

// pad fills text up to width. It counts before coloring, which adds
// characters nobody sees.
func pad(text string, width int) string {
	return text + strings.Repeat(" ", max(0, width-utf8.RuneCountInString(text)))
}
