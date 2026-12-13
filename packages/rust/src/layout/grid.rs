use std::collections::HashMap;
use std::ops::Range;

use super::align::{Alignment, Direction, Place};
use super::compute::{Frame, Input, Node, Output, cuts, own};
use super::number::*;
use super::sizing::Sizing;
use super::space::{Space, Span, Way};
use super::style::{Length, Unit, X, Y, autos};
use super::tracks::{Run, Track, TrackList};
use crate::deep;

/// Cell is an item of a grid: from which track it runs in each axis, and over how many.
pub(super) struct Cell<'a> {
    pub node: &'a Node,
    pub auto: Sides<bool>,
    pub align: [Alignment; 2],
    pub from: [isize; 2],
    pub span: [isize; 2],
    /// The tracks of the item, in the list of the grid.
    over: [Range<usize>; 2],
    pub placed: [bool; 2],
    /// The height is a part of a row that the content decides.
    circular: bool,
    /// It has no baseline of its own; when it is circular too, it does not stand on the baseline.
    bare: bool,
    /// What a box goes down to stand on the baseline of its row.
    pub shim: f64,
    baseline: f64,
}

/// Section is a piece of a run between two edges of items.
struct Section {
    /// Its first column or row.
    from: usize,
    /// The tracks that stand for them; the one at k has every (length)th of them, from the kth on.
    tracks: Range<usize>,
}

#[derive(Default)]
pub(super) struct LineList {
    sections: Vec<Section>,
    /// Of all columns or rows.
    pub count: usize,
}

/// part gives how many of n tracks are the kth of a list, when the list repeats itself.
fn part(n: usize, k: usize, length: usize) -> usize {
    (n + length - 1).saturating_sub(k) / length
}

