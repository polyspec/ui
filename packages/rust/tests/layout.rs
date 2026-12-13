//! Compares all boxes with those of Chrome, from the same files as the Go package. CASES names one other file.

use std::fmt::Write;
use std::rc::Rc;

use polyspec_a2ui::layout::{Length, Measure, Node, Style, compute};
use serde_json::{Map, Value};

/// ahem measures the test font: every letter is a square of 10 px, and a line breaks only at a zero width space or a space.
fn ahem(text: &str) -> Measure {
    let words: Vec<f64> =
        text.split(['\u{200b}', ' ', '\n']).filter(|word| !word.is_empty()).map(|word| 10.0 * word.chars().count() as f64).collect();
    Rc::new(move |width| {
        let (mut lines, mut at, mut longest) = (1.0, 0.0, 0f64);
        for word in &words {
            if at > 0.0 && at + word > width + 1.0 / 64.0 {
                (lines, at) = (lines + 1.0, 0.0); // browsers let a line be one step longer than its room
            }
            at += word;
            longest = longest.max(at);
        }
        (longest, 10.0 * lines, 8.0)
    })
}

/// word gives a property of an element, or nothing at all.
fn word<'a>(e: &'a Value, name: &str) -> &'a str {
    e["style"][name].as_str().unwrap_or("")
}

fn children(e: &Value) -> &[Value] {
    e["children"].as_array().map_or(&[], Vec::as_slice)
}

fn build(e: &Value, variant: &str) -> Node {
    let mut style = Style::default();
    (style.content_box, style.rtl) = (variant.starts_with("content"), variant.ends_with("rtl"));
    for (name, value) in e["style"].as_object().unwrap_or(&Map::new()) {
        if name != "contain" && name != "clear" {
            style.set(name, value.as_str().unwrap()).unwrap();
        }
    }
    let mut n = Node::new(style, children(e).iter().map(|c| build(c, variant)).collect());
    n.measure = e["text"].as_str().filter(|text| !text.is_empty()).map(ahem);
    n
}

/// The boxes of the browser are rounded to 0.01 px, and the smallest step of a length is 1/64 px.
const TOLERANCE: f64 = 0.006;

fn equal(n: &Node, e: &Value, root: bool) -> bool {
    let mut got = n.place();
    if root {
        (got[0], got[1]) = (0.0, 0.0);
    }
    let same = (0..4).all(|i| (got[i] - e["box"][i].as_f64().unwrap()).abs() <= TOLERANCE);
    same && n.children.iter().zip(children(e)).all(|(n, e)| equal(n, e, false))
}

/// exact gives all bits of the boxes of a tree, for tests/same.sh.
fn exact(n: &Node, line: &mut String) {
    for v in n.place() {
        write!(line, " {:x}", (v + 0.0).to_bits()).unwrap(); // -0 and 0 are one
    }
    n.children.iter().for_each(|c| exact(c, line));
}

/// named says whether a value of a grid property has names, or more than 999 tracks.
fn named(value: &str) -> bool {
    let digits = |s: &str| s.len() > 3 && s.bytes().all(|b| b.is_ascii_digit());
    let span = value.strip_prefix("span ").unwrap_or(value);
    let first = span.split(' ').next().unwrap_or("");
    let long_repeat = value.split("repeat(").skip(1).any(|r| digits(r.split(|c: char| !c.is_ascii_digit()).next().unwrap_or("")));
    let name = first.starts_with(|c: char| matches!(c, 'a'..='c' | 'e'..='z')) && first.chars().all(|c| c.is_alphanumeric() || c == '_');
    let rest = span[first.len()..].trim();
    value.contains('[') || long_repeat || digits(span.trim_start_matches('-')) || name && rest.bytes().all(|b| b.is_ascii_digit())
}

/// outside says what no component does: text from top to bottom, floats, the old alignment of HTML, named or thousands of grid
/// lines, and a box placed in another one than its parent.
fn outside(e: &Value) -> bool {
    let grid = |(name, value): (&String, &Value)| {
        let value = value.as_str().unwrap();
        name.starts_with("grid-") && name != "grid-auto-flow" && value != "auto" && named(value) || name.contains("areas")
    };
    !word(e, "writing-mode").is_empty()
        || !word(e, "float").is_empty()
        || word(e, "text-align").starts_with("-webkit")
        || e["style"].as_object().is_some_and(|s| s.iter().any(grid))
        || children(e).iter().any(|c| outside(c) || word(c, "position") == "absolute" && word(e, "position") == "static")
}

/// The fixture that is known to come out in another way than in the browser: it lets a box with a ratio leave its area when only its
/// least height is given.
const DIFFERENT: &str = "xgrid_aspect_ratio_fill_child_min_width";

#[test]
fn fixtures() {
    let dir = concat!(env!("CARGO_MANIFEST_DIR"), "/../../tests/cases/layout");
    let files = match std::env::var("CASES") {
        Ok(file) => vec![file.into()],
        Err(_) => {
            std::fs::read_dir(dir).unwrap().map(|e| e.unwrap().path()).filter(|p| p.extension().is_some_and(|e| e == "json")).collect()
        }
    };
    let (mut bad, mut boxes) = (Vec::new(), Vec::new());
    for file in files {
        let all: Map<String, Value> = serde_json::from_str(&std::fs::read_to_string(&file).unwrap()).unwrap();
        let (group, mut total, before) = (file.file_stem().unwrap().to_string_lossy().into_owned(), 0, bad.len());
        for (name, f) in &all {
            let (plain, view) = (&f["variants"]["border-box ltr"], &f["viewport"]);
            let balance = name.starts_with("balance_") && group == "flex"; // an experiment of one browser
            let placed = !view.is_null() && !word(plain, "left").is_empty(); // the application places the root
            if outside(plain) || placed || balance {
                continue;
            }
            for (variant, e) in f["variants"].as_object().unwrap() {
                let mut root = build(e, variant);
                if view.is_null() {
                    compute(&mut root, f64::INFINITY, f64::INFINITY);
                } else {
                    let size = ["width", "height"].map(|side| Length::parse(view[side].as_str().unwrap()).unwrap());
                    let mut style = Style::default();
                    (style.rtl, style.size) = (root.style.rtl, size);
                    for (name, value) in [("display", "flex"), ("position", "absolute"), ("align-items", "start")] {
                        style.set(name, value).unwrap();
                    }
                    let mut outer = Node::new(style, vec![root]);
                    compute(&mut outer, f64::INFINITY, f64::INFINITY);
                    root = outer.children.remove(0);
                }
                if std::env::var_os("BOXES").is_some() {
                    let mut line = format!("{name} {variant}");
                    exact(&root, &mut line);
                    boxes.push(line);
                }
                let same = equal(&root, e, true);
                if name == DIFFERENT {
                    assert!(!same, "{name} is equal now: take it out of the differences");
                    continue;
                }
                total += 1;
                if !same {
                    bad.push(format!("{group} {name} ({variant})"));
                }
            }
        }
        println!("{group}: {} of {total} equal", total - (bad.len() - before));
    }
    if let Some(out) = std::env::var_os("BOXES") {
        std::fs::write(out, boxes.join("\n") + "\n").unwrap();
    }
    assert!(bad.is_empty(), "{} differ:\n{}", bad.len(), bad.join("\n"));
}
