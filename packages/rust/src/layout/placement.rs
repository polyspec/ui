use std::collections::HashMap;

use super::compute::Node;
use super::grid::{Cell, Gridder};
use super::number::{Pair, positive};
use super::style::{X, Y};
use super::tracks::{MAX_TRACKS, count};

/// Spot is grid-column-start and its like: a line, a span, or neither.
#[derive(Clone, Copy, Default)]
pub struct Spot {
    pub line: isize,
    pub span: isize,
}

impl Spot {
    fn at(line: isize) -> Spot {
        Spot { line, span: 0 }
    }
}

pub fn parse_spot(s: &str) -> Result<Spot, String> {
    let s = s.trim();
    if s.is_empty() || s == "auto" {
        return Ok(Spot::default());
    }
    let (digits, spans) = s.strip_prefix("span ").map_or((s, false), |rest| (rest.trim(), true));
    let good = |n: &isize| *n > 0 || *n < 0 && !spans;
    let n = count(digits).filter(good).ok_or_else(|| format!("layout: '{s}' is no line of a grid"))?;
    Ok(if spans { Spot { line: 0, span: n } } else { Spot::at(n) })
}

/// lines gives the first track and the span of an item in an axis of n explicit tracks, and whether the place is free.
fn lines(a: Spot, b: Spot, n: isize) -> (isize, isize, bool) {
    let ((from, span, open), most) = (spots(a, b, n), MAX_TRACKS as isize);
    let from = from.clamp(-most, most - 1);
    (from, span.clamp(1, most - from), open)
}

fn spots(a: Spot, b: Spot, n: isize) -> (isize, isize, bool) {
    let at = |l: isize| if l > 0 { l - 1 } else { n + 1 + l };
    match (a.line != 0, b.line != 0) {
        (true, true) => {
            let (x, y) = (at(a.line).min(at(b.line)), at(a.line).max(at(b.line)));
            (x, (y - x).max(1), false)
        }
        (true, false) => (at(a.line), b.span.max(1), false),
        (false, true) => {
            let span = a.span.max(1);
            (at(b.line) - span, span, false)
        }
        _ if a.span > 0 => (0, a.span, true),
        _ => (0, b.span.max(1), true),
    }
}

/// Placer is GridPlacement: it gives every item its tracks. main is the axis that fills first, over the one of the lines.
struct Placer {
    main: usize,
    over: usize,
    dense: bool,
    /// Those that stand, by the place where they begin.
    taken: Vec<Standing>,
    // The tracks of the main axis.
    first: isize,
    last: isize,
    /// The first line.
    low: isize,
}

/// Point is a place in the order of the lines, and in a line of the tracks.
#[derive(Clone, Copy, PartialEq, Eq, PartialOrd, Ord)]
struct Point {
    line: isize,
    spot: isize,
}

/// Standing is the place of an item: where it begins, and the first place from which it is not in the way any more, which is its end on
/// its last line.
#[derive(Clone, Copy)]
struct Standing {
    start: Point,
    end: Point,
}

impl Placer {
    fn standing(&self, c: &Cell) -> Standing {
        let start = Point { line: c.from[self.over], spot: c.from[self.main] };
        Standing { start, end: Point { line: start.line + c.span[self.over] - 1, spot: start.spot + c.span[self.main] } }
    }

    fn named(&mut self, cells: &mut [Cell], explicit: [isize; 2]) {
        let m = self.main;
        for c in &mut *cells {
            if let Some(own) = &c.node.style.grid {
                for a in [X, Y] {
                    let (from, span, open) = lines(own.start[a], own.end[a], explicit[a]);
                    (c.from[a], c.span[a], c.placed[a]) = (from, span, !open);
                }
            }
            if c.placed[m] {
                self.first = self.first.min(c.from[m]);
                self.last = self.last.max(c.from[m] + c.span[m]);
            }
            if c.placed[self.over] {
                self.low = self.low.min(c.from[self.over]);
            }
            if c.placed == [true; 2] {
                self.taken.push(self.standing(c));
            }
        }
        for c in cells {
            self.last = self.last.max(self.first + c.span[m]);
        }
        self.taken.sort_by_key(|t| t.start);
    }

