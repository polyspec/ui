//! The boxes of every piece are the ones of Chrome, and what is drawn is what Chrome draws, in its order. Every letter of the test font is a square. CASES names one other file.

use std::collections::BTreeMap;
use std::rc::Rc;

use polyspec_ui::layout::{Length, Node, Style, Unit, compute};
use polyspec_ui::{Canvas, Color, Colors, Expander, Measure, Piece, Place, SHADOW, Value, View, Words, room};

fn read(path: &str) -> Value {
    Value::parse(&std::fs::read_to_string(path).unwrap()).unwrap()
}

/// squares measures the test font. A line breaks at a zero width space, and within a word that is wider than the line.
fn squares() -> Measure {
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

/// Writes what is drawn as the marks of the cases.
#[derive(Default)]
struct Recorder(Vec<Value>);

fn list(items: impl IntoIterator<Item = Value>) -> Value {
    items.into_iter().collect::<Vec<_>>().into()
}
fn at(p: Place) -> Value {
    list([p.x, p.y, p.w, p.h].map(Value::Number))
}
fn shade(c: Color) -> Value {
    list([f64::from(c.r), f64::from(c.g), f64::from(c.b), c.a].map(Value::Number))
}
fn runs(w: &Words) -> Value {
    list(
        w.runs
            .iter()
            .map(|r| list([r.text.as_str().into(), Value::Number(r.weight), Value::Bool(r.mono), shade(r.color), shade(r.ground)])),
    )
}

impl Canvas for Recorder {
    fn shadow(&mut self, p: Place) {
        let (y, blur, c) = SHADOW;
        let look = format!("rgba({}, {}, {}, {:.3}) 0px {y}px {blur}px 0px", c.r, c.g, c.b, c.a);
        self.0.push(list(["shadow".into(), at(p), Value::Number(p.radius), look.as_str().into()]));
    }
    fn fill(&mut self, p: Place, c: Color) {
        self.0.push(list(["fill".into(), at(p), Value::Number(p.radius), shade(c)]));
    }
    fn border(&mut self, p: Place, widths: [f64; 4], c: Color, dashed: bool) {
        let widths = list(widths.map(Value::Number));
        self.0.push(list(["border".into(), at(p), Value::Number(p.radius), widths, shade(c), Value::Bool(dashed)]));
    }
    fn outline(&mut self, p: Place, c: Color) {
        self.0.push(list(["outline".into(), at(p), Value::Number(p.radius), Value::Number(2.0), Value::Number(-1.0), shade(c)]));
    }
    fn text(&mut self, p: Place, w: &Words) {
        let flags = [w.ellipsis, w.struck, w.selectable].map(Value::Bool);
        let start = ["text".into(), at(p), Value::Number(w.size), Value::Number(w.line), (&*w.align).into(), (&*w.space).into()];
        self.0.push(list(start.into_iter().chain(flags).chain([runs(w)])));
    }
    fn icon(&mut self, p: Place, _: &str, c: Color, turning: bool) {
        self.0.push(list(["icon".into(), at(p), shade(c), Value::Bool(turning)]));
    }
    fn image(&mut self, p: Place, source: &str) {
        self.0.push(list(["image".into(), at(p), source.into()]));
    }
    fn field(&mut self, p: Place, _: &Rc<Piece>, w: &Words) {
        self.0.push(list(["field".into(), at(p), Value::Number(w.size), Value::Number(w.line), (&*w.align).into(), runs(w)]));
    }
    fn view(&mut self, p: Place, _: &str) {
        self.0.push(list(["view".into(), at(p)]));
    }
    fn clip(&mut self, p: Place, draw: &mut dyn FnMut(&mut dyn Canvas)) {
        self.0.push(list(["clip".into(), at(p), Value::Number(p.radius)]));
        draw(self);
        self.0.push(list(["end".into()]));
    }
    fn fade(&mut self, part: f64, draw: &mut dyn FnMut(&mut dyn Canvas)) {
        self.0.push(list(["fade".into(), Value::Number(part)]));
        draw(self);
        self.0.push(list(["end".into()]));
    }
}

struct Seen {
    dark: bool,
    themes: BTreeMap<&'static str, Colors>,
    hovered: Vec<*const Piece>,
    focused: Vec<*const Piece>,
}

impl View for Seen {
    fn dark(&self) -> bool {
        self.dark
    }
    fn theme(&self, name: &str) -> Option<&Colors> {
        self.themes.get(name)
    }
    fn hovered(&self, p: &Piece) -> bool {
        self.hovered.contains(&std::ptr::from_ref(p))
    }
    fn focused(&self, p: &Piece) -> bool {
        self.focused.contains(&std::ptr::from_ref(p))
    }
}

/// above gives the piece at a part of the list of all pieces, and all that hold it.
fn above(root: &Piece, part: f64, count: usize) -> Vec<*const Piece> {
    fn find(p: &Piece, left: &mut usize, held: &mut Vec<*const Piece>) -> bool {
        held.push(p);
        if *left == 0 {
            return true;
        }
        *left -= 1;
        if p.children.iter().any(|c| find(c, left, held)) {
            return true;
        }
        held.pop();
        false
    }
    let mut held = Vec::new();
    find(root, &mut ((part * count as f64) as usize), &mut held);
    held
}

fn all<'a>(p: &'a Rc<Piece>, n: &'a Node, out: &mut Vec<(&'a Rc<Piece>, &'a Node)>) {
    out.push((p, n));
    for (p, n) in p.children.iter().zip(&n.children) {
        all(p, n, out);
    }
}

