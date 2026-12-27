// demo is a table of a deploy tool's shape, written as a product's is (rooms given in the literal): TestNoInit builds it and
// reads its init functions with go tool objdump.
package main

import (
	"os"

	"github.com/develroads/iskra"
)

var up = struct {
	Host   string
	Lanes  int64
	Images []string
	Plan   bool
	Stack  string
}{Images: []string{15: ""}} // the list's room: 16 (a slice literal is static data; Parse empties it)

var common struct {
	Dir  string
	JSON bool
}

func runUp(c *iskra.Ctx) int {
	c.Out.Write([]byte(up.Host + "\n"))
	return 0
}

var root = iskra.Cmd{
	Name: "demo", Help: "a deploy tool's table",
	Flags: []iskra.Flag{
		{Name: "dir", Str: &common.Dir, Value: "<dir>", Default: "~/.demo", Inherit: true, Help: "the keys' directory"},
		{Name: "json", Bool: &common.JSON, Inherit: true, Help: "one JSON value on stdout"},
	},
	Subs: []*iskra.Cmd{
		{Name: "up", Help: "deploy a stack to a pinned host", Effect: iskra.Write, Run: runUp,
			Flags: []iskra.Flag{
				{Name: "host", Str: &up.Host, Value: "<server>", Need: true, Help: "the pinned host"},
				{Name: "lanes", Int: &up.Lanes, Min: 0, Max: 3, Default: "0", Value: "<0-3>", Help: "transfer lanes"},
				{Name: "image", List: &up.Images, Value: "<svc>=<tar>", Help: "a service's image"},
				{Name: "plan", Bool: &up.Plan, Help: "show what would change, change nothing"},
			},
			Args:  []iskra.Arg{{Name: "stack", Str: &up.Stack, Optional: true, Help: "the Compose file"}},
			Exits: []iskra.Exit{{Code: 0, Means: "deployed"}, {Code: 1, Means: "failed"}, {Code: 2, Means: "usage"}},
		},
		{Name: "volume", Help: "volumes", Subs: []*iskra.Cmd{
			{Name: "ls", Help: "the volumes", Effect: iskra.Read, Run: runUp},
		}},
	},
}

var line iskra.Ctx

func main() {
	line.Out = os.Stdout
	os.Exit(iskra.Main(&root, os.Args[1:], &line))
}
