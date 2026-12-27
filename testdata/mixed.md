# mx

a mixed CLI

```
mx <command> [flags]
```

Commands:

- `mx up`: deploy
- `mx old`: a by-place command
- `mx completion`: the shell's completion script (bash, zsh, fish, powershell, nushell)

| Flag | Value | What |
|---|---|---|
| `--dir` | `<dir>` | the state |

## mx up

deploy

```
mx up [flags]
```

| Flag | Value | What |
|---|---|---|
| `-H`, `--host` | `<server>` | the pinned host |
| `--dry-run` |  | nothing sent |

## mx old

a by-place command

```
mx old <server> [flags]
```

Arguments:

- `<server>`: the server

| Flag | Value | What |
|---|---|---|
| `--etc` | `<dir>` | the configuration |
| `--n` | `<n>` | a number |

## mx completion

the shell's completion script (bash, zsh, fish, powershell, nushell)

```
mx completion <shell>
```

Its first lines say how to load it. Load it at the shell's start, so it always matches the binary:
bash and zsh from a process substitution, fish from a pipe, PowerShell and nushell from a file.

Arguments:

- `<shell>`: the shell (one of bash, zsh, fish, powershell, nushell)

Exit codes:

- 0: the script written
- 2: usage
