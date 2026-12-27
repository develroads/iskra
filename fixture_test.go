package iskra

import "testing"

// The tests' tables: app, a deploy tool's shape in the GNU grammar (groups, positionals, repeated flags, inherited flags,
// short ones), and old, a by-place table with a Pick (a daemon's shape).

var g struct {
	dir, host, format, release, name, stack, image string
	lanes, tail                                    int64
	json, plan, follow, yes, quiet                 bool
	images, files, names                           []string
}

var (
	gImages [4]string
	gFiles  [8]string
	gNames  [3]string
)

func init() { // test-only: the rooms (the product's tables give them in their literal; see TestNoInit)
	g.images, g.files, g.names = gImages[:0], gFiles[:0], gNames[:0]
}

func runOK(*Ctx) int { return 0 }

var app = Cmd{
	Name: "app", Help: "the app",
	Flags: []Flag{
		{Name: "dir", Str: &g.dir, Value: "<dir>", Default: "~/.app", Inherit: true, Help: "the state's directory"},
		{Name: "json", Bool: &g.json, Inherit: true, Help: "one JSON value on stdout"},
	},
	Subs: []*Cmd{
		{Name: "up", Help: "deploy a stack", Effect: Write, Run: runOK,
			Flags: []Flag{
				{Name: "host", Short: 'H', Str: &g.host, Value: "<server>", Need: true, Help: "the pinned host"},
				{Name: "lanes", Int: &g.lanes, Min: 0, Max: 3, Default: "0", Value: "<0-3>", Help: "transfer lanes"},
				{Name: "image", Short: 'i', List: &g.images, Value: "<svc>=<tar>", Help: "a service's image"},
				{Name: "plan", Bool: &g.plan, Help: "show what would change, change nothing"},
				{Name: "format", Str: &g.format, Enum: []string{"text", "json", "jsonl"}, Default: "text", Help: "the output"},
				{Name: "yes", Short: 'y', Bool: &g.yes, Help: "no confirm"},
				{Name: "quiet", Short: 'q', Bool: &g.quiet, Help: "say less"},
				{Name: "old", Hidden: true, Help: ""},
			},
			Args:     []Arg{{Name: "stack", Str: &g.stack, Optional: true, Help: "the Compose file"}},
			Exits:    []Exit{{0, "deployed"}, {1, "failed (said)"}, {2, "usage"}},
			Examples: []Example{{"up --host web1 --lanes 3 compose.yaml", "three lanes"}},
		},
		{Name: "logs", Help: "a service's log", Effect: Read, Run: runOK,
			Flags: []Flag{
				{Name: "follow", Short: 'f', Bool: &g.follow, Help: "follow it"},
				{Name: "tail", Short: 'n', Int: &g.tail, Default: "100", Help: "lines from the end"},
			},
			Args: []Arg{{Name: "service", Str: &g.name, Help: "the service"}},
		},
		{Name: "volume", Help: "volumes", Effect: Read, Run: runOK, Subs: []*Cmd{
			{Name: "ls", Help: "the volumes", Effect: Read, Run: runOK},
			{Name: "rm", Help: "remove volumes", Effect: Destructive, Run: runOK,
				Flags: []Flag{{Name: "plan", Bool: &g.plan, Help: "what would go"}},
				Args:  []Arg{{Name: "names", List: &g.names, Help: "the volumes"}}},
		}},
		{Name: "rollback", Help: "back to a release", Effect: Write, Run: runOK,
			Flags: []Flag{
				{Name: "release", Str: &g.release, Once: true, Need: true, Value: "<id>", Help: "the release"},
				{Name: "dry-run", Bool: &g.plan, Help: "say what it would do"},
			}},
		{Name: "secrets", Help: "secrets", Subs: []*Cmd{
			{Name: "set", Help: "a secret", Effect: Write, Run: runOK,
				Flags: []Flag{
					{Name: "host", Str: &g.host, Value: "<server>", Help: "the pinned host"},
					{Name: "plan", Bool: &g.plan, Help: "what would change"},
					{Name: "file", List: &g.files, Value: "<path>", Help: "a file"},
				},
				Args: []Arg{{Name: "key", Str: &g.name, Help: "the secret's name"}}},
		}},
	},
}

var o struct {
	etc, ledger, word string
	port              int64
	noTmpfs, verify   bool
	grants            []string
}

var oGrants [2]string

func init() { o.grants = oGrants[:0] }

func absOK(v string) bool { return len(v) > 1 && v[0] == '/' }

// oldPick is a daemon's kind: the first word that is not a flag or a flag's value (--no-tmpfs and --verify take none),
// "pair" taken out and its command picked; any other word refused after the flags.
func oldPick(args []string) (int, int) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--no-tmpfs" || a == "--verify" {
			continue
		}
		if a == "" || a[0] != '-' {
			switch a {
			case "serve":
				return 0, i
			case "pair":
				return 1, i
			case "tunnel":
				return 2, i
			}
			return -1, i
		}
		i++
	}
	return -1, -1
}

var oldFlags = []Flag{
	{Name: "etc", Str: &o.etc, Default: "/etc/x", MaxLen: 200, Help: "the configuration"},
	{Name: "ledger", Str: &o.ledger, Check: absOK, Help: "the ledger"},
	{Name: "port", Int: &o.port, Min: 1, Max: 65535, Default: "7460", Help: "the port"},
	{Name: "no-tmpfs", Bool: &o.noTmpfs, Help: "no tmpfs"},
	{Name: "cron-s", Hidden: true},
	{Name: "away", Switch: true, Refuse: true, Why: "--away: db-drill only"},
	{Name: "report", Refuse: true, Why: "--report: db-drill only"},
}

var old = Cmd{
	Name: "old", Help: "a by-place daemon", Grammar: ByPlace, Pick: oldPick, Flags: oldFlags,
	Subs: []*Cmd{
		{Name: "serve", Help: "serve", Effect: Write, Run: runOK, Flags: oldFlags},
		{Name: "pair", Help: "pair", Effect: Write, Run: runOK, Flags: []Flag{
			{Name: "verify", Bool: &o.verify, Help: "check"},
			{Name: "grant", List: &o.grants, Help: "a grant"},
			{Name: "name", Str: &o.word, Once: true, Help: "the name"},
		}},
		{Name: "tunnel", Help: "a tunnel's <sub>", Effect: Read, Run: runOK, Pick: tunnelPick, Flags: oldFlags},
	},
}

// tunnelPick is a picked leaf's: the first word after "tunnel" that is not a flag or a flag's value (--no-tmpfs
// takes none).
func tunnelPick(args []string) (int, int) {
	seen := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--no-tmpfs":
		case a != "" && a[0] != '-':
			if seen {
				return -1, i
			}
			seen = a == "tunnel"
		default:
			i++
		}
	}
	return -1, -1
}

// cli is a by-place table without a Pick: sub-commands by place, an argument by place.
var cli = Cmd{
	Name: "cli", Help: "a by-place CLI", Grammar: ByPlace,
	Subs: []*Cmd{
		{Name: "host", Help: "hosts", Subs: []*Cmd{
			{Name: "add", Help: "pin a host", Effect: Write, Run: runOK,
				Args:  []Arg{{Name: "server", Str: &o.word, Check: func(v string) bool { return v != "" && v[0] != '-' }, Why: "the server's name", Help: "the server"}},
				Flags: []Flag{{Name: "etc", Str: &o.etc, Help: "the configuration"}}},
		}},
	},
}

func mustLint(t *testing.T, root *Cmd) {
	t.Helper()
	for _, p := range Lint(root) {
		t.Error(p)
	}
}
