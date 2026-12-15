use std::collections::BTreeMap;
use std::rc::Rc;

use crate::act::{room, scrolls};
use crate::behave::{
    Act, Keyed, action, after, before, beside, disabled, drag, dragged, find, first, keyed, layers, leaves, lift, middle, part, pressed,
    reveal, stands, stepped, steps, takes, written,
};
use crate::core::Error;
use crate::expand::{Expander, Piece};
use crate::layout::{Node, compute};
use crate::paint::{Canvas, Colors, Place, View};
use crate::place::Measure;
use crate::value::Value;

/// A piece as it is laid out.
struct Laid {
    piece: Rc<Piece>,
    /// A name that a piece keeps from one screen to the next.
    name: Rc<str>,
    holder: Option<usize>,
    place: [f64; 4],
    /// How far it scrolls.
    room: [f64; 2],
    /// The width of its second child.
    knob: f64,
}

struct Layer {
    at: Rc<str>,
    /// What took the keys before it.
    back: Rc<str>,
}

struct Drag {
    name: Rc<str>,
    from: [f64; 2],
    value: f64,
}

/// A session is a screen that a person uses: it lays out and draws what the application shows, and what takes an event tells what it did.
/// The host gives it the pointer, the wheel, the keys and the words that its own place of writing holds.
pub struct Session {
    pub dark: bool,
    /// It stands in a page that the application draws, which has the keys beside it.
    pub part: bool,
    /// Where the window is around a part, in the points of the part: the page of its layers.
    pub window: Place,
    /// The themes of the application.
    pub themes: BTreeMap<Rc<str>, Colors>,
    x: Rc<Expander>,
    measure: Measure,
    acts: Vec<Act>,
    screen: Value,
    size: [f64; 2],
    page: Rc<Piece>,
    node: Option<Node>,
    laid: Vec<Laid>,
    named: BTreeMap<Rc<str>, usize>,
    placed: BTreeMap<*const Piece, usize>,
    focus: Rc<str>,
    /// The stops before the place where the keys were, while the screen keeps them and nothing takes them.
    lost: Option<Vec<Rc<str>>>,
    /// What takes the keys is shown: a key brought them there, or it is a field.
    seen: bool,
    opened: Option<Rc<str>>,
    open: Vec<Layer>,
    /// The words of a field that is being written in.
    draft: Option<String>,
    scroll: BTreeMap<Rc<str>, [f64; 2]>,
    hover: Vec<Rc<str>>,
    down: Vec<Rc<str>>,
    /// The press began beside the layer on top, so it only leaves that layer.
    away: bool,
    drag: Option<Drag>,
}

/// How a person sees the page now.
struct Now<'a> {
    of: &'a Session,
    focused: Vec<*const Piece>,
    hovered: Vec<*const Piece>,
}

impl View for Now<'_> {
    fn dark(&self) -> bool {
        self.of.dark
    }
    fn theme(&self, name: &str) -> Option<&Colors> {
        self.of.themes.get(name)
    }
    fn hovered(&self, p: &Piece) -> bool {
        self.hovered.contains(&std::ptr::from_ref(p))
    }
    fn focused(&self, p: &Piece) -> bool {
        self.focused.contains(&std::ptr::from_ref(p))
    }
    fn scroll(&self, p: &Piece) -> (f64, f64) {
        let [x, y] = self.of.placed.get(&std::ptr::from_ref(p)).map_or([0.0; 2], |&i| self.of.at(i));
        (x, y)
    }
}

impl Session {
    /// new makes a session without a screen.
    /// restyle gives the session the components in other tokens, such as the colors of another theme. The next show draws with them, and what
    /// takes the keys, the words that are being written, the open layers and the places of scrolling stay.
    pub fn restyle(&mut self, x: Rc<Expander>) {
        self.x = x;
    }

    pub fn new(x: Rc<Expander>, measure: Measure) -> Session {
        Session {
            dark: false,
            part: false,
            window: Place { x: 0.0, y: 0.0, w: 0.0, h: 0.0, radius: 0.0 },
            themes: BTreeMap::new(),
            x,
            measure,
            acts: Vec::new(),
            screen: Value::Null,
            size: [0.0; 2],
            page: Rc::default(),
            node: None,
            laid: Vec::new(),
            named: BTreeMap::new(),
            placed: BTreeMap::new(),
            focus: "".into(),
            lost: None,
            seen: false,
            opened: None,
            open: Vec::new(),
            draft: None,
            scroll: BTreeMap::new(),
            hover: Vec::new(),
            down: Vec::new(),
            away: false,
            drag: None,
        }
    }

