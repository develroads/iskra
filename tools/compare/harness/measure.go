package main

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	rounds  = 5
	presses = 60
	starts  = 4 // more of them a round, for the time to the first frame
)

// result is what one contender did in one scene: a value a round for each measure, and every key's time.
type result struct {
	scene, name string
	m           map[string][]float64
	keys        []float64
}

type results struct {
	mu   sync.Mutex
	all  []*result
	load []float64
}

func (r *results) of(scene, name string) *result {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, x := range r.all {
		if x.scene == scene && x.name == name {
			return x
		}
	}
	x := &result{scene: scene, name: name, m: map[string][]float64{}}
	r.all = append(r.all, x)
	return x
}

func (r *results) add(scene, name string, v map[string]float64) *result {
	x := r.of(scene, name)
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, n := range v {
		x.m[k] = append(x.m[k], n)
	}
	return x
}

func (r *results) loadNow() {
	var v float64
	out, _ := exec.Command("sysctl", "-n", "vm.loadavg").Output()
	fmt.Sscanf(string(out), "{ %f", &v)
	r.load = append(r.load, v)
}

// snap is everything counted so far.
type snap struct {
	u      usage
	allocs float64
	size   float64
	bytes  int
	at     time.Time
}

func (s *session) snap() (snap, error) {
	var p snap
	var err error
	p.bytes, _, _ = s.state()
	if p.u, err = usageOf(s.cmd.Process.Pid); err != nil {
		return p, err
	}
	p.allocs, p.size = s.meter()
	p.at = time.Now()
	return p, nil
}

// begin is a snap to count from. What the reading of the meter costs is not the scene's: Go stops and starts every thread for it,
// which wakes the process up to 60 times.
func (s *session) begin() (snap, error) {
	p, err := s.snap()
	if err != nil {
		return p, err
	}
	time.Sleep(100 * time.Millisecond)
	p.u, err = usageOf(s.cmd.Process.Pid)
	return p, err
}

// diff is what was spent between two snaps, over n frames, without what a snap itself allocates.
func diff(a, b snap, own snap, n float64) map[string]float64 {
	u := b.u.sub(a.u)
	return map[string]float64{"cpu": (u.User + u.Sys) / n, "user": u.User / n, "sys": u.Sys / n, "instr": u.Instructions / n, "wakeups": u.Wakeups / n,
		"allocs": max(b.allocs-a.allocs-own.allocs, 0) / n, "size": max(b.size-a.size-own.size, 0) / n, "bytes": float64(b.bytes-a.bytes) / n, "peak": u.Peak}
}

// own is what a snap costs by itself: two with nothing between.
func (s *session) own() (snap, error) {
	s.meter()
	a, err := s.snap()
	if err != nil {
		return a, err
	}
	b, err := s.snap()
	return snap{allocs: b.allocs - a.allocs, size: b.size - a.size}, err
}

func measure(all []contender) error {
	r := &results{}
	r.loadNow()
	for _, c := range all { // the first start of a new program is the system's check of it
		s, err := start(c.bin, "table", "1000")
		if err != nil {
			return err
		}
		s.quiet(0, 100*time.Millisecond, 5*time.Second)
		s.end("q")
	}
	for round := range rounds {
		for i := range all {
			c := all[(i+round)%len(all)]
			for range starts {
				s, err := start(c.bin, "table", "1000")
				if err != nil {
					return err
				}
				s.quiet(0, 40*time.Millisecond, 3*time.Second)
				r.add("start", c.name, s.startup())
				if err := s.end("q"); err != nil {
					return err
				}
			}
			for _, n := range []string{"1000", "100000"} {
				if err := r.table(c, c.name, "table", n); err != nil {
					return err
				}
			}
			if err := r.stream(c, c.name, "burst", "b"); err != nil {
				return err
			}
			if err := r.stream(c, c.name, "paced", "p"); err != nil {
				return err
			}
			if err := r.prompts(c); err != nil {
				return err
			}
			var err error
			switch c.name { // the ways that are not the first one shown, or not the best
			case "Bubble Tea":
				if err = r.stream(c, "Bubble Tea, lines in batches", "burst", "B"); err == nil {
					err = r.stream(c, "Bubble Tea, lines in batches", "paced", "P")
				}
			case "ratatui":
				err = r.table(c, "ratatui, every row a frame", "table-all", "100000")
			}
			if err != nil {
				return err
			}
		}
		r.loadNow()
		fmt.Fprintf(os.Stderr, "round %d of %d, load %.0f\n", round+1, rounds, r.load[len(r.load)-1])
	}
	// these mostly sleep: every contender and round at once, so that all have the same machine
	if err := r.together(all, "bars", 0); err != nil {
		return err
	}
	if err := r.together(all, "idle", 30*time.Second); err != nil {
		return err
	}
	r.loadNow()
	r.report(all)
	return nil
}

