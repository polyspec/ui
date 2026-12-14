use std::rc::Rc;

use crate::core::{Error, fail};
use crate::deep;
use crate::paint::{Color, Colors};
use crate::value::{Object, Value};

/// A piece is one of box, text, icon, field, image and view with its values read: what a drawing function gets.
#[derive(Clone, Debug, Default)]
pub struct Piece {
    pub kind: Rc<str>,
    /// The element that the piece is of: its `id`, or the way to it from the one that holds it, such as `/children/0`.
    pub at: Rc<str>,
    pub css: Object,
    /// What changes while the pointer is over the piece.
    pub hover: Object,
    /// What changes while the piece takes the keys.
    pub focus: Object,
    pub content: Object,
    pub children: Vec<Rc<Piece>>,
}

impl Piece {
    /// text is the words of a text or a field, as they are drawn: those of a number too. A piece without words has none.
    pub fn text(&self) -> String {
        self.content.get("text").filter(|own| !own.is_null()).map_or_else(String::new, |own| text(own).to_string())
    }
}

struct Variant {
    when: Object,
    css: Object,
}

struct Template {
    piece: Rc<str>,
    each: Rc<str>,
    slot: Rc<str>,
    when: Object,
    css: Object,
    variants: Vec<Variant>,
    content: Object,
    children: Vec<Template>,
}

struct Property {
    name: Rc<str>,
    values: Value,
    default: Value,
}

struct Recipe {
    props: Vec<Property>,
    root: Template,
}

/// The content of a piece, without what decides about the piece itself.
const CONTENT: [&str; 20] = [
    "text",
    "runs",
    "icon",
    "image",
    "view",
    "placeholder",
    "name",
    "rows",
    "secret",
    "set",
    "role",
    "label",
    "checked",
    "value",
    "press",
    "drag",
    "number",
    "enter",
    "done",
    "escape",
];

/// wrong is the error of an element or a contract that the kit does not know.
pub(crate) fn wrong<T>(message: impl Into<String>) -> Result<T, Error> {
    Err(fail("UNKNOWN_LOOK", message))
}

fn object(v: &Value) -> Object {
    v.as_object().map(|o| (**o).clone()).unwrap_or_default()
}

fn list(v: &Value) -> &[Value] {
    v.as_list().map_or(&[], |l| l)
}

impl Template {
    fn new(v: &Value) -> Template {
        Template {
            piece: v.word("piece").into(),
            each: v.word("each").into(),
            slot: v.word("slot").into(),
            when: object(v.get("when")),
            css: object(v.get("css")),
            variants: list(v.get("variants")).iter().map(|v| Variant { when: object(v.get("when")), css: object(v.get("css")) }).collect(),
            content: CONTENT.iter().filter(|n| !v.get(n).is_null()).map(|n| (Rc::from(*n), v.get(n).clone())).collect(),
            children: list(v.get("children")).iter().map(Template::new).collect(),
        }
    }
}

/// An expander turns the elements of a screen into pieces. It reads only its input, so equal input gives equal pieces.
pub struct Expander {
    components: std::collections::BTreeMap<Rc<str>, Recipe>,
    tokens: Value,
    colors: Colors,
    hue: Vec<Color>,
}

struct Scope<'a> {
    name: &'a str,
    at: &'a Rc<str>,
    props: &'a Object,
    item: Option<&'a Object>,
}

impl Scope<'_> {
    fn prop(&self, name: &str) -> &Value {
        self.props.get(name).unwrap_or(Value::NULL)
    }

    fn item(&self, name: &str) -> &Value {
        self.item.and_then(|i| i.get(name)).unwrap_or(Value::NULL)
    }

    fn matches(&self, when: &Object, state: &str) -> bool {
        when.iter().all(|(key, wanted)| {
            if &**key == "state" {
                return wanted.as_text().is_some_and(|w| &**w == state);
            }
            let v = key.strip_prefix("item.").map_or_else(|| self.prop(key), |part| self.item(part));
            match wanted {
                Value::Bool(w) => holds(v) == *w,
                Value::Object(_) => matches!((v, wanted.get("above")), (Value::Number(n), Value::Number(above)) if n > above),
                Value::List(l) => l.contains(v),
                w => v == w,
            }
        })
    }
}

