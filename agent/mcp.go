package agent

// The MCP server: a program's command table served as tools over stdio, one JSON-RPC message a line
// (the transport: modelcontextprotocol's docs/specification/2026-07-28/basic/transports/stdio.mdx). Dual-era, as
// basic/versioning.mdx ("Backward Compatibility with Initialization-Based Versions") lets a server be:
//
//   - 2026-07-28, the modern era: no handshake; every request carries its version and the client's capabilities in
//     params._meta (io.modelcontextprotocol/protocolVersion, .../clientCapabilities: basic/index.mdx, "_meta"); the
//     server answers server/discover (server/discover.mdx), tools/list and tools/call; every result has its
//     resultType, a list its ttlMs and cacheScope (server/utilities/caching.mdx); another version in _meta is
//     answered UnsupportedProtocolVersionError (-32022) naming 2026-07-28; ping is gone (changelog.mdx, 5).
//   - 2025-11-25, the legacy era: an initialize request (2025-11-25/basic/lifecycle.mdx) opens it for the process; the
//     server answers 2025-11-25 whatever version was asked (lifecycle.mdx, "Version Negotiation": the latest it
//     supports), then ping, tools/list and tools/call (2025-11-25/server/tools.mdx) without _meta.
//
// What a tool is (Tool): a visible command that runs and declares its effect, not NoTool; under the default only
// the reads, and never a command the program prepares for a person (Prepares: its MCP call
// ends in a record to approve); with Write (`--allow write`) the writes too, and a destructive command only when the program
// prepares it or it takes a plan token (RoleToken: the call is refused without one). A tool's input is its
// command's flags and arguments (the JSON table's inputSchema), less the mode ladder's flags (a tool runs on the json
// rung and never asks), Secret flags and NoTool flags.
//
// A call is a line: the arguments become the command's words (its path, then each flag in the table's order, then
// "--" and the arguments, GNU; the arguments by place, ByPlace), parsed by the table as a typed line is, and run with
// Ctx.Agent set (the json rung, no prompt) through Call. Its stdout is the result's text (and, when the command
// declares Output and exits 0, its structuredContent: the one JSON value, or a stream's last line), its stderr
// added when it fails; isError when the exit is not 0. A failing call is a result the model can read, not a
// protocol error (2026-07-28/server/tools.mdx, "Error Handling"); an unknown tool is -32602.
//
// Untrusted input, bounded: a message is at most MaxMessage bytes (a longer line is skipped to its end and answered
// -32600, never held); the reader is strict (mcpjson.go); a call's output is cut at Limit and the call stopped; one
// call runs at a time, each for at most Timeout: while it runs the reader goes on, answering every other request
// (ping, lists, discover) and taking notifications/cancelled to stop it; a second tools/call waits for the first.
// Timeout, cancel and the stop past Limit need a Call that honours its ctx (one that kills a process of its own); without one
// (in-process) a cancelled or late call is still waited for, and output past Limit is only cut. Answering discover, a list, ping or an error allocates nothing (the reply is appended to the server's
// own buffer); a call allocates its line.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strconv"
	"sync"
	"time"

	"github.com/develroads/iskra"
)

// The two protocol versions served (the modern one first).
const (
	ProtocolModern = "2026-07-28"
	ProtocolLegacy = "2025-11-25"
)

// MaxMessage is the longest message (a line, without its newline) the server reads.
const MaxMessage = 1 << 20

// maxID is the longest request id (its JSON text) the server answers by.
const maxID = 128

// Limits of a call, unless the Server says otherwise.
const (
	DefaultLimit   = 1 << 20          // a call's stdout; its stderr gets a sixteenth
	DefaultTimeout = 10 * time.Minute // a call's longest run
)

// JSON-RPC's and MCP's error codes.
const (
	codeParse       = -32700
	codeRequest     = -32600
	codeMethod      = -32601
	codeParams      = -32602
	codeUnsupported = -32022
)

