package main

import (
	"os"

	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

func prompts(t *term.Term) {
	in := ui.NewInline(t)
	defer in.Close()
	env := ui.Select{Question: "Where to?", Options: []ui.Option{
		{Name: "development"}, {Name: "staging"}, {Name: "preview"}, {Name: "production"}, {Name: "backup"}}}
	name := ui.Text{Question: "Release name"}
	if in.Ask(&env) != nil || in.Ask(&name) != nil {
		os.Exit(1)
	}
}
