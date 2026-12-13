use std::cell::{Cell, OnceCell, RefCell};
use std::rc::Rc;

use super::align::Direction;
use super::block::Strut;
use super::number::*;
use super::style::{Length, Style, Unit, X, Y, lengths, resolve};
use crate::deep;

/// Measure gives the width, the height and the first baseline of the content of a node without children, such as text, for a width.
/// The width is infinite when the content may take all that it wants, and 0 when it must be as narrow as it can.
pub type Measure = Rc<dyn Fn(f64) -> (f64, f64, f64)>;

/// Node is one box.
#[derive(Default)]
pub struct Node {
    pub style: Style,
    pub children: Vec<Node>,
    pub measure: Option<Measure>,

    place: Cell<[f64; 4]>,
    /// What was computed since the last change.
    known: RefCell<Vec<Answer>>,
    /// The box around the own text, when that is an item.
    text: OnceCell<Box<Node>>,
}

/// The width that a scrolling axis takes from its box.
pub const SCROLLBAR: f64 = 15.0;

#[derive(Clone, Copy, PartialEq)]
pub(super) struct Input {
    pub known: Pair,
    pub parent: Pair,
    pub room: Pair,
    /// Known, but no base for the percentages of the children.
    pub loose: [bool; 2],
    /// The content has given the height and gives it anew: it breaks no columns.
    pub again: bool,
    /// The parent stacks blocks: margins collapse with those of the children.
    pub collapse: bool,
    /// The sizes of the style do not count: the parent asks for the content.
    pub content: bool,
    /// The first baseline counts, not only the size.
    pub baseline: bool,
    /// The children get their places too.
    pub last: bool,
}

impl Default for Input {
    fn default() -> Input {
        let (known, parent, room) = ([UNKNOWN; 2], [UNKNOWN; 2], [0.0; 2]);
        Input { known, parent, room, loose: [false; 2], again: false, collapse: false, content: false, baseline: false, last: false }
    }
}

impl Input {
    /// key makes an input comparable: NaN is not equal to itself.
    fn key(mut self) -> Input {
        for p in [&mut self.known, &mut self.parent, &mut self.room] {
            *p = p.map(|v| or(v, f64::MIN));
        }
        self
    }
}

/// Answer is an output with the input that gave it. A node gets few different inputs, so a list is faster than a map.
struct Answer {
    input: Input,
    output: Output,
}

#[derive(Clone, Copy)]
pub(super) struct Output {
    pub size: Pair,
    /// From the top of the border box to the first line; not known without one.
    pub baseline: f64,
    /// The margins of the children that collapse through the edges of the box.
    pub above: Strut,
    pub below: Strut,
    /// The box has no height, so all its margins are one.
    pub through: bool,
}

impl Output {
    pub fn new(size: Pair, baseline: f64) -> Output {
        Output { size, baseline, above: Strut::default(), below: Strut::default(), through: false }
    }
}

/// compute lays out a tree in a room of the given size; an infinite size leaves the axis to the content.
pub fn compute(root: &mut Node, width: f64, height: f64) {
    root.forget();
    let root = &*root;
    let mut room = [width, height];
    let parent = room.map(|v| if definite(v) { v } else { UNKNOWN });
    let b = root.frame(parent, room);
    let (mut input, margin) = (Input { parent, last: true, ..Input::default() }, sum(&b.margin));
    if !known(b.size[X]) && definite(width) && root.style.position != "absolute" && root.style.display != "inline-block" {
        input.known[X] = clamp(width - margin[X], b.min[X], b.max[X]);
    }
    for a in [X, Y] {
        room[a] -= margin[a];
    }
    input.room = room;
    let size = root.compute(input).size;
    root.set([b.margin[X][0], b.margin[Y][0]], size);
}

/// Frame holds the sizes of one node, all of the border box.
#[derive(Clone, Copy)]
pub(super) struct Frame {
    pub size: Pair,
    pub min: Pair,
    pub max: Pair,
    pub margin: Sides<f64>,
    pub padding: Sides<f64>,
    pub border: Sides<f64>,
    /// The room of the scrollbars.
    pub gutter: Sides<f64>,
    /// Padding, border and gutter of both sides.
    pub inset: Pair,
    /// Padding and border of both sides.
    pub edge: Pair,
}