// Server serves a command table over MCP. Set its fields, then Serve (or Message, one message at a time).
type Server struct {
	Root  *iskra.Cmd
	Write bool // --allow write: the writes are tools too

	// Prepares says the program's own way for an agent's call of cmd: it ends in a record a person approves,
	// so it needs no plan token, and is no tool without Write. nil: none.
	Prepares func(cmd *iskra.Cmd) bool

	Name, Version string // serverInfo
	Instructions  string // for the model: what the server is (discover's and initialize's)

	// Call runs a tool's line, parsed already into c (c.Agent set, c.In empty, c.Out and c.ErrOut the server's bounded
	// buffers): its exit code. It returns when ctx is done (cancelled, the timeout). nil: c.Cmd.Run(c) in this process,
	// for a program whose handlers may run many lines a process; another runs each call in a process of its own.
	Call func(ctx context.Context, c *iskra.Ctx, line []string) int

	Limit   int           // a call's stdout bound (0: DefaultLimit)
	Timeout time.Duration // a call's longest run (0: DefaultTimeout)

	ready   bool
	tools   []byte // the tools array, `[...]`: byte-stable
	index   []tool
	info    []byte // {"name":..,"version":..}
	instr   []byte // the instructions as a JSON string ("" none)
	legacy  bool   // an initialize opened the legacy era
	out     []byte // the reply
	cout    []byte // a call's reply
	c       iskra.Ctx
	stdout  capped
	stderr  capped
	pend    pending    // the call being run (the worker's)
	req     waiting    // handle's tools/call under Serve: its spans, for the queue (the reader's)
	wmu     sync.Mutex // out and werr: answers come from the reader and the worker
	wout    io.Writer
	werr    error
	mu      sync.Mutex // the queue, cancel and running (Halt may come from another goroutine)
	q       [maxQueue]waiting
	qn      int
	cancel  context.CancelFunc // the head's, once the worker started it
	running chan struct{}      // closed when the worker has answered the queue whole (nil: no worker)
}

// maxQueue bounds the calls read and not answered, the running one included (each a copy of its message: 8 MiB at
// most); one past it is answered at once (busy).
const maxQueue = 8

// waiting is a tools/call read and not yet run: its message (a copy, the slot's own buffer, reused), params, id and
// era. Under Serve, q[0] is the call running.
type waiting struct {
	msg    []byte
	params span
	id     span
	modern bool
}

type tool struct {
	name     string
	words    []string // the path after the program's name
	cmd      *iskra.Cmd
	prepared bool
}

// pending is a call to run: its id, era, tool and line.
type pending struct {
	id     [maxID]byte
	idn    int
	modern bool
	t      *tool
	line   []string
}

// capped is a bounded buffer: bytes past max are dropped and over set (the writer told so: the call is stopped).
type capped struct {
	b    []byte
	max  int
	over bool
}

var errOver = errors.New("past the output's bound")

func (w *capped) Write(p []byte) (int, error) {
	if room := w.max - len(w.b); len(p) > room {
		w.b = append(w.b, p[:room]...)
		w.over = true
		return room, errOver
	}
	w.b = append(w.b, p...)
	return len(p), nil
}

func (s *Server) init() {
	if s.ready {
		return
	}
	s.ready = true
	if s.Limit <= 0 {
		s.Limit = DefaultLimit
	}
	if s.Timeout <= 0 {
		s.Timeout = DefaultTimeout
	}
	l := AppendTools(nil, s.Root, s.Write, s.Prepares)
	s.tools = l[len(`{"tools":`) : len(l)-len("}\n")]
	walk(s.Root, func(c *iskra.Ctx) {
		if !Tool(c, s.Write, s.Prepares) {
			return
		}
		t := tool{name: string(ToolName(nil, c)), cmd: c.Cmd, prepared: s.Prepares != nil && s.Prepares(c.Cmd)}
		for d := 1; d < c.Depth; d++ {
			t.words = append(t.words, c.Path[d].Name)
		}
		s.index = append(s.index, t)
	})
	s.info = append(s.info, `{"name":`...)
	s.info = iskra.AppendJSONString(s.info, s.Name)
	s.info = append(s.info, `,"version":`...)
	s.info = iskra.AppendJSONString(s.info, s.Version)
	s.info = append(s.info, '}')
	if s.Instructions != "" {
		s.instr = iskra.AppendJSONString(nil, s.Instructions)
	}
	s.out = make([]byte, 0, len(s.tools)+4096)
	s.stdout.max, s.stderr.max = s.Limit, s.Limit/16
}

