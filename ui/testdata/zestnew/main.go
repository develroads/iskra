// zestnew is the trial of iskra's questions: how `zest new` could ask for a new app and show the work after it. It is a
// simulation: it writes no file, opens no connection and keeps nothing it is told. The work is a clock.
//
//	go run ./ui/testdata/zestnew [--name N] [--db D] [--region R] [--with A,B] [--yes] [--plain] [--no-input] [--secs 4]
//
// What a flag answers is not asked. The database's password is taken from ZESTNEW_PASSWORD, never from a flag.
// NO_COLOR=1, LC_ALL=C (ASCII), --plain (line by line) and a pipe show the other ways it looks. It ends with 1 where it
// was given up, 2 where nobody could answer, 130 after Ctrl-C.
package main

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

var (
	databases = []ui.Option{{Name: "Postgres", Note: "asks for a password"}, {Name: "SQLite", Note: "one file"}, {Name: "None"}}
	regions   = []ui.Option{
		{Name: "Frankfurt", Note: "fra, 12 ms"}, {Name: "Paris", Note: "cdg, 19 ms"}, {Name: "London", Note: "lhr, 24 ms"},
		{Name: "Stockholm", Note: "arn, 31 ms"}, {Name: "Madrid", Note: "mad, 38 ms"}, {Name: "Virginia", Note: "iad, 96 ms"},
		{Name: "Toronto", Note: "no room until March", Off: true}, {Name: "Oregon", Note: "pdx, 151 ms"},
		{Name: "São Paulo", Note: "gru, 203 ms"}, {Name: "Mumbai", Note: "bom, 118 ms"}, {Name: "Singapore", Note: "sin, 164 ms"},
		{Name: "Tokyo", Note: "nrt, 228 ms"}, {Name: "Sydney", Note: "syd, 262 ms"}, {Name: "Cape Town", Note: "cpt, 157 ms"},
	}
	features = []ui.Option{{Name: "Tests", Note: "on every push", On: true}, {Name: "Linter", On: true}, {Name: "Docker image", Note: "42 MB"},
		{Name: "Preview deploys"}}
)

// given is what the flags say, read by hand: the flag package is 256 KB of a program (docs/numbers/flow.md).
var given struct {
	name, db, region, with string
	yes, plain, noInput    bool
}

func main() { os.Exit(run()) }

func run() int {
	secs := 4
	for i := 1; i < len(os.Args); i++ {
		var to *string
		switch os.Args[i] {
		case "--name":
			to = &given.name
		case "--db":
			to = &given.db
		case "--region":
			to = &given.region
		case "--with":
			to = &given.with
		case "--secs":
			to = new(string)
		case "--yes":
			given.yes = true
			continue
		case "--plain":
			given.plain = true
			continue
		case "--no-input":
			given.noInput = true
			continue
		}
		if to == nil || i+1 == len(os.Args) {
			os.Stderr.WriteString("zestnew: not an option, or one without its value: " + os.Args[i] + "\n")
			return 2
		}
		i++
		if *to = os.Args[i]; os.Args[i-1] == "--secs" {
			n, err := strconv.Atoi(*to)
			if err != nil || n < 0 || n > 60 {
				os.Stderr.WriteString("zestnew: --secs: a number up to 60\n")
				return 2
			}
			secs = n
		}
	}
	name, db, region, with, yes := &given.name, &given.db, &given.region, &given.with, &given.yes
	mode := term.Detect(term.App{}, given.plain, os.Stdin, os.Stdout)
	mode.NoInput = given.noInput
	t := term.Open(os.Stdin, os.Stdout, mode)
	defer t.Restore()

	askName := &ui.Text{Question: "Project name", Flag: "--name", Hint: "lowercase, dashes", Check: checkName, Suggest: suggest}
	askDB := &ui.Select{Question: "Database", Flag: "--db", Options: databases}
	askRegion := &ui.Select{Question: "Which region?", Flag: "--region", Options: regions}
	askWith := &ui.MultiSelect{Question: "What to add?", Flag: "--with", Options: features}
	askPassword := &ui.Text{Question: "Database password", Flag: "ZESTNEW_PASSWORD in the environment", Secret: true, Check: checkPassword}
	askYes := &ui.Confirm{Question: "Create it?", Flag: "--yes", Default: true}
	dbName := func() string {
		if *db != "" {
			return *db
		}
		return databases[max(askDB.Chosen(), 0)].Name
	}
	missing := func(s *string) func() bool { return func() bool { return *s == "" } }
	flow := &ui.Flow{Title: "zest new", Steps: []ui.Step{
		{Ask: askName, If: missing(name)},
		{Ask: askDB, If: missing(db)},
		{Ask: askPassword, If: func() bool { return dbName() == "Postgres" && os.Getenv("ZESTNEW_PASSWORD") == "" }},
		{Ask: askRegion, If: missing(region)},
		{Ask: askWith, If: missing(with)},
		{Ask: askYes, If: func() bool { return !*yes }},
	}}

	if why := badFlag(*name, *db, *region, *with); why != "" {
		os.Stderr.WriteString("zestnew: " + why + "\n")
		return 2
	}
	h := ui.NewInline(t)
	defer h.Close()
	err := h.Ask(flow)
	askPassword.Clear() // a program would have used it by now
	var no *term.NoInputError
	switch {
	case errors.As(err, &no):
		os.Stderr.WriteString("zestnew: " + err.Error() + "\n")
		return 2
	case err == ui.ErrInterrupted:
		return 130
	case err != nil:
		return 1
	}
	if flow.Answered(askYes) && !askYes.Yes() {
		h.Print([]byte("Nothing was created."))
		return 0
	}
	if *name == "" {
		*name = askName.Value()
	}
	return work(h, *name, dbName(), secs)
}

