use std::collections::HashMap;
use std::ops::Range;

use super::align::{Alignment, Direction, Place};
use super::compute::{Frame, Input, Node, Output, cuts, own};
use super::number::*;
use super::sizing::Sizing;
use super::space::{Space, Span, Way};
use super::style::{Length, Unit, X, Y, autos};
use super::tracks::{MAX_TRACKS, Track, TrackList};
use crate::deep;

/// Cell is an item of a grid: from which track it runs in each axis, and over how many.
pub(super) struct Cell<'a> {
    pub node: &'a Node,
    pub auto: Sides<bool>,
    pub align: [Alignment; 2],
    pub from: [isize; 2],
    pub span: [isize; 2],
    pub placed: [bool; 2],
    /// The height is a part of a row that the content decides.
    circular: bool,
    /// It has no baseline of its own; when it is circular too, it does not stand on the baseline.
    bare: bool,
    /// What a box goes down to stand on the baseline of its row.
    pub shim: f64,
    baseline: f64,
}

pub(super) struct Gridder<'a> {
    pub node: &'a Node,
    pub frame: Frame,
    input: Input,
    /// The border box, as far as it is known.
    used: Pair,
    pub flip: [bool; 2],
    pub tracks: [Vec<Track>; 2],
    pub explicit: [isize; 2],
    /// How many implicit tracks stand before line 1.
    pub origin: [isize; 2],
    pub cells: Vec<Cell<'a>>,
    pub gap: Pair,
    /// The rows have their sizes.
    pub sized: bool,
    /// The content box, as far as it is known.
    pub area: Pair,
    pub percent: Pair,
}

impl Node {
    /// grid sizes the columns, then the rows, and then places the items.
    pub(super) fn grid(&self, input: Input) -> Output {
        let mut g = self.gridder(input);
        if known(g.used[X]) && known(g.used[Y]) && !input.last && !input.baseline && !input.natural {
            return Output::new(g.used, UNKNOWN);
        }
        g.explicit_tracks();
        g.collect();
        g.auto_place();
        g.implicit();
        if !known(g.used[X]) {
            return Output::new([g.widths(input.room[X]) + g.frame.inset[X], g.used[Y]], UNKNOWN);
        }
        g.columns();
        g.rows();
        if input.natural {
            return Output::new([g.used[X], g.sum(Y) + g.frame.inset[Y]], UNKNOWN);
        }
        let again = g.again(false);
        if g.close_rows() || again {
            g.columns();
            g.rows();
        }
        g.baselines(true);
        if input.last {
            g.finish();
        }
        Output::new(g.used, g.first_baseline())
    }

    fn gridder(&self, input: Input) -> Gridder<'_> {
        let (mut frame, used) = self.outer(&input);
        let flip = [self.style.rtl, false];
        frame.mirror(flip);
        let area = self.base(&frame, &input, used);
        Gridder {
            node: self,
            frame,
            input,
            used,
            flip,
            tracks: [Vec::new(), Vec::new()],
            explicit: [0; 2],
            origin: [0; 2],
            cells: Vec::new(),
            gap: [X, Y].map(|a| or_zero(self.style.gap[a].of(or_zero(area[a])))),
            sized: false,
            area,
            percent: area,
        }
    }

    /// tied says whether the width that a box wants may follow from the height that its parent gives: the box takes its own height
    /// from there, by a part of it or since the parent stretches it, and has a ratio or something inside that follows from the height.
    fn tied(&self, stretched: bool) -> bool {
        let s = &self.style;
        let part = [s.size[Y], s.min[Y], s.max[Y]].iter().any(|l| l.unit == Unit::Percent);
        if s.size[X].unit == Unit::Px || !part && !(stretched && s.size[Y].unit <= Unit::Auto) {
            return false;
        }
        let mut inside = self.children.iter().filter(|c| c.flows());
        if s.ratio > 0.0 {
            return true;
        }
        if s.flexes() && s.column() && s.wraps() {
            return self.measure.is_some() || inside.next().is_some(); // columns that break
        }
        if !s.grids() {
            let row = s.flexes() && !s.column() && !s.wraps();
            return inside.any(|c| deep(|| c.tied(row && matches!(own(&c.style.align_self, &s.align_items), "" | "normal" | "stretch"))));
        }
        if !inside.any(|c| deep(|| c.tied(true))) {
            return false;
        }
        let mut g = self.gridder(Input { room: [MAX_CONTENT; 2], ..Input::default() });
        g.explicit_tracks();
        g.collect();
        g.auto_place();
        g.implicit();
        g.cells.iter().any(|c| g.asked(c, true) && deep(|| c.node.tied(c.stretches(Y))))
    }
}

