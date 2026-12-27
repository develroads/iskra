// The scenes of the comparison (tools/compare) in iskra.
package main

import (
	"os"
	"strconv"

	"github.com/develroads/iskra/term"
)

func main() {
	meter()
	t := term.Open(os.Stdin, os.Stdout, term.Detect(term.App{}, false, os.Stdin, os.Stdout))
	defer t.Restore()
	t.Probe()
	scene, n := "", 0
	if len(os.Args) > 1 {
		scene = os.Args[1]
	}
	if len(os.Args) > 2 {
		n, _ = strconv.Atoi(os.Args[2])
	}
	switch scene {
	case "table":
		table(t, n)
	case "bars":
		bars(t)
	case "prompts":
		prompts(t)
	default:
		os.Stderr.WriteString("usage: table ROWS | bars | prompts\n")
	}
}