/// holds tells whether a value says something.
pub(crate) fn holds(v: &Value) -> bool {
    match v {
        Value::Null => false,
        Value::Bool(b) => *b,
        Value::Text(s) => !s.is_empty(),
        Value::List(l) => !l.is_empty(),
        _ => true,
    }
}

pub(crate) fn text(v: &Value) -> Rc<str> {
    v.as_text().cloned().unwrap_or_else(|| v.to_string().into())
}

/// behave reads what a press writes, so a host only writes it. What is disabled takes nothing.
fn behave(content: &mut Object, s: &Scope) {
    if *s.prop("disabled") == Value::Bool(true) && ["press", "drag", "set"].iter().any(|name| content.contains_key(*name)) {
        content.retain(|name, _| !matches!(&**name, "press" | "drag" | "set" | "enter" | "done"));
        content.insert("disabled".into(), true.into());
    }
    let Some(press) = content.get("press") else { return };
    let set = press.get("set").clone();
    let (Some(name), true) = (set.as_text(), press.get("open").is_null()) else { return };
    let now = s.prop(name).as_number().unwrap_or(0.0);
    let number = |name: &str| press.get(name).as_number();
    let to: Value = if let Some(add) = number("add") {
        tidy(now + add).min(number("max").unwrap_or(f64::INFINITY)).into()
    } else if let Some(take) = number("take") {
        tidy(now - take).max(number("min").unwrap_or(f64::NEG_INFINITY)).into()
    } else if *press.get("to") == "not".into() {
        (!holds(s.prop(name))).into()
    } else {
        return;
    };
    content.insert("press".into(), [("set", set), ("to", to)].into());
}

/// tidy gives a number without what adding parts of two leaves behind its sixth digit.
pub(crate) fn tidy(n: f64) -> f64 {
    (n * 1e6 + 0.5).floor() / 1e6
}

impl Expander {
    /// new reads the contracts components.json and tokens.json.
    pub fn new(components: &Value, tokens: &Value) -> Result<Expander, Error> {
        let Some(all) = components.as_object() else { return wrong("components: there is no object") };
        let color = |v: &Value| Color::parse(v.as_text().map_or("", |s| s));
        let hue = list(tokens.get("hue")).iter().map(color).collect::<Result<Vec<_>, _>>()?;
        if hue.is_empty() {
            return wrong("tokens: there is no hue");
        }
        let mut colors = Colors::new();
        for (name, pair) in &object(tokens.get("color")) {
            colors.insert(name.clone(), [color(pair.get("light"))?, color(pair.get("dark"))?]);
        }
        colors.insert("onHue".into(), [color(tokens.get("onHue"))?; 2]);
        let recipe = |c: &Value| Recipe {
            props: object(c.get("props"))
                .into_iter()
                .map(|(name, p)| Property { name, values: p.get("values").clone(), default: p.get("default").clone() })
                .collect(),
            root: Template::new(c.get("root")),
        };
        Ok(Expander { components: all.iter().map(|(name, c)| (name.clone(), recipe(c))).collect(), tokens: tokens.clone(), colors, hue })
    }

    /// step gives the size and the height of a line of a step of text.
    pub(crate) fn step(&self, name: &str) -> [f64; 2] {
        let size = list(self.tokens.get("text").get(name));
        std::array::from_fn(|i| size.get(i).and_then(Value::as_number).unwrap_or(0.0))
    }

    pub(crate) fn token(&self, family: &str, name: &str) -> f64 {
        self.tokens.get(family).get(name).as_number().unwrap_or(0.0)
    }