    /// show lays a screen out in a room. What takes the keys, the words that are being written and the places of scrolling stay.
    pub fn show(&mut self, screen: &Value, width: f64, height: f64) -> Result<(), Error> {
        let mut page = lift(self.x.expand(screen)?);
        let past = self.past();
        (self.screen, self.size) = (screen.clone(), [width, height]);
        if let Some(opened) = self.opened.clone() {
            let opener = search(&page, &|p| p.at == opened && !part(p, "press").get("open").is_null());
            match (opener, find(screen, "", &opened)) {
                (Some(opener), Some(element)) => {
                    let box_of = |l: &&Laid| l.piece.at == opened && *part(&l.piece, "role") == "combobox".into();
                    let wide = self.laid.iter().find(box_of).map_or(0.0, |l| l.place[2]);
                    let list = self.x.options(&opener, element, wide)?;
                    Rc::make_mut(&mut page).children.push(list);
                }
                _ => self.opened = None,
            }
        }
        let (mut node, around) = (self.x.place(&page, &self.measure)?, self.around());
        for (p, n) in page.children.iter().zip(&mut node.children).skip(1) {
            let css = if over_all(p) {
                vec![("left", around.x), ("top", around.y), ("width", around.w), ("height", around.h)]
            } else {
                vec![("left", 0.0), ("top", 0.0)]
            };
            for (word, v) in css {
                n.style.set(word, &format!("{v}px")).or_else(crate::expand::wrong)?;
            }
        }
        compute(&mut node, width, height);
        (self.laid, self.named, self.placed) = (Vec::new(), BTreeMap::new(), BTreeMap::new());
        self.lay(&page, &node, None, &mut BTreeMap::new());
        (self.page, self.node) = (page, Some(node));
        for name in self.scroll.keys().cloned().collect::<Vec<_>>() {
            self.go(&name, [0.0; 2]);
        }
        self.stand();
        self.find_at(-1.0, -1.0)?; // finds every fault of the page

        let (before, seen) = (self.focus.clone(), self.seen);
        if self.taker().is_none() && !self.focus.is_empty() {
            (self.focus, self.draft, self.seen, self.lost) = ("".into(), None, false, Some(past));
        }
        let page = self.page.clone();
        let now = layers(&page).split_off(1);
        let mut gone = None;
        self.open.retain(|o| {
            let stays = now.iter().any(|p| p.at == o.at);
            if !stays && gone.is_none() {
                gone = Some(o.back.clone());
            }
            stays
        });
        for p in now {
            if !self.open.iter().any(|o| o.at == p.at) {
                self.open.push(Layer { at: p.at.clone(), back: before.clone() });
                if let Some(p) = first(p) {
                    self.take(&p, seen);
                }
            }
        }
        if let Some(p) = gone.filter(|_| self.focus.is_empty()).and_then(|name| self.piece(&name)) {
            self.take(&p, seen);
        }
        Ok(())
    }

    fn lay(&mut self, p: &Rc<Piece>, n: &Node, holder: Option<usize>, count: &mut BTreeMap<String, usize>) {
        let name = format!("{} {}", p.kind, p.at);
        let nth = count.entry(name.clone()).or_default();
        *nth += 1;
        let (name, i): (Rc<str>, _) = (format!("{name} {nth}").into(), self.laid.len());
        let knob = n.children.get(1).map_or(0.0, |n| n.place()[2]);
        self.laid.push(Laid { piece: p.clone(), name: name.clone(), holder, place: n.place(), room: room(p, n), knob });
        self.named.insert(name, i);
        self.placed.insert(Rc::as_ptr(p), i);
        for (p, n) in p.children.iter().zip(&n.children) {
            self.lay(p, n, Some(i), count);
        }
    }

    fn piece(&self, name: &str) -> Option<Rc<Piece>> {
        self.named.get(name).map(|&i| self.laid[i].piece.clone())
    }

    /// past are the stops before what has the keys.
    fn past(&self) -> Vec<Rc<str>> {
        let (Some(focus), Some(top)) = (self.taker(), layers(&self.page).last().copied().cloned()) else { return Vec::new() };
        before(&top, &focus).iter().map(|p| self.laid[self.placed[&Rc::as_ptr(p)]].name.clone()).collect()
    }