impl Cell<'_> {
    /// over gives the tracks of the item in an axis.
    pub fn over(&self, axis: usize) -> Range<usize> {
        self.from[axis] as usize..(self.from[axis] + self.span[axis]) as usize
    }

    pub fn stretches(&self, axis: usize) -> bool {
        self.node.style.size[axis].unit <= Unit::Auto && self.align[axis].fills() && self.auto[axis] == [false; 2]
    }

    /// based says whether the item stands on the baseline of its row.
    fn based(&self) -> bool {
        self.align[Y].place == Place::Baseline && self.auto[Y] == [false; 2] && !(self.circular && self.bare)
    }

    /// offer is CreateConstraintSpace of the grid: the area of an item. An automatic margin takes the room before the item does.
    pub fn offer(&self, area: Pair) -> Space {
        let mut s = Space::new(area, area);
        for a in [X, Y] {
            s.auto[a] = match self.align[a].place {
                _ if self.auto[a] != [false; 2] => Way::FitsContent,
                Place::Stretch => Way::Stretched,
                Place::Normal => Way::FillsRoom,
                _ => Way::FitsContent,
            };
        }
        s
    }
}

impl<'a> Gridder<'a> {
    /// explicit_tracks repeats the tracks of repeat(auto-fill) as often as they fit.
    fn explicit_tracks(&mut self) {
        let Some(style) = &self.node.style.grid else { return };
        for a in [X, Y] {
            let l = &style.template[a];
            let mut list = l.before.clone();
            if !l.repeat.is_empty() {
                for _ in 0..self.repeats(l, a) {
                    list.extend(l.repeat.iter().map(|t| Track { empty: l.fit, ..*t })); // until an item stands in it
                }
                list.extend_from_slice(&l.after);
            }
            self.explicit[a] = list.len() as isize;
            self.tracks[a] = list;
        }
    }

    /// repeats gives how often the tracks fit into the size, else into the largest size, or fill the least one.
    fn repeats(&self, l: &TrackList, a: usize) -> usize {
        let (least, most) = self.available(a);
        let most = or(self.area[a], most);
        let size = or(most, least);
        let fixed = |list: &[Track], least: f64| -> f64 {
            let size_of = |t: &Track| {
                let low = t.low.of(size);
                larger(least, at_least(or(t.high.of(size), low), low)) + self.gap[a]
            };
            list.iter().map(size_of).sum()
        };
        let part = fixed(&l.repeat, 1.0); // a track of no size counts as 1 px
        if !known(size) || !known(part) {
            return 1;
        }
        let n = unit((size + self.gap[a] - fixed(&l.before, 0.0) - fixed(&l.after, 0.0)) / part);
        let n = if known(most) { n.floor() } else { n.ceil() };
        (larger(n, 1.0) as usize).min(MAX_TRACKS / l.repeat.len()).max(1)
    }

    /// available is ComputeAvailableSizes: the least and the most that the content box may have before its size is known.
    pub fn available(&self, a: usize) -> (f64, f64) {
        let (n, percent) = (self.node, self.input.parent);
        let (f, s) = (n.plain(percent), Space::new([0.0; 2], percent));
        let (least, most) = match a {
            X => n.width_limits(&f, &s, false, true, &|_| Span::UNKNOWN),
            _ => n.height_limits(&f, &s, false, UNKNOWN),
        };
        (positive(least - self.frame.inset[a]), positive(most - self.frame.inset[a]))
    }

