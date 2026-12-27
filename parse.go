package iskra

// Parse reads args (the words after the program's name) down root's table into c and the bound variables: OK, Help,
// or the error (c.Err). The bound variables of every command it enters are reset to their defaults first. It
// allocates nothing; values are sub-strings of args.
func Parse(root *Cmd, args []string, c *Ctx) Code {
	c.Root, c.args, c.skip, c.skip2, c.from, c.picked, c.byPlace = root, args, -1, -1, 0, false, false
	c.Depth, c.NPos, c.Word, c.Err, c.stop = 0, 0, "", Error{}, 0
	c.enter(root)
	cur := root
	i := 0
	for {
		if cur.Pick != nil {
			c.picked = true
			sub, w := cur.Pick(args[i:])
			if w >= 0 && i+w < len(args) {
				c.skip, c.Word = i+w, args[i+w]
			}
			if sub < 0 || sub >= len(cur.Subs) {
				if code := c.rest(cur, i); code != OK {
					return code
				}
				if c.skip >= 0 {
					return c.fail(UnknownCommand, c.Word, "", nil, nil)
				}
				return c.fail(NoCommand, "", "", nil, nil)
			}
			if c.Depth == MaxDepth {
				return c.fail(UnknownCommand, c.Word, "", nil, nil)
			}
			cur = cur.Subs[sub]
			c.enter(cur)
			if cur.Pick != nil && len(cur.Subs) == 0 { // a picked leaf: one more word out
				c.Word = ""
				if _, w := cur.Pick(args[i:]); w >= 0 && i+w < len(args) && i+w != c.skip {
					c.skip2, c.Word = i+w, args[i+w]
				}
			}
			break
		}
		if len(cur.Subs) == 0 {
			break
		}
		i = c.at(i)
		c.stop = i
		if i >= len(args) {
			if cur.Run != nil {
				break
			}
			return c.fail(NoCommand, "", "", nil, nil)
		}
		a := args[i]
		if !c.byPlace && len(a) > 1 && a[0] == '-' {
			if a == "--" {
				if cur.Run != nil {
					break
				}
				return c.fail(NoCommand, "", "", nil, nil)
			}
			if a == "-h" || a == "--help" {
				return Help
			}
			k := Cursor{i: i}
			for {
				if code := c.gnuFlag(&k, true); code != OK {
					return code
				}
				if k.j == 0 {
					break
				}
			}
			i = k.i
			continue
		}
		var next *Cmd
		for _, s := range cur.Subs {
			if s.Name == a {
				next = s
				break
			}
		}
		if next == nil {
			if !c.byPlace && cur.Run != nil && len(cur.Args) > 0 {
				break // a group that runs itself with arguments: the word is its positional
			}
			if c.byPlace && isHelp(a) { // by place: a refused line that asks for help gets it (that grammar has no help flag)
				return Help
			}
			return c.fail(UnknownCommand, a, "", nil, nil)
		}
		if c.Depth == MaxDepth {
			return c.fail(UnknownCommand, a, "", nil, nil)
		}
		cur = next
		c.enter(cur)
		i++
	}
	return c.rest(cur, i)
}

// Cursor walks a line's words: Ctx.NextFlag's, and the parse's own.
type Cursor struct {
	i    int  // the next word
	j    int  // GNU: the next letter of a short bundle in word i, 0 none
	rest bool // GNU: past "--"
	init bool
}

// at is i, or the word after it when i is the word Pick took out.
func (c *Ctx) at(i int) int {
	for i == c.skip || i == c.skip2 {
		i++
	}
	return i
}

