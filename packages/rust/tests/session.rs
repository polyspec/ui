//! The steps went to Chrome as a mouse, a wheel and a keyboard send them. Every act, what takes the keys, every box and every place of scrolling
//! must be the same after every step. CASES names another file.

use std::rc::Rc;

mod common;

use common::{read, squares};
use polyspec_ui::{Act, Colors, Expander, Object, Session, Value};

fn list(items: impl IntoIterator<Item = Value>) -> Value {
    items.into_iter().collect::<Vec<_>>().into()
}

fn number(v: &Value) -> f64 {
    v.as_number().unwrap()
}

/// set gives an element of the screen another value, by its id or the way to it.
fn set(v: &Value, here: &str, at: &str, name: &Rc<str>, to: &Value) -> Value {
    let here = v.get("id").as_text().map_or(here, |id| id);
    let mut own = v.as_object().map(|o| (**o).clone()).unwrap();
    let mut props = v.get("props").as_object().map(|o| (**o).clone()).unwrap_or_default();
    if here == at {
        props.insert(name.clone(), to.clone());
    } else {
        for (prop, p) in &mut props {
            let is = |v: &Value| !v.get("component").is_null();
            if let Some(all) = p.as_list().filter(|all| all.iter().any(is)) {
                let next = all.iter().enumerate().map(|(i, c)| set(c, &format!("{here}/{prop}/{i}"), at, name, to));
                *p = list(next.collect::<Vec<_>>());
            } else if is(p) {
                *p = set(p, &format!("{here}/{prop}"), at, name, to);
            }
        }
    }
    own.insert("props".into(), props.into());
    own.into()
}

fn differs(s: &Session, acts: &[Value], want: &Value) -> Option<String> {
    let focus = s.focus().map(|(p, _)| p);
    let pieces: Vec<_> = s.pieces().collect();
    let at = focus.and_then(|f| pieces.iter().position(|(p, _)| Rc::ptr_eq(p, &f))).map_or(-1.0, |i| i as f64);
    let boxes = want.get("boxes").as_list().unwrap();
    let got = list([list(acts.to_vec()), at.into(), s.seen().into(), (pieces.len() as f64).into()]);
    let wanted = list([want.get("acts").clone(), want.get("focus").clone(), want.get("seen").clone(), (boxes.len() as f64).into()]);
    if got != wanted {
        return Some(format!("acts, focus, seen and pieces are {got}, and {wanted} in Chrome"));
    }
    let moved = pieces.iter().enumerate().map(|(i, (p, _))| (i, s.scrolled(p))).filter(|(_, at)| *at != [0.0; 2]);
    let moved = list(moved.map(|(i, [x, y])| list([i as f64, x, y].map(Value::Number))));
    if moved != *want.get("scroll") {
        return Some(format!("it is scrolled {moved}, and {} in Chrome", want.get("scroll")));
    }
    pieces.iter().zip(boxes.iter()).enumerate().find_map(|(i, ((p, b), want))| {
        let off = [b.x, b.y, b.w, b.h].iter().zip(want.as_list().unwrap().iter()).any(|(a, b)| (a - number(b)).abs() > 0.02);
        off.then(|| format!("box {i} {} is {b:?}, and {want} in Chrome", p.kind))
    })
}

struct Screen {
    s: Session,
    element: Value,
    size: [f64; 2],
    acts: Vec<Value>,
}

impl Screen {
    fn show(&mut self) {
        self.s.show(&self.element, self.size[0], self.size[1]).unwrap();
    }

    fn apply(&mut self, acts: Vec<Act>) {
        for act in acts {
            match act {
                Act::Run { at, action } => self.acts.push([("at", at.into()), ("action", action)].into()),
                Act::Set { at, set: name, to, held } => {
                    self.element = set(&self.element, "", &at, &name, &to);
                    let mut act = Object::from([("at".into(), at.into()), ("set".into(), name.into()), ("to".into(), to)]);
                    if held {
                        act.insert("held".into(), true.into());
                    }
                    self.acts.push(act.into());
                    self.show();
                }
            }
        }
    }

    /// The place of writing of a host tells the words when they change.
    fn type_in(&mut self, words: &Value) {
        if let (Some((p, now)), Some(words)) = (self.s.focus(), words.as_text())
            && &*p.kind == "field"
            && **words != *now
        {
            let acts = self.s.write(words);
            self.apply(acts);
        }
    }
}

