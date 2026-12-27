package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/develroads/iskra"
	"github.com/develroads/iskra/internal/allocs"
)

// The MCP server's table: a read with an output schema and a NoTool flag, a write with a secret and a list, a
// destructive command with a plan token, a destructive command the program prepares (a sign row's kind), one that
// has neither, a by-place command with an argument, a person's command (NoTool), and a group's inherited flag.
var mv = struct {
	JSON, Plain, NoInput, Yes, Follow, Force, Plan bool
	Dir, Token, Secret, App, Name, Server, Key     string
	N                                              int64
	Tags, Files                                    []string
}{Tags: []string{3: ""}, Files: []string{3: ""}}

// ran is every line a command ran, as its words (the test's fake handlers).
var ran []string

func mrun(c *iskra.Ctx) int {
	ran = append(ran, strings.Join(c.Args(), " "))
	b := []byte(`{"cmd":`)
	b = iskra.AppendJSONString(b, string(c.AppendPath(nil)))
	b = append(b, `,"agent":`...)
	if c.Agent {
		b = append(b, "true"...)
	} else {
		b = append(b, "false"...)
	}
	b = append(b, "}\n"...)
	c.Out.Write(b)
	app := mv.App
	mv.App = "" // a command without --app does not reset it
	if app == "fail" {
		c.ErrOut.Write([]byte("it failed\n"))
		return 1
	}
	if app == "big" {
		for i := 0; i < 80; i++ {
			c.Out.Write(bytes.Repeat([]byte("x"), 1024))
		}
	}
	return 0
}

var mroot = iskra.Cmd{
	Name: "demo", Help: "a demo of the MCP server",
	Flags: []iskra.Flag{
		{Name: "json", Bool: &mv.JSON, Inherit: true, Role: iskra.RoleJSON, Help: "one JSON value"},
		{Name: "plain", Bool: &mv.Plain, Inherit: true, Role: iskra.RolePlain, Help: "plain text"},
		{Name: "no-input", Bool: &mv.NoInput, Inherit: true, Role: iskra.RoleNoInput, Help: "never ask"},
		{Name: "yes", Bool: &mv.Yes, Inherit: true, Role: iskra.RoleYes, Help: "answer yes"},
	},
	Subs: []*iskra.Cmd{&mLs, &mGroup, &mPut, &mRm, &mDown, &mWipe, &mPin, &mGl, &mApprove},
}

var mLs = iskra.Cmd{Name: "ls", Help: "list", Long: "Every name.", Effect: iskra.Read, Run: mrun,
	Output: `{"type":"object","properties":{"cmd":{"type":"string"}},"required":["cmd"]}`,
	Flags: []iskra.Flag{
		{Name: "dir", Str: &mv.Dir, Default: ".", Value: "<folder>", Help: "the folder"},
		{Name: "follow", Bool: &mv.Follow, NoTool: true, Help: "never ends"},
		{Name: "app", Str: &mv.App, Value: "<app>", Help: "an app"},
		{Name: "n", Int: &mv.N, Min: 0, Max: 9, Value: "<0-9>", Help: "how many"},
	}}

var mGroup = iskra.Cmd{Name: "vol", Help: "volumes",
	Flags: []iskra.Flag{{Name: "dir", Str: &mv.Dir, Inherit: true, Value: "<folder>", Help: "the folder"}},
	Subs:  []*iskra.Cmd{&mVolLs}}

var mVolLs = iskra.Cmd{Name: "ls", Help: "the volumes", Effect: iskra.Read, Run: mrun,
	Args: []iskra.Arg{{Name: "names", List: &mv.Files, Optional: true, Help: "names"}}}

var mPut = iskra.Cmd{Name: "put", Help: "put a value", Effect: iskra.Write, Run: mrun,
	Flags: []iskra.Flag{
		{Name: "app", Str: &mv.App, Value: "<app>", Help: "an app"},
		{Name: "secret", Str: &mv.Secret, Secret: true, Value: "<value>", Help: "the value"},
		{Name: "tag", List: &mv.Tags, Value: "<tag>", Help: "tags"},
		{Name: "force", Bool: &mv.Force, Default: "true", Help: "over what is there"},
	},
	Args: []iskra.Arg{{Name: "key", Str: &mv.Key, Help: "the key"}, {Name: "name", Str: &mv.Name, Optional: true, Help: "a name"}}}