func (c *Ctx) enter(cmd *Cmd) {
	// a list of flags an ancestor on the path names too (`Flags: shared`) is one list: what the line gave it before
	// this command's word stays, given, and Once holds across both
	shared := -1
	for d := 0; d < c.Depth; d++ {
		if fl := c.Path[d].Flags; len(fl) > 0 && len(fl) == len(cmd.Flags) && &fl[0] == &cmd.Flags[0] {
			shared = d
		}
	}
	c.Path[c.Depth] = cmd
	c.given[c.Depth] = [MaxFlags / 64]uint64{}
	c.byPlace = c.byPlace || cmd.Grammar == ByPlace
	if shared >= 0 {
		c.given[c.Depth] = c.given[shared]
	}
	c.Depth++
	c.Cmd = cmd
	if shared < 0 {
		for i := range cmd.Flags {
			resetFlag(&cmd.Flags[i])
		}
	}
	for i := range cmd.Args {
		a := &cmd.Args[i]
		if a.Str != nil {
			*a.Str = ""
		}
		if a.List != nil {
			*a.List = (*a.List)[:0]
		}
	}
}

func resetFlag(f *Flag) {
	switch {
	case f.Bool != nil:
		*f.Bool = f.Default == "true"
	case f.Str != nil:
		*f.Str = f.Default
	case f.Int != nil:
		n, _ := atoi(f.Default)
		*f.Int = n
	case f.List != nil:
		*f.List = (*f.List)[:0]
	}
}

func (c *Ctx) fail(code Code, at, v string, f *Flag, a *Arg) Code {
	c.Err = Error{Code: code, At: at, V: v, Flag: f, Arg: a}
	return code
}

// rest parses the line from word i with cur's flags and args, then checks what is required.
func (c *Ctx) rest(cur *Cmd, i int) Code {
	args := c.args
	if c.byPlace {
		for ai := range cur.Args { // by place, whatever they look like
			a := &cur.Args[ai]
			i = c.at(i)
			c.stop = i
			if i >= len(args) {
				if a.Optional {
					continue
				}
				return c.fail(MissingArg, "", "", nil, a)
			}
			if code := c.arg(a, args[i]); code != OK {
				if code == BadArg && isHelp(args[i]) { // a word its check refused, that asks for help: help
					return Help
				}
				return code
			}
			i++
		}
		c.from = i
		d := c.Depth - 1
		for {
			i = c.at(i)
			c.stop = i
			if i >= len(args) {
				break
			}
			w := args[i]
			if w == "" && c.picked && (c.skip < 0 || i < c.skip) {
				i++ // where the command's word could stand: no word
				continue
			}
			if len(w) == 0 || w[0] != '-' {
				return c.fail(ExtraArg, w, "", nil, nil)
			}
			fi := byPlaceFlag(cur, w)
			if fi < 0 {
				if isHelp(w) { // a flag refused by place, that asks for help: help
					return Help
				}
				return c.fail(UnknownFlag, w, "", c.meant(w), nil)
			}
			f := &cur.Flags[fi]
			if !f.takesValue() {
				if code := c.set(d, fi, f, w, "", false); code != OK {
					return code
				}
				i++
				continue
			}
			j := c.at(i + 1)
			if j >= len(args) {
				return c.fail(NoValue, w, "", f, nil)
			}
			if code := c.set(d, fi, f, w, args[j], true); code != OK {
				return code
			}
			i = j + 1
		}
		return c.need(cur)
	}
	c.from = i
	argi := 0
	k := Cursor{i: i}
	for {
		if k.j > 0 {
			if code := c.gnuFlag(&k, false); code != OK {
				return code
			}
			continue
		}
		k.i = c.at(k.i)
		c.stop = k.i
		if k.i >= len(args) {
			break
		}
		w := args[k.i]
		if k.rest || w == "-" || len(w) < 2 || w[0] != '-' {
			if code := c.positional(cur, &argi, w); code != OK {
				return code
			}
			k.i++
			continue
		}
		if w == "--" {
			k.rest = true
			k.i++
			continue
		}
		if w == "-h" || w == "--help" {
			return Help
		}
		if code := c.gnuFlag(&k, false); code != OK {
			return code
		}
	}
	for ; argi < len(cur.Args); argi++ {
		if a := &cur.Args[argi]; !a.Optional && (a.List == nil || len(*a.List) == 0) { // a variadic one: one word at least
			return c.fail(MissingArg, "", "", nil, a)
		}
	}
	return c.need(cur)
}

