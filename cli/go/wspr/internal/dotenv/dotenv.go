// Package dotenv parses and formats .env files.
package dotenv

import (
	"fmt"
	"regexp"
	"strings"
)

var assignment = regexp.MustCompile(`^(?:export[ \t]+)?([A-Za-z_][A-Za-z0-9_]*)[ \t]*=[ \t]*`)

// plain is a value that needs no quotes.
var plain = regexp.MustCompile(`^[A-Za-z0-9_./:@%+,=-]+$`)

// Parse reads KEY=value lines. Values can be bare, in 'single quotes' (as
// is) or in "double quotes" (with \n, \r, \t, \", \\ and \$), and quoted ones
// can span lines. A # after a space starts a comment. $NAME is kept as
// written, never expanded: a password may well have a $ in it.
func Parse(text string) (map[string]string, error) {
	values := map[string]string{}
	text = strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
	line := 1
	for text != "" {
		rest, _, _ := strings.Cut(text, "\n")
		if trimmed := strings.TrimSpace(rest); trimmed == "" || trimmed[0] == '#' {
			_, text, _ = strings.Cut(text, "\n")
			line++
			continue
		}
		text = strings.TrimLeft(text, " \t")
		match := assignment.FindStringSubmatch(text)
		if match == nil {
			return nil, fmt.Errorf("line %d: expected NAME=value", line)
		}
		name := match[1]
		value, after, err := readValue(text[len(match[0]):])
		if err != nil {
			return nil, fmt.Errorf("line %d: %s: %w", line, name, err)
		}
		_, twice := values[name]
		if twice {
			return nil, fmt.Errorf("line %d: %s is there twice", line, name)
		}
		values[name] = value
		line += strings.Count(text[:len(text)-len(after)], "\n")
		text = after
	}
	return values, nil
}

// readValue reads one value, consumes the rest of its line, and returns the remaining text.
func readValue(text string) (value, after string, err error) {
	if text == "" || (text[0] != '\'' && text[0] != '"') {
		bare, after, _ := strings.Cut(text, "\n")
		return stripComment(bare), after, nil
	}
	quote, body := text[0], text[1:]
	var b strings.Builder
	for i := 0; i < len(body); i++ {
		switch c := body[i]; {
		case c == quote:
			tail, after, _ := strings.Cut(body[i+1:], "\n")
			if extra := strings.TrimSpace(tail); extra != "" && extra[0] != '#' {
				return "", "", fmt.Errorf("unexpected text after the closing %c", quote)
			}
			return b.String(), after, nil
		case c == '\\' && quote == '"' && i+1 < len(body):
			i++
			b.WriteString(unescape(body[i]))
		default:
			b.WriteByte(c)
		}
	}
	return "", "", fmt.Errorf("no closing %c", quote)
}

func unescape(c byte) string {
	switch c {
	case 'n':
		return "\n"
	case 'r':
		return "\r"
	case 't':
		return "\t"
	case '"', '\\', '$':
		return string(c)
	default:
		return "\\" + string(c) // not an escape: keep both characters
	}
}

func stripComment(s string) string {
	for i := range len(s) {
		if s[i] == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t') {
			s = s[:i]
			break
		}
	}
	return strings.TrimSpace(s)
}

// Format writes a line Parse reads back as the same value.
func Format(name, value string) string {
	if plain.MatchString(value) {
		return name + "=" + value
	}
	return name + `="` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "\n", `\n`, "\r", `\r`).Replace(value) + `"`
}
