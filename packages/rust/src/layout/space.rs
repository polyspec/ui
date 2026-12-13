//! The size of every box is found here, as Blink does it in length_utils.cc and block_node.cc. A parent describes the space that it
//! has for a child and never looks at the ratio, the limits or the content of the child. Each function names the one it follows.

use std::cell;

use super::compute::{Frame, Input, Laid, Node, Output, cuts};
use super::number::*;
use super::style::{Length, Unit, X, Y};

/// Way says how an automatic size behaves in its space.
#[derive(Clone, Copy, Default, PartialEq)]
pub(super) enum Way {
    #[default]
    FitsContent,
    /// As a block does, unless the ratio gives the size.
    FillsRoom,
    /// The alignment asks for it, also against the ratio.
    Stretched,
}

/// Space is what a parent offers: ConstraintSpace.
#[derive(Clone, Copy)]
pub(super) struct Space {
    /// With the margins of the child; not known where the content decides.
    pub room: Pair,
    pub percent: Pair,
    pub auto: [Way; 2],
    /// The room is the size of the box itself.
    pub fixed: [bool; 2],
    /// The margins above and below that go out of the parent, and so take nothing from its height.
    pub leaves: [bool; 2],
    /// The height is not known before the content: IsInitialBlockSizeIndefinite.
    pub open: bool,
}

impl Space {
    pub fn new(room: Pair, percent: Pair) -> Space {
        Space { room, percent, auto: [Way::default(); 2], fixed: [false; 2], leaves: [false; 2], open: false }
    }

    /// fix gives the box its size in an axis.
    pub fn fix(&mut self, axis: usize, size: f64) {
        (self.room[axis], self.fixed[axis]) = (size, true);
    }

    /// taken gives what is left of the height of the room for a box that stretches.
    pub fn taken(&self, f: &Frame) -> f64 {
        let margins = f.margin[Y].iter().zip(self.leaves).filter(|(_, leaves)| !leaves);
        at_least(positive(margins.fold(self.room[Y], |room, (margin, _)| room - margin)), f.edge[Y])
    }
}

/// What a length is resolved for decides what a part of an unknown size means.
#[derive(Clone, Copy, PartialEq)]
pub(super) enum Role {
    Size,
    Least,
    Most,
}

/// Span holds the least width that a content needs, and the most that it wants.
#[derive(Clone, Copy)]
pub(super) struct Span {
    pub least: f64,
    pub most: f64,
}

impl Span {
    pub const UNKNOWN: Span = Span { least: UNKNOWN, most: UNKNOWN };

    fn same(v: f64) -> Span {
        Span { least: v, most: v }
    }

    fn within(self, least: f64, most: f64) -> Span {
        Span { least: clamp(self.least, least, most), most: clamp(self.most, least, most) }
    }
}

/// Widths gives the widths that the content wants. What is asked is either the content alone, or the content as the ratio sees it.
type Widths<'a> = &'a dyn Fn(bool) -> Span;

pub(super) fn is_content(u: Unit) -> bool {
    (Unit::MinContent..Unit::Stretch).contains(&u)
}

impl Node {
    /// width is ComputeInlineSizeForFragment.
    pub(super) fn width(&self, f: &Frame, s: &Space) -> f64 {
        if s.fixed[X] {
            return s.room[X];
        }
        let (word, ratio) = (&self.style.size, self.style.ratio > 0.0);
        let given = word[Y].unit > Unit::Auto || s.auto[Y] == Way::Stretched;
        let shared = ratio && given && known(self.height(f, s, UNKNOWN, UNKNOWN));
        let mut unit = word[X].unit;
        if unit <= Unit::Auto {
            unit = if !known(s.room[X]) {
                Unit::MinContent
            } else if s.auto[X] == Way::Stretched || s.auto[X] == Way::FillsRoom && !shared {
                Unit::Stretch
            } else {
                Unit::FitContent
            };
        }
        let ask = |alone| self.wants(f, s, alone);
        let size = self.across(f, s, Length { unit, ..word[X] }, Role::Size, &ask);
        let held = shared && is_content(unit) && !cuts(&self.style.overflow[X]);
        let (least, most) = self.width_limits(f, s, held, true, &ask);
        clamp(size, least, most)
    }

