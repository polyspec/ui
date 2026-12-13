//! A box out of the flow is laid out from the start of the writing of its parent, whatever the axes of the parent are. So the
//! parent gives its own facts in these terms, and nothing here knows of a reversed axis.

use super::align::{Alignment, Direction, Overflow, Place};
use super::compute::{Frame, Input, Node};
use super::number::*;
use super::style::{X, Y, autos, lengths};

/// Holder is what a parent gives to a box out of the flow.
#[derive(Clone, Copy)]
pub(super) struct Holder {
    /// The box that the insets count from.
    pub area: Pair,
    /// The start and the end of the padding box of the parent, seen from the area.
    pub limits: Sides<f64>,
    pub rtl: bool,
    /// Where the box stands without insets: a point in each axis, and the side of the box that stands on it.
    pub standing: [(f64, Alignment); 2],
    /// The start of the area, from the start of the border box of the parent.
    pub origin: Pair,
    /// The size of that border box.
    pub whole: Pair,
}

impl Node {
    /// holder gives the facts that do not depend on the box. The edges of the frame are mirrored on the axes that run backwards.
    pub(super) fn holder(&self, f: &Frame, size: Pair, flip: [bool; 2]) -> Holder {
        let rtl = self.style.rtl;
        let back = [flip[X] != rtl, flip[Y]];
        let (border, gutter) = (mirror(f.border, back), mirror(f.gutter, back));
        let area = [X, Y].map(|a| size[a] - sum(&border)[a] - sum(&gutter)[a]);
        Holder {
            area,
            limits: [X, Y].map(|a| match (self.hides(), back[a]) {
                // What scrolls has no end on the side where its content flows out.
                (true, true) => [f64::NEG_INFINITY, area[a]],
                (true, false) => [0.0, f64::INFINITY],
                _ => [0.0, area[a]],
            }),
            rtl,
            standing: [(0.0, Place::Start.into()); 2],
            origin: [X, Y].map(|a| border[a][0] + gutter[a][0]),
            whole: size,
        }
    }

    pub(super) fn absolute(&self, h: &Holder) {
        if self.style.display == "none" {
            return self.hide();
        }
        let backwards = [h.rtl, false];
        let along = |vertical| Direction { vertical, rtl: h.rtl, own: self.style.rtl, reversed: false };
        let inset = mirror(lengths(&self.style.inset, h.area), backwards);
        let room = h.room(&inset);
        let mut b = OutOfFlow {
            node: self,
            holder: h,
            frame: self.frame(h.area, room),
            auto: mirror(autos(&self.style.margin), backwards),
            inset,
            own: [along(false).resolve(&self.style.justify_self), along(true).resolve(&self.style.align_self)],
        };
        b.frame.margin = mirror(b.frame.margin, backwards);
        let (size, margin) = (b.measure(room), sum(&b.frame.margin));
        let at = [X, Y].map(|a| {
            let at = h.origin[a] + b.at(a, size[a] + margin[a]) + b.frame.margin[a][0];
            if backwards[a] { h.whole[a] - at - size[a] } else { at }
        });
        self.set(at, size);
    }
}

impl Holder {
    fn room(&self, inset: &Sides<f64>) -> Pair {
        [X, Y].map(|a| {
            let (area, [first, second]) = (self.area[a], inset[a]);
            if known(first) || known(second) {
                return area - or_zero(first) - or_zero(second);
            }
            // The room runs from the standing point to the edge, or to both sides of it.
            let (point, word) = self.standing[a];
            match word.place {
                Place::End => point,
                Place::Center => 2.0 * smaller(point, area - point),
                _ => area - point,
            }
        })
    }
}

struct OutOfFlow<'a> {
    node: &'a Node,
    holder: &'a Holder,
    frame: Frame,
    auto: Sides<bool>,
    inset: Sides<f64>,
    own: [Alignment; 2],
}

impl OutOfFlow<'_> {
    /// held says whether both insets of an axis are given.
    fn held(&self, a: usize) -> bool {
        self.inset[a].iter().all(|v| known(*v))
    }

    /// measure gives the used size and lays out what is inside.
    fn measure(&self, room: Pair) -> Pair {
        let (n, f, margin) = (self.node, &self.frame, sum(&self.frame.margin));
        let mut size = n.fill(f, f.size);
        size = [X, Y].map(|a| f.clamp(a, size[a]));
        for a in [X, Y] {
            let ratio = a == Y && n.style.ratio > 0.0 && known(size[X]);
            if !known(size[a]) && self.held(a) && self.own[a].fills() && !ratio {
                size[a] = f.clamp(a, positive(positive(room[a]) - margin[a]));
                size = n.fill(f, size);
            }
        }
        size = [X, Y].map(|a| f.limit(a, size[a]));
        let room = [X, Y].map(|a| positive(room[a] - margin[a]));
        let mut input = Input { known: size, parent: self.holder.area, room, ..Input::default() };
        let loose = !known(size[Y]);
        if !known(size[X]) || loose {
            let got = n.compute(input).size;
            size = [X, Y].map(|a| or(size[a], f.limit(a, got[a])));
        }
        (input.known, input.loose[Y], input.again, input.last) = (size, loose, loose, true);
        n.compute(input);
        size
    }

    /// at gives the place of the margin box, of the size outer, from the start of the area.
    fn at(&self, a: usize, outer: f64) -> f64 {
        let (area, [first, second]) = (self.holder.area[a], self.inset[a]);
        if self.held(a) {
            return self.between(a, outer);
        }
        if known(first) {
            return first;
        }
        if known(second) {
            return area - second - outer;
        }
        let (point, word) = self.holder.standing[a];
        let at = match word.place {
            Place::End => point - outer,
            Place::Center => {
                let half = smaller(point, area - point);
                point + (unit(half - outer / 2.0) - half)
            }
            _ => point,
        };
        if word.overflow == Overflow::Safe { positive(at) } else { at }
    }

    /// between places a box that both insets hold.
    fn between(&self, a: usize, outer: f64) -> f64 {
        let (low, high) = (self.inset[a][0], self.holder.area[a] - self.inset[a][1]);
        let (free, own) = (positive(high - low) - outer, self.own[a]);
        match self.auto[a] {
            [true, false] => return low + free, // this margin may be negative
            [false, false] => {}
            auto => return low + own.within(free, auto, false),
        }
        let mut at = low + own.offset(free, false);
        if free >= 0.0 || own.place == Place::Normal || own.overflow == Overflow::Unsafe {
            return at;
        }
        // What is aligned and does not fit moves into the box of the parent, as far as it can.
        let [start, end] = self.holder.limits[a];
        // Of one in the middle, rounding has cut both sides.
        let edge = larger(low, high);
        let far = if own.place == Place::Center { edge - unit(free / 2.0) } else { edge + at - low - free };
        at -= positive(far - larger(end, edge));
        larger(at, smaller(start, low))
    }
}