    pub(crate) fn colors(&self) -> &Colors {
        &self.colors
    }

    pub(crate) fn hue(&self, at: usize) -> Color {
        self.hue[at % self.hue.len()]
    }

    /// expand turns one element into a piece: {"component": "Text", "props": {"text": "a"}, "weight": 1}. A property of components holds elements.
    pub fn expand(&self, element: &Value) -> Result<Rc<Piece>, Error> {
        self.expand_at(element, "".into())
    }

    pub(crate) fn expand_at(&self, element: &Value, at: Rc<str>) -> Result<Rc<Piece>, Error> {
        let at = element.get("id").as_text().cloned().unwrap_or(at);
        let name = element.word("component");
        let Some(c) = self.components.get(name) else { return wrong(format!("no component {name}")) };
        let mut props: Object = c.props.iter().map(|p| (p.name.clone(), p.default.clone())).collect();
        if let Some(given) = element.get("props").as_object() {
            for (k, v) in &**given {
                let Some(p) = c.props.iter().find(|p| p.name == *k) else { return wrong(format!("{name} has no property {k}")) };
                if v.is_null() {
                    continue;
                }
                if p.values.as_list().is_some_and(|l| !l.contains(v)) {
                    return wrong(format!("{name}.{k} is not one of {}: {v}", p.values));
                }
                props.insert(k.clone(), v.clone());
            }
        }
        let mut out = Vec::new();
        deep(|| self.pieces(&c.root, &Scope { name, at: &at, props: &props, item: None }, &mut out))?;
        if out.is_empty() {
            return wrong(format!("{name} shows nothing"));
        }
        let mut piece = out.swap_remove(0);
        let weight = element.get("weight");
        if weight.as_number().is_some_and(|w| w != 0.0) {
            Rc::make_mut(&mut piece).css.extend([
                ("flexGrow".into(), weight.clone()),
                ("flexBasis".into(), 0.0.into()),
                ("minWidth".into(), 0.0.into()),
            ]);
        }
        Ok(piece)
    }

    fn pieces(&self, t: &Template, s: &Scope, out: &mut Vec<Rc<Piece>>) -> Result<(), Error> {
        if !t.each.is_empty() && s.item.is_none() {
            for v in list(s.prop(&t.each)) {
                let mut item = object(v);
                let own = v.get("value");
                item.insert("selected".into(), (!own.is_null() && own == s.prop("value")).into());
                self.pieces(t, &Scope { item: Some(&item), ..*s }, out)?;
            }
            return Ok(());
        }
        if !s.matches(&t.when, "") {
            return Ok(());
        }
        if &*t.piece == "slot" {
            let given = s.prop(&t.slot);
            let one = std::slice::from_ref(given);
            let mut css = Object::new();
            self.css(&mut css, &t.css, s)?;
            let many = given.as_list().is_some();
            for (i, element) in if given.is_null() { &[] } else { given.as_list().map_or(one, |l| l) }.iter().enumerate() {
                let at = if many { format!("{}/{}/{i}", s.at, t.slot) } else { format!("{}/{}", s.at, t.slot) };
                let mut piece = self.expand_at(element, at.into())?;
                Rc::make_mut(&mut piece).css.extend(css.iter().map(|(k, v)| (k.clone(), v.clone())));
                out.push(piece);
            }
            return Ok(());
        }
        let css = self.look(t, s, "")?;
        let state = |name: &str| -> Result<Object, Error> {
            let mut other = self.look(t, s, name)?;
            other.retain(|word, v| css.get(word) != Some(v));
            Ok(other)
        };
        let mut piece =
            Piece { kind: t.piece.clone(), at: s.at.clone(), hover: state("hover")?, focus: state("focus")?, ..Piece::default() };
        for (name, source) in &t.content {
            let v = self.content(source, s)?;
            if holds(&v) || matches!(v, Value::Bool(false)) {
                piece.content.insert(name.clone(), v);
            }
        }
        behave(&mut piece.content, s);
        for child in &t.children {
            self.pieces(child, s, &mut piece.children)?;
        }
        piece.css = css;
        out.push(Rc::new(piece));
        Ok(())
    }

