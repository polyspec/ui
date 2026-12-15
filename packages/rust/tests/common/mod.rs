//! What the tests of the boxes and of the behavior share: the cases and the measure of the test font, whose letters are squares.

use std::rc::Rc;

use polyspec_ui::{Measure, Value, Words};

pub fn read(path: &str) -> Value {
    Value::parse(&std::fs::read_to_string(path).unwrap()).unwrap()
}

/// squares measures the test font. A line breaks at a zero width space, and within a word that is wider than the line. Chrome gives the
/// whole half of the leading above the line and the rest below it.
pub fn squares() -> Measure {
    Rc::new(|of: &Words, width| {
        let (size, line) = (of.size, of.line);
        let words: String = of.runs.iter().map(|r| r.text.as_str()).collect();
        let nowrap = &*of.space == "nowrap";
        let room = if nowrap { f64::INFINITY } else { width + 1.0 / 64.0 };
        let (mut lines, mut at, mut longest) = (0.0, 0.0, 0f64);
        for (i, word) in words.split('\u{200b}').enumerate() {
            if i > 0 && room < size {
                lines += 1.0; // the space of no width has its own line where not even a letter fits
            }
            let mut w = size * word.chars().count() as f64;
            if w == 0.0 {
                continue;
            }
            if lines == 0.0 || at + w > room {
                (lines, at) = (lines + 1.0, 0.0);
            }
            let fit = (room / size).floor().max(1.0) * size;
            if w > fit {
                let more = (w / fit).ceil() - 1.0;
                (lines, longest, w) = (lines + more, longest.max(fit), w - more * fit);
            }
            at += w;
            longest = longest.max(at);
        }
        (longest, lines * line, ((line - size) / 2.0).floor() + 0.8 * size, 0.8 * size)
    })
}