var mRm = iskra.Cmd{Name: "rm", Help: "remove", Effect: iskra.Destructive, Run: mrun,
	Flags: []iskra.Flag{
		{Name: "app", Str: &mv.App, Need: true, Value: "<app>", Help: "the app"},
		{Name: "plan", Bool: &mv.Plan, Role: iskra.RolePlan, Help: "what would go"},
		{Name: "plan-token", Str: &mv.Token, Role: iskra.RoleToken, Value: "<token>", Help: "what --plan printed"},
	}}

var mDown = iskra.Cmd{Name: "down", Help: "tear down (prepared for a person)", Effect: iskra.Destructive, Run: mrun,
	Flags: []iskra.Flag{{Name: "app", Str: &mv.App, Need: true, Value: "<app>", Help: "the app"}}}

var mWipe = iskra.Cmd{Name: "wipe", Help: "wipe: no plan, no person", Effect: iskra.Destructive, Run: mrun}

var mPin = iskra.Cmd{Name: "pin", Help: "pin a host", Effect: iskra.Write, Run: mrun, Grammar: iskra.ByPlace,
	Flags: []iskra.Flag{{Name: "key", Str: &mv.Key, Value: "<hex>", Help: "its key"}},
	Args:  []iskra.Arg{{Name: "server", Str: &mv.Server, Help: "the server"}}}

// mGl is a by-place read with a list argument and a NoTool switch.
var mGl = iskra.Cmd{Name: "gl", Help: "a by-place list", Effect: iskra.Read, Run: mrun, Grammar: iskra.ByPlace,
	Flags: []iskra.Flag{{Name: "force", Bool: &mv.Force, NoTool: true, Help: "never a tool's"}},
	Args:  []iskra.Arg{{Name: "items", List: &mv.Tags, Optional: true, Help: "items"}}}

var mApprove = iskra.Cmd{Name: "approve", Help: "a person signs", Effect: iskra.Write, Run: mrun, NoTool: true}

func prepares(c *iskra.Cmd) bool { return c == &mDown || c == &mApprove }

func newServer(write bool) *Server {
	return &Server{Root: &mroot, Write: write, Prepares: prepares, Name: "demo", Version: "1.0",
		Instructions: "a demo", Limit: 64 << 10}
}

// TestCallInput: a tool's c.In is empty. The process's own input is the client's, and a command that read it would take
// the client's next requests.
func TestCallInput(t *testing.T) {
	var got []byte
	var err error
	cat := iskra.Cmd{Name: "cat", Help: "c", Effect: iskra.Read, Run: func(c *iskra.Ctx) int {
		if c.In == nil {
			return 1
		}
		got, err = io.ReadAll(c.In)
		return 0
	}}
	r := iskra.Cmd{Name: "r", Help: "r", Subs: []*iskra.Cmd{&cat}}
	s := &Server{Root: &r, Name: "r", Version: "1"}
	s.Message(nil, []byte(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`))
	b := s.Message(nil, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"cat"}}`))
	if !bytes.Contains(b, []byte(`"isError":false`)) || len(got) != 0 || err != nil {
		t.Errorf("%s read %q %v", b, got, err)
	}
}

// The transcripts (testdata/mcp-*.txt): `>` a client's line, `<` the server's answer to it (none for a
// notification), held byte for byte. modern is 2026-07-28's, legacy 2025-11-25's; both through Serve.
func TestTranscripts(t *testing.T) {
	for _, name := range []string{"mcp-modern", "mcp-legacy", "mcp-refused"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("testdata", name+".txt")
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			// one request at a time, the next sent once the last is answered: calls answer when they end, so
			// requests sent together may be answered in another order (JSON-RPC's ids pair them)
			write := !strings.Contains(string(raw), "# read-only")
			ran = nil
			pr, pw := io.Pipe()
			out := &lockedBuf{}
			done := make(chan error, 1)
			go func() { done <- newServer(write).Serve(pr, out) }()
			n := 0
			for _, l := range strings.Split(string(raw), "\n") {
				if !strings.HasPrefix(l, "> ") {
					continue
				}
				io.WriteString(pw, l[2:]+"\n")
				if answered(l[2:]) {
					n++
					for t0 := time.Now(); strings.Count(out.String(), "\n") < n; time.Sleep(100 * time.Microsecond) {
						if time.Since(t0) > 5*time.Second {
							t.Fatalf("no answer to %s", l)
						}
					}
				}
			}
			pw.Close()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			// rebuild the transcript: each request, then what was answered to it (by id; nothing for a notification)
			replies := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
			var got strings.Builder
			k := 0
			for _, l := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
				if strings.HasPrefix(l, "< ") {
					continue
				}
				got.WriteString(l + "\n")
				if strings.HasPrefix(l, "> ") && answered(l[2:]) {
					if k >= len(replies) {
						t.Fatalf("no answer to %s", l)
					}
					got.WriteString("< " + replies[k] + "\n")
					k++
				}
			}
			if k != len(replies) {
				t.Fatalf("%d answers to %d requests:\n%s", len(replies), k, out.String())
			}
			for _, r := range replies {
				if !json.Valid([]byte(r)) {
					t.Errorf("not JSON: %s", r)
				}
			}
			if got.String() != string(raw) {
				if *update {
					os.WriteFile(path, []byte(got.String()), 0o644)
					return
				}
				t.Errorf("%s differs (go test -update):\n%s", path, got.String())
			}
		})
	}
}

