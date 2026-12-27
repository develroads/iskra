//! The scenes of the comparison (tools/compare) in ratatui, with crossterm.
mod bars;
mod meter;
mod prompts;
mod table;

use ratatui::style::{Color, Style, Stylize};
use ratatui::text::Span;

// iskra's dark theme, so that the screens are the same.
pub const MUTED: Color = Color::Rgb(0xa7, 0xab, 0xb1);
pub const ACCENT: Color = Color::Rgb(0xff, 0x90, 0x44);
pub const GOOD: Color = Color::Rgb(0x63, 0xd1, 0x8f);
pub const BORDER: Color = Color::Rgb(0x6f, 0x73, 0x7b);
pub const SURFACE: Style = Style::new().fg(Color::Rgb(0xe6, 0xe6, 0xe8)).bg(Color::Rgb(0x26, 0x28, 0x2d));
pub const SELECTED: Style = Style::new().fg(Color::Rgb(0xff, 0xe3, 0xd1)).bg(Color::Rgb(0x4a, 0x2c, 0x18));

/// hints is keys and what they do.
pub fn hints(kv: &[(&'static str, &'static str)]) -> Vec<Span<'static>> {
    let mut s = Vec::new();
    for (i, (key, word)) in kv.iter().enumerate() {
        if i > 0 {
            s.push(" · ".fg(BORDER));
        }
        s.extend([Span::raw(*key), Span::raw(" "), word.fg(MUTED)]);
    }
    s
}

fn main() -> std::io::Result<()> {
    meter::start();
    let args: Vec<String> = std::env::args().collect();
    let n = args.get(2).and_then(|n| n.parse().ok()).unwrap_or(0);
    match args.get(1).map(String::as_str) {
        Some("table") => table::run(n, false),
        Some("table-all") => table::run(n, true),
        Some("bars") => bars::run(),
        Some("prompts") => prompts::run(),
        _ => {
            eprintln!("usage: table ROWS | table-all ROWS | bars | prompts");
            Ok(())
        }
    }
}
