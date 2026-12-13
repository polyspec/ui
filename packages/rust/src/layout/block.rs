use super::align::{Alignment, Direction};
use super::compute::{Frame, Input, Node, Output, own};
use super::number::*;
use super::style::{Unit, X, Y, autos};

/// Strut is a set of margins that collapse into one: the largest, less the largest negative one.
#[derive(Clone, Copy, Default)]
pub(super) struct Strut {
    up: f64,
    down: f64,
}

impl Strut {
    fn add(self, margin: f64) -> Strut {
        Strut { up: larger(self.up, margin), down: smaller(self.down, margin) }
    }

    fn join(self, other: Strut) -> Strut {
        Strut { up: larger(self.up, other.up), down: smaller(self.down, other.down) }
    }

    fn value(self) -> f64 {
        self.up + self.down
    }
}

/// Stacked is a child with its place from the top of the content box.
struct Stacked<'a> {
    node: &'a Node,
    /// The frame and the used size; a box out of the flow has none.
    flow: Option<(Frame, Pair)>,
    y: f64,
    /// The content gave the height.
    loose: bool,
}

/// Stacker puts the children of a block below each other.
struct Stacker<'a> {
    node: &'a Node,
    input: Input,
    frame: Frame,
    inner: Pair,
    room: Pair,
    // What stands between the edge of the box and the content.
    top: f64,
    bottom: f64,
    /// The margins of the block may join those of its children.
    collapse: bool,
    /// So far all margins leave through the top.
    above: bool,
    y: f64,
    /// The margins below the last box.
    pending: Strut,
    boxes: Vec<Stacked<'a>>,
    out: Output,
}

impl Node {
    /// stacks says whether the margins of a box may collapse with those of its children.
    pub(super) fn stacks(&self) -> bool {
        self.style.display == "block" && !self.hides() && matches!(&*self.style.align_content, "" | "normal")
    }

    /// block stacks the children from the top, each as wide as the box.
    pub(super) fn block(&self, input: Input) -> Output {
        let (f, size) = self.outer(&input);
        let mut size = self.fill(&f, size);
        if known(size[X]) && known(size[Y]) && !input.last && !input.baseline && !input.collapse {
            return Output::new(size, UNKNOWN);
        }
        if !known(size[X]) {
            size[X] = f.limit(X, self.content_width(&input, &f));
            size = self.fill(&f, size);
        }
        let base = self.base(&f, &input, size);
        let inner = [positive(size[X] - f.inset[X]), base[Y]];
        let (top, collapse) = (f.before(Y), input.collapse && self.stacks());
        let mut b = Stacker {
            node: self,
            input,
            frame: f,
            inner,
            room: [inner[X], or(base[Y], MAX_CONTENT)],
            top,
            bottom: f.inset[Y] - top,
            collapse,
            above: collapse && top == 0.0,
            y: 0.0,
            pending: Strut::default(),
            boxes: Vec::with_capacity(self.children.len()),
            out: Output::new(size, UNKNOWN),
        };
        self.children.iter().for_each(|c| b.stack(c));
        b.close(size[Y]);
        if !known(size[Y]) {
            size[Y] = f.limit(Y, b.y + f.inset[Y]);
        }
        b.out.size = size;
        if input.last {
            b.finish(size);
        }
        b.out
    }

    /// content_width gives the width that the children want in the room of the box.
    fn content_width(&self, input: &Input, f: &Frame) -> f64 {
        let mut room = input.room[X];
        if definite(room) {
            room = positive(at_most(room, f.max[X]) - f.inset[X]);
        }
        let mut ask = Input { room: [room, MAX_CONTENT], ..Input::default() };
        if !input.loose[Y] {
            ask.parent[Y] = input.known[Y] - f.inset[Y];
        }
        let mut widest = 0.0;
        for c in self.children.iter().filter(|c| c.flows()) {
            let margin = sum(&c.frame(ask.parent, [room, MAX_CONTENT]).margin)[X];
            ask.room[X] = if definite(room) { positive(room - margin) } else { room };
            widest = larger(widest, c.compute(ask).size[X] + margin);
        }
        widest + f.inset[X]
    }
}

