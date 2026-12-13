use super::align::{Alignment, Direction, Place};
use super::compute::{Frame, Input, Node, Output, fit, own};
use super::number::*;
use super::space::{Space, Span, Way};
use super::style::{X, Y, autos};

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
    /// The frame, and the input with the sizes that the box has; a box out of the flow has none.
    flow: Option<(Frame, Input)>,
    y: f64,
}

/// Stacker puts the children of a block below each other.
struct Stacker<'a> {
    node: &'a Node,
    input: Input,
    frame: Frame,
    inner: Pair,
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
        let (f, mut size) = self.outer(&input);
        if known(size[X]) && known(size[Y]) && !input.last && !input.baseline && !input.collapse && !input.natural {
            return Output::new(size, UNKNOWN);
        }
        if !known(size[X]) {
            size[X] = f.limit(X, self.content_width(&input, &f));
        }
        let base = self.base(&f, &input, size);
        let inner = [positive(size[X] - f.inset[X]), base[Y]];
        let (top, collapse) = (f.before(Y), input.collapse && self.stacks());
        let mut b = Stacker {
            node: self,
            input,
            frame: f,
            inner,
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
        if input.natural {
            size[Y] = positive(b.y) + f.inset[Y];
        } else if !known(size[Y]) {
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
        let height = if input.loose { UNKNOWN } else { positive(input.known[Y] - f.inset[Y]) };
        let (s, mut widest) = (Space::new([UNKNOWN, height], [UNKNOWN, height]), Span { least: 0.0, most: 0.0 });
        for c in self.children.iter().filter(|c| c.flows()) {
            let f = c.plain(s.percent);
            let (part, margin) = (c.contribution(&f, &s), sum(&f.margin)[X]);
            widest = Span { least: larger(widest.least, part.least + margin), most: larger(widest.most, part.most + margin) };
        }
        let room = at_most(input.room[X], f.max[X]) - f.inset[X];
        f.inset[X] + fit(room, |room| if room == MIN_CONTENT { widest.least } else { widest.most })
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
            return self.boxes.push(Stacked { node: c, flow: None, y });
        }
        let f = c.plain(self.inner);
        let ask = Input { collapse: true, baseline: self.input.baseline || self.input.last, ..Input::default() };
        let (input, got) = c.lay(&f, &self.offer(c), ask);
        let margins = self.pending.add(f.margin[Y][0]).join(got.above);
        let (y, flow) = (self.below(margins), Some((f, input)));
        if got.through {
            self.pending = margins.join(got.below).add(f.margin[Y][1]);
            return self.boxes.push(Stacked { node: c, flow, y });
        }
        if self.above {
            (self.out.above, self.above) = (margins, false);
        }
        self.boxes.push(Stacked { node: c, flow, y });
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

    /// offer gives the space of a child: it is as wide as the block unless its style or its alignment says otherwise.
    fn offer(&self, c: &Node) -> Space {
        let mut s = Space::new(self.inner, self.inner);
        s.leaves = [self.collapse && self.top == 0.0, self.collapse && self.bottom == 0.0];
        s.auto[X] = match self.align(c).place {
            Place::Stretch => Way::Stretched,
            Place::Normal => Way::FillsRoom,
            _ => Way::FitsContent,
        };
        s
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
        } else if !self.collapse || self.bottom > 0.0 {
            self.y += self.pending.value();
        } else if !firm && least <= self.y + f.inset[Y] && !(f.max[Y] < self.y + f.inset[Y]) {
            self.out.below = self.pending; // else the height or a limit stands between the margins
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
            let Some((frame, input)) = &c.flow else {
                let mut h = n.holder(f, size, [false; 2]);
                h.standing[X].0 = turned.padding[X][0];
                h.standing[Y].0 = y - h.origin[Y];
                c.node.absolute(&h);
                continue;
            };
            let used = input.known;
            c.node.compute(Input { last: true, ..*input });
            let (margin, auto) = (mirror(frame.margin, back)[X], mirror(autos(&c.node.style.margin), back)[X]);
            let free = self.inner[X] - used[X] - margin[0] - margin[1];
            let mut x = turned.before(X) + margin[0] + self.align(c.node).within(free, auto, false);
            if back[X] {
                x = size[X] - x - used[X];
            }
            c.node.set([x, y], used);
            c.node.shift(self.inner, n.style.rtl);
        }
    }
}
