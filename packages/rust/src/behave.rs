use std::rc::Rc;

use crate::core::Error;
use crate::expand::{Expander, Piece, holds, text, tidy};
use crate::paint::Place;
use crate::value::Value;

/// What a person did to an element: a property gets a value, or an action runs. The application does it and shows the screen again.
#[derive(Clone, Debug, PartialEq)]
pub enum Act {
    /// A property gets a value. A held one comes from a drag that goes on, so it may still change.
    Set {
        at: Rc<str>,
        set: Rc<str>,
        to: Value,
        held: bool,
    },
    Run {
        at: Rc<str>,
        action: Value,
    },
}

/// What a key or a press does: another piece takes the keys, something happens, a list of options opens, or the layer on top is left.
#[derive(Default)]
pub(crate) struct Keyed {
    pub focus: Option<Rc<Piece>>,
    pub open: Option<Rc<Piece>>,
    pub act: Option<Act>,
    pub leave: bool,
}

pub(crate) fn part<'a>(p: &'a Piece, name: &str) -> &'a Value {
    p.content.get(name).unwrap_or(Value::NULL)
}

fn role(p: &Piece) -> &str {
    part(p, "role").as_text().map_or("", |r| r)
}

fn number(v: &Value, missing: f64) -> f64 {
    v.as_number().unwrap_or(missing)
}

/// lift takes what stands over the page out of its place and puts it after the page, in its order.
pub(crate) fn lift(mut main: Rc<Piece>) -> Rc<Piece> {
    fn walk(p: &mut Rc<Piece>, over: &mut Vec<Rc<Piece>>) {
        let p = Rc::make_mut(p);
        p.children.retain_mut(|c| {
            let up = c.css.contains_key("anchor");
            if up {
                over.push(c.clone());
            } else {
                walk(c, over);
            }
            !up
        });
    }
    let mut over = Vec::new();
    walk(&mut main, &mut over);
    let mut i = 0;
    while i < over.len() {
        let mut one = over[i].clone(); // one that stands over the page may hold the next one
        walk(&mut one, &mut over);
        over[i] = one;
        i += 1;
    }
    Rc::make_mut(&mut main).css.extend([("flexGrow".into(), 1.0.into()), ("minHeight".into(), 0.0.into())]);
    let css = [("flexDirection", "column"), ("alignItems", "stretch"), ("width", "100%"), ("height", "100%")];
    let css = css.map(|(word, v)| (word.into(), v.into())).into();
    over.insert(0, main);
    Rc::new(Piece { kind: "box".into(), at: "page".into(), css, children: over, ..Piece::default() })
}

/// layers are the parts of a page that take the keys, the top one last. A tooltip takes none.
pub(crate) fn layers(page: &Piece) -> Vec<&Rc<Piece>> {
    page.children.iter().filter(|p| role(p) != "tooltip").collect()
}