    /// onward is where a Tab goes when what had the keys is gone: on from the stop before it, or nothing beyond the last or the first one.
    fn onward(&self, lost: &[Rc<str>], shift: bool) -> Option<Rc<Piece>> {
        let top = layers(&self.page).last().copied()?.clone();
        let from = lost.iter().rev().filter_map(|name| self.piece(name)).find(|p| stands(&top, p));
        if shift { from } else { after(&top, from.as_ref()) }
    }

    /// holds tells whether the screen has the keys, also while nothing in it takes them.
    pub fn holds(&self) -> bool {
        !self.focus.is_empty() || self.lost.is_some()
    }

    /// taker is the piece that has the keys.
    fn taker(&self) -> Option<Rc<Piece>> {
        self.piece(&self.focus).filter(|p| takes(p))
    }

    /// at is how far a piece is scrolled.
    fn at(&self, i: usize) -> [f64; 2] {
        self.scroll.get(&self.laid[i].name).copied().unwrap_or_default()
    }

    /// go scrolls a piece to a whole point, as far as what it holds goes.
    fn go(&mut self, name: &Rc<str>, by: [f64; 2]) -> bool {
        let Some(&i) = self.named.get(name) else {
            self.scroll.remove(name);
            return false;
        };
        let was = self.at(i);
        let now = std::array::from_fn(|k| (was[k] + by[k]).min(self.laid[i].room[k]).max(0.0).round());
        self.scroll.insert(name.clone(), now);
        now != was
    }

    /// around is the page of the layers: the window around a part, else the page of the screen.
    fn around(&self) -> Place {
        let [w, h] = self.size;
        if self.part { self.window } else { Place { x: 0.0, y: 0.0, w, h, radius: 0.0 } }
    }

    /// stand puts every layer that has an anchor beside it.
    fn stand(&mut self) {
        for k in 1..self.page.children.len() {
            let layer = &self.page.children[k];
            if over_all(layer) {
                continue;
            }
            let anchor = layer.css.get("anchor").and_then(Value::as_text);
            let anchor = anchor.and_then(|name| self.laid.iter().position(|l| l.piece.at == *name));
            let anchor = anchor.map_or(Place { x: 0.0, y: 0.0, w: 0.0, h: 0.0, radius: 0.0 }, |i| self.rect(i));
            let i = self.placed[&Rc::as_ptr(layer)];
            let [_, _, w, h] = self.laid[i].place;
            let [x, y] = beside(anchor, [w, h], self.around(), self.x.token("layer", "gap"), self.x.token("layer", "edge"));
            self.laid[i].place = [x, y, w, h];
            if let Some(node) = &self.node {
                node.children[k].stand(x, y);
            }
        }
    }

    fn rect(&self, i: usize) -> Place {
        let [mut x, mut y, w, h] = self.laid[i].place;
        let mut holder = self.laid[i].holder;
        while let Some(i) = holder {
            let (at, place) = (self.at(i), self.laid[i].place);
            (x, y, holder) = (x + place[0] - at[0], y + place[1] - at[1], self.laid[i].holder);
        }
        Place { x, y, w, h, radius: 0.0 }
    }

    /// pieces are all pieces of the page with the place where each is now, a holder before what it holds.
    pub fn pieces(&self) -> impl Iterator<Item = (&Rc<Piece>, Place)> {
        self.laid.iter().enumerate().map(|(i, l)| (&l.piece, self.rect(i)))
    }

    /// scrolled is how far a piece is scrolled in x and in y.
    pub fn scrolled(&self, piece: &Rc<Piece>) -> [f64; 2] {
        self.placed.get(&Rc::as_ptr(piece)).map_or([0.0; 2], |&i| self.at(i))
    }

    /// focus is the piece that takes the keys. A host puts its place of writing into the place of a field that has them, with the words of the field.
    pub fn focus(&self) -> Option<(Rc<Piece>, String)> {
        let p = self.taker()?;
        let words = self.draft.clone().unwrap_or_else(|| p.text());
        Some((p, words))
    }

    /// seen tells whether what takes the keys is shown.
    pub fn seen(&self) -> bool {
        self.seen
    }

    /// paint draws the page as it is now, without the layers of a part.
    pub fn paint(&self, canvas: &mut dyn Canvas) -> Result<(), Error> {
        let Some(node) = &self.node else { return Ok(()) };
        if self.part {
            return self.x.paint(&self.page.children[0], &node.children[0], &self.now(), canvas);
        }
        self.x.paint(&self.page, node, &self.now(), canvas)
    }