pub(super) struct Gridder<'a> {
    pub node: &'a Node,
    pub frame: Frame,
    input: Input,
    /// The border box, as far as it is known.
    used: Pair,
    pub flip: [bool; 2],
    runs: [Vec<Run>; 2],
    pub lines: [LineList; 2],
    pub tracks: [Vec<Track>; 2],
    pub explicit: [isize; 2],
    /// How many implicit tracks stand before line 1.
    pub origin: [isize; 2],
    pub cells: Vec<Cell<'a>>,
    pub gap: Pair,
    /// What the alignment leaves before the tracks.
    start: Pair,
    /// The gap, with what the alignment adds to it.
    between: Pair,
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
            runs: Default::default(),
            lines: Default::default(),
            tracks: Default::default(),
            explicit: [0; 2],
            origin: [0; 2],
            cells: Vec::new(),
            gap: [X, Y].map(|a| or_zero(self.style.gap[a].of(or_zero(area[a])))),
            start: [0.0; 2],
            between: [0.0; 2],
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
        s.ratio > 0.0 || self.follows()
    }

    /// follows says whether the width that the content wants follows from the height of the box.
    pub(super) fn follows(&self) -> bool {
        let s = &self.style;
        let mut inside = self.children.iter().filter(|c| c.flows());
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
        self.over[axis].clone()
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

impl LineList {
    /// section finds the one that holds a column or a row.
    fn section(&self, i: usize) -> &Section {
        &self.sections[self.sections.partition_point(|s| s.from <= i) - 1]
    }
}

impl<'a> Gridder<'a> {
    /// explicit_tracks repeats the tracks of repeat(auto-fill) as often as they fit.
    fn explicit_tracks(&mut self) {
        let Some(style) = &self.node.style.grid else { return };
        for a in [X, Y] {
            let l = &style.template[a];
            let mut runs = l.before.clone();
            if !l.repeat.is_empty() {
                let count = self.repeats(l, a) * l.repeat.len();
                runs.push(Run { tracks: l.repeat.clone(), count, phase: 0, fit: l.fit });
                runs.extend_from_slice(&l.after);
            }
            self.explicit[a] = runs.iter().map(|r| r.count).sum::<usize>() as isize;
            self.runs[a] = runs;
        }
    }

    /// repeats gives how often the tracks fit into the size, else into the largest size, or fill the least one.
    fn repeats(&self, l: &TrackList, a: usize) -> usize {
        let ((least, most), gap) = (self.available(a), self.gap[a]);
        let (base, most) = (or(self.area[a], least), or(self.area[a], most)); // the base is the one of percentages
        let size = |list: &[Track], least: f64| -> f64 {
            let size_of = |t: &Track| {
                let low = t.low.of(base);
                larger(least, at_least(or(t.high.of(base), low), low)) + gap
            };
            list.iter().map(size_of).sum()
        };
        let runs = l.before.iter().chain(&l.after);
        let fixed = runs.fold(-gap, |sum, r| sum + size(&r.tracks, 0.0) * (r.count / r.tracks.len()) as f64);
        let part = size(&l.repeat, 1.0); // a track of no size counts as 1 px
        if !known(part) {
            return 1;
        }
        let n = if known(most) { unit((most - fixed) / part).floor() } else { unit((base - fixed) / part).ceil() };
        larger(n, 1.0) as usize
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
            over: [0..0, 0..0],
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
            let first = if explicit > 0 { explicit } else { low };
            // The line where the last item or the last explicit track ends.
            let high = self.cells.iter().map(|c| c.from[a] + c.span[a]).fold(first, isize::max);
            let style = self.node.style.grid.as_ref();
            let pattern: Vec<Track> = style.map_or(Vec::new(), |g| g.auto[a].before.iter().flat_map(|r| r.tracks.clone()).collect());
            let tracks = if pattern.is_empty() { plain.to_vec() } else { pattern };
            let mut runs = std::mem::take(&mut self.runs[a]);
            let last = if explicit > 0 { 0 } else { high }; // without explicit tracks the ones before them are all
            if low < last {
                let phase = low.rem_euclid(tracks.len() as isize) as usize;
                runs.insert(0, Run { tracks: tracks.clone(), count: (last - low) as usize, phase, fit: false });
            }
            if explicit > 0 && high > explicit {
                runs.push(Run { tracks, count: (high - explicit) as usize, phase: 0, fit: false });
            }
            self.cells.iter_mut().for_each(|c| c.from[a] -= low);
            self.origin[a] = -low;
            self.cut_runs(a, &runs);
        }
    }

    /// cut_runs cuts the runs of an axis where items begin and end.
    fn cut_runs(&mut self, a: usize, runs: &[Run]) {
        let mut edges: Vec<usize> = self.cells.iter().flat_map(|c| [c.from[a] as usize, (c.from[a] + c.span[a]) as usize]).collect();
        edges.sort_unstable();
        edges.dedup();
        let mut edges = edges.into_iter().peekable();
        let (mut l, mut tracks) = (LineList::default(), Vec::new());
        for r in runs {
            let (mut done, length) = (0, r.tracks.len());
            while done < r.count {
                while edges.next_if(|edge| *edge <= l.count).is_some() {}
                let n = edges.peek().map_or(r.count - done, |edge| (r.count - done).min(edge - l.count));
                let first = tracks.len();
                tracks.extend((0..n.min(length)).map(|k| Track {
                    count: part(n, k, length),
                    empty: r.fit,
                    ..r.tracks[(r.phase + done + k) % length]
                }));
                l.sections.push(Section { from: l.count, tracks: first..tracks.len() });
                (l.count, done) = (l.count + n, done + n);
            }
        }
        for c in &mut self.cells {
            let (first, last) = (l.section(c.from[a] as usize), l.section((c.from[a] + c.span[a]) as usize - 1));
            c.over[a] = first.tracks.start..last.tracks.end;
            tracks[c.over(a)].iter_mut().for_each(|t| t.empty = false);
        }
        (self.lines[a], self.tracks[a]) = (l, tracks);
    }

    /// within is ComputeTrackOffsetInRange: the size of the first n columns or rows of a section, without the room between them. The
    /// steps of 1/64 px that a whole number of them does not share go to the first ones.
    fn within(&self, a: usize, s: &Section, n: usize) -> f64 {
        let held = |(k, t): (usize, &Track)| {
            let (size, held) = ((t.base * 64.0) as usize, part(n, k, s.tracks.len()));
            held * (size / t.count) + held.min(size % t.count)
        };
        self.tracks[a][s.tracks.clone()].iter().enumerate().map(held).sum::<usize>() as f64 / 64.0
    }

    /// before gives the place where a column or a row begins. An empty one has no room of its own: there the next one would begin.
    pub(super) fn before(&self, a: usize, i: usize) -> f64 {
        let s = self.lines[a].section(i);
        let (before, t) = (&self.tracks[a][..s.tracks.start], &self.tracks[a][s.tracks.start]);
        if !t.empty {
            let n = i - s.from;
            return t.at + self.within(a, s, n) + self.between[a] * n as f64;
        }
        if before.iter().any(|t| !t.empty) { t.at + self.between[a] } else { t.at }
    }

    /// behind gives the place where the one before a line ends.
    pub(super) fn behind(&self, a: usize, i: usize) -> f64 {
        let s = self.lines[a].section(i - 1);
        let (t, n) = (&self.tracks[a][s.tracks.start], i - s.from);
        if t.empty { t.at } else { t.at + self.within(a, s, n) + self.between[a] * (n - 1) as f64 }
    }

    /// span gives the size of the area of an item in an axis whose tracks are sized.
    pub(super) fn span(&self, c: &Cell, axis: usize) -> f64 {
        let t = &self.tracks[axis][c.over(axis)];
        t[t.len() - 1].end(self.between[axis]) - t[0].at
    }

    /// positions sets the places of the tracks.
    fn positions(&mut self, axis: usize) {
        let (mut at, between, mut seen) = (self.start[axis], self.between[axis], false);
        for t in &mut self.tracks[axis] {
            if !t.empty && seen {
                at += between;
            }
            seen |= !t.empty;
            t.at = at;
            at = t.end(between);
        }
    }

    fn sum(&self, axis: usize) -> f64 {
        self.tracks[axis].last().map_or(0.0, |t| t.end(self.between[axis]) - self.start[axis])
    }

    /// size sizes the tracks of an axis in a room.
    fn size(&mut self, axis: usize, room: f64, percent: f64) {
        let sized = Sizing::new(self, axis, room, percent).run();
        self.tracks[axis].iter_mut().zip(sized).for_each(|(t, sized)| t.base = sized.base);
        (self.start[axis], self.between[axis]) = (0.0, self.gap[axis]);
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
        let count = self.tracks[axis].iter().filter(|t| !t.empty).map(|t| t.count).sum();
        let free = self.area[axis] - self.sum(axis);
        if !known(free) || self.tracks[axis].is_empty() {
            return;
        }
        let (at, between) = self.spread(axis).fitting(free, false).spread(free, count);
        self.start[axis] = at;
        self.between[axis] += unit(between);
        self.positions(axis);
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
