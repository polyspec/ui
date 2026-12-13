use std::collections::HashMap;
use std::ops::Range;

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

/// Stop names the items that look for a place in the same way. Places only fill up, so the next one of them goes on where the last one
/// came to stand, and finds what it would find from the beginning.
#[derive(Clone, Copy, PartialEq, Eq, Hash)]
struct Stop {
    placed: [bool; 2],
    from: isize,
    span: [isize; 2],
}

/// Placer gives every item its tracks. main is the axis that fills first.
struct Placer {
    main: usize,
    over: usize,
    dense: bool,
    /// Where those stand that have a place, by their first track in the other axis.
    taken: Vec<[Range<isize>; 2]>,
    /// The largest span among them in that axis.
    longest: isize,
    stops: HashMap<Stop, [isize; 2]>,
    // The tracks of the main axis.
    first: isize,
    last: isize,
    /// The first track of the other one.
    low: isize,
}

fn area(c: &Cell) -> [Range<isize>; 2] {
    [X, Y].map(|a| c.from[a]..c.from[a] + c.span[a])
}

impl Placer {
    fn mark(&mut self, c: &mut Cell) {
        c.placed = [true; 2];
        self.taken.insert(self.behind(c.from[self.over]), area(c));
        self.longest = self.longest.max(c.span[self.over]);
    }

    /// behind gives the number of items that begin before a line or at it.
    fn behind(&self, line: isize) -> usize {
        self.taken.partition_point(|t| t[self.over].start <= line)
    }

    /// blocks gives the area that stands where an item wants to.
    fn blocks(&self, c: &Cell) -> Option<&[Range<isize>; 2]> {
        let own = area(c);
        let near = self.behind(own[self.over].start - self.longest)..self.behind(own[self.over].end - 1);
        self.taken[near].iter().find(|t| [X, Y].iter().all(|a| t[*a].start < own[*a].end && own[*a].start < t[*a].end))
    }

    /// seek moves an item along an axis until it stands free.
    fn seek(&mut self, c: &mut Cell, axis: usize, from: isize) {
        c.from[axis] = from;
        while let Some(t) = self.blocks(c) {
            c.from[axis] = t[axis].end;
        }
        self.mark(c);
    }

    /// resume gives the place where an item begins to look when no order holds it.
    fn resume(&self, c: &Cell) -> (Stop, [isize; 2]) {
        let from = [X, Y].into_iter().find(|a| c.placed[*a]).map_or(0, |a| c.from[a]);
        let key = Stop { placed: c.placed, from, span: c.span };
        let mut first = [self.first; 2];
        first[self.over] = self.low;
        (key, *self.stops.get(&key).unwrap_or(&first))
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
                self.mark(c);
            }
        }
        for c in cells {
            self.last = self.last.max(self.first + c.span[m]);
        }
    }

    fn locked(&mut self, cells: &mut [Cell]) {
        let (m, over, mut ends) = (self.main, self.over, HashMap::new());
        for c in cells.iter_mut().filter(|c| c.placed[over] && !c.placed[m]) {
            let line = c.from[self.over];
            let (key, from) = self.resume(c);
            let at = if self.dense { from[m] } else { *ends.get(&line).unwrap_or(&from[m]) };
            self.seek(c, m, at);
            let end = c.from[m] + c.span[m];
            ends.insert(line, end);
            self.stops.insert(key, c.from);
            self.last = self.last.max(end);
        }
    }

    fn others(&mut self, cells: &mut [Cell]) {
        let (mut at, mut line) = (self.first, self.low);
        for c in cells.iter_mut().filter(|c| c.placed != [true; 2]) {
            let (key, from) = self.resume(c);
            if self.dense {
                (at, line) = (from[self.main], from[self.over]);
            }
            if c.placed[self.main] {
                if !self.dense && c.from[self.main] < at {
                    line += 1;
                }
                self.seek(c, self.over, line);
            } else {
                self.flow(c, at, line);
            }
            (at, line) = (c.from[self.main], c.from[self.over]);
            self.stops.insert(key, c.from);
        }
    }

    /// flow places an item at the next free place, line after line.
    fn flow(&mut self, c: &mut Cell, mut at: isize, mut line: isize) {
        loop {
            if at + c.span[self.main] > self.last {
                (at, line) = (self.first, line + 1);
            }
            (c.from[self.main], c.from[self.over]) = (at, line);
            match self.blocks(c) {
                Some(t) => at = t[self.main].end,
                None => return self.mark(c),
            }
        }
    }
}

impl Gridder<'_> {
    /// auto_place places the items: those that name their lines, those that name a line of the second axis, and then all others.
    pub(super) fn auto_place(&mut self) {
        let (column, dense) = self.node.style.grid.as_ref().map_or((false, false), |g| (g.column, g.dense));
        let (main, over) = if column { (Y, X) } else { (X, Y) };
        let mut p =
            Placer { main, over, dense, taken: Vec::new(), longest: 0, stops: HashMap::new(), first: 0, last: self.explicit[main], low: 0 };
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