// answered: a line the server answers (a request: an id, or no valid JSON object to find one in).
func answered(l string) bool {
	var m map[string]json.RawMessage
	if json.Unmarshal([]byte(l), &m) != nil {
		return true
	}
	_, id := m["id"]
	_, method := m["method"]
	return id && method || !id && !method || id && !method && m["result"] == nil && m["error"] == nil
}

// tools/list is byte-identical across servers, runs and eras, and holds every rule of what a tool is.
func TestToolList(t *testing.T) {
	list := func(write bool, modern bool) []byte {
		s := newServer(write)
		req := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`
		if !modern {
			s.Message(nil, []byte(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`))
			req = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
		}
		var r struct {
			Result struct {
				Tools json.RawMessage `json:"tools"`
			} `json:"result"`
		}
		if err := json.Unmarshal(s.Message(nil, []byte(req)), &r); err != nil {
			t.Fatal(err)
		}
		return r.Result.Tools
	}
	for _, w := range []bool{false, true} {
		a, b := list(w, true), list(w, false)
		if !bytes.Equal(a, b) || !bytes.Equal(a, list(w, true)) {
			t.Fatalf("write %v: the lists differ", w)
		}
		var tl []struct {
			Name        string
			InputSchema struct {
				Properties map[string]json.RawMessage
			}
		}
		if err := json.Unmarshal(a, &tl); err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, x := range tl {
			names = append(names, x.Name)
			for _, no := range []string{"json", "plain", "no-input", "follow", "secret"} {
				if _, ok := x.InputSchema.Properties[no]; ok {
					t.Errorf("%s takes %s", x.Name, no)
				}
			}
		}
		want := "ls vol_ls gl"
		if w {
			want = "ls vol_ls put rm down pin gl" // wipe: destructive, no token, not prepared; approve: NoTool
		}
		if got := strings.Join(names, " "); got != want {
			t.Errorf("write %v: tools %q, want %q", w, got, want)
		}
	}
}

// Every tool's inputs are exactly its inputSchema's properties: the call's reader and the list agree.
func TestToolInputsMatchSchema(t *testing.T) {
	s := newServer(true)
	s.init()
	for i := range s.index {
		tl := &s.index[i]
		var c iskra.Ctx
		iskra.Lookup(&mroot, tl.words, &c)
		var sch struct{ Properties map[string]json.RawMessage }
		if err := json.Unmarshal(iskra.AppendSchema(nil, &c, toolSkip), &sch); err != nil {
			t.Fatal(err)
		}
		for name := range sch.Properties {
			if !known(&c, name) {
				t.Errorf("%s: %s in the schema, not taken", tl.name, name)
			}
		}
		for d := 0; d < c.Depth; d++ {
			for j := range c.Path[d].Flags {
				f := &c.Path[d].Flags[j]
				if _, ok := sch.Properties[f.Name]; known(&c, f.Name) != ok {
					t.Errorf("%s: %s taken %v, in the schema %v", tl.name, f.Name, !ok, ok)
				}
			}
		}
	}
}

