package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// signal sends SIGTERM to p if start still says the same process has its number. On Linux FindProcess holds on to the process
// itself, so that nothing can come between; elsewhere the time between the two calls is left.
func signal(p *Proc, start func(pid int) (time.Time, bool)) error {
	if p.PID <= 1 || p.PID == os.Getpid() {
		return os.ErrPermission
	}
	h, err := os.FindProcess(p.PID)
	if err != nil {
		return ErrGone
	}
	defer h.Release()
	if t, ok := start(p.PID); !ok || !t.Equal(p.Start) {
		return ErrGone
	}
	return h.Signal(syscall.SIGTERM)
}

// psSource reads macOS's ps.
type psSource struct {
	path  string
	limit time.Duration
}

func (psSource) Now() time.Time { return time.Now() }

// ps runs it, and gives its number too: it lists itself.
func (s psSource) ps(args ...string) (out []byte, pid int, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), s.limit)
	defer cancel()
	c := exec.CommandContext(ctx, s.path, args...)
	c.Env = append(os.Environ(), "LC_ALL=C")
	if out, err = c.Output(); c.Process != nil {
		pid = c.Process.Pid
	}
	if ctx.Err() != nil {
		err = errors.New("ps gave no answer in " + s.limit.String())
	}
	return out, pid, err
}

func (s psSource) Read(dst []Proc) ([]Proc, error) {
	out, self, err := s.ps("-axo", "pid=,ppid=,state=,%cpu=,rss=,lstart=,user=,comm=")
	if err != nil {
		return dst, err
	}
	for line := range bytes.Lines(out) {
		if p, ok := parsePs(string(line)); ok && p.PID != self {
			dst = append(dst, p)
		}
	}
	return dst, nil
}

func (s psSource) Command(p *Proc) string {
	out, _, _ := s.ps("-ww", "-o", "args=", "-p", strconv.Itoa(p.PID))
	return strings.TrimSpace(string(out))
}

func (s psSource) Stop(p *Proc) error {
	return signal(p, func(pid int) (time.Time, bool) {
		out, _, err := s.ps("-o", "lstart=", "-p", strconv.Itoa(pid))
		if err != nil {
			return time.Time{}, false
		}
		t, err := time.ParseInLocation(time.ANSIC, strings.TrimSpace(string(out)), time.Local)
		return t, err == nil
	})
}

// parsePs reads a line of ps: the numbers, the start in five words, the user, and the rest is the program's path.
func parsePs(s string) (p Proc, ok bool) {
	var f [11]string
	for i := range f {
		s = strings.TrimLeft(s, " \t")
		n := strings.IndexAny(s, " \t")
		if n <= 0 {
			return p, false
		}
		f[i], s = s[:n], s[n:]
	}
	var err [5]error
	p.PID, err[0] = strconv.Atoi(f[0])
	p.PPID, err[1] = strconv.Atoi(f[1])
	cpu, e2 := strconv.ParseFloat(f[3], 64)
	rss, e3 := strconv.ParseInt(f[4], 10, 64)
	err[2], err[3] = e2, e3
	p.Start, err[4] = time.ParseInLocation("Mon Jan 2 15:04:05 2006", strings.Join(f[5:10], " "), time.Local)
	for _, e := range err {
		if e != nil {
			return p, false
		}
	}
	if p.PID < 0 || !(cpu >= 0 && cpu < 1e6) || rss < 0 || rss > 1<<50 {
		return p, false
	}
	p.CPU, p.Mem, p.User, p.State = int64(cpu*10+0.5), rss<<10, f[10], stateWord(f[2][0])
	path := strings.TrimSpace(s)
	if path == "" {
		return p, false
	}
	p.Name = path[strings.LastIndexByte(path, '/')+1:]
	if p.Name == "" {
		p.Name = path
	}
	return p, true
}

// stateWord is a kernel's letter for a state, Linux's or macOS's.
func stateWord(c byte) string {
	switch c {
	case 'R':
		return "running"
	case 'S':
		return "sleeping"
	case 'I':
		return "idle"
	case 'D', 'U':
		return "waiting"
	case 'T', 't':
		return "stopped"
	case 'Z':
		return "zombie"
	}
	return "unknown"
}

// procSource reads Linux's /proc, at root.
type procSource struct {
	root  string
	boot  time.Time
	users map[string]string
	was   map[int]ticks // as read before
	at    time.Time
	page  int64
}

type ticks struct{ start, used int64 }

const hz = 100 // the kernel's USER_HZ, on every architecture Go knows