    /// across is ResolveInlineLengthInternal.
    pub(super) fn across(&self, f: &Frame, s: &Space, l: Length, role: Role, ask: Widths) -> f64 {
        let room = positive(s.room[X] - sum(&f.margin)[X]);
        match l.unit {
            Unit::Unset | Unit::Auto if role == Role::Least => f.edge[X],
            Unit::Unset | Unit::Auto => UNKNOWN,
            Unit::Stretch => at_least(room, f.edge[X]),
            Unit::MinContent => ask(false).least,
            Unit::MaxContent => ask(false).most,
            Unit::FitContent => {
                let want = ask(false);
                match role {
                    _ if known(room) => larger(want.least, smaller(want.most, room)),
                    Role::Size => UNKNOWN,
                    Role::Least => want.least,
                    Role::Most => want.most,
                }
            }
            _ => self.boxed(f, l, X, s.percent[X], role),
        }
    }

    /// boxed gives the border box of a length in px or of a part.
    pub(super) fn boxed(&self, f: &Frame, l: Length, axis: usize, base: f64, role: Role) -> f64 {
        let unset = l.unit == Unit::Percent && !known(base) && role == Role::Least;
        let size = l.of(if unset { 0.0 } else { base });
        at_least(size + if self.style.content_box { f.edge[axis] } else { 0.0 }, f.edge[axis])
    }

    /// width_limits is ComputeMinMaxInlineSizes. With held, an automatic least width is the one of the content; with carried, the
    /// limits of the height count through the ratio.
    pub(super) fn width_limits(&self, f: &Frame, s: &Space, held: bool, carried: bool, ask: Widths) -> (f64, f64) {
        let (low, high) = (self.style.min[X], self.style.max[X]);
        let (mut least, mut most) = (self.across(f, s, low, Role::Least, ask), self.across(f, s, high, Role::Most, ask));
        if held && low.unit <= Unit::Auto {
            least = at_most(ask(true).least, most);
        }
        if carried && self.style.ratio > 0.0 && self.style.size[X].unit <= Unit::Auto && s.auto[X] != Way::Stretched {
            let (from, to) = self.carried_width(f, s);
            (least, most) = (larger(least, at_most(from, most)), at_most(or(most, to), to));
        }
        (least, at_least(most, least))
    }

    /// carried_width is ComputeMinMaxInlineSizesFromAspectRatio.
    fn carried_width(&self, f: &Frame, s: &Space) -> (f64, f64) {
        self.carried(f, Y, self.height_limits(f, s, false, UNKNOWN))
    }

    /// carried is ComputeTransferredMinMax…Sizes: the limits of one axis seen through the ratio.
    pub(super) fn carried(&self, f: &Frame, from: usize, (low, high): (f64, f64)) -> (f64, f64) {
        let least = if low > 0.0 { self.ratio(f, from, low) } else { 0.0 };
        (least, at_least(self.ratio(f, from, high), least))
    }

    /// height_limits is ComputeMinMaxBlockSizes. With held, an automatic least height is the one of the content.
    pub(super) fn height_limits(&self, f: &Frame, s: &Space, held: bool, content: f64) -> (f64, f64) {
        let limit = |l: Length, role| match l.unit {
            Unit::Unset | Unit::Auto if role == Role::Least => f.edge[Y],
            Unit::Unset | Unit::Auto => UNKNOWN,
            Unit::Stretch => s.taken(f),
            unit if is_content(unit) => content,
            _ => self.boxed(f, l, Y, s.percent[Y], role),
        };
        let (mut least, most) = (limit(self.style.min[Y], Role::Least), limit(self.style.max[Y], Role::Most));
        if held && self.style.min[Y].unit <= Unit::Auto {
            least = at_most(content, most);
        }
        (least, at_least(most, least))
    }

    /// height is ComputeBlockSizeForFragment. The content is unknown before the layout, and the width while the width itself is asked.
    pub(super) fn height(&self, f: &Frame, s: &Space, content: f64, width: f64) -> f64 {
        if s.fixed[Y] {
            return s.room[Y];
        }
        let shared = self.style.ratio > 0.0 && known(width);
        let word = self.style.size[Y];
        let mut unit = word.unit;
        if unit <= Unit::Auto {
            let fills = s.auto[Y] == Way::Stretched || s.auto[Y] == Way::FillsRoom && !shared;
            unit = if known(s.room[Y]) && fills { Unit::Stretch } else { Unit::FitContent };
        }
        let natural = if shared { self.ratio(f, X, width) } else { content };
        let size = match unit {
            Unit::Stretch => or(s.taken(f), natural),
            unit if is_content(unit) => natural,
            _ => or(self.boxed(f, word, Y, s.percent[Y], Role::Size), natural),
        };
        if !known(size) {
            return UNKNOWN;
        }
        let held = shared && known(content) && is_content(unit) && !cuts(&self.style.overflow[Y]);
        let (least, most) = self.height_limits(f, s, held, content);
        clamp(size, least, most)
    }

