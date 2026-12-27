package iskra

import "strconv"

// TableVersion is the JSON table's version: its "iskra" key. Additive changes keep it; a reader ignores keys it does
// not know.
const TableVersion = 1

var effectName = [...]string{Undeclared: "", Read: "read", Write: "write", Destructive: "destructive"}

var grammarName = [...]string{GNU: "gnu", ByPlace: "by-place"}

var roleName = [...]string{NoRole: "", RoleJSON: "json", RolePlain: "plain", RoleNoInput: "no-input", RoleYes: "yes",
	RolePlan: "plan", RoleToken: "plan-token"}

// Name is a role's name in the JSON table ("json", "no-input"), "" none.
func (r Role) Name() string {
	if int(r) < len(roleName) {
		return roleName[r]
	}
	return ""
}

// Name is an effect's name in the JSON table ("read", "write", "destructive"), "" undeclared.
func (e Effect) Name() string { return effectName[e&3] }

// AppendJSONString appends s as a JSON string (the readers' quoting: control characters escaped, a byte that is not UTF-8 as
// U+FFFD). A program's own JSON is easier written with an Object.
func AppendJSONString(b []byte, s string) []byte { return appendQ(b, s) }

// AppendSchema appends the JSON Schema of the input of c's command (its flags, own and inherited, and arguments; a
// Secret flag never one), as the JSON table's inputSchema; a flag skip says yes to is left out too (nil: none).
func AppendSchema(b []byte, c *Ctx, skip func(*Flag) bool) []byte { return appendSchema(b, c, skip) }

// usageFaults are the codes iskra's own refusals carry (AppendErrorJSON's).
var usageFaults = [...]Fault{
	{Code: "usage.help", Means: "help was asked: nothing run"},
	{Code: "usage.no_command", Means: "a group named without one of its commands"},
	{Code: "usage.unknown_command", Means: "a word that is no command here"},
	{Code: "usage.unknown_flag", Means: "a flag the command does not have"},
	{Code: "usage.no_value", Means: "a flag that takes a value ended the line"},
	{Code: "usage.bad_value", Means: "a value its checks refuse"},
	{Code: "usage.refused", Means: "a flag named only to be refused (its message says why)"},
	{Code: "usage.repeated", Means: "a flag given once only, given again"},
	{Code: "usage.too_many", Means: "more values than the flag's or the argument's room"},
	{Code: "usage.missing_flag", Means: "a required flag not given"},
	{Code: "usage.missing_arg", Means: "a required argument not given"},
	{Code: "usage.bad_arg", Means: "an argument its check refuses"},
	{Code: "usage.extra_arg", Means: "a word the command takes no argument for"},
}

func appendFault(b []byte, f *Fault) []byte {
	b = append(b, `{"code":`...)
	b = appendQ(b, f.Code)
	b = append(b, `,"means":`...)
	b = appendQ(b, f.Means)
	b = append(b, `,"retryable":`...)
	b = strconv.AppendBool(b, f.Retryable)
	return append(b, '}')
}

func flagType(f *Flag) string {
	switch {
	case f.Bool != nil || f.Switch:
		return "boolean"
	case f.Int != nil:
		return "integer"
	case f.List != nil:
		return "array"
	}
	return "string"
}

// AppendTable appends the whole table as one JSON object: every visible command, depth first in the table's order
// (byte-stable: an MCP tool list's prompt cache hits), each with its flags, arguments, effect, exit codes, examples
// and a JSON Schema of its input (flags and arguments as properties; a Secret flag is never an input).
//
//	{"iskra":1,"name":"app","grammar":"gnu","commands":[{"path":"app up","help":...,"effect":"write",
//	"runs":true,"flags":[...],"args":[...],"exits":[...],"examples":[...],"inputSchema":{...}},...]}
func AppendTable(b []byte, root *Cmd) []byte {
	b = append(b, `{"iskra":`...)
	b = strconv.AppendInt(b, TableVersion, 10)
	b = append(b, `,"name":`...)
	b = appendQ(b, root.Name)
	b = append(b, `,"grammar":`...)
	b = appendQ(b, grammarName[root.Grammar&1])
	b = append(b, `,"faults":[`...)
	for i := range usageFaults {
		if i > 0 {
			b = append(b, ',')
		}
		b = appendFault(b, &usageFaults[i])
	}
	for i := range root.Faults {
		b = append(b, ',')
		b = appendFault(b, &root.Faults[i])
	}
	b = append(b, `],"commands":[`...)
	var c Ctx
	c.Root, c.Path[0], c.Depth, c.Cmd = root, root, 1, root
	first := true
	b = appendCmds(b, &c, &first)
	return append(b, "]}\n"...)
}

