use super::style::{Length, Unit};

/// Track is one column or row. Its size runs from base to limit.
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
    /// The repeat() that wrote it, and its place there.
    pub list: isize,
    pub place: usize,
    /// How many tracks this one stands for while they are sized.
    pub count: usize,
    /// The argument of fit-content() in px.
    pub most: f64,
}

#[derive(Clone, Default)]
pub struct TrackList {
    pub before: Vec<Track>,
    pub repeat: Vec<Track>,
    pub after: Vec<Track>,
    /// auto-fit and not auto-fill
    pub fit: bool,
}

pub const MAX_TRACKS: usize = 1000;

/// parse_tracks reads the value of grid-template-columns or of grid-auto-columns. Lines have numbers, no names.
pub fn parse_tracks(s: &str) -> Result<TrackList, String> {
    let s = s.trim();
    let mut l = TrackList::default();
    if s.is_empty() || s == "none" {
        return Ok(l);
    }
    for (list, word) in (0..).zip(split(s, ' ')) {
        let part = |tracks: Vec<Track>| -> Vec<Track> {
            tracks.into_iter().enumerate().map(|(place, t)| Track { list, place, ..t }).collect()
        };
        if let Some(inner) = call(word, "repeat") {
            let (count, tracks) = inner.split_once(',').ok_or_else(|| format!("layout: '{word}' repeats nothing"))?;
            let (part, count) = (part(parse_tracks(tracks)?.before), count.trim());
            if count == "auto-fill" || count == "auto-fit" {
                if !l.repeat.is_empty() {
                    return Err(format!("layout: '{s}' repeats twice by the room"));
                }
                (l.repeat, l.fit) = (part, count == "auto-fit");
                continue;
            }
            let n = count.parse::<usize>().ok().filter(|n| (1..=MAX_TRACKS).contains(n) && n * part.len() <= MAX_TRACKS);
            let n = n.ok_or_else(|| format!("layout: '{count}' is no number of tracks"))?;
            for _ in 0..n {
                l.last().extend_from_slice(&part);
            }
            continue;
        }
        let track = part(vec![parse_track(word)?]);
        l.last().extend(track);
    }
    if l.before.len() + l.after.len() > MAX_TRACKS {
        return Err(format!("layout: more than {MAX_TRACKS} tracks"));
    }
    Ok(l)
}

impl TrackList {
    /// last gives the part that the next track belongs to.
    fn last(&mut self) -> &mut Vec<Track> {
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
