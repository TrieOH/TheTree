package main

import (
	_ "embed"
	"fmt"
	"os"
	"regexp"
	"strconv"

	"golang.org/x/term"
)

// The wax seal, already colored: half blocks for the seal, braille for the
// letters. Wine red is WSPR's color.
//
//go:embed logo.ans
var logo string

const logoWidth = 50

var trueColor = regexp.MustCompile(`([34])8;2;(\d+);(\d+);(\d+)`)

// logoFor is the logo for a terminal, or nothing where it wouldn't look right.
func logoFor(f *os.File, s style) string {
	width, _, err := term.GetSize(int(f.Fd()))
	if !s.on || err != nil || width < logoWidth {
		return ""
	}
	return s.fit(logo) + "\n"
}

// levels are what each of red, green and blue can be in the 256 colors.
var levels = [...]int{0, 95, 135, 175, 215, 255}

// fit turns 24-bit colors into the 256 for terminals that don't say they know
// more. Blue is rounded down: rounded up, wine red turns magenta.
func (s style) fit(text string) string {
	if s.full {
		return text
	}
	return trueColor.ReplaceAllStringFunc(text, func(code string) string {
		m := trueColor.FindStringSubmatch(code)
		var step [3]int
		for i := range step {
			n, _ := strconv.Atoi(m[i+2]) // the pattern only lets digits in
			for step[i]+1 < len(levels) && n >= levels[step[i]+1] {
				step[i]++
			}
			if i < 2 && step[i]+1 < len(levels) && 2*n > levels[step[i]]+levels[step[i]+1] {
				step[i]++
			}
		}
		return fmt.Sprintf("%s8;5;%d", m[1], 16+36*step[0]+6*step[1]+step[2])
	})
}