// The words a call becomes: values never read as flags, the table's order, the arguments' places.
func TestCallLine(t *testing.T) {
	cases := []struct {
		tool, args, line, why string
	}{
		{"ls", `{}`, "ls", ""},
		{"ls", `{"dir":"--yes","n":3,"app":"a b"}`, "ls --dir=--yes --app=a b --n=3", ""},
		{"vol_ls", `{"names":["-h","--plan"],"dir":"x"}`, "vol ls --dir=x -- -h --plan", ""},
		{"put", `{"key":"k","name":"--force","tag":["a","b"],"force":false,"yes":true}`, "put --tag=a --tag=b --force=false --yes -- k --force", ""},
		{"put", `{"key":"k","force":true}`, "put --force -- k", ""},
		{"put", `{"name":"n"}`, "", "given without key"},
		{"put", `{"key":"a\u0000b"}`, "", "no NUL"},
		{"put", `{"secret":"s","key":"k"}`, "", "is no input"},
		{"put", `{"key":1}`, "", "key: a string"},
		{"ls", `{"follow":true}`, "", "is no input"},
		{"ls", `{"json":true}`, "", "is no input"},
		{"ls", `{"n":1.5}`, "", "an integer"},
		{"ls", `{"n":"1"}`, "", "an integer"},
		{"ls", `{"dir":true}`, "", "a string"},
		{"pin", `{"server":"web","key":"ab"}`, "pin web --key ab", ""},
		{"pin", `{"server":"--key","key":"ab"}`, "", "starting with -"}, // a by-place command's Pick scans the words
		{"pin", `{"server":"web","key":"--backups"}`, "", "starting with -"},
		{"gl", `{"items":["a"]}`, "gl a", ""},
		{"gl", `{"items":["a","--force"]}`, "", "one item here"}, // a second word read as a flag
		{"rm", `{"app":"x","plan-token":"p1.x"}`, "rm --app=x --plan-token=p1.x", ""},
	}
	s := newServer(true)
	s.init()
	for _, k := range cases {
		var tl *tool
		for i := range s.index {
			if s.index[i].name == k.tool {
				tl = &s.index[i]
			}
		}
		msg := []byte(k.args)
		line, why := s.lineOf(nil, msg, span{0, len(msg)}, tl)
		if k.why != "" {
			if !strings.Contains(why, k.why) {
				t.Errorf("%s %s: %q, want %q", k.tool, k.args, why, k.why)
			}
			continue
		}
		if why != "" || strings.Join(line, " ") != k.line {
			t.Errorf("%s %s: %q %q, want %q", k.tool, k.args, line, why, k.line)
		}
	}
}

// A call runs with Ctx.Agent, its line parsed as typed; a destructive tool without its token never runs; a
// prepared one runs (the program's record); a read-only server runs no write.
func TestCallRuns(t *testing.T) {
	call := func(s *Server, tool, args string) string {
		ran = nil
		req := `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"` + tool + `","arguments":` + args +
			`,"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`
		return string(s.Message(nil, []byte(req)))
	}
	rw, ro := newServer(true), newServer(false)
	if r := call(rw, "ls", `{"dir":"d"}`); !strings.Contains(r, `"structuredContent":{"cmd":"demo ls","agent":true}`) ||
		!strings.Contains(r, `"isError":false`) || len(ran) != 1 {
		t.Errorf("ls: %s %q", r, ran)
	}
	if r := call(rw, "rm", `{"app":"x"}`); !strings.Contains(r, "usage.plan_token") || !strings.Contains(r, `"isError":true`) || len(ran) != 0 {
		t.Errorf("rm without its token: %s %q", r, ran)
	}
	if r := call(rw, "rm", `{"app":"x","plan-token":"p1.1.00"}`); len(ran) != 1 {
		t.Errorf("rm with a token (the command's Gate checks it): %s", r)
	}
	if r := call(rw, "down", `{"app":"x"}`); len(ran) != 1 || !strings.Contains(r, `"isError":false`) {
		t.Errorf("down (prepared): %s", r)
	}
	for _, tl := range []string{"put", "rm", "down", "wipe", "approve", "pin"} {
		if r := call(ro, tl, `{}`); !strings.Contains(r, `"code":-32602`) || len(ran) != 0 {
			t.Errorf("read-only %s: %s", tl, r)
		}
	}
	for _, tl := range []string{"wipe", "approve"} {
		if r := call(rw, tl, `{}`); !strings.Contains(r, `"code":-32602`) || len(ran) != 0 {
			t.Errorf("%s: %s", tl, r)
		}
	}
	if r := call(rw, "ls", `{"app":"fail"}`); !strings.Contains(r, `"isError":true`) || !strings.Contains(r, "it failed") ||
		strings.Contains(r, "structuredContent") {
		t.Errorf("a failure: %s", r)
	}
	if r := call(rw, "ls", `{"app":"big"}`); !strings.Contains(r, `"isError":true`) || !strings.Contains(r, "past the bound") ||
		len(r) > 80<<10*2 {
		t.Errorf("output past the bound: %d bytes", len(r))
	}
	if r := call(rw, "ls", `{"n":12}`); !strings.Contains(r, "usage.bad_value") || len(ran) != 0 {
		t.Errorf("a value the table refuses: %s", r)
	}
}