func appendCmds(b []byte, c *Ctx, first *bool) []byte {
	cmd := c.Cmd
	if !cmd.Hidden {
		if !*first {
			b = append(b, ',')
		}
		*first = false
		b = appendCmd(b, c)
	}
	if cmd.Hidden || c.Depth == MaxDepth {
		return b
	}
	for _, s := range cmd.Subs {
		c.Path[c.Depth] = s
		c.Depth++
		c.Cmd = s
		b = appendCmds(b, c, first)
		c.Depth--
		c.Cmd = cmd
	}
	return b
}

func appendCmd(b []byte, c *Ctx) []byte {
	cmd := c.Cmd
	var tmp [256]byte
	b = append(b, `{"path":`...)
	b = appendQB(b, c.AppendPath(tmp[:0]))
	b = append(b, `,"help":`...)
	b = appendQ(b, cmd.Help)
	if cmd.Long != "" {
		b = append(b, `,"long":`...)
		b = appendQ(b, cmd.Long)
	}
	b = append(b, `,"usage":`...)
	b = appendQB(b, AppendUsage(tmp[:0], c))
	if e := effectName[cmd.Effect&3]; e != "" {
		b = append(b, `,"effect":`...)
		b = appendQ(b, e)
	}
	if g := c.grammar(); g != c.Path[0].Grammar&1 { // a by-place command under a GNU root
		b = append(b, `,"grammar":`...)
		b = appendQ(b, grammarName[g])
	}
	b = append(b, `,"runs":`...)
	b = strconv.AppendBool(b, cmd.Run != nil)
	if cmd.NoTool {
		b = append(b, `,"noTool":true`...)
	}
	b = append(b, `,"flags":[`...)
	n := 0
	for d := c.Depth - 1; d >= 0; d-- {
		fl := c.Path[d].Flags
		for i := range fl {
			f := &fl[i]
			if f.Hidden || f.Refuse || d != c.Depth-1 && !f.Inherit {
				continue
			}
			if n > 0 {
				b = append(b, ',')
			}
			n++
			b = appendFlag(b, f, d != c.Depth-1)
		}
	}
	b = append(b, `],"args":[`...)
	for i := range cmd.Args {
		a := &cmd.Args[i]
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, `{"name":`...)
		b = appendQ(b, a.Name)
		b = append(b, `,"help":`...)
		b = appendQ(b, a.Help)
		b = append(b, `,"required":`...)
		b = strconv.AppendBool(b, !a.Optional)
		if a.List != nil {
			b = append(b, `,"variadic":true,"max":`...)
			b = strconv.AppendInt(b, int64(cap(*a.List)), 10)
		}
		b = appendEnum(b, a.Enum)
		b = append(b, '}')
	}
	b = append(b, `],"exits":[`...)
	for i, e := range cmd.Exits {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, `{"code":`...)
		b = strconv.AppendInt(b, int64(e.Code), 10)
		b = append(b, `,"means":`...)
		b = appendQ(b, e.Means)
		b = append(b, '}')
	}
	b = append(b, `],"examples":[`...)
	for i := range cmd.Examples {
		e := &cmd.Examples[i]
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, `{"line":`...)
		b = appendQB(b, append(append(append(tmp[:0], c.Path[0].Name...), ' '), e.Line...))
		b = append(b, `,"help":`...)
		b = appendQ(b, e.Help)
		b = append(b, '}')
	}
	b = append(b, `],"inputSchema":`...)
	b = appendSchema(b, c, nil)
	if cmd.Output != "" {
		b = append(b, `,"outputSchema":`...)
		b = append(b, cmd.Output...)
	}
	if cmd.Events != "" {
		b = append(b, `,"eventSchema":`...)
		b = append(b, cmd.Events...)
	}
	return append(b, '}')
}