// badFlag is what is wrong with what the flags gave, if anything.
func badFlag(name, db, region, with string) string {
	if err := checkName(name); name != "" && err != nil {
		return "--name: " + err.Error()
	}
	has := func(o []ui.Option, n string) bool {
		return slices.ContainsFunc(o, func(o ui.Option) bool { return o.Name == n && !o.Off })
	}
	if db != "" && !has(databases, db) {
		return "--db: no " + db
	}
	if region != "" && !has(regions, region) {
		return "--region: no " + region
	}
	if with != "" && with != "none" {
		for f := range strings.SplitSeq(with, ",") {
			if !has(features, strings.TrimSpace(f)) {
				return "--with: no " + f
			}
		}
	}
	return ""
}

func checkName(s string) error {
	switch {
	case s == "":
		return errors.New("It needs a name.")
	case strings.Contains(s, " "):
		return errors.New("No spaces. Try " + strings.Join(strings.Fields(strings.ToLower(s)), "-"))
	case strings.Trim(s, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" || s != strings.ToLower(s):
		return errors.New("Lowercase letters, digits and dashes only.")
	}
	return nil
}

func suggest(s string) string {
	for _, n := range []string{"my-app", "my-api", "website"} {
		if strings.HasPrefix(n, s) {
			return n
		}
	}
	return ""
}

func checkPassword(s string) error {
	if len(s) < 4 {
		return errors.New("Four characters at least.")
	}
	return nil
}

// work pretends to make the app.
func work(h *ui.Inline, name, db string, secs int) int {
	w := &ui.Work{Board: ui.NewMulti()}
	say := func(s string) {
		if !h.Drawn() {
			h.Print([]byte(s))
		}
	}
	steps := []string{"Write the files", "Install packages"}
	if db != "None" {
		steps = append(steps, "Set up "+db)
	}
	err := h.While(w, func(ctx context.Context) error {
		for i, s := range steps {
			id := w.Board.Spin(s, 0, ui.Now())
			var bars []*ui.Progress
			if i == 1 {
				for _, p := range []struct {
					name string
					size int64
				}{{"runtime", 18 << 20}, {"tools", 42 << 20}} {
					bars = append(bars, w.Board.Bar(p.name, p.size, ui.Bytes, 1, ui.Now()))
				}
			}
			ticks := max(secs*1000/20/(len(steps)+1), 1)
			if i == 1 {
				ticks *= 2
			}
			for k := range ticks {
				select {
				case <-ctx.Done():
					for _, b := range bars {
						if b.Cur.Load() < b.Total.Load() {
							w.Board.Finish(b, ui.Failed, "", ui.Now())
						}
					}
					w.Board.End(id, ui.Failed, "stopped", ui.Now())
					w.End(ui.Failed, "Stopped: nothing was created")
					return ctx.Err()
				case <-time.After(20 * time.Millisecond):
				}
				for j, b := range bars {
					n := b.Total.Load() * int64((k+1)*(3-j)) / int64(ticks*2)
					if b.Cur.Load() < b.Total.Load() {
						if b.Cur.Store(min(n, b.Total.Load())); n >= b.Total.Load() {
							w.Board.Finish(b, ui.Done, "", ui.Now())
						}
					}
				}
			}
			w.Board.End(id, ui.Done, "", ui.Now())
			say(s + ": done")
		}
		w.End(ui.Done, "Created "+name+", in theory: this is a demo and wrote nothing", "cd "+name, "zest dev")
		say("Created " + name + ", in theory: this is a demo and wrote nothing")
		return nil
	})
	switch {
	case err == ui.ErrInterrupted:
		return 130
	case err != nil:
		return 1
	}
	return 0
}
