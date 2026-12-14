use super::number::{Pair, Sides, UNKNOWN, or_zero, unit};
use super::placement::{Spot, parse_spot};
use super::tracks::{TrackList, parse_auto_tracks, parse_tracks};

/// Unit is the kind of a Length.
#[derive(Clone, Copy, PartialEq, PartialOrd, Default, Debug)]
pub enum Unit {
    #[default]
    Unset,
    Auto,
    Px,
    Percent,
    MinContent,
    MaxContent,
    FitContent,
    Stretch,
    Content,
    Fraction,
}

/// Length is a CSS size. Percent holds 0.5 for 50%.
#[derive(Clone, Copy, PartialEq, Default, Debug)]
pub struct Length {
    pub unit: Unit,
    pub value: f64,
}

// The axes. Every pair of sizes or edges is indexed by them.
pub const X: usize = 0;
pub const Y: usize = 1;

impl Length {
    pub fn of_unit(unit: Unit) -> Length {
        Length { unit, value: 0.0 }
    }

    /// parse reads one CSS length in px, per cent or a word.
    pub fn parse(s: &str) -> Result<Length, String> {
        let s = s.trim();
        let word = match s {
            "auto" | "none" | "normal" => Unit::Auto,
            "min-content" => Unit::MinContent,
            "max-content" => Unit::MaxContent,
            "fit-content" => Unit::FitContent,
            "stretch" => Unit::Stretch,
            "content" => Unit::Content,
            _ => Unit::Unset,
        };
        if word != Unit::Unset {
            return Ok(Length::of_unit(word));
        }
        let (unit, digits) = if let Some(digits) = s.strip_suffix("px") {
            (Unit::Px, digits)
        } else if let Some(digits) = s.strip_suffix('%') {
            (Unit::Percent, digits)
        } else if let Some(digits) = s.strip_suffix("fr") {
            (Unit::Fraction, digits)
        } else if s == "0" {
            (Unit::Px, s)
        } else {
            return Err(format!("layout: '{s}' is no length"));
        };
        let value = number(digits).map_err(|_| format!("layout: '{s}' is no length"))?;
        Ok(Length { unit, value: if unit == Unit::Percent { value / 100.0 } else { value } })
    }

    pub(super) fn of(self, base: f64) -> f64 {
        match self.unit {
            Unit::Px => unit(self.value),
            Unit::Percent => unit(self.value * base),
            _ => UNKNOWN,
        }
    }

    /// intrinsic says whether the content decides the length.
    pub(super) fn intrinsic(self) -> bool {
        self.unit <= Unit::Auto || matches!(self.unit, Unit::MinContent | Unit::MaxContent)
    }
}

/// lengths gives the edges as they are, unknown where the style gives none.
pub(super) fn lengths(e: &Sides<Length>, base: Pair) -> Sides<f64> {
    [e[X].map(|l| l.of(base[X])), e[Y].map(|l| l.of(base[Y]))]
}

/// resolve gives the edges in px; a percentage is one of the width, in both axes.
pub(super) fn resolve(e: &Sides<Length>, width: f64) -> Sides<f64> {
    e.map(|sides| sides.map(|l| or_zero(l.of(width))))
}

/// autos says which margins are automatic.
pub(super) fn autos(e: &Sides<Length>) -> Sides<bool> {
    e.map(|sides| sides.map(|l| l.unit == Unit::Auto))
}

/// GridStyle holds the parsed properties: the syntax is checked when the style is set.
#[derive(Clone, Default)]
pub(super) struct GridStyle {
    pub template: [TrackList; 2],
    pub auto: [TrackList; 2],
    pub start: [Spot; 2],
    pub end: [Spot; 2],
    pub column: bool,
    pub dense: bool,
}