    fn look(&self, t: &Template, s: &Scope, state: &str) -> Result<Object, Error> {
        let mut out = Object::new();
        self.css(&mut out, &t.css, s)?;
        for v in &t.variants {
            if s.matches(&v.when, state) {
                self.css(&mut out, &v.css, s)?;
            }
        }
        Ok(out)
    }

    fn css(&self, out: &mut Object, css: &Object, s: &Scope) -> Result<(), Error> {
        for (word, v) in css {
            let read = self.read(v, s)?;
            if !read.is_null() {
                out.insert(word.clone(), read);
            }
        }
        Ok(())
    }

    /// read gives the value of one word of a look.
    fn read(&self, v: &Value, s: &Scope) -> Result<Value, Error> {
        let Some(o) = v.as_object() else { return Ok(v.clone()) };
        if let Some(name) = v.get("prop").as_text() {
            let p = s.prop(name);
            return if v.get("map").is_null() { Ok(p.clone()) } else { self.read(v.get("map").get(&text(p)), s) };
        }
        if let Some(name) = v.get("item").as_text() {
            return Ok(s.item(name).clone());
        }
        if let Some(color) = o.get("color") {
            return Ok([("color", self.read(color, s)?), ("part", self.read(v.get("part"), s)?)].into());
        }
        if o.contains_key("part") {
            let number = |name: &str, missing: f64| -> Result<f64, Error> {
                Ok(self.read(v.get(name), s)?.as_number().filter(|n| n.is_finite()).unwrap_or(missing))
            };
            let (at, from, to) = (number("part", 0.0)?, number("from", 0.0)?, number("to", 1.0)?);
            let share = if to > from { ((at - from) / (to - from)).clamp(0.0, 1.0) } else { 0.0 };
            return Ok([("share", if holds(v.get("rest")) { 1.0 - share } else { share }.into())].into());
        }
        if let Some(seed) = o.get("hue") {
            let seed = self.read(seed, s)?;
            let sum: u64 = if seed.is_null() { 0 } else { text(&seed).chars().map(u64::from).sum() };
            return Ok([("hue", ((sum % self.hue.len() as u64) as f64).into())].into());
        }
        if let Some(each) = o.get("repeat") {
            return Ok([("repeat", self.read(each, s)?)].into());
        }
        wrong(format!("{}: {v} is no value of a look", s.name))
    }

    /// content reads the content of a piece: values at any depth, and for a list the first one that holds something.
    fn content(&self, v: &Value, s: &Scope) -> Result<Value, Error> {
        if let Some(l) = v.as_list() {
            for w in &**l {
                let read = self.content(w, s)?;
                if holds(&read) {
                    return Ok(read);
                }
            }
            return Ok(Value::Null);
        }
        let Some(o) = v.as_object() else { return Ok(v.clone()) };
        if !v.get("prop").is_null() || !v.get("item").is_null() {
            return self.read(v, s);
        }
        if let Some(part) = v.get("chosen").as_text() {
            let chosen = list(s.prop("options")).iter().find(|option| option.get("value") == s.prop("value"));
            return Ok(chosen.map_or(Value::Null, |option| option.get(part).clone()));
        }
        if v.get("when").as_text().is_some_and(|name| !holds(s.prop(name))) {
            return Ok(Value::Null);
        }
        let mut out = Object::new();
        for (key, w) in &**o {
            if &**key != "when" {
                let read = self.content(w, s)?;
                if !read.is_null() {
                    out.insert(key.clone(), read);
                }
            }
        }
        if o.contains_key("action") && !out.get("action").is_some_and(holds) {
            return Ok(Value::Null);
        }
        Ok(out.into())
    }
}
