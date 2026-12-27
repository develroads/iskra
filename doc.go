// Package iskra is a command-line toolkit whose command table is link-time data: one table that the parser, the
// help, the completion lookup and the shells' stubs, the man page and Markdown, the JSON command table and the
// table's lint all read. It imports the standard library only. What asks and draws is in the packages below it: term, draw
// and ui; what agents and scripts read is in agent.
//
// # The table
//
// A program writes its commands once, as package-level composite literals. Flags bind by pointer to its own
// variables, so the compiler lays the whole table out as static data: no init code, no registration, no reflection.
//
//	var up = struct {
//		Host   string
//		Lanes  int64
//		Images []string // --image, repeated
//		Plan   bool
//		Stack  string   // the positional argument
//	}{Images: []string{15: ""}} // the list's room, 16: its capacity, never grown
//
//	var Up = iskra.Cmd{
//		Name: "up", Help: "deploy a stack to a pinned host", Effect: iskra.Write,
//		Flags: []iskra.Flag{
//			{Name: "host", Str: &up.Host, Value: "<server>", Help: "the pinned host", Need: true},
//			{Name: "lanes", Int: &up.Lanes, Min: 0, Max: 3, Default: "0", Value: "<0-3>", Help: "transfer lanes"},
//			{Name: "image", List: &up.Images, Value: "<svc>=<tar>", Help: "a service's image"},
//			{Name: "plan", Bool: &up.Plan, Help: "show what would change, change nothing"},
//		},
//		Args:  []iskra.Arg{{Name: "stack", Str: &up.Stack, Optional: true, Help: "the Compose file"}},
//		Exits: []iskra.Exit{{0, "deployed"}, {1, "failed (said)"}, {2, "usage"}},
//		Run:   runUp, // func(*iskra.Ctx) int
//	}
//
// What the compiler can lay out statically, and what it cannot (Go 1.27): composite
// literals, slice literals (`[]string{15: ""}`, a list's room: a parse empties it and appends up to its capacity),
// addresses of package variables (`&up.Host`, `&Up` in a group's Subs), and a package slice variable named whole
// (`Flags: sharedFlags`, several commands sharing one list). Not static: a slice of an array variable (`arr[:]`,
// `arr[:0]`) and a variable of another package copied by value: each costs init code. A handler must not refer to its
// own table (an initialization cycle).
//
// A Flag binds exactly one of Bool, Str, Int or List (a repeated flag), or none: then it is a string flag whose value
// is dropped (one taken and ignored), or with Switch a flag that takes no value. Checked at the parse, in
// this order: Refuse (the flag is named only to be refused, with Why), Once (given twice: refused), MaxLen, Enum, an
// Int's whole number and its Min..Max (when either is set), Check (a function over the raw value). A refused value is
// told Why when the flag has one. Need makes a flag required. Default is what a parse resets the bound variable to
// (and what help shows); Parse resets the bound variables of every command it enters, so a process (or a test, or an
// MCP server) can parse line after line.
//
// An Arg is a positional argument: Str, or List for the last one (variadic). Optional args come after required ones.
//
// Subs makes a command a group. A group with Run runs when no sub-command is named. Flags marked Inherit are a
// group's flags that its descendants take too (--dir, --json). Hidden commands and flags parse but are not shown.
//
// Effect (Read, Write, Destructive), Exits and Examples are data the readers use: help prints them, the JSON table
// carries them, the lint checks them (a GNU command that writes has --plan or --dry-run; examples parse), and the
// agent layer derives confirms and MCP annotations from them.
//
// # Grammars
//
// A command's Grammar holds for it and every command below it, and ByPlace is never undone further down: a GNU
// root may hold by-place commands, a by-place root's are all by place. A new program wants GNU, the default; ByPlace is
// for one whose old command lines have to go on working, where they were read this simply.
//
// GNU: the command's path first (`app volume rm`), flags of a group allowed before its
// sub-command; `--name value`, `--name=value`, `-x value`, bundles of short switches (`-fq`, `-n5`), `--` ends the
// flags, flags after positionals; `-h` and `--help` ask for help; a word `-` is a positional (stdin).
//
// ByPlace (arguments by place, every flag a `--word`, its value always the next word): a sub-command's word by place;
// the command's Args first, by place, whatever they look like; then every word is a flag (`--name`, exactly) or
// refused: a flag's value is always the next word, `--name=value` is a flag of that name (unknown), no `--`, no help
// flag, no short flags. A Pick function may find the command's word anywhere in the line (`--etc d serve`):
// it returns which sub-command and which word to take out; the word is then Ctx.Word. The command it chose may be a
// picked leaf: a Pick of its own and no Subs, taking one more word out (`tunnel status`, wherever `status`
// stands), which is then Ctx.Word. In a picked line an empty word before the first picked word (or anywhere, when
// there is none) is no word. A by-place table keeps a binary's old lines byte for
// byte.
//
// A by-place line that is refused may still be answered: refused at a word that asks
// for help (`--help`, `-h`: an unknown flag, an unknown command's word, an argument its check refuses), it gets the
// help; refused with `__complete` first, it gets the shell's candidates. Every line this grammar takes runs as
// it ran: `--etc --help` gives --etc the value `--help`, as before. A refused line's own words (the OnError's) stay
// on Out byte for byte; the nearest name and the next action go to ErrOut, when it is set (AppendHint).
//
// # Running
//
//	var line iskra.Ctx
//	func main() { line.Out = os.Stdout; os.Exit(iskra.Main(&Root, os.Args[1:], &line)) }
//
// Main parses; on success runs the command's Run with the Ctx (its Cmd, Path, Word, Given), on help prints the help
// (exit 0), on an error calls the nearest OnError on the command's path (a binary's own words for its old usage
// lines) or prints the structured error: what was wrong, the nearest name, and the next command to run (exit 2). With a
// flag of RoleJSON anywhere in the line that error is one JSON object.
// A first word `__complete` answers a shell (cobra's wire format: `value<TAB>description` lines and a last
// `:<directive>` line; in a by-place root only for a line its grammar refuses).
//
// # Completion
//
// Complete walks the table as the parse would and answers from it: sub-commands, flags, Enum values (a flag's or an
// argument's), and live values from a Completer (a flag's or an argument's Complete: `func(Partial, b, prefix)`,
// which appends `value<TAB>description` lines and gives the directive; Partial.Value is what the line gave another
// flag, `--dir`). The binary filters by the word being typed; the stubs stay linear and never evaluate anything.
// CompletionCmd (`<prog> completion <shell>`) writes a stub for bash, zsh, fish, PowerShell or nushell
// (AppendStub): each calls `<prog> __complete <words>` with the words as arguments, so carapace (which bridges
// cobra's format) and the stubs read the same answer.
//
// A Ctx is caller-owned, fixed-size and reused; the parse, the help, the completion lookup and an error's text
// allocate nothing. Values are sub-strings of the process's arguments, never
// copied. The bound variables are globals, so a process parses one line at a time: not reentrant, by design. The
// output's buffers are fixed: Main's 16 KB (help, an error, completions), the JSON error's 512 bytes for a quoted
// word, help's 128 for a flag's column. Output past them is still whole and right; it costs an allocation, where a
// line or a help of an unusual size (a word of thousands of bytes) needs it.
//
// # Readers
//
//	Parse, Main               the line into the bound variables
//	AppendHelp, AppendUsage   help text (a command's own), appended into a buffer
//	AppendError               the error as words, with the nearest name and the next action
//	AppendErrorJSON           the same as one JSON object (code, message, at, hint, fix, retryable)
//	Complete                  the shell's candidates for a partial line
//	AppendStub, CompletionCmd a shell's completion script
//	AppendMan, AppendMarkdown the whole table as a man page (roff) and as Markdown
//	AppendHint                a refused line's nearest name and next action (after a binary's own words)
//	AppendTable               every command as JSON, each with a JSON Schema of its input (`commands --json`)
//	Lint                      what is wrong with a table (each binary runs it in go test)
//	Ctx.NextFlag              the flags again, in the order given (an order-sensitive handler's)
package iskra