// need refuses a line without a Need flag of the command (or one it inherits).
func (c *Ctx) need(cur *Cmd) Code {
	for d := 0; d < c.Depth; d++ {
		fl := c.Path[d].Flags
		for i := range fl {
			f := &fl[i]
			if f.Need && (d == c.Depth-1 || f.Inherit) && !c.isGiven(d, i) {
				return c.fail(MissingFlag, "", "", f, nil)
			}
		}
	}
	return OK
}

func (c *Ctx) positional(cur *Cmd, argi *int, w string) Code {
	if *argi >= len(cur.Args) {
		return c.fail(ExtraArg, w, "", nil, nil)
	}
	a := &cur.Args[*argi]
	if a.List != nil { // its words are the list's, in its own room, and not Pos'
		if len(*a.List) == cap(*a.List) {
			return c.fail(TooMany, w, "", nil, a)
		}
		if a.Check != nil && !a.Check(w) || len(a.Enum) > 0 && !inEnum(a.Enum, w) {
			return c.fail(BadArg, w, w, nil, a)
		}
		*a.List = append(*a.List, w)
		return OK
	}
	if c.NPos == MaxPos { // more arguments than the lint lets a table have
		return c.fail(TooMany, w, "", nil, nil)
	}
	c.Pos[c.NPos] = w
	c.NPos++
	*argi++
	return c.arg(a, w)
}

func (c *Ctx) arg(a *Arg, w string) Code {
	if a.Check != nil && !a.Check(w) || len(a.Enum) > 0 && !inEnum(a.Enum, w) {
		return c.fail(BadArg, w, w, nil, a)
	}
	if c.byPlace && a.List == nil && c.NPos < MaxPos {
		c.Pos[c.NPos] = w
		c.NPos++
	}
	if a.Str != nil {
		*a.Str = w
	} else if a.List != nil {
		if len(*a.List) == cap(*a.List) {
			return c.fail(TooMany, w, "", nil, a)
		}
		*a.List = append(*a.List, w)
	}
	return OK
}

// isHelp: the word asks for help (GNU's -h and --help, which are no flags of ByPlace).
func isHelp(w string) bool { return w == "--help" || w == "-h" }

func inEnum(enum []string, v string) bool {
	for _, e := range enum {
		if e == v {
			return true
		}
	}
	return false
}

func byPlaceFlag(cur *Cmd, w string) int {
	if len(w) < 3 || w[0] != '-' || w[1] != '-' {
		return -1
	}
	name := w[2:]
	for i := range cur.Flags {
		if cur.Flags[i].Name == name {
			return i
		}
	}
	return -1
}

// find is a GNU flag by its long name (short 0) or its letter: its level and index. In a group's phase (before its
// sub-command) every flag of the path so far; after it, the command's own and what its groups pass down (Inherit).
func (c *Ctx) find(name string, short byte, group bool) (int, int) {
	for d := c.Depth - 1; d >= 0; d-- {
		fl := c.Path[d].Flags
		for i := range fl {
			f := &fl[i]
			if !group && d != c.Depth-1 && !f.Inherit {
				continue
			}
			if short != 0 && f.Short == short || short == 0 && f.Name == name {
				return d, i
			}
		}
	}
	return -1, -1
}

