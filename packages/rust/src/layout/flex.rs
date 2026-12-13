//! A container lays its items out from the start of each axis. When the axis runs the other way (right to left, row-reverse,
//! wrap-reverse), the edges of all boxes are swapped before and the places are mirrored at the end. So no step in between knows of it.

use std::cell::Cell;
use std::ops::Range;

use super::align::{Alignment, Direction, Place};
use super::compute::{Frame, Input, Node, Output, cuts, fit, own};
use super::number::*;
use super::space::{Role, Space, Span, Way, is_content};
use super::style::{Length, Unit, X, Y, autos};

struct Item<'a> {
    node: &'a Node,
    frame: Frame,
    align: Alignment,
    /// The margins that take free room.
    auto: Sides<bool>,
    /// The content gives the height, so percentages of it have no base.
    open: bool,
    /// The flex base size, and the least main size.
    base: f64,
    least: f64,
    /// What gave the item its height in a row.
    measured: Input,
    /// The width that it wants, while the width of columns that break is asked.
    wide: f64,
    hypothetical: f64,
    /// The style alone gives the flex base size.
    firm: bool,
    target: f64,
    frozen: bool,
    violation: f64,
    /// Of the free room that it and the items before it share.
    part: f64,
    /// The used cross size.
    cross: f64,
    /// From the start of the cross axis to what the baseline alignment brings together.
    line: f64,
    at: Pair,
}

impl Item<'_> {
    fn margin(&self, axis: usize) -> f64 {
        sum(&self.frame.margin)[axis]
    }

    /// wanted gives the part of an item in the width of its row: what its content wants, but an item of a firm base that cannot grow or
    /// shrink to that stays as it is.
    fn wanted(&self, width: f64) -> f64 {
        let s = &self.node.style;
        let stays = width > self.base && s.grow == 0.0 || width < self.base && s.shrink == 0.0;
        if self.firm && stays { self.hypothetical } else { width }
    }
}

/// Line holds some of the items, which stand one after another.
struct Line {
    items: Range<usize>,
    cross: f64,
    baseline: f64,
    at: f64,
}

impl Line {
    fn new(items: Range<usize>) -> Line {
        Line { items, cross: 0.0, baseline: 0.0, at: 0.0 }
    }
}

struct Flexer<'a> {
    node: &'a Node,
    input: Input,
    frame: Frame,
    main: usize,
    over: usize,
    /// Runs from the right or the bottom.
    flip: [bool; 2],
    /// Runs against the writing.
    reversed: [bool; 2],
    /// The content box, as far as it is known.
    inner: Pair,
    /// The base of the percentages of the items.
    percent: Pair,
    gap: Pair,
    items: Vec<Item<'a>>,
    lines: Vec<Line>,
    wrap: bool,
    /// Of the items of a line.
    justify: Alignment,
    /// Of the lines.
    spread: Alignment,
}

impl Node {
    pub(super) fn flex(&self, mut input: Input) -> Output {
        let (mut c, mut size) = self.flexer(input);
        if known(size[X]) && known(size[Y]) && !input.last && !input.baseline && !input.natural {
            return Output::new(size, UNKNOWN);
        }
        let room = c.room(size);
        if !known(size[X]) && c.main == Y {
            let widths = c.column_widths(room);
            input.known[X] = c.fitted(widths);
            return self.compute(input);
        }
        c.collect(&[]);
        c.break_lines(room);
        if !known(size[X]) && c.main == X {
            // With its width known, the box is laid out anew: percentages have a base now.
            input.known[X] = c.fitted(c.row_widths());
            return self.compute(input);
        }
        if input.natural && c.main == Y {
            return Output::new([size[X], c.longest() + c.frame.inset[Y]], UNKNOWN);
        }
        if !known(size[Y]) && c.main == Y {
            size = c.column_height(size, room);
        }
        for l in 0..c.lines.len() {
            c.flexible(l);
        }
        c.room(size);
        c.cross_sizes();
        if input.natural {
            return Output::new([size[X], c.lines_size() + c.frame.inset[Y]], UNKNOWN);
        }
        size[c.over] = c.close_lines(size[c.over]);
        c.used_cross();
        if input.last || input.baseline {
            c.set_places();
        }
        if input.last {
            c.percent = self.base(&c.frame, &input, size);
            c.finish(size);
        }
        Output::new(size, c.first_baseline(size))
    }