impl Expander {
    /// options is the list of the options of a piece that opens one, as a layer. Every option writes the value of the element of that piece.
    pub(crate) fn options(&self, opener: &Piece, element: &Value, width: f64) -> Result<Rc<Piece>, Error> {
        let (open, set) = (part(opener, "press").word("open"), part(opener, "press").get("set"));
        let props = element.get("props");
        let now = props.get(set.as_text().map_or("", |s| s));
        let all = props.get(open).as_list().map_or(&[][..], |l| l);
        let item = |o: &Value| -> Value {
            let title = if o.get("label").is_null() { o.get("value") } else { o.get("label") };
            let chosen = !o.get("value").is_null() && o.get("value") == now;
            let props: Value = [("title", text(title).into()), ("icon", o.get("icon").clone()), ("selected", chosen.into())].into();
            [("component", "Item".into()), ("props", props)].into()
        };
        let items: Vec<Value> = all.iter().map(item).collect();
        let child: Value = [("component", "Column".into()), ("props", [("children", items.into())].into())].into();
        let props: Value = [("anchor", opener.at.clone().into()), ("name", props.get("name").clone()), ("child", child)].into();
        let element: Value = [("component", "Popover".into()), ("props", props)].into();
        // The list is a part of the element, and not of the data of its row.
        let at = match opener.at.split_once('@') {
            Some((id, row)) => format!("{id}/{open}@{row}"),
            None => format!("{}/{open}", opener.at),
        };
        let mut list = self.expand_at(&element, at.into())?;
        let own = Rc::make_mut(&mut list);
        own.css.insert("minWidth".into(), width.into());
        own.content.insert("role".into(), "listbox".into());
        for (item, o) in Rc::make_mut(&mut own.children[0]).children.iter_mut().zip(all) {
            let item = Rc::make_mut(item);
            item.at = opener.at.clone();
            item.css.insert("cursor".into(), "pointer".into());
            let press: Value = [("set", set.clone()), ("to", o.get("value").clone())].into();
            item.content.extend([
                ("role".into(), "option".into()),
                ("checked".into(), (o.get("value") == now).into()),
                ("value".into(), o.get("value").clone()),
                ("press".into(), press),
            ]);
        }
        Ok(list)
    }
}

/// takes tells whether a piece takes the keys.
pub(crate) fn takes(p: &Piece) -> bool {
    ["press", "drag", "set"].iter().any(|name| p.content.contains_key(*name))
}

pub(crate) fn disabled(p: &Piece) -> bool {
    holds(part(p, "disabled"))
}

/// members are the pieces of one kind beside each other. They are one stop, and the arrows go from one to the next.
fn members(holder: &Piece) -> Vec<&Rc<Piece>> {
    let all: Vec<_> = holder.children.iter().filter(|c| takes(c) && matches!(role(c), "radio" | "tab" | "option" | "listitem")).collect();
    if all.len() > 1 { all } else { Vec::new() }
}

fn within(p: &Rc<Piece>, wanted: &Rc<Piece>) -> bool {
    Rc::ptr_eq(p, wanted) || p.children.iter().any(|c| within(c, wanted))
}

/// leaves says whether a Tab goes beyond the last stop of a page, or beyond the first one.
pub(crate) fn leaves(page: &Piece, focus: Option<&Rc<Piece>>, key: &str, shift: bool) -> bool {
    let all = layers(page);
    if key != "Tab" || all.len() != 1 {
        return false;
    }
    let mut list = Vec::new();
    stops(all[0], focus, &mut list);
    let end = if shift { list.first() } else { list.last() };
    end.is_none_or(|end| focus.is_some_and(|p| Rc::ptr_eq(p, end)))
}

/// stops are the pieces that the Tab key reaches, in their order.
fn stops<'a>(top: &'a Rc<Piece>, focus: Option<&Rc<Piece>>, out: &mut Vec<&'a Rc<Piece>>) {
    if takes(top) {
        out.push(top);
    }
    let group = members(top);
    let chosen = focus.and_then(|f| group.iter().find(|m| within(m, f)));
    let chosen = chosen.or_else(|| group.iter().find(|m| *part(m, "checked") == Value::Bool(true))).or(group.first());
    for c in &top.children {
        if chosen.is_some_and(|m| Rc::ptr_eq(m, c)) || !group.iter().any(|m| Rc::ptr_eq(m, c)) {
            stops(c, focus, out);
        }
    }
}

/// stands tells whether a piece stands in another one and takes the keys.
pub(crate) fn stands(top: &Rc<Piece>, p: &Rc<Piece>) -> bool {
    takes(p) && within(top, p)
}

/// before are the stops before a piece.
pub(crate) fn before(top: &Rc<Piece>, focus: &Rc<Piece>) -> Vec<Rc<Piece>> {
    let mut all = Vec::new();
    stops(top, Some(focus), &mut all);
    let at = all.iter().position(|p| Rc::ptr_eq(p, focus)).unwrap_or(0);
    all[..at].iter().map(|p| (*p).clone()).collect()
}

