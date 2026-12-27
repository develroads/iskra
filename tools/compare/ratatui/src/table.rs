use std::collections::VecDeque;
use std::sync::mpsc::{self, Sender};
use std::thread;
use std::time::{Duration, Instant};

use ratatui::Frame;
use ratatui::crossterm::event::{self, Event, KeyCode, KeyModifiers};
use ratatui::layout::{Constraint, Layout, Rect};
use ratatui::style::{Style, Stylize};
use ratatui::text::{Line, Span};
use ratatui::widgets::{Block, Borders, HighlightSpacing, Paragraph, Row, Table, TableState};

use crate::{ACCENT, BORDER, MUTED, SELECTED, SURFACE, hints};

const KEEP: usize = 1000; // the log's lines
const FRAME: Duration = Duration::from_nanos(1_000_000_000 / 60);

enum Msg {
    Input(Event),
    Line(String),
}

struct App {
    rows: Vec<[String; 5]>,
    all: bool, // every row given to the table, not those seen
    at: usize,
    offset: usize,
    lines: VecDeque<String>,
    total: usize,
}

fn log_line(i: usize) -> String {
    format!("{i:06} GET /v1/items/{} 200 {}ms", i * 31 % 9973, i % 97)
}

/// stream sends 10,000 lines, in a burst or 5,000 a second.
fn stream(to: Sender<Msg>, paced: bool) {
    thread::spawn(move || {
        let begun = Instant::now();
        for i in 0..10_000 {
            if paced && i % 5 == 0 {
                let due = begun + Duration::from_millis(i as u64 / 5);
                thread::sleep(due.saturating_duration_since(Instant::now()));
            }
            if to.send(Msg::Line(log_line(100 + i))).is_err() {
                return;
            }
        }
    });
}

pub fn run(n: usize, all: bool) -> std::io::Result<()> {
    let regions = ["fra", "iad", "sin", "syd"];
    let rows = (0..n)
        .map(|i| {
            let req = i * 7919 % 10000;
            [
                format!("{:06}", i + 1),
                format!("service-{}", i + 1),
                regions[i % 4].into(),
                format!("{req:>5}"),
                "up".into(),
            ]
        })
        .collect();
    let mut app = App {
        rows,
        all,
        at: 0,
        offset: 0,
        lines: (0..100).map(log_line).collect(),
        total: 100,
    };
    let (tx, rx) = mpsc::channel();
    let input = tx.clone();
    thread::spawn(move || {
        while let Ok(e) = event::read() {
            if input.send(Msg::Input(e)).is_err() {
                return;
            }
        }
    });
    ratatui::run(|terminal| {
        loop {
            terminal.draw(|f| app.draw(f))?;
            let drawn = Instant::now();
            let mut next = rx.recv().ok();
            thread::sleep((drawn + FRAME).saturating_duration_since(Instant::now()));
            while let Some(msg) = next {
                match msg {
                    Msg::Line(l) => {
                        app.total += 1;
                        app.lines.push_back(l);
                        if app.lines.len() > KEEP {
                            app.lines.pop_front();
                        }
                    }
                    Msg::Input(Event::Key(k)) if k.is_press() => match k.code {
                        KeyCode::Char('q') => return Ok(()),
                        KeyCode::Char('c') if k.modifiers == KeyModifiers::CONTROL => return Ok(()),
                        KeyCode::Down => app.at = (app.at + 1).min(app.rows.len() - 1),
                        KeyCode::Up => app.at = app.at.saturating_sub(1),
                        KeyCode::Char('x') => {
                            let s = &mut app.rows[app.at][4]; // the state of the row marked
                            *s = if s == "up" { "uP" } else { "up" }.into();
                        }
                        KeyCode::Char(c @ ('b' | 'p')) => stream(tx.clone(), c == 'p'),
                        _ => {}
                    },
                    Msg::Input(_) => {}
                }
                next = rx.try_recv().ok();
            }
        }
    })
}

