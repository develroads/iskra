package agent

import (
	"strconv"

	"github.com/develroads/iskra"
)

// walk calls fn for every visible command below root (root itself when it runs), depth first in the table's order
// (the JSON table's), with c standing at it.
func walk(root *iskra.Cmd, fn func(c *iskra.Ctx)) {
	var c iskra.Ctx
	c.Root, c.Path[0], c.Depth, c.Cmd = root, root, 1, root
	walkAt(&c, fn)
}

func walkAt(c *iskra.Ctx, fn func(c *iskra.Ctx)) {
	cmd := c.Cmd
	if cmd.Hidden {
		return
	}
	fn(c)
	if c.Depth == iskra.MaxDepth {
		return
	}
	for _, s := range cmd.Subs {
		c.Path[c.Depth] = s
		c.Depth++
		c.Cmd = s
		walkAt(c, fn)
		c.Depth--
		c.Cmd = cmd
	}
}

// toolSkip: a tool runs on the json rung and never asks, so the ladder's own flags are not its inputs; nor is a
// flag whose answer has no end (NoTool: logs --follow).
func toolSkip(f *iskra.Flag) bool {
	return f.Role == iskra.RoleJSON || f.Role == iskra.RolePlain || f.Role == iskra.RoleNoInput || f.NoTool
}

// input says whether flag f of c's path, at level d, is a tool's input (a property of its inputSchema: AppendSchema's
// choice, less toolSkip's).
func input(c *iskra.Ctx, d int, f *iskra.Flag) bool {
	return !(f.Hidden || f.Refuse || f.Secret || d != c.Depth-1 && !f.Inherit || toolSkip(f))
}

// ToolName is c's command as an MCP tool's name: its path after the program's, the words joined by '_'
// ("volume_rm").
func ToolName(b []byte, c *iskra.Ctx) []byte {
	for d := 1; d < c.Depth; d++ {
		if d > 1 {
			b = append(b, '_')
		}
		b = append(b, c.Path[d].Name...)
	}
	return b
}

// Tool says whether c's command is an MCP tool: it runs,
// is visible, declares its effect and is not NoTool; then
//
//   - read-only (write false): a read, and not a command the program prepares for a person (what prepares says
//     yes to);
//   - with write (`--allow write`): a read or a write; a destructive command only when the program prepares it (its
//     call ends in a record a person approves) or it takes a plan token (RoleToken: the token its --plan printed,
//     without which the server refuses the call). A destructive command with neither is no tool at all.
func Tool(c *iskra.Ctx, write bool, prepares func(*iskra.Cmd) bool) bool {
	cmd := c.Cmd
	if cmd.Run == nil || cmd.NoTool || c.Depth < 2 || cmd.Effect == iskra.Undeclared {
		return false
	}
	prepared := prepares != nil && prepares(cmd)
	switch {
	case !write:
		return cmd.Effect == iskra.Read && !prepared
	case cmd.Effect == iskra.Destructive:
		return prepared || takesToken(c)
	}
	return true
}

// takesToken: a flag of role RoleToken is among c's command's inputs.
func takesToken(c *iskra.Ctx) bool {
	for d := c.Depth - 1; d >= 0; d-- {
		fl := c.Path[d].Flags
		for i := range fl {
			if f := &fl[i]; f.Role == iskra.RoleToken && input(c, d, f) {
				return true
			}
		}
	}
	return false
}