/// after is the stop after a piece, or the first one.
pub(crate) fn after(top: &Rc<Piece>, from: Option<&Rc<Piece>>) -> Option<Rc<Piece>> {
    let mut all = Vec::new();
    stops(top, from, &mut all);
    let at = from.and_then(|from| all.iter().position(|p| Rc::ptr_eq(p, from))).map_or(0, |i| i + 1);
    all.get(at).map(|p| (*p).clone())
}

/// first is the piece that takes the keys when a layer opens: the chosen option, else the first field, else the first stop.
pub(crate) fn first(top: &Rc<Piece>) -> Option<Rc<Piece>> {
    let mut all = Vec::new();
    stops(top, None, &mut all);
    let option = all.iter().find(|p| role(p) == "option");
    option.or_else(|| all.iter().find(|p| &*p.kind == "field")).or(all.first()).map(|p| (*p).clone())
}

fn group<'a>(top: &'a Rc<Piece>, focus: &Rc<Piece>) -> Option<Vec<&'a Rc<Piece>>> {
    let all = members(top);
    if all.iter().any(|m| Rc::ptr_eq(m, focus)) {
        return Some(all);
    }
    top.children.iter().find_map(|c| group(c, focus))
}

pub(crate) fn action(p: &Piece, name: &str) -> Option<Act> {
    let action = part(p, name).get("action");
    (!action.is_null()).then(|| Act::Run { at: p.at.clone(), action: action.clone() })
}

/// pressed is what a press of a piece does.
pub(crate) fn pressed(p: &Rc<Piece>) -> Keyed {
    let v = part(p, "press");
    if v.is_null() {
        return Keyed::default();
    }
    if !v.get("open").is_null() {
        return Keyed { open: Some(p.clone()), ..Keyed::default() };
    }
    let act = match v.get("set").as_text() {
        Some(set) => Act::Set { at: p.at.clone(), set: set.clone(), to: v.get("to").clone(), held: false },
        None => Act::Run { at: p.at.clone(), action: v.get("action").clone() },
    };
    Keyed { act: Some(act), ..Keyed::default() }
}

/// written is what the words of a field write when the field is left or Enter is pressed: a field of a number writes only a number, within its ends.
pub(crate) fn written(p: &Piece, words: &str) -> Option<Act> {
    let ends = part(p, "number");
    let words = words.trim();
    let digits = |s: &str| !s.is_empty() && s.bytes().all(|b| b.is_ascii_digit());
    let plain = words.strip_prefix('-').unwrap_or(words);
    if ends.is_null() || !plain.split_once('.').map_or_else(|| digits(plain), |(whole, rest)| digits(whole) && digits(rest)) {
        return None;
    }
    let n = tidy(words.parse().ok()?);
    let to: Value = n.min(number(ends.get("max"), f64::INFINITY)).max(number(ends.get("min"), f64::NEG_INFINITY)).into();
    (to != *part(p, "text")).then(|| Act::Set {
        at: p.at.clone(),
        set: part(p, "set").as_text().cloned().unwrap_or_default(),
        to,
        held: false,
    })
}

/// drag writes the value of a drag, unless it is the one of before.
pub(crate) fn drag(p: &Piece, to: f64, before: &Value, held: bool) -> Option<Act> {
    let to: Value = to.into();
    (to != *before).then(|| Act::Set { at: p.at.clone(), set: part(p, "drag").get("set").as_text().cloned().unwrap_or_default(), to, held })
}

/// bounded is the value of a drag within its ends.
fn bounded(d: &Value, to: f64) -> f64 {
    tidy(if d.get("axis").is_null() { to.min(number(d.get("max"), 100.0)).max(number(d.get("min"), 0.0)) } else { to.max(0.0) })
}

