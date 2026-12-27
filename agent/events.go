package agent

import (
	"io"
	"strconv"

	"github.com/develroads/iskra"
)

// StreamVersion is the event stream's version, its first line's "v": additive within it (a reader ignores the types
// and keys it does not know, Terraform's rule).
const StreamVersion = 1

// Stream writes a command's NDJSON events under the json rung: the version record first,
//
//	{"type":"version","v":1,"program":"app","command":"app up"}
//
// then one JSON object a line, each with its "type", each written whole with one Write (a reader never sees half a
// line). It allocates nothing: the line is built in the Stream's own buffer (a line past it is still whole, at an
// allocation's cost). A Stream is one goroutine's, used through a pointer (a copy copies its 4 KiB buffer).
//
//	s.Begin("progress").Str("step", "plan").Int("ms", 41).End()
type Stream struct {
	W   io.Writer
	b   []byte
	n   int // members of the open object
	buf [4 << 10]byte
	err error
}

// Version writes the version record: the stream's first line.
func (s *Stream) Version(program, command string) error {
	s.Begin("version").Int("v", StreamVersion).Str("program", program).Str("command", command)
	return s.End()
}

// Begin opens an event of type typ.
func (s *Stream) Begin(typ string) *Stream {
	s.b = append(s.buf[:0], `{"type":`...)
	s.b = iskra.AppendJSONString(s.b, typ)
	s.n = 1
	return s
}

func (s *Stream) key(k string) {
	s.b = append(s.b, ',')
	s.b = iskra.AppendJSONString(s.b, k)
	s.b = append(s.b, ':')
	s.n++
}

// Str adds a string member.
func (s *Stream) Str(k, v string) *Stream {
	s.key(k)
	s.b = iskra.AppendJSONString(s.b, v)
	return s
}

// Bytes adds a string member from bytes (no copy, no conversion).
func (s *Stream) Bytes(k string, v []byte) *Stream {
	s.key(k)
	s.b = appendQB(s.b, v)
	return s
}

// Int adds a number.
func (s *Stream) Int(k string, v int64) *Stream {
	s.key(k)
	s.b = strconv.AppendInt(s.b, v, 10)
	return s
}

// Bool adds a boolean.
func (s *Stream) Bool(k string, v bool) *Stream {
	s.key(k)
	s.b = strconv.AppendBool(s.b, v)
	return s
}

// Raw adds a member whose value is JSON the caller made (an object, an array): written as it is.
func (s *Stream) Raw(k string, json []byte) *Stream {
	s.key(k)
	s.b = append(s.b, json...)
	return s
}

// End closes the event and writes its line: the first write error is kept and given again after.
func (s *Stream) End() error {
	s.b = append(s.b, '}', '\n')
	if s.err == nil {
		_, s.err = s.W.Write(s.b)
	}
	s.b = s.b[:0]
	return s.err
}

// Pace says when a progress line is due: at most one every Every nanoseconds (the plain rung's 5 s; the json
// rung's events rate-limited), the first at once.
type Pace struct {
	Every int64
	last  int64
	once  bool
}

// Due says whether a line may be written at now (unix nanoseconds), and if so counts it written.
func (p *Pace) Due(now int64) bool {
	if p.once && now-p.last < p.Every {
		return false
	}
	p.once, p.last = true, now
	return true
}
