use std::borrow::Cow;
use std::collections::BTreeMap;
use std::fmt;
use std::rc::Rc;

use serde::de::{Deserialize, Deserializer, MapAccess, SeqAccess, Visitor};

use crate::core::{Error, fail};
use crate::deep;

pub type Object = BTreeMap<Rc<str>, Value>;

/// Value is what JSON holds. A value that is missing and null are one. Values are never changed in place: the data model replaces each
/// container on the way to a change, so a node may keep what it read, and a clone costs nothing.
#[derive(Clone, Debug, Default)]
pub enum Value {
    #[default]
    Null,
    Bool(bool),
    Number(f64),
    Text(Rc<str>),
    List(Rc<Vec<Value>>),
    Object(Rc<Object>),
}

impl From<&str> for Value {
    fn from(s: &str) -> Value {
        Value::Text(s.into())
    }
}

impl From<Rc<str>> for Value {
    fn from(s: Rc<str>) -> Value {
        Value::Text(s)
    }
}

impl From<f64> for Value {
    fn from(n: f64) -> Value {
        Value::Number(n)
    }
}

impl From<bool> for Value {
    fn from(b: bool) -> Value {
        Value::Bool(b)
    }
}

impl From<Vec<Value>> for Value {
    fn from(l: Vec<Value>) -> Value {
        Value::List(Rc::new(l))
    }
}

impl From<Object> for Value {
    fn from(o: Object) -> Value {
        Value::Object(Rc::new(o))
    }
}

impl<const N: usize> From<[(&str, Value); N]> for Value {
    fn from(pairs: [(&str, Value); N]) -> Value {
        pairs.into_iter().map(|(k, v)| (Rc::from(k), v)).collect::<Object>().into()
    }
}

impl Drop for Value {
    fn drop(&mut self) {
        match self {
            Value::List(l) => {
                if let Some(l) = Rc::get_mut(l) {
                    deep(|| l.clear());
                }
            }
            Value::Object(o) => {
                if let Some(o) = Rc::get_mut(o) {
                    deep(|| o.clear());
                }
            }
            _ => {}
        }
    }
}

impl Value {
    pub const NULL: &'static Value = &Value::Null;

    /// parse reads JSON of any depth.
    pub fn parse(json: &str) -> Result<Value, serde_json::Error> {
        let mut d = serde_json::Deserializer::from_str(json);
        d.disable_recursion_limit();
        let v = Value::deserialize(&mut d)?;
        d.end()?;
        Ok(v)
    }

    pub fn is_null(&self) -> bool {
        matches!(self, Value::Null)
    }

    pub fn as_text(&self) -> Option<&Rc<str>> {
        if let Value::Text(s) = self { Some(s) } else { None }
    }

    pub fn as_number(&self) -> Option<f64> {
        if let Value::Number(n) = self { Some(*n) } else { None }
    }

    pub fn as_list(&self) -> Option<&Rc<Vec<Value>>> {
        if let Value::List(l) = self { Some(l) } else { None }
    }

    pub fn as_object(&self) -> Option<&Rc<Object>> {
        if let Value::Object(o) = self { Some(o) } else { None }
    }

    /// get gives a property of an object, or null.
    pub fn get(&self, key: &str) -> &Value {
        self.as_object().and_then(|o| o.get(key)).unwrap_or(Value::NULL)
    }

    /// word gives a property that is a text, or the empty text.
    pub fn word(&self, key: &str) -> &str {
        self.get(key).as_text().map_or("", |s| s)
    }

    /// truth is the DynamicBoolean coercion of the protocol.
    pub(crate) fn truth(&self) -> bool {
        match self {
            Value::Bool(b) => *b,
            Value::Text(s) => s.eq_ignore_ascii_case("true"),
            Value::Number(n) => *n != 0.0 && !n.is_nan(),
            Value::Object(_) => matches!(self.get("valid"), Value::Bool(true)),
            _ => false,
        }
    }
}

impl PartialEq for Value {
    fn eq(&self, other: &Value) -> bool {
        match (self, other) {
            (Value::Null, Value::Null) => true,
            (Value::Bool(a), Value::Bool(b)) => a == b,
            (Value::Number(a), Value::Number(b)) => a == b,
            (Value::Text(a), Value::Text(b)) => a == b,
            (Value::List(a), Value::List(b)) => Rc::ptr_eq(a, b) || deep(|| a == b),
            (Value::Object(a), Value::Object(b)) => Rc::ptr_eq(a, b) || deep(|| same(a, b, &Value::Null)),
            _ => false,
        }
    }
}

/// same compares two objects, where a key that holds nothing is as good as missing.
pub(crate) fn same<V: PartialEq>(a: &BTreeMap<Rc<str>, V>, b: &BTreeMap<Rc<str>, V>, nothing: &V) -> bool {
    a.iter().all(|(k, v)| v == b.get(k).unwrap_or(nothing)) && b.iter().all(|(k, v)| v == nothing || a.contains_key(k))
}

struct Reader;

impl<'de> Visitor<'de> for Reader {
    type Value = Value;