/// stepped is one step of the value of a piece that a drag changes, up for 1 and down for -1.
pub(crate) fn stepped(p: &Piece, by: f64, arrow: f64) -> Option<Act> {
    let d = part(p, "drag");
    let step = if d.get("axis").is_null() { number(d.get("step"), 1.0) } else { arrow };
    (!d.is_null()).then(|| drag(p, bounded(d, number(d.get("value"), 0.0) + by * step), d.get("value"), false)).flatten()
}

impl Piece {
    /// range is the value of a piece that a drag changes, with its least and its greatest one, or none for another piece.
    /// A piece that has no greatest one, such as a splitter, gives its value for it.
    pub fn range(&self) -> Option<[f64; 3]> {
        let d = part(self, "drag");
        let value = number(d.get("value"), 0.0);
        (!d.is_null()).then(|| {
            if d.get("axis").is_null() { [value, number(d.get("min"), 0.0), number(d.get("max"), 100.0)] } else { [value, 0.0, value] }
        })
    }
}

/// dragged is the value that a drag gives, or none. From and now are places of the pointer, value is the value at its start, and knob is the part of the length that goes along.
pub(crate) fn dragged(p: &Piece, x: f64, w: f64, knob: f64, from: [f64; 2], now: [f64; 2], value: f64) -> Option<f64> {
    let d = part(p, "drag");
    if !d.get("axis").is_null() {
        let i = usize::from(d.word("axis") != "vertical");
        return Some(bounded(d, value + now[i] - from[i]));
    }
    let (low, high, step) = (number(d.get("min"), 0.0), number(d.get("max"), 100.0), number(d.get("step"), 1.0));
    let room = w - knob;
    if high <= low || room <= 0.0 {
        return None;
    }
    let at = ((now[0] - x - knob / 2.0) / room).clamp(0.0, 1.0) * (high - low);
    Some(bounded(d, low + if step > 0.0 { (at / step + 0.5).floor() * step } else { at }))
}

/// keyed is what a key does to a page, or nothing when the key is none of the kit.
pub(crate) fn keyed(page: &Piece, focus: Option<&Rc<Piece>>, key: &str, shift: bool, arrow: f64) -> Option<Keyed> {
    let all = layers(page);
    let top = *all.last()?;
    let focus = focus.filter(|f| within(top, f));
    if key == "Escape" {
        return (all.len() > 1).then(|| Keyed { leave: true, act: action(top, "escape"), ..Keyed::default() });
    }
    if key == "Tab" {
        let mut list = Vec::new();
        stops(top, focus, &mut list);
        if list.is_empty() {
            return Some(Keyed::default());
        }
        let at = focus.and_then(|f| list.iter().position(|p| Rc::ptr_eq(p, f)));
        let next = match at {
            Some(i) if shift => (i + list.len() - 1) % list.len(),
            Some(i) => (i + 1) % list.len(),
            None if shift => list.len() - 1,
            None => 0,
        };
        return Some(Keyed { focus: Some(list[next].clone()), ..Keyed::default() });
    }
    let focus = focus?;
    if &*focus.kind == "field" {
        return action(focus, "enter").filter(|_| key == "Enter" && !shift).map(|act| Keyed { act: Some(act), ..Keyed::default() });
    }
    if key == "Enter" || key == " " {
        return focus.content.contains_key("press").then(|| pressed(focus));
    }
    let by = match key {
        "ArrowRight" | "ArrowDown" => 1.0,
        "ArrowLeft" | "ArrowUp" => -1.0,
        "Home" | "End" => 0.0,
        _ => return None,
    };
    let d = part(focus, "drag");
    if !d.is_null() {
        let (value, across) = (number(d.get("value"), 0.0), matches!(key, "ArrowLeft" | "ArrowRight"));
        let to = if !d.get("axis").is_null() {
            if by == 0.0 || across != (d.word("axis") == "vertical") {
                return None;
            }
            value + by * arrow
        } else {
            match key {
                "Home" => number(d.get("min"), 0.0),
                "End" => number(d.get("max"), 100.0),
                _ => value + if across { by } else { -by } * number(d.get("step"), 1.0),
            }
        };
        return Some(Keyed { act: drag(focus, bounded(d, to), d.get("value"), false), ..Keyed::default() });
    }
    if let Some(list) = group(top, focus) {
        let i = list.iter().position(|p| Rc::ptr_eq(p, focus)).unwrap_or(0);
        let next = list[match key {
            "Home" => 0,
            "End" => list.len() - 1,
            _ if by > 0.0 => (i + 1).min(list.len() - 1),
            _ => i.saturating_sub(1),
        }];
        if Rc::ptr_eq(next, focus) {
            return Some(Keyed::default());
        }
        let did = if role(next) == "radio" { pressed(next) } else { Keyed::default() };
        return Some(Keyed { focus: Some(next.clone()), ..did });
    }
    let opens = matches!(key, "ArrowDown" | "ArrowUp") && !part(focus, "press").get("open").is_null();
    opens.then(|| Keyed { open: Some(focus.clone()), ..Keyed::default() })
}

