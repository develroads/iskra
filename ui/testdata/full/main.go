// full is the full screen to try by hand: a log view on the full screen fed
// with fake lines (some coloured, some with a tab, a wide character, a long one, an escape that must not act), or
// with -dash a dashboard polled every second. Scroll, search, pause, wrap, resize the window, press Ctrl-Z (then
// fg), Ctrl-C or q; with -panic it panics after 3 s. Without a terminal (a pipe, ISKRA_PLAIN, CI, TERM=dumb) it
// says so and draws nothing.
//
//	go run ./ui/testdata/full [-dash] [-rate 50] [-panic]
package main

import (
	"flag"
	"os"
	"strconv"
	"time"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

func main() {
	dash := flag.Bool("dash", false, "a dashboard, not a log view")
	rate := flag.Int("rate", 50, "lines a second")
	boom := flag.Bool("panic", false, "panic after 3 s")
	flag.Parse()
	tm := term.Std(term.App{Plain: "ISKRA_PLAIN", Term: "ISKRA_TERM"}, false)
	defer tm.Restore()
	var u *ui.Full
	if *dash {
		d, now := new(ui.Dash), make(chan struct{}, 1)
		u = ui.Run(tm, &ui.Bound{W: d, Bind: []ui.Binding{{Keys: [4]ui.Stroke{{Key: 'r'}}, Hint: ui.Hint{Key: "r", Word: "poll now"}}}, Do: func(int) ui.Result {
			select {
			case now <- struct{}{}:
			default:
			}
			return ui.Used
		}})
		if u == nil {
			os.Stdout.WriteString("no full screen here (not a terminal, or the plain rung)\n")
			return
		}
		defer u.Stop()
		cols := []ui.Col{{Head: "SERVICE"}, {Head: "STATE"}, {Head: "NOTE", Cut: true}}
		go func() {
			defer u.Guard()
			for i := 0; ; i++ {
				u.Do(func() {
					d.Title = "hand check"
					d.State, d.Word = ui.Done, "answering"
					ms := int64(5 + i%7)
					d.Spark.Add(ms)
					d.Value = strconv.FormatInt(ms, 10) + " ms"
					d.Reset()
					for k := 0; k < 8; k++ {
						t := d.Add(cols, k > 0)
						t.Inset = 2
						t.Row()
						t.Set(0, "api-"+strconv.Itoa(k))
						t.SetStyled(1, "live", draw.Style{Fg: draw.Green})
						t.Set(2, "poll "+strconv.Itoa(i)+" — a note long enough to be cut on a narrow window, 中文 😀")
					}
				})
				select {
				case <-time.After(time.Second):
				case <-now:
				}
			}
		}()
	} else {
		v := ui.NewLogView(10000, 4<<20)
		v.SetTitle("hand check: fake logs")
		u = ui.Run(tm, v)
		if u == nil {
			os.Stdout.WriteString("no full screen here (not a terminal, or the plain rung)\n")
			return
		}
		defer u.Stop()
		go func() {
			defer u.Guard()
			every := time.Second / time.Duration(max(*rate, 1))
			for i := 0; ; i++ {
				head := []byte("12:00:00." + strconv.Itoa(1000 + i%1000)[1:] + " web | ")
				var line string
				switch i % 6 {
				case 0:
					line = "\x1b[32mGET\x1b[0m /api/items?id=" + strconv.Itoa(i) + " 200"
				case 1:
					line = "job\t" + strconv.Itoa(i) + "\tdone 中文 😀"
				case 2:
					line = "a long line " + string(make([]byte, 0)) + "lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore et dolore magna aliqua " + strconv.Itoa(i)
				case 3:
					line = "\x1b]0;a title that must not be set\x07\x1b[2Jnothing cleared " + strconv.Itoa(i)
				default:
					line = "line " + strconv.Itoa(i)
				}
				v.Add(head, []byte(line), i%6 == 4)
				u.Kick()
				time.Sleep(every)
			}
		}()
	}
	if *boom { // a goroutine's panic: Guard leaves the screen and puts the terminal back before the runtime prints it
		go func() {
			defer u.Guard()
			time.Sleep(3 * time.Second)
			panic("the hand check's panic")
		}()
	}
	if code := <-u.Quit(); code != 0 {
		u.Stop()
		tm.Restore()
		os.Exit(code)
	}
}
