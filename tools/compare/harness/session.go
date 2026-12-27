package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// session is a program on a pseudo-terminal of its own. The reader is the same for every contender: it takes what comes, notes
// when, and answers what a modern terminal is asked.
type session struct {
	cmd      *exec.Cmd
	pty      *os.File
	ask, say *os.File
	begun    time.Time

	mu    sync.Mutex
	n     int       // bytes so far
	reads int       // chunks
	first time.Time // when the first byte that is no question came
	last  time.Time // when the last byte came
	wrote time.Time // when the first byte after the last send came
	all   []byte
	done  chan struct{}
}

var opening sync.Mutex

func start(bin string, args ...string) (*session, error) {
	opening.Lock() // the system refuses some of several opened at once
	defer opening.Unlock()
	m, sl, err := openPty()
	for range 5 {
		if err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
		m, sl, err = openPty()
	}
	if err != nil {
		return nil, err
	}
	askR, askW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	sayR, sayW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	s := &session{pty: m, ask: askW, say: sayR, done: make(chan struct{}), all: make([]byte, 0, 1<<20)}
	s.cmd = exec.Command(bin, args...)
	s.cmd.Stdin, s.cmd.Stdout, s.cmd.Stderr = sl, sl, sl
	s.cmd.ExtraFiles = []*os.File{askR, sayW}
	s.cmd.Env = []string{"TERM=xterm-256color", "COLORTERM=truecolor", "LANG=en_US.UTF-8", "HOME=" + os.TempDir(), "PATH=/usr/bin:/bin", "COMPARE_METER=1"}
	s.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	s.begun = time.Now()
	if err := s.cmd.Start(); err != nil {
		return nil, err
	}
	sl.Close()
	askR.Close()
	sayW.Close()
	go s.read()
	return s, nil
}

// questions a program asks its terminal, and a modern one's answers.
var questions = []struct{ q, a string }{
	{"\x1b[c", "\x1b[?62;22c"}, {"\x1b[0c", "\x1b[?62;22c"}, {"\x1b[?2026$p", "\x1b[?2026;2$y"}, {"\x1b[?2027$p", "\x1b[?2027;2$y"},
	{"\x1b[?2048$p", "\x1b[?2048;0$y"}, {"\x1b[?u", "\x1b[?0u"}, {"\x1b]11;?", "\x1b]11;rgb:1717/1717/1c1c\x1b\\"},
	{"\x1b]10;?", "\x1b]10;rgb:e6e6/e6e6/e6e6\x1b\\"}, {"\x1b[6n", "\x1b[1;1R"}, {"\x1b[>q", "\x1bP>|compare 1\x1b\\"},
	{"\x1b[>0q", "\x1bP>|compare 1\x1b\\"}, {"\x1bP+q", "\x1bP0+r\x1b\\"},
}

func (s *session) read() {
	defer close(s.done)
	b := make([]byte, 64<<10)
	seen := 0 // up to where all was looked through
	for {
		n, err := s.pty.Read(b)
		now := time.Now()
		if n > 0 {
			s.mu.Lock()
			s.all = append(s.all, b[:n]...)
			s.n += n
			s.reads++
			if s.last = now; s.wrote.IsZero() {
				s.wrote = now
			}
			var reply []byte
			if len(s.all) < 64<<10 { // they ask as they start
				for i := seen; i < len(s.all); i++ {
					if s.all[i] != 0x1b {
						continue
					}
					for _, q := range questions {
						if bytes.HasPrefix(s.all[i:], []byte(q.q)) {
							reply = append(reply, q.a...)
							seen = i + 1
						}
					}
				}
			}
			if s.first.IsZero() && text(s.all) >= 3 {
				s.first = now
			}
			s.mu.Unlock()
			if len(reply) > 0 {
				s.pty.Write(reply)
			}
		}
		if err != nil {
			return
		}
	}
}

// text counts, up to 3, the letters and digits outside escape sequences: a first frame has some.
func text(b []byte) int {
	n := 0
	for i := 0; i < len(b) && n < 3; i++ {
		switch c := b[i]; {
		case c == 0x1b && i+1 < len(b) && b[i+1] == '[':
			for i += 2; i < len(b) && (b[i] < 0x40 || b[i] > 0x7e); i++ {
			}
		case c == 0x1b && i+1 < len(b) && (b[i+1] == ']' || b[i+1] == 'P'):
			for i += 2; i < len(b) && b[i] != 7 && !(b[i] == '\\' && b[i-1] == 0x1b); i++ {
			}
		case c == 0x1b:
			i++
		case c >= '0' && c <= '9' || c|0x20 >= 'a' && c|0x20 <= 'z':
			n++
		}
	}
	return n
}

func (s *session) state() (n, reads int, last time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.n, s.reads, s.last
}

// answered is when the first byte after the last send came.
func (s *session) answered() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.wrote
}

func (s *session) send(k string) time.Time {
	s.mu.Lock()
	s.wrote = time.Time{}
	s.mu.Unlock()
	t := time.Now()
	io.WriteString(s.pty, k)
	return t
}

// quiet waits until nothing came for d, after more than n bytes came; false: nothing did within limit.
func (s *session) quiet(n int, d, limit time.Duration) (time.Time, bool) {
	end := time.Now().Add(limit)
	for {
		got, _, last := s.state()
		if got > n && time.Since(last) >= d {
			return last, true
		}
		if time.Now().After(end) {
			return last, false
		}
		time.Sleep(time.Millisecond)
	}
}

// until waits for words on the wire after byte n.
func (s *session) until(n int, words string, limit time.Duration) bool {
	end := time.Now().Add(limit)
	for {
		s.mu.Lock()
		ok := bytes.Contains(s.all[n:], []byte(words))
		s.mu.Unlock()
		if ok || time.Now().After(end) {
			return ok
		}
		time.Sleep(time.Millisecond)
	}
}

// meter is the allocations and their bytes, as the program counts them.
func (s *session) meter() (n, size float64) {
	s.ask.Write([]byte{'?'})
	s.say.SetReadDeadline(time.Now().Add(2 * time.Second))
	fmt.Fscan(s.say, &n, &size)
	return
}

// record is what was written so far.
func (s *session) record() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return bytes.Clone(s.all)
}

// end quits the program by a key, or stops the one it started.
func (s *session) end(k string) error {
	if k != "" {
		s.send(k)
	}
	gone := make(chan error, 1)
	go func() { gone <- s.cmd.Wait() }()
	var err error
	select {
	case err = <-gone:
	case <-time.After(3 * time.Second):
		s.cmd.Process.Kill()
		<-gone
		err = fmt.Errorf("%s did not end", s.cmd.Path)
	}
	s.pty.Close()
	s.ask.Close()
	s.say.Close()
	return err
}