func newProcSource(root string) (*procSource, error) {
	s := &procSource{root: root, users: map[string]string{}, page: int64(os.Getpagesize())}
	b, err := os.ReadFile(filepath.Join(root, "stat"))
	if err != nil {
		return nil, err
	}
	for line := range strings.Lines(string(b)) {
		if t, ok := strings.CutPrefix(line, "btime "); ok {
			n, _ := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
			s.boot = time.Unix(n, 0)
		}
	}
	if b, err := os.ReadFile("/etc/passwd"); err == nil {
		for line := range strings.Lines(string(b)) {
			if f := strings.SplitN(line, ":", 4); len(f) == 4 {
				s.users[f[2]] = f[0]
			}
		}
	}
	return s, nil
}

func (s *procSource) Now() time.Time { return time.Now() }

func (s *procSource) Read(dst []Proc) ([]Proc, error) {
	d, err := os.Open(s.root)
	if err != nil {
		return dst, err
	}
	names, err := d.Readdirnames(-1)
	d.Close()
	if err != nil {
		return dst, err
	}
	now := time.Now()
	was := make(map[int]ticks, len(names))
	for _, n := range names {
		pid, err := strconv.Atoi(n)
		if err != nil {
			continue
		}
		p, t, ok := s.one(n)
		if !ok || p.PID != pid { // it ended meanwhile
			continue
		}
		was[pid] = t
		used, over := t.used, now.Sub(p.Start) // the first time: over all its life
		if w, ok := s.was[pid]; ok && w.start == t.start {
			used, over = t.used-w.used, now.Sub(s.at)
		}
		if over > 0 {
			p.CPU = max(used, 0) * 1000 * int64(time.Second) / hz / int64(over)
		}
		dst = append(dst, p)
	}
	s.was, s.at = was, now
	return dst, nil
}

func (s *procSource) one(pid string) (p Proc, t ticks, ok bool) {
	b, err := os.ReadFile(filepath.Join(s.root, pid, "stat"))
	if err != nil {
		return p, t, false
	}
	p, t, ok = parseStat(string(b))
	p.Mem *= s.page
	p.Start = s.boot.Add(time.Duration(t.start) * (time.Second / hz))
	if b, err := os.ReadFile(filepath.Join(s.root, pid, "status")); err == nil {
		if _, u, ok := strings.Cut(string(b), "\nUid:"); ok {
			if f := strings.Fields(u); len(f) > 0 {
				if p.User = s.users[f[0]]; p.User == "" {
					p.User = f[0]
				}
			}
		}
	}
	return p, t, ok
}

// parseStat reads /proc/N/stat: the name is between the first ( and the last ), and may hold either. Mem is in pages.
func parseStat(s string) (p Proc, t ticks, ok bool) {
	a, b := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
	if a < 1 || b < a {
		return p, t, false
	}
	f := strings.Fields(s[b+1:])
	if len(f) < 22 {
		return p, t, false
	}
	var err [6]error
	var user, sys int64
	p.PID, err[0] = strconv.Atoi(strings.TrimSpace(s[:a]))
	p.PPID, err[1] = strconv.Atoi(f[1])
	user, err[2] = strconv.ParseInt(f[11], 10, 64)
	sys, err[3] = strconv.ParseInt(f[12], 10, 64)
	t.start, err[4] = strconv.ParseInt(f[19], 10, 64)
	p.Mem, err[5] = strconv.ParseInt(f[21], 10, 64)
	for _, e := range err {
		if e != nil {
			return p, t, false
		}
	}
	const most = 1 << 42 // no real number is near: nothing below overflows
	if p.PID <= 0 || user|sys|t.start|p.Mem < 0 || max(user, sys, t.start, p.Mem) > most {
		return p, t, false
	}
	p.Name, p.State, t.used = s[a+1:b], stateWord(f[0][0]), user+sys
	return p, t, true
}

func (s *procSource) Command(p *Proc) string {
	b, _ := os.ReadFile(filepath.Join(s.root, strconv.Itoa(p.PID), "cmdline"))
	if b = bytes.TrimRight(b, "\x00"); len(b) == 0 {
		return "[" + p.Name + "]" // the kernel's own
	}
	return string(bytes.ReplaceAll(b, []byte{0}, []byte{' '}))
}

func (s *procSource) Stop(p *Proc) error {
	return signal(p, func(pid int) (time.Time, bool) {
		q, _, ok := s.one(strconv.Itoa(pid))
		return q.Start, ok
	})
}
