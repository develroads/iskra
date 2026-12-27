use std::time::{Duration, Instant};

use ratatui::crossterm::event::{self, Event, KeyCode};
use ratatui::layout::{Constraint, Layout};
use ratatui::style::{Color, Style, Stylize};
use ratatui::symbols::line;
use ratatui::text::Line;
use ratatui::widgets::LineGauge;
use ratatui::{Frame, TerminalOptions, Viewport};

const DOTS: [&str; 10] = ["⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"];
const WORK: Duration = Duration::from_millis(50);
const TURN: Duration = Duration::from_millis(80);

/// run turns a spinner over two bars for five seconds, a step of the work every 50 ms.
pub fn run() -> std::io::Result<()> {
    let mut terminal = ratatui::init_with_options(TerminalOptions {
        viewport: Viewport::Inline(3),
    });
    let begun = Instant::now();
    let (mut step, mut turn) = (0, 0);
    while step < 100 {
        terminal.draw(|f| draw(f, step, turn, begun.elapsed()))?;
        let due = (begun + WORK * (step + 1)).min(begun + TURN * (turn + 1));
        if event::poll(due.saturating_duration_since(Instant::now()))? {
            if let Event::Key(k) = event::read()? {
                if k.code == KeyCode::Char('c') {
                    break;
                }
            }
        }
        step = (begun.elapsed().as_millis() / WORK.as_millis()) as u32;
        turn = (begun.elapsed().as_millis() / TURN.as_millis()) as u32;
    }
    terminal.draw(|f| draw(f, 100, turn, begun.elapsed()))?;
    ratatui::restore();
    println!();
    Ok(())
}

fn draw(f: &mut Frame, step: u32, turn: u32, took: Duration) {
    let [head, api, web] = Layout::vertical([Constraint::Length(1); 3]).areas(f.area());
    let done = step == 100;
    let mark = if done {
        "✓".green()
    } else {
        DOTS[turn as usize % 10].cyan()
    };
    f.render_widget(Line::from(vec![mark, "  deploy  ".into(), duration(took).dim()]), head);
    for (area, name, total) in [(api, "api", 100), (web, "web", 200)] {
        let color = if done { Color::Green } else { Color::Cyan };
        let [label, bar, words] =
            Layout::horizontal([Constraint::Length(10), Constraint::Length(31), Constraint::Fill(1)]).areas(area);
        f.render_widget(
            Line::from(vec![
                "   ".into(),
                if done { "✓" } else { "↑" }.fg(color),
                format!("  {name}").into(),
            ]),
            label,
        );
        let gauge = LineGauge::default()
            .label("")
            .filled_symbol(line::THICK_HORIZONTAL)
            .unfilled_symbol(line::HORIZONTAL)
            .filled_style(color)
            .unfilled_style(Style::new().dim())
            .ratio(f64::from(step) / 100.0);
        f.render_widget(gauge, bar);
        let cur = total * step / 100;
        let rate = f64::from(cur) / took.as_secs_f64();
        let tail = match step {
            100 => format!("  {}/s avg  {}", rate as u32, duration(took)),
            10.. => format!(
                "  {}/s  ETA {}",
                rate as u32,
                duration(Duration::from_secs_f64(f64::from(total - cur) / rate))
            ),
            _ => String::new(),
        };
        f.render_widget(
            Line::from(vec![
                format!("  {step:3}%  {:<10}", format!("{cur} of {total}")).into(),
                tail.dim(),
            ]),
            words,
        );
    }
}

fn duration(d: Duration) -> String {
    if d < Duration::from_secs(1) {
        format!("{} ms", d.as_millis())
    } else {
        format!("{:.1} s", (d.as_millis() / 100) as f64 / 10.0)
    }
}
