use std::collections::HashMap;
use std::ops::Range;

use super::align::{Alignment, Direction, Place};
use super::compute::{Frame, Input, Node, Output, fit, own};
use super::number::*;
use super::sizing::Sizing;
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
    pub(super) fn grid(&self, mut input: Input) -> Output {
        let mut g = self.gridder(input);
        if known(g.used[X]) && known(g.used[Y]) && !input.last && !input.baseline {
            return Output::new(g.used, UNKNOWN);
        }
        g.explicit_tracks();
        g.collect();
        g.auto_place();
        g.implicit();
        let free = !known(g.used[X]);
        g.columns(free);
        g.rows();
        if g.again(free) {
            if !known(g.area[Y]) {
                g.close(); // the height stays, whatever the rows take then
            }
            g.columns(free);
            g.rows();
        }
        if free {
            input.known[X] = g.used[X];
            return self.compute(input); // percentages have a base now
        }
        if !known(g.area[Y]) {
            g.close_rows();
        }
        g.place(Y);
        g.baselines(true);
        if input.last {
            g.finish();
        }
        Output::new(g.used, g.first_baseline())
    }

    fn gridder(&self, input: Input) -> Gridder<'_> {
        let (mut frame, size) = self.outer(&input);
        let used = self.fill(&frame, size);
        let flip = [self.style.rtl, false];
        frame.mirror(flip);
        let mut area = [X, Y].map(|a| positive(used[a] - frame.inset[a]));
        let percent = [area[X], self.base(&frame, &input, used)[Y]];
        if input.loose[Y] && !known(frame.size[Y]) && self.style.ratio == 0.0 {
            area[Y] = UNKNOWN; // the content has decided the height, and does so again
        }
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
            gap: [X, Y].map(|a| or_zero(self.style.gap[a].of(or_zero(percent[a])))),
            sized: false,
            area,
            percent,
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

    /// fills_area says whether an item takes the size of its area in an axis. Of one with a ratio, only one axis does.
    fn fills_area(&self, a: usize, f: &Frame) -> bool {
        if !self.stretches(a) || self.node.style.ratio == 0.0 {
            return self.stretches(a);
        }
        let stretch = |a: usize| self.align[a].place == Place::Stretch;
        !known(f.size[1 - a]) && if a == X { stretch(X) || !stretch(Y) } else { stretch(Y) || !self.stretches(X) }
    }

    /// loose says whether the height of an item is no base for percentages, since its content gives it.
    fn loose(&self, f: &Frame) -> bool {
        !known(f.size[Y]) && !self.stretches(Y) && self.node.style.ratio == 0.0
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
        // The limits count for this also when the parent asks for the content alone.
        let f = if self.input.content { self.node.plain(self.input.parent) } else { self.frame };
        let inset = self.frame.inset[a];
        let (most, least) = (or(self.area[a], f.max[a] - inset), f.min[a] - inset);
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
        self.tracks[axis].last().map_or(0.0, |t| t.at + t.base)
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

    /// columns sizes the columns, after the width of the grid itself when its content and its room decide it.
    fn columns(&mut self, free: bool) {
        if free {
            self.used[X] = self.width();
            self.area[X] = positive(self.used[X] - self.frame.inset[X]);
            self.percent[X] = self.area[X];
            self.gap[X] = or_zero(self.node.style.gap[X].of(self.area[X]));
            if self.node.style.ratio > 0.0 && !known(self.used[Y]) {
                self.used = self.node.fill(&self.frame, self.used);
                self.area[Y] = positive(self.used[Y] - self.frame.inset[Y]);
                self.percent[Y] = self.area[Y];
            }
        }
        self.size(X, self.area[X], self.area[X]);
        self.place(X); // the room between the columns belongs to what spans them, and may change its height
    }

    fn width(&mut self) -> f64 {
        let (room, inset) = (self.input.room[X], self.frame.inset[X]);
        let most = at_most(room, self.frame.max[X]) - inset;
        let mut under = |room| {
            self.size(X, room, UNKNOWN);
            self.sum(X)
        };
        let content = if definite(room) { fit(most, under) } else { under(room) };
        let size = self.frame.limit(X, content + inset);
        if self.input.content { self.filled(X, size) } else { size }
    }

    /// close_rows gives the grid the height of its rows. Where that height changes a row, the rows are sized again.
    fn close_rows(&mut self) {
        let (total, inset, i) = (self.sum(Y), self.frame.inset[Y], self.input);
        self.close();
        let parts = |t: &Track| t.flexible() || [t.low, t.high, t.fit].iter().any(|l| l.unit == Unit::Percent);
        let fixed = known(i.known[Y]) && i.loose[Y] && !i.again; // by a parent
        if self.area[Y] - total > EPSILON || fixed || self.tracks[Y].iter().any(parts) {
            self.size(Y, self.area[Y], self.area[Y]);
        }
        if self.input.content && !known(self.input.known[Y]) {
            self.used[Y] = self.filled(Y, self.sum(Y) + inset);
        }
    }

    /// close gives the grid the height of its rows as they are.
    fn close(&mut self) {
        let inset = self.frame.inset[Y];
        if !known(self.used[Y]) {
            self.used[Y] = self.frame.limit(Y, self.sum(Y) + inset);
        }
        self.area[Y] = positive(self.used[Y] - inset);
        self.percent[Y] = self.area[Y];
        self.gap[Y] = or_zero(self.node.style.gap[Y].of(self.area[Y]));
    }

    /// filled gives the size of the content for a parent that asks for it alone: automatic tracks fill the least size of the box, so
    /// that one counts too.
    fn filled(&self, axis: usize, size: f64) -> f64 {
        if self.spread(axis).fills() && self.tracks[axis].iter().any(Track::stretches) {
            return at_least(size, self.node.plain(self.input.parent).min[axis]);
        }
        size
    }

    fn rows(&mut self) {
        self.baselines(false);
        self.size(Y, or(self.area[Y], MAX_CONTENT), self.percent[Y]);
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
            let (size, f) = self.item(c, area, !last);
            let again = last && c.loose(&f);
            let input = Input { known: size, parent: area, room: area, loose: [false, again], again, ..Input::default() };
            let out = c.node.compute(Input { baseline: true, ..input });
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

    /// place sets the places of the tracks in the content box.
    fn place(&mut self, axis: usize) {
        self.positions(axis);
        let count = self.tracks[axis].iter().filter(|t| !t.empty).count();
        let free = self.area[axis] - self.sum(axis);
        let (at, between) = self.spread(axis).fitting(free, false).spread(free, count);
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

    /// item gives the size of an item in its area.
    fn item(&self, c: &Cell, area: Pair, baseline: bool) -> (Pair, Frame) {
        let mut f = c.node.frame(area, area);
        let margin = sum(&f.margin);
        let mut size = [X, Y].map(|a| {
            let fills = !known(f.size[a]) && known(area[a]) && c.fills_area(a, &f);
            f.limit(a, if fills { positive(area[a] - margin[a]) } else { f.size[a] })
        });
        size = c.node.fill(&f, size);
        size = [X, Y].map(|a| f.limit(a, size[a]));
        if !known(size[X]) || !known(size[Y]) && !baseline {
            let room = [positive(area[X] - margin[X]), or(area[Y] - margin[Y], MAX_CONTENT)];
            let got = c.node.compute(Input { known: size, parent: area, room, ..Input::default() }).size;
            size[X] = or(size[X], f.limit(X, got[X]));
            if !baseline {
                size[Y] = or(size[Y], f.limit(Y, got[Y]));
            }
        }
        f.margin = mirror(f.margin, self.flip);
        (size, f)
    }

    fn finish(&self) {
        for c in &self.cells {
            let area = [self.span(c, X), self.span(c, Y)];
            let (own, f) = self.item(c, area, false);
            let (again, margin) = (c.loose(&f), sum(&f.margin));
            let input = Input { known: own, parent: area, room: area, loose: [false, again], again, ..Input::default() };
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
        let (size, f) = self.item(pick, area, false);
        let again = pick.loose(&f);
        let input = Input { known: size, parent: area, room: area, loose: [false, again], again, ..Input::default() };
        let out = pick.node.compute(Input { baseline: true, ..input });
        let free = area[Y] - size[Y] - sum(&f.margin)[Y];
        top + f.margin[Y][0] + pick.align[Y].within(free, pick.auto[Y], false) + or(out.baseline, size[Y])
    }
}