    /// before is ComputeInitialBlockSizeForFragment: the height that the content sees.
    pub(super) fn before(&self, f: &Frame, s: &Space, width: f64) -> f64 {
        if s.open { UNKNOWN } else { self.height(f, s, UNKNOWN, width) }
    }

    /// wants is BlockNode::ComputeMinMaxSizes: the widths of the content, which follow from the height where the box has a ratio.
    pub(super) fn wants(&self, f: &Frame, s: &Space, alone: bool) -> Span {
        let (height, ratio) = (self.before(f, s, UNKNOWN), self.style.ratio > 0.0);
        if ratio && !alone && known(height) {
            return Span::same(self.ratio(f, Y, height));
        }
        let out = self.content_widths(f, s, height);
        if !ratio || known(height) {
            return out;
        }
        let (least, most) = self.carried_width(f, s);
        out.within(least, most)
    }

    /// contribution is ComputeMinAndMaxContentContribution: the part of a child in the width of its parent.
    pub(super) fn contribution(&self, f: &Frame, s: &Space) -> Span {
        let followed = cell::Cell::new(false);
        let ask = |alone: bool| {
            if !alone && self.style.ratio > 0.0 && known(self.before(f, s, UNKNOWN)) {
                followed.set(true);
            }
            self.wants(f, s, alone)
        };
        let mut word = self.style.size[X];
        if word.unit <= Unit::Auto {
            word.unit = Unit::FitContent;
        }
        let size = self.across(f, s, word, Role::Size, &ask);
        let out = if known(size) { Span::same(size) } else { ask(false) };
        let (least, most) = self.width_limits(f, s, followed.get() && !cuts(&self.style.overflow[X]), true, &ask);
        out.within(least, most)
    }

    /// content_widths asks the layout of the content for its widths, with the height that it sees. As in browsers, a box whose widths do
    /// not follow from its height keeps the first answer, even when another height would give a grid another number of rows.
    fn content_widths(&self, f: &Frame, s: &Space, height: f64) -> Span {
        if !self.keeps_widths() {
            return self.ask_widths(f, s, height);
        }
        match self.widths.get() {
            Some((widths, false)) => widths,
            Some(_) => self.ask_widths(f, s, height),
            None => {
                let widths = self.ask_widths(f, s, height);
                self.widths.set(Some((widths, self.follows())));
                widths
            }
        }
    }

    /// keeps_widths is CanUseCachedIntrinsicInlineSizes: no percentage of the width of the parent counts inside.
    fn keeps_widths(&self) -> bool {
        let (s, part) = (&self.style, |l: &Length| l.unit == Unit::Percent);
        if self.part_padding() {
            return false;
        }
        !s.grids() || !part(&s.min[X]) && !part(&s.max[X]) && (s.ratio == 0.0 || !part(&s.min[Y]) && !part(&s.max[Y]))
    }

    fn ask_widths(&self, f: &Frame, s: &Space, height: f64) -> Span {
        let mut s = *s;
        if s.open {
            // They are asked before the line has given the box its height, and browsers keep that answer.
            (s.fixed[Y], s.room[Y], s.percent[Y]) = (false, UNKNOWN, UNKNOWN);
        }
        let mut input = Input { known: [UNKNOWN, height], parent: s.percent, content: true, seen: height, ..Input::default() };
        (input.room, input.extent) = ([MIN_CONTENT, MAX_CONTENT], self.extent(f, &s, UNKNOWN));
        let least = self.compute(input).size[X];
        input.room[X] = MAX_CONTENT;
        Span { least, most: self.compute(input).size[X] }
    }

    /// extent is FlexLayoutAlgorithm::MainAxisContentExtent: the height that a column may take before its content is known.
    fn extent(&self, f: &Frame, s: &Space, width: f64) -> f64 {
        or(self.height(f, s, UNKNOWN, width), self.height_limits(f, s, false, UNKNOWN).1)
    }