func (s *session) startup() map[string]float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return map[string]float64{"first": ms(s.first.Sub(s.begun))}
}

func ms(d time.Duration) float64 { return float64(d) / 1e6 }

// keys presses k n times, each once the frames of the one before are out, and off the beat of any frame clock. Its times are those to the
// first frame, in which iskra has done all that the key does; the light that follows, 30 or 60 frames a second, is in the bytes and
// the CPU time.
func (s *session) keys(k string, n int) ([]float64, error) {
	var took []float64
	for range n {
		time.Sleep(time.Duration(rand.IntN(17000)) * time.Microsecond)
		before, _, _ := s.state()
		t := s.send(k)
		_, ok := s.quiet(before, 50*time.Millisecond, time.Second)
		if !ok {
			return nil, fmt.Errorf("%v: no frame for %q", s.cmd.Args, k)
		}
		took = append(took, ms(s.answered().Sub(t)))
	}
	return took, nil
}

func (r *results) table(c contender, name, scene, n string) error {
	s, err := start(c.bin, scene, n)
	if err != nil {
		return err
	}
	defer s.end("q")
	s.quiet(0, 200*time.Millisecond, 5*time.Second)
	own, err := s.own()
	if err != nil {
		return err
	}
	for _, k := range []struct{ scene, key string }{{"move " + n, down}, {"cell " + n, "x"}} {
		a, err := s.begin()
		if err != nil {
			return err
		}
		took, err := s.keys(k.key, presses)
		if err != nil {
			return err
		}
		b, err := s.snap()
		if err != nil {
			return err
		}
		x := r.add(k.scene, name, diff(a, b, own, presses))
		x.keys = append(x.keys, took...)
	}
	return nil
}

func (r *results) stream(c contender, name, scene, key string) error {
	s, err := start(c.bin, "table", "1000")
	if err != nil {
		return err
	}
	defer s.end("q")
	s.quiet(0, 200*time.Millisecond, 5*time.Second)
	own, err := s.own()
	if err != nil {
		return err
	}
	a, err := s.begin()
	if err != nil {
		return err
	}
	t := s.send(key)
	last, ok := s.quiet(a.bytes, 400*time.Millisecond, 60*time.Second)
	if !ok {
		return fmt.Errorf("%s: the stream did not end", name)
	}
	b, err := s.snap()
	if err != nil {
		return err
	}
	v := diff(a, b, own, 1)
	v["wall"] = ms(last.Sub(t))
	v["frames"] = frames(s.record()[a.bytes:])
	r.add(scene, name, v)
	return nil
}

// frames counts them by what each begins with: a synchronized update, or ratatui's hidden cursor.
func frames(b []byte) float64 {
	return float64(max(bytes.Count(b, []byte("\x1b[?2026h")), bytes.Count(b, []byte("\x1b[?25l"))))
}

func (r *results) prompts(c contender) error {
	s, err := start(c.bin, "prompts")
	if err != nil {
		return err
	}
	defer s.end("")
	s.quiet(0, 200*time.Millisecond, 5*time.Second)
	own, err := s.own()
	if err != nil {
		return err
	}
	a, err := s.begin()
	if err != nil {
		return err
	}
	var took []float64
	n := 0
	for _, k := range []string{down, down, down, enter, "r", "e", "l", "e", "a", "s", "e", "-", "1"} {
		t, err := s.keys(k, 1)
		if err != nil {
			return err
		}
		took = append(took, t...)
		n++
	}
	b, err := s.snap()
	if err != nil {
		return err
	}
	x := r.add("prompts", c.name, diff(a, b, own, float64(n)))
	x.keys = append(x.keys, took...)
	s.send(enter)
	return nil
}

