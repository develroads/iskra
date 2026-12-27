package term

import (
	"errors"
	"os"
	"testing"
)

// TestDetect: --plain, the app's variable, ACCESSIBLE, CI, TERM=dumb and an output
// that is no terminal each make the program plain; NO_COLOR takes the colour away and keeps the rung; Terminal.app,
// TERM=dumb and the app's Term=basic are not probed.
func TestDetect(t *testing.T) {
	app := App{Plain: "FERRY_PLAIN", Term: "FERRY_TERM"}
	for _, v := range []struct {
		env          map[string]string
		plain, tty   bool
		rung         Rung
		color, basic bool
		why          string
	}{
		{nil, false, true, Rich, true, false, ""},
		{nil, true, true, Plain, false, true, "--plain"},
		{nil, false, false, Plain, false, true, "not a terminal"},
		{map[string]string{"FERRY_PLAIN": "1"}, false, true, Plain, false, true, "FERRY_PLAIN"},
		{map[string]string{"FERRY_PLAIN": "0"}, false, true, Rich, true, false, ""},
		{map[string]string{"FERRY_PLAIN": "false"}, false, true, Rich, true, false, ""},
		{map[string]string{"ACCESSIBLE": "1"}, false, true, Plain, false, true, "ACCESSIBLE"},
		{map[string]string{"CI": "true"}, false, true, Plain, false, true, "CI"},
		{map[string]string{"CI": ""}, false, true, Rich, true, false, ""},
		{map[string]string{"TERM": "dumb"}, false, true, Plain, false, true, "TERM=dumb"},
		{map[string]string{"NO_COLOR": "1"}, false, true, Rich, false, false, ""},
		{map[string]string{"NO_COLOR": ""}, false, true, Rich, true, false, ""},
		{map[string]string{"TERM_PROGRAM": "Apple_Terminal"}, false, true, Rich, true, true, ""},
		{map[string]string{"FERRY_TERM": "basic"}, false, true, Rich, true, true, ""},
	} {
		m := detect(app, v.plain, v.tty, v.tty, false, func(k string) string { return v.env[k] })
		if m.Rung != v.rung || m.Color != v.color || m.Basic != v.basic || m.Why != v.why || m.Rows {
			t.Errorf("%v plain=%v tty=%v: %+v", v.env, v.plain, v.tty, m)
		}
	}
}

// TestDetectStill: reduced motion where it is asked for, and wherever the output is plain.
func TestDetectStill(t *testing.T) {
	for _, v := range []struct {
		key, value string
		tty, still bool
	}{
		{"", "", true, false}, {"REDUCED_MOTION", "1", true, true}, {"REDUCED_MOTION", "0", true, false}, {"REDUCED_MOTION", "", true, false},
		{"NO_COLOR", "1", true, false}, {"CI", "true", true, true}, {"ACCESSIBLE", "1", true, true}, {"", "", false, true},
	} {
		m := detect(App{}, false, v.tty, v.tty, false, func(k string) string {
			if k == v.key {
				return v.value
			}
			return ""
		})
		if m.Still != v.still {
			t.Errorf("%s=%s tty=%v: %+v", v.key, v.value, v.tty, m)
		}
	}
}

// TestDetectRows: changed rows are repainted whole where positioned writes may be reordered: on by
// default on Windows (reorders: ConPTY), by the app's Term variable "rows" elsewhere; never on the plain rung (it
// draws nothing in place), and the other rung decisions as without it.
func TestDetectRows(t *testing.T) {
	app := App{Plain: "FERRY_PLAIN", Term: "FERRY_TERM"}
	for _, v := range []struct {
		env      map[string]string
		tty      bool
		reorders bool
		rung     Rung
		rows     bool
	}{
		{nil, true, false, Rich, false},
		{nil, true, true, Rich, true}, // Windows
		{map[string]string{"FERRY_TERM": "rows"}, true, false, Rich, true},
		{map[string]string{"FERRY_TERM": "basic"}, true, true, Rich, true},
		{map[string]string{"FERRY_TERM": "rows"}, false, false, Plain, false}, // not a terminal
		{nil, false, true, Plain, false},
		{map[string]string{"FERRY_PLAIN": "1"}, true, true, Plain, false},
		{map[string]string{"NO_COLOR": "1"}, true, true, Rich, true},
		{map[string]string{"FERRY_TERM": "basic,rows"}, true, false, Rich, true}, // tmux on Terminal.app
		{map[string]string{"FERRY_TERM": "rowsx"}, true, false, Rich, false},
	} {
		m := detect(app, false, v.tty, v.tty, v.reorders, func(k string) string { return v.env[k] })
		if m.Rung != v.rung || m.Rows != v.rows || v.env["FERRY_TERM"] == "basic,rows" && !m.Basic {
			t.Errorf("%v tty=%v reorders=%v: %+v", v.env, v.tty, v.reorders, m)
		}
	}
	// a program's own App without a Term variable: only the system decides
	if m := detect(App{}, false, true, true, false, func(k string) string {
		if k == "FERRY_TERM" {
			return "rows"
		}
		return ""
	}); m.Rung != Rich || m.Rows {
		t.Errorf("no Term variable: %+v", m)
	}
}

// Without a terminal, or told not to ask, a prompt refuses naming the flag that answers it, and reads nothing.
func TestPromptNoInput(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	w.WriteString("y\n")
	out, _ := os.CreateTemp(t.TempDir(), "out")
	defer out.Close()
	for _, m := range []Mode{{Rung: Plain}, {Rung: Rich, Input: true, Terminal: true, NoInput: true}} {
		tm := Open(r, out, m)
		var buf [8]byte
		_, err1 := tm.Confirm("roll back web to r41?", false, "--yes")
		_, err2 := tm.Line("name", buf[:], "--name")
		_, err3 := tm.Secret("value", buf[:], "")
		_, err4 := tm.Select("release", []string{"r41"}, 0, "--to")
		for _, e := range []error{err1, err2, err3, err4} {
			var ni *NoInputError
			if !errors.As(e, &ni) || ni.NoInput != m.NoInput {
				t.Fatalf("%+v: %v", m, e)
			}
		}
		want := "roll back web to r41?: no terminal to ask on: give --yes"
		if m.NoInput {
			want = "roll back web to r41?: --no-input: give --yes"
		}
		if err1.Error() != want {
			t.Errorf("%q", err1)
		}
	}
	var b [8]byte
	if n, _ := r.Read(b[:]); string(b[:n]) != "y\n" {
		t.Fatalf("the input was read: %q", b[:n])
	}
	if st, _ := out.Stat(); st.Size() != 0 {
		t.Fatal("a question was written")
	}
}

// A Plain program writes no escape byte: no mode is sent, the probe is not, Restore writes nothing.
func TestPlainNoEscape(t *testing.T) {
	out, _ := os.CreateTemp(t.TempDir(), "out")
	defer out.Close()
	tm := Open(nil, out, Mode{Rung: Plain, Terminal: true})
	if m := tm.Enable(Paste | Focus | Mouse | Kitty); m != 0 {
		t.Fatal(m)
	}
	if c := tm.Probe(); c.Took != 0 {
		t.Fatal("probed")
	}
	tm.Restore()
	if st, _ := out.Stat(); st.Size() != 0 {
		t.Fatal("bytes written")
	}
}
