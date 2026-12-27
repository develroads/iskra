# The command line, after what the first outside program needed

Apple M5 Pro, macOS 27.0, Go 1.27.5, 2026-12-24, **load 17 to 26** (other work on the machine): times are for comparing only; instructions, sizes and
allocations do not depend on it. Before is the build that program began with. Timed runs under `runlock`.

**Start** (the bound: at most 0.3 M instructions over the empty program). 22 commands, a line of 12 words; hyperfine `-N`, 1,000 runs, medians:

| | before | now |
|---|---:|---:|
| an empty program | 16.72 M | 16.73 M |
| the line parsed and run | 16.92 M (+0.20) | 16.93 M (+0.20) |
| a refused line | 16.97 M | 16.94 M |

**Size**, stripped, `-trimpath` (a file grows by pages of 16 KB):

| | before | now |
|---|---:|---:|
| an empty program | 1,365,618 | 1,365,618 |
| a table | 1,433,762 | 1,450,418 |
| a table and `term` | 1,467,586 | 1,484,226 |
| the same, with one `AppendFault` | 1,707,010 | 1,484,226 |

The 223 KB between them were package `agent`'s imports, the cryptography of its plan tokens above all.

**Hot paths**, 0 allocations before and now (`TestZeroAlloc`, `TestFaultZeroAlloc`; texts of 2,000 bytes too, `TestLongZeroAlloc`; a line bound in a token, `TestCanonZeroAlloc`); ns, medians of 6 in turn:

| | before | now |
|---|---:|---:|
| `Parse`, 11 words | 135 | 142 |
| `Complete` | 60 | 59 |
| `AppendHelp` | 298 | 315 |
| `AppendError` | 288 | 309 |
| `AppendError`, a value and its nearest | | 139 |
| whether a refused line asks for JSON | | 197 |
| `AppendFault` | | 82 |
| `AppendFindings`, three, JSON | | 300 |

No difference is above the noise (p from 0.065, `Parse`, up).

**JSON: two shapes against `AppendJSONString` by hand**, the same answer with an array of three problems, all 0 allocations (medians of 3):

| | ns | lines |
|---|---:|---:|
| by hand, commas and quoted keys in literals | 403 | 11 |
| functions that append a key, and the comma where one is due | 555 | 9 |
| a builder, `Object`, chained as `Stream` is | 478 | 6 |

The functions save the comma and leave every line inside out, `AppendJSONString(AppendKey(b, "what"), p.What)`: no better than by hand. The builder is what a
reader sees at once, for some 20 % of a third of a microsecond. It is what is built, and the findings of a checker are written with it.

**Fuzz**, 30 s each (`check-full`) at `-parallel 4`, no failure: `FuzzParse` (five more tables), `FuzzFault` and `FuzzCanon` (new) and the others. `FuzzCanon`: two lines of
which a handler can read anything different never bind as the same in a plan token; `TestCanonAll` holds it for all lines of up to three words more.

Then 10 minutes each, one after another, no failure (runs in millions): `FuzzFault` 29.7, `FuzzParse` 22.3, `FuzzComplete` 45.9, `FuzzToken` 34.5, `FuzzCanon` 27.7.

**Not built: a flag that a variable answers.** It would be a field `Env` of `Flag`, read where the line did not give the flag: the line, then the variable, then the
default. The value has to pass the flag's checks and be refused under the variable's name; help, the man page, the JSON table and the lint have to show it.
What speaks against it now: `os.Getenv` allocates at its first call, so `Parse` would have to be given the environment to stay at 0; `Given`, `NextFlag`
and the plan token know what the line gave, and a value from elsewhere would be shown by `--plan` and not bound by its token; and an MCP server's own
environment would answer every call, `--yes` too, with nobody having said it. So the lint would have to refuse it on the roles that say yes, and the token bind it.