// gnuFlag reads the flag at k (a long one, a short one, or the next letter of a bundle) and its value.
func (c *Ctx) gnuFlag(k *Cursor, group bool) Code {
	args := c.args
	w := args[k.i]
	if k.j == 0 && w[1] == '-' {
		name, v, hasV := w[2:], "", false
		for n := 0; n < len(name); n++ {
			if name[n] == '=' {
				name, v, hasV = name[:n], name[n+1:], true
				break
			}
		}
		at := w[:2+len(name)]
		d, fi := c.find(name, 0, group)
		if fi < 0 {
			return c.fail(UnknownFlag, at, "", nil, nil)
		}
		f := &c.Path[d].Flags[fi]
		k.i++
		if f.takesValue() && !hasV {
			j := c.at(k.i)
			if j >= len(args) {
				return c.fail(NoValue, at, "", f, nil)
			}
			v, hasV = args[j], true
			k.i = j + 1
		} else if !f.takesValue() && hasV && f.Bool == nil {
			return c.fail(BadValue, at, v, f, nil)
		}
		return c.set(d, fi, f, at, v, hasV)
	}
	if k.j == 0 {
		k.j = 1
	}
	ch := w[k.j]
	d, fi := c.find("", ch, group)
	if fi < 0 {
		if f := c.meant(w); f != nil {
			return c.fail(UnknownFlag, w[:1+len(f.Name)], "", f, nil)
		}
		if ch == 'h' { // help, inside a bundle too (`-yh`): no table may name 'h' (the lint)
			return Help
		}
		c.Err = Error{Code: UnknownFlag, At: w[k.j : k.j+1], Short: true}
		return UnknownFlag
	}
	f := &c.Path[d].Flags[fi]
	at := w[k.j : k.j+1]
	k.j++
	if !f.takesValue() {
		if k.j >= len(w) {
			k.i, k.j = k.i+1, 0
		}
		code := c.set(d, fi, f, at, "", false)
		if code != OK {
			c.Err.Short = true
		}
		return code
	}
	v := w[k.j:]
	k.i, k.j = k.i+1, 0
	if v == "" {
		j := c.at(k.i)
		if j >= len(args) {
			c.Err = Error{Code: NoValue, At: at, Flag: f, Short: true}
			return NoValue
		}
		v = args[j]
		k.i = j + 1
	}
	code := c.set(d, fi, f, at, v, true)
	if code == BadValue {
		if f := c.meant(w); f != nil { // -number, read as -n and "umber"
			return c.fail(UnknownFlag, w[:1+len(f.Name)], "", f, nil)
		}
	}
	if code != OK {
		c.Err.Short = true
	}
	return code
}

// meant is the flag whose long name w gives after one dash (-breaking, -lanes=3), nil none: a word refused by its
// letters, or by the value they leave, is then told whole.
func (c *Ctx) meant(w string) *Flag {
	if len(w) < 3 || w[0] != '-' || w[1] == '-' {
		return nil
	}
	name := w[1:]
	for n := 0; n < len(name); n++ {
		if name[n] == '=' && !c.byPlace {
			name = name[:n]
			break
		}
	}
	for d := c.Depth - 1; d >= 0; d-- {
		fl := c.Path[d].Flags
		for i := range fl {
			if f := &fl[i]; f.Name == name && !f.Hidden && !f.Refuse && (d == c.Depth-1 || f.Inherit) {
				return f
			}
		}
	}
	return nil
}

// set gives flag fi of level d its value (hasV: one was given), with the flag's checks.
func (c *Ctx) set(d, fi int, f *Flag, at, v string, hasV bool) Code {
	if f.Refuse {
		return c.fail(Refused, at, v, f, nil)
	}
	if f.Once && c.isGiven(d, fi) {
		return c.fail(Repeated, at, v, f, nil)
	}
	c.given[d][fi>>6] |= 1 << uint(fi&63)
	if f.Bool != nil {
		switch {
		case !hasV || v == "true":
			*f.Bool = true
		case v == "false":
			*f.Bool = false
		default:
			return c.fail(BadValue, at, v, f, nil)
		}
		return OK
	}
	if !f.takesValue() {
		return OK
	}
	if f.MaxLen > 0 && len(v) > f.MaxLen {
		return c.fail(BadValue, at, v, f, nil)
	}
	if len(f.Enum) > 0 && !inEnum(f.Enum, v) {
		return c.fail(BadValue, at, v, f, nil)
	}
	var n int64
	if f.Int != nil {
		var ok bool
		if n, ok = atoi(v); !ok || (f.Min != 0 || f.Max != 0) && (n < f.Min || n > f.Max) {
			return c.fail(BadValue, at, v, f, nil)
		}
	}
	if f.Check != nil && !f.Check(v) {
		return c.fail(BadValue, at, v, f, nil)
	}
	switch {
	case f.Int != nil:
		*f.Int = n
	case f.Str != nil:
		*f.Str = v
	case f.List != nil:
		if len(*f.List) == cap(*f.List) {
			return c.fail(TooMany, at, v, f, nil)
		}
		*f.List = append(*f.List, v)
	}
	return OK
}