impl App {
    fn draw(&mut self, f: &mut Frame) {
        let [top, body, bottom] =
            Layout::vertical([Constraint::Length(1), Constraint::Fill(1), Constraint::Length(1)]).areas(f.area());
        let [left, right] = Layout::horizontal([Constraint::Percentage(50), Constraint::Percentage(50)]).areas(body);
        let (l, r) = (left.width as usize, right.width as usize - 1);
        let titles = Line::from(vec![
            "─".fg(ACCENT),
            "› Services ".fg(ACCENT).bold(),
            "─".repeat(l - 12).fg(ACCENT),
            "┬─".fg(BORDER),
            "─ Log ".fg(MUTED),
            "─".repeat(r - 7).fg(BORDER),
        ]);
        f.render_widget(titles, top);
        f.render_widget(Line::from(format!("{}┴{}", "─".repeat(l), "─".repeat(r))).fg(BORDER), bottom);
        self.table(f, left);
        self.log(f, right);
    }

    fn table(&mut self, f: &mut Frame, area: Rect) {
        let [body, foot] = Layout::vertical([Constraint::Fill(1), Constraint::Length(1)]).areas(area);
        let seen = body.height as usize - 1;
        self.offset = self.offset.clamp((self.at + 1).saturating_sub(seen), self.at);
        // ratatui's table takes every row, each frame; only those seen are made here, as is advised for many
        let from = if self.all { 0 } else { self.offset };
        let to = if self.all {
            self.rows.len()
        } else {
            (from + seen).min(self.rows.len())
        };
        let rows = self.rows[from..to].iter().map(|r| Row::new(r.iter().map(String::as_str)));
        let widths = [6, 12, 6, 5].map(Constraint::Length).into_iter().chain([Constraint::Fill(1)]);
        let table = Table::new(rows, widths)
            .column_spacing(2)
            .header(Row::new(["ID", "NAME", "REGION", "REQ/S", "STATE"]).fg(MUTED))
            .highlight_symbol(" › ")
            .highlight_spacing(HighlightSpacing::Always)
            .row_highlight_style(SELECTED);
        let mut state = TableState::new()
            .with_offset(self.offset - from)
            .with_selected(self.at - from);
        f.render_stateful_widget(table, body, &mut state);
        let mut words = vec![
            format!(" {}/{}", self.at + 1, count(self.rows.len())).fg(MUTED),
            " · ".fg(BORDER),
        ];
        words.extend(hints(&[("↑↓", "move"), ("/", "filter")]));
        f.render_widget(Line::from(words), foot);
    }

    fn log(&self, f: &mut Frame, area: Rect) {
        let block = Block::new().borders(Borders::LEFT).border_style(BORDER);
        let inner = block.inner(area);
        f.render_widget(block, area);
        let [head, body, foot] =
            Layout::vertical([Constraint::Length(1), Constraint::Fill(1), Constraint::Length(1)]).areas(inner);
        let mut total = format!("{} lines ", count(self.lines.len()));
        if self.total > self.lines.len() {
            total = format!(
                "{} lines, {} dropped ",
                count(self.lines.len()),
                count(self.total - self.lines.len())
            );
        }
        f.render_widget(Line::from(" log".bold()).style(SURFACE), head);
        f.render_widget(Line::from(total.fg(MUTED)).right_aligned(), head);
        let from = self.lines.len().saturating_sub(body.height as usize);
        let lines: Vec<Line> = self.lines.range(from..).map(|l| Line::raw(l.as_str())).collect();
        f.render_widget(Paragraph::new(lines), body);
        let mut words = vec!["◆".fg(ACCENT), Span::styled(" following   ", Style::new())];
        words.extend(hints(&[
            ("q", "quit"),
            ("/", "search"),
            ("p", "pause"),
            ("w", "wrap"),
            ("?", "keys"),
        ]));
        f.render_widget(Line::from(words), foot);
    }
}

/// count is a number with its thousands apart.
fn count(n: usize) -> String {
    let mut s = n.to_string();
    let mut i = s.len();
    while i > 3 {
        i -= 3;
        s.insert(i, ' ');
    }
    s
}