    /// layered tells whether something stands over the screen.
    pub fn layered(&self) -> bool {
        self.page.children.len() > 1
    }

    /// paint_layers draws the layers of a part, which the application lets stand over everything in its window.
    pub fn paint_layers(&self, canvas: &mut dyn Canvas) -> Result<(), Error> {
        let Some(node) = &self.node else { return Ok(()) };
        let now = self.now();
        self.page.children.iter().zip(&node.children).skip(1).try_for_each(|(p, n)| self.x.paint(p, n, &now, canvas))
    }

    fn now(&self) -> Now<'_> {
        let (mut focused, mut i) = (Vec::new(), self.named.get(&self.focus).copied().filter(|_| self.seen));
        while let Some(k) = i {
            focused.push(Rc::as_ptr(&self.laid[k].piece));
            i = self.laid[k].holder;
        }
        let hovered = self.hover.iter().filter_map(|name| self.piece(name)).map(|p| Rc::as_ptr(&p)).collect();
        Now { of: self, focused, hovered }
    }

    /// find_at gives the pieces at a point, the innermost first.
    fn find_at(&self, x: f64, y: f64) -> Result<Vec<Rc<Piece>>, Error> {
        let Some(node) = &self.node else { return Ok(Vec::new()) };
        let mut path = self.x.hit(&self.page, node, &self.now(), x, y)?;
        path.reverse();
        Ok(path)
    }

    fn hit(&self, x: f64, y: f64) -> Vec<Rc<Piece>> {
        self.find_at(x, y).unwrap_or_default() // show found every fault of the page
    }

    fn names(&self, path: &[Rc<Piece>]) -> Vec<Rc<str>> {
        path.iter().map(|p| self.laid[self.placed[&Rc::as_ptr(p)]].name.clone()).collect()
    }

    /// take gives the keys to a piece, and scrolls until it is seen.
    fn take(&mut self, p: &Rc<Piece>, seen: bool) {
        let Some(&i) = self.placed.get(&Rc::as_ptr(p)) else { return };
        self.give(&self.laid[i].name.clone(), seen);
        self.reveal(i);
    }

    /// reveal scrolls until a piece is seen.
    fn reveal(&mut self, i: usize) {
        let mut holder = self.laid[i].holder;
        while let Some(h) = holder {
            if scrolls(&self.laid[h].piece) != [false; 2] {
                let (a, b) = (self.rect(i), self.rect(h));
                self.go(&self.laid[h].name.clone(), [reveal(a.x, a.w, b.x, b.w), reveal(a.y, a.h, b.y, b.h)]);
            }
            holder = self.laid[h].holder;
        }
        self.stand();
    }

    /// caret scrolls what holds the piece with the keys until it is seen, as Chrome brings a caret into sight.
    fn caret(&mut self) {
        let Some(i) = self.laid.iter().position(|l| l.name == self.focus) else { return };
        let mut holder = self.laid[i].holder;
        while let Some(h) = holder {
            if scrolls(&self.laid[h].piece) != [false; 2] {
                let (a, b) = (self.rect(i), self.rect(h));
                self.go(&self.laid[h].name.clone(), [middle(a.x, a.w, b.x, b.w), middle(a.y, a.h, b.y, b.h)]);
            }
            holder = self.laid[h].holder;
        }
        self.stand();
    }

    /// give moves the keys. A field of a number writes when they leave it, and shows its value again when its words are none.
    fn give(&mut self, name: &Rc<str>, seen: bool) {
        if *name != self.focus {
            self.commit();
        }
        (self.focus, self.lost) = (name.clone(), None);
        self.seen = self.piece(name).is_some_and(|p| seen || &*p.kind == "field");
    }

    fn commit(&mut self) {
        let (Some(p), Some(draft)) = (self.piece(&self.focus), self.draft.take()) else { return };
        self.acts.extend(written(&p, &draft).filter(|_| !part(&p, "number").is_null()));
        self.acts.extend(action(&p, "done"));
    }

    /// down is a press of the pointer, moved its way and up its end. A press counts where it ends on the piece on which it began. One beside
    /// the layer on top leaves that layer.
    pub fn down(&mut self, x: f64, y: f64) -> Vec<Act> {
        let path = self.hit(x, y);
        self.down = self.names(&path);
        let page = self.page.clone();
        let all = layers(&page);
        self.away = all.len() > 1 && !path.iter().any(|p| Rc::ptr_eq(p, all[all.len() - 1]));
        if self.away {
            self.leave(action(all[all.len() - 1], "escape"));
            return std::mem::take(&mut self.acts);
        }
        let first = path.iter().find(|p| takes(p) || disabled(p));
        if let Some(p) = first.filter(|p| p.content.contains_key("drag")) {
            let value = part(p, "drag").get("value").as_number().unwrap_or(0.0);
            self.drag = Some(Drag { name: self.names(std::slice::from_ref(p))[0].clone(), from: [x, y], value });
            self.pull(x, y, true);
        }
        let name = path.iter().position(|p| takes(p)).map_or_else(|| "".into(), |i| self.down[i].clone());
        self.give(&name, self.seen && self.focus == name);
        std::mem::take(&mut self.acts)
    }

    /// pull gives the value of the drag at a point: held while it goes on, and unless it is the one at the start when it ends.
    fn pull(&mut self, x: f64, y: f64, held: bool) {
        let Some(going) = &self.drag else { return };
        let Some(&i) = self.named.get(&going.name) else { return };
        let (place, own) = (self.rect(i), &self.laid[i]);
        if own.piece.content.contains_key("drag") {
            let start = going.value.into();
            let before = if held { part(&own.piece, "drag").get("value") } else { &start };
            let to = dragged(&own.piece, place.x, place.w, own.knob, going.from, [x, y], going.value);
            self.acts.extend(to.and_then(|to| drag(&own.piece, to, before, held)));
        }
    }

    pub fn moved(&mut self, x: f64, y: f64) -> Vec<Act> {
        self.pull(x, y, true);
        self.hover = self.names(&self.hit(x, y));
        std::mem::take(&mut self.acts)
    }

    pub fn up(&mut self, x: f64, y: f64) -> Vec<Act> {
        self.pull(x, y, false);
        if self.drag.take().is_none() && !self.away {
            let path = self.hit(x, y);
            let names = self.names(&path);
            let pressed_one = path.iter().zip(&names).find(|(p, name)| self.down.contains(name) && (takes(p) || disabled(p)));
            if let Some((p, _)) = pressed_one {
                self.run(pressed(p));
            }
        }
        std::mem::take(&mut self.acts)
    }

    /// cancel ends a press that the system takes away: a drag gives the value at its start back, and nothing is pressed.
    pub fn cancel(&mut self) -> Vec<Act> {
        let going = self.drag.take();
        if let Some((going, &i)) = going.as_ref().and_then(|going| Some((going, self.named.get(&going.name)?))) {
            let own = &self.laid[i].piece;
            if own.content.contains_key("drag") {
                self.acts.extend(drag(own, going.value, part(own, "drag").get("value"), true));
            }
        }
        self.down.clear();
        std::mem::take(&mut self.acts)
    }

    /// press presses a piece of the page for a program, which has no pointer.
    pub fn press(&mut self, p: &Rc<Piece>) -> Vec<Act> {
        if takes(p) && &*p.kind == "field" {
            self.take(p, true);
        } else if takes(p) {
            self.run(pressed(p));
        }
        std::mem::take(&mut self.acts)
    }

    /// step changes the value of a piece that a drag changes, as an arrow does, for a program or assistive technology: up, or down.
    pub fn step(&mut self, p: &Rc<Piece>, up: bool) -> Vec<Act> {
        let arrow = self.x.token("move", "arrow");
        self.run(Keyed { act: stepped(p, if up { 1.0 } else { -1.0 }, arrow), ..Keyed::default() });
        std::mem::take(&mut self.acts)
    }

    /// again lays the same screen out. It had no fault when it was shown.
    fn again(&mut self) {
        let (screen, [width, height]) = (self.screen.clone(), self.size);
        let _ = self.show(&screen, width, height);
    }

    fn leave(&mut self, act: Option<Act>) {
        if self.opened.take().is_some() {
            self.again();
        } else {
            self.acts.extend(act);
        }
    }

    fn run(&mut self, did: Keyed) {
        if let Some(p) = &did.focus {
            self.take(p, true);
        }
        if did.leave {
            self.leave(did.act);
        } else if let Some(p) = did.open {
            self.opened = Some(p.at.clone());
            self.again();
        } else if did.act.is_some() {
            if self.opened.take().is_some() {
                self.again();
            }
            self.acts.extend(did.act);
        }
    }

    /// wheel scrolls the innermost piece at the pointer that can go on in that direction.
    pub fn wheel(&mut self, x: f64, y: f64, dx: f64, dy: f64) {
        for (axis, by) in [[dx, 0.0], [0.0, dy]].into_iter().enumerate() {
            let path = self.hit(x, y);
            for (p, name) in path.iter().zip(self.names(&path)) {
                if by[axis] != 0.0 && scrolls(p)[axis] && self.go(&name, by) {
                    break;
                }
            }
        }
        self.stand();
    }

    /// key is a key by its name on the web: Tab, Enter, Escape, `ArrowDown`, Home or " ". It tells whether the key was one of the kit. Another
    /// one belongs to the place of writing, to a view or to the application.
    pub fn key(&mut self, key: &str, shift: bool) -> (Vec<Act>, bool) {
        let focus = self.taker();
        if let Some(lost) = self.lost.clone().filter(|_| key == "Tab")
            && let Some(p) = self.onward(&lost, shift)
        {
            self.take(&p, true);
            return (std::mem::take(&mut self.acts), true);
        }
        if self.part
            && (focus.is_none() && (self.lost.is_none() || key == "Tab") && layers(&self.page).len() == 1
                || leaves(&self.page, focus.as_ref(), key, shift))
        {
            return (self.blur(), false);
        }
        let writes = focus.as_ref().is_some_and(|p| &*p.kind == "field");
        if writes && key == "Enter" {
            self.commit();
        }
        let did = keyed(&self.page.clone(), focus.as_ref(), key, shift, self.x.token("move", "arrow"));
        self.seen |= focus.is_some();
        let known = did.is_some();
        self.run(did.unwrap_or_default());
        if writes && (key.starts_with("Arrow") || key == "Home" || key == "End") {
            self.caret(); // a key that moves the caret shows it, as Chrome shows a caret
        }
        let known = known || (!writes || key.starts_with("Page")) && self.wander(key);
        (std::mem::take(&mut self.acts), known)
    }

    /// enter gives the keys to the first stop of a part, or to the last one when they come from behind it. It says whether there is one.
    pub fn enter(&mut self, back: bool) -> bool {
        let did = keyed(&self.page.clone(), None, "Tab", back, 0.0).unwrap_or_default();
        let found = did.focus.is_some();
        self.run(did);
        found
    }

    /// blur takes the keys away. A field of a number writes its words.
    pub fn blur(&mut self) -> Vec<Act> {
        self.give(&"".into(), false);
        std::mem::take(&mut self.acts)
    }

    /// wander scrolls by a key what holds the piece with the keys, or else the last place of a press.
    fn wander(&mut self, key: &str) -> bool {
        let mut here = self.down.clone();
        if let Some(&i) = self.named.get(&self.focus) {
            here = std::iter::successors(Some(i), |&i| self.laid[i].holder).map(|i| self.laid[i].name.clone()).collect();
        }
        for name in here {
            let Some(&i) = self.named.get(&name) else { continue };
            let (by, can) = (steps(key, self.laid[i].place[3], self.x.token("move", "scroll")), scrolls(&self.laid[i].piece));
            if (0..2).any(|k| by[k] != 0.0 && can[k]) && self.go(&name, by) {
                self.stand();
                return true;
            }
        }
        false
    }

    /// write gives the words of the field that has the keys, at every change.
    pub fn write(&mut self, words: &str) -> Vec<Act> {
        let Some(p) = self.taker().filter(|p| &*p.kind == "field") else { return Vec::new() };
        self.reveal(self.placed[&Rc::as_ptr(&p)]);
        self.draft = Some(words.into());
        if !part(&p, "number").is_null() {
            return Vec::new();
        }
        vec![Act::Set { at: p.at.clone(), set: part(&p, "set").as_text().cloned().unwrap_or_default(), to: words.into(), held: false }]
    }
}

/// over_all tells whether a layer stands over all of the page, and not beside an anchor.
fn over_all(p: &Piece) -> bool {
    p.css.get("anchor").is_some_and(|v| *v == "page".into())
}

fn search(p: &Rc<Piece>, is: &dyn Fn(&Piece) -> bool) -> Option<Rc<Piece>> {
    if is(p) { Some(p.clone()) } else { p.children.iter().find_map(|c| search(c, is)) }
}
