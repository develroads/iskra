package iskra

import "io"

// Grammar is how a table reads a line (the package doc's Grammars). A command's Grammar holds for it and every command
// below it: ByPlace is never undone further down (a GNU root may hold by-place commands).
type Grammar uint8

const (
	GNU     Grammar = iota // path first; --k v, --k=v, -x, bundles, --, -h/--help
	ByPlace                // arguments by place, every flag a --word, its value always the next word
)

// Effect is what a command does to the world: the agent layer's confirms and MCP hints come from it.
type Effect uint8

const (
	Undeclared  Effect = iota // the lint refuses it on a command that runs
	Read                      // reads only: may be called freely
	Write                     // changes something
	Destructive               // removes something that cannot be had back
)

// Limits: a Ctx's fixed arrays. A table past them fails the lint. The words of a List argument have their own room, its capacity.
const (
	MaxDepth = 6   // the root and five levels of sub-commands
	MaxFlags = 128 // a command's own flags
	MaxPos   = 32  // a command's own arguments
)

// Flag is one flag of a command. Bind at most one of Bool, Str, Int, List.
type Flag struct {
	Name  string // the long name, without the dashes: "host"
	Help  string // one line
	Value string // the value's placeholder in help: "<server>"

	Bool *bool
	Str  *string
	Int  *int64
	List *[]string // repeated; its capacity is its room (one more is refused: TooMany)

	Short   byte // GNU: the short letter ('f' for -f), 0 none (beside the bools: no padding)
	Switch  bool // with no binding: takes no value (a by-place switch taken and ignored)
	Refuse  bool // named only to be refused: Why says why (a flag of other commands, by place)
	Once    bool // given twice is refused (Repeated)
	Need    bool // required: a line without it is refused (MissingFlag)
	Inherit bool // GNU: a group's flag its descendants take too
	Hidden  bool // parsed, not shown in help, completion or the JSON table
	Secret  bool // its value is a secret: never a default shown, never an MCP tool input
	NoTool  bool // never an MCP tool input: a flag whose answer has no end (logs --follow)
	Role    Role // what the flag means to the mode ladder and the effects (--json, --plain, --yes ...), 0 nothing

	Default string   // the bound variable's value before the line ("true" for a Bool); help shows it
	Enum    []string // the values it takes, checked and completed
	Min     int64    // Int: the range, when Min or Max is not 0
	Max     int64
	MaxLen  int               // a value's length at most, 0 no limit
	Check   func(string) bool // the raw value's own check (a name's syntax, an absolute path)
	Why     string            // what a refused value (or a Refuse flag) is told: the whole sentence

	Complete Completer // its live values for the shell (hosts, services); Enum's are completed without one
}

// Completer appends the candidates for a value being typed (prefix: what is typed so far), a line each,
// `value<TAB>description` or `value`, and gives the answer's directive (CompNoFileComp, CompNoSpace for a candidate
// the user goes on typing, CompDefault to leave the shell its files). It reads what it needs (a directory, a file)
// and nothing else: never a socket, never a key (each binary holds its completers to that by a test). p.Value is what
// the partial line gave another flag (--dir).
type Completer func(p Partial, b []byte, prefix string) ([]byte, int)

// Arg is a positional argument.
type Arg struct {
	Name     string // "server": help shows <server>
	Help     string
	Str      *string
	List     *[]string // the last Arg only: every remaining word (its capacity its room)
	Optional bool
	Check    func(string) bool
	Why      string    // what a refused value is told
	Enum     []string  // the values it takes, checked and completed
	Complete Completer // its live values for the shell
}

// Fault is an error's code as data: its name ("101", "usage.confirm"), what it means, and whether the same line may
// succeed when run again (a link that dropped, a host busy).
type Fault struct {
	Code      string
	Means     string
	Retryable bool
}

// Role is what a flag means to the mode ladder and the effects: the toolkit reads the line's answer
// through Ctx.Has and Ctx.Mode, whichever command's flag (a root's before the command's word, or the command's own)
// gave it.
type Role uint8