impl Frame {
    /// limit holds a size between the limits, and never below the padding and the border.
    pub fn limit(&self, axis: usize, size: f64) -> f64 {
        at_least(self.clamp(axis, size), self.edge[axis])
    }

    pub fn clamp(&self, axis: usize, size: f64) -> f64 {
        clamp(size, self.min[axis], self.max[axis])
    }

    /// before gives what stands between the edge of the box and its content, at the left or the top.
    pub fn before(&self, axis: usize) -> f64 {
        self.border[axis][0] + self.padding[axis][0] + self.gutter[axis][0]
    }

    /// mirror swaps the edges of the axes that run backwards, but not the margins.
    pub fn mirror(&mut self, backwards: [bool; 2]) {
        for edges in [&mut self.padding, &mut self.border, &mut self.gutter] {
            *edges = mirror(*edges, backwards);
        }
    }
}

/// fit gives the size of a content in a room: what it wants, if that fits, or else the room, but never less than it needs.
pub(super) fn fit(room: f64, mut width: impl FnMut(f64) -> f64) -> f64 {
    let most = width(MAX_CONTENT);
    if most <= room { most } else { larger(width(MIN_CONTENT), room) }
}

/// own gives the word of a box, or the one that its parent has for all.
pub(super) fn own<'a>(word: &'a str, parent: &'a str) -> &'a str {
    if word.is_empty() || word == "auto" { parent } else { word }
}

fn cuts(overflow: &str) -> bool {
    matches!(overflow, "hidden" | "scroll" | "auto")
}

fn room_or(room: f64, parent: f64) -> f64 {
    if definite(room) && known(room) || !known(parent) { room } else { parent }
}

impl Drop for Node {
    fn drop(&mut self) {
        if !self.children.is_empty() {
            deep(|| self.children.clear());
        }
    }
}

impl Node {
    pub fn new(style: Style, children: Vec<Node>) -> Node {
        let mut n = Node::default();
        (n.style, n.children) = (style, children);
        n
    }

    /// place gives x, y (from the border box of the parent), the width and the height.
    pub fn place(&self) -> [f64; 4] {
        self.place.get()
    }

    /// inputs counts the different questions that the node has answered.
    pub fn inputs(&self) -> usize {
        self.known.borrow().len()
    }

    fn forget(&mut self) {
        self.known.get_mut().clear();
        if let (Some(text), Some(measure)) = (self.text.get_mut(), &self.measure) {
            (text.style.rtl, text.measure) = (self.style.rtl, Some(measure.clone()));
            text.forget();
        }
        for c in &mut self.children {
            deep(|| c.forget());
        }
    }

    /// frame gives the frame with the sizes that the content or the room decides.
    pub(super) fn frame(&self, parent: Pair, room: Pair) -> Frame {
        let mut f = self.plain(parent);
        self.words(&mut f, parent, room);
        self.transfer(&mut f);
        f
    }

    pub(super) fn plain(&self, parent: Pair) -> Frame {
        let s = &self.style;
        let (margin, padding, border) = (resolve(&s.margin, parent[X]), resolve(&s.padding, parent[X]), resolve(&s.border, parent[X]));
        let mut gutter = [[0.0; 2]; 2];
        if s.overflow[Y] == "scroll" {
            gutter[X][if s.rtl { 0 } else { 1 }] = SCROLLBAR;
        }
        if s.overflow[X] == "scroll" {
            gutter[Y][1] = SCROLLBAR;
        }
        let (p, b, g) = (sum(&padding), sum(&border), sum(&gutter));
        let edge = [p[X] + b[X], p[Y] + b[Y]];
        let size = |l: [Length; 2]| {
            [X, Y].map(|a| {
                let size = l[a].of(parent[a]) + if s.content_box { edge[a] } else { 0.0 };
                at_least(size, edge[a])
            })
        };
        let (size, min, max) = (size(s.size), size(s.min), size(s.max));
        Frame { size, min, max, margin, padding, border, gutter, inset: [edge[X] + g[X], edge[Y] + g[Y]], edge }
    }