    fn collect(&mut self) {
        let items = self.node.items().into_iter().filter(|n| n.flows());
        let cell = |node: &'a Node| Cell {
            node,
            auto: mirror(autos(&node.style.margin), self.flip),
            align: self.aligns(node),
            from: [0; 2],
            span: [1; 2],
            placed: [false; 2],
            circular: false,
            bare: false,
            shim: 0.0,
            baseline: 0.0,
        };
        let mut cells: Vec<_> = items.map(cell).collect();
        cells.sort_by_key(|c| c.node.style.order);
        self.cells = cells;
    }

    /// aligns gives the alignments of a child along the writing of the grid.
    pub(super) fn aligns(&self, n: &Node) -> [Alignment; 2] {
        let (s, own_style) = (&self.node.style, &n.style);
        let along = |vertical| Direction { vertical, rtl: s.rtl, own: own_style.rtl, reversed: false };
        let across = along(false).resolve(own(&own_style.justify_self, &s.justify_items));
        [across, along(true).resolve(own(&own_style.align_self, &s.align_items))]
    }

    /// spread gives the alignment of the tracks.
    pub(super) fn spread(&self, axis: usize) -> Alignment {
        let s = &self.node.style;
        let word = [&s.justify_content, &s.align_content][axis];
        Direction { vertical: axis == Y, rtl: s.rtl, own: s.rtl, reversed: false }.resolve(word)
    }

    /// implicit adds the tracks that the items need besides the explicit ones.
    fn implicit(&mut self) {
        let auto = Length::of_unit(Unit::Auto);
        let plain = [Track { low: auto, high: auto, ..Track::default() }];
        for a in [X, Y] {
            let explicit = self.explicit[a];
            let low = self.cells.iter().map(|c| c.from[a]).fold(0, isize::min);
            let high = self.cells.iter().map(|c| c.from[a] + c.span[a]).fold(explicit, isize::max);
            let pattern = self.node.style.grid.as_ref().map(|g| &g.auto[a].before[..]).filter(|p| !p.is_empty()).unwrap_or(&plain);
            let part = |list, i: isize| {
                let place = i.rem_euclid(pattern.len() as isize) as usize;
                Track { list, place, ..pattern[place] }
            };
            let mut all: Vec<Track> = (low..0).map(|i| part(-1, i)).collect();
            all.append(&mut self.tracks[a]);
            all.extend((0..high - explicit).map(|i| part(-2, i)));
            for c in &mut self.cells {
                c.from[a] -= low;
                all[c.over(a)].iter_mut().for_each(|t| t.empty = false);
            }
            (self.tracks[a], self.origin[a]) = (all, -low);
        }
    }

    /// span gives the size of the area of an item in an axis whose tracks are sized.
    pub(super) fn span(&self, c: &Cell, axis: usize) -> f64 {
        let t = &self.tracks[axis][c.over(axis)];
        t[t.len() - 1].at + t[t.len() - 1].base - t[0].at
    }

    /// positions sets the places of the tracks without alignment.
    fn positions(&mut self, axis: usize) {
        let (mut at, mut seen) = (0.0, false);
        for t in &mut self.tracks[axis] {
            if !t.empty {
                if seen {
                    at += self.gap[axis];
                }
                seen = true;
            }
            t.at = at;
            at += t.base;
        }
    }

    fn sum(&self, axis: usize) -> f64 {
        self.tracks[axis].last().map_or(0.0, |t| t.at + t.base - self.tracks[axis][0].at)
    }

    /// size sizes the tracks of an axis in a room.
    fn size(&mut self, axis: usize, room: f64, percent: f64) {
        let (sized, of) = Sizing::new(self, axis, room, percent).run();
        let mut done = vec![0; sized.len()];
        for (t, n) in self.tracks[axis].iter_mut().zip(of) {
            // Only the sum counts of the tracks that were sized as one: no item ends between them.
            let part = |k: usize| unit(sized[n].base * k as f64 / sized[n].count as f64);
            t.base = part(done[n] + 1) - part(done[n]);
            done[n] += 1;
        }
        self.positions(axis);
    }

    /// widths is ComputeMinMaxSizes: the width that the items want when the columns have no room, or all that they want. An item whose
    /// width follows from its height asks again when the rows have theirs.
    fn widths(&mut self, room: f64) -> f64 {
        self.size(X, room, UNKNOWN);
        self.rows();
        if self.again(true) {
            self.size(X, room, UNKNOWN);
        }
        self.sum(X)
    }

    fn columns(&mut self) {
        self.size(X, self.area[X], self.area[X]);
        self.place(X); // the room between the columns belongs to what spans them, and may change its height
    }

    /// close_rows is the second half of ComputeGridGeometry: the height of the box, when the content has a say in it. It says whether
    /// the tracks are sized once more.
    fn close_rows(&mut self) -> bool {
        let (s, inset, i) = (&self.node.style, self.frame.inset[Y], self.input);
        if known(self.area[Y]) && (s.ratio == 0.0 || cuts(&s.overflow[Y]) || s.min[Y].unit > Unit::Auto) {
            return false;
        }
        if !known(self.used[Y]) {
            self.used[Y] = self.frame.limit(Y, self.sum(Y) + inset);
        }
        self.area[Y] = positive(self.used[Y] - inset);
        self.percent[Y] = self.area[Y];
        self.gap[Y] = or_zero(s.gap[Y].of(self.area[Y]));
        let parts = |t: &Track| t.flexible() || [t.low, t.high, t.fit].iter().any(|l| l.unit == Unit::Percent);
        let fixed = known(i.known[Y]) && i.loose && !i.again; // by a parent
        let again = s.gap[Y].unit == Unit::Percent || fixed || self.tracks[Y].iter().any(parts);
        if !again {
            self.place(Y);
        }
        again
    }

    fn rows(&mut self) {
        self.baselines(false);
        self.size(Y, or(self.area[Y], MAX_CONTENT), self.percent[Y]);
        self.place(Y);
        self.sized = true;
    }

    /// asked says whether the columns ask an item for its width. Flexible ones without a least width do so where the width is free.
    fn asked(&self, c: &Cell, free: bool) -> bool {
        let asks = |t: &Track| t.intrinsic() || free && t.flexible() || t.low.unit == Unit::Percent && !known(self.percent[X]);
        self.tracks[X][c.over(X)].iter().any(asks)
    }

    /// again says whether the rows have given an item another height than it had while the columns were sized, where that can change
    /// the width that it wants.
    fn again(&self, free: bool) -> bool {
        let base = self.percent[Y];
        let grows = |t: &Track| t.high.of(base) != t.low.of(base) || !known(t.low.of(base));
        self.cells.iter().any(|c| self.asked(c, free) && self.tracks[Y][c.over(Y)].iter().any(grows) && c.node.tied(c.stretches(Y)))
    }

    /// baselines moves the boxes of a row that stand on one line.
    fn baselines(&mut self, last: bool) {
        let mut rows: HashMap<isize, f64> = HashMap::new();
        for k in 0..self.cells.len() {
            let c = &self.cells[k];
            let content = self.tracks[Y][c.over(Y)].iter().any(|t| t.intrinsic() || t.flexible());
            let circular = c.node.style.size[Y].unit == Unit::Percent && content;
            let c = &mut self.cells[k];
            (c.shim, c.circular, c.bare) = (0.0, circular, false);
            if !c.based() {
                continue;
            }
            let c = &self.cells[k];
            let area = [self.span(c, X), if last { self.span(c, Y) } else { UNKNOWN }];
            let (f, _, out) = self.item(c, area, true);
            let c = &mut self.cells[k];
            c.bare = !known(out.baseline);
            if c.based() {
                c.baseline = or(out.baseline, out.size[Y]) + f.margin[Y][0];
                let lowest = rows.entry(c.from[Y]).or_insert(c.baseline);
                *lowest = larger(*lowest, c.baseline);
            }
        }
        for c in self.cells.iter_mut().filter(|c| c.based()) {
            c.shim = rows[&c.from[Y]] - c.baseline;
        }
    }

    /// place is FinalizeSetsGeometry: it spreads the tracks in the content box. A second call finds the room between the tracks that
    /// the first has given them, and adds to it, as in browsers.
    fn place(&mut self, axis: usize) {
        let count = self.tracks[axis].iter().filter(|t| !t.empty).count();
        let free = self.area[axis] - self.sum(axis);
        if !known(free) || self.tracks[axis].is_empty() {
            return;
        }
        let (mut at, between) = self.spread(axis).fitting(free, false).spread(free, count);
        at -= self.tracks[axis][0].at;
        let mut k = 0;
        for t in &mut self.tracks[axis] {
            t.at += at + unit(between) * k as f64;
            if !t.empty {
                k += 1;
            } else if k > 0 {
                t.at -= between;
            }
        }
    }

    /// item lays an item out in its area.
    fn item(&self, c: &Cell, area: Pair, baseline: bool) -> (Frame, Input, Output) {
        let mut f = c.node.plain(area);
        let (input, out) = c.node.lay(&f, &c.offer(area), Input { baseline, ..Input::default() });
        f.margin = mirror(f.margin, self.flip);
        (f, input, out)
    }

    fn finish(&self) {
        for c in &self.cells {
            let area = [self.span(c, X), self.span(c, Y)];
            let (f, input, _) = self.item(c, area, false);
            let (own, margin) = (input.known, sum(&f.margin));
            c.node.compute(Input { last: true, ..input });
            let at = [X, Y].map(|a| {
                let free = area[a] - own[a] - margin[a];
                let mut at = self.tracks[a][c.over(a).start].at + f.margin[a][0] + c.align[a].within(free, c.auto[a], false);
                if a == Y && c.based() {
                    at += c.shim;
                }
                at += self.frame.before(a);
                if self.flip[a] { self.used[a] - at - own[a] } else { at }
            });
            c.node.set(at, own);
            c.node.shift(area, self.node.style.rtl);
        }
        self.out_of_flow(self.used);
    }

    fn first_baseline(&self) -> f64 {
        // The first row counts, in it the items on the baseline, and of these the first one.
        let Some(pick) = self.cells.iter().min_by_key(|c| (c.from[Y], !c.based(), c.from[X])) else { return UNKNOWN };
        let top = self.frame.before(Y) + self.tracks[Y][pick.over(Y).start].at;
        if pick.based() {
            return top + pick.shim + pick.baseline;
        }
        let area = [self.span(pick, X), self.span(pick, Y)];
        let (f, input, out) = self.item(pick, area, true);
        let size = input.known;
        let free = area[Y] - size[Y] - sum(&f.margin)[Y];
        top + f.margin[Y][0] + pick.align[Y].within(free, pick.auto[Y], false) + or(out.baseline, size[Y])
    }
}
