use std::collections::{HashMap, HashSet};
use std::fmt;
use std::rc::Rc;

use crate::check::Rulebook;
use crate::value::{Object, Value};
use serde::de::{Deserialize, Deserializer, MapAccess, SeqAccess, Visitor};

/// Kind says what the protocol does with a property.
#[derive(Clone, Copy, PartialEq, Default, Debug)]
pub(crate) enum Kind {
    /// Taken as it is.
    #[default]
    Static,
    /// A literal, a binding or a function call.
    Dynamic,
    /// An event or a function call that runs when it is invoked.
    Action,
    /// The id of one component.
    Child,
    /// A list of ids or a template.
    Children,
    /// Validation rules.
    Checks,
    /// An object with properties of their own kinds.
    Group,
    /// An array of one kind.
    List,
}

#[derive(Clone, Default, Debug)]
pub(crate) struct Shape {
    pub kind: Kind,
    /// A dynamic value that is read as a boolean.
    pub truth: bool,
    /// A binding or a call that does not say the type of its value.
    bare: bool,
    /// The properties of a group, in the order of the schema.
    pub props: Vec<(Rc<str>, Shape)>,
    /// The other properties of a group.
    pub rest: Option<Box<Shape>>,
    pub item: Option<Box<Shape>>,
}

impl Shape {
    fn of(kind: Kind) -> Shape {
        Shape { kind, ..Shape::default() }
    }

    fn boolean() -> Shape {
        Shape { truth: true, ..Shape::of(Kind::Dynamic) }
    }

    fn group(props: &[(&str, Shape)]) -> Shape {
        Shape { props: props.iter().map(|(k, s)| (Rc::from(*k), s.clone())).collect(), ..Shape::of(Kind::Group) }
    }
}

/// Catalog holds the component types of one A2UI catalog.
#[derive(Debug)]
pub struct Catalog {
    pub id: Rc<str>,
    pub(crate) components: HashMap<String, Shape>,
    /// The argument names of each declared function.
    pub(crate) functions: HashMap<String, HashSet<String>>,
    pub(crate) rules: Rulebook,
}

/// Schema is JSON that keeps the order of its keys: the protocol numbers repeated children in the order of the schema.
#[derive(Debug)]
pub(crate) enum Schema {
    /// A value without parts that is no text.
    Plain(Value),
    Text(String),
    List(Vec<Schema>),
    Object(Vec<(String, Schema)>),
}

const NOTHING: &Schema = &Schema::Plain(Value::Null);

impl Schema {
    pub fn get(&self, key: &str) -> &Schema {
        self.pairs().iter().find(|(k, _)| k == key).map_or(NOTHING, |(_, v)| v)
    }

    pub fn pairs(&self) -> &[(String, Schema)] {
        if let Schema::Object(pairs) = self { pairs } else { &[] }
    }

    pub fn text(&self) -> &str {
        if let Schema::Text(s) = self { s } else { "" }
    }

    pub fn list(&self) -> &[Schema] {
        if let Schema::List(l) = self { l } else { &[] }
    }

    pub fn is_text(&self) -> bool {
        matches!(self, Schema::Text(_))
    }

    pub fn is_list(&self) -> bool {
        matches!(self, Schema::List(_))
    }

    pub fn has(&self, key: &str) -> bool {
        self.pairs().iter().any(|(k, _)| k == key)
    }

    /// is says whether the schema is the given boolean.
    pub fn is(&self, b: bool) -> bool {
        matches!(self, Schema::Plain(Value::Bool(own)) if *own == b)
    }

    /// value gives the JSON without the order of its keys.
    pub fn value(&self) -> Value {
        match self {
            Schema::Plain(v) => v.clone(),
            Schema::Text(s) => (&**s).into(),
            Schema::List(l) => l.iter().map(Schema::value).collect::<Vec<_>>().into(),
            Schema::Object(o) => o.iter().map(|(k, v)| (Rc::from(&**k), v.value())).collect::<Object>().into(),
        }
    }

    pub fn is_object(&self) -> bool {
        matches!(self, Schema::Object(_))
    }
}

struct Reader;

impl<'de> Visitor<'de> for Reader {
    type Value = Schema;

    fn expecting(&self, f: &mut fmt::Formatter) -> fmt::Result {
        f.write_str("a JSON value")
    }

    fn visit_unit<E>(self) -> Result<Schema, E> {
        Ok(Schema::Plain(Value::Null))
    }

    fn visit_bool<E>(self, b: bool) -> Result<Schema, E> {
        Ok(Schema::Plain(b.into()))
    }

    fn visit_f64<E>(self, n: f64) -> Result<Schema, E> {
        Ok(Schema::Plain(n.into()))
    }

    fn visit_i64<E>(self, n: i64) -> Result<Schema, E> {
        Ok(Schema::Plain((n as f64).into()))
    }

    fn visit_u64<E>(self, n: u64) -> Result<Schema, E> {
        Ok(Schema::Plain((n as f64).into()))
    }

    fn visit_str<E>(self, s: &str) -> Result<Schema, E> {
        Ok(Schema::Text(s.into()))
    }

    fn visit_seq<A: SeqAccess<'de>>(self, mut seq: A) -> Result<Schema, A::Error> {
        let mut out = Vec::new();
        while let Some(v) = seq.next_element()? {
            out.push(v);
        }
        Ok(Schema::List(out))
    }

    fn visit_map<A: MapAccess<'de>>(self, mut map: A) -> Result<Schema, A::Error> {
        let mut out: Vec<(String, Schema)> = Vec::new();
        while let Some(k) = map.next_key::<String>()? {
            let v = map.next_value()?;
            match out.iter_mut().find(|(old, _)| *old == k) {
                Some((_, old)) => *old = v,
                None => out.push((k, v)),
            }
        }
        Ok(Schema::Object(out))
    }
}