    /// transfer brings the limits of one axis to the other when the ratio decides both sizes.
    fn transfer(&self, f: &mut Frame) {
        if self.style.ratio == 0.0 || known(f.size[X]) || known(f.size[Y]) {
            return;
        }
        let (low, high) = (f.min, f.max);
        for a in [X, Y] {
            let most = self.ratio(f, 1 - a, high[1 - a]);
            if known(most) {
                f.max[a] = at_least(at_most(most, high[a]), low[a]);
            }
            let least = self.ratio(f, 1 - a, low[1 - a]);
            if known(least) {
                f.min[a] = at_least(at_most(least, high[a]), low[a]);
            }
        }
    }

    /// words resolves the sizes that the content or the room decides.
    fn words(&self, f: &mut Frame, parent: Pair, room: Pair) {
        let (s, margin) = (&self.style, sum(&f.margin));
        for (length, to) in [(s.size, &mut f.size), (s.min, &mut f.min), (s.max, &mut f.max)] {
            for a in [X, Y] {
                if (Unit::MinContent..=Unit::Stretch).contains(&length[a].unit) {
                    to[a] = self.word(length[a].unit, a, room_or(room[a], parent[a]) - margin[a]);
                }
            }
        }
    }

    pub(super) fn word(&self, unit: Unit, axis: usize, room: f64) -> f64 {
        if unit == Unit::Stretch {
            return if definite(room) { positive(room) } else { UNKNOWN };
        }
        if axis == Y {
            return UNKNOWN; // the height of the content is the automatic one
        }
        let measure = |width| {
            let input = Input { room: [width, MAX_CONTENT], content: true, ..Input::default() };
            self.compute(input).size[X]
        };
        match unit {
            Unit::MinContent => measure(MIN_CONTENT),
            Unit::FitContent if !definite(room) => measure(room),
            Unit::FitContent => smaller(measure(MAX_CONTENT), larger(measure(MIN_CONTENT), room)),
            _ => measure(MAX_CONTENT),
        }
    }

    /// base gives the content box as the base of percentages.
    pub(super) fn base(&self, f: &Frame, input: &Input, size: Pair) -> Pair {
        let mut base = [X, Y].map(|a| positive(size[a] - f.inset[a]));
        // A height that the content gave is none to take a percentage of.
        if (input.loose[Y] || !known(f.size[Y]) && !known(input.known[Y])) && self.style.ratio == 0.0 {
            base[Y] = UNKNOWN;
        }
        base
    }

    /// ratio gives the size of one axis from the one of the other.
    pub(super) fn ratio(&self, f: &Frame, from: usize, size: f64) -> f64 {
        let r = self.style.ratio;
        if r == 0.0 || !known(size) {
            return UNKNOWN;
        }
        let edge = if self.style.content_box { f.edge } else { [0.0; 2] };
        let (to, size) = (1 - from, size - edge[from]);
        at_least(unit(if from == X { size / r } else { size * r }) + edge[to], f.edge[to])
    }

    pub(super) fn fill(&self, f: &Frame, mut size: Pair) -> Pair {
        if known(size[X]) && !known(size[Y]) {
            size[Y] = self.ratio(f, X, size[X]);
        } else if known(size[Y]) && !known(size[X]) {
            size[X] = self.ratio(f, Y, size[Y]);
        }
        size
    }

    pub(super) fn compute(&self, input: Input) -> Output {
        let key = input.key();
        if !input.last {
            if let Some(answer) = self.known.borrow().iter().find(|answer| answer.input == key) {
                return answer.output;
            }
        }
        let shown = self.style.shown();
        let mut out = deep(|| match shown {
            "none" => {
                self.hide();
                Output::new([0.0; 2], UNKNOWN)
            }
            _ if self.is_leaf(&input) => self.leaf(&input),
            "flex" => self.flex(input),
            "grid" => self.grid(input),
            _ => self.block(input),
        });
        if known(out.baseline) && self.hides() {
            out.baseline = positive(smaller(out.baseline, out.size[Y])); // a line that is cut off counts at the edge
        }
        if !input.last {
            self.known.borrow_mut().push(Answer { input: key, output: out });
        }
        out
    }

    fn is_leaf(&self, input: &Input) -> bool {
        let shown = self.style.shown();
        self.children.is_empty()
            && match self.measure {
                Some(_) => shown != "flex" && shown != "grid", // else the text is an item
                None => shown != "grid" && !(input.collapse && self.stacks()),
            }
    }

    /// flows says whether a box takes room in its parent.
    pub(super) fn flows(&self) -> bool {
        self.style.display != "none" && self.style.position != "absolute" && self.style.position != "fixed"
    }

