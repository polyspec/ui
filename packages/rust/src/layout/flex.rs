//! A container lays its items out from the start of each axis. When the axis runs the other way (right to left, row-reverse,
//! wrap-reverse), the edges of all boxes are swapped before and the places are mirrored at the end. So no step in between knows of it.

use std::ops::Range;

use super::align::{Alignment, Direction, Place};
use super::compute::{Frame, Input, Node, Output, fit, own};
use super::number::*;
use super::style::{Unit, X, Y, autos};

struct Item<'a> {
    node: &'a Node,
    frame: Frame,
    align: Alignment,
    /// The margins that take free room.
    auto: Sides<bool>,
    /// The sizes of the style, without the ratio.
    own: Pair,
    /// The flex base size, and the least main size.
    base: f64,
    least: f64,
    hypothetical: f64,
    /// The style alone gives the flex base size.
    firm: bool,
    target: f64,
    frozen: bool,
    violation: f64,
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

    /// room_in gives the room of an item inside of its margins.
    fn room_in(&self, room: f64, axis: usize) -> f64 {
        if definite(room) { positive(room - self.margin(axis)) } else { room }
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
        if known(size[X]) && known(size[Y]) && !input.last && !input.baseline {
            return Output::new(size, UNKNOWN);
        }
        let room = c.room(size);
        if !known(size[X]) && c.main == Y && definite(input.room[X]) {
            input.known[X] = c.column_width();
            return self.compute(input);
        }
        c.collect(room);
        c.break_lines(room);
        if !known(size[X]) && c.main == X {
            // With its width known, the box is laid out anew: percentages have a base now.
            input.known[X] = c.frame.limit(X, c.row_width(room) + c.frame.inset[X]);
            return self.compute(input);
        }
        if !known(size[Y]) && c.main == Y {
            size = c.column_height(size, room);
        }
        for l in 0..c.lines.len() {
            c.flexible(l);
        }
        let room = c.room(size);
        c.cross_sizes(room);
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
        let size = self.fill(&frame, size);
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

    fn collect(&mut self, room: Pair) {
        let nodes = self.node.items();
        let mut items: Vec<Item> = nodes.into_iter().filter(|n| n.flows()).map(|n| self.new_item(n, room)).collect();
        items.sort_by_key(|i| i.node.style.order);
        for i in &mut items {
            let ask = self.content(i, room);
            (i.base, i.firm) = self.base_size(i, &ask, room);
            i.least = self.least_size(i, ask);
            i.hypothetical = clamp(i.base, i.least, i.frame.max[self.main]);
        }
        self.items = items;
    }

    fn new_item(&self, node: &'a Node, room: Pair) -> Item<'a> {
        let mut frame = node.frame(self.percent, room);
        let own = frame.size;
        frame.size = node.fill(&frame, own);
        frame.mirror(self.flip);
        frame.margin = mirror(frame.margin, self.flip);
        let mut i = Item {
            node,
            frame,
            align: self.align(node).or(Place::Stretch),
            auto: mirror(autos(&node.style.margin), self.flip),
            own,
            base: 0.0,
            least: 0.0,
            hypothetical: 0.0,
            firm: false,
            target: 0.0,
            frozen: false,
            violation: 0.0,
            cross: 0.0,
            line: 0.0,
            at: [0.0; 2],
        };
        if node.style.ratio > 0.0 && self.stretches(&i) {
            // The size of the line gives the cross size, so the ratio does not bring the limits over.
            let (plain, f, o) = (node.plain(self.percent), &mut i.frame, self.over);
            (f.min[o], f.max[o]) = (plain.min[o], plain.max[o]);
            if self.firm_cross() {
                (f.min, f.max) = (plain.min, plain.max);
            }
        }
        i
    }

    fn stretches(&self, i: &Item) -> bool {
        let o = self.over;
        i.align.place == Place::Stretch && i.node.style.size[o].unit <= Unit::Auto && i.auto[o] == [false; 2] && !known(i.own[o])
    }

    /// firm_cross says whether the cross size of the container decides the one of an item. A height that the content gave does not.
    fn firm_cross(&self) -> bool {
        known(self.inner[self.over]) && !(self.over == Y && self.input.loose[Y])
    }

    /// content gives the input that asks an item for the size of its content along the main axis.
    fn content(&self, i: &Item, room: Pair) -> Input {
        let (m, o) = (self.main, self.over);
        let mut cross = i.frame.size[o];
        if self.firm_cross() && !self.wrap && self.stretches(i) {
            cross = self.inner[o] - i.margin(o);
        }
        cross = i.frame.clamp(o, cross);
        let mut ask = Input { parent: self.percent, content: true, ..Input::default() };
        ask.room[o] = i.room_in(room[o], o);
        if m == Y && !known(cross) {
            // The height of a content needs its width.
            let fit = Input { parent: self.percent, room: [ask.room[X], MAX_CONTENT], ..Input::default() };
            cross = i.frame.clamp(X, i.node.compute(fit).size[X]);
        }
        ask.known[o] = cross;
        ask.room[o] = i.frame.clamp(o, ask.room[o]);
        ask.room[m] = if room[m] == MIN_CONTENT { MIN_CONTENT } else { MAX_CONTENT };
        ask
    }

    /// base_size gives the main size of an item before it grows or shrinks: from flex-basis, the size, the ratio or the content. It
    /// also says whether the style alone gives it.
    fn base_size(&self, i: &Item, ask: &Input, room: Pair) -> (f64, bool) {
        let (m, s, f) = (self.main, &i.node.style, &i.frame);
        let (mut basis, mut word) = (s.basis.of(self.percent[m]), s.basis.unit);
        if m == X && word == Unit::Percent && !known(basis) {
            word = Unit::Auto; // of a width that the content decides
        }
        let firm = known(basis) || known(i.own[m]) && word <= Unit::Auto;
        if known(basis) {
            basis = at_least(basis + if s.content_box { f.edge[m] } else { 0.0 }, f.edge[m]);
        } else if word <= Unit::Auto {
            basis = if known(i.own[m]) || self.stretches(i) { i.own[m] } else { f.size[m] };
        } else if word == Unit::Stretch || m == X && (Unit::MinContent..Unit::Stretch).contains(&word) {
            let room = if definite(room[m]) && known(room[m]) || !known(self.percent[m]) { room[m] } else { self.percent[m] };
            basis = at_least(i.node.word(word, m, room - i.margin(m)), f.edge[m]);
        }
        if !known(basis) {
            basis = i.node.ratio(f, self.over, ask.known[self.over]);
        }
        if !known(basis) {
            basis = i.node.compute(*ask).size[m];
        }
        (basis, firm)
    }

    /// least_size gives the size that an item keeps when it shrinks. The automatic one is the size of the content, and no more than
    /// the size that the style gives.
    fn least_size(&self, i: &Item, mut ask: Input) -> f64 {
        let (m, o, f) = (self.main, self.over, &i.frame);
        if known(f.min[m]) {
            return at_least(f.min[m], f.edge[m]);
        }
        if i.node.hides() {
            return f.edge[m];
        }
        ask.room[m] = MIN_CONTENT;
        let mut least = i.node.compute(ask).size[m];
        if !known(f.size[m]) {
            least = at_least(least, i.node.ratio(f, o, ask.known[o]));
        }
        at_least(at_most(at_most(least, f.size[m]), f.max[m]), f.edge[m])
    }

    /// break_lines fills the lines by the hypothetical sizes. The room never breaks a column, only its own height does.
    fn break_lines(&mut self, room: Pair) {
        let (m, count) = (self.main, self.items.len());
        let mut limit = room[m];
        if m == Y && (!known(self.inner[Y]) || self.gave_height()) {
            limit = or(self.most_height() - self.frame.inset[Y], MAX_CONTENT);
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

    /// gave_height says whether the height of a column is just the one of its items, which then stand in one line, also where a
    /// negative margin makes the whole less than its parts.
    fn gave_height(&self) -> bool {
        if !self.input.loose[Y] || self.input.content || known(self.frame.size[Y]) || known(self.frame.max[Y]) {
            return false;
        }
        self.length(&(0..self.items.len()), |i| i.hypothetical) <= self.inner[Y]
    }

    /// most_height gives the height that the style allows, also when the parent asks for the content alone.
    fn most_height(&self) -> f64 {
        if !self.input.content {
            return self.frame.max[Y];
        }
        let own = self.node.plain(self.input.parent);
        own.clamp(Y, or(own.size[Y], own.max[Y]))
    }

    /// column_width fits the content of a column into the room. It is never less than the least that the content needs.
    fn column_width(&self) -> f64 {
        let mut ask = Input { last: false, baseline: false, ..self.input };
        if ask.loose[Y] {
            ask.known[Y] = UNKNOWN;
        }
        fit(self.input.room[X], |room| {
            ask.room[X] = room;
            self.node.compute(ask).size[X]
        })
    }

    /// row_width gives the width that the items of a row want.
    fn row_width(&self, room: Pair) -> f64 {
        if !definite(room[X]) {
            return self.content_width(room);
        }
        fit(room[X], |width| self.content_width([width, room[Y]]))
    }

    fn content_width(&self, room: Pair) -> f64 {
        let (mut sum, mut widest) = (self.gaps(X, self.items.len()), 0.0);
        for i in &self.items {
            let (s, f, margin) = (&i.node.style, &i.frame, i.margin(X));
            let mut ask = Input { parent: self.percent, room: [room[X], i.room_in(room[Y], Y)], ..Input::default() };
            if known(self.inner[Y]) && !self.wrap && self.stretches(i) {
                ask.known[Y] = f.clamp(Y, self.inner[Y] - i.margin(Y));
                ask.loose[Y] = true; // it breaks no columns yet
            }
            let (mut low, mut high) = (i.least, f.max[X]);
            if s.shrink == 0.0 && (room[X] != MIN_CONTENT || i.firm) {
                low = larger(low, i.hypothetical);
            }
            if s.grow == 0.0 && i.firm {
                high = at_most(i.base, high); // an item that does not grow stays at its base
            }
            sum += clamp(i.node.compute(ask).size[X], low, high) + margin;
            ask.room[X] = MIN_CONTENT;
            // Where lines break, the base of an item does not count.
            widest = larger(widest, clamp(i.node.compute(ask).size[X], i.least, f.max[X]) + margin);
        }
        if !self.wrap {
            sum
        } else if room[X] == MIN_CONTENT {
            widest
        } else {
            larger(sum, widest) // no box is narrower than its widest item
        }
    }

    /// column_height gives a column the height of its longest line, and breaks the lines anew when a limit has cut it.
    fn column_height(&mut self, mut size: Pair, room: Pair) -> Pair {
        let longest = self.lines.iter().map(|l| self.length(&l.items, |i| i.hypothetical)).fold(0.0, larger);
        size[Y] = self.frame.limit(Y, longest + self.frame.inset[Y]);
        let cut = self.room(size);
        if self.wrap && cut[Y] != room[Y] {
            self.break_lines(cut);
        }
        if !known(size[X]) && !self.input.content {
            size = self.node.fill(&self.frame, size);
        }
        size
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
        let mut open = 0;
        for i in &mut self.items[items.clone()] {
            let s = &i.node.style;
            i.frozen = if grow { s.grow == 0.0 || i.base > i.hypothetical } else { s.shrink == 0.0 || i.base < i.hypothetical };
            i.target = if i.frozen { i.hypothetical } else { i.base };
            open += usize::from(!i.frozen);
        }
        let free = |c: &Self| c.inner[m] - c.length(&items, |i| if i.frozen { i.target } else { i.base });
        let initial = free(self);
        while open > 0 {
            let mut left = free(self);
            let factor = |i: &Item| if grow { i.node.style.grow } else { i.node.style.shrink };
            let factors: f64 = self.items[items.clone()].iter().filter(|i| !i.frozen).map(factor).sum();
            if factors < 1.0 && (initial * factors).abs() < left.abs() {
                left = initial * factors;
            }
            let added = self.share(&items, unit(left), grow);
            open -= self.freeze(&items, added);
        }
    }

    /// share gives each item its part of what the ones after it have left, so that the rounded parts add up to the whole. It returns
    /// how much the limits of the items have added in all.
    fn share(&mut self, items: &Range<usize>, mut left: f64, grow: bool) -> f64 {
        let m = self.main;
        let weight = |i: &Item| {
            let s = &i.node.style;
            if grow { s.grow } else { s.shrink * (i.base - i.frame.edge[m]) }
        };
        let open = &mut self.items[items.clone()];
        let mut all: f64 = open.iter().filter(|i| !i.frozen).map(weight).sum();
        let mut added = 0.0;
        for i in open.iter_mut().rev().filter(|i| !i.frozen) {
            i.target = i.base;
            if all > 0.0 {
                let part = nearest(left * weight(i) / all);
                i.target += part;
                left -= part;
                all -= weight(i);
            }
            let size = at_least(clamp(i.target, i.least, i.frame.max[m]), i.frame.edge[m]);
            (i.violation, i.target) = (size - i.target, size);
            added += i.violation;
        }
        added
    }

    /// freeze keeps the sizes of the items that went against their limits on the side that counts more.
    fn freeze(&mut self, items: &Range<usize>, added: f64) -> usize {
        let mut count = 0;
        for i in self.items[items.clone()].iter_mut().filter(|i| !i.frozen) {
            if added == 0.0 || added > 0.0 && i.violation > 0.0 || added < 0.0 && i.violation < 0.0 {
                i.frozen = true;
                count += 1;
            }
        }
        count
    }

    /// cross_sizes lays the items out with their main size, and gives each line the size of its largest item.
    fn cross_sizes(&mut self, room: Pair) {
        let o = self.over;
        for k in 0..self.lines.len() {
            let (mut above, mut below) = (MIN_CONTENT, MIN_CONTENT);
            let mut cross: f64 = 0.0;
            for n in self.lines[k].items.clone() {
                let (size, line) = self.cross_size(&self.items[n], room);
                (self.items[n].cross, self.items[n].line) = (size, line);
                let i = &self.items[n];
                let aligned = self.aligned(i);
                if aligned {
                    above = larger(above, line + i.frame.margin[o][0]);
                    below = larger(below, size - line + i.frame.margin[o][1]);
                }
                if !aligned || o == X && !self.wrap {
                    cross = larger(cross, size + i.margin(o));
                }
            }
            if o == Y || self.wrap {
                cross = larger(cross, above + below); // a line without a baseline adds nothing
            }
            (self.lines[k].cross, self.lines[k].baseline) = (cross, above);
        }
        if !self.wrap {
            let f = &self.frame;
            let cross = clamp(self.lines[0].cross, f.min[o] - f.inset[o], f.max[o] - f.inset[o]);
            self.lines[0].cross = or(self.inner[o], positive(cross));
        }
    }

    /// cross_size gives the cross size of an item, and the line on which it stands.
    fn cross_size(&self, i: &Item, room: Pair) -> (f64, f64) {
        let (m, o, f) = (self.main, self.over, &i.frame);
        let mut ask = Input { parent: self.percent, ..Input::default() };
        ask.baseline = self.input.baseline || self.input.last || self.aligned(i);
        (ask.known[m], ask.known[o]) = (i.target, f.size[o]);
        (ask.room[m], ask.room[o]) = (i.target, i.room_in(room[o], o));
        ask.loose[m] = self.loose_main(i);
        if i.node.style.ratio > 0.0 && !known(i.own[o]) {
            ask.known[o] = i.node.ratio(f, m, i.target);
        }
        if !self.wrap && self.stretches(i) {
            ask.known[o] = or(self.inner[o] - i.margin(o), ask.known[o]);
        }
        ask.known[o] = f.limit(o, ask.known[o]);
        let out = i.node.compute(ask);
        let cross = f.limit(o, out.size[o]);
        (cross, self.stand(cross, or(out.baseline, out.size[Y])))
    }

    /// loose_main says whether the main size of an item is no base for percentages, since the content has given it.
    fn loose_main(&self, i: &Item) -> bool {
        !known(self.percent[self.main]) && !i.firm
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
        let flows_out = o == X && self.input.room[X] == MIN_CONTENT && !known(size); // the columns may flow out
        let add = |total, l: &Line| if flows_out { larger(total, l.cross) } else { total + l.cross };
        let mut total = self.lines.iter().fold(gaps, add);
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
                let (f, room) = (&i.frame, l.cross - i.margin(o));
                if self.stretches(i) {
                    self.items[n].cross = f.limit(o, room);
                } else if o == X && self.wrap && !known(f.size[X]) && i.cross < room {
                    // The widest item has decided the column, and the others may be as wide.
                    let (known, room) = ([UNKNOWN, i.target], [room, i.target]);
                    let ask = Input { known, parent: self.percent, room, ..Input::default() };
                    let cross = f.limit(X, i.node.compute(ask).size[X]);
                    let line = self.stand(cross, 0.0);
                    (self.items[n].cross, self.items[n].line) = (cross, line);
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
        for i in &mut self.items[items.clone()] {
            for s in 0..2 {
                if i.auto[m][s] {
                    i.frame.margin[m][s] = unit(free / count as f64);
                }
            }
        }
    }

    /// used gives the input of an item that has its final size.
    fn used(&self, i: &Item) -> Input {
        let (m, o) = (self.main, self.over);
        let mut input = Input { parent: self.percent, ..Input::default() };
        (input.known[m], input.known[o]) = (i.target, i.cross);
        input.room = input.known;
        (input.loose[m], input.loose[o]) = (self.loose_main(i), !self.stretches(i) && !known(i.frame.size[o]));
        input
    }

    /// finish lays out what is inside of the items, and turns their places into those of the screen.
    fn finish(&self, size: Pair) {
        for l in &self.lines {
            for i in &self.items[l.items.clone()] {
                let input = Input { last: true, ..self.used(i) };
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
        let input = Input { baseline: true, ..self.used(pick) };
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