    fn locked(&mut self, cells: &mut [Cell]) {
        let (m, over, mut ends) = (self.main, self.over, HashMap::new());
        for c in cells.iter_mut().filter(|c| c.placed[over] && !c.placed[m]) {
            let line = c.from[over];
            let mut u = Cursor::begin(self);
            u.at.line = line;
            if let Some(end) = ends.get(&line).filter(|_| !self.dense) {
                u.at.spot = *end;
            }
            u.fit(self, c);
            let end = c.from[m] + c.span[m];
            ends.insert(line, end);
            self.last = self.last.max(end);
        }
    }

    fn others(&mut self, cells: &mut [Cell]) {
        let (mut u, mut last) = (Cursor::begin(self), None);
        for c in cells.iter_mut().filter(|c| c.placed != [true; 2]) {
            // From the beginning, an item like the one before it would come to where that one stands, and go on from there.
            if self.dense && last != Some(c.span) {
                u = Cursor::begin(self);
            }
            last = Some(c.span).filter(|_| !c.placed[self.main]);
            if c.placed[self.main] {
                u.to(c.from[self.main]);
            }
            u.fit(self, c);
        }
    }
}

/// Cursor is AutoPlacementCursor. It moves forward only. When a line is full it leaps to the line where the first of the items beside it
/// ends, and may so pass a free place, as browsers do.
struct Cursor {
    at: Point,
    first: isize,
    /// The first of the taken that begins after the cursor.
    next: usize,
    /// Those that reach into the line of the cursor; the one that ends first is the last.
    beside: Vec<Standing>,
    leaps: bool,
}

impl Cursor {
    fn begin(p: &Placer) -> Cursor {
        Cursor { at: Point { line: p.low, spot: p.first }, first: p.first, next: 0, beside: Vec::new(), leaps: true }
    }

    /// fit moves the cursor to a place where an item fits, and places it there.
    fn fit(&mut self, p: &mut Placer, c: &mut Cell) {
        let (span, held) = (c.span[p.main], c.placed[p.main]);
        // An item with a line of its own may stand behind the last track.
        let most = if c.placed[p.over] { p.last } else { p.last - span };
        if self.at.spot > most {
            self.leap(!held);
        }
        loop {
            self.update(p);
            let own = self.at.spot;
            let full = |spot: isize| spot > most || held && spot != own;
            // Moves the spot behind an item that is in the way.
            let pass = |spot: isize, t: &Standing| if spot < t.end.spot && t.start.spot < spot + span { t.end.spot } else { spot };
            let mut spot = own;
            for t in &self.beside {
                spot = pass(spot, t);
                if full(spot) {
                    break;
                }
            }
            if spot == own {
                let (line, end) = (self.at.line, self.at.line + c.span[p.over]);
                for t in p.taken[self.next..].iter().take_while(|t| t.start.line < end).filter(|t| line <= t.end.line) {
                    spot = pass(spot, t);
                    if full(spot) {
                        break;
                    }
                }
            }
            if spot == own {
                break;
            }
            if full(spot) { self.leap(!held) } else { self.to(spot) }
        }
        (c.from[p.main], c.from[p.over], c.placed) = (self.at.spot, self.at.line, [true; 2]);
        let standing = p.standing(c);
        p.taken.insert(self.next, standing);
        self.to(standing.end.spot);
        self.update(p);
    }

    /// update forgets the items beside the cursor that have ended, and adds those that have begun.
    fn update(&mut self, p: &Placer) {
        while let Some(t) = self.beside.last().filter(|t| self.at >= t.end) {
            self.leaps &= self.at.line != t.end.line;
            self.beside.pop();
        }
        while let Some(t) = p.taken.get(self.next).filter(|t| t.start <= self.at) {
            self.leaps &= self.at.line > t.end.line;
            if self.at < t.end {
                let at = self.beside.partition_point(|b| b.end >= t.end);
                self.beside.insert(at, *t);
            }
            self.next += 1;
        }
    }

