//! The boxes of every piece are the ones of Chrome. Every letter of the test font is a square. CASES names one other file.

use std::rc::Rc;

use polyspec_ui::layout::{Length, Node, Style, Unit, compute};
use polyspec_ui::{Expander, Measure, Piece, Value};

fn read(path: &str) -> Value {
    Value::parse(&std::fs::read_to_string(path).unwrap()).unwrap()
}

/// squares measures the test font. A line breaks at a zero width space, and within a word that is wider than the line.
fn squares(tokens: Value) -> Measure {
    Rc::new(move |p, width| {
        if &*p.kind != "text" {
            return (0.0, 0.0, 0.0);
        }
        let step = p.css["textStyle"].as_text().unwrap();
        let sizes = tokens.get("text").get(step).as_list().unwrap().clone();
        let (size, line) = (sizes[0].as_number().unwrap(), sizes[1].as_number().unwrap());
        let word = |v: &Value| v.as_text().map_or_else(|| v.to_string(), ToString::to_string);
        let mut words = p.content.get("text").map(word).unwrap_or_default();
        for run in p.content.get("runs").and_then(Value::as_list).iter().flat_map(|l| l.iter()) {
            words += &word(run.get("text"));
        }
        let nowrap = p.css.get("whiteSpace").is_some_and(|v| v.as_text().is_some_and(|w| &**w == "nowrap"));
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
        (longest, lines * line, line)
    })
}

fn walk(p: &Piece, n: &Node, at: [f64; 2], want: &mut impl Iterator<Item = [f64; 4]>, bad: &mut Vec<String>) -> usize {
    let [x, y, w, h] = n.place();
    let got = [at[0] + x, at[1] + y, w, h];
    let want_one = want.next().expect("Chrome has fewer boxes");
    if !(0..4).all(|i| (got[i] - want_one[i]).abs() <= 0.006) {
        bad.push(format!("{} {:?}: got {got:?}, want {want_one:?}", p.kind, p.css));
    }
    1 + p.children.iter().zip(&n.children).map(|(p, n)| walk(p, n, [got[0], got[1]], want, bad)).sum::<usize>()
}

#[test]
fn boxes_are_the_ones_of_chrome() {
    let root = format!("{}/../../", env!("CARGO_MANIFEST_DIR"));
    let tokens = read(&format!("{root}contracts/ui/tokens.json"));
    let x = Expander::new(&read(&format!("{root}contracts/ui/components.json")), &tokens).unwrap();
    let measure = squares(tokens);
    let cases = read(&std::env::var("CASES").unwrap_or(format!("{root}tests/pieces/boxes.json")));
    let cases = cases.as_list().unwrap();
    assert!(cases.len() > 500);
    let (mut total, mut wrong) = (0, 0);
    for (i, c) in cases.iter().enumerate() {
        let p = x.expand(c.get("element")).unwrap();
        let (w, h) = (c.get("width").as_number().unwrap(), c.get("height").as_number().unwrap());
        let mut style = Style::default();
        (style.display, style.direction, style.position) = ("flex".into(), "column".into(), "relative".into());
        style.size = [w, h].map(|value| Length { unit: Unit::Px, value });
        let mut view = Node::new(style, vec![x.place(&p, &measure).unwrap()]);
        compute(&mut view, w, h);
        let boxes = c.get("boxes").as_list().unwrap();
        let mut want = boxes.iter().map(|b| std::array::from_fn(|k| b.as_list().unwrap()[k].as_number().unwrap()));
        let mut bad = Vec::new();
        let count = walk(&p, &view.children[0], [0.0, 0.0], &mut want, &mut bad);
        assert_eq!(count, boxes.len());
        total += count;
        if let Some(first) = bad.first() {
            wrong += 1;
            if wrong < 8 {
                eprintln!("case {i} {} in {w}x{h}: {first}", c.get("element"));
            }
        }
    }
    println!("{total} boxes in {} cases, {wrong} cases differ", cases.len());
    assert_eq!(wrong, 0);
}