// Message answers one message (a line, its newline taken off): the reply, a line, appended to dst (nothing for a
// notification or a client's response). A tool call runs to its end first.
func (s *Server) Message(dst, msg []byte) []byte {
	s.init()
	if !s.handle(msg, &s.pend) {
		return append(dst, s.out...)
	}
	code := s.run(context.Background(), &s.pend)
	return append(dst, s.result(&s.pend, code)...)
}

// Serve reads messages from in until its end, answering each on out (one Write a line). Calls run one at a time on
// a worker goroutine, in the order read, at most eight held; the reader goes on meanwhile, answering every other
// request and reading notifications/cancelled (a call cancelled, running or held, answers nothing). nil at the
// input's end (once the calls read have answered), else the read's or the write's error.
func (s *Server) Serve(in io.Reader, out io.Writer) error {
	s.init()
	s.wout, s.werr = out, nil
	r := lineReader{r: in, buf: make([]byte, 64<<10)}
	for {
		msg, long, err := r.next()
		if err != nil {
			s.wait() // the input's end: the calls read still answer (each Timeout bounds them)
			if err == io.EOF {
				err = nil
			}
			if werr := s.write(nil); werr != nil {
				return werr
			}
			return err
		}
		if !long && s.cancelled(msg) {
			continue
		}
		var call bool
		if long {
			s.out = errorReply(s.out[:0], nil, codeRequest, "a message past 1 MiB: not read")
		} else {
			call = s.handle(msg, nil)
		}
		if call {
			s.enqueue(msg)
		}
		if err := s.write(s.out); err != nil {
			s.Halt()
			return err
		}
	}
}

// write writes b whole (nothing after a write's error: the error, kept).
func (s *Server) write(b []byte) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	if s.werr == nil && len(b) > 0 {
		_, s.werr = s.wout.Write(b)
	}
	return s.werr
}

// enqueue holds the tools/call handle read (s.req) in the queue, starting the worker if none runs. With the queue
// full the call is answered at once (in s.out), an isError result: the reader never waits, so a cancel is always read.
func (s *Server) enqueue(msg []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.qn == maxQueue {
		p := pending{modern: s.req.modern}
		p.idn = copy(p.id[:], msg[s.req.id.a:s.req.id.b])
		s.out = s.failed(s.out[:0], &p, busy)
		return
	}
	w := &s.q[s.qn]
	w.msg = append(w.msg[:0], msg...)
	w.params, w.id, w.modern = s.req.params, s.req.id, s.req.modern
	s.qn++
	if s.running == nil {
		s.running = make(chan struct{})
		go s.work(s.running)
	}
}

// busy is a call's answer past maxQueue.
const busy = `{"error":{"code":"mcp.busy","message":"8 calls are running or waiting already","hint":"call again once one answers","retryable":true}}`

// work runs the queue's calls, head first, until it is empty.
func (s *Server) work(done chan struct{}) {
	for {
		s.mu.Lock()
		if s.qn == 0 {
			s.running = nil
			s.mu.Unlock()
			close(done)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), s.Timeout)
		s.cancel = cancel
		w := &s.q[0] // the reader touches q[0] no more until it is shifted out, under mu
		s.mu.Unlock()

		s.cout = s.cout[:0]
		if s.prepare(&s.cout, w.msg, w.params, w.msg[w.id.a:w.id.b], w.modern, &s.pend) {
			code := s.run(ctx, &s.pend)
			if ctx.Err() != context.Canceled { // a cancelled request is answered by nothing (cancellation's rule)
				s.write(s.result(&s.pend, code))
			}
		} else if ctx.Err() != context.Canceled {
			s.write(s.cout)
		}
		cancel()

		s.mu.Lock()
		s.cancel = nil
		head := s.q[0]
		copy(s.q[:], s.q[1:s.qn])
		s.qn--
		s.q[s.qn] = head // its buffer, kept for a later call
		s.mu.Unlock()
	}
}

// wait waits for the worker (if any) to answer the queue.
func (s *Server) wait() {
	s.mu.Lock()
	done := s.running
	s.mu.Unlock()
	if done != nil {
		<-done
	}
}