    /// to moves to a spot, and to the next line when the spot lies behind.
    fn to(&mut self, spot: isize) {
        if spot < self.at.spot {
            self.at.line += 1;
        }
        self.at.spot = spot;
    }

    /// leap moves to the next line that may have room.
    fn leap(&mut self, back: bool) {
        self.at.line += 1;
        if let Some(t) = self.beside.last().filter(|_| self.leaps) {
            self.at.line = t.end.line + 1;
        }
        if back {
            self.at.spot = self.first;
        }
        self.leaps = true;
    }
}

impl Gridder<'_> {
    /// auto_place places the items: those that name their lines, those that name a line of the second axis, and then all others.
    pub(super) fn auto_place(&mut self) {
        let (column, dense) = self.node.style.grid.as_ref().map_or((false, false), |g| (g.column, g.dense));
        let (main, over) = if column { (Y, X) } else { (X, Y) };
        let mut p = Placer { main, over, dense, taken: Vec::new(), first: 0, last: self.explicit[main], low: 0 };
        p.named(&mut self.cells, self.explicit);
        p.locked(&mut self.cells);
        p.others(&mut self.cells);
    }

    /// out_of_flow lays out the children that take no room, each in the area that its lines name.
    pub(super) fn out_of_flow(&self, size: Pair) {
        for n in self.node.children.iter().filter(|n| !n.flows()) {
            let mut h = self.node.holder(&self.frame, size, self.flip);
            let align = self.aligns(n);
            for a in [X, Y] {
                let (from, to) = self.reach(n, a, h.area[a]);
                h.limits[a] = h.limits[a].map(|limit| limit - from);
                h.origin[a] += from;
                h.area[a] = positive(to - from);
                h.standing[a] = (align[a].point(0.0, h.area[a]), align[a]);
            }
            n.absolute(&h);
        }
    }

    /// reach gives the area of a box out of the flow: from one line to another, and without a line to the edge of the padding.
    fn reach(&self, n: &Node, a: usize, whole: f64) -> (f64, f64) {
        let Some(own) = &n.style.grid else { return (0.0, whole) };
        let (mut s, mut e, explicit) = (own.start[a], own.end[a], self.explicit[a]);
        if s.line != 0 && e.span > 0 {
            e = Spot::at(after(s.line, e.span, explicit));
        } else if e.line != 0 && s.span > 0 {
            s = Spot::at(after(e.line, -s.span, explicit));
        } else if s.line != 0 && e.line != 0 {
            let (first, second) = (after(s.line, 0, explicit), after(e.line, 0, explicit));
            if first > second {
                (s, e) = (e, s);
            } else if first == second {
                e = Spot::at(first + 1); // an area is never empty: it is one track then
            }
        }
        (self.edge(s, a, 0.0, true), self.edge(e, a, whole, false))
    }

    /// edge gives the place of a line, before or after its gap, or normal for a line that the grid does not have.
    fn edge(&self, spot: Spot, a: usize, normal: f64, opens: bool) -> f64 {
        if spot.line == 0 {
            return normal;
        }
        let (count, start) = (self.lines[a].count, self.frame.padding[a][0]);
        let line = if spot.line < 0 { self.explicit[a] + 1 + spot.line } else { spot.line - 1 };
        let Ok(i) = usize::try_from(line + self.origin[a]) else { return normal };
        if i > count {
            return normal;
        }
        if count == 0 {
            // The only line stands where the tracks would begin.
            return start + self.spread(a).fitting(self.area[a], false).spread(self.area[a], 0).0;
        }
        start + if i == count || !opens && i > 0 { self.behind(a, i) } else { self.before(a, i) }
    }
}

/// after gives the number of the line that stands some tracks after another one, counted from the first line.
fn after(line: isize, tracks: isize, explicit: isize) -> isize {
    let line = if line < 0 { explicit + 2 + line } else { line } + tracks;
    if line > 0 { line } else { line - explicit - 2 } // before the first line, only a count from the end can name it
}
