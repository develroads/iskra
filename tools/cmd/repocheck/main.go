// repocheck holds what no compiler reads and what goes wrong in silence: the workflows' rights and pins, roads.json, the changesets,
// and the Go version the library asks for. It asks no network and no roads, so it runs in every clone.
//
//	go run ./cmd/repocheck [folder]
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"
)

// writes are the rights to write that a job of ours has, by "file job right"; all else is read.
var writes = []string{
	"fuzz.yml scorecard id-token", // signs the result it publishes
}

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	faults := check(root)
	for _, f := range faults {
		fmt.Fprintln(os.Stderr, "repocheck:", f)
	}
	if len(faults) > 0 {
		os.Exit(1)
	}
	fmt.Println("repocheck: workflows, roads.json, changesets and go.mod as they have to be")
}

func check(root string) (faults []string) {
	for _, one := range []func(string) ([]string, error){workflows, roads, changesets, gomod} {
		f, err := one(root)
		if faults = append(faults, f...); err != nil {
			faults = append(faults, err.Error())
		}
	}
	return faults
}

var pinned = regexp.MustCompile(`^[^@\s]+@[0-9a-f]{40}$`)

func workflows(root string) (faults []string, err error) {
	files, _ := filepath.Glob(filepath.Join(root, ".github/workflows/*.y*ml"))
	if len(files) == 0 {
		return nil, errors.New("no workflow in .github/workflows")
	}
	for _, path := range files {
		file := filepath.Base(path)
		b, err := os.ReadFile(path)
		if err != nil {
			return faults, err
		}
		var w struct {
			On          yaml.Node
			Permissions yaml.Node
			Jobs        map[string]struct {
				Uses        string
				Permissions yaml.Node
				Steps       []struct{ Uses string }
			}
		}
		if err := yaml.Unmarshal(b, &w); err != nil {
			return faults, fmt.Errorf("%s: %w", file, err)
		}
		say := func(format string, a ...any) { faults = append(faults, file+": "+fmt.Sprintf(format, a...)) }
		// both run with this repository's own rights on what a stranger sent
		var on func(n *yaml.Node)
		on = func(n *yaml.Node) {
			if n.Value == "pull_request_target" || n.Value == "workflow_run" {
				say("runs on %s, with this repository's rights on a stranger's change", n.Value)
			}
			for _, c := range n.Content {
				on(c)
			}
		}
		on(&w.On)
		if w.Permissions.IsZero() {
			say("no permissions of its own: the token has the repository's default")
		}
		rights := func(job string, n *yaml.Node) {
			if n.IsZero() {
				return
			}
			if n.Kind != yaml.MappingNode {
				if n.Value != "read-all" {
					say("%spermissions: %s", job, n.Value)
				}
				return
			}
			for i := 0; i+1 < len(n.Content); i += 2 {
				right, v := n.Content[i].Value, n.Content[i+1].Value
				if v != "read" && v != "none" && !slices.Contains(writes, file+" "+job+right) {
					say("%s%s: %s, which repocheck does not know of", job, right, v)
				}
			}
		}
		rights("", &w.Permissions)
		for name, j := range w.Jobs {
			rights(name+" ", &j.Permissions)
			uses := []string{j.Uses}
			for _, s := range j.Steps {
				uses = append(uses, s.Uses)
			}
			for _, u := range uses {
				if u != "" && !strings.HasPrefix(u, "./") && !pinned.MatchString(u) {
					say("%s is not pinned by a whole commit", u)
				}
			}
		}
	}
	return faults, nil
}

// leastCampaign is what a release fuzzes a target for, at least.
const leastCampaign = 10 * time.Minute