/// beside is where a layer stands: under what opened it, over it where only there is room, and within the page. In whole points.
pub(crate) fn beside(anchor: Place, size: [f64; 2], page: Place, gap: f64, edge: f64) -> [f64; 2] {
    let (under, over) = (anchor.y + anchor.h + gap, anchor.y - gap - size[1]);
    let top = if under + size[1] > page.y + page.h - edge && over >= page.y + edge { over } else { under };
    let keep = |v: f64, own: f64, from: f64, all: f64| (v.min(from + all - edge - own).max(from + edge) + 0.5).floor();
    [keep(anchor.x, size[0], page.x, page.w), keep(top, size[1], page.y, page.h)]
}

/// reveal is how far a holder scrolls on one axis until all of a thing is seen, or as much as finds room: not at all, or to the nearer edge.
pub(crate) fn reveal(at: f64, size: f64, from: f64, room: f64) -> f64 {
    let (before, after) = (at - from, at + size - from - room);
    if before >= 0.0 && after <= 0.0 || before <= 0.0 && after >= 0.0 {
        return 0.0;
    }
    if (before < 0.0) == (size <= room) { before } else { after }
}

/// middle is how far a holder scrolls on one axis until a caret is seen: not at all while all of it is seen, else until it stands in the
/// middle of the holder, as Chrome brings a caret into sight.
pub(crate) fn middle(at: f64, size: f64, from: f64, room: f64) -> f64 {
    if at >= from && at + size <= from + room {
        return 0.0;
    }
    at + size / 2.0 - from - room / 2.0
}

/// steps is how far a key scrolls in x and in y a piece of a height.
pub(crate) fn steps(key: &str, height: f64, step: f64) -> [f64; 2] {
    match key {
        "ArrowLeft" => [-step, 0.0],
        "ArrowRight" => [step, 0.0],
        "ArrowUp" => [0.0, -step],
        "ArrowDown" => [0.0, step],
        "PageUp" => [0.0, step - height],
        "PageDown" => [0.0, height - step],
        "Home" => [0.0, -1e9],
        "End" => [0.0, 1e9],
        _ => [0.0, 0.0],
    }
}

/// find is the element at a place of the screen, as a piece names it.
pub(crate) fn find<'a>(v: &'a Value, here: &str, at: &str) -> Option<&'a Value> {
    v.get("component").as_text()?;
    let here = v.get("id").as_text().map_or(here, |id| id);
    if here == at {
        return Some(v);
    }
    v.get("props").as_object()?.iter().find_map(|(name, p)| match p.as_list() {
        Some(list) => list.iter().enumerate().find_map(|(i, c)| find(c, &format!("{here}/{name}/{i}"), at)),
        None => find(p, &format!("{here}/{name}"), at),
    })
}