    /// hides says whether what leaves the box is cut or scrolls.
    pub(super) fn hides(&self) -> bool {
        self.style.overflow.iter().any(|o| cuts(o))
    }

    pub(super) fn set(&self, at: Pair, size: Pair) {
        self.place.set([at[X], at[Y], size[X], size[Y]]);
    }

    /// shift moves a relative box by its insets.
    pub(super) fn shift(&self, parent: Pair, rtl: bool) {
        if self.style.position != "relative" {
            return;
        }
        let mut inset = lengths(&self.style.inset, parent);
        if rtl && known(inset[X][1]) {
            inset[X][0] = UNKNOWN; // the start of the writing counts when both are given
        }
        let mut place = self.place.get();
        for a in [X, Y] {
            place[a] += or(inset[a][0], -or_zero(inset[a][1]));
        }
        self.place.set(place);
    }

    pub(super) fn hide(&self) {
        self.place.set([0.0; 4]);
        self.children.iter().for_each(|c| deep(|| c.hide()));
    }

    /// outer gives the known sizes of a node from its style and its parent, and its limits.
    pub(super) fn outer(&self, input: &Input) -> (Frame, Pair) {
        if input.content {
            let mut f = self.plain(input.parent);
            (f.size, f.min, f.max) = ([UNKNOWN; 2], [UNKNOWN; 2], [UNKNOWN; 2]);
            return (f, self.fill(&f, input.known));
        }
        let f = self.frame(input.parent, input.room);
        let own = self.fill(&f, f.size);
        let size = [X, Y].map(|a| {
            let mut size = or(input.known[a], f.clamp(a, own[a]));
            if !known(size) && f.max[a] <= f.min[a] {
                size = f.min[a];
            }
            at_least(size, if known(size) { f.edge[a] } else { UNKNOWN })
        });
        (f, size)
    }

    /// items gives the children of a flex or a grid box. Its own text is one item without a style, as browsers have it.
    pub(super) fn items(&self) -> Vec<&Node> {
        let Some(measure) = &self.measure else { return self.children.iter().collect() };
        let text = self.text.get_or_init(|| {
            let style = Style { rtl: self.style.rtl, ..Style::default() };
            let mut text = Node::new(style, Vec::new());
            text.measure = Some(measure.clone());
            Box::new(text)
        });
        vec![text]
    }

    /// leaf gives the size of a box without children: the one of its text, or of its padding and border.
    fn leaf(&self, input: &Input) -> Output {
        let (f, size) = self.outer(input);
        let mut size = self.fill(&f, size);
        let tied = self.style.ratio > 0.0 && !known(input.known[Y]) && !known(f.size[Y]); // the ratio gives the height
        if let Some(measure) = &self.measure {
            return self.measured(measure, input, &f, size, tied);
        }
        size = [X, Y].map(|a| or(size[a], f.limit(a, f.inset[a])));
        if tied {
            size[Y] = f.clamp(Y, self.ratio(&f, X, size[X]));
        }
        Output::new(size, UNKNOWN)
    }

    fn measured(&self, measure: &Measure, input: &Input, f: &Frame, mut size: Pair, tied: bool) -> Output {
        if !known(size[X]) {
            // Text that breaks is as wide as its room, and not as its longest line; but never narrower than its longest word.
            let width = fit(input.room[X] - f.inset[X], |room| measure(if room == MIN_CONTENT { 0.0 } else { room }).0);
            size[X] = f.limit(X, f.inset[X] + width);
        }
        let (_, height, first) = measure(positive(size[X] - f.inset[X]));
        let content = height + f.inset[Y];
        if tied {
            size[Y] = f.clamp(Y, self.ratio(f, X, size[X]));
            if !cuts(&self.style.overflow[Y]) {
                // A box is never lower than its text, unless its own limits say so.
                size[Y] = self.plain(input.parent).clamp(Y, larger(size[Y], content));
            }
        } else if !known(size[Y]) {
            size[Y] = f.limit(Y, content);
        }
        let down = Direction { vertical: true, ..Direction::default() };
        let shift = down.resolve(&self.style.align_content).offset(size[Y] - content, false);
        Output::new(size, first + f.border[Y][0] + f.padding[Y][0] + shift)
    }
}