// Halt drops the calls held, stops the one running (none of them answers) and waits for it: the program's stop on a
// signal (any goroutine may call it, even while a write is blocked).
func (s *Server) Halt() {
	s.mu.Lock()
	if s.cancel != nil { // the head runs: stopped, the rest dropped
		s.cancel()
		s.qn = min(s.qn, 1)
	} else {
		s.qn = 0 // none taken yet
	}
	s.mu.Unlock()
	s.wait()
}

// cancelled acts on msg if it is notifications/cancelled naming a call read (its requestId as written: "1" is not
// 1, nor "\u0031" "1"): the running one is stopped, a held one dropped. Whether msg was such a cancel.
// cancels says whether msg is notifications/cancelled for the call in flight (its requestId as written: "1" is not
// 1, nor "\u0031" "1").
func (s *Server) cancelled(msg []byte) bool {
	i := ws(msg, 0)
	e := jvalue(msg, i, 0)
	if e < 0 || ws(msg, e) != len(msg) || msg[i] != '{' {
		return false
	}
	top := span{i, e}
	if !strict(msg, top) || !is(msg, field(msg, top, "method"), "notifications/cancelled") || field(msg, top, "id").ok() {
		return false
	}
	params := field(msg, top, "params")
	if !strict(msg, params) {
		return false
	}
	id := field(msg, params, "requestId")
	if !id.ok() {
		return false
	}
	want := msg[id.a:id.b]
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := 0; k < s.qn; k++ {
		w := &s.q[k]
		if string(w.msg[w.id.a:w.id.b]) != string(want) {
			continue
		}
		if k == 0 && s.cancel != nil { // running (the worker sets cancel as it takes the head, under mu)
			s.cancel()
			return true
		}
		held := s.q[k]
		copy(s.q[k:], s.q[k+1:s.qn])
		s.qn--
		s.q[s.qn] = held
		return true
	}
	return true // a cancel for nothing read, or answered already: no answer either way
}

// lineReader reads lines of at most MaxMessage bytes from r into its one buffer (grown, by doubling, to
// MaxMessage+1 at most, for a long message); a longer line is skipped to its newline (long), never held.
type lineReader struct {
	r          io.Reader
	buf        []byte
	start, end int
	err        error
}

func (l *lineReader) next() (msg []byte, long bool, err error) {
	for {
		if i := bytes.IndexByte(l.buf[l.start:l.end], '\n'); i >= 0 {
			msg = l.buf[l.start : l.start+i]
			l.start += i + 1
			if long { // the end of a line past MaxMessage, whatever its last bytes were
				return nil, true, nil
			}
			if len(msg) > 0 && msg[len(msg)-1] == '\r' {
				msg = msg[:len(msg)-1]
			}
			if ws(msg, 0) == len(msg) {
				continue // an empty line is no message
			}
			return msg, false, nil
		}
		if l.err != nil {
			if l.end > l.start && !long { // a last line without its newline
				msg, l.start = l.buf[l.start:l.end], l.end
				return msg, false, nil
			}
			return nil, false, l.err
		}
		if l.start > 0 {
			l.end = copy(l.buf, l.buf[l.start:l.end])
			l.start = 0
		}
		if l.end == len(l.buf) && len(l.buf) <= MaxMessage {
			n := min(2*len(l.buf), MaxMessage+1)
			l.buf = append(make([]byte, 0, n), l.buf...)[:n]
		} else if l.end == len(l.buf) { // no newline in MaxMessage+1 bytes: the line is too long; skip it
			long, l.end = true, 0
		}
		n, err := l.r.Read(l.buf[l.end:])
		l.end += n
		l.err = err
	}
}