// Serve: a line past MaxMessage is skipped (answered -32600) and the next read; a call cancelled answers nothing;
// the input's end stops a call in flight.
func TestServeBounds(t *testing.T) {
	long := `{"jsonrpc":"2.0","id":1,"method":"tools/list","x":"` + strings.Repeat("a", MaxMessage) + `"}` + "\n"
	in := strings.NewReader(long + `{"jsonrpc":"2.0","id":2,"method":"ping"}` + "\n")
	var out bytes.Buffer
	if err := newServer(false).Serve(in, &out); err != nil {
		t.Fatal(err)
	}
	l := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(l) != 2 || !strings.Contains(l[0], "-32600") || !strings.Contains(l[1], `"id":2`) {
		t.Fatalf("%q", l)
	}

	// cancellation: a call that blocks until its context ends
	pr, pw := io.Pipe()
	s := newServer(true)
	started := make(chan struct{})
	s.Call = func(ctx context.Context, c *iskra.Ctx, line []string) int {
		close(started)
		<-ctx.Done()
		return 1
	}
	var o syncBuf
	done := make(chan error)
	go func() { done <- s.Serve(pr, &o) }()
	io.WriteString(pw, `{"jsonrpc":"2.0","id":"c1","method":"tools/call","params":{"name":"ls",`+meta+`}}`+"\n")
	<-started
	io.WriteString(pw, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"c1"}}`+"\n")
	io.WriteString(pw, `{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{`+meta+`}}`+"\n")
	pw.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := o.String(); strings.Contains(got, `"c1"`) || !strings.Contains(got, `"id":3`) {
		t.Fatalf("after a cancel: %s", got)
	}

	// a timeout answers, as a failed call
	s = newServer(true)
	s.Timeout = 20 * time.Millisecond
	s.Call = func(ctx context.Context, c *iskra.Ctx, line []string) int { <-ctx.Done(); return -1 }
	o = syncBuf{}
	if err := s.Serve(strings.NewReader(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"ls",`+meta+`}}`+"\n"+
		`{"jsonrpc":"2.0","id":5,"method":"tools/list","params":{`+meta+`}}`+"\n"), &o); err != nil {
		t.Fatal(err)
	}
	if got := o.String(); !strings.Contains(got, `"id":4`) || !strings.Contains(got, `exit -1`) || !strings.Contains(got, `"id":5`) {
		t.Fatalf("a timeout: %s", got)
	}
}

