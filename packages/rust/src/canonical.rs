use std::fmt::{self, Display, Formatter, Write};

use crate::deep;
use crate::value::Value;

/// A value is written as JSON with sorted keys and the numbers of ECMAScript, so every implementation writes the same bytes.
impl Display for Value {
    fn fmt(&self, f: &mut Formatter) -> fmt::Result {
        match self {
            Value::Null => f.write_str("null"),
            Value::Bool(b) => write!(f, "{b}"),
            Value::Number(n) => f.write_str(&number(*n)),
            Value::Text(s) => quote(f, s),
            Value::List(l) => {
                f.write_char('[')?;
                for (i, v) in l.iter().enumerate() {
                    f.write_str(if i > 0 { "," } else { "" })?;
                    deep(|| v.fmt(f))?;
                }
                f.write_char(']')
            }
            Value::Object(o) => {
                f.write_char('{')?;
                for (i, (k, v)) in o.iter().enumerate() {
                    f.write_str(if i > 0 { "," } else { "" })?;
                    quote(f, k)?;
                    f.write_char(':')?;
                    deep(|| v.fmt(f))?;
                }
                f.write_char('}')
            }
        }
    }
}

/// quote escapes only what JSON must escape, as ECMAScript does.
fn quote(f: &mut Formatter, s: &str) -> fmt::Result {
    f.write_char('"')?;
    for c in s.chars() {
        match c {
            '"' | '\\' => write!(f, "\\{c}")?,
            '\n' => f.write_str("\\n")?,
            '\r' => f.write_str("\\r")?,
            '\t' => f.write_str("\\t")?,
            '\u{8}' => f.write_str("\\b")?,
            '\u{c}' => f.write_str("\\f")?,
            c if c < ' ' => write!(f, "\\u{:04x}", c as u32)?,
            c => f.write_char(c)?,
        }
    }
    f.write_char('"')
}

/// number writes a number as ECMAScript does.
pub fn number(n: f64) -> String {
    if n == 0.0 {
        return "0".into();
    }
    if !n.is_finite() {
        return "null".into();
    }
    if (1e-6..1e21).contains(&n.abs()) {
        return n.to_string();
    }
    let s = format!("{n:e}");
    if s.contains("e-") { s } else { s.replace('e', "e+") }
}
