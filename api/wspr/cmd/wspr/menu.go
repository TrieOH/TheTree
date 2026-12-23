package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"
)

// errCancelled is the user leaving a menu, which needs no message.
var errCancelled = errors.New("cancelled")

// menu is a list to choose from with the arrow keys.
type menu struct {
	question string
	names    []string
	notes    []string // one for each name, or none
	at       int      // the one the arrow is on
	inUse    string   // marked, if it's there
}

type choice int

const (
	choosingStill choice = iota
	chosen
	left
)

// press handles what was typed. It returns the start of a key that isn't all
// there yet, to go before what's typed next.
func (m *menu) press(typed string) (choice, string) {
	for typed != "" {
		if typed == "\x1b[" || typed == "\x1bO" {
			return choosingStill, typed
		}
		key := typed[:1]
		if len(typed) > 2 && (typed[:2] == "\x1b[" || typed[:2] == "\x1bO") {
			key = "\x1b[" + typed[2:3]
			typed = typed[2:]
		}
		typed = typed[1:]
		switch key {
		case "\x1b[A", "k", "\x10": // up, or Ctrl-P
			m.at = (m.at + len(m.names) - 1) % len(m.names)
		case "\x1b[B", "j", "\x0e": // down, or Ctrl-N
			m.at = (m.at + 1) % len(m.names)
		case "\r", "\n":
			return chosen, ""
		case "\x1b", "q", "\x03", "\x04": // Esc, Ctrl-C or Ctrl-D
			return left, ""
		}
	}
	return choosingStill, ""
}

// lines draws the menu in at most height lines, scrolled to the arrow.
// Projects go under their owner, like in wspr list.
func (m *menu) lines(s style, height int) []string {
	var rows []string
	owner, arrow, width := "", 0, widest(m.names)
	for i, name := range m.names {
		indent := ""
		if o, slug, ok := strings.Cut(name, "/"); ok {
			if o != owner {
				owner = o
				rows = append(rows, "  "+s.accent(owner))
			}
			indent, name = "  ", slug
		}
		row := "  " + indent + name
		if i == m.at {
			arrow = len(rows)
			row = indent + s.rose("❯ "+name)
		}
		if m.notes != nil {
			row += pad("", width-utf8.RuneCountInString(name)) + "  " + s.dim(m.notes[i])
		}
		if m.names[i] == m.inUse {
			row += "  " + s.green("● in use")
		}
		rows = append(rows, row)
	}
	room := max(1, height-1)
	if len(rows) > room {
		from := min(max(0, arrow-room/2), len(rows)-room)
		rows = rows[from : from+room]
	}
	title := s.accent("?") + " " + m.question + "  " + s.dim("↑ ↓ and Enter")
	return append([]string{title}, rows...)
}

// canChoose reports whether there's a person there to use a menu.
func (a *app) canChoose() bool {
	return term.IsTerminal(int(a.in.Fd())) && term.IsTerminal(int(os.Stderr.Fd())) && os.Getenv("TERM") != "dumb"
}

// choose shows the menu until something is chosen, then removes it.
func (a *app) choose(m menu) (name string, err error) {
	fd := int(a.in.Fd())
	before, err := term.MakeRaw(fd)
	if err != nil {
		return "", err
	}
	drawn := 0
	erase := func() string {
		if drawn == 0 {
			return ""
		}
		return fmt.Sprintf("\x1b[%dA\r\x1b[J", drawn)
	}
	fmt.Fprint(os.Stderr, "\x1b[?25l\x1b[?7l") // no cursor, and no wrapping: a row is a line
	defer func() {
		fmt.Fprint(os.Stderr, erase()+"\x1b[?7h\x1b[?25h")
		err = errors.Join(err, term.Restore(fd, before))
	}()

	pending, typed := "", make([]byte, 64)
	for {
		_, height, sizeErr := term.GetSize(int(os.Stderr.Fd()))
		if sizeErr != nil || height < 3 {
			height = 24
		}
		lines := m.lines(a.err, height-1)
		fmt.Fprint(os.Stderr, erase()+strings.Join(lines, "\r\n")+"\r\n")
		drawn = len(lines)

		n, err := a.in.Read(typed)
		if err != nil {
			return "", fmt.Errorf("reading the answer: %w", err)
		}
		var did choice
		did, pending = m.press(pending + string(typed[:n]))
		switch did {
		case chosen:
			return m.names[m.at], nil
		case left:
			return "", errCancelled
		case choosingStill:
		}
	}
}
