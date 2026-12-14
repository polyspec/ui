use std::rc::Rc;

use crate::core::Error;
use crate::expand::{Expander, Piece};
use crate::layout::Node;
use crate::paint::{Canvas, Color, Place, View, Words};
use crate::value::Value;

impl Expander {
    /// hit gives the piece at a point and all that hold it, the outermost first. An icon, and words that cannot be chosen, are never it, but what
    /// holds them. It is the last one that is drawn there, so what a person sees is
    /// what they press.
    pub fn hit(&self, p: &Rc<Piece>, n: &Node, view: &dyn View, x: f64, y: f64) -> Result<Vec<Rc<Piece>>, Error> {
        let mut finder = Finder { x, y, open: true, found: None };
        self.paint(p, n, view, &mut finder)?;
        let mut path = Vec::new();
        if let Some(found) = finder.found {
            path_to(p, &found, &mut path);
        }
        Ok(path)
    }
}

fn path_to(p: &Rc<Piece>, wanted: &Rc<Piece>, path: &mut Vec<Rc<Piece>>) -> bool {
    path.push(p.clone());
    let found = Rc::ptr_eq(p, wanted) || p.children.iter().any(|c| path_to(c, wanted, path));
    if !found {
        path.pop();
    }
    found
}

impl Place {
    /// has tells whether a point is in a place and not cut off by its round corners.
    fn has(&self, x: f64, y: f64) -> bool {
        let (r, right, bottom) = (self.radius, self.x + self.w, self.y + self.h);
        if x < self.x || y < self.y || x >= right || y >= bottom {
            return false;
        }
        let dx = (self.x + r - x).max(x - (right - r)).max(0.0);
        let dy = (self.y + r - y).max(y - (bottom - r)).max(0.0);
        r == 0.0 || dx * dx + dy * dy <= r * r
    }
}

/// A finder is a canvas that draws nothing and remembers the last piece at a point.
struct Finder {
    x: f64,
    y: f64,
    /// The point is in all that clips now.
    open: bool,
    found: Option<Rc<Piece>>,
}

impl Canvas for Finder {
    fn piece(&mut self, place: Place, piece: &Rc<Piece>) {
        let only_seen = match &*piece.kind {
            "icon" => true,
            "text" => piece.css.get("userSelect").is_none_or(|v| *v != "text".into()),
            _ => false,
        };
        if self.open && !only_seen && place.has(self.x, self.y) {
            self.found = Some(piece.clone());
        }
    }
    fn clip(&mut self, place: Place, draw: &mut dyn FnMut(&mut dyn Canvas)) {
        let before = self.open;
        self.open = before && place.has(self.x, self.y);
        draw(self);
        self.open = before;
    }
    fn fade(&mut self, _: f64, draw: &mut dyn FnMut(&mut dyn Canvas)) {
        draw(self);
    }
    fn shadow(&mut self, _: Place) {}
    fn fill(&mut self, _: Place, _: Color) {}
    fn border(&mut self, _: Place, _: [f64; 4], _: Color, _: bool) {}
    fn outline(&mut self, _: Place, _: Color) {}
    fn text(&mut self, _: Place, _: &Words) {}
    fn icon(&mut self, _: Place, _: &str, _: Color, _: bool) {}
    fn image(&mut self, _: Place, _: &str) {}
    fn field(&mut self, _: Place, _: &Rc<Piece>, _: &Words) {}
    fn view(&mut self, _: Place, _: &str) {}
}

/// room gives how far what a piece holds can be scrolled in x and y.
pub fn room(p: &Piece, n: &Node) -> [f64; 2] {
    let scrolls = scrolls(p);
    if scrolls == [false; 2] {
        return [0.0; 2];
    }
    let mut end = [0.0f64; 2];
    reach(p, n, [0.0, 0.0], &mut end);
    for (child, node) in p.children.iter().zip(&n.children) {
        // The padding at the end is after the last one of the flow.
        if child.css.get("position").is_none_or(|v| *v != "absolute".into()) {
            let [x, y, w, h] = node.place();
            end[0] = end[0].max(x + w + n.style.padding[0][1].value);
            end[1] = end[1].max(y + h + n.style.padding[1][1].value);
        }
    }
    let [_, _, w, h] = n.place();
    std::array::from_fn(|i| if scrolls[i] { (end[i] - [w, h][i]).max(0.0) } else { 0.0 })
}

/// scrolls tells whether a piece scrolls in x and in y.
pub(crate) fn scrolls(p: &Piece) -> [bool; 2] {
    match overflow(p) {
        "auto" => [true, true],
        "auto hidden" => [true, false],
        "hidden auto" => [false, true],
        _ => [false; 2],
    }
}

fn overflow(p: &Piece) -> &str {
    p.css.get("overflow").and_then(Value::as_text).map_or("visible", |v| v)
}

fn reach(p: &Piece, n: &Node, at: [f64; 2], end: &mut [f64; 2]) {
    for (child, node) in p.children.iter().zip(&n.children) {
        let [x, y, mut w, mut h] = node.place();
        let at = [at[0] + x, at[1] + y];
        if let Some(measure) = node.measure.as_ref().filter(|_| overflow(child) == "visible") {
            let (wide, high, _) = measure(w); // words that find no room go on under their box
            (w, h) = (w.max(wide), h.max(high));
        }
        if let Some(edge) = child.css.get("borderWidth").and_then(Value::as_list).filter(|_| overflow(child) == "visible") {
            let side = |i: usize| edge.get(i).and_then(Value::as_number).unwrap_or(0.0); // a border has its own room where the box has none
            (w, h) = (w.max(side(1) + side(3)), h.max(side(0) + side(2)));
        }
        if w > 0.0 && h > 0.0 {
            *end = [end[0].max(at[0] + w), end[1].max(at[1] + h)];
        }
        if overflow(child) == "visible" {
            reach(child, node, at, end);
        }
    }
}
