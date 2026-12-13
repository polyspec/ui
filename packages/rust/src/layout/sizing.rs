use std::collections::BTreeMap;

use super::compute::{Frame, Input};
use super::grid::{Cell, Gridder};
use super::number::*;
use super::style::{Length, Unit, Y};
use super::tracks::Track;

/// Sizing finds the sizes of the tracks of one axis, by the steps that CSS gives for it.
pub(super) struct Sizing<'a> {
    grid: &'a Gridder<'a>,
    /// Each stands for all tracks of one kind between two edges of items, as browsers size them.
    list: Vec<Track>,
    /// Which one stands for a track.
    of: Vec<usize>,
    axis: usize,
    over: usize,
    /// The gap.
    between: f64,
    /// The size of the content box, or what it is sized under: MAX_CONTENT or MIN_CONTENT.
    space: f64,
    /// The base of percentages.
    base: f64,
}

/// Want is what an item asks of its tracks.
struct Want {
    /// The smallest size, and the sizes of the content.
    least: f64,
    low: f64,
    high: f64,
    tracks: Vec<usize>,
}

/// Growth is one step of the sizing: a size of each item is given to the tracks of one kind.
struct Growth {
    size: fn(&Want) -> f64,
    /// The tracks that grow.
    into: fn(&Track) -> bool,
    /// The tracks that take what is left when all have their limit.
    beyond: fn(&Track) -> bool,
    /// The limits grow, and not the bases.
    limits: bool,
}

fn low_intrinsic(t: &Track) -> bool {
    t.low.intrinsic()
}

fn high_intrinsic(t: &Track) -> bool {
    t.high.intrinsic()
}

fn high_content(t: &Track) -> bool {
    t.high.intrinsic() || t.fit.unit != Unit::Unset
}

fn high_max(t: &Track) -> bool {
    t.high.unit <= Unit::Auto || t.high.unit == Unit::MaxContent
}

fn low_max(t: &Track) -> bool {
    t.low.unit == Unit::MaxContent
}

fn low_words(t: &Track) -> bool {
    matches!(t.low.unit, Unit::MinContent | Unit::MaxContent)
}

fn none(_: &Track) -> bool {
    false
}

/// Asked is an item whose size in the other axis is known as far as it can be.
struct Asked {
    frame: Frame,
    size: Pair,
    parent: Pair,
    /// The margins, and how far the item goes down to its baseline.
    around: f64,
}

