package main

import (
	"context"
	"embed"
	"fmt"
	"strings"
)

//go:embed guides/*.txt
var guides embed.FS

// guideNames is the order they're listed in.
var guideNames = []string{"setup", "projects", "production", "scripts", "profiles", "wspr-server", "problems"}

func guide(name string) (string, error) {
	text, err := guides.ReadFile("guides/" + name + ".txt")
	return string(text), err
}

// docs prints a guide, picked from a list if it's not said which. Without a
// terminal it prints the list.
func (a *app) docs(_ context.Context, args []string) error {
	if len(args) > 1 {
		return worksLikeThis("docs")
	}
	if len(args) == 0 {
		m := menu{question: "Read about what?", names: guideNames}
		for _, name := range guideNames {
			text, err := guide(name)
			if err != nil {
				return err
			}
			about, _, _ := strings.Cut(text, "\n") // a guide's first line says what it's about
			m.notes = append(m.notes, about)
		}
		if !a.canChoose() {
			for i, name := range guideNames {
				a.print(pad(name, widest(guideNames)) + "  " + m.notes[i])
			}
			return a.printErr
		}
		name, err := a.choose(m)
		if err != nil {
			return err
		}
		args = []string{name}
	}
	text, err := guide(args[0])
	if err != nil {
		return fmt.Errorf("there's no guide called %q. There are:\n  %s", args[0], strings.Join(guideNames, "\n  "))
	}
	return printHelp(a.out, a.style, text)
}