    /// flexer reads the style of the container.
    fn flexer(&self, input: Input) -> (Flexer<'_>, Pair) {
        let s = &self.style;
        let (mut frame, size) = self.outer(&input);
        let main = if s.column() { Y } else { X };
        let over = 1 - main;
        let mut reversed = [false; 2];
        reversed[main] = matches!(&*s.direction, "row-reverse" | "column-reverse");
        reversed[over] = s.wrap == "wrap-reverse";
        let flip = [reversed[X] != s.rtl, reversed[Y]];
        frame.mirror(flip);
        let percent = self.base(&frame, &input, size);
        let along = |axis, own| Direction { vertical: axis == Y, rtl: s.rtl, own, reversed: reversed[axis] };
        let c = Flexer {
            node: self,
            input,
            frame,
            main,
            over,
            flip,
            reversed,
            inner: [UNKNOWN; 2],
            percent,
            gap: [X, Y].map(|a| or_zero(s.gap[a].of(or_zero(percent[a])))),
            items: Vec::new(),
            lines: Vec::new(),
            wrap: s.wraps(),
            justify: along(main, s.rtl).resolve(&s.justify_content).or(Place::Start),
            spread: along(over, s.rtl).resolve(&s.align_content).or(Place::Stretch),
        };
        (c, size)
    }
}

impl<'a> Flexer<'a> {
    /// align gives the alignment of a child across the line.
    fn align(&self, n: &Node) -> Alignment {
        let s = &self.node.style;
        let along = Direction { vertical: self.over == Y, rtl: s.rtl, own: n.style.rtl, reversed: self.reversed[self.over] };
        along.resolve(own(&n.style.align_self, &s.align_items))
    }

    /// room sets the content box and gives the room of the items, which is no number where the content decides.
    fn room(&mut self, size: Pair) -> Pair {
        let (f, room) = (&self.frame, self.input.room);
        self.inner = [X, Y].map(|a| at_least(size[a] - f.inset[a], 0.0));
        [X, Y].map(|a| {
            if known(self.inner[a]) {
                self.inner[a]
            } else if definite(room[a]) {
                positive(at_most(room[a], f.max[a]) - f.inset[a])
            } else {
                room[a]
            }
        })
    }

    /// collect reads the items, with the widths that they want when these are asked.
    fn collect(&mut self, wide: &[f64]) {
        let nodes = self.node.items().into_iter().filter(|n| n.flows()).enumerate();
        let item = |(k, n)| self.new_item(n, wide.get(k).copied().unwrap_or(UNKNOWN));
        let mut items: Vec<Item> = nodes.map(item).collect();
        items.sort_by_key(|i| i.node.style.order);
        self.items = items;
    }