impl<'a> Stacker<'a> {
    /// stack puts a child below the ones before.
    fn stack(&mut self, c: &'a Node) {
        if c.style.display == "none" {
            if self.input.last {
                c.hide();
            }
            return;
        }
        if !c.flows() {
            let y = self.below(self.pending);
            return self.boxes.push(Stacked { node: c, flow: None, y, loose: false });
        }
        let mut f = c.frame(self.inner, self.room);
        if c.style.size[Y].unit == Unit::Stretch && known(self.inner[Y]) {
            f.size[Y] = self.stretched(&f);
        }
        f.size = c.fill(&f, f.size);
        let got = c.compute(self.ask(c, &f));
        let margins = self.pending.add(f.margin[Y][0]).join(got.above);
        let (y, flow) = (self.below(margins), Some((f, got.size)));
        if got.through {
            self.pending = margins.join(got.below).add(f.margin[Y][1]);
            return self.boxes.push(Stacked { node: c, flow, y, loose: true });
        }
        if self.above {
            (self.out.above, self.above) = (margins, false);
        }
        self.boxes.push(Stacked { node: c, flow, y, loose: !known(f.size[Y]) });
        if !known(self.out.baseline) && known(got.baseline) {
            self.out.baseline = self.top + y + got.baseline;
        }
        self.y = y + got.size[Y];
        self.pending = Strut::default().add(f.margin[Y][1]).join(got.below);
    }

    /// below gives the place after some margins, which take no room where they leave through the top.
    fn below(&self, margins: Strut) -> f64 {
        if self.above { self.y } else { self.y + margins.value() }
    }

    /// stretched gives the height of a child that fills the block. A margin that can leave through an edge takes nothing from it.
    fn stretched(&self, f: &Frame) -> f64 {
        let mut height = self.inner[Y];
        if !self.collapse || self.top > 0.0 {
            height -= f.margin[Y][0];
        }
        if !self.collapse || self.bottom > 0.0 {
            height -= f.margin[Y][1];
        }
        larger(height, f.edge[Y])
    }

    /// ask gives the input of a child: it is as wide as the block unless its style or its alignment says otherwise.
    fn ask(&self, c: &Node, f: &Frame) -> Input {
        let mut ask = Input { parent: self.inner, room: self.room, collapse: true, ..Input::default() };
        ask.baseline = self.input.baseline || self.input.last;
        ask.known[X] = f.clamp(X, f.size[X]);
        if c.style.size[Y].unit == Unit::Stretch {
            ask.known[Y] = f.clamp(Y, f.size[Y]);
        }
        ask.room[X] = positive(self.room[X] - sum(&f.margin)[X]);
        if !known(ask.known[X]) {
            let room = ask.room[X];
            ask.known[X] = f.limit(X, if self.align(c).fills() { room } else { c.word(Unit::FitContent, X, room) });
        }
        ask
    }

    fn align(&self, c: &Node) -> Alignment {
        let direction = Direction { rtl: self.node.style.rtl, own: c.style.rtl, ..Direction::default() };
        direction.resolve(own(&c.style.justify_self, &self.node.style.justify_items))
    }

    /// close decides where the last margins go: out through the top or the bottom, or into the height.
    fn close(&mut self, height: f64) {
        let f = &self.frame;
        let firm = known(height) && known(self.input.known[Y]) || known(f.size[Y]);
        let least = or_zero(f.min[Y]);
        if self.above && self.bottom == 0.0 && or_zero(height) == 0.0 && least <= 0.0 {
            (self.out.through, self.out.above) = (true, self.pending);
        } else if self.above {
            self.out.above = self.pending;
        } else if !self.collapse || self.bottom > 0.0 || firm {
            self.y += self.pending.value();
        } else if least <= self.y + f.inset[Y] && !(f.max[Y] < self.y + f.inset[Y]) {
            self.out.below = self.pending; // else a limit stands between the margins
        }
    }

    /// finish lays out what is inside of the children and sets their places.
    fn finish(&self, size: Pair) {
        let (n, f) = (self.node, &self.frame);
        let down = Direction { vertical: true, ..Direction::default() };
        let shift = down.resolve(&n.style.align_content).offset(size[Y] - f.inset[Y] - self.y, false);
        let back = [n.style.rtl, false];
        let mut turned = *f;
        turned.mirror(back);
        for c in &self.boxes {
            let y = self.top + c.y + shift;
            let Some((frame, used)) = &c.flow else {
                let mut h = n.holder(f, size, [false; 2]);
                h.standing[X].0 = turned.padding[X][0];
                h.standing[Y].0 = y - h.origin[Y];
                c.node.absolute(&h);
                continue;
            };
            let loose = [false, c.loose];
            let input = Input { known: *used, parent: self.inner, room: *used, loose, again: c.loose, ..Input::default() };
            c.node.compute(Input { last: true, collapse: true, ..input });
            let (margin, auto) = (mirror(frame.margin, back)[X], mirror(autos(&c.node.style.margin), back)[X]);
            let free = self.inner[X] - used[X] - margin[0] - margin[1];
            let mut x = turned.before(X) + margin[0] + self.align(c.node).within(free, auto, false);
            if back[X] {
                x = size[X] - x - used[X];
            }
            c.node.set([x, y], *used);
            c.node.shift(self.inner, n.style.rtl);
        }
    }
}
