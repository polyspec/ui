//! All alignments follow one rule: a word of CSS is first resolved along an axis to a place, seen from the start of that axis, and
//! then the free room gives the offset. Nothing else in this module reads the words.

use super::number::{down, nearest, positive, unit};

#[derive(Clone, Copy, PartialEq, Debug)]
pub enum Place {
    Normal,
    Start,
    Center,
    End,
    Stretch,
    Baseline,
    Between,
    Around,
    Evenly,
}

impl Place {
    /// mirrored gives the place as seen from the other end of the axis.
    pub fn mirrored(self) -> Place {
        match self {
            Place::Start => Place::End,
            Place::End => Place::Start,
            p => p,
        }
    }
}

/// Overflow says what happens when the box is larger than its room.
#[derive(Clone, Copy, PartialEq, Debug)]
pub enum Overflow {
    Anyhow,
    Safe,
    Unsafe,
}

#[derive(Clone, Copy, PartialEq, Debug)]
pub struct Alignment {
    pub place: Place,
    pub overflow: Overflow,
}

impl From<Place> for Alignment {
    fn from(place: Place) -> Alignment {
        Alignment { place, overflow: Overflow::Anyhow }
    }
}

/// Direction is the way that an axis runs.
#[derive(Clone, Copy, Default)]
pub struct Direction {
    pub vertical: bool,
    /// The writing of the container is from right to left.
    pub rtl: bool,
    /// The writing of the box that is aligned is.
    pub own: bool,
    /// The axis of a flex box runs against the writing.
    pub reversed: bool,
}

/// plain gives the words that are the same along every axis. flex-start follows the axis itself, the others in resolve follow the
/// writing.
fn plain(word: &str) -> Option<Place> {
    Some(match word {
        "" | "auto" | "normal" => Place::Normal,
        "stretch" => Place::Stretch,
        "baseline" => Place::Baseline,
        "center" => Place::Center,
        "space-between" => Place::Between,
        "space-around" => Place::Around,
        "space-evenly" => Place::Evenly,
        "flex-start" => Place::Start,
        "flex-end" => Place::End,
        _ => return None,
    })
}

impl Direction {
    pub fn resolve(self, word: &str) -> Alignment {
        let (word, overflow) = if let Some(rest) = word.strip_prefix("safe ") {
            (rest, Overflow::Safe)
        } else if let Some(rest) = word.strip_prefix("unsafe ") {
            (rest, Overflow::Unsafe)
        } else {
            (word, Overflow::Anyhow)
        };
        let side = || if self.at_end(word) != self.reversed { Place::End } else { Place::Start };
        Alignment { place: plain(word).unwrap_or_else(side), overflow }
    }

    /// at_end says whether a word names the end of the writing.
    fn at_end(self, word: &str) -> bool {
        let turned = !self.vertical && self.rtl != self.own;
        match word {
            "end" => true,
            "self-start" => turned,
            "self-end" => !turned,
            "left" => !self.vertical && self.rtl,
            "right" => !self.vertical && !self.rtl,
            _ => false,
        }
    }
}

/// Shares is what an alignment adds to the place of each of some parts.
#[derive(Clone, Copy)]
pub struct Shares {
    first: f64,
    gap: f64,
    free: f64,
    count: usize,
    reversed: bool,
}

impl Shares {
    pub fn of(&self, k: usize) -> f64 {
        if self.reversed {
            self.free - self.first - nearest(self.gap * (self.count - 1 - k) as f64)
        } else {
            self.first + nearest(self.gap * k as f64)
        }
    }
}

impl Alignment {
    /// or gives another place to what has none of its own.
    pub fn or(self, place: Place) -> Alignment {
        if self.place == Place::Normal { Alignment { place, ..self } } else { self }
    }

    /// fills says whether a box without a size takes the whole room.
    pub fn fills(self) -> bool {
        matches!(self.place, Place::Normal | Place::Stretch)
    }

    /// fitting gives the alignment for the room that is there: what may not leave the box goes to the start of the writing.
    pub fn fitting(self, free: f64, reversed: bool) -> Alignment {
        if free >= 0.0 {
            return self.place.into();
        }
        if self.overflow == Overflow::Safe || matches!(self.place, Place::Around | Place::Evenly) {
            return if reversed { Place::End } else { Place::Start }.into();
        }
        if self.place == Place::Between { Place::Start } else { self.place }.into()
    }

    /// spread gives the place of the first of n parts, and the room between two of them, which is exact.
    pub fn spread(self, free: f64, n: usize) -> (f64, f64) {
        let count = n as f64;
        match self.place {
            Place::End => (free, 0.0),
            Place::Center => (unit(free / 2.0), 0.0),
            Place::Between if n > 1 => (0.0, free / (count - 1.0)),
            Place::Around if n == 0 => (unit(free / 2.0), 0.0),
            Place::Around => (unit(free / count / 2.0), free / count),
            Place::Evenly => (unit(free / (count + 1.0)), free / (count + 1.0)),
            _ => (0.0, 0.0),
        }
    }

    /// shares gives what the alignment adds to the place of each of n parts. Rounding begins at the start of the writing, also when
    /// the axis runs the other way.
    pub fn shares(self, free: f64, n: usize, reversed: bool) -> Shares {
        let mut a = self.fitting(free, reversed);
        if a.fills() || a.place == Place::Baseline || a.place == Place::Between && n < 2 {
            a.place = Place::Start; // of the axis, which the other end must not take for its own
        }
        if reversed {
            a.place = a.place.mirrored();
        }
        let (first, gap) = a.spread(free, n);
        Shares { first, gap, free, count: n, reversed }
    }

    /// offset gives the place of one box.
    pub fn offset(self, free: f64, reversed: bool) -> f64 {
        self.shares(free, 1, reversed).of(0)
    }

    /// within does so for a box whose automatic margins take the free room first.
    pub fn within(self, free: f64, auto: [bool; 2], reversed: bool) -> f64 {
        match auto {
            [true, true] => unit(positive(free) / 2.0),
            [true, false] => positive(free),
            [false, true] => 0.0,
            [false, false] => self.offset(free, reversed),
        }
    }

    /// point gives the point of a range that the alignment names. The middle is cut to a step, before the size of the box counts.
    pub fn point(self, from: f64, to: f64) -> f64 {
        match self.place {
            Place::End => to,
            Place::Center => down((from + to) / 2.0),
            _ => from,
        }
    }
}
