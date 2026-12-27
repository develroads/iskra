// hello greets, and says how wide the name is in a terminal: a whole program with a command line, in one table.
//
//	go run github.com/develroads/iskra/examples/hello@latest Ana
package main

import (
	"fmt"
	"os"

	"github.com/develroads/iskra"
	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
)

var name string

var root = iskra.Cmd{
	Name: "hello", Help: "greet somebody", Effect: iskra.Read, Run: hello,
	Args: []iskra.Arg{{Name: "name", Str: &name, Optional: true, Help: "who is greeted"}},
}

func main() {
	var line iskra.Ctx
	os.Exit(iskra.Main(&root, os.Args[1:], &line))
}

func hello(c *iskra.Ctx) int {
	if name == "" {
		name = "火花" // iskra, a spark
	}
	fmt.Fprintf(c.Out, "hello, %s: %d cells wide\n", term.AppendSafeString(nil, name, 0), draw.SafeWidth(name))
	return 0
}