// atoi is strconv.ParseInt(s, 10, 64) without its error value (which allocates): a sign, then decimal digits, in
// int64's range (FuzzAtoi holds it to strconv's).
func atoi(s string) (int64, bool) {
	if s == "" {
		return 0, false
	}
	neg := false
	switch s[0] {
	case '+':
		s = s[1:]
	case '-':
		neg, s = true, s[1:]
	}
	if s == "" {
		return 0, false
	}
	var n uint64
	for i := 0; i < len(s); i++ {
		d := s[i] - '0'
		if d > 9 {
			return 0, false
		}
		if n > (1<<63)/10 {
			return 0, false
		}
		n = n*10 + uint64(d)
		if n > 1<<63 {
			return 0, false
		}
	}
	if neg {
		return -int64(n), true // n == 1<<63 wraps to MinInt64, as it should
	}
	if n > 1<<63-1 {
		return 0, false
	}
	return int64(n), true
}

// NextFlag walks the flags the line gave after the command's path, in the order given (from a zero Cursor): the
// flag, its value ("" for a switch), and false at the end. For a handler whose result depends on the order (a pin's
// lines, written as given); valid after a successful Parse.
func (c *Ctx) NextFlag(k *Cursor) (*Flag, string, bool) {
	args := c.args
	cur := c.Cmd
	if !k.init {
		k.i, k.init = c.from, true
	}
	if c.byPlace {
		for {
			k.i = c.at(k.i)
			if k.i >= len(args) {
				return nil, "", false
			}
			w := args[k.i]
			if w == "" && c.picked && (c.skip < 0 || k.i < c.skip) {
				k.i++
				continue
			}
			fi := byPlaceFlag(cur, w)
			if fi < 0 {
				return nil, "", false
			}
			f := &cur.Flags[fi]
			k.i++
			if !f.takesValue() {
				return f, "", true
			}
			j := c.at(k.i)
			if j >= len(args) {
				return nil, "", false
			}
			k.i = j + 1
			return f, args[j], true
		}
	}
	for {
		if k.j > 0 {
			w := args[k.i]
			d, fi := c.find("", w[k.j], false)
			if fi < 0 {
				return nil, "", false
			}
			f := &c.Path[d].Flags[fi]
			k.j++
			if !f.takesValue() {
				if k.j >= len(w) {
					k.i, k.j = k.i+1, 0
				}
				return f, "", true
			}
			v := w[k.j:]
			k.i, k.j = k.i+1, 0
			if v == "" {
				j := c.at(k.i)
				if j >= len(args) {
					return nil, "", false
				}
				v, k.i = args[j], j+1
			}
			return f, v, true
		}
		k.i = c.at(k.i)
		if k.i >= len(args) {
			return nil, "", false
		}
		w := args[k.i]
		if k.rest || w == "-" || len(w) < 2 || w[0] != '-' {
			k.i++
			continue
		}
		if w == "--" {
			k.rest = true
			k.i++
			continue
		}
		if w[1] != '-' {
			k.j = 1
			continue
		}
		name, v, hasV := w[2:], "", false
		for n := 0; n < len(name); n++ {
			if name[n] == '=' {
				name, v, hasV = name[:n], name[n+1:], true
				break
			}
		}
		d, fi := c.find(name, 0, false)
		if fi < 0 {
			return nil, "", false
		}
		f := &c.Path[d].Flags[fi]
		k.i++
		if f.takesValue() && !hasV {
			j := c.at(k.i)
			if j >= len(args) {
				return nil, "", false
			}
			v, k.i = args[j], j+1
		}
		return f, v, true
	}
}
