use std::rc::Rc;

use crate::canonical::number;
use crate::core::{Error, fail};
use crate::expand::{Expander, Piece};
use crate::layout::{Length, Node, Style, Unit, X, Y};
use crate::value::Value;

/// Measure gives the size of the content of a text or a view for a width, and its first baseline. The width is infinite when the content may
/// take all that it wants, and 0 when it must be as narrow as it can. The engine that draws the words measures them.
pub type Measure = Rc<dyn Fn(&Piece, f64) -> (f64, f64, f64)>;

/// The words of a look that move nothing.
const PAINTED: [&str; 20] = [
    "anchor",
    "animation",
    "background",
    "borderColor",
    "borderRadius",
    "borderStyle",
    "borderWidth",
    "boxShadow",
    "color",
    "cursor",
    "divide",
    "fontFamily",
    "fontWeight",
    "opacity",
    "outline",
    "textDecoration",
    "textOverflow",
    "theme",
    "userSelect",
    "whiteSpace",
];

const PADDING: [&str; 4] = ["padding-top", "padding-right", "padding-bottom", "padding-left"];
const INSET: [&str; 4] = ["top", "right", "bottom", "left"];

fn px(value: f64) -> Length {
    Length { unit: Unit::Px, value }
}

fn set(style: &mut Style, word: &str, v: &Value) -> Result<(), Error> {
    let text = match v {
        Value::Text(s) => s.to_string(),
        Value::Number(n) if word == "flex-grow" || word == "flex-shrink" => number(*n),
        Value::Number(n) => format!("{}px", number(*n)),
        _ => return Err(wrong(format!("{word}: {v} is no value of CSS"))),
    };
    style.set(word, &text).map_err(wrong)
}

fn wrong(message: String) -> Error {
    fail("UNKNOWN_LOOK", message)
}

fn kebab(word: &str) -> String {
    word.chars().fold(String::with_capacity(word.len() + 4), |mut out, c| {
        if c.is_ascii_uppercase() {
            out.push('-');
        }
        out.push(c.to_ascii_lowercase());
        out
    })
}

impl Expander {
    /// place gives the boxes of a piece: a node for every piece, in the same order, for layout::compute. Every word goes to the layout as CSS has it.
    pub fn place(&self, p: &Rc<Piece>, measure: &Measure) -> Result<Node, Error> {
        let mut s = Style::default();
        s.position = "relative".into();
        let line = p.css.get("textStyle").and_then(Value::as_text).map_or(0.0, |step| self.line(step));
        let mut content: Option<crate::layout::Measure> = None;
        let own = || -> Option<crate::layout::Measure> {
            let (p, measure) = (p.clone(), measure.clone());
            Some(Rc::new(move |width| measure(&p, width)))
        };
        match &*p.kind {
            "box" => s.display = "flex".into(),
            "text" => {
                content = own();
                (s.min[Y], s.max[X]) = (px(line), Length { unit: Unit::Percent, value: 1.0 });
            }
            "field" => {
                let rows = p.content.get("rows").and_then(Value::as_number).unwrap_or(1.0);
                s.size = [px(40.0), px(line * rows.max(1.0))];
            }
            "icon" => s.shrink = 0.0,
            "view" => content = own(),
            _ => {}
        }
        for (word, v) in &p.css {
            match &**word {
                "textStyle" => {}
                "size" => {
                    set(&mut s, "width", v)?;
                    set(&mut s, "height", v)?;
                }
                "gap" => {
                    set(&mut s, "column-gap", v)?;
                    set(&mut s, "row-gap", v)?;
                }
                "overflow" => {
                    let text = v.as_text().cloned().unwrap_or_default();
                    let (a, b) = text.split_once(' ').unwrap_or((&text, &text));
                    s.overflow = [a.into(), b.into()];
                }
                "padding" | "inset" => {
                    let sides = if &**word == "padding" { PADDING } else { INSET };
                    for (side, v) in sides.iter().zip(v.as_list().map_or(&[][..], |l| l)) {
                        set(&mut s, side, v)?;
                    }
                }
                "gridTemplateColumns" => {
                    let least = v.get("repeat").as_number().unwrap_or(0.0);
                    s.set("grid-template-columns", &format!("repeat(auto-fill,minmax({}px,1fr))", number(least))).map_err(wrong)?;
                }
                "width" if !v.get("share").is_null() => {
                    s.size[X] = Length { unit: Unit::Percent, value: v.get("share").as_number().unwrap_or(0.0) };
                }
                "flexGrow" if !v.get("share").is_null() => {
                    (s.shrink, s.basis, s.min[X]) = (1.0, px(0.0), px(0.0));
                    set(&mut s, "flex-grow", v.get("share"))?;
                }
                word if PAINTED.contains(&word) => {}
                word => set(&mut s, &kebab(word), v)?,
            }
        }
        let children = p.children.iter().map(|c| self.place(c, measure)).collect::<Result<_, _>>()?;
        let mut n = Node::new(s, children);
        n.measure = content;
        Ok(n)
    }
}
