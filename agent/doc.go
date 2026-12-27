// Package agent is what a program tells an agent and a script (JSON, events, an MCP server), read from the same
// command table as its help. Standard library and iskra only; it knows nothing of the program's domain (signing,
// hosts): a program reads the facts it gives (iskra.Ctx's mode) and decides.
//
// # The mode ladder
//
// Decided once a process: Detect reads the environment and the files into the Ctx before Main
// (Env, Color, InTTY: iskra/term.Detect's rung, NO_COLOR, whether a prompt can reach a person), and the line's own
// flags finish it (Ctx.Mode: --json or an MCP call is the json rung, --plain the plain rung). A command reads
// c.Mode() and c.CanAsk(), never "is this a terminal".
//
//	json    --json; an MCP call     one JSON value on stdout, or an NDJSON stream whose first line is the version
//	                                record; a prompt refused (exit 2, naming the flag that answers it)
//	plain   not a terminal, CI,     linear text: no byte 0x1B, nothing redrawn, a progress line at most every 5 s
//	        TERM=dumb, --plain,
//	        ACCESSIBLE, <APP>_PLAIN
//	rich    a terminal              colour unless NO_COLOR
//
// # Effects
//
// Gate is a command's yes, from its Effect: a read runs; a write or a destructive command runs with --yes, or asks a
// person on a terminal; without one (a pipe, --no-input, the json rung, an MCP call) it is refused, exit 2, naming
// --yes. A destructive command run by an agent (the json rung or an MCP call) also needs the plan token its --plan
// run printed (Token), so what runs is what was shown: the token is bound to the command's path and every word of
// the line (AppendCanon), and expires. What standard input or a file holds is not in the line, and not bound.
//
// # Errors as data, events
//
// iskra.AppendFault writes a refusal the program decides (not the parser's: iskra.AppendErrorJSON) as data under the json
// rung, `{"error":{"code","message","hint","fix","retryable"}}`, and as words otherwise. The table's codes (the
// root's Faults and iskra's usage.* ones) are listed in the JSON table. Stream writes a command's NDJSON events,
// the version record first, each line with one Write, allocating nothing.
//
// # Readers
//
//	AppendUsageSpec   the table as a `usage` spec (KDL, jdx/usage's format)
//	AppendTools       the table as an MCP tools/list result (Server serves it), byte-stable
//	AppendCanon       the line as the plan token binds it
package agent