    fn new_item(&self, node: &'a Node, wide: f64) -> Item<'a> {
        let mut frame = node.plain(self.percent);
        frame.mirror(self.flip);
        frame.margin = mirror(frame.margin, self.flip);
        let mut i = Item {
            node,
            frame,
            align: self.align(node).or(Place::Stretch),
            auto: mirror(autos(&node.style.margin), self.flip),
            open: false,
            base: 0.0,
            least: 0.0,
            measured: Input::default(),
            wide,
            hypothetical: 0.0,
            firm: false,
            target: 0.0,
            frozen: false,
            violation: 0.0,
            part: 0.0,
            cross: 0.0,
            line: 0.0,
            at: [0.0; 2],
        };
        self.main_sizes(&mut i);
        i
    }

    fn stretches(&self, i: &Item) -> bool {
        let o = self.over;
        i.align.place == Place::Stretch && i.node.style.size[o].unit <= Unit::Auto && i.auto[o] == [false; 2]
    }

    /// offer is BuildSpaceForLayout. The main size is unknown before the line has shared its room, and the cross size of the line
    /// before the items have theirs.
    fn offer(&self, i: &Item, open: bool, main: f64, cross: f64) -> Space {
        let (m, o) = (self.main, self.over);
        let mut s = Space::new(self.percent, self.percent);
        s.open = open;
        if known(i.wide) && m == Y {
            s.fix(X, i.wide);
        }
        if known(cross) {
            s.room[o] = cross;
        }
        if known(main) {
            s.fix(m, main);
        } else if open {
            (s.room[Y], s.percent[Y]) = (UNKNOWN, UNKNOWN);
        }
        if (known(cross) || !self.wrap && (o == X || known(self.percent[Y]))) && self.stretches(i) {
            s.auto[o] = Way::Stretched;
        }
        s
    }

    /// main_sizes is ConstructAndAppendFlexItems: it finds the flex base size and the limits of the main size.
    fn main_sizes(&self, i: &mut Item) {
        let (m, n, f, style) = (self.main, i.node, i.frame, &i.node.style);
        let (f, ratio) = (&f, style.ratio > 0.0);
        let (basis, child) = (Space::new(self.percent, self.percent), self.offer(i, m == Y, UNKNOWN, UNKNOWN));
        let across = |alone| n.wants(f, &child, alone);
        let down = |alone: bool| {
            let input = n.enter(f, &child, Input::default());
            if ratio && !alone {
                return n.ratio(f, X, input.known[X]);
            }
            let height = n.inside(&input);
            if !ratio {
                return height;
            }
            let (least, most) = n.carried(f, X, n.width_limits(f, &basis, false, false, &across));
            clamp(height, least, most)
        };
        // main resolves a length, and says whether the content gave the size.
        let main = |l: Length| {
            if m == X {
                let loose = Cell::new(false);
                let ask = |alone| {
                    loose.set(true);
                    across(alone)
                };
                let size = n.across(f, &basis, l, Role::Size, &ask);
                return if known(size) { (size, loose.get()) } else { (across(false).most, true) };
            }
            let size = match l.unit {
                Unit::Stretch if known(basis.room[Y]) => basis.taken(f),
                Unit::Px | Unit::Percent => n.boxed(f, l, Y, basis.percent[Y], Role::Size),
                _ => UNKNOWN,
            };
            if known(size) { (size, false) } else { (down(false), true) }
        };
        let mut word = style.basis;
        if word.unit <= Unit::Auto {
            word = style.size[m];
        }
        if word.unit <= Unit::Auto || word.unit == Unit::Content {
            word = Length::of_unit(Unit::MaxContent);
        }
        let (base, loose) = main(word);
        let (mut least, most) = if m == X {
            n.width_limits(f, &basis, false, false, &across)
        } else {
            let asks = is_content(style.min[Y].unit) || is_content(style.max[Y].unit);
            n.height_limits(f, &basis, false, if asks { down(false) } else { UNKNOWN })
        };
        if style.min[m].unit <= Unit::Auto && !cuts(&style.overflow[m]) {
            let mut size = UNKNOWN;
            if style.size[m].unit > Unit::Auto {
                let (given, loose) = main(style.size[m]);
                if !(loose && style.size[m].unit == Unit::Percent && m == X) {
                    size = given;
                }
            }
            let ask = |alone| if m == X { across(alone).least } else { down(alone) };
            let mut content = ask(false);
            if ratio {
                content = larger(content, ask(true));
            }
            least = at_most(at_most(content, size), most);
        }
        (i.base, i.firm, i.open) = (base, !loose, m == Y && !known(self.percent[Y]) && loose && !ratio);
        (i.frame.min[m], i.frame.max[m], i.least) = (least, most, least);
        i.hypothetical = clamp(base, least, most);
    }

    /// break_lines fills the lines by the hypothetical sizes. The room never breaks a column, only its own height does.
    fn break_lines(&mut self, room: Pair) {
        let (m, count) = (self.main, self.items.len());
        let mut limit = room[m];
        if m == Y {
            limit = or(positive(self.input.extent - self.frame.inset[Y]), MAX_CONTENT);
        }
        self.lines.clear();
        if !self.wrap || limit == MAX_CONTENT || count == 0 {
            return self.lines.push(Line::new(0..count));
        }
        let mut used = 0.0;
        for (k, i) in self.items.iter().enumerate() {
            let size = i.hypothetical + i.margin(m);
            match self.lines.last_mut() {
                Some(l) if limit != MIN_CONTENT && used + self.gap[m] + size <= limit + EPSILON => {
                    l.items.end = k + 1;
                    used += self.gap[m] + size;
                }
                _ => {
                    self.lines.push(Line::new(k..k + 1));
                    used = size;
                }
            }
        }
    }

    /// fitted gives the width of the box from the least and the most that its content wants.
    fn fitted(&self, (least, most): (f64, f64)) -> f64 {
        let (f, width) = (&self.frame, |room| positive(if room == MIN_CONTENT { least } else { most }));
        f.limit(X, fit(self.input.room[X] - f.inset[X], width) + f.inset[X])
    }

    /// column_widths gives the width that a column wants, at the least and at the most: the one of its widest item. Where columns
    /// break, every item is as wide as it wants for the most, and the columns stand side by side.
    fn column_widths(&mut self, mut room: Pair) -> (f64, f64) {
        room[X] = MAX_CONTENT;
        let s = Space::new([UNKNOWN, self.percent[Y]], [UNKNOWN, self.percent[Y]]);
        let (mut least, mut most, mut wide): (f64, f64, _) = (0.0, 0.0, Vec::new());
        for n in self.node.items().into_iter().filter(|n| n.flows()) {
            let f = n.plain(self.percent);
            let (part, margin) = (n.contribution(&f, &s), sum(&f.margin)[X]);
            (least, most) = (larger(least, part.least + margin), larger(most, part.most + margin));
            wide.push(part.most);
        }
        if self.wrap {
            self.collect(&wide);
            self.break_lines(room);
            for n in 0..self.items.len() {
                let cross = self.items[n].wide;
                (self.items[n].cross, self.items[n].line) = (cross, self.stand(cross, 0.0));
            }
            most = self.gaps(X, self.lines.len());
            for k in 0..self.lines.len() {
                self.line_size(k);
                most += self.lines[k].cross;
            }
        }
        (least, larger(most, least))
    }

    /// row_widths gives the width that the items of a row want, at the least and at the most.
    fn row_widths(&self) -> (f64, f64) {
        let gaps = self.gaps(X, self.items.len());
        let (mut least, mut most, mut widest) = (0.0, 0.0, 0.0);
        for i in &self.items {
            let mut s = Space::new([UNKNOWN, self.percent[Y]], [UNKNOWN, self.percent[Y]]);
            if !self.wrap && self.stretches(i) {
                s.auto[Y] = Way::Stretched;
            }
            let (Span { least: low, most: high }, margin) = (i.node.contribution(&i.frame, &s), i.margin(X));
            least += i.wanted(low) + margin;
            most += i.wanted(high) + margin;
            widest = larger(widest, low + margin);
        }
        (least, most) = (least + gaps, most + gaps);
        if self.wrap {
            least = widest; // where lines break, the base of an item does not count
        }
        (least, larger(most, least))
    }

    /// column_height gives a column the height of its longest line, and breaks the lines anew when a limit has cut it.
    fn column_height(&mut self, mut size: Pair, room: Pair) -> Pair {
        size[Y] = self.frame.limit(Y, self.longest() + self.frame.inset[Y]);
        let cut = self.room(size);
        if self.wrap && cut[Y] != room[Y] {
            self.break_lines(cut);
        }
        size
    }

    /// longest gives the main size of the longest line, before its items grow or shrink.
    fn longest(&self) -> f64 {
        self.lines.iter().map(|l| self.length(&l.items, |i| i.hypothetical)).fold(0.0, larger)
    }

    /// lines_size gives the cross size of all lines with their gaps.
    fn lines_size(&self) -> f64 {
        self.lines.iter().fold(self.gaps(self.over, self.lines.len()), |total, l| total + l.cross)
    }

    fn gaps(&self, axis: usize, count: usize) -> f64 {
        self.gap[axis] * count.saturating_sub(1) as f64
    }

    /// length gives the main size of some items with their margins and gaps.
    fn length(&self, items: &Range<usize>, size: impl Fn(&Item) -> f64) -> f64 {
        let sizes = self.items[items.clone()].iter().map(|i| size(i) + i.margin(self.main));
        sizes.fold(self.gaps(self.main, items.len()), |sum, size| sum + size)
    }

    /// flexible gives every item of a line its main size: the free room is shared, the items that hit a limit are frozen, and what
    /// is left is shared again.
    fn flexible(&mut self, line: usize) {
        let (m, items) = (self.main, self.lines[line].items.clone());
        let grow = self.length(&items, |i| i.hypothetical) < self.inner[m];
        for i in &mut self.items[items.clone()] {
            let s = &i.node.style;
            i.target = i.hypothetical;
            i.frozen = if grow { s.grow == 0.0 || i.base > i.hypothetical } else { s.shrink == 0.0 || i.base < i.hypothetical };
        }
        let (initial, _) = self.parts(&items, grow);
        loop {
            let (mut left, factors) = self.parts(&items, grow);
            let part = unit(initial * factors);
            if factors > 0.0 && factors < 1.0 && part.abs() < left.abs() {
                left = part;
            }
            if grow && left <= 0.0 || !grow && left >= 0.0 {
                return;
            }
            let mut added = 0.0;
            for i in self.items[items.clone()].iter_mut().rev().filter(|i| !i.frozen) {
                let part = if i.part == 1.0 { left } else { nearest(left * i.part) };
                left -= part;
                i.target = at_least(clamp(i.base + part, i.least, i.frame.max[m]), i.frame.edge[m]);
                i.violation = i.target - (i.base + part);
                added += i.violation;
            }
            let mut more = false;
            for i in self.items[items.clone()].iter_mut().filter(|i| !i.frozen) {
                if added > 0.0 && i.violation > 0.0 || added < 0.0 && i.violation < 0.0 {
                    (i.frozen, more) = (true, true);
                }
            }
            if !more {
                return; // also for a size that is no number, which would go on for ever
            }
        }
    }

    /// parts gives the free room of a line and the sum of the factors, and each item its part of what the items after it leave.
    fn parts(&mut self, items: &Range<usize>, grow: bool) -> (f64, f64) {
        let m = self.main;
        let (mut left, mut factors, mut weights) = (self.inner[m] - self.gaps(m, items.len()), 0.0, 0.0);
        for i in &mut self.items[items.clone()] {
            left -= i.margin(m);
            if i.frozen {
                left -= i.target;
                continue;
            }
            left -= i.base;
            i.target = i.hypothetical;
            let s = &i.node.style;
            let (factor, weight) = if grow { (s.grow, s.grow) } else { (s.shrink, s.shrink * (i.base - i.frame.edge[m])) };
            factors += factor;
            weights += weight;
            i.part = if weights > 0.0 { weight / weights } else { 0.0 }; // an item without a size has no part
        }
        (left, factors)
    }

    /// cross_sizes lays the items out with their main size, and gives each line the size of its largest item.
    fn cross_sizes(&mut self) {
        let o = self.over;
        for k in 0..self.lines.len() {
            for n in self.lines[k].items.clone() {
                let (size, line, measured) = self.cross_size(&self.items[n]);
                (self.items[n].cross, self.items[n].line, self.items[n].measured) = (size, line, measured);
            }
            self.line_size(k);
        }
        if !self.wrap && !self.input.natural {
            let f = &self.frame;
            let cross = clamp(self.lines[0].cross, f.min[o] - f.inset[o], f.max[o] - f.inset[o]);
            self.lines[0].cross = or(self.inner[o], positive(cross));
        }
    }

    /// line_size gives a line the size of its largest item, or of the items that stand on its baseline.
    fn line_size(&mut self, line: usize) {
        let o = self.over;
        let (mut above, mut below, mut cross) = (f64::NEG_INFINITY, f64::NEG_INFINITY, self.lines[line].cross);
        for i in &self.items[self.lines[line].items.clone()] {
            let mut whole = i.cross + i.margin(o);
            if self.aligned(i) {
                above = larger(above, i.line + i.frame.margin[o][0]);
                below = larger(below, i.cross - i.line + i.frame.margin[o][1]);
                whole = above + below;
            }
            cross = larger(cross, whole);
        }
        (self.lines[line].cross, self.lines[line].baseline) = (cross, above);
    }

    /// cross_size gives the cross size of an item, the line on which it stands, and what gave it its height.
    fn cross_size(&self, i: &Item) -> (f64, f64, Input) {
        let s = self.offer(i, i.open, i.target, UNKNOWN);
        if self.over == X {
            let cross = i.node.width(&i.frame, &s);
            return (cross, self.stand(cross, 0.0), i.measured);
        }
        let baseline = self.input.baseline || self.input.last || self.aligned(i);
        let (input, out) = i.node.lay(&i.frame, &s, Input { baseline, ..Input::default() });
        let cross = input.known[Y];
        (cross, self.stand(cross, or(out.baseline, cross)), input)
    }

    /// stand gives the line on which an item stands: its baseline, or in a column its left edge.
    fn stand(&self, cross: f64, baseline: f64) -> f64 {
        let line = if self.over == X { 0.0 } else { baseline };
        if self.flip[self.over] { cross - line } else { line }
    }

    /// aligned says whether an item stands on the baseline of its line.
    fn aligned(&self, i: &Item) -> bool {
        i.align.place == Place::Baseline && i.auto[self.over] == [false; 2]
    }

    /// close_lines gives the cross size of the container, and to the lines the room that is left in it.
    fn close_lines(&mut self, mut size: f64) -> f64 {
        let (o, count) = (self.over, self.lines.len());
        let gaps = self.gaps(o, count);
        let mut total = self.lines_size();
        if !known(size) {
            size = self.frame.limit(o, total + self.frame.inset[o]);
            self.inner[o] = positive(size - self.frame.inset[o]);
            let gap = self.node.style.gap[o];
            if gap.unit == Unit::Percent && o == X {
                self.gap[X] = gap.of(self.inner[X]);
                total += self.gaps(X, count) - gaps;
            }
        }
        let free = self.inner[o] - total;
        if self.wrap && self.spread.place == Place::Stretch && free > 0.0 {
            self.stretch_lines(free);
        }
        size
    }

    fn stretch_lines(&mut self, free: f64) {
        let (count, reversed) = (self.lines.len(), self.reversed[self.over]);
        let (part, mut given) = (free / count as f64, 0.0);
        for k in 0..count {
            let sum = nearest(part * (k + 1) as f64);
            self.lines[if reversed { count - 1 - k } else { k }].cross += sum - given;
            given = sum;
        }
    }

    /// used_cross gives the items their cross size in lines that have theirs.
    fn used_cross(&mut self) {
        let o = self.over;
        for l in &self.lines {
            for n in l.items.clone() {
                let i = &self.items[n];
                let s = self.offer(i, i.open, i.target, l.cross);
                if o == X {
                    let cross = i.node.width(&i.frame, &s);
                    let line = self.stand(cross, 0.0);
                    (self.items[n].cross, self.items[n].line) = (cross, line);
                } else if self.stretches(i) {
                    self.items[n].cross = i.node.height(&i.frame, &s, UNKNOWN, i.target);
                }
            }
        }
    }

    /// set_places gives the items their place in the lines, and the lines theirs in the box.
    fn set_places(&mut self) {
        let (m, o) = (self.main, self.over);
        for k in 0..self.lines.len() {
            let items = self.lines[k].items.clone();
            self.auto_margins(&items);
            let free = self.inner[m] - self.length(&items, |i| i.target);
            let (mut at, shares) = (0.0, self.justify.shares(free, items.len(), self.reversed[m]));
            for (part, n) in items.enumerate() {
                let (i, l) = (&self.items[n], &self.lines[k]);
                let mut place = [0.0; 2];
                place[m] = at + shares.of(part) + i.frame.margin[m][0];
                at += i.target + i.margin(m) + self.gap[m];
                place[o] = if self.aligned(i) {
                    l.baseline - i.line
                } else {
                    i.frame.margin[o][0] + i.align.within(l.cross - i.cross - i.margin(o), i.auto[o], self.reversed[o])
                };
                self.items[n].at = place;
            }
        }
        if !self.wrap {
            return;
        }
        let count = self.lines.len();
        let free = self.lines.iter().fold(self.inner[o] - self.gaps(o, count), |free, l| free - l.cross);
        let (mut at, shares) = (0.0, self.spread.shares(free, count, self.reversed[o]));
        for (k, l) in self.lines.iter_mut().enumerate() {
            l.at = at + shares.of(k);
            at += l.cross + self.gap[o];
        }
    }

    /// auto_margins shares the free room of a line among the automatic margins.
    fn auto_margins(&mut self, items: &Range<usize>) {
        let m = self.main;
        let count = self.items[items.clone()].iter().flat_map(|i| i.auto[m]).filter(|auto| *auto).count();
        let free = self.inner[m] - self.length(items, |i| i.target);
        if count == 0 || free <= 0.0 {
            return;
        }
        // The steps that rounding leaves over are spread among them, from the start of the writing.
        let up_to = |k: usize| nearest(free / count as f64 * k as f64);
        let (mut k, reversed) = (0, self.reversed[m]);
        for i in &mut self.items[items.clone()] {
            for s in 0..2 {
                if i.auto[m][s] {
                    i.frame.margin[m][s] = if reversed { up_to(count - k) - up_to(count - k - 1) } else { up_to(k + 1) - up_to(k) };
                    k += 1;
                }
            }
        }
    }

    /// used gives the input of an item that has its final size.
    fn used(&self, i: &Item, l: &Line) -> Input {
        let (n, f, s) = (i.node, &i.frame, self.offer(i, i.open, i.target, l.cross));
        if self.main == X {
            return n.relay(f, &s, &i.measured);
        }
        n.relay(f, &s, &n.lay(f, &self.offer(i, true, UNKNOWN, UNKNOWN), Input::default()).0)
    }

    /// finish lays out what is inside of the items, and turns their places into those of the screen.
    fn finish(&self, size: Pair) {
        for l in &self.lines {
            for i in &self.items[l.items.clone()] {
                let input = Input { last: true, ..self.used(i, l) };
                i.node.compute(input);
                let mut at = i.at;
                at[self.over] += l.at;
                for a in [X, Y] {
                    at[a] += self.frame.before(a);
                    if self.flip[a] {
                        at[a] = size[a] - at[a] - input.known[a];
                    }
                }
                i.node.set(at, input.known);
                i.node.shift(self.percent, self.node.style.rtl);
            }
        }
        self.out_of_flow(size);
    }

    /// first_baseline gives the one of the item that stands first in the box, which a reversed axis puts last.
    fn first_baseline(&self, size: Pair) -> f64 {
        if self.items.is_empty() {
            return UNKNOWN;
        }
        let l = &self.lines[if self.reversed[self.over] { self.lines.len() - 1 } else { 0 }];
        let items = &self.items[l.items.clone()];
        let edge = &items[if self.reversed[self.main] { items.len() - 1 } else { 0 }];
        let pick = items.iter().find(|i| self.main == X && self.aligned(i)).unwrap_or(edge);
        // The item has its used size now, which may have moved its baseline.
        let input = Input { baseline: true, ..self.used(pick, l) };
        let mut top = pick.at[Y] + self.frame.before(Y);
        if self.main == X {
            top += l.at;
        }
        if self.flip[Y] {
            top = size[Y] - top - input.known[Y];
        }
        top + or(pick.node.compute(input).baseline, input.known[Y])
    }

    /// out_of_flow lays out the children that take no room.
    fn out_of_flow(&self, size: Pair) {
        let mut h = self.node.holder(&self.frame, size, self.flip);
        let padding = mirror(self.frame.padding, self.reversed); // from the start of the writing
        for n in self.node.children.iter().filter(|n| !n.flows()) {
            let mut words = [self.justify.place.into(); 2];
            words[self.over] = self.align(n);
            h.standing = [X, Y].map(|a| {
                // Without insets the box stands where it would stand alone in the content box.
                let mut word: Alignment = words[a];
                word.place = match word.place {
                    Place::Around | Place::Evenly => Place::Center,
                    Place::Normal | Place::Stretch | Place::Between => Place::Start,
                    place => place,
                };
                if self.reversed[a] {
                    word.place = word.place.mirrored();
                }
                if word.place == Place::Baseline {
                    word.place = Place::Start;
                }
                (word.point(padding[a][0], h.area[a] - padding[a][1]), word)
            });
            n.absolute(&h);
        }
    }
}