// AppendTools appends the table as an MCP tools/list result (Tool's commands, write and prepares as Tool takes them;
// the Server serves it): `{"tools":[...]}`, each tool its name, description (the
// help, then the long help), inputSchema (the command's flags and arguments, without --json, --plain, --no-input and
// NoTool flags: a tool runs on the json rung and never asks), outputSchema (Output, when declared) and annotations
// from the Effect. Byte-stable: the table's order.
func AppendTools(b []byte, root *iskra.Cmd, write bool, prepares func(*iskra.Cmd) bool) []byte {
	b = append(b, `{"tools":[`...)
	first := true
	walk(root, func(c *iskra.Ctx) {
		if !Tool(c, write, prepares) {
			return
		}
		if !first {
			b = append(b, ',')
		}
		first = false
		cmd := c.Cmd
		var tmp [128]byte
		b = append(b, `{"name":`...)
		b = appendQB(b, ToolName(tmp[:0], c))
		b = append(b, `,"description":`...)
		d := cmd.Help
		if cmd.Long != "" {
			d += "\n\n" + cmd.Long
		}
		b = iskra.AppendJSONString(b, d)
		b = append(b, `,"inputSchema":`...)
		b = iskra.AppendSchema(b, c, toolSkip)
		if cmd.Output != "" {
			b = append(b, `,"outputSchema":`...)
			b = appendOutput(b, cmd.Output)
		}
		b = append(b, `,"annotations":{"readOnlyHint":`...)
		b = strconv.AppendBool(b, cmd.Effect == iskra.Read)
		b = append(b, `,"destructiveHint":`...)
		b = strconv.AppendBool(b, cmd.Effect == iskra.Destructive)
		b = append(b, `}}`...)
	})
	return append(b, "]}\n"...)
}

// appendOutput appends an Output schema as a tool's outputSchema: MCP 2025-11-25 holds one to a top-level
// `"type":"object"` (its Tool), so a schema without a top-level type (a oneOf of objects: the lint holds every Output
// to objects) gets it first.
func appendOutput(b []byte, out string) []byte {
	o := []byte(out)
	i := ws(o, 0)
	e := jvalue(o, i, 0)
	if e < 0 || o[i] != '{' || field(o, span{i, e}, "type").ok() {
		return append(b, out...)
	}
	b = append(b, `{"type":"object"`...)
	if j := ws(o, i+1); j < e && o[j] != '}' {
		b = append(b, ',')
	}
	return append(b, out[i+1:]...)
}

// kdlQ appends s as a KDL string: quotes and backslashes escaped, \n, \r, \t, and every other control byte as
// \u{..}.
func kdlQ(b []byte, s string) []byte {
	const hx = "0123456789abcdef"
	b = append(b, '"')
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch == '"' || ch == '\\':
			b = append(b, '\\', ch)
		case ch == '\n':
			b = append(b, '\\', 'n')
		case ch == '\r':
			b = append(b, '\\', 'r')
		case ch == '\t':
			b = append(b, '\\', 't')
		case ch < 0x20 || ch == 0x7f:
			b = append(b, '\\', 'u', '{', hx[ch>>4], hx[ch&15], '}')
		default:
			b = append(b, ch)
		}
	}
	return append(b, '"')
}

func indent(b []byte, n int) []byte {
	for ; n > 0; n-- {
		b = append(b, "    "...)
	}
	return b
}

// AppendUsageSpec appends the table as a `usage` spec (KDL v2, jdx/usage's format: usage.jdx.dev/spec): the
// program's name, its root's flags, and each visible command a `cmd` node with its flags (`global=#true` for a
// group's inherited ones), arguments (`<a>` required, `[a]` optional, `var=#true` for the last variadic one) and
// sub-commands. Hidden commands and flags, and flags named only to be refused, are left out, as in every reader.
func AppendUsageSpec(b []byte, root *iskra.Cmd, version string) []byte {
	b = append(b, "// "...)
	b = append(b, root.Name...)
	b = append(b, "'s command line as a usage spec (iskra/agent.AppendUsageSpec, from the command table)\n"...)
	b = append(b, "name "...)
	b = kdlQ(b, root.Name)
	b = append(b, "\nbin "...)
	b = kdlQ(b, root.Name)
	if version != "" {
		b = append(b, "\nversion "...)
		b = kdlQ(b, version)
	}
	b = append(b, "\nabout "...)
	b = kdlQ(b, root.Help)
	b = append(b, '\n')
	if root.Long != "" {
		b = append(b, "long_about "...)
		b = kdlQ(b, root.Long)
		b = append(b, '\n')
	}
	b = usageBody(b, root, 0)
	return b
}