const (
	NoRole      Role = iota
	RoleJSON         // --json: the json rung (one JSON value, or an NDJSON stream)
	RolePlain        // --plain: the plain rung
	RoleNoInput      // --no-input: never ask; a question refuses (exit 2), naming the flag that answers it
	RoleYes          // --yes: the answer to a write's confirm
	RolePlan         // --plan (or --dry-run): show what would change, change nothing
	RoleToken        // --plan-token: what a --plan run printed, for a destructive command run by an agent
)

// Mode is a line's rung of the mode ladder: Plain (the zero value: no byte 0x1B, nothing
// redrawn), Rich (a terminal), JSON (--json or an MCP call: data only on stdout).
type Mode uint8

const (
	Plain Mode = iota
	Rich
	JSON
)

var modeName = [...]string{Plain: "plain", Rich: "rich", JSON: "json"}

func (m Mode) String() string { return modeName[m%3] }

// Exit is one of a command's exit codes and what it means.
type Exit struct {
	Code  int
	Means string
}

// Example is a line help prints and the lint parses: the words after the program's name, space-separated.
type Example struct {
	Line string
	Help string
}

// Cmd is a command or a group of them.
type Cmd struct {
	Name string
	Help string // one line
	Long string // help's paragraphs (lines of at most 100 columns)
	// Term is what only a person at a terminal meets (a full screen's keys and ways): help, the man page and the
	// Markdown show it after Long; an agent's readers (the JSON table, the tool list, the usage spec) leave it out
	Term    string
	Usage   string // the synopsis after the path, when the table's own is not the whole story
	Grammar Grammar
	Effect  Effect
	Hidden  bool
	NoTool  bool // never an MCP tool (a person's command: an approval), whatever its effect

	// Output is the JSON Schema of what the command prints under --json (one JSON value), and Events, when it streams,
	// of each NDJSON line after the version record (the last line is then Output's value). JSON Schema text, written
	// whole; the JSON table and the tool list carry them.
	Output string
	Events string
	// Faults (the root's) are the codes the program's errors carry beyond iskra's usage.* ones: the JSON table lists
	// them all, so an agent reads a code as data (what it means, whether a retry may help).
	Faults []Fault

	Flags []Flag
	Args  []Arg
	Subs  []*Cmd
	Run   func(*Ctx) int

	// Pick (ByPlace) finds the sub-command in the rest of the line: its index in Subs (-1 none) and the index of a word
	// to take out of the line (-1 none; the word is Ctx.Word). With -1 for the sub-command the rest is parsed with
	// this command's flags and then refused (NoCommand, or UnknownCommand when a word was taken). A command a Pick
	// chose may have a Pick of its own and no Subs (a picked leaf: `tunnel <sub>`): it sees the same line and only
	// takes one more word out (sub ignored), which is then Ctx.Word.
	Pick func(args []string) (sub, word int)
	// OnError writes a refused line's text the binary's own way and gives the exit code (the nearest on the path).
	OnError func(*Ctx) int

	Exits    []Exit
	Examples []Example
}

// Code is what a parse ended with.
type Code uint8

const (
	OK             Code = iota
	Help                // -h or --help: help asked, nothing run
	NoCommand           // a group that does not run itself, and no sub-command named
	UnknownCommand      // a word that is no sub-command
	UnknownFlag         // a flag the command does not have
	NoValue             // a flag that takes a value, at the end of the line
	BadValue            // a value its checks refuse
	Refused             // a flag named only to be refused
	Repeated            // a Once flag given again
	TooMany             // a List's room exhausted
	MissingFlag         // a Need flag not given
	MissingArg          // a required Arg not given
	BadArg              // an Arg's value its check refuses
	ExtraArg            // a positional word the command has no room for
)

// Error is a refused line, as data: the renderers (AppendError, AppendErrorJSON, a binary's OnError) read it.
type Error struct {
	Code  Code
	At    string // the word the parse stopped at (a short flag: its letter, Short set)
	V     string // the refused value, when there is one
	Flag  *Flag  // the flag it is about; of an UnknownFlag, the one whose name was given after one dash (-host)
	Arg   *Arg
	Short bool
}