// handle reads msg: false with the reply in s.out (empty for a notification or a response), or true with a call to
// run in p.
func (s *Server) handle(msg []byte, p *pending) bool {
	s.out = s.out[:0]
	i := ws(msg, 0)
	e := jvalue(msg, i, 0)
	if e < 0 || ws(msg, e) != len(msg) {
		s.out = errorReply(s.out, nil, codeParse, "not one JSON value")
		return false
	}
	top := span{i, e}
	if msg[i] != '{' {
		s.out = errorReply(s.out, nil, codeRequest, "a request is an object (no batches)")
		return false
	}
	if !strict(msg, top) {
		s.out = errorReply(s.out, nil, codeRequest, "a key given twice, or written with an escape")
		return false
	}
	id, method, params := field(msg, top, "id"), field(msg, top, "method"), field(msg, top, "params")
	var idb []byte
	if id.ok() {
		if !idOK(msg, id) {
			s.out = errorReply(s.out, nil, codeRequest, "an id is a string or an integer (at most 128 bytes)")
			return false
		}
		idb = msg[id.a:id.b]
	}
	if !is(msg, field(msg, top, "jsonrpc"), "2.0") {
		s.out = errorReply(s.out, idb, codeRequest, `not JSON-RPC "2.0"`)
		return false
	}
	if !method.ok() {
		if !id.ok() {
			s.out = errorReply(s.out, nil, codeRequest, "no method")
		}
		return false // a response from the client: nothing asked it, nothing answers it
	}
	if msg[method.a] != '"' {
		if id.ok() {
			s.out = errorReply(s.out, idb, codeRequest, "a method is a string")
		}
		return false
	}
	if params.ok() && !strict(msg, params) {
		if id.ok() {
			s.out = errorReply(s.out, idb, codeParams, "params: an object, no key twice or escaped")
		}
		return false
	}
	if !id.ok() {
		return false // a notification: initialized, cancelled (nothing in flight here), anything else: no answer
	}
	meta := field(msg, params, "_meta")
	if meta.ok() && !strict(msg, meta) {
		s.out = errorReply(s.out, idb, codeParams, "_meta: an object, no key twice or escaped")
		return false
	}
	if is(msg, method, "initialize") {
		s.legacy = true
		s.out = s.open(s.out, idb, false)
		s.out = append(s.out, `"protocolVersion":"`+ProtocolLegacy+`","capabilities":{"tools":{}},"serverInfo":`...)
		s.out = append(s.out, s.info...)
		if s.instr != nil {
			s.out = append(s.out, `,"instructions":`...)
			s.out = append(s.out, s.instr...)
		}
		s.out = append(s.out, "}}\n"...)
		return false
	}
	modern := false
	if v := field(msg, meta, "io.modelcontextprotocol/protocolVersion"); v.ok() {
		if !is(msg, v, ProtocolModern) {
			s.out = s.unsupported(s.out, idb, msg, v)
			return false
		}
		if !field(msg, meta, "io.modelcontextprotocol/clientCapabilities").ok() {
			s.out = errorReply(s.out, idb, codeParams, "_meta: no io.modelcontextprotocol/clientCapabilities")
			return false
		}
		modern = true
	} else if !s.legacy {
		s.out = errorReply(s.out, idb, codeParams,
			"_meta: no io.modelcontextprotocol/protocolVersion (2026-07-28), and no initialize before (2025-11-25)")
		return false
	}
	switch {
	case modern && is(msg, method, "server/discover"):
		s.out = s.open(s.out, idb, true)
		s.out = append(s.out, `"supportedVersions":["`+ProtocolModern+`"],"capabilities":{"tools":{}}`...)
		if s.instr != nil {
			s.out = append(s.out, `,"instructions":`...)
			s.out = append(s.out, s.instr...)
		}
		s.out = s.close(s.out, true, true)
	case !modern && is(msg, method, "ping"):
		s.out = s.open(s.out, idb, false)
		s.out = s.close(s.out, false, false)
	case is(msg, method, "tools/list"):
		s.out = s.open(s.out, idb, modern)
		s.out = append(s.out, `"tools":`...)
		s.out = append(s.out, s.tools...)
		s.out = s.close(s.out, modern, true)
	case is(msg, method, "tools/call"):
		if p == nil { // Serve: held for the worker (prepare runs there, the parse binding the table's values)
			s.req = waiting{params: params, id: id, modern: modern}
			return true
		}
		return s.prepare(&s.out, msg, params, idb, modern, p)
	default:
		s.out = errorReply(s.out, idb, codeMethod, "no such method here (server/discover, tools/list, tools/call; initialize and ping in 2025-11-25)")
	}
	return false
}

