package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type cell struct{ text, style string }

const (
	down  = "\x1b[B"
	enter = "\r"
)

// screens runs each scene in every contender to the same points and compares what is then on the screen with iskra's.
func screens(all []contender) error {
	dir, err := os.MkdirTemp("", "compare")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	many := make([]string, 45)
	for i := range many {
		many[i] = down
	}
	bad := false
	for _, sc := range []struct {
		name string
		args []string
		keys []string
		wait time.Duration
		time bool // it shows times, which differ from run to run: a digit is as good as another
	}{
		{"table, first frame", []string{"table", "1000"}, nil, 0, false},
		{"table, 45 rows down, a cell changed", []string{"table", "1000"}, append(many, "x"), 0, false},
		{"table of 100,000, 45 rows down", []string{"table", "100000"}, many, 0, false},
		{"after 10,000 lines at once", []string{"table", "1000"}, []string{"b"}, time.Second, false},
		{"after 10,000 lines in 2 s", []string{"table", "1000"}, []string{"p"}, 3 * time.Second, false},
		{"bars, done", []string{"bars"}, nil, 5500 * time.Millisecond, true},
		{"select, two down", []string{"prompts"}, []string{down, down}, 0, false},
		{"text, typed", []string{"prompts"}, []string{down, enter, "v", "1"}, 0, false},
		{"both answered", []string{"prompts"}, []string{down, enter, "v", "1", enter}, 0, false},
	} {
		var want []cell
		for _, c := range all {
			s, err := start(c.bin, sc.args...)
			if err != nil {
				return err
			}
			s.quiet(0, 200*time.Millisecond, time.Second)
			for _, k := range sc.keys {
				n, _, _ := s.state()
				s.send(k)
				s.quiet(n, 20*time.Millisecond, 300*time.Millisecond)
			}
			time.Sleep(sc.wait)
			s.quiet(0, 500*time.Millisecond, 30*time.Second)
			b := s.record()
			s.end("\x03")
			got, err := shown(filepath.Join(dir, "record"), b)
			if err != nil {
				return err
			}
			if want == nil {
				want = got
				continue
			}
			text, style := 0, 0
			where := ""
			for i := range want {
				if a, b := want[i], got[i]; a.text != b.text && !(sc.time && digit(a.text) && digit(b.text)) {
					text++
					where += fmt.Sprintf(" %d,%d %q for %q;", i/cols+1, i%cols+1, b.text, a.text)
				} else if a.style != b.style {
					style++
					if os.Getenv("STYLES") != "" {
						fmt.Printf("  %d,%d %q: %s, not %s\n", i/cols+1, i%cols+1, a.text, b.style, a.style)
					}
				}
			}
			fmt.Printf("%-38s %-11s %d of %d cells differ in text, %d in style only%s\n", sc.name, c.name, text, cols*rows, style, where[:min(len(where), 200)])
			bad = bad || text > 0
		}
	}
	if bad {
		return fmt.Errorf("the screens are not the same")
	}
	return nil
}

func digit(s string) bool { return s >= "0" && s <= "9" }

// shown is what tmux has on its screen once it was given b.
func shown(file string, b []byte) ([]cell, error) {
	if err := os.WriteFile(file, b, 0o600); err != nil {
		return nil, err
	}
	sock := "iskra-compare-" + strconv.Itoa(os.Getpid())
	tmux := func(args ...string) ([]byte, error) {
		return exec.Command("tmux", append([]string{"-L", sock, "-f", "/dev/null"}, args...)...).Output()
	}
	if _, err := tmux("new-session", "-d", "-x", strconv.Itoa(cols), "-y", strconv.Itoa(rows+1), "sleep 0.3; stty raw -echo; cat '"+file+"'; sleep 20"); err != nil {
		return nil, fmt.Errorf("tmux: %w", err)
	}
	defer tmux("kill-server")
	tmux("set", "-g", "status", "off")
	tmux("resize-window", "-x", strconv.Itoa(cols), "-y", strconv.Itoa(rows))
	time.Sleep(800 * time.Millisecond)
	out, err := tmux("capture-pane", "-p", "-e", "-N")
	return cells(string(out)), err
}

// cells takes a capture apart. A space's foreground is not seen, so it is no part of its style.
func cells(s string) []cell {
	all := make([]cell, cols*rows)
	for i := range all {
		all[i].text = " "
	}
	fg, bg, attr := "", "", [10]bool{}
	x, y := 0, 0
	for len(s) > 0 && y < rows {
		if strings.HasPrefix(s, "\x1b[") {
			end := strings.IndexByte(s, 'm')
			p := strings.Split(s[2:end], ";")
			for i := 0; i < len(p); i++ {
				n, _ := strconv.Atoi(p[i])
				switch {
				case n == 0:
					fg, bg, attr = "", "", [10]bool{}
				case n < 10:
					attr[n] = true
				case n == 39:
					fg = ""
				case n == 49:
					bg = ""
				case n == 38 || n == 48:
					k := i + 3
					if p[i+1] == "2" {
						k = i + 5
					}
					c := strings.Join(p[i:k], ";")
					if v, _ := strconv.Atoi(p[i+2]); p[i+1] == "5" && v < 8 { // one of the first eight colours, said the long way
						c = strconv.Itoa(n - 8 + v)
					}
					if n == 38 {
						fg = c
					} else {
						bg = c
					}
					i = k - 1
				case n >= 40 && n < 48 || n >= 100:
					bg = p[i]
				default:
					fg = p[i]
				}
			}
			s = s[end+1:]
			continue
		}
		if s[0] == '\n' {
			x, y, s = 0, y+1, s[1:]
			continue
		}
		if s[0] == '\t' { // a cursor moved by a tab: tmux keeps it so
			for {
				if x < cols {
					all[y*cols+x].style = "/" + bg
				}
				if x++; x%8 == 0 {
					break
				}
			}
			s = s[1:]
			continue
		}
		var r rune
		for _, r = range s {
			break
		}
		if x < cols {
			c := cell{text: string(r), style: fmt.Sprint(fg, "/", bg, attr)}
			if r == ' ' || r == 0xa0 {
				c = cell{text: " ", style: "/" + bg}
			}
			all[y*cols+x] = c
		}
		x++
		s = s[len(string(r)):]
	}
	for i := range all {
		if all[i].style == "" {
			all[i].style = "/"
		}
	}
	return all
}