/// Style holds the CSS words of display, overflow and the alignments as they are. Edges have the left or top one first.
#[derive(Clone)]
pub struct Style {
    pub display: String,
    pub position: String,
    pub content_box: bool,
    pub rtl: bool,
    pub overflow: [String; 2],
    pub size: [Length; 2],
    pub min: [Length; 2],
    pub max: [Length; 2],
    pub inset: [[Length; 2]; 2],
    pub margin: [[Length; 2]; 2],
    pub padding: [[Length; 2]; 2],
    pub border: [[Length; 2]; 2],
    pub direction: String,
    pub wrap: String,
    pub grow: f64,
    pub shrink: f64,
    pub basis: Length,
    pub align_items: String,
    pub align_self: String,
    pub align_content: String,
    pub justify_items: String,
    pub justify_self: String,
    pub justify_content: String,
    /// column-gap, then row-gap
    pub gap: [Length; 2],
    pub ratio: f64,
    pub order: i64,
    pub text_align: String,
    pub(super) grid: Option<Box<GridStyle>>,
}

/// The style of an element that says nothing.
impl Default for Style {
    fn default() -> Style {
        let (word, length, edges) = (String::new, [Length::default(); 2], [[Length::default(); 2]; 2]);
        Style {
            display: "block".into(),
            position: "static".into(),
            content_box: false,
            rtl: false,
            overflow: [word(), word()],
            size: length,
            min: length,
            max: length,
            inset: edges,
            margin: edges,
            padding: edges,
            border: edges,
            direction: word(),
            wrap: word(),
            grow: 0.0,
            shrink: 1.0,
            basis: Length::default(),
            align_items: word(),
            align_self: word(),
            align_content: word(),
            justify_items: word(),
            justify_self: word(),
            justify_content: word(),
            gap: length,
            ratio: 0.0,
            order: 0,
            text_align: word(),
            grid: None,
        }
    }
}

fn number(s: &str) -> Result<f64, String> {
    s.trim().parse::<f64>().ok().filter(|v| v.is_finite()).ok_or_else(|| format!("layout: '{s}' is no finite number"))
}