func idOK(b []byte, id span) bool {
	if id.b-id.a > maxID {
		return false
	}
	switch c := b[id.a]; {
	case c == '"':
		return true
	case c == '-' || c >= '0' && c <= '9':
		for _, c := range b[id.a:id.b] {
			if c == '.' || c == 'e' || c == 'E' {
				return false
			}
		}
		return true
	}
	return false
}

// open begins a result: `{"jsonrpc":"2.0","id":<id>,"result":{` and, in the modern era, its resultType.
func (s *Server) open(b, id []byte, modern bool) []byte {
	b = append(b, `{"jsonrpc":"2.0","id":`...)
	b = append(b, id...)
	b = append(b, `,"result":{`...)
	if modern {
		b = append(b, `"resultType":"complete",`...)
	}
	return b
}

// close ends a result: in the modern era its _meta (serverInfo) and, for a list, the cache's hints (the list is the
// process's for its life: an hour, public: no caller's data in it).
func (s *Server) close(b []byte, modern, cacheable bool) []byte {
	if modern {
		if cacheable {
			b = append(b, `,"ttlMs":3600000,"cacheScope":"public"`...)
		}
		b = append(b, `,"_meta":{"io.modelcontextprotocol/serverInfo":`...)
		b = append(b, s.info...)
		b = append(b, '}')
	}
	return append(b, "}}\n"...)
}

// errorReply is a JSON-RPC error; without an id (none could be read) it has none (MCP's JSONRPCErrorResponse: an id
// is a string or an integer, never null).
func errorReply(b, id []byte, code int, message string) []byte {
	b = append(b, `{"jsonrpc":"2.0",`...)
	if id != nil {
		b = append(b, `"id":`...)
		b = append(b, id...)
		b = append(b, ',')
	}
	b = append(b, `"error":{"code":`...)
	b = strconv.AppendInt(b, int64(code), 10)
	b = append(b, `,"message":`...)
	b = iskra.AppendJSONString(b, message)
	return append(b, "}}\n"...)
}

// unsupported is UnsupportedProtocolVersionError (basic/versioning.mdx): the versions this server serves per
// request (2026-07-28 alone: 2025-11-25 is served after initialize, never by _meta, so naming it here would send a
// client round again; discover's supportedVersions likewise), and the one asked (its JSON text as sent, a string; a long or odd one as "").
func (s *Server) unsupported(b, id, msg []byte, v span) []byte {
	b = append(b, `{"jsonrpc":"2.0","id":`...)
	b = append(b, id...)
	b = append(b, `,"error":{"code":-32022,"message":"Unsupported protocol version","data":{"supported":["`+
		ProtocolModern+`"],"requested":`...)
	if msg[v.a] == '"' && v.b-v.a <= 66 {
		b = append(b, msg[v.a:v.b]...)
	} else {
		b = append(b, `""`...)
	}
	return append(b, "}}}\n"...)
}

// prepare reads a tools/call: true with the call in p, or false with the reply (an unknown tool: -32602; arguments
// that do not make a line, or a line the table refuses: a result with isError).
func (s *Server) prepare(out *[]byte, msg []byte, params span, id []byte, modern bool, p *pending) bool {
	name := field(msg, params, "name")
	var t *tool
	if name.ok() && msg[name.a] == '"' && plain(msg, name) {
		for i := range s.index {
			if is(msg, name, s.index[i].name) {
				t = &s.index[i]
				break
			}
		}
	}
	if t == nil {
		*out = errorReply(*out, id, codeParams, "unknown tool (tools/list names them)")
		return false
	}
	p.idn = copy(p.id[:], id)
	p.modern, p.t, p.line = modern, t, p.line[:0]
	args := field(msg, params, "arguments")
	var why string
	switch {
	case args.ok() && msg[args.a] != '{':
		why = "arguments: an object"
	case args.ok() && !strict(msg, args):
		why = "arguments: a key given twice, or written with an escape"
	default:
		p.line, why = s.lineOf(p.line, msg, args, t)
	}
	if why == "" {
		why = s.parse(p)
	}
	if why != "" {
		*out = s.failed(*out, p, why)
		return false
	}
	return true
}

