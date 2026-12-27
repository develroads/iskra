"""Made-up processes in a table, with details, a log and a dialog, in Textual's own look. It stops nothing."""

import json
import sys

from rich.text import Text
from textual import on
from textual.app import App, ComposeResult
from textual.containers import Grid, Horizontal, Vertical
from textual.screen import ModalScreen
from textual.widgets import Button, DataTable, Footer, Header, Label, RichLog, Sparkline, Static

with open(sys.argv[1], encoding="utf-8") as f:
    CONTENT = json.load(f)
PROCESSES = {p["pid"]: p for p in CONTENT["processes"]}


class Stop(ModalScreen[bool]):
    """The question before a process is stopped, after the guide's dialog."""

    BINDINGS = [("escape", "dismiss(False)", "Keep")]

    def __init__(self, process: dict) -> None:
        super().__init__()
        self.process = process

    def compose(self) -> ComposeResult:
        p = self.process
        with Vertical(id="dialog") as dialog:
            dialog.border_title = f"Stop {p['name']}?"
            yield Label(f"Process {p['pid']} of {p['user']} is asked to end. What it has not saved may be lost.")
            with Horizontal(id="buttons"):
                yield Button("Stop", variant="error", id="stop")
                yield Button("Keep", variant="primary", id="keep")

    def on_mount(self) -> None:
        self.query_one("#keep").focus()

    @on(Button.Pressed)
    def answered(self, event: Button.Pressed) -> None:
        self.dismiss(event.button.id == "stop")


class Procs(App[None]):
    TITLE = "procs"
    CSS = """
    #processes { height: 3fr; }
    #below { height: 2fr; min-height: 11; }
    #details, #history { width: 1fr; }
    #processes, #details, #history {
        border: round $primary;
        border-title-color: $text-primary;
        &:focus-within { border: round $accent; border-title-color: $text-accent; }
    }
    DataTable { height: 1fr; }
    #details { padding: 0 1; }
    #name { text-style: bold; margin-bottom: 1; }
    #facts { grid-size: 3; grid-columns: 8 12 1fr; grid-rows: 1; height: 2; }
    .fact { color: $text-muted; }
    #more { height: auto; }
    RichLog { background: transparent; padding: 0 1; overflow-y: auto; }
    Stop { align: center middle; }
    #dialog {
        width: 56; height: auto; padding: 1 2;
        border: round $error; border-title-color: $text-error; background: $surface;
    }
    #dialog Label { width: 100%; }
    #buttons { height: auto; margin-top: 1; align-horizontal: right; }
    #buttons Button { margin-left: 2; }
    """
    BINDINGS = [("x", "stop", "Stop it"), ("tab", "focus_next", "Pane"), ("q", "quit", "Quit")]

    def compose(self) -> ComposeResult:
        yield Header()
        with Vertical(id="processes") as processes:
            processes.border_title = "Processes"
            yield DataTable(cursor_type="row", zebra_stripes=True)
        with Horizontal(id="below"):
            with Vertical(id="details") as details:
                details.border_title = "Details"
                yield Static(id="name")
                with Grid(id="facts"):
                    for what in ("cpu", "mem"):
                        yield Label("CPU" if what == "cpu" else "Memory", classes="fact")
                        yield Label(id=what)
                        yield Sparkline(id=what + "s")
                yield Static(id="more")
            with Vertical(id="history") as history:
                history.border_title = "History"
                yield RichLog()
        yield Footer()

    def on_mount(self) -> None:
        if "--light" in sys.argv:
            self.theme = "textual-light"
        rows = PROCESSES.values()
        running = sum(p["state"] == "running" for p in rows)
        self.sub_title = f"{len(rows)} processes, {running} running, CPU {sum(p['cpu'] for p in rows):.1f} %"
        table = self.query_one(DataTable)
        for head in ("PID", "Name", "CPU % ▼", "Memory", "User", "State"):
            table.add_column(Text(head, justify="right" if head in ("PID", "CPU % ▼", "Memory") else "left"))
        colours = self.current_theme.to_color_system().generate()  # (theme_variables are still the old ones here)
        success, warning = colours["text-success"], colours["text-warning"]
        for p in rows:
            table.add_row(
                Text(p["pid"], justify="right"),
                p["name"],
                Text(f"{p['cpu']:.1f}", style=warning if p["cpu"] >= 50 else "", justify="right"),
                Text(f"{p['mem']:.1f} MiB", justify="right"),
                p["user"],
                Text(p["state"], style=success if p["state"] == "running" else "dim"),
                key=p["pid"],
            )
        table.focus()
        log = self.query_one(RichLog)
        for at, what, who in CONTENT["log"]:
            log.write(Text.assemble((at, "dim"), " ", (f"{what:<9}", success if what == "started" else ""), who))

    @on(DataTable.RowHighlighted)
    def show(self, event: DataTable.RowHighlighted) -> None:
        p = self.marked = PROCESSES[event.row_key.value]
        self.query_one("#name", Static).update(Text.assemble(p["name"], (f"  {p['pid']}, {p['user']}, {p['state']}", "not bold dim")))
        self.query_one("#cpu", Label).update(f"{p['cpu']:.1f} %")
        self.query_one("#mem", Label).update(f"{p['mem']:.1f} MiB")
        self.query_one("#cpus", Sparkline).data = p["cpus"]
        self.query_one("#mems", Sparkline).data = p["mems"]
        more = Text()
        for what in ("parent", "started", "command"):
            more.append(f"{what.capitalize():<8}", "dim").append(p[what] + "\n")
        self.query_one("#more", Static).update(more)

    def action_stop(self) -> None:
        self.push_screen(Stop(self.marked))


if __name__ == "__main__":
    Procs().run()