#[test]
fn every_step_does_what_it_does_in_chrome() {
    let root = format!("{}/../../", env!("CARGO_MANIFEST_DIR"));
    let contract = |name| read(&format!("{root}contracts/ui/{name}.json"));
    let x = Rc::new(Expander::new(&contract("components"), &contract("tokens")).unwrap());
    let cases = read(&std::env::var("CASES").unwrap_or(format!("{root}tests/behavior/cases.json")));
    let (mut steps, mut wrong) = (0, 0);
    let cases = cases.as_list().unwrap();
    for (i, c) in cases.iter().enumerate() {
        let size = ["width", "height"].map(|name| number(c.get(name)));
        let mut on = Screen { s: Session::new(x.clone(), squares()), element: c.get("element").clone(), size, acts: Vec::new() };
        for name in ["X", "XXXX", "XX\u{200b}XXXXX\u{200b}XXX", "XXXXXXXXXXXXXXXXXXXXXXXX", "a", "b"] {
            on.s.themes.insert(name.into(), Colors::new());
        }
        on.show();
        let mut bad = differs(&on.s, &on.acts, c.get("first")).map(|d| format!("at first: {d}"));
        for one in c.get("steps").as_list().unwrap().iter() {
            if bad.is_some() {
                break;
            }
            let (step, then) = (one.get("step").as_list().unwrap(), one.get("then"));
            let point = |i: usize| step[i].as_list().map_or([0.0; 2], |p| [number(&p[0]), number(&p[1])]);
            on.acts.clear();
            steps += 1;
            match step[0].as_text().map_or("", |s| s) {
                what @ ("press" | "drag" | "cancel") => {
                    let from = point(1);
                    let mut acts = on.s.down(from[0], from[1]);
                    let to = if what == "press" { from } else { point(2) };
                    on.apply(std::mem::take(&mut acts));
                    if what != "press" {
                        let acts = on.s.moved(to[0], to[1]);
                        on.apply(acts);
                    }
                    let acts = if what == "cancel" { on.s.cancel() } else { on.s.up(to[0], to[1]) };
                    on.apply(acts);
                }
                "wheel" => on.s.wheel(point(1)[0], point(1)[1], number(&step[2]), number(&step[3])),
                "key" => {
                    let (acts, known) = on.s.key(step[1].as_text().unwrap(), step[2] == Value::Bool(true));
                    on.apply(acts);
                    if !known {
                        on.type_in(then.get("text"));
                    }
                }
                "show" => {
                    on.element = step[1].clone();
                    on.show();
                }
                _ => on.type_in(step.get(1).unwrap_or(&Value::Null)),
            }
            bad = differs(&on.s, &on.acts, then).map(|d| format!("after {}: {d}", one.get("step")));
        }
        if let Some(bad) = bad {
            wrong += 1;
            if wrong < 8 {
                eprintln!("case {i} {:.300}\n {bad:.900}", c.get("element").to_string());
            }
        }
    }
    println!("{} screens and {steps} steps, {wrong} differ", cases.len());
    assert_eq!(wrong, 0);
}

/// A part gives a Tab back at its two ends, and takes no key before it has been entered.
#[test]
fn a_part_gives_the_keys_back() {
    let x = Rc::new(Expander::new(&Value::parse(polyspec_ui::COMPONENTS).unwrap(), &Value::parse(polyspec_ui::TOKENS).unwrap()).unwrap());
    let mut s = Session::new(x, squares());
    s.part = true;
    let button = |id: &str| format!(r#"{{"component":"Button","id":"{id}","props":{{"label":"{id}","action":"a"}}}}"#);
    let screen = format!(r#"{{"component":"Row","props":{{"children":[{},{}]}}}}"#, button("a"), button("b"));
    s.show(&Value::parse(&screen).unwrap(), 300.0, 300.0).unwrap();
    let mut step = |enter: Option<bool>, shift: bool, known: bool, focus: Option<&str>| {
        if let Some(back) = enter {
            assert!(s.enter(back));
        }
        assert_eq!(s.key("Tab", shift).1, known);
        assert_eq!(s.focus().map(|(p, _)| p.at.to_string()).as_deref(), focus);
    };
    step(None, false, false, None);
    step(Some(false), false, true, Some("b"));
    step(None, false, false, None);
    step(Some(true), true, true, Some("a"));
    step(None, true, false, None);
}

/// A step of assistive technology changes a slider within its ends and gives it no keys.
#[test]
fn a_step_changes_a_slider() {
    let x = Rc::new(Expander::new(&Value::parse(polyspec_ui::COMPONENTS).unwrap(), &Value::parse(polyspec_ui::TOKENS).unwrap()).unwrap());
    let mut s = Session::new(x, squares());
    s.show(&Value::parse(r#"{"component":"Slider","id":"gap","props":{"value":9,"max":10,"step":2}}"#).unwrap(), 300.0, 300.0).unwrap();
    let slider = s.pieces().find(|(p, _)| &*p.at == "gap").map(|(p, _)| p.clone()).unwrap();
    assert_eq!(slider.range(), Some([9.0, 0.0, 10.0]));
    for (up, want) in [(true, 10.0), (false, 7.0)] {
        match &s.step(&slider, up)[..] {
            [Act::Set { to, held: false, .. }] => assert_eq!(*to, want.into()),
            acts => panic!("{} acts", acts.len()),
        }
    }
    assert!(s.focus().is_none());
}