    /// enter gives the content of a box its width and the height that it sees.
    pub(super) fn enter(&self, f: &Frame, s: &Space, input: Input) -> Input {
        let width = self.width(f, s);
        let seen = self.before(f, s, width);
        let room = [width, or(seen, MAX_CONTENT)];
        let (extent, loose) = (self.extent(f, s, width), !known(seen));
        Input { known: [width, seen], parent: s.percent, room, seen, extent, loose, again: false, ..input }
    }

    /// inside gives the height that the content takes: LayoutResult::IntrinsicBlockSize.
    pub(super) fn inside(&self, input: &Input) -> f64 {
        self.compute(Input { natural: true, baseline: false, last: false, ..*input }).size[Y]
    }

    /// lay is BlockNode::Layout: it finds the width, lays the content out in the height that it sees, and then finds the height.
    pub(super) fn lay(&self, f: &Frame, s: &Space, input: Input) -> (Input, Output) {
        let mut input = self.enter(f, s, input);
        if let Some(Laid { asked, input: old }) = self.recall(f, s, &input) {
            return (old, self.compute(Input { baseline: input.baseline, last: input.last, ..asked }));
        }
        let (unit, mut content) = (self.style.size[Y].unit, UNKNOWN);
        if self.style.ratio > 0.0 && (unit <= Unit::Auto || is_content(unit)) {
            content = self.inside(&input); // only a height that follows from the width may be too low for it
        }
        input.known[Y] = self.height(f, s, content, input.known[X]);
        let (asked, out) = (input, self.compute(input));
        input.known[Y] = out.size[Y];
        input.again = input.loose && !known(self.height(f, s, UNKNOWN, input.known[X]));
        self.laid.borrow_mut().push(Laid { asked, input });
        (input, out)
    }

    /// recall is CalculateSizeBasedLayoutCacheStatusWithGeometry: a box that gets a size that it had before keeps the layout of then,
    /// with what its children saw. The last layouts come first.
    fn recall(&self, f: &Frame, s: &Space, input: &Input) -> Option<Laid> {
        let holds = self.style.flexes() || self.style.grids();
        let same = |old: &&Laid| {
            let p = &old.input;
            if p.known[X] != input.known[X]
                || p.collapse != input.collapse
                || self.part_padding() && p.parent[X] != input.parent[X]
                || input.loose && !p.loose && holds
            {
                return false;
            }
            let height = if input.loose { self.height(f, s, self.inside(p), input.known[X]) } else { input.seen };
            height == p.known[Y] && (input.loose == p.loose || !self.minds_height())
        };
        self.laid.borrow().iter().rev().find(same).copied()
    }

    /// minds_height says whether the content of a box changes when its height becomes a base of percentages, and stays the same.
    fn minds_height(&self) -> bool {
        let part = |c: &Node| [c.style.size[Y], c.style.min[Y], c.style.max[Y]].iter().any(|l| l.unit == Unit::Percent);
        self.style.flexes() || self.style.grids() || self.children.iter().any(|c| c.flows() && part(c))
    }

    fn part_padding(&self) -> bool {
        self.style.padding.iter().flatten().any(|l| l.unit == Unit::Percent)
    }

    /// width_out_of_flow is ComputeOofInlineDimensions. Where the height is given, the width is never less than the content needs,
    /// also when the style gives it.
    pub(super) fn width_out_of_flow(&self, f: &Frame, s: &Space) -> f64 {
        let style = &self.style;
        let given = style.size[Y].unit > Unit::Auto || s.auto[Y] == Way::Stretched;
        let shared = style.ratio > 0.0 && (given || s.auto[Y] == Way::FillsRoom) && known(self.height(f, s, UNKNOWN, UNKNOWN));
        let fits = s.auto[X] == Way::FitsContent || s.auto[X] == Way::FillsRoom && given && shared;
        let (mut word, held) = (style.size[X], fits && shared && !cuts(&style.overflow[X]));
        if word.unit <= Unit::Auto {
            word.unit = if fits { Unit::FitContent } else { Unit::Stretch };
        }
        let ask = |alone| self.wants(f, s, alone);
        let mut size = self.across(f, s, word, Role::Size, &ask);
        if !known(size) {
            size = ask(false).most;
        }
        let (least, most) = self.width_limits(f, s, held, true, &ask);
        clamp(size, least, most)
    }
}