impl<'a> Sizing<'a> {
    pub fn new(grid: &'a Gridder<'a>, axis: usize, space: f64, base: f64) -> Sizing<'a> {
        let mut z = Sizing { grid, list: Vec::new(), of: Vec::new(), axis, over: 1 - axis, between: grid.gap[axis], space, base };
        z.join(&grid.tracks[axis]);
        z
    }

    /// join makes one track of those that the same word of a repeat() gives, or the same word of the automatic tracks, as far as no
    /// item begins or ends between them.
    fn join(&mut self, tracks: &[Track]) {
        let mut edge = vec![false; tracks.len() + 1];
        for c in &self.grid.cells {
            let over = c.over(self.axis);
            (edge[over.start], edge[over.end]) = (true, true);
        }
        let mut first = 0; // of the tracks since the last edge
        for (k, t) in tracks.iter().enumerate() {
            if edge[k] || k == 0 || t.list != tracks[k - 1].list || t.empty != tracks[k - 1].empty {
                first = self.list.len();
            }
            let n = (first..self.list.len()).find(|n| self.list[*n].place == t.place).unwrap_or(self.list.len());
            if n == self.list.len() {
                self.list.push(Track { count: 0, ..*t });
            }
            self.list[n].count += 1;
            self.of.push(n);
        }
    }

    fn resolve(&self, l: Length) -> Length {
        if l.unit == Unit::Percent && !known(self.base) { Length::of_unit(Unit::Auto) } else { l }
    }

    pub fn run(mut self) -> (Vec<Track>, Vec<usize>) {
        for k in 0..self.list.len() {
            let mut t = self.list[k];
            (t.low, t.high) = (self.resolve(t.low), self.resolve(t.high));
            (t.base, t.limit, t.unbounded) = (0.0, MAX_CONTENT, false);
            if t.empty {
                t.limit = 0.0;
            } else {
                let count = t.count as f64;
                (t.base, t.most) = (or_zero(t.low.of(self.base)) * count, t.fit.of(self.base) * count);
                let most = t.high.of(self.base) * count;
                if known(most) {
                    t.limit = larger(most, t.base);
                }
            }
            self.list[k] = t;
        }
        self.content();
        self.maximize();
        self.flex();
        self.stretch();
        (self.list, self.of)
    }

    /// tracks_of gives the tracks of an item that have room, and gaps the room between some tracks.
    fn tracks_of(&self, c: &Cell) -> Vec<usize> {
        let mut tracks: Vec<usize> = Vec::new();
        for &n in &self.of[c.over(self.axis)] {
            if tracks.last().is_none_or(|last| n > *last) && !self.list[n].empty {
                tracks.push(n);
            }
        }
        tracks
    }

    fn gaps(&self, tracks: &[usize]) -> f64 {
        self.between * tracks.iter().map(|k| self.list[*k].count).sum::<usize>().saturating_sub(1) as f64
    }

    /// open gives all tracks that have room.
    fn open(&self) -> Vec<usize> {
        (0..self.list.len()).filter(|k| !self.list[*k].empty).collect()
    }

    fn left(&self, tracks: &[usize]) -> f64 {
        tracks.iter().fold(self.space - self.gaps(tracks), |left, k| left - self.list[*k].base)
    }

    /// crosses says whether one of some tracks is flexible.
    fn crosses(&self, tracks: &[usize]) -> bool {
        tracks.iter().any(|k| self.list[*k].flexible())
    }

    /// content grows the tracks that their items decide, first by the items of one track, then by those of two, and so on. The items
    /// that cross a flexible track come last and together.
    fn content(&mut self) {
        let (mut groups, mut flexible) = (BTreeMap::<isize, Vec<&Cell>>::new(), Vec::new());
        for c in &self.grid.cells {
            let tracks = self.tracks_of(c);
            if self.crosses(&tracks) {
                flexible.push(c);
            } else if tracks.iter().any(|k| self.list[*k].intrinsic()) {
                groups.entry(c.span[self.axis]).or_default().push(c);
            }
        }
        for items in groups.values() {
            self.group(items, false);
        }
        self.group(&flexible, true);
        for t in &mut self.list {
            if t.limit == MAX_CONTENT && t.high.intrinsic() {
                t.limit = t.base;
            }
        }
    }

    /// group does the steps of CSS Grid 12.5, in their order. Browsers leave one out: under the widest content, automatic tracks do
    /// not grow to it.
    fn group(&mut self, items: &[&Cell], flex: bool) {
        if items.is_empty() {
            return;
        }
        let want = |cell| {
            let tracks = self.tracks_of(cell);
            let (least, low, high) = (self.least(cell), self.measure(cell, MIN_CONTENT), self.measure(cell, MAX_CONTENT));
            Want { least, low, high, tracks }
        };
        let wants: Vec<Want> = items.iter().copied().map(want).collect();
        self.grow(&wants, &Growth { size: |w| w.least, into: low_intrinsic, beyond: high_content, limits: false }, flex);
        self.grow(&wants, &Growth { size: |w| w.low, into: low_words, beyond: high_content, limits: false }, flex);
        self.grow(&wants, &Growth { size: |w| w.high, into: low_max, beyond: high_max, limits: false }, flex);
        for t in &mut self.list {
            t.limit = larger(t.limit, t.base);
        }
        if flex {
            return;
        }
        let endless: Vec<bool> = self.list.iter().map(|t| t.limit == MAX_CONTENT && t.high.intrinsic()).collect();
        self.grow(&wants, &Growth { size: |w| w.low, into: high_intrinsic, beyond: none, limits: true }, false);
        for (t, endless) in self.list.iter_mut().zip(endless) {
            t.unbounded = endless && t.limit != MAX_CONTENT;
        }
        self.grow(&wants, &Growth { size: |w| w.high, into: high_max, beyond: none, limits: true }, false);
        self.list.iter_mut().for_each(|t| t.unbounded = false);
    }

    /// grow does one step for all items of a group: each track keeps the largest growth that one of them plans for it.
    fn grow(&mut self, wants: &[Want], s: &Growth, flex: bool) {
        let mut planned = vec![None; self.list.len()];
        for w in wants {
            let mut space = (s.size)(w) - self.gaps(&w.tracks);
            let mut into = Vec::with_capacity(w.tracks.len());
            for &k in &w.tracks {
                let t = &self.list[k];
                space -= if s.limits && t.limit != MAX_CONTENT { t.limit } else { t.base };
                if (s.into)(t) && (!flex || t.flexible()) {
                    into.push(k);
                }
            }
            for (k, extra) in into.iter().zip(self.distribute(positive(space), &into, s, flex)) {
                planned[*k] = Some(larger(planned[*k].unwrap_or(0.0), extra));
            }
        }
        for (t, extra) in self.list.iter_mut().zip(planned) {
            let Some(extra) = extra else { continue };
            if !s.limits {
                t.base += extra;
            } else if t.limit == MAX_CONTENT {
                t.limit = t.base + extra;
            } else {
                t.limit += extra;
            }
        }
    }

    /// distribute shares the room that an item lacks among tracks: by their factors when they are flexible, and else equally up to
    /// their limits, and then beyond.
    fn distribute(&self, space: f64, into: &[usize], s: &Growth, flex: bool) -> Vec<f64> {
        if flex {
            return self.by_factor(space, into);
        }
        let rooms: Vec<f64> = into.iter().map(|k| self.room_of(&self.list[*k], s.limits)).collect();
        let all: Vec<usize> = (0..into.len()).collect();
        let (mut extra, left, order) = self.equally(space, into, &rooms, &all);
        if left <= EPSILON {
            return extra;
        }
        let beyond: Vec<usize> = all.iter().copied().filter(|n| s.limits || (s.beyond)(&self.list[into[*n]])).collect();
        let room = |(k, extra): (&usize, &f64)| {
            let t = &self.list[*k];
            let now = if t.limit == MAX_CONTENT { t.base } else { t.limit };
            // fit-content() holds here too.
            if s.limits && known(t.most) { positive(t.most - now - extra) } else { MAX_CONTENT }
        };
        let rooms: Vec<f64> = into.iter().zip(&extra).map(room).collect();
        let (more, ..) = self.equally(left, into, &rooms, if beyond.is_empty() { &order } else { &beyond });
        extra.iter_mut().zip(more).for_each(|(extra, more)| *extra += more);
        extra
    }

    /// room_of gives how far a track may grow.
    fn room_of(&self, t: &Track, limits: bool) -> f64 {
        if !limits {
            positive(t.limit - t.base)
        } else if t.limit != MAX_CONTENT && !t.unbounded {
            0.0
        } else if !known(t.most) {
            MAX_CONTENT
        } else if t.limit == MAX_CONTENT {
            positive(t.most - t.base)
        } else {
            positive(larger(t.most, t.base) - t.limit)
        }
    }

    /// by_factor gives each track its part of what the ones before it have left, in numbers of 32 bits as in fraction.
    fn by_factor(&self, mut space: f64, tracks: &[usize]) -> Vec<f64> {
        let mut sum = tracks.iter().fold(0f32, |sum, k| sum + self.list[*k].factor());
        if sum == 0.0 {
            let all: Vec<usize> = (0..tracks.len()).collect();
            return self.equally(space, tracks, &vec![MAX_CONTENT; tracks.len()], &all).0;
        }
        let mut extra = Vec::with_capacity(tracks.len());
        for k in tracks {
            let (factor, mut part) = (self.list[*k].factor(), space);
            if factor < sum {
                part = f64::from((space * 64.0) as f32 * factor / sum).trunc() / 64.0;
                sum -= factor;
            } else {
                sum = 0.0;
            }
            space -= part;
            extra.push(part);
        }
        extra
    }

    /// equally shares a space among some tracks with the given rooms. The smallest rooms come first, and each takes its part of what
    /// the ones before it have left, so that the rounded parts add up to the whole.
    fn equally(&self, mut space: f64, tracks: &[usize], rooms: &[f64], among: &[usize]) -> (Vec<f64>, f64, Vec<usize>) {
        let (mut extra, mut order) = (vec![0.0; rooms.len()], among.to_vec());
        order.sort_by(|a, b| rooms[*a].total_cmp(&rooms[*b]));
        let count = |n: usize| self.list[tracks[n]].count;
        let mut all: usize = order.iter().map(|n| count(*n)).sum();
        for &n in &order {
            extra[n] = smaller(unit(space * count(n) as f64 / all as f64), rooms[n]);
            all -= count(n);
            space -= extra[n];
        }
        (extra, space, order)
    }

    /// maximize gives the tracks the room that is left, up to their limits.
    fn maximize(&mut self) {
        let mut tracks = self.open();
        let space = if definite(self.space) { self.left(&tracks) } else { self.space };
        tracks.retain(|k| {
            let t = &self.list[*k];
            !t.flexible() && t.limit > t.base + EPSILON && (t.limit != MAX_CONTENT || definite(self.space))
        });
        if space <= EPSILON {
            return;
        }
        let rooms: Vec<f64> = tracks.iter().map(|k| self.list[*k].limit - self.list[*k].base).collect();
        let all: Vec<usize> = (0..tracks.len()).collect();
        let extra = self.equally(space, &tracks, &rooms, &all).0;
        for (k, extra) in tracks.iter().zip(extra) {
            self.list[*k].base += extra;
        }
    }

    /// stretch gives what is still left to the automatic tracks.
    fn stretch(&mut self) {
        if !self.grid.spread(self.axis).fills() || !definite(self.space) {
            return;
        }
        let mut tracks = self.open();
        let mut free = positive(self.left(&tracks));
        tracks.retain(|k| self.list[*k].stretches());
        let mut count: usize = tracks.iter().map(|k| self.list[*k].count).sum();
        for k in tracks {
            let t = &mut self.list[k];
            let part = unit(free * t.count as f64 / count as f64);
            t.base += part;
            free -= part;
            count -= t.count;
        }
    }

    /// flex gives the flexible tracks their size.
    fn flex(&mut self) {
        let all = self.open();
        if self.space == MIN_CONTENT || !self.crosses(&all) {
            return;
        }
        let fr = if self.space == MAX_CONTENT { self.free_fraction(&all) } else { self.fraction(&all, self.space - self.gaps(&all)) };
        let mut left = 0f32; // what rounding has cut from the tracks before
        for t in self.list.iter_mut().filter(|t| !t.empty && t.flexible()) {
            let share = fr * t.factor() + left;
            let size = (f64::from(share) + TINY).floor();
            if size >= t.base * 64.0 {
                (t.base, left) = (size / 64.0, (share - size as f32).max(0.0));
            }
        }
    }

    /// free_fraction gives the size of 1fr when the content decides: the largest that a track or an item needs.
    fn free_fraction(&self, all: &[usize]) -> f32 {
        let tracks = all.iter().map(|k| &self.list[*k]).filter(|t| t.flexible());
        let mut fr = tracks.map(|t| (t.base * 64.0) as f32 / t.factor().max(t.count as f32)).fold(0.0, f32::max);
        for c in &self.grid.cells {
            let tracks = self.tracks_of(c);
            if self.crosses(&tracks) {
                fr = fr.max(self.fraction(&tracks, self.measure(c, MAX_CONTENT) - self.gaps(&tracks)));
            }
        }
        fr
    }

    /// fraction gives the size of 1fr when tracks fill a room.
    /// Browsers do this in numbers of 32 bits and in steps of 1/64 px, and every operation here rounds as theirs does.
    fn fraction(&self, tracks: &[usize], room: f64) -> f32 {
        let mut fixed = vec![false; tracks.len()];
        loop {
            let (mut left, mut sum) = (room, 0f32);
            for (k, fixed) in tracks.iter().zip(&fixed) {
                let t = &self.list[*k];
                if t.flexible() && !fixed {
                    sum += t.factor();
                } else {
                    left -= t.base;
                }
            }
            let fr = (positive(left) * 64.0) as f32 / sum.max(1.0);
            let mut more = false;
            for (k, fixed) in tracks.iter().zip(&mut fixed) {
                let t = &self.list[*k];
                if !*fixed && t.flexible() && f64::from(fr * t.factor()) < t.base * 64.0 - EPSILON {
                    (*fixed, more) = (true, true);
                }
            }
            if !more {
                return fr;
            }
        }
    }

    fn ask(&self, c: &Cell) -> Asked {
        let (n, a, o) = (c.node, self.axis, self.over);
        let mut parent = [UNKNOWN; 2];
        parent[o] = self.cross_of(c);
        let frame = n.frame(parent, [MAX_CONTENT; 2]);
        let (ratio, margin) = (n.style.ratio > 0.0, sum(&frame.margin));
        let mut size = n.fill(&frame, frame.size);
        if !known(frame.size[o]) && c.stretches(o) && known(parent[o]) && !(ratio && known(frame.size[a])) {
            size[o] = frame.limit(o, parent[o] - margin[o]);
            if ratio {
                size[a] = n.ratio(&frame, o, size[o]);
            }
        }
        size[o] = frame.clamp(o, size[o]);
        let around = margin[a] + if a == Y { c.shim } else { 0.0 };
        Asked { frame, size, parent, around }
    }

    /// cross_of gives the size of the area of an item in the other axis. Before the rows are sized, those with a fixed size are known.
    fn cross_of(&self, c: &Cell) -> f64 {
        let g = self.grid;
        if self.axis == Y || g.sized {
            return g.span(c, self.over);
        }
        let size = |t: &Track| if t.empty { UNKNOWN } else { at_least(t.high.of(g.percent[Y]), t.low.of(g.percent[Y])) };
        g.tracks[Y][c.over(Y)].iter().map(size).fold(g.gap[Y] * (c.span[Y] - 1) as f64, |sum, size| sum + size)
    }

    /// measure gives the outer size of an item in a room.
    fn measure(&self, c: &Cell, room: f64) -> f64 {
        let q = self.ask(c);
        let mut size = q.size[self.axis];
        if !known(size) {
            size = self.inside(c, &q, room);
        }
        q.frame.limit(self.axis, size) + q.around
    }

    /// inside gives the size that the content of an item wants.
    fn inside(&self, c: &Cell, q: &Asked, room: f64) -> f64 {
        let (a, o) = (self.axis, self.over);
        let mut input = Input { known: q.size, parent: q.parent, room: [MAX_CONTENT; 2], ..Input::default() };
        (input.known[a], input.room[a]) = (UNKNOWN, room);
        if !known(input.known[o]) && known(q.parent[o]) {
            input.room[o] = positive(q.parent[o] - sum(&q.frame.margin)[o]);
        }
        c.node.compute(input).size[a]
    }

    /// least gives the smallest outer size of an item: what its content needs where an automatic track holds it, and else its least
    /// size, which knows of no baseline.
    fn least(&self, c: &Cell) -> f64 {
        let a = self.axis;
        match c.node.style.size[a].unit {
            Unit::MaxContent => return self.measure(c, MAX_CONTENT),
            Unit::Px | Unit::MinContent => return self.measure(c, MIN_CONTENT),
            _ => {}
        }
        let q = self.ask(c);
        let f = &q.frame;
        if c.node.style.min[a].unit > Unit::Auto || c.node.hides() || !self.automatic(c) {
            return at_least(f.edge[a], f.min[a]) + sum(&f.margin)[a];
        }
        let tracks = self.tracks_of(c);
        // Not known as soon as one track is not fixed.
        let most = |sum, k: &usize| sum + self.list[*k].high.of(self.base) * self.list[*k].count as f64;
        let fixed = tracks.iter().fold(self.gaps(&tracks), most);
        at_least(at_most(self.measure(c, MIN_CONTENT), fixed), f.edge[a] + q.around)
    }

    /// automatic says whether the tracks of an item give it an automatic least size.
    fn automatic(&self, c: &Cell) -> bool {
        let tracks = self.tracks_of(c);
        tracks.iter().any(|k| self.list[*k].low_auto()) && !(c.span[self.axis] > 1 && self.crosses(&tracks))
    }
}

/// The step between 1 and the next number, which browsers add before they round a track down.
const TINY: f64 = f64::EPSILON;