impl<'de> Deserialize<'de> for Schema {
    fn deserialize<D: Deserializer<'de>>(d: D) -> Result<Schema, D::Error> {
        d.deserialize_any(Reader)
    }
}

impl Catalog {
    /// parse reads a catalog of the official format.
    pub fn parse(data: &str) -> Result<Catalog, String> {
        let root: Schema = serde_json::from_str(data).map_err(|e| format!("a2ui: {e}"))?;
        let id = root.get("catalogId").text();
        if id.is_empty() {
            return Err("a2ui: a catalog needs a catalogId".into());
        }
        let r = SchemaReader { defs: root.get("$defs") };
        let mixin = Shape::group(&[("@accessibility", accessibility()), ("@checks", Shape::of(Kind::Checks))]);
        let component = |(name, schema): &(String, Schema)| {
            let shape = r.shape(schema, &[]);
            (name.clone(), merge(if shape.kind == Kind::Group { shape } else { Shape::of(Kind::Group) }, &mixin))
        };
        let function = |(name, schema): &(String, Schema)| {
            let args = schema.get("properties").get("args").get("properties").pairs();
            (name.clone(), args.iter().map(|(k, _)| k.clone()).collect())
        };
        Ok(Catalog {
            id: id.into(),
            components: root.get("components").pairs().iter().map(component).collect(),
            functions: root.get("functions").pairs().iter().map(function).collect(),
            rules: Rulebook::parse(&root).map_err(|e| format!("a2ui: {e}"))?,
        })
    }
}

fn accessibility() -> Shape {
    let text = Shape::of(Kind::Dynamic);
    Shape::group(&[("label", text.clone()), ("description", text), ("live", Shape::default()), ("hidden", Shape::boolean())])
}

/// common gives the types that every catalog may name.
fn common(name: &str) -> Shape {
    match name {
        "ComponentId" | "Child" => Shape::of(Kind::Child),
        "ChildList" => Shape::of(Kind::Children),
        "Action" => Shape::of(Kind::Action),
        "DynamicValue" | "DynamicString" | "DynamicNumber" | "DynamicStringList" => Shape::of(Kind::Dynamic),
        "DynamicBoolean" => Shape::boolean(),
        "DataBinding" | "FunctionCall" => Shape { bare: true, ..Shape::of(Kind::Dynamic) },
        "AccessibilityAttributes" => accessibility(),
        "Checkable" => Shape::group(&[("@checks", Shape::of(Kind::Checks))]),
        "ComponentCommon" => Shape::group(&[("@accessibility", accessibility())]),
        _ => Shape::default(),
    }
}

struct SchemaReader<'a> {
    defs: &'a Schema,
}

impl SchemaReader<'_> {
    /// shape reads one schema; open holds the local definitions on the way to it, so that a definition inside itself ends.
    fn shape(&self, s: &Schema, open: &[&str]) -> Shape {
        let reference = s.get("$ref").text();
        if !reference.is_empty() {
            let name = reference.rsplit('/').next().unwrap_or(reference);
            if !reference.starts_with('#') {
                return common(name);
            }
            return if open.contains(&name) { Shape::default() } else { self.shape(self.defs.get(name), &[open, &[name]].concat()) };
        }
        let mut out = Shape::default();
        let (rest, items) = (s.get("additionalProperties"), s.get("items"));
        if s.get("properties").is_object() || rest.is_object() {
            out = Shape::of(Kind::Group);
            out.props = s.get("properties").pairs().iter().map(|(k, p)| (Rc::from(&**k), self.shape(p, open))).collect();
            out.rest = rest.is_object().then(|| Box::new(self.shape(rest, open)));
        } else if items.is_object() {
            if items.get("$ref").text().ends_with("/CheckRule") {
                return Shape::of(Kind::Checks);
            }
            out = Shape { item: Some(Box::new(self.shape(items, open))), ..Shape::of(Kind::List) };
        }
        for part in s.get("allOf").list() {
            out = merge(out, &self.shape(part, open));
        }
        for options in [s.get("oneOf").list(), s.get("anyOf").list()] {
            if !options.is_empty() {
                out = merge(out, &self.union(options, open));
            }
        }
        out
    }

    fn union(&self, options: &[Schema], open: &[&str]) -> Shape {
        let given = options.iter().filter(|o| o.get("type").text() != "null");
        let shapes: Vec<(&Schema, Shape)> = given.map(|o| (o, self.shape(o, open))).collect();
        for kind in [Kind::Action, Kind::Dynamic, Kind::Children, Kind::Checks] {
            if shapes.iter().any(|(_, s)| s.kind == kind) {
                return Shape { truth: kind == Kind::Dynamic && booleans(&shapes), ..Shape::of(kind) };
            }
        }
        shapes.iter().fold(Shape::default(), |out, (_, s)| merge(out, s))
    }
}

/// booleans says whether a union of dynamic values can only hold a boolean.
fn booleans(options: &[(&Schema, Shape)]) -> bool {
    let boolean = |(o, s): &(&Schema, Shape)| s.truth || o.get("type").text() == "boolean";
    options.iter().any(boolean) && options.iter().all(|o| boolean(o) || o.1.bare)
}

fn merge(mut a: Shape, b: &Shape) -> Shape {
    if a.kind == Kind::Static {
        return b.clone();
    }
    if a.kind != Kind::Group || b.kind != Kind::Group {
        return a;
    }
    a.rest = a.rest.or_else(|| b.rest.clone());
    for (k, s) in &b.props {
        match a.props.iter_mut().find(|(old, _)| old == k) {
            Some((_, old)) => *old = merge(std::mem::take(old), s),
            None => a.props.push((k.clone(), s.clone())),
        }
    }
    a
}