/// placed puts the box of a piece in the place of its number.
fn placed(mark: &Value, boxes: &[Value]) -> Value {
    let items = mark.as_list().unwrap();
    if items.len() < 2 || items[0] == "fade".into() {
        return mark.clone();
    }
    let own = &boxes[items[1].as_number().unwrap() as usize];
    if items[0] == "line".into() {
        let corner = own.as_list().unwrap();
        let place = list([corner[0].clone(), corner[1].clone(), items[2].clone(), items[3].clone()]);
        return list(["fill".into(), place, Value::Number(0.0), items[4].clone()]);
    }
    list([items[0].clone(), own.clone()].into_iter().chain(items[2..].iter().cloned()))
}

fn alike(a: &Value, b: &Value) -> bool {
    match (a, b) {
        (Value::Number(a), Value::Number(b)) => (a - b).abs() <= 0.011, // two numbers of two digits
        (Value::List(a), Value::List(b)) => a.len() == b.len() && a.iter().zip(b.iter()).all(|(a, b)| alike(a, b)),
        _ => a == b,
    }
}

#[test]
fn boxes_and_marks_are_the_ones_of_chrome() {
    let root = format!("{}/../../", env!("CARGO_MANIFEST_DIR"));
    let tokens = read(&format!("{root}contracts/ui/tokens.json"));
    let x = Expander::new(&read(&format!("{root}contracts/ui/components.json")), &tokens).unwrap();
    let measure = squares();
    let cases = read(&std::env::var("CASES").unwrap_or(format!("{root}tests/pieces/boxes.json")));
    let cases = cases.as_list().unwrap();
    assert!(cases.len() > 500);
    let color = |hex| Color::parse(hex).unwrap();
    let theme = || Colors::from([("accent".into(), [color("#0a6"), color("#1fb")]), ("text".into(), [color("#210"), color("#fed")])]);
    let names = ["X", "XXXX", "XX\u{200b}XXXXX\u{200b}XXX", "XXXXXXXXXXXXXXXXXXXXXXXX", "a", "b"];
    let (mut total, mut wrong, mut marks, mut unlike) = (0, 0, 0, 0);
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
        let part = |name: &str| above(&p, c.get(name).as_number().unwrap(), count);
        let seen = Seen {
            dark: *c.get("dark") == Value::Bool(true),
            themes: names.map(|name| (name, theme())).into(),
            hovered: part("hover"),
            focused: part("focus"),
        };
        let mut pieces = Vec::new();
        all(&p, &view.children[0], &mut pieces);
        let number = |v: &Value| v.as_number().unwrap();
        for (point, hit) in c.get("points").as_list().unwrap().iter().zip(c.get("hits").as_list().unwrap().iter()) {
            if hit.is_null() {
                continue;
            }
            let at = point.as_list().unwrap();
            let path = x.hit(&p, &view.children[0], &seen, number(&at[0]), number(&at[1])).unwrap();
            let got = path.last().map_or(-1.0, |p| pieces.iter().position(|(q, _)| Rc::ptr_eq(p, q)).unwrap() as f64);
            assert_eq!(got, number(hit), "case {i} at {point}");
        }
        for want in c.get("rooms").as_list().unwrap().iter() {
            let want = want.as_list().unwrap();
            let (piece, node) = pieces[number(&want[0]) as usize];
            let got = room(piece, node);
            assert!((0..2).all(|k| (got[k] - number(&want[k + 1])).abs() <= 1.0), "case {i}: {got:?}, want {want:?}"); // Chrome gives whole numbers
        }
        let mut got = Recorder::default();
        x.paint(&p, &view.children[0], &seen, &mut got).unwrap();
        let want: Vec<Value> = c.get("marks").as_list().unwrap().iter().map(|m| placed(m, boxes)).collect();
        marks += want.len();
        if let Some(k) =
            (0..want.len().max(got.0.len())).find(|&k| !matches!((got.0.get(k), want.get(k)), (Some(a), Some(b)) if alike(a, b)))
        {
            unlike += 1;
            if unlike < 8 {
                eprintln!("case {i} {}, mark {k}\n got {:?}\nwant {:?}", c.get("element"), got.0.get(k), want.get(k));
            }
        }
    }
    println!("{total} boxes and {marks} marks in {} cases, {wrong} cases differ in a box and {unlike} in a mark", cases.len());
    assert_eq!((wrong, unlike), (0, 0));
}