// together runs a scene of every contender, every round, at once.
func (r *results) together(all []contender, scene string, d time.Duration) error {
	var wg sync.WaitGroup
	errs := make([]error, rounds*len(all))
	if scene == "bars" {
		d = 4500 * time.Millisecond // while it turns
	}
	for i := range errs {
		c := all[i%len(all)]
		wg.Go(func() {
			errs[i] = func() error {
				args := []string{"bars"}
				if scene == "idle" {
					args = []string{"table", "1000"}
				}
				s, err := start(c.bin, args...)
				if err != nil {
					return err
				}
				var own, a snap
				if scene == "idle" {
					defer s.end("q")
					time.Sleep(3 * time.Second) // what a start leaves to do is done
				} else {
					defer s.end("")
					s.quiet(0, 0, time.Second)
				}
				if own, err = s.own(); err != nil {
					return err
				}
				if a, err = s.begin(); err != nil {
					return err
				}
				time.Sleep(d)
				b, err := s.snap()
				if err != nil {
					return err
				}
				v := diff(a, b, own, 1)
				v["frames"] = frames(s.record()[a.bytes:b.bytes])
				r.add(scene, c.name, v)
				return nil
			}()
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// quantile of v, sorted here.
func quantile(v []float64, q float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := slices.Sorted(slices.Values(v))
	return s[min(int(q*float64(len(s))), len(s)-1)]
}

func num(v float64) string {
	switch {
	case v == 0:
		return "0"
	case v < 0.995:
		return fmt.Sprintf("%.2f", v)
	case v < 99.5:
		return fmt.Sprintf("%.1f", v)
	}
	s := fmt.Sprintf("%.0f", v)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// spread is the median, and the least and the most where they are not the same.
func spread(v []float64) string {
	mid, lo, hi := num(quantile(v, 0.5)), num(quantile(v, 0)), num(quantile(v, 1))
	if lo == hi {
		return mid
	}
	return mid + " (" + lo + "–" + hi + ")"
}

func (r *results) report(all []contender) {
	fmt.Printf("%s, %d rounds, load average %s (1 minute, median and range).\n", time.Now().Format("2006-01-02 15:04"), rounds, spread(r.load))
	type column struct{ head, key string }
	std := []column{{"CPU ms", "cpu"}, {"user", "user"}, {"system", "sys"}, {"M instructions", "instr"}, {"allocations", "allocs"}, {"bytes allocated", "size"}, {"bytes written", "bytes"}}
	for _, t := range []struct {
		scene, title string
		cols         []column
	}{
		{"move 1000", "The selection moves, 1,000 rows: a key and its frame", std},
		{"move 100000", "The selection moves, 100,000 rows: a key and its frame", std},
		{"cell 1000", "One cell changes, 1,000 rows: a key and its frame", std},
		{"cell 100000", "One cell changes, 100,000 rows: a key and its frame", std},
		{"idle", "Idle for 30 s: all of it", append(slices.Clone(std), column{"wake-ups", "wakeups"})},
		{"burst", "10,000 log lines, as fast as they are taken: all of it", append([]column{{"to the last frame, ms", "wall"}, {"frames", "frames"}}, std...)},
		{"paced", "10,000 log lines in 2 s, one at a time: all of it", append([]column{{"frames", "frames"}}, std...)},
		{"bars", "A spinner and two bars in place, 4.5 s: all of it", append([]column{{"frames", "frames"}}, std...)},
		{"prompts", "A select, then a text, in place: a key and its frame", std},
	} {
		fmt.Printf("\n### %s\n\n|  |", t.title)
		for _, c := range t.cols {
			fmt.Printf(" %s |", c.head)
		}
		fmt.Print("\n|---|" + strings.Repeat("---:|", len(t.cols)) + "\n")
		r.each(t.scene, func(x *result) {
			fmt.Printf("| %s |", x.name)
			for _, c := range t.cols {
				fmt.Printf(" %s |", spread(x.m[c.key]))
			}
			fmt.Println()
		})
	}
	fmt.Print("\n### From key to the first written frame, ms\n\n|  |  | median | p99 | the most | keys |\n|---|---|---:|---:|---:|---:|\n")
	for _, scene := range []string{"move 1000", "move 100000", "cell 1000", "cell 100000", "prompts"} {
		r.each(scene, func(x *result) {
			fmt.Printf("| %s | %s | %s | %s | %s | %d |\n", scene, x.name, num(quantile(x.keys, 0.5)), num(quantile(x.keys, 0.99)), num(quantile(x.keys, 1)), len(x.keys))
		})
	}
	fmt.Print("\n### Start and memory\n\n|  | start to first frame, ms | peak memory, MiB: 1,000 rows | 100,000 rows | after 10,000 lines |\n|---|---:|---:|---:|---:|\n")
	for _, c := range all {
		fmt.Printf("| %s | %s | %s | %s | %s |\n", c.name, spread(r.of("start", c.name).m["first"]), spread(r.of("cell 1000", c.name).m["peak"]),
			spread(r.of("cell 100000", c.name).m["peak"]), spread(r.of("burst", c.name).m["peak"]))
	}
}

func (r *results) each(scene string, f func(*result)) {
	var of []*result
	for _, x := range r.all {
		if x.scene == scene {
			of = append(of, x)
		}
	}
	slices.SortStableFunc(of, func(a, b *result) int { return strings.Compare(order(a.name), order(b.name)) })
	for _, x := range of {
		f(x)
	}
}

func order(name string) string {
	if name == "iskra" {
		return ""
	}
	return strings.ToLower(name)
}
