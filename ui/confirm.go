package ui

import (
	"github.com/develroads/iskra/term"
)

// Confirm asks yes or no. y and n answer at once, without Enter; Enter answers what is marked.
//
//	c := &ui.Confirm{Question: "Deploy to prod?", Flag: "--yes"}
//	if err := ui.Ask(t, c); err != nil { ... }
//	if c.Yes() { ... }
//
// Its fields are set before it is asked.
type Confirm struct {
	Question string
	Default  bool   // what is marked at first
	Flag     string // what answers it where nobody can be asked ("--yes")
	Danger   bool   // yes does harm: its button has Fail's colour while it is marked

	step   question
	begun  bool
	marked bool
	b      buttons
}

// Yes is whether it was answered yes: never while it is not answered, nor when it was given up.
func (c *Confirm) Yes() bool { return c.step.state == stepAnswered && c.marked }

const (
	confirmYes = iota + 1
	confirmNo
	confirmLeft
	confirmRight
	confirmTurn
	confirmEnter
	confirmLeave
)

var confirmKeys = []Binding{
	{Keys: [4]Stroke{{Key: 'y'}, {Key: 'Y'}}, Act: confirmYes, Hint: Hint{"y/n", "answer"}},
	{Keys: [4]Stroke{{Key: 'n'}, {Key: 'N'}}, Act: confirmNo},
	{Keys: [4]Stroke{{Key: term.KeyEnter}, {Key: term.KeyKPEnter}}, Act: confirmEnter, Hint: Hint{"enter", "select"}},
	{Keys: cancels, Act: confirmLeave, Hint: Hint{"esc", "cancel"}},
	{Keys: [4]Stroke{{Key: term.KeyLeft}, {Key: 'h'}, {Key: term.KeyUp}}, Act: confirmLeft},
	{Keys: [4]Stroke{{Key: term.KeyRight}, {Key: 'l'}, {Key: term.KeyDown}}, Act: confirmRight},
	{Keys: [4]Stroke{{Key: ' '}}, Act: confirmTurn},
}

// Open is the question asked, or asked again with what was marked (Opener).
func (c *Confirm) Open() (done bool, err error) {
	c.begin()
	c.step.reopen()
	return false, nil
}

// Undo, Wipe and Said are Stepper's.
func (c *Confirm) Undo()                           { c.step.reopen() }
func (c *Confirm) Wipe()                           {}
func (c *Confirm) Said() (question, answer string) { return c.step.says(c.Question) }

func (c *Confirm) answered() bool { return c.step.state == stepAnswered }

// Keys are the question's (Keyed).
func (c *Confirm) Keys(dst []Binding) []Binding { return c.step.keys(dst, confirmKeys) }

func (c *Confirm) begin() {
	if !c.begun {
		c.begun, c.marked = true, c.Default
	}
}

// Height is the question, the buttons with a row of air above and below, and the hints (Widget).
func (c *Confirm) Height(width int) (int, int) { return c.step.height(c.Question, width, 1, 3) }

// Draw draws it as it stands, or once it has ended what stays of it (Widget).
func (c *Confirm) Draw(f *Frame) {
	c.begin()
	y, rows := c.step.draw(f, c.Question, 1, confirmKeys, nil)
	if rows < 1 {
		return
	}
	if rows > 1 {
		y++
	}
	c.b.draw(f, stepX, y, 1, "Yes", "No", c.marked, c.Danger)
}

// Event takes a key, a paste, or a press on a button (Widget).
func (c *Confirm) Event(ev term.Event) Result {
	if r, over := c.step.over(); over {
		return r
	}
	c.begin()
	if ev.Kind == term.KindMouse {
		if i := c.b.hit(ev.X, ev.Y); i >= 0 && ev.Type == term.Press && ev.Button == 0 {
			c.marked = i == 0
			return c.end()
		}
		return Ignored
	}
	act, ok := Match(confirmKeys, ev)
	if !ok {
		return Ignored
	}
	switch act {
	case confirmLeave:
		return c.step.giveUp()
	case confirmLeft:
		c.marked = true
	case confirmRight:
		c.marked = false
	case confirmTurn:
		c.marked = !c.marked
	case confirmYes, confirmNo:
		c.marked = act == confirmYes
		return c.end()
	case confirmEnter:
		return c.end()
	}
	return Used
}

func (c *Confirm) end() Result {
	if c.marked {
		return c.step.answer("Yes")
	}
	return c.step.answer("No")
}

// Line asks it as a line (Prompt).
func (c *Confirm) Line(t *term.Term) error {
	c.Open()
	yes, err := t.Confirm(c.Question, c.marked, c.Flag)
	if err != nil {
		return err
	}
	c.marked = yes
	c.end()
	return nil
}