func usageBody(b []byte, cmd *iskra.Cmd, depth int) []byte {
	for i := range cmd.Flags {
		f := &cmd.Flags[i]
		if f.Hidden || f.Refuse {
			continue
		}
		b = indent(b, depth)
		b = append(b, "flag "...)
		var t [128]byte
		w := t[:0]
		if f.Short != 0 {
			w = append(w, '-', f.Short, ' ')
		}
		w = append(w, "--"...)
		w = append(w, f.Name...)
		if f.Bool == nil && !f.Switch {
			w = append(w, " <"...)
			w = append(w, valueName(f)...)
			w = append(w, '>')
		}
		b = kdlQ(b, string(w))
		b = append(b, " help="...)
		b = kdlQ(b, f.Help)
		if f.Need {
			b = append(b, " required=#true"...)
		}
		if f.Inherit {
			b = append(b, " global=#true"...)
		}
		if f.List != nil {
			b = append(b, " var=#true"...)
		}
		if f.Default != "" && !f.Secret && f.Bool == nil {
			b = append(b, " default="...)
			b = kdlQ(b, f.Default)
		}
		if len(f.Enum) > 0 {
			b = append(b, " {\n"...)
			b = indent(b, depth+1)
			b = append(b, "choices"...)
			for _, e := range f.Enum {
				b = append(b, ' ')
				b = kdlQ(b, e)
			}
			b = append(b, '\n')
			b = indent(b, depth)
			b = append(b, '}')
		}
		b = append(b, '\n')
	}
	for i := range cmd.Args {
		a := &cmd.Args[i]
		b = indent(b, depth)
		b = append(b, "arg "...)
		var t [80]byte
		w := t[:0]
		if a.Optional {
			w = append(w, '[')
		} else {
			w = append(w, '<')
		}
		w = append(w, a.Name...)
		if a.Optional {
			w = append(w, ']')
		} else {
			w = append(w, '>')
		}
		b = kdlQ(b, string(w))
		b = append(b, " help="...)
		b = kdlQ(b, a.Help)
		if a.Optional {
			b = append(b, " required=#false"...)
		}
		if a.List != nil {
			b = append(b, " var=#true var_max="...)
			b = strconv.AppendInt(b, int64(cap(*a.List)), 10)
		}
		if len(a.Enum) > 0 {
			b = append(b, " {\n"...)
			b = indent(b, depth+1)
			b = append(b, "choices"...)
			for _, e := range a.Enum {
				b = append(b, ' ')
				b = kdlQ(b, e)
			}
			b = append(b, '\n')
			b = indent(b, depth)
			b = append(b, '}')
		}
		b = append(b, '\n')
	}
	for _, s := range cmd.Subs {
		if s.Hidden {
			continue
		}
		b = indent(b, depth)
		b = append(b, "cmd "...)
		b = kdlQ(b, s.Name)
		b = append(b, " help="...)
		b = kdlQ(b, s.Help)
		if s.Run == nil && len(s.Subs) > 0 {
			b = append(b, " subcommand_required=#true"...)
		}
		b = append(b, " {\n"...)
		if s.Long != "" {
			b = indent(b, depth+1)
			b = append(b, "long_help "...)
			b = kdlQ(b, s.Long)
			b = append(b, '\n')
		}
		b = usageBody(b, s, depth+1)
		b = indent(b, depth)
		b = append(b, "}\n"...)
	}
	return b
}

// valueName is a flag's value's name for usage: its placeholder without the brackets, else its name.
func valueName(f *iskra.Flag) string {
	v := f.Value
	if len(v) > 2 && v[0] == '<' && v[len(v)-1] == '>' {
		v = v[1 : len(v)-1]
	}
	ok := v != ""
	for i := 0; i < len(v) && ok; i++ {
		ch := v[i]
		ok = ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-' || ch == '_'
	}
	if !ok {
		return f.Name
	}
	return v
}
