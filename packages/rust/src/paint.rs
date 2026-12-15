use std::borrow::Cow;
use std::collections::BTreeMap;
use std::rc::Rc;

use crate::core::Error;
use crate::expand::{Expander, Piece, holds, text, wrong};
use crate::layout::Node;
use crate::value::{Object, Value};

/// A color is one of sRGB with straight alpha from 0 to 1.
#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub struct Color {
    pub r: u8,
    pub g: u8,
    pub b: u8,
    pub a: f64,
}

/// Colors gives a color for every name of the tokens, light first and dark second.
pub type Colors = BTreeMap<Rc<str>, [Color; 2]>;

impl Color {
    /// parse reads #rgb, #rgba, #rrggbb and #rrggbbaa.
    pub fn parse(s: &str) -> Result<Color, Error> {
        let mut digits = s.trim_start_matches('#').to_string();
        if digits.len() == 3 || digits.len() == 4 {
            digits = digits.chars().flat_map(|c| [c, c]).collect();
        }
        if digits.len() == 6 {
            digits += "ff";
        }
        match u32::from_str_radix(&digits, 16) {
            Ok(v) if digits.len() == 8 => {
                let [r, g, b, a] = v.to_be_bytes();
                Ok(Color { r, g, b, a: f64::from(a) / 255.0 })
            }
            _ => wrong(format!("'{s}' is no color")),
        }
    }
}

/// A place is a box on the screen with the radius of its corners.
#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub struct Place {
    pub x: f64,
    pub y: f64,
    pub w: f64,
    pub h: f64,
    pub radius: f64,
}

/// A run is a part of a text with one look. Ground is the color under it, with no alpha for none.
#[derive(Clone, Debug, Default, PartialEq)]
pub struct Run {
    pub text: String,
    pub weight: f64,
    pub mono: bool,
    pub color: Color,
    pub ground: Color,
}

/// Words is a text as the engine of the application measures and draws it.
#[derive(Clone, Debug, Default, PartialEq)]
pub struct Words {
    pub runs: Vec<Run>,
    pub size: f64,
    pub line: f64,
    /// start, center or end
    pub align: Rc<str>,
    /// normal, nowrap or pre-wrap, as white-space in CSS; a word that is wider than its line breaks anywhere
    pub space: Rc<str>,
    /// A line that is cut ends with dots.
    pub ellipsis: bool,
    pub struck: bool,
    pub selectable: bool,
    /// The font of the lines; a run may have another one.
    pub mono: bool,
    /// How far the line box reaches past the glyph box, above and below, which layout already used; a host ignores it.
    pub cut: [f64; 2],
}

/// A canvas is what the application draws with. Everything is in points, and what comes later is over what came before.
pub trait Canvas {
    /// piece tells the place of every piece before the piece is drawn.
    fn piece(&mut self, _place: Place, _piece: &Rc<Piece>) {}
    fn shadow(&mut self, place: Place);
    fn fill(&mut self, place: Place, color: Color);
    /// border draws lines inside the edge of the place: top, right, bottom and left.
    fn border(&mut self, place: Place, widths: [f64; 4], color: Color, dashed: bool);
    /// text draws the words in their line box: the host lays the lines with its text engine from the top of the place, as the engine
    /// lays them, with no offset.
    fn text(&mut self, place: Place, words: &Words);
    /// icon draws the icon of that name in one color; a turning one makes a turn every second.
    fn icon(&mut self, place: Place, name: &str, color: Color, turning: bool);
    /// image shows the whole picture in the place.
    fn image(&mut self, place: Place, source: &str);
    fn field(&mut self, place: Place, piece: &Rc<Piece>, words: &Words);
    fn view(&mut self, place: Place, source: &str);
    /// clip draws only within the place what the function draws.
    fn clip(&mut self, place: Place, draw: &mut dyn FnMut(&mut dyn Canvas));
}