    fn expecting(&self, f: &mut fmt::Formatter) -> fmt::Result {
        f.write_str("a JSON value")
    }

    fn visit_unit<E>(self) -> Result<Value, E> {
        Ok(Value::Null)
    }

    fn visit_bool<E>(self, b: bool) -> Result<Value, E> {
        Ok(b.into())
    }

    fn visit_f64<E>(self, n: f64) -> Result<Value, E> {
        Ok(n.into())
    }

    fn visit_i64<E>(self, n: i64) -> Result<Value, E> {
        Ok((n as f64).into())
    }

    fn visit_u64<E>(self, n: u64) -> Result<Value, E> {
        Ok((n as f64).into())
    }

    fn visit_str<E>(self, s: &str) -> Result<Value, E> {
        Ok(s.into())
    }

    fn visit_seq<A: SeqAccess<'de>>(self, mut seq: A) -> Result<Value, A::Error> {
        let mut out = Vec::new();
        while let Some(v) = seq.next_element()? {
            out.push(v);
        }
        Ok(out.into())
    }

    fn visit_map<A: MapAccess<'de>>(self, mut map: A) -> Result<Value, A::Error> {
        let mut out = Object::new();
        while let Some((k, v)) = map.next_entry::<String, Value>()? {
            out.insert(k.into(), v);
        }
        Ok(out.into())
    }
}

impl<'de> Deserialize<'de> for Value {
    fn deserialize<D: Deserializer<'de>>(d: D) -> Result<Value, D::Error> {
        deep(|| d.deserialize_any(Reader))
    }
}

fn tokens(path: &str) -> Result<Vec<Cow<'_, str>>, Error> {
    let mut out = Vec::new();
    for t in path.split('/').filter(|t| !t.is_empty()) {
        let t = if t.contains('~') { Cow::Owned(t.replace("~1", "/").replace("~0", "~")) } else { Cow::Borrowed(t) };
        if matches!(&*t, "__proto__" | "constructor" | "prototype") {
            return Err(fail("DATA_ERROR", format!("forbidden path segment '{t}' in '{path}'")));
        }
        out.push(t);
    }
    Ok(out)
}

const MAX_INDEX: usize = 10000;

/// index reads an array index as JSON Pointer writes it: no sign and no leading zero.
pub(crate) fn index(t: &str) -> Option<usize> {
    let digits = !t.is_empty() && t.bytes().all(|b| b.is_ascii_digit());
    if digits && (t.len() == 1 || !t.starts_with('0')) { t.parse().ok() } else { None }
}

pub(crate) fn read(root: &Value, path: &str) -> Value {
    let Ok(tokens) = tokens(path) else { return Value::Null };
    let mut at = root;
    for t in &tokens {
        let next = match at {
            Value::Object(o) => o.get(&**t),
            Value::List(l) => index(t).and_then(|i| l.get(i)),
            _ => None,
        };
        let Some(next) = next else { return Value::Null };
        at = next;
    }
    at.clone()
}

/// write gives the data with v at the path; null removes a key and empties an array slot.
pub(crate) fn write(root: &Value, path: &str, v: Value) -> Result<Value, Error> {
    let tokens = tokens(path)?;
    if tokens.is_empty() {
        return Ok(if v.is_null() { Object::new().into() } else { v });
    }
    if v.is_null() && read(root, path).is_null() {
        return Ok(root.clone());
    }
    put(root, &tokens, v, path)
}

fn put(at: &Value, tokens: &[Cow<'_, str>], v: Value, path: &str) -> Result<Value, Error> {
    let [t, rest @ ..] = tokens else { return Ok(v) };
    let empty = if index(t).is_some() { Value::from(Vec::new()) } else { Object::new().into() };
    match if at.is_null() { &empty } else { at } {
        Value::Object(o) => {
            let next = deep(|| put(o.get(&**t).unwrap_or(&Value::Null), rest, v, path))?;
            let mut out = Object::clone(o);
            if next.is_null() && rest.is_empty() {
                out.remove(&**t);
            } else {
                out.insert(Rc::from(&**t), next);
            }
            Ok(out.into())
        }
        Value::List(l) => {
            let wrong = || fail("DATA_ERROR", format!("'{t}' is no array index in '{path}'"));
            let i = index(t).filter(|i| *i <= MAX_INDEX).ok_or_else(wrong)?;
            let next = deep(|| put(l.get(i).unwrap_or(&Value::Null), rest, v, path))?;
            let mut out = Vec::clone(l);
            out.resize(l.len().max(i + 1), Value::Null);
            out[i] = next;
            Ok(out.into())
        }
        _ => Err(fail("DATA_ERROR", format!("'{path}' goes through a value that holds nothing"))),
    }
}

/// join gives the absolute path of one that a component at base names.
pub(crate) fn join(base: &str, path: &str) -> Rc<str> {
    if path.starts_with('/') {
        path.into()
    } else if base.ends_with('/') {
        format!("{base}{path}").into()
    } else {
        format!("{base}/{path}").into()
    }
}
