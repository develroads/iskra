package main

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

// newApp asks for a new app in place, and shows the work. It makes nothing.
func newApp(t *term.Term) int {
	name := &ui.Text{Question: "Project name", Check: func(s string) error {
		if s == "" {
			return errors.New("It needs a name.")
		}
		return nil
	}}
	template := &ui.Select{Question: "Template", Options: []ui.Option{
		{Name: "Web app", Note: "server and pages"}, {Name: "API", Note: "JSON over HTTP"},
		{Name: "Worker", Note: "jobs from a queue"}, {Name: "Static site", Note: "no server"}}}
	features := &ui.MultiSelect{Question: "Features", Options: []ui.Option{
		{Name: "Tests", Note: "on every push", On: true}, {Name: "Linter", Note: "with fixes", On: true},
		{Name: "Docker image", Note: "42 MB"}, {Name: "Preview deploys", Note: "one a branch"}}}
	sure := &ui.Confirm{Question: "Create it?", Default: true}

	h := ui.NewInline(t)
	defer h.Close()
	err := h.Ask(&ui.Flow{Title: "zest new", Steps: []ui.Step{{Ask: name}, {Ask: template}, {Ask: features}, {Ask: sure}}})
	if err != nil {
		return 1
	}
	if !sure.Yes() {
		h.Print([]byte("Nothing was created."))
		return 0
	}
	w := &ui.Work{Board: ui.NewMulti()}
	err = h.While(w, func(ctx context.Context) error {
		b := w.Board
		id := b.Spin("Write the files", 0, ui.Now())
		time.Sleep(600 * time.Millisecond)
		b.End(id, ui.Done, "", ui.Now())
		bar := b.Bar("Install packages", 40, ui.Count, 0, ui.Now())
		for range 40 {
			time.Sleep(100 * time.Millisecond)
			bar.Cur.Add(1)
		}
		b.Finish(bar, ui.Done, "", ui.Now())
		id = b.Spin("Set up Git", 0, ui.Now())
		time.Sleep(600 * time.Millisecond)
		b.End(id, ui.Done, "", ui.Now())
		w.End(ui.Done, "Created "+name.Value(), "cd "+name.Value(), "zest dev")
		return nil
	})
	if err != nil {
		return 1
	}
	return 0
}

func main() {
	t := term.Open(os.Stdin, os.Stdout, term.Detect(term.App{}, false, os.Stdin, os.Stdout))
	defer t.Restore()
	if len(os.Args) > 1 && os.Args[1] == "procs" {
		procs(t)
		return
	}
	code := newApp(t)
	t.Restore()
	os.Exit(code)
}
