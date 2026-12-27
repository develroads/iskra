// motion shows what moves on a full screen: tabs that change, messages that come and go, a dialog, the keys' way from pane to pane.
//
//	go run ./ui/testdata/motion
//
// REDUCED_MOTION=1 shows it without. s and f show a message, x asks, 1 to 3 change the tab, q quits.
package main

import (
	"os"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

var services = [][3]string{{"api", "up", "12 ms"}, {"worker", "up", "3 ms"}, {"mail", "down", "–"}, {"search", "up", "41 ms"}, {"billing", "up", "18 ms"}, {"images", "up", "77 ms"}, {"queue", "up", "2 ms"}, {"web", "up", "9 ms"}}

var deploys = []string{"4f1c2ae  api: faster start", "91b07dd  web: new sign-in", "c3a9e10  mail: retry for an hour", "07de55b  search: smaller index", "b8810f4  api: limits by key"}

func table() *ui.TableView {
	return &ui.TableView{Cols: []ui.Col{{Head: "SERVICE", Min: 16}, {Head: "STATE", Min: 8}, {Head: "ANSWERS IN", Right: true}}, Count: len(services),
		Cell: func(row, col int) (string, draw.Style) { return services[row][col], draw.Style{} }}
}

func list() *ui.List {
	return &ui.List{Count: len(deploys), Item: func(i int) (name, note string) { return deploys[i], "" }}
}

func main() {
	stack, toast := &ui.Stack{Hints: true}, &ui.Toast{}
	stack.Base = &ui.Bound{
		W: &ui.Tabs{Note: "all but one", State: ui.Done, Tabs: []ui.Tab{
			{Name: "Overview", W: ui.NewSplit(ui.Pane{Panes: []ui.Pane{{Title: "Services", W: table(), Size: layout.Fr(3)}, {Title: "Deploys", W: list(), Size: layout.Fr(2)}}})},
			{Name: "Services", W: table()}, {Name: "Deploys", W: list()},
		}},
		Bind: []ui.Binding{
			{Keys: [4]ui.Stroke{{Key: 's'}}, Act: 1, Hint: ui.Hint{Key: "s", Word: "save"}},
			{Keys: [4]ui.Stroke{{Key: 'f'}}, Act: 2, Hint: ui.Hint{Key: "f", Word: "fail"}},
			{Keys: [4]ui.Stroke{{Key: 'x'}}, Act: 3, Hint: ui.Hint{Key: "x", Word: "stop"}},
			{Keys: [4]ui.Stroke{{Key: 'q'}}, Hint: ui.Hint{Key: "q", Word: "quit"}},
		},
		Do: func(act int) ui.Result {
			switch act {
			case 1:
				toast.Show(ui.Done, "settings saved")
			case 2:
				toast.Show(ui.Failed, "mail did not answer")
			case 3:
				stack.Push(&ui.Dialog{Title: "Stop mail?", W: &ui.YesNo{Text: "What waits to be sent is sent later.", Yes: "Stop", No: "Keep"}}, nil)
			default:
				return ui.Quit
			}
			return ui.Used
		},
	}
	toast.W = stack
	t := term.Std(term.App{}, false)
	u := ui.Run(t, toast)
	if u == nil {
		os.Stderr.WriteString("motion: it needs a terminal\n")
		os.Exit(2)
	}
	code := <-u.Quit()
	u.Stop()
	os.Exit(code)
}
