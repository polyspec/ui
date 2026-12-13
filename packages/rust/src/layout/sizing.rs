use std::collections::BTreeMap;

use super::compute::{Frame, Input};
use super::grid::{Cell, Gridder};
use super::number::*;
use super::style::{Length, Unit, X, Y};
use super::tracks::Track;

/// Sizing finds the sizes of the tracks of one axis, by the steps that CSS gives for it.
pub(super) struct Sizing<'a> {
    grid: &'a Gridder<'a>,
    list: Vec<Track>,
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
    /// The largest one that the tracks can hold.
    limited: f64,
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

fn low_limited(t: &Track) -> bool {
    t.low_auto() && t.high.unit != Unit::MinContent || low_max(t)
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
        Sizing { grid, list: grid.tracks[axis].clone(), axis, over: 1 - axis, between: grid.gap[axis], space, base }
    }

    fn resolve(&self, l: Length) -> Length {
        if l.unit == Unit::Percent && !known(self.base) { Length::of_unit(Unit::Auto) } else { l }
    }

    pub fn run(mut self) -> Vec<Track> {
        for k in 0..self.list.len() {
            let mut t = self.list[k];
            (t.low, t.high) = (self.resolve(t.low), self.resolve(t.high));
            (t.base, t.limit, t.unbounded) = (0.0, MAX_CONTENT, false);
            if t.empty {
                t.limit = 0.0;
            } else {
                t.base = or_zero(t.low.of(self.base));
                let most = t.high.of(self.base);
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
        self.list
    }

    /// tracks_of gives the tracks of an item that have room, and gaps the room between some tracks.
    fn tracks_of(&self, c: &Cell) -> Vec<usize> {
        c.over(self.axis).filter(|k| !self.list[*k].empty).collect()
    }

    fn gaps(&self, tracks: &[usize]) -> f64 {
        self.between * tracks.len().saturating_sub(1) as f64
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

    /// group does the steps of CSS Grid 12.5, in their order.
    fn group(&mut self, items: &[&Cell], flex: bool) {
        if items.is_empty() {
            return;
        }
        let want = |cell| {
            let tracks = self.tracks_of(cell);
            let (least, low, high) = (self.least(cell), self.measure(cell, MIN_CONTENT), self.measure(cell, MAX_CONTENT));
            Want { least, low, high, limited: 0.0, tracks }
        };
        let mut wants: Vec<Want> = items.iter().copied().map(want).collect();
        self.grow(&wants, &Growth { size: |w| w.least, into: low_intrinsic, beyond: high_content, limits: false }, flex);
        self.grow(&wants, &Growth { size: |w| w.low, into: low_words, beyond: high_content, limits: false }, flex);
        if self.axis == X && self.space == MAX_CONTENT && items[0].span[X] == 1 {
            // This step stands only where the parent asks for the widest content, and for items of one track.
            wants.iter_mut().for_each(|w| w.limited = self.limited(w));
            self.grow(&wants, &Growth { size: |w| w.limited, into: low_limited, beyond: high_max, limits: false }, flex);
        }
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

    /// limited gives the size of the content of an item, and no more than its tracks can hold.
    fn limited(&self, w: &Want) -> f64 {
        let most = |k: &usize| or(self.list[*k].fit.of(self.base), self.list[*k].high.of(self.base));
        let room = w.tracks.iter().map(most).fold(self.gaps(&w.tracks), |room, most| room + most);
        if !known(room) {
            return w.high; // as soon as one has no limit
        }
        larger(smaller(w.high, room), w.least)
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
        let (mut extra, left) = equally(space, &rooms, &all);
        if left <= EPSILON {
            return extra;
        }
        let beyond: Vec<usize> = all.iter().copied().filter(|n| s.limits || (s.beyond)(&self.list[into[*n]])).collect();
        let room = |(k, extra): (&usize, &f64)| {
            let t = &self.list[*k];
            let (most, now) = (t.fit.of(self.base), if t.limit == MAX_CONTENT { t.base } else { t.limit });
            // fit-content() holds here too.
            if s.limits && known(most) { positive(most - now - extra) } else { MAX_CONTENT }
        };
        let rooms: Vec<f64> = into.iter().zip(&extra).map(room).collect();
        let (more, _) = equally(left, &rooms, if beyond.is_empty() { &all } else { &beyond });
        extra.iter_mut().zip(more).for_each(|(extra, more)| *extra += more);
        extra
    }

    /// room_of gives how far a track may grow.
    fn room_of(&self, t: &Track, limits: bool) -> f64 {
        let most = t.fit.of(self.base);
        if !limits {
            positive(t.limit - t.base)
        } else if t.limit != MAX_CONTENT && !t.unbounded {
            0.0
        } else if !known(most) {
            MAX_CONTENT
        } else if t.limit == MAX_CONTENT {
            positive(most - t.base)
        } else {
            positive(larger(most, t.base) - t.limit)
        }
    }

    /// by_factor gives each track its part of what the ones before it have left.
    fn by_factor(&self, mut space: f64, tracks: &[usize]) -> Vec<f64> {
        let mut sum: f64 = tracks.iter().map(|k| self.list[*k].high.value).sum();
        let mut extra = Vec::with_capacity(tracks.len());
        for (n, k) in tracks.iter().enumerate() {
            let factor = self.list[*k].high.value;
            let part = unit(if sum > 0.0 { space * factor / sum } else { space / (tracks.len() - n) as f64 });
            sum -= factor;
            space -= part;
            extra.push(part);
        }
        extra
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
        for (k, extra) in tracks.iter().zip(equally(space, &rooms, &all).0) {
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
        for (n, k) in tracks.iter().enumerate() {
            let part = unit(free / (tracks.len() - n) as f64);
            self.list[*k].base += part;
            free -= part;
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
            let share = fr * t.high.value as f32 + left;
            let size = (f64::from(share) + TINY).floor();
            if size >= t.base * 64.0 {
                (t.base, left) = (size / 64.0, (share - size as f32).max(0.0));
            }
        }
    }

    /// free_fraction gives the size of 1fr when the content decides: the largest that a track or an item needs.
    fn free_fraction(&self, all: &[usize]) -> f32 {
        let tracks = all.iter().map(|k| &self.list[*k]).filter(|t| t.flexible());
        let mut fr = tracks.map(|t| (t.base * 64.0) as f32 / (t.high.value as f32).max(1.0)).fold(0.0, f32::max);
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
                    sum += t.high.value as f32;
                } else {
                    left -= t.base;
                }
            }
            let fr = (positive(left) * 64.0) as f32 / sum.max(1.0);
            let mut more = false;
            for (k, fixed) in tracks.iter().zip(&mut fixed) {
                let t = &self.list[*k];
                if !*fixed && t.flexible() && f64::from(fr * t.high.value as f32) < t.base * 64.0 - EPSILON {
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

    /// least gives the smallest outer size of an item: its size or its least size, else the one of its content where an automatic
    /// track holds it.
    fn least(&self, c: &Cell) -> f64 {
        let (q, a) = (self.ask(c), self.axis);
        let f = &q.frame;
        if known(f.size[a]) {
            return f.limit(a, f.size[a]) + q.around;
        }
        if known(f.min[a]) || c.node.hides() || !self.automatic(c) {
            return larger(or_zero(f.min[a]), f.edge[a]) + q.around;
        }
        let mut size = at_most(self.inside(c, &q, MIN_CONTENT), f.max[a]) + q.around;
        let word = c.node.style.size[a].unit;
        if word <= Unit::Auto || word == Unit::Percent {
            let gaps = self.between * (c.span[a] - 1) as f64;
            // Not known as soon as one track is not fixed.
            let fixed = self.list[c.over(a)].iter().fold(gaps, |sum, t| sum + t.high.of(self.base));
            size = at_most(size, fixed);
        }
        larger(size, f.edge[a] + q.around)
    }

    /// automatic says whether the tracks of an item give it an automatic least size.
    fn automatic(&self, c: &Cell) -> bool {
        let tracks = &self.list[c.over(self.axis)];
        tracks.iter().any(Track::low_auto) && !(tracks.len() > 1 && tracks.iter().any(Track::flexible))
    }
}

/// The step between 1 and the next number, which browsers add before they round a track down.
const TINY: f64 = f64::EPSILON;

/// equally shares a space among some of the rooms. The smallest come first, and each takes its part of what the ones before it have
/// left, so that the rounded parts add up to the whole.
fn equally(mut space: f64, rooms: &[f64], among: &[usize]) -> (Vec<f64>, f64) {
    let (mut extra, mut order) = (vec![0.0; rooms.len()], among.to_vec());
    order.sort_by(|a, b| rooms[*a].total_cmp(&rooms[*b]));
    for (k, n) in order.iter().enumerate() {
        extra[*n] = smaller(unit(space / (order.len() - k) as f64), rooms[*n]);
        space -= extra[*n];
    }
    (extra, space)
}
