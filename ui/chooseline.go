package ui

import (
	"strconv"
	"strings"

	"github.com/develroads/iskra/term"
)

// Line asks it as a numbered list and a line (Prompt): the answer is a number, or a name typed whole.
func (s *Select) Line(t *term.Term) error {
	if done, err := s.Open(); done {
		return err
	}
	def := ""
	if s.list.takes() {
		def = s.Options[s.list.cur].Name
	}
	return askLine(t, s.Question, "", s.Flag, s.Options, nil, def, func(a string) string {
		k := s.list.cur
		if a != "" {
			if k = findOption(s.Options, a); k < 0 {
				return "answer 1 to " + strconv.Itoa(len(s.Options)) + ", or a name above"
			}
		}
		if s.Options[k].Off {
			return s.Options[k].Name + " is not available"
		}
		s.list.cur, s.list.own = k, k
		s.step.answer(s.Options[k].Name)
		return ""
	})
}

// Line asks it as a numbered list and a line (Prompt): the answer is numbers or names with commas between, or none.
func (m *MultiSelect) Line(t *term.Term) error {
	if done, err := m.Open(); done {
		return err
	}
	return askLine(t, m.Question, " (numbers or names, commas between, or none)", m.Flag, m.Options, m.on, m.names(m.on), func(a string) string {
		on := m.on
		if a != "" {
			on = make([]bool, len(m.on))
			if why := m.parse(a, on); why != "" {
				return why
			}
		}
		if count(on) < m.Min {
			return m.few()
		}
		m.on = on
		m.step.answer(m.names(on))
		return ""
	})
}

func (m *MultiSelect) parse(a string, on []bool) (why string) {
	if a == "none" && findOption(m.Options, a) < 0 {
		return ""
	}
	for rest, more := a, true; more; {
		var w string
		k := findOption(m.Options, rest) // a name may have a comma of its own
		if k >= 0 {
			w, more = rest, false
		} else {
			w, rest, more = strings.Cut(rest, ",")
			if w = strings.TrimSpace(w); w == "" {
				continue
			}
			rest = strings.TrimSpace(rest)
			k = findOption(m.Options, w)
		}
		if k < 0 {
			return "no " + w + " above: give 1 to " + strconv.Itoa(len(m.Options)) + ", or names"
		}
		if m.Options[k].Off {
			return m.Options[k].Name + " is not available"
		}
		on[k] = true
	}
	return ""
}

// about is err, of the question q as it was put and not as a line asks it, with its colon.
func about(err error, q string) error {
	if no, ok := err.(*term.NoInputError); ok {
		no.Question = q
	}
	return err
}

// findOption is the option a names: by its number, as the list shows it, else by its whole name; -1: none.
func findOption(opts []Option, a string) int {
	if k, err := strconv.Atoi(a); err == nil && k >= 1 && k <= len(opts) {
		return k - 1
	}
	for i := range opts {
		if opts[i].Name == a {
			return i
		}
	}
	return -1
}

// askLine lists the options and asks q with term's Line, how to answer after it, three times at most; take says why an
// answer will not do.
func askLine(t *term.Term, q, how, flag string, opts []Option, on []bool, def string, take func(string) string) error {
	var buf [512]byte
	if t.Mode.NoInput || !t.Mode.Input {
		_, err := t.Line(q, buf[:0], flag) // refuses, and says what to give
		return about(err, q)
	}
	var b []byte
	for i, o := range opts {
		b = strconv.AppendInt(append(b, "  "...), int64(i+1), 10)
		b = term.AppendSafeString(append(b, ") "...), o.Name, 0)
		if o.Note != "" {
			b = term.AppendSafeString(append(b, ", "...), o.Note, 0)
		}
		switch {
		case o.Off:
			b = append(b, " (not available)"...)
		case on != nil && on[i]:
			b = append(b, " (chosen)"...)
		}
		b = append(b, '\n')
	}
	t.Out.Write(b)
	if def != "" {
		how += " [" + def + "]"
	}
	for range 3 {
		n, err := t.Line(q+how+": ", buf[:], flag)
		why := "that is too long"
		if err == nil {
			why = take(strings.TrimSpace(string(buf[:n])))
		} else if err != term.ErrTooLong {
			return about(err, q)
		}
		if why == "" {
			return nil
		}
		t.Out.Write(append(term.AppendSafeString([]byte("  "), why, 0), '\n'))
	}
	return term.ErrNoAnswer
}