/// Field is the place of one property in a style, and the syntax of its value.
enum Field<'a> {
    Word(&'a mut String),
    Length(&'a mut Length),
    /// A factor of flex, which browsers keep in 32 bits: the sum of two shares of one is one only then.
    Factor(&'a mut f64),
    Tracks(&'a mut TrackList),
    /// Tracks without repeat().
    AutoTracks(&'a mut TrackList),
    Spot(&'a mut Spot),
}

impl Style {
    /// set takes one CSS property. A property that the layout does not know is an error, never ignored.
    pub fn set(&mut self, name: &str, value: &str) -> Result<(), String> {
        let value = value.trim();
        match name {
            "aspect-ratio" => self.set_ratio(value)?,
            "flex-wrap" if !matches!(value, "nowrap" | "wrap" | "wrap-reverse") => {
                return Err(format!("layout: flex-wrap does not know '{value}'"));
            }
            "box-sizing" => self.content_box = value == "content-box",
            "direction" => self.rtl = value == "rtl",
            "order" => self.order = value.parse().map_err(|_| format!("layout: '{value}' is no order"))?,
            "grid-auto-flow" => {
                let g = self.own_grid();
                (g.column, g.dense) = (value.contains("column"), value.contains("dense"));
            }
            _ => match self.field(name).ok_or_else(|| format!("layout: the property '{name}' is not known"))? {
                Field::Word(to) => *to = value.into(),
                Field::Length(to) => *to = Length::parse(value)?,
                Field::Factor(to) => *to = f64::from(number(value)? as f32),
                Field::Tracks(to) => *to = parse_tracks(value)?,
                Field::AutoTracks(to) => *to = parse_auto_tracks(value)?,
                Field::Spot(to) => *to = parse_spot(value)?,
            },
        }
        Ok(())
    }

    /// field names, with edge and set, all of CSS that the layout knows.
    fn field(&mut self, name: &str) -> Option<Field<'_>> {
        Some(match name {
            "display" => Field::Word(&mut self.display),
            "position" => Field::Word(&mut self.position),
            "overflow-x" => Field::Word(&mut self.overflow[X]),
            "overflow-y" => Field::Word(&mut self.overflow[Y]),
            "flex-direction" => Field::Word(&mut self.direction),
            "flex-wrap" => Field::Word(&mut self.wrap),
            "align-items" => Field::Word(&mut self.align_items),
            "align-self" => Field::Word(&mut self.align_self),
            "align-content" => Field::Word(&mut self.align_content),
            "justify-items" => Field::Word(&mut self.justify_items),
            "justify-self" => Field::Word(&mut self.justify_self),
            "justify-content" => Field::Word(&mut self.justify_content),
            "text-align" => Field::Word(&mut self.text_align),
            "width" => Field::Length(&mut self.size[X]),
            "height" => Field::Length(&mut self.size[Y]),
            "min-width" => Field::Length(&mut self.min[X]),
            "min-height" => Field::Length(&mut self.min[Y]),
            "max-width" => Field::Length(&mut self.max[X]),
            "max-height" => Field::Length(&mut self.max[Y]),
            "flex-basis" => Field::Length(&mut self.basis),
            "column-gap" => Field::Length(&mut self.gap[X]),
            "row-gap" => Field::Length(&mut self.gap[Y]),
            "flex-grow" => Field::Factor(&mut self.grow),
            "flex-shrink" => Field::Factor(&mut self.shrink),
            "grid-template-columns" => Field::Tracks(&mut self.own_grid().template[X]),
            "grid-template-rows" => Field::Tracks(&mut self.own_grid().template[Y]),
            "grid-auto-columns" => Field::AutoTracks(&mut self.own_grid().auto[X]),
            "grid-auto-rows" => Field::AutoTracks(&mut self.own_grid().auto[Y]),
            "grid-column-start" => Field::Spot(&mut self.own_grid().start[X]),
            "grid-column-end" => Field::Spot(&mut self.own_grid().end[X]),
            "grid-row-start" => Field::Spot(&mut self.own_grid().start[Y]),
            "grid-row-end" => Field::Spot(&mut self.own_grid().end[Y]),
            _ => return self.edge(name).map(Field::Length),
        })
    }

    /// edge finds left, margin-left, padding-left, border-left-width and the like.
    fn edge(&mut self, name: &str) -> Option<&mut Length> {
        let (edges, side) = if let Some(side) = name.strip_prefix("margin-") {
            (&mut self.margin, side)
        } else if let Some(side) = name.strip_prefix("padding-") {
            (&mut self.padding, side)
        } else if let Some(side) = name.strip_prefix("border-").and_then(|rest| rest.strip_suffix("-width")) {
            (&mut self.border, side)
        } else {
            (&mut self.inset, name)
        };
        Some(match side {
            "left" => &mut edges[X][0],
            "right" => &mut edges[X][1],
            "top" => &mut edges[Y][0],
            "bottom" => &mut edges[Y][1],
            _ => return None,
        })
    }

    fn own_grid(&mut self) -> &mut GridStyle {
        self.grid.get_or_insert_default()
    }

    fn set_ratio(&mut self, value: &str) -> Result<(), String> {
        self.ratio = 0.0;
        if value == "auto" {
            return Ok(());
        }
        let ratio = value.strip_prefix("auto ").unwrap_or(value);
        let (w, h) = ratio.split_once('/').unwrap_or((ratio, "1"));
        let (Ok(w), Ok(h)) = (number(w), number(h)) else { return Err(format!("layout: '{value}' is no aspect ratio")) };
        if w > 0.0 && h > 0.0 {
            self.ratio = w / h;
        }
        Ok(())
    }

    pub(super) fn flexes(&self) -> bool {
        matches!(&*self.display, "flex" | "inline-flex")
    }

    pub(super) fn grids(&self) -> bool {
        matches!(&*self.display, "grid" | "inline-grid")
    }

    pub(super) fn column(&self) -> bool {
        matches!(&*self.direction, "column" | "column-reverse")
    }

    pub(super) fn wraps(&self) -> bool {
        matches!(&*self.wrap, "wrap" | "wrap-reverse")
    }

    /// shown gives the display without the word inline, which counts only for the root.
    pub(super) fn shown(&self) -> &str {
        match &*self.display {
            "inline-flex" => "flex",
            "inline-grid" => "grid",
            display => display,
        }
    }
}
