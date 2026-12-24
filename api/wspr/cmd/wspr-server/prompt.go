package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/term"
)

// errCancelled is the user pressing Ctrl-C, Ctrl-D, or Esc during a prompt.
var errCancelled = errors.New("cancelled")

type termStyle struct {
	on bool
}

func styleFor(f *os.File) termStyle {
	return termStyle{
		on: term.IsTerminal(int(f.Fd())) && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb",
	}
}

func (s termStyle) wrap(code, text string) string {
	if !s.on || text == "" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s termStyle) bold(text string) string   { return s.wrap("1", text) }
func (s termStyle) dim(text string) string    { return s.wrap("2", text) }
func (s termStyle) red(text string) string    { return s.wrap("1;31", text) }
func (s termStyle) green(text string) string  { return s.wrap("32", text) }
func (s termStyle) accent(text string) string { return s.wrap("1;35", text) }

type fieldSpec struct {
	label    string
	hint     string
	masked   bool
	validate func(value string) (ok bool, note string)
}

type fieldAction int

const (
	actionContinue fieldAction = iota
	actionSubmit
	actionCancel
)

type fieldState struct {
	spec    fieldSpec
	value   string
	touched bool
}

// consumeEscape consumes a leading ANSI escape sequence. It reports whether
// the caller should cancel (bare Esc), wait for more bytes, or continue with
// the remaining slice.
func consumeEscape(typed string) (rest string, cancel, incomplete bool) {
	if len(typed) == 1 {
		return "", true, false
	}
	if typed[1] != '[' && typed[1] != 'O' {
		return typed[1:], false, false
	}
	end := 2
	for end < len(typed) && (typed[end] < 0x40 || typed[end] > 0x7e) {
		end++
	}
	if end >= len(typed) {
		return typed, false, true
	}
	return typed[end+1:], false, false
}

// press applies raw terminal bytes to the field state and returns any
// incomplete escape or UTF-8 prefix to prepend to the next read.
func (f *fieldState) press(typed string) (fieldAction, string) {
	for len(typed) > 0 {
		if typed[0] == '\x1b' {
			rest, cancel, incomplete := consumeEscape(typed)
			if cancel {
				return actionCancel, ""
			}
			if incomplete {
				return actionContinue, rest
			}
			typed = rest
			continue
		}

		switch typed[0] {
		case '\x03', '\x04': // Ctrl-C or Ctrl-D
			return actionCancel, ""
		case '\r', '\n':
			f.touched = true
			if ok, _ := f.spec.validate(f.value); ok {
				return actionSubmit, ""
			}
			typed = typed[1:]
		case '\x7f', '\x08': // Backspace
			f.touched = true
			if f.value != "" {
				_, size := utf8.DecodeLastRuneInString(f.value)
				f.value = f.value[:len(f.value)-size]
			}
			typed = typed[1:]
		case '\x15': // Ctrl-U: clear line
			f.touched = true
			f.value = ""
			typed = typed[1:]
		case '\x17': // Ctrl-W: delete last word (or clear if masked)
			f.touched = true
			if f.spec.masked {
				f.value = ""
			} else {
				f.value = trimLastWord(f.value)
			}
			typed = typed[1:]
		default:
			rest, incomplete := f.appendRune(typed)
			if incomplete {
				return actionContinue, rest
			}
			typed = rest
		}
	}
	return actionContinue, ""
}

func (f *fieldState) appendRune(typed string) (rest string, incomplete bool) {
	if typed[0] < 0x20 {
		return typed[1:], false
	}
	if !utf8.FullRuneInString(typed) {
		return typed, true
	}
	r, size := utf8.DecodeRuneInString(typed)
	if r != utf8.RuneError && unicode.IsPrint(r) {
		f.value += string(r)
		f.touched = true
	}
	return typed[size:], false
}

func trimLastWord(s string) string {
	s = strings.TrimRightFunc(s, unicode.IsSpace)
	i := strings.LastIndexFunc(s, unicode.IsSpace)
	if i < 0 {
		return ""
	}
	return s[:i+1]
}

func (f *fieldState) displayValue() string {
	if f.spec.masked {
		return strings.Repeat("•", utf8.RuneCountInString(f.value))
	}
	return f.value
}

func (f *fieldState) render(s termStyle) []string {
	line1 := s.accent("?") + " " + s.bold(f.spec.label+":") + " " + f.displayValue() + s.dim("▎")
	var line2 string
	if !f.touched && f.value == "" {
		if f.spec.hint != "" {
			line2 = "  " + s.dim(f.spec.hint)
		}
	} else {
		ok, note := f.spec.validate(f.value)
		if ok {
			line2 = "  " + s.green("✓ "+note)
		} else {
			line2 = "  " + s.red("✗ "+note)
		}
	}
	return []string{line1, line2}
}

func (f *fieldState) doneLine(s termStyle) string {
	return s.green("✓") + " " + s.bold(f.spec.label+":") + " " + f.displayValue()
}

// askLive reads one field in raw terminal mode with live validation feedback
// under the prompt on every keystroke.
func askLive(in *os.File, out io.Writer, s termStyle, spec fieldSpec) (value string, err error) {
	fd := int(in.Fd())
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
	_, _ = fmt.Fprint(out, "\x1b[?25l\x1b[?7l")
	defer func() {
		_, _ = fmt.Fprint(out, "\x1b[?7h\x1b[?25h")
		err = errors.Join(err, term.Restore(fd, before))
	}()

	f := fieldState{spec: spec}
	pending, buf := "", make([]byte, 64)
	for {
		lines := f.render(s)
		_, _ = fmt.Fprint(out, erase()+strings.Join(lines, "\r\n")+"\r\n")
		drawn = len(lines)

		n, readErr := in.Read(buf)
		if readErr != nil {
			_, _ = fmt.Fprint(out, erase())
			return "", fmt.Errorf("reading the answer: %w", readErr)
		}
		var action fieldAction
		action, pending = f.press(pending + string(buf[:n]))
		switch action {
		case actionSubmit:
			_, _ = fmt.Fprint(out, erase()+f.doneLine(s)+"\r\n")
			return f.value, nil
		case actionCancel:
			_, _ = fmt.Fprint(out, erase())
			return "", errCancelled
		case actionContinue:
		}
	}
}
