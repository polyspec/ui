use std::num::IntErrorKind;

use super::style::{Length, Unit};

/// Track stands for all columns or rows of one kind between two edges of items, as browsers size them. Its size runs from base to
/// limit. None of them is ever stored on its own, so a grid may have as many as browsers allow.
#[derive(Clone, Copy, Default)]
pub struct Track {
    pub low: Length,
    pub high: Length,
    /// The argument of fit-content().
    pub fit: Length,
    pub base: f64,
    pub limit: f64,
    /// Its limit may grow with the next items although it is known now.
    pub unbounded: bool,
    pub at: f64,
    /// An auto-fit track without items: it and its gap take no room.
    pub empty: bool,
    pub count: usize,
    /// The argument of fit-content() in px.
    pub most: f64,
}

/// Run is a list of tracks that repeats itself.
#[derive(Clone, Default)]
pub struct Run {
    pub tracks: Vec<Track>,
    /// Of the tracks, with the repeated ones.
    pub count: usize,
    /// The place in the list where the run begins.
    pub phase: usize,
    /// Its tracks are empty until an item stands in them.
    pub fit: bool,
}

#[derive(Clone, Default)]
pub struct TrackList {
    pub before: Vec<Run>,
    /// By the room.
    pub repeat: Vec<Track>,
    pub after: Vec<Run>,
    /// auto-fit and not auto-fill
    pub fit: bool,
}

/// kGridMaxTracks of browsers. What goes beyond is cut to it, and is no error.
pub const MAX_TRACKS: usize = 10_000_000;

/// count reads a whole number, and cuts one that is too large.
pub fn count(s: &str) -> Option<isize> {
    let most = MAX_TRACKS as isize;
    let n = s.trim().parse::<isize>().or_else(|e| match e.kind() {
        IntErrorKind::PosOverflow => Ok(most),
        IntErrorKind::NegOverflow => Ok(-most),
        _ => Err(e),
    });
    Some(n.ok()?.clamp(-most, most))
}

/// parse_auto_tracks reads the tracks that a grid adds by itself: these have no repeat().
pub fn parse_auto_tracks(s: &str) -> Result<TrackList, String> {
    if s.contains("repeat(") {
        return Err(format!("layout: '{s}' repeats tracks that repeat by themselves"));
    }
    parse_tracks(s)
}

/// parse_tracks reads the value of grid-template-columns or of grid-auto-columns. Lines have numbers, no names.
pub fn parse_tracks(s: &str) -> Result<TrackList, String> {
    let s = s.trim();
    let mut l = TrackList::default();
    if s.is_empty() || s == "none" {
        return Ok(l);
    }
    for word in split(s, ' ') {
        let Some(inner) = call(word, "repeat") else {
            let tracks = vec![parse_track(word)?];
            l.last().push(Run { tracks, count: 1, ..Run::default() });
            continue;
        };
        let (times, list) = inner.split_once(',').ok_or_else(|| format!("layout: '{word}' repeats nothing"))?;
        if list.contains("repeat(") {
            return Err(format!("layout: '{word}' has a repeat in a repeat"));
        }
        let (tracks, times) = (parse_tracks(list)?.before.into_iter().flat_map(|r| r.tracks).collect::<Vec<_>>(), times.trim());
        if tracks.is_empty() {
            return Err(format!("layout: '{word}' repeats nothing"));
        }
        if times == "auto-fill" || times == "auto-fit" {
            if !l.repeat.is_empty() {
                return Err(format!("layout: '{s}' repeats twice by the room"));
            }
            (l.repeat, l.fit) = (tracks, times == "auto-fit");
            continue;
        }
        let n = count(times).filter(|n| *n > 0).ok_or_else(|| format!("layout: '{times}' is no number of tracks"))?;
        let count = (n as usize).min(MAX_TRACKS / tracks.len()) * tracks.len();
        l.last().push(Run { tracks, count, ..Run::default() });
    }
    Ok(l)
}

impl TrackList {
    /// last gives the part that the next track belongs to.
    fn last(&mut self) -> &mut Vec<Run> {
        if self.repeat.is_empty() { &mut self.before } else { &mut self.after }
    }
}

fn parse_track(word: &str) -> Result<Track, String> {
    if let Some(inner) = call(word, "minmax") {
        let parts = split(inner, ',');
        let [low, high] = parts[..] else { return Err(format!("layout: '{word}' is no track")) };
        let (low, high) = (Length::parse(low)?, Length::parse(high)?);
        if low.unit == Unit::Fraction {
            return Err(format!("layout: '{word}' has a flexible least size"));
        }
        return Ok(Track { low, high, ..Track::default() });
    }
    if let Some(inner) = call(word, "fit-content") {
        let (low, high) = (Length::of_unit(Unit::Auto), Length::of_unit(Unit::MaxContent));
        return Ok(Track { low, high, fit: Length::parse(inner)?, ..Track::default() });
    }
    let high = Length::parse(word)?;
    let low = if high.unit == Unit::Fraction { Length::of_unit(Unit::Auto) } else { high };
    Ok(Track { low, high, ..Track::default() })
}

/// call gives what stands in the brackets of name(...).
fn call<'a>(s: &'a str, name: &str) -> Option<&'a str> {
    s.strip_prefix(name)?.strip_prefix('(')?.strip_suffix(')')
}

/// split cuts at a letter that stands outside of brackets.
fn split(s: &str, at: char) -> Vec<&str> {
    let mut depth = 0;
    let parts = s.split(|c| {
        match c {
            '(' => depth += 1,
            ')' => depth -= 1,
            _ => {}
        }
        depth == 0 && c == at
    });
    parts.map(str::trim).filter(|part| !part.is_empty()).collect()
}

impl Track {
    /// end gives the place where the track ends, with the room between those that it stands for.
    pub fn end(&self, between: f64) -> f64 {
        if self.empty { self.at } else { self.at + self.base + between * (self.count - 1) as f64 }
    }

    pub fn low_auto(&self) -> bool {
        self.low.unit <= Unit::Auto
    }

    /// stretches says whether the track takes a part of the room that is left.
    pub fn stretches(&self) -> bool {
        !self.empty && self.high.unit <= Unit::Auto && self.fit.unit == Unit::Unset
    }

    pub fn flexible(&self) -> bool {
        self.high.unit == Unit::Fraction
    }

    /// factor gives the flex factor of all tracks that this one stands for.
    pub fn factor(&self) -> f32 {
        self.high.value as f32 * self.count as f32
    }

    /// intrinsic says whether the content decides one of the two lengths.
    pub fn intrinsic(&self) -> bool {
        self.low.intrinsic() || self.high.intrinsic()
    }
}