/// A view is how a person sees the pieces now.
pub trait View {
    fn dark(&self) -> bool;
    /// theme gives the colors of a theme of the application; a color that it leaves out keeps the one around it.
    fn theme(&self, _name: &str) -> Option<&Colors> {
        None
    }
    /// hovered tells whether the pointer is over the piece.
    fn hovered(&self, _piece: &Piece) -> bool {
        false
    }
    /// focused tells whether the piece, or one in it, takes the keys.
    fn focused(&self, _piece: &Piece) -> bool {
        false
    }
    fn scroll(&self, _piece: &Piece) -> (f64, f64) {
        (0.0, 0.0)
    }
}

/// The width of the line around what takes the keys. Its middle is the edge of the place.
const KEY_LINE: f64 = 2.0;

impl Place {
    /// around is the place with room on each side. Round corners stay round about the same middle, and sharp ones stay sharp.
    fn around(self, room: f64) -> Place {
        let radius = if self.radius > 0.0 { self.radius + room } else { 0.0 };
        Place { x: self.x - room, y: self.y - room, w: self.w + 2.0 * room, h: self.h + 2.0 * room, radius }
    }
}

/// The shadow of a floating panel: how far down, how much blur, and its color.
pub const SHADOW: (f64, f64, Color) = (8.0, 24.0, Color { r: 0, g: 0, b: 0, a: 4.0 / 15.0 });

/// What stands over the others of its layer, with all that clips it.
struct Over<'a> {
    piece: &'a Rc<Piece>,
    node: &'a Node,
    x: f64,
    y: f64,
    color: Color,
    themes: Vec<&'a Colors>,
    clips: Vec<Place>,
}

struct Painter<'a> {
    x: &'a Expander,
    view: &'a dyn View,
    /// From the one of the tokens to the theme that counts here.
    themes: Vec<&'a Colors>,
    clips: Vec<Place>,
    over: Vec<Over<'a>>,
}

fn within(canvas: &mut dyn Canvas, clips: &[Place], draw: &mut dyn FnMut(&mut dyn Canvas)) {
    match clips {
        [] => draw(canvas),
        [first, rest @ ..] => canvas.clip(*first, &mut |inner| within(inner, rest, draw)),
    }
}

impl Expander {
    /// paint draws a placed piece from the outside to the inside, each piece over the one before it and what is placed absolutely over the rest.
    pub fn paint(&self, p: &Rc<Piece>, n: &Node, view: &dyn View, canvas: &mut dyn Canvas) -> Result<(), Error> {
        let mut d = Painter { x: self, view, themes: vec![self.colors()], clips: Vec::new(), over: Vec::new() };
        let text = d.color(&"text".into())?;
        d.layer(canvas, &mut |d, canvas| d.paint(p, n, [0.0, 0.0], text, None, canvas))
    }

    /// words gives the text of a piece without its colors, which a measurement does not need.
    pub(crate) fn words(&self, p: &Piece, css: &Object) -> Words {
        let word = |name: &str| css.get(name).and_then(Value::as_text).cloned();
        let is = |name: &str, wanted: &str| word(name).is_some_and(|w| &*w == wanted);
        let [size, line] = self.step(&word("textStyle").unwrap_or_default());
        let mut whole = Run {
            weight: self.token("weight", word("fontWeight").as_deref().unwrap_or("regular")),
            mono: is("fontFamily", "mono"),
            ..Run::default()
        };
        let content = |name: &str| p.content.get(name).unwrap_or(Value::NULL);
        if !content("text").is_null() {
            whole.text = text(content("text")).to_string();
        }
        if *content("secret") == Value::Bool(true) {
            whole.text = "•".repeat(whole.text.chars().count());
        }
        let runs = match content("runs").as_list() {
            Some(runs) => runs
                .iter()
                .map(|part| {
                    let mut run = whole.clone();
                    if !part.get("text").is_null() {
                        run.text = text(part.get("text")).to_string();
                    }
                    if holds(part.get("strong")) {
                        run.weight = self.token("weight", "strong");
                    }
                    run.mono = run.mono || holds(part.get("code"));
                    run
                })
                .collect(),
            None => vec![whole],
        };
        Words {
            runs,
            size,
            line,
            align: word("textAlign").unwrap_or_else(|| "start".into()),
            space: word("whiteSpace").unwrap_or_else(|| "normal".into()),
            ellipsis: is("textOverflow", "ellipsis"),
            struck: is("textDecoration", "line-through"),
            selectable: is("userSelect", "text"),
            mono: is("fontFamily", "mono"),
            cut: [0.0; 2],
        }
    }
}