func roads(root string) (faults []string, err error) {
	b, err := os.ReadFile(filepath.Join(root, "roads.json"))
	if err != nil {
		return nil, err
	}
	var c struct {
		Module string
		Gates  []struct {
			Name, Campaign string
			Command        []string
		}
		Land    []string
		Program struct{ Package, Prints string }
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("roads.json: %w", err)
	}
	m, err := os.ReadFile(filepath.Join(root, "moon.yml"))
	if err != nil {
		return nil, err
	}
	var moon struct{ Tasks map[string]any }
	if err := yaml.Unmarshal(m, &moon); err != nil {
		return nil, fmt.Errorf("moon.yml: %w", err)
	}
	say := func(format string, a ...any) { faults = append(faults, "roads.json: "+fmt.Sprintf(format, a...)) }
	var names []string
	fuzzed := false
	for _, g := range c.Gates {
		names = append(names, g.Name)
		if g.Campaign != "" {
			fuzzed = true
			if d, err := time.ParseDuration(g.Campaign); err != nil || d < leastCampaign {
				say("the gate %s fuzzes for %s, less than %s", g.Name, g.Campaign, leastCampaign)
			}
		} else if len(g.Command) == 0 {
			say("the gate %s runs nothing", g.Name)
		}
		if len(g.Command) > 2 && g.Command[0] == "moon" {
			if _, task, _ := strings.Cut(g.Command[2], ":"); moon.Tasks[task] == nil {
				say("the gate %s runs %s, which moon.yml does not have", g.Name, g.Command[2])
			}
		}
	}
	if !fuzzed {
		say("no gate is a campaign of fuzzing")
	}
	if len(c.Land) == 0 {
		say("a landing asks for no gate")
	}
	for _, l := range c.Land {
		if !slices.Contains(names, l) {
			say("a landing asks for %q, which is no gate", l)
		}
	}
	return faults, nil
}

var kinds = []string{"added", "changed", "deprecated", "removed", "fixed", "security", "none"}

func changesets(root string) (faults []string, err error) {
	files, _ := filepath.Glob(filepath.Join(root, ".changes/*"))
	for _, path := range files {
		file := filepath.Base(path)
		b, err := os.ReadFile(path)
		if err != nil {
			return faults, err
		}
		say := func(format string, a ...any) {
			faults = append(faults, ".changes/"+file+": "+fmt.Sprintf(format, a...))
		}
		text := strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n"))
		if file == "README.md" {
			continue
		}
		if file == "release.md" {
			if text == "" || strings.HasPrefix(text, "---") {
				say("the release's own words, without a head")
			}
			continue
		}
		if !strings.HasSuffix(file, ".md") {
			say("not a .md: it would be passed over")
			continue
		}
		head, words, ok := strings.Cut(strings.TrimPrefix(text, "---\n"), "\n---\n")
		if !strings.HasPrefix(text, "---\n") || !ok {
			say("it begins with ---, kind: KIND, ---")
			continue
		}
		var kind, breaking string
		for line := range strings.Lines(head) {
			switch k, v, _ := strings.Cut(strings.TrimSpace(line), ": "); k {
			case "kind":
				kind = v
			case "breaking":
				breaking = v
			default:
				say("%q is neither kind nor breaking", line)
			}
		}
		if !slices.Contains(kinds, kind) {
			say("kind %q is none of %s", kind, strings.Join(kinds, ", "))
		}
		if breaking != "" && breaking != "true" || breaking != "" && kind == "none" {
			say("breaking: %s with kind %s", breaking, kind)
		}
		if strings.TrimSpace(words) == "" {
			say("it says nothing")
		}
	}
	return faults, nil
}

// gomod: the library asks for a Go language, not for one of its patch releases, which would shut out who has another; and for nothing else.
func gomod(root string) (faults []string, err error) {
	b, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, err
	}
	const want = "module github.com/develroads/iskra\n\ngo 1.27\n"
	if got := strings.ReplaceAll(string(b), "\r\n", "\n"); got != want {
		return []string{fmt.Sprintf("go.mod is not %q: a newer Go or a requirement is asked of everybody who uses iskra", want)}, nil
	}
	return nil, nil
}