// A line exactly past MaxMessage whose newline comes after a refill does not swallow the next.
func TestLongLineThenMessage(t *testing.T) {
	in := strings.Repeat("a", MaxMessage+1) + "\n" + `{"jsonrpc":"2.0","id":7,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}` + "\n"
	var out bytes.Buffer
	if err := newServer(false).Serve(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	if l := strings.Split(strings.TrimSpace(out.String()), "\n"); len(l) != 2 || !strings.Contains(l[1], `"id":7`) {
		t.Fatalf("%q", l)
	}
}

// The strict reader is linear in a message's bytes: 255 keys beside a 1 MB value.
func TestStrictLinear(t *testing.T) {
	const head = `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`
	var b strings.Builder
	s := newServer(false)
	dst := make([]byte, 0, 64<<10)
	// the fastest of ten, with the keys and without: a ratio holds on a busy machine and under -race, a limit does not
	fastest := func(keys int) time.Duration {
		b.Reset()
		b.WriteString(head)
		for i := range keys {
			b.WriteString(`,"k` + strconv.Itoa(i) + `":0`)
		}
		b.WriteString(`,"big":"` + strings.Repeat("x", 1000000) + `"}}`)
		msg := []byte(b.String())
		best := time.Duration(1 << 62)
		for range 10 {
			t0 := time.Now()
			dst = s.Message(dst[:0], msg)
			best = min(best, time.Since(t0))
		}
		return best
	}
	one, many := fastest(1), fastest(250)
	t.Logf("%v a message, %v with 250 keys", one, many)
	if many > 4*one { // a value scanned again for each key: 250 times
		t.Fatalf("%v a message, %v with 250 keys more", one, many)
	}
	if !bytes.Contains(dst, []byte(`"tools"`)) {
		t.Fatalf("%s", dst)
	}
	// 255 keys of one length sharing a 4 KiB prefix (pairwise compares of the whole key)
	b.Reset()
	b.WriteString(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`)
	prefix := strings.Repeat("k", 4096)
	for i := 0; i < 250; i++ {
		b.WriteString(`,"` + prefix + strconv.Itoa(1000+i) + `":0`)
	}
	b.WriteString(`}}`)
	dst = s.Message(dst[:0], []byte(b.String()))
	if !bytes.Contains(dst, []byte(`-32602`)) { // params refused at the first key past maxKey, none compared
		t.Fatalf("%s", dst)
	}
}

// While a call runs, a ping and a list are answered, and a cancel read after them still stops it.
func TestServeAnswersDuringCall(t *testing.T) {
	pr, pw := io.Pipe()
	s := newServer(true)
	started := make(chan struct{})
	s.Call = func(ctx context.Context, c *iskra.Ctx, line []string) int {
		close(started)
		<-ctx.Done()
		return 1
	}
	o := &lockedBuf{}
	done := make(chan error)
	go func() { done <- s.Serve(pr, o) }()
	io.WriteString(pw, `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`+"\n")
	io.WriteString(pw, `{"jsonrpc":"2.0","id":"c1","method":"tools/call","params":{"name":"ls"}}`+"\n")
	<-started
	io.WriteString(pw, `{"jsonrpc":"2.0","id":2,"method":"ping"}`+"\n")
	io.WriteString(pw, `{"jsonrpc":"2.0","id":3,"method":"tools/list"}`+"\n")
	for !strings.Contains(o.String(), `"id":3`) {
		time.Sleep(time.Millisecond)
	}
	io.WriteString(pw, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"c1"}}`+"\n")
	pw.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := o.String(); !strings.Contains(got, `"id":2,"result":{}`) || strings.Contains(got, `"c1"`) {
		t.Fatalf("%s", got)
	}
}