func appendFlag(b []byte, f *Flag, inherited bool) []byte {
	b = append(b, `{"name":`...)
	b = appendQ(b, f.Name)
	if f.Short != 0 {
		b = append(b, `,"short":"`...)
		b = append(b, f.Short)
		b = append(b, '"')
	}
	b = append(b, `,"type":`...)
	b = appendQ(b, flagType(f))
	b = append(b, `,"help":`...)
	b = appendQ(b, f.Help)
	if f.takesValue() {
		var tmp [128]byte
		b = append(b, `,"value":`...)
		b = appendQB(b, placeholder(tmp[:0], f))
	}
	if f.Default != "" && !f.Secret {
		b = append(b, `,"default":`...)
		b = appendQ(b, f.Default)
	}
	if f.Need {
		b = append(b, `,"required":true`...)
	}
	if f.Once {
		b = append(b, `,"once":true`...)
	}
	if f.Secret {
		b = append(b, `,"secret":true`...)
	}
	if inherited {
		b = append(b, `,"inherited":true`...)
	}
	if r := f.Role.Name(); r != "" {
		b = append(b, `,"role":`...)
		b = appendQ(b, r)
	}
	return appendLimits(b, f)
}

// appendLimits appends a flag's checks as JSON Schema's words (enum, minimum, maximum, maxLength, maxItems), then
// closes the object.
func appendLimits(b []byte, f *Flag) []byte {
	b = appendEnum(b, f.Enum)
	if f.Int != nil && (f.Min != 0 || f.Max != 0) {
		b = append(b, `,"minimum":`...)
		b = strconv.AppendInt(b, f.Min, 10)
		b = append(b, `,"maximum":`...)
		b = strconv.AppendInt(b, f.Max, 10)
	}
	if f.MaxLen > 0 {
		b = append(b, `,"maxLength":`...)
		b = strconv.AppendInt(b, int64(f.MaxLen), 10)
	}
	if f.List != nil {
		b = append(b, `,"items":{"type":"string"},"maxItems":`...)
		b = strconv.AppendInt(b, int64(cap(*f.List)), 10)
	}
	return append(b, '}')
}

func appendEnum(b []byte, enum []string) []byte {
	if len(enum) == 0 {
		return b
	}
	b = append(b, `,"enum":[`...)
	for i, e := range enum {
		if i > 0 {
			b = append(b, ',')
		}
		b = appendQ(b, e)
	}
	return append(b, ']')
}

// appendSchema appends the command's input as a JSON Schema object: a property a flag (own and inherited) and an
// argument, the required ones listed.
func appendSchema(b []byte, c *Ctx, skip func(*Flag) bool) []byte {
	cmd := c.Cmd
	b = append(b, `{"type":"object","properties":{`...)
	n := 0
	for d := c.Depth - 1; d >= 0; d-- {
		fl := c.Path[d].Flags
		for i := range fl {
			f := &fl[i]
			if f.Hidden || f.Refuse || f.Secret || d != c.Depth-1 && !f.Inherit || skip != nil && skip(f) {
				continue
			}
			if n > 0 {
				b = append(b, ',')
			}
			n++
			b = appendQ(b, f.Name)
			b = append(b, `:{"type":`...)
			b = appendQ(b, flagType(f))
			b = append(b, `,"description":`...)
			b = appendQ(b, f.Help)
			b = appendLimits(b, f)
		}
	}
	for i := range cmd.Args {
		a := &cmd.Args[i]
		if n > 0 {
			b = append(b, ',')
		}
		n++
		b = appendQ(b, a.Name)
		if a.List != nil {
			b = append(b, `:{"type":"array","items":{"type":"string"},"maxItems":`...)
			b = strconv.AppendInt(b, int64(cap(*a.List)), 10)
			if !a.Optional {
				b = append(b, `,"minItems":1`...)
			}
		} else {
			b = append(b, `:{"type":"string"`...)
		}
		b = append(b, `,"description":`...)
		b = appendQ(b, a.Help)
		b = appendEnum(b, a.Enum)
		b = append(b, '}')
	}
	b = append(b, `},"required":[`...)
	n = 0
	for d := c.Depth - 1; d >= 0; d-- {
		fl := c.Path[d].Flags
		for i := range fl {
			f := &fl[i]
			if !f.Need || f.Hidden || f.Secret || d != c.Depth-1 && !f.Inherit || skip != nil && skip(f) {
				continue
			}
			if n > 0 {
				b = append(b, ',')
			}
			n++
			b = appendQ(b, f.Name)
		}
	}
	for i := range cmd.Args {
		if a := &cmd.Args[i]; !a.Optional {
			if n > 0 {
				b = append(b, ',')
			}
			n++
			b = appendQ(b, a.Name)
		}
	}
	return append(b, `],"additionalProperties":false}`...)
}
