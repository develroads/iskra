package agent

import (
	"os"
	"unsafe"

	"github.com/develroads/iskra"
	"github.com/develroads/iskra/term"
)

// Detect sets c's environment facts before Main (the mode ladder's rungs below the line's own flags): Env, Rich when
// out is a terminal and nothing asks for plain (app.Plain's variable, ACCESSIBLE, CI, TERM=dumb); Color, unless
// NO_COLOR; InTTY, when in and ask (where a prompt is written: stderr) are both terminals. It returns term's Mode
// for a program that opens the terminal (a prompt's).
func Detect(c *iskra.Ctx, app term.App, in, out, ask *os.File) term.Mode {
	m := term.Detect(app, false, in, out)
	c.Env, c.Color = iskra.Plain, false
	if m.Rung == term.Rich {
		c.Env, c.Color = iskra.Rich, m.Color
	}
	c.InTTY = m.Input && ask != nil && term.IsTerminal(ask)
	return m
}

// Verdict is Gate's answer.
type Verdict uint8

const (
	Run    Verdict = iota // go on: a read, --yes given, or a token and --yes from an agent
	Ask                   // ask a person on the terminal (a "no" ends the run, exit 2, nothing changed)
	Refuse                // refused: the Why beside it says what answers it; exit 2, nothing changed
)

// Gate is the line's yes for c's command, called where the run would first change something (a
// --plan or --dry-run run, which changes nothing, never reaches it):
//
//   - a read (or an undeclared effect) runs;
//   - a destructive command run by an agent (the json rung or an MCP call) needs the token its --plan run printed
//     (--plan-token, checked against key at now: the same line, unexpired) and --yes. A token binds the line, not what
//     the line only names: a command that reads standard input (-) or a file has to bind what it read itself, by a
//     flag with its digest, say, or refuse it here;
//   - a write or destructive command runs with --yes;
//   - else a person is asked when one can be (c.CanAsk), and the line is refused when not (no terminal, --no-input,
//     the json rung, an MCP call): exit 2, naming --yes.
func Gate(c *iskra.Ctx, key *[32]byte, now int64) (Verdict, iskra.Why) {
	e := c.Cmd.Effect
	if e != iskra.Write && e != iskra.Destructive {
		return Run, iskra.Why{}
	}
	if e == iskra.Destructive && (c.Agent || c.Mode() == iskra.JSON) {
		tok := c.Value(iskra.RoleToken)
		if tok == "" {
			return Refuse, iskra.Why{Code: "usage.plan_token",
				Message: "an agent's destructive line runs only what its --plan run showed",
				Hint:    "--plan first, then the same line with --yes --plan-token <the token it printed>"}
		}
		if why := CheckToken(tok, key, now, c); why != "" {
			return Refuse, iskra.Why{Code: "usage.plan_token", Message: "--plan-token: " + why,
				Hint: "--plan again: a token is for the line it was printed for, until it expires"}
		}
		if !c.Has(iskra.RoleYes) {
			return Refuse, iskra.Why{Code: "usage.confirm", Message: "no person to ask: --yes runs it", Hint: "--yes"}
		}
		return Run, iskra.Why{}
	}
	return Confirm(c)
}

// Confirm is Gate without the plan token: a write's or a destructive command's yes, --yes or a person asked, for a
// command whose agent's way is the program's own (a request that a person signs later, say, never reaches a yes).
func Confirm(c *iskra.Ctx) (Verdict, iskra.Why) {
	if e := c.Cmd.Effect; e != iskra.Write && e != iskra.Destructive {
		return Run, iskra.Why{}
	}
	if c.Has(iskra.RoleYes) {
		return Run, iskra.Why{}
	}
	if c.CanAsk() {
		return Ask, iskra.Why{}
	}
	m := "no terminal to ask: --yes runs it"
	switch {
	case c.Agent || c.Mode() == iskra.JSON:
		m = "no person to ask (the json rung): --yes runs it"
	case c.Has(iskra.RoleNoInput):
		m = "--no-input: nothing is asked; --yes runs it"
	}
	return Refuse, iskra.Why{Code: "usage.confirm", Message: m, Hint: "--yes"}
}

// appendQB is AppendJSONString of bytes (no conversion: the string header points at s).
func appendQB(b, s []byte) []byte {
	return iskra.AppendJSONString(b, unsafe.String(unsafe.SliceData(s), len(s)))
}