const meta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`

// Calls sent together are held, not waited for: a cancel for the running one and for a held one are
// both read while the first runs.
func TestServeQueue(t *testing.T) {
	pr, pw := io.Pipe()
	s := newServer(true)
	started := make(chan string, 8)
	s.Call = func(ctx context.Context, c *iskra.Ctx, line []string) int {
		started <- strings.TrimPrefix(line[len(line)-1], "--dir=")
		<-ctx.Done()
		return 1
	}
	s.Timeout = 2 * time.Second
	o := &lockedBuf{}
	done := make(chan error)
	go func() { done <- s.Serve(pr, o) }()
	call := func(id, dir string) {
		io.WriteString(pw, `{"jsonrpc":"2.0","id":"`+id+`","method":"tools/call","params":{"name":"ls","arguments":{"dir":"`+dir+`"},`+meta+`}}`+"\n")
	}
	call("a", "1")
	if d := <-started; d != "1" {
		t.Fatal(d)
	}
	for i := 2; i <= 4; i++ { // b-d held
		call(string(rune('a'+i-1)), strconv.Itoa(i))
	}
	io.WriteString(pw, `{"jsonrpc":"2.0","id":"p","method":"tools/list","params":{`+meta+`}}`+"\n")
	for !strings.Contains(o.String(), `"id":"p"`) { // answered while a runs
		time.Sleep(time.Millisecond)
	}
	io.WriteString(pw, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"b"}}`+"\n")
	io.WriteString(pw, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"a"}}`+"\n")
	if d := <-started; d != "3" { // a stopped at once (not its 2 s), b dropped: c next
		t.Fatalf("next ran %s", d)
	}
	io.WriteString(pw, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"c"}}`+"\n")
	io.WriteString(pw, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"d"}}`+"\n")
	pw.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	got := o.String()
	for _, id := range []string{`"a"`, `"b"`, `"c"`, `"d"`} {
		if strings.Contains(got, `"id":`+id) {
			t.Errorf("a cancelled call answered: %s", got)
		}
	}
	if len(started) != 0 && len(started) != 1 { // d may have started before its cancel
		t.Fatalf("%d more ran", len(started))
	}
}

// Halt (called by a program's signal handler) returns while a write is blocked on a client that reads nothing.
func TestHaltWhileWriteBlocked(t *testing.T) {
	pr, pw := io.Pipe()
	s := newServer(false)
	stuck := &blockingWriter{in: make(chan struct{})}
	done := make(chan error)
	go func() { done <- s.Serve(pr, stuck) }()
	go io.WriteString(pw, `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{`+meta+`}}`+"\n")
	<-stuck.in
	halted := make(chan struct{})
	go func() { s.Halt(); close(halted) }()
	select {
	case <-halted:
	case <-time.After(2 * time.Second):
		t.Fatal("Halt blocked behind a write")
	}
}

// Follow-up (a): with maxQueue calls read, a ninth is answered busy at once and a cancel read after it still stops
// the running call: the reader never waits for a slot.
func TestServeFullQueue(t *testing.T) {
	pr, pw := io.Pipe()
	s := newServer(true)
	started := make(chan string, 16)
	s.Call = func(ctx context.Context, c *iskra.Ctx, line []string) int {
		started <- strings.TrimPrefix(line[len(line)-1], "--dir=")
		<-ctx.Done()
		return 1
	}
	s.Timeout = 20 * time.Second
	o := &lockedBuf{}
	done := make(chan error)
	go func() { done <- s.Serve(pr, o) }()
	for i := 1; i <= maxQueue+1; i++ {
		io.WriteString(pw, `{"jsonrpc":"2.0","id":"c`+strconv.Itoa(i)+`","method":"tools/call","params":{"name":"ls","arguments":{"dir":"`+strconv.Itoa(i)+`"},`+meta+`}}`+"\n")
	}
	if d := <-started; d != "1" {
		t.Fatal(d)
	}
	for t0 := time.Now(); !strings.Contains(o.String(), `"id":"c9"`); time.Sleep(time.Millisecond) {
		if time.Since(t0) > 2*time.Second {
			t.Fatal("the ninth call not answered")
		}
	}
	if !strings.Contains(o.String(), "mcp.busy") {
		t.Fatalf("%s", o.String())
	}
	t0 := time.Now()
	for i := 1; i <= maxQueue; i++ {
		io.WriteString(pw, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"c`+strconv.Itoa(i)+`"}}`+"\n")
	}
	pw.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if d := time.Since(t0); d > 5*time.Second {
		t.Fatalf("the cancels waited %v", d)
	}
}

type blockingWriter struct{ in chan struct{} }

func (b *blockingWriter) Write(p []byte) (int, error) { close(b.in); select {} }

type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}
func (l *lockedBuf) String() string { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

type syncBuf struct {
	b bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { return s.b.Write(p) }
func (s *syncBuf) String() string              { return s.b.String() }

// The reader holds the strict rules: a key twice or escaped, a lone surrogate, bad UTF-8, too deep.
func TestStrictJSON(t *testing.T) {
	bad := []string{
		`{"jsonrpc":"2.0","jsonrpc":"2.0","id":1,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":1,"m\u0065thod":"ping"}`,
		`{"jsonrpc":"2.0","id":1,"method":"ping","params":{"a":"\ud800"}}`,
		"{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\",\"params\":{\"a\":\"\xff\"}}",
		`{"jsonrpc":"2.0","id":1,"method":"ping","params":{"a":` + strings.Repeat("[", 40) + strings.Repeat("]", 40) + `}}`,
		`{"jsonrpc":"2.0","id":1.5,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":null,"method":"ping"}`,
		`[{"jsonrpc":"2.0","id":1,"method":"ping"}]`,
		`{"jsonrpc":"2.0","id":01,"method":"ping"}`,
	}
	s := newServer(false)
	s.Message(nil, []byte(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`))
	for _, b := range bad {
		r := s.Message(nil, []byte(b))
		if !bytes.Contains(r, []byte(`"error"`)) || bytes.Contains(r, []byte(`"result"`)) {
			t.Errorf("%s: %s", b, r)
		}
	}
	if r := s.Message(nil, []byte(`{"jsonrpc":"2.0","id":1,"method":"ping","params":{"a":"😀 é"}}`)); !bytes.Contains(r, []byte(`"result":{}`)) {
		t.Errorf("a valid pair: %s", r)
	}
}

// The answers that run nothing allocate nothing (discover, both lists, ping, initialize, the errors).
func TestMCPZeroAlloc(t *testing.T) {
	meta := `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{},"io.modelcontextprotocol/clientInfo":{"name":"c","version":"1"}}`
	msgs := []string{
		`{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{` + meta + `}}`,
		`{"jsonrpc":"2.0","id":"a","method":"tools/list","params":{` + meta + `}}`,
		`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"c","version":"1"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":5,"method":"resources/list","params":{` + meta + `}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"nope",` + meta + `}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2099-01-01","io.modelcontextprotocol/clientCapabilities":{}}}}`,
		`{"jsonrpc":"2.0","id":8,`,
	}
	s := newServer(true)
	dst := make([]byte, 0, 64<<10)
	for _, m := range msgs {
		b := []byte(m)
		if n := allocs.In(100, func() { dst = s.Message(dst[:0], b) }); n != 0 {
			t.Errorf("%s: %v allocs", m, n)
		}
	}
}

func BenchmarkMCPList(b *testing.B) {
	s := newServer(true)
	msg := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{},"io.modelcontextprotocol/clientInfo":{"name":"claude-code","version":"2.1.0"}}}}`)
	dst := make([]byte, 0, 64<<10)
	b.ReportAllocs()
	b.SetBytes(int64(len(msg)))
	for b.Loop() {
		dst = s.Message(dst[:0], msg)
	}
}