// parse parses p's line into s.c as the call will run it, and checks it names p's tool: "" or why not (the
// refusal's JSON text).
func (s *Server) parse(p *pending) string {
	s.c = iskra.Ctx{Agent: true, Env: iskra.Plain}
	code := iskra.Parse(s.Root, p.line, &s.c)
	if code != iskra.OK {
		if code == iskra.Help {
			return "the line asked for help: no tool's line does"
		}
		return string(iskra.AppendErrorJSON(nil, &s.c))
	}
	if s.c.Cmd != p.t.cmd || s.c.WordAt() >= len(p.t.words) || !Tool(&s.c, s.Write, s.Prepares) {
		return "the line did not name " + p.t.name + " (a value read as a command)"
	}
	if s.c.Cmd.Effect == iskra.Destructive && !p.t.prepared && s.c.Value(iskra.RoleToken) == "" {
		return `{"error":{"code":"usage.plan_token","message":"` + p.t.name +
			`: an agent's destructive call runs only what its --plan showed","hint":"call it with plan first, then with the token it printed","retryable":false}}`
	}
	return ""
}

// noInput is a call's c.In: at its end. The process's own stdin is the client's next requests.
type noInput struct{}

func (noInput) Read([]byte) (int, error) { return 0, io.EOF }

// run runs p's call (parsed into s.c) with its bounded output: the exit code.
func (s *Server) run(ctx context.Context, p *pending) int {
	s.stdout.b, s.stdout.over = s.stdout.b[:0], false
	s.stderr.b, s.stderr.over = s.stderr.b[:0], false
	s.c.In, s.c.Out, s.c.ErrOut = noInput{}, &s.stdout, &s.stderr
	if s.Call != nil {
		return s.Call(ctx, &s.c, p.line)
	}
	return s.c.Cmd.Run(&s.c)
}

// result is the call's answer, in s.cout (its own: the reader answers other requests meanwhile).
func (s *Server) result(p *pending, code int) []byte {
	id := p.id[:p.idn]
	out, errb := s.stdout.b, s.stderr.b
	over := s.stdout.over || s.stderr.over
	b := s.open(s.cout[:0], id, p.modern)
	b = append(b, `"content":[`...)
	n := 0
	if len(out) > 0 {
		b, n = appendText(b, n, out)
	}
	failed := code != 0 || over
	if failed && len(errb) > 0 {
		b, n = appendText(b, n, errb)
	}
	if failed {
		var t [96]byte
		m := append(t[:0], "exit "...)
		m = strconv.AppendInt(m, int64(code), 10)
		if over {
			m = append(m, ": stopped, its output past the bound"...)
		}
		b, _ = appendText(b, n, m)
	}
	b = append(b, ']')
	if !failed && p.t.cmd.Output != "" {
		if v, ok := lastValue(out); ok {
			b = append(b, `,"structuredContent":`...)
			b = compact(b, out, v)
		}
	}
	if failed {
		b = append(b, `,"isError":true`...)
	} else {
		b = append(b, `,"isError":false`...)
	}
	s.cout = s.close(b, p.modern, false)
	return s.cout
}

// appendText appends a text block (the n-th) to a result's content.
func appendText(b []byte, n int, t []byte) ([]byte, int) {
	if n > 0 {
		b = append(b, ',')
	}
	b = append(b, `{"type":"text","text":`...)
	b = appendQB(b, t)
	return append(b, '}'), n + 1
}

// failed is a call refused before it ran: a result with isError, why its text.
func (s *Server) failed(b []byte, p *pending, why string) []byte {
	b = s.open(b, p.id[:p.idn], p.modern)
	b = append(b, `"content":[{"type":"text","text":`...)
	b = iskra.AppendJSONString(b, why)
	b = append(b, `}],"isError":true`...)
	return s.close(b, p.modern, false)
}

// lastValue is the command's answer in out: its one JSON object, or the last line of a stream (each line one).
func lastValue(out []byte) (span, bool) {
	e := len(out)
	for e > 0 && (out[e-1] == '\n' || out[e-1] == '\r' || out[e-1] == ' ') {
		e--
	}
	a := bytes.LastIndexByte(out[:e], '\n') + 1
	i := ws(out, a)
	if i >= e || out[i] != '{' {
		return span{}, false
	}
	j := jvalue(out[:e], i, 0)
	if j != e {
		return span{}, false
	}
	return span{i, j}, true
}