impl<'a> Painter<'a> {
    /// layer draws something with all that stands over it.
    fn layer(
        &mut self,
        canvas: &mut dyn Canvas,
        draw: &mut dyn FnMut(&mut Painter<'a>, &mut dyn Canvas) -> Result<(), Error>,
    ) -> Result<(), Error> {
        let (outer, clips) = (std::mem::take(&mut self.over), std::mem::take(&mut self.clips));
        let mut done = draw(self, canvas);
        for over in std::mem::take(&mut self.over) {
            if done.is_ok() {
                let themes = std::mem::replace(&mut self.themes, over.themes);
                within(canvas, &over.clips, &mut |canvas| {
                    done = self.layer(canvas, &mut |d, canvas| d.paint(over.piece, over.node, [over.x, over.y], over.color, None, canvas));
                });
                self.themes = themes;
            }
        }
        (self.over, self.clips) = (outer, clips);
        done
    }

    fn color(&self, v: &Value) -> Result<Color, Error> {
        if let Some(hue) = v.get("hue").as_number() {
            return Ok(self.x.hue(hue as usize));
        }
        if v.as_object().is_some() {
            let mut c = self.color(v.get("color"))?;
            c.a *= v.get("part").as_number().unwrap_or(0.0);
            return Ok(c);
        }
        let name = v.as_text().map_or("", |s| s);
        if name == "none" {
            return Ok(Color::default());
        }
        match self.themes.iter().rev().find_map(|colors| colors.get(name)) {
            Some(pair) => Ok(pair[usize::from(self.view.dark())]),
            None => wrong(format!("there is no color {v}")),
        }
    }

    /// paint draws one piece, with the look that it has now and the line that divides it from the piece before it: its color, and whether it lies between rows.
    #[allow(clippy::too_many_arguments)]
    fn paint(
        &mut self,
        p: &'a Rc<Piece>,
        n: &'a Node,
        at: [f64; 2],
        color: Color,
        divide: Option<(&Value, bool)>,
        canvas: &mut dyn Canvas,
    ) -> Result<(), Error> {
        let mut css = Cow::Borrowed(&p.css);
        for (on, state) in [(self.view.hovered(p), &p.hover), (self.view.focused(p), &p.focus)] {
            if on && !state.is_empty() {
                css.to_mut().extend(state.iter().map(|(k, v)| (k.clone(), v.clone())));
            }
        }
        let depth = self.themes.len();
        let mut color = color;
        if let Some(name) = css.get("theme").and_then(Value::as_text).filter(|name| !name.is_empty()) {
            let view = self.view;
            let Some(theme) = view.theme(name) else { return wrong(format!("the application has no theme {name}")) };
            self.themes.push(theme);
            color = self.color(&"text".into())?;
        }
        let done = self.seen(p, &css, n, at, color, divide, canvas);
        self.themes.truncate(depth);
        done
    }

    #[allow(clippy::too_many_arguments)]
    fn seen(
        &mut self,
        p: &'a Rc<Piece>,
        css: &Object,
        n: &'a Node,
        at: [f64; 2],
        mut color: Color,
        divide: Option<(&Value, bool)>,
        c: &mut dyn Canvas,
    ) -> Result<(), Error> {
        if let Some(v) = css.get("color") {
            color = self.color(v)?;
        }
        let [x, y, w, h] = n.place();
        let mut place = Place { x: at[0] + x, y: at[1] + y, w, h, radius: 0.0 };
        if let Some(corner) = css.get("borderRadius").and_then(Value::as_text) {
            place.radius = self.x.token("corner", corner).min(w / 2.0).min(h / 2.0);
        }
        c.piece(place, p);
        if css.contains_key("boxShadow") {
            c.shadow(place);
        }
        if let Some(v) = css.get("background") {
            let ground = self.color(v)?;
            if ground.a > 0.0 {
                c.fill(place, ground);
            }
        }
        let content = |name: &str| p.content.get(name).and_then(Value::as_text).map_or("", |s| s);
        match &*p.kind {
            "text" => {
                let cut = n.trim.get();
                let words = Words { cut, ..self.words(p, css, color)? };
                c.text(Place { y: place.y - cut[0], h: place.h + cut[0] + cut[1], ..place }, &words)
            }
            "field" => c.field(place, p, &self.words(p, css, color)?),
            "icon" => c.icon(place, content("icon"), color, css.contains_key("animation")),
            "image" => c.image(place, content("image")),
            "view" => c.view(place, content("view")),
            _ => {}
        }
        if css.get("overflow").and_then(Value::as_text).is_some_and(|v| &**v != "visible") {
            self.clips.push(place);
            let mut done = Ok(());
            c.clip(place, &mut |c| done = self.inside(p, css, n, place, color, divide, c));
            self.clips.pop();
            done?;
        } else {
            self.inside(p, css, n, place, color, divide, c)?;
        }
        if let Some(list) = css.get("borderWidth").and_then(Value::as_list) {
            let widths: [f64; 4] = std::array::from_fn(|i| list.get(i).and_then(Value::as_number).unwrap_or(0.0));
            let line = self.color(css.get("borderColor").unwrap_or(Value::NULL))?;
            if widths != [0.0; 4] {
                c.border(place, widths, line, css.get("borderStyle").is_some_and(|v| *v == "dashed".into()));
            }
        }
        if css.contains_key("outline") {
            let mut mark = self.color(&"focus".into())?;
            mark.a *= 0.5;
            c.border(place.around(KEY_LINE / 2.0), [KEY_LINE; 4], mark, false);
        }
        Ok(())
    }

    #[allow(clippy::too_many_arguments)]
    fn inside(
        &mut self,
        p: &'a Rc<Piece>,
        css: &Object,
        n: &'a Node,
        place: Place,
        color: Color,
        divide: Option<(&Value, bool)>,
        c: &mut dyn Canvas,
    ) -> Result<(), Error> {
        if let Some((line, across)) = divide {
            let (w, h) = if across { (place.w, 1.0) } else { (1.0, place.h) };
            c.fill(Place { w, h, radius: 0.0, ..place }, self.color(line)?);
        }
        let (dx, dy) = self.view.scroll(p);
        let (x, y) = (place.x - dx, place.y - dy);
        for (i, (child, node)) in p.children.iter().zip(&n.children).enumerate() {
            if child.css.get("position").is_some_and(|v| *v == "absolute".into()) {
                let over = Over { piece: child, node, x, y, color, themes: self.themes.clone(), clips: self.clips.clone() };
                self.over.push(over);
                continue;
            }
            let across = css.get("flexDirection").is_none_or(|v| *v != "row".into());
            let line = css.get("divide").filter(|_| i > 0).map(|v| (v, across));
            self.paint(child, node, [x, y], color, line, c)?;
        }
        Ok(())
    }

    fn words(&self, p: &Piece, css: &Object, mut color: Color) -> Result<Words, Error> {
        let mut words = self.x.words(p, css);
        let mut parts: &[Value] = p.content.get("runs").and_then(Value::as_list).map_or(&[], |l| l);
        let placeholder = p.content.get("placeholder").unwrap_or(Value::NULL);
        if &*p.kind == "field" && words.runs[0].text.is_empty() && !placeholder.is_null() {
            words.runs[0].text = text(placeholder).to_string();
            (parts, color) = (&[], self.color(&"muted".into())?);
        }
        for (i, run) in words.runs.iter_mut().enumerate() {
            run.color = color;
            if let Some(part) = parts.get(i) {
                if holds(part.get("url")) {
                    run.color = self.color(&"accent".into())?;
                }
                if holds(part.get("code")) {
                    run.ground = self.color(&"sunken".into())?;
                }
            }
        }
        Ok(words)
    }
}