func BenchmarkMCPDiscover(b *testing.B) {
	s := newServer(true)
	msg := []byte(`{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{"extensions":{"io.modelcontextprotocol/ui":{"mimeTypes":["text/html;profile=mcp-app"]}}},"io.modelcontextprotocol/clientInfo":{"name":"claude-code","version":"2.1.0"}}}}`)
	dst := make([]byte, 0, 64<<10)
	b.ReportAllocs()
	b.SetBytes(int64(len(msg)))
	for b.Loop() {
		dst = s.Message(dst[:0], msg)
	}
}

// FuzzRPC: any bytes as the client's stream, through Serve (the line reader, the strict reader, every method, the
// calls on the demo table, in-process). Every answer is one line of valid JSON-RPC; no write runs on a read-only
// server; no destructive command runs without a token, nor one that is no tool.
func FuzzRPC(f *testing.F) {
	for _, name := range []string{"mcp-modern", "mcp-legacy", "mcp-refused"} {
		raw, err := os.ReadFile(filepath.Join("testdata", name+".txt"))
		if err != nil {
			f.Fatal(err)
		}
		var all []byte
		for _, l := range strings.Split(string(raw), "\n") {
			if strings.HasPrefix(l, "> ") {
				f.Add(true, []byte(l[2:]+"\n"))
				all = append(all, l[2:]+"\n"...)
			}
		}
		f.Add(true, all)
		f.Add(false, all)
	}
	f.Fuzz(func(t *testing.T, write bool, in []byte) {
		ran = nil
		s := newServer(write)
		var out bytes.Buffer
		if err := s.Serve(bytes.NewReader(in), &out); err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(&out)
		sc.Buffer(nil, 8<<20)
		for sc.Scan() {
			l := sc.Bytes()
			var r struct {
				JSONRPC string          `json:"jsonrpc"`
				ID      json.RawMessage `json:"id"`
				Result  json.RawMessage `json:"result"`
				Error   *struct {
					Code    int    `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			}
			if err := json.Unmarshal(l, &r); err != nil || r.JSONRPC != "2.0" || r.ID == nil && r.Error == nil ||
				string(r.ID) == "null" || (r.Result == nil) == (r.Error == nil) {
				t.Fatalf("not an answer: %q (%v)", l, err)
			}
		}
		if sc.Err() != nil {
			t.Fatal(sc.Err())
		}
		for _, l := range ran {
			w := strings.Fields(l)
			if len(w) == 0 {
				t.Fatalf("an empty line ran")
			}
			switch w[0] {
			case "wipe", "approve":
				t.Fatalf("no tool ran: %q", l)
			case "rm":
				if !write || !strings.Contains(l, "--plan-token=") {
					t.Fatalf("a destructive line without its token, or read-only: %q", l)
				}
			case "gl":
				if strings.Contains(l, "--force") {
					t.Fatalf("a NoTool flag through a by-place list: %q", l)
				}
			case "put", "down", "pin":
				if !write {
					t.Fatalf("a write on a read-only server: %q", l)
				}
			}
		}
	})
}
