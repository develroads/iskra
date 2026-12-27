# app

the app

```
app <command> [flags]
```

Commands:

- `app up`: deploy a stack
- `app logs`: a service's log
- `app volume`: volumes
- `app rollback`: back to a release
- `app secrets`: secrets

| Flag | Value | What |
|---|---|---|
| `--dir` | `<dir>` | the state's directory (default ~/.app) |
| `--json` |  | one JSON value on stdout |

## app up

deploy a stack

```
app up [<stack>] [flags]
```

Arguments:

- `<stack>`: the Compose file (optional)

| Flag | Value | What |
|---|---|---|
| `-H`, `--host` | `<server>` | the pinned host (required) |
| `--lanes` | `<0-3>` | transfer lanes (default 0) |
| `-i`, `--image` | `<svc>=<tar>` | a service's image (repeatable, at most 4) |
| `--plan` |  | show what would change, change nothing |
| `--format` | `<text\|json\|jsonl>` | the output (default text) |
| `-y`, `--yes` |  | no confirm |
| `-q`, `--quiet` |  | say less |
| `--dir` | `<dir>` | the state's directory (default ~/.app) (a group's) |
| `--json` |  | one JSON value on stdout (a group's) |

Examples:

```
# three lanes
app up --host web1 --lanes 3 compose.yaml
```

Exit codes:

- 0: deployed
- 1: failed (said)
- 2: usage

## app logs

a service's log

```
app logs <service> [flags]
```

Arguments:

- `<service>`: the service

| Flag | Value | What |
|---|---|---|
| `-f`, `--follow` |  | follow it |
| `-n`, `--tail` | `<n>` | lines from the end (default 100) |
| `--dir` | `<dir>` | the state's directory (default ~/.app) (a group's) |
| `--json` |  | one JSON value on stdout (a group's) |

## app volume

volumes

```
app volume [<command>] [flags]
```

Commands:

- `app volume ls`: the volumes
- `app volume rm`: remove volumes

| Flag | Value | What |
|---|---|---|
| `--dir` | `<dir>` | the state's directory (default ~/.app) (a group's) |
| `--json` |  | one JSON value on stdout (a group's) |

## app volume ls

the volumes

```
app volume ls [flags]
```

| Flag | Value | What |
|---|---|---|
| `--dir` | `<dir>` | the state's directory (default ~/.app) (a group's) |
| `--json` |  | one JSON value on stdout (a group's) |

## app volume rm

remove volumes

```
app volume rm <names>... [flags]
```

Arguments:

- `<names...>`: the volumes

| Flag | Value | What |
|---|---|---|
| `--plan` |  | what would go |
| `--dir` | `<dir>` | the state's directory (default ~/.app) (a group's) |
| `--json` |  | one JSON value on stdout (a group's) |

## app rollback

back to a release

```
app rollback [flags]
```

| Flag | Value | What |
|---|---|---|
| `--release` | `<id>` | the release (required) |
| `--dry-run` |  | say what it would do |
| `--dir` | `<dir>` | the state's directory (default ~/.app) (a group's) |
| `--json` |  | one JSON value on stdout (a group's) |

## app secrets

secrets

```
app secrets <command> [flags]
```

Commands:

- `app secrets set`: a secret

| Flag | Value | What |
|---|---|---|
| `--dir` | `<dir>` | the state's directory (default ~/.app) (a group's) |
| `--json` |  | one JSON value on stdout (a group's) |

## app secrets set

a secret

```
app secrets set <key> [flags]
```

Arguments:

- `<key>`: the secret's name

| Flag | Value | What |
|---|---|---|
| `--host` | `<server>` | the pinned host |
| `--plan` |  | what would change |
| `--file` | `<path>` | a file (repeatable, at most 8) |
| `--dir` | `<dir>` | the state's directory (default ~/.app) (a group's) |
| `--json` |  | one JSON value on stdout (a group's) |