// Ctx is a line: the parse's result and the run's context. Caller-owned, fixed-size, reused line after line.
type Ctx struct {
	// The run's streams. Main sees to it that a handler, and an OnError, finds none of them nil: In is os.Stdin and Out
	// os.Stdout where they are not set, ErrOut os.Stderr beside that os.Stdout, else Out.
	In     io.Reader
	Out    io.Writer // help, a legacy usage line
	ErrOut io.Writer // where an error goes

	Root  *Cmd
	Cmd   *Cmd           // the command the line names, or where the parse stopped
	Path  [MaxDepth]*Cmd // the root first
	Depth int
	Pos   [MaxPos]string // the arguments' words, in order (bound to Args as well); a List's are in the List alone
	NPos  int
	Word  string // the word the deepest Pick took out of the line ("" none)
	Err   Error

	// How the line was started (the mode ladder's facts, set by the program before Main: iskra/agent.Detect). A command reads Mode, Has and CanAsk, never "is this a terminal".
	Env   Mode // the environment's rung: Rich on a terminal, Plain otherwise (NO_COLOR, CI, TERM=dumb, ACCESSIBLE ...)
	Color bool // colour may be used on the Rich rung (NO_COLOR unset)
	InTTY bool // a prompt can reach a person: the input and the prompt's output are a terminal
	Agent bool // started by an MCP call: the json rung, never a prompt

	args    []string
	byPlace bool // a command on the path so far reads by place
	skip    int  // the index of the first Pick's word, -1 none
	skip2   int  // a picked leaf's word, -1 none
	picked  bool // a Pick read the line: an empty word before its word is no word
	from    int  // where the flags and positionals begin
	stop    int  // the word a refused line's parse stopped at, len(args) past the last
	given   [MaxDepth][MaxFlags / 64]uint64
}

// Given says whether the line named f (a flag of a command on the path; the deepest command's when commands share
// a list of flags).
func (c *Ctx) Given(f *Flag) bool {
	for d := c.Depth - 1; d >= 0; d-- {
		fl := c.Path[d].Flags
		for i := range fl {
			if &fl[i] == f {
				return c.isGiven(d, i)
			}
		}
	}
	return false
}

// Has says whether the line gave a flag of role r on the command's path: a Bool one set true (`--json`, not
// `--json=false`), any other given.
func (c *Ctx) Has(r Role) bool {
	_, ok := c.role(r)
	return ok
}

// Value is the value the line gave a flag of role r (--plan-token's), "" none.
func (c *Ctx) Value(r Role) string {
	f, ok := c.role(r)
	if !ok || f.Str == nil {
		return ""
	}
	return *f.Str
}

func (c *Ctx) role(r Role) (*Flag, bool) {
	for d := c.Depth - 1; d >= 0; d-- {
		fl := c.Path[d].Flags
		for i := range fl {
			f := &fl[i]
			if f.Role != r || !c.isGiven(d, i) {
				continue
			}
			if f.Bool == nil || *f.Bool {
				return f, true
			}
		}
	}
	return nil, false
}

// Mode is the line's rung: JSON for an MCP call or --json, Plain for --plain, else the environment's (Env). For a line
// Parse refused, --json holds after the word the parse stopped at too.
func (c *Ctx) Mode() Mode {
	switch {
	case c.Agent || c.Err.Code == OK && c.Has(RoleJSON) || c.Err.Code != OK && c.asksJSON():
		return JSON
	case c.Has(RolePlain):
		return Plain
	}
	return c.Env
}

// CanAsk says whether a prompt may be shown: a terminal to ask on, not the json rung, not --no-input.
func (c *Ctx) CanAsk() bool {
	return c.InTTY && !c.Agent && !c.Has(RoleNoInput) && c.Mode() != JSON
}

// WordAt is the index in the line of the word the first Pick took out, -1 none.
func (c *Ctx) WordAt() int { return c.skip }

// Args is the line Parse read.
func (c *Ctx) Args() []string { return c.args }

func (f *Flag) takesValue() bool { return f.Bool == nil && !f.Switch }

func (c *Ctx) isGiven(d, i int) bool { return c.given[d][i>>6]&(1<<uint(i&63)) != 0 }
