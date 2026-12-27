use ratatui::crossterm::event::{self, Event, KeyCode, KeyModifiers};
use ratatui::layout::Position;
use ratatui::style::Stylize;
use ratatui::text::Line;
use ratatui::widgets::Paragraph;
use ratatui::{DefaultTerminal, TerminalOptions, Viewport};

use crate::{ACCENT, BORDER, GOOD, MUTED, hints};

/// run asks for one of some, then for a line of text.
pub fn run() -> std::io::Result<()> {
    let mut terminal = ratatui::init_with_options(TerminalOptions {
        viewport: Viewport::Inline(7),
    });
    let answered = ask(&mut terminal);
    terminal.clear()?;
    ratatui::restore();
    answered
}

fn ask(terminal: &mut DefaultTerminal) -> std::io::Result<()> {
    let options = ["development", "staging", "preview", "production", "backup"];
    let mut at = 0;
    loop {
        terminal.draw(|f| {
            let mut lines = vec![Line::from(vec!["◆".fg(ACCENT), "  ".into(), "Where to?".bold()])];
            for (i, o) in options.into_iter().enumerate() {
                let (mark, o) = if i == at {
                    ("● ".fg(ACCENT), o.bold())
                } else {
                    ("○ ".fg(MUTED), o.into())
                };
                lines.push(Line::from(vec!["│  ".fg(ACCENT), mark, o]));
            }
            let mut foot = vec!["└  ".fg(ACCENT)];
            foot.extend(hints(&[
                ("↑↓", "move"),
                ("enter", "select"),
                ("/", "filter"),
                ("esc", "cancel"),
            ]));
            lines.push(Line::from(foot));
            f.render_widget(Paragraph::new(lines), f.area());
        })?;
        match key()? {
            KeyCode::Up => at = at.saturating_sub(1),
            KeyCode::Down => at = (at + 1).min(options.len() - 1),
            KeyCode::Enter => break,
            KeyCode::Esc => return Ok(()),
            _ => {}
        }
    }
    answer(terminal, "Where to?", options[at])?;
    let mut name = String::new();
    loop {
        terminal.draw(|f| {
            let mut foot = vec!["└  ".fg(ACCENT)];
            foot.extend(hints(&[("enter", "confirm"), ("esc", "cancel")]));
            let lines = vec![
                Line::from(vec!["◆".fg(ACCENT), "  ".into(), "Release name".bold()]),
                Line::from(vec!["│  ".fg(ACCENT), name.as_str().into()]),
                Line::from(foot),
            ];
            let typed = Line::raw(name.as_str()).width() as u16;
            f.render_widget(Paragraph::new(lines), f.area());
            f.set_cursor_position(Position::new(f.area().x + 3 + typed, f.area().y + 1));
        })?;
        match key()? {
            KeyCode::Char(c) => name.push(c),
            KeyCode::Backspace => drop(name.pop()),
            KeyCode::Enter => break,
            KeyCode::Esc => return Ok(()),
            _ => {}
        }
    }
    answer(terminal, "Release name", &name)
}

/// answer leaves a question and its answer above what comes next.
fn answer(terminal: &mut DefaultTerminal, question: &str, words: &str) -> std::io::Result<()> {
    terminal.insert_before(2, |buf| {
        buf.set_line(0, 0, &Line::from(vec!["◇  ".fg(GOOD), question.fg(MUTED)]), buf.area.width);
        buf.set_line(0, 1, &Line::from(vec!["│  ".fg(BORDER), words.into()]), buf.area.width);
    })
}

/// key waits for the next key pressed; Ctrl-C is Esc.
fn key() -> std::io::Result<KeyCode> {
    loop {
        if let Event::Key(k) = event::read()? {
            if k.is_press() {
                return Ok(if k.modifiers == KeyModifiers::CONTROL {
                    KeyCode::Esc
                } else {
                    k.code
                });
            }
        }
    }
}
