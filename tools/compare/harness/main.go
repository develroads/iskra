// harness runs the scenes of every contender on pseudo-terminals of its own and says what they cost. tools/compare/run builds
// the contenders and calls it.
//
//	harness screens BIN   the screens, cell by cell, as tmux understands what was written
//	harness measure BIN   the numbers, as Markdown
//
// BIN is the directory with the programs iskra, bubbletea and ratatui; one that is not there is left out.
package main

import (
	"fmt"
	"os"
	"path/filepath"
)

type contender struct {
	name string
	bin  string
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: harness screens|measure BIN")
		os.Exit(2)
	}
	var all []contender
	for _, c := range []contender{{"iskra", "iskra"}, {"Bubble Tea", "bubbletea"}, {"ratatui", "ratatui"}} {
		c.bin = filepath.Join(os.Args[2], c.bin)
		if _, err := os.Stat(c.bin); err != nil {
			fmt.Fprintln(os.Stderr, "left out:", c.name)
			continue
		}
		all = append(all, c)
	}
	var err error
	switch os.Args[1] {
	case "screens":
		err = screens(all)
	case "measure":
		err = measure(all)
	default:
		err = fmt.Errorf("screens or measure, not %s", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "harness:", err)
		os.Exit(1)
	}
}
