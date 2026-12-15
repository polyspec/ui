use std::cell::{Cell, OnceCell, RefCell};
use std::rc::Rc;

use super::align::Direction;
use super::block::Strut;
use super::number::*;
use super::space::{Space, Span, Way};
use super::style::{Length, Style, X, Y, lengths, resolve};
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
    /// What CSS text-box-trim cut from the lines of the content, above and below its box; the cut lines still overflow it.
    pub trim: Rc<Cell<[f64; 2]>>,

    place: Cell<[f64; 4]>,
    /// What was computed since the last change.
    known: RefCell<Vec<Answer>>,
    /// The widths that the content wants, as they were first asked, and whether they follow from the height.
    pub(super) widths: Cell<Option<(Span, bool)>>,
    /// The widths of this grid follow from its height.
    pub(super) follow: Cell<bool>,
    /// The layouts that it had.
    pub(super) laid: RefCell<Vec<Laid>>,
    /// The box around the own text, when that is an item.
    text: OnceCell<Box<Node>>,
}

/// The width that a scrolling axis takes from its box.
pub const SCROLLBAR: f64 = 15.0;

/// Laid is a layout of a box: what its content was asked, and how it is laid out once its height is known.
#[derive(Clone, Copy)]
pub(super) struct Laid {
    pub asked: Input,
    pub input: Input,
}

#[derive(Clone, Copy, PartialEq)]
pub(super) struct Input {
    pub known: Pair,
    pub parent: Pair,
    pub room: Pair,
    /// The height is known, but no base for the percentages of the children.
    pub loose: bool,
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
    /// The height of the content is asked, whatever height is known.
    pub natural: bool,
    /// The height that the children see, not known where the content decides it.
    pub seen: f64,
    /// The height at which a column breaks, not known without one.
    pub extent: f64,
}

impl Default for Input {
    fn default() -> Input {
        let (known, parent, room) = ([UNKNOWN; 2], [UNKNOWN; 2], [0.0; 2]);
        let (loose, again, collapse, content, baseline, last, natural) = (false, false, false, false, false, false, false);
        Input { known, parent, room, loose, again, collapse, content, baseline, last, natural, seen: UNKNOWN, extent: UNKNOWN }
    }
}

impl Input {
    /// key makes an input comparable: NaN is not equal to itself.
    fn key(mut self) -> Input {
        for p in [&mut self.known, &mut self.parent, &mut self.room] {
            *p = p.map(|v| or(v, f64::MIN));
        }
        (self.seen, self.extent) = (or(self.seen, f64::MIN), or(self.extent, f64::MIN));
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
    let room = [width, height].map(|v| if definite(v) { v } else { UNKNOWN });
    let (f, mut s) = (root.plain(room), Space::new(room, room));
    if root.style.position != "absolute" && root.style.display != "inline-block" {
        s.auto[X] = Way::FillsRoom;
    } else {
        s.fix(X, root.width_out_of_flow(&f, &s));
    }
    let (_, out) = root.lay(&f, &s, Input { last: true, ..Input::default() });
    root.set([f.margin[X][0], f.margin[Y][0]], out.size);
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

pub(super) fn cuts(overflow: &str) -> bool {
    matches!(overflow, "hidden" | "scroll" | "auto")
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

    /// stand moves the box to another place in the one that holds it.
    pub(crate) fn stand(&self, x: f64, y: f64) {
        let [_, _, w, h] = self.place.get();
        self.place.set([x, y, w, h]);
    }

    /// inputs counts the different questions that the node has answered.
    pub fn inputs(&self) -> usize {
        self.known.borrow().len()
    }

    fn forget(&mut self) {
        self.known.get_mut().clear();
        self.widths.set(None);
        self.follow.set(false);
        self.laid.get_mut().clear();
        if let (Some(text), Some(measure)) = (self.text.get_mut(), &self.measure) {
            (text.style.rtl, text.measure) = (self.style.rtl, Some(measure.clone()));
            text.forget();
        }
        for c in &mut self.children {
            deep(|| c.forget());
        }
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

    /// base gives the content box as the base of percentages: the height is the one that the children see.
    pub(super) fn base(&self, f: &Frame, input: &Input, size: Pair) -> Pair {
        [positive(size[X] - f.inset[X]), positive(input.seen - f.inset[Y])]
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

    /// outer gives the edges and the limits of a box whose sizes space.rs has found. The limits do not count while the content is asked.
    pub(super) fn outer(&self, input: &Input) -> (Frame, Pair) {
        let mut f = self.plain(input.parent);
        f.size = input.known;
        if input.content || input.natural {
            (f.min, f.max) = ([UNKNOWN; 2], [UNKNOWN; 2]);
        }
        (f, input.known)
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
        if let Some(measure) = &self.measure {
            return self.measured(measure, input, &f, size);
        }
        let mut size = [X, Y].map(|a| or(size[a], f.limit(a, f.inset[a])));
        if input.natural {
            size[Y] = f.inset[Y];
        }
        Output::new(size, UNKNOWN)
    }

    fn measured(&self, measure: &Measure, input: &Input, f: &Frame, mut size: Pair) -> Output {
        if !known(size[X]) {
            // Text that breaks is as wide as its room, and not as its longest line; but never narrower than its longest word.
            let width = fit(input.room[X] - f.inset[X], |room| measure(if room == MIN_CONTENT { 0.0 } else { room }).0);
            size[X] = f.limit(X, f.inset[X] + width);
        }
        let (_, height, first) = measure(positive(size[X] - f.inset[X]));
        let content = height + f.inset[Y];
        if input.natural {
            size[Y] = content;
        } else if !known(size[Y]) {
            size[Y] = f.limit(Y, content);
        }
        let down = Direction { vertical: true, ..Direction::default() };
        let shift = down.resolve(&self.style.align_content).offset(size[Y] - content, false);
        Output::new(size, first + f.border[Y][0] + f.padding[Y][0] + shift)
    }
}
