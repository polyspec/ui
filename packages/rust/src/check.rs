//! A catalog says what a component may hold. The rules are the ones of the official core, which reads a part of JSON Schema.

use std::collections::{BTreeMap, HashMap, HashSet};
use std::rc::Rc;

use crate::catalog::{Catalog, Schema};
use crate::core::{Error, fail};
use crate::value::{Object, Value, index};
use crate::{deep, xid};

#[derive(Clone, Copy, PartialEq, Default, Debug)]
enum Kind {
    #[default]
    Anything,
    /// A reference to nothing.
    Never,
    /// A string.
    Word,
    Number,
    /// What ECMAScript turns into a number.
    Numeric,
    Boolean,
    Array,
    /// An object, or any other properties when it is open.
    Record,
    /// One of some values.
    One,
    /// At least one of some rules, or exactly one.
    Either,
    /// All of some rules.
    Every,
}

/// Rule is one schema. Rules name each other by their number, since a schema may hold itself.
#[derive(Clone, Debug)]
struct Rule {
    kind: Kind,
    /// A string without space inside.
    uri: bool,
    /// A number without a fraction.
    whole: bool,
    // The least and the most of a number, a length or a count.
    low: f64,
    high: f64,
    above: f64,
    below: f64,
    unique: bool,
    /// No other properties.
    closed: bool,
    exactly: bool,
    item: usize,
    values: Vec<Value>,
    options: Vec<usize>,
    props: BTreeMap<Rc<str>, usize>,
    needs: Vec<Rc<str>>,
    /// At least one of these groups of properties.
    needs_one: Vec<Vec<Rc<str>>>,
    /// The keys are identifiers.
    names: bool,
    /// The value of a missing argument.
    fill: Value,
    /// A rule that must not hold.
    not: Option<usize>,
}

impl Rule {
    fn new(kind: Kind) -> Rule {
        Rule {
            kind,
            uri: false,
            whole: false,
            low: f64::NEG_INFINITY,
            high: f64::INFINITY,
            above: f64::NEG_INFINITY,
            below: f64::INFINITY,
            unique: false,
            closed: false,
            exactly: false,
            item: 0,
            values: Vec::new(),
            options: Vec::new(),
            props: BTreeMap::new(),
            needs: Vec::new(),
            needs_one: Vec::new(),
            names: false,
            fill: Value::Null,
            not: None,
        }
    }

    fn record(props: &[(&str, usize)]) -> Rule {
        Rule { props: props.iter().map(|(k, id)| (Rc::from(*k), *id)).collect(), ..Rule::new(Kind::Record) }
    }

    fn shut(self) -> Rule {
        Rule { closed: true, ..self }
    }

    fn needing(self, names: &[&str]) -> Rule {
        Rule { needs: names.iter().map(|k| Rc::from(*k)).collect(), ..self }
    }

    fn needing_one(self, names: &[&str]) -> Rule {
        Rule { needs_one: names.iter().map(|k| vec![Rc::from(*k)]).collect(), ..self }
    }

    fn list(item: usize) -> Rule {
        Rule { item, ..Rule::new(Kind::Array) }
    }

    fn texts(list: &[&str]) -> Rule {
        Rule { values: list.iter().map(|w| (*w).into()).collect(), ..Rule::new(Kind::One) }
    }

    /// keep takes the required properties that are declared.
    fn keep(&mut self, mut names: Vec<Rc<str>>) {
        names.retain(|k| self.props.contains_key(k));
        names.sort();
        self.needs = names;
    }
}

/// Rulebook holds the rules of one catalog. The first one takes anything.
#[derive(Debug, Default)]
pub(crate) struct Rulebook {
    list: Vec<Rule>,
    common: HashMap<&'static str, usize>,
    components: HashMap<String, usize>,
    /// The arguments of each function.
    calls: HashMap<String, usize>,
    agent_only: HashSet<String>,
    /// Only in an action of a person.
    by_hand: HashSet<String>,
}

/// Maker reads the schemas of a catalog into its rules.
struct Maker<'a> {
    book: Rulebook,
    root: &'a Schema,
    refs: HashMap<String, usize>,
    /// Why the catalog cannot be read.
    wrong: Option<String>,
}

/// Part is a piece of an object that several schemas make together.
enum Part<'a> {
    Schema(&'a Schema),
    /// The properties of a shared type.
    Shared(Vec<(Rc<str>, usize)>),
}

impl Rulebook {
    fn add(&mut self, r: Rule) -> usize {
        self.list.push(r);
        self.list.len() - 1
    }

    fn union(&mut self, options: &[usize]) -> usize {
        self.add(Rule { options: options.to_vec(), ..Rule::new(Kind::Either) })
    }

    /// shared holds the types that every catalog may name.
    fn shared() -> Rulebook {
        let mut b = Rulebook::default();
        let free = b.add(Rule::new(Kind::Anything));
        let (text, num, flag) = (b.add(Rule::new(Kind::Word)), b.add(Rule::new(Kind::Number)), b.add(Rule::new(Kind::Boolean)));
        let open = b.add(Rule::new(Kind::Record));
        let binding = b.add(Rule::record(&[("path", text), ("@path", text)]).needing_one(&["@path", "path"]));
        let returns = b.add(Rule::texts(&["string", "number", "boolean", "array", "object", "any", "void"]));
        let call = [("call", text), ("@call", text), ("args", open), ("returnType", returns), ("catalogId", text)];
        let call = b.add(Rule::record(&call).shut().needing_one(&["@call", "call"]));
        let dynamic = b.add(Rule::new(Kind::Record).needing_one(&["@path", "path", "@call", "call"]));
        let literal = b.add(Rule { not: Some(dynamic), ..Rule::new(Kind::Record) });
        let ids = b.add(Rule::list(text));
        let template = b.add(Rule::record(&[("componentId", text), ("path", text)]).needing(&["componentId", "path"]));
        let dynamic_text = b.union(&[text, binding, call]);
        let dynamic_flag = b.union(&[flag, binding, call]);
        let dynamic_number = b.union(&[num, binding, call]);
        let live = b.add(Rule::texts(&["off", "polite", "assertive"]));
        let about = [("label", dynamic_text), ("description", dynamic_text), ("live", live), ("hidden", dynamic_flag)];
        let about = b.add(Rule::record(&about));
        let condition = b.union(&[flag, binding, call]);
        let check = b.add(Rule::record(&[("condition", condition), ("message", text)]).needing(&["condition"]));
        let checks = b.add(Rule::list(check));
        let event = Rule::record(&[("name", text), ("userMessage", dynamic_text), ("context", open)]);
        let event = b.add(event.shut().needing(&["name"]));
        let extensions = b.add(Rule { names: true, ..Rule::new(Kind::Record) });
        let any_list = b.add(Rule::list(free));
        let event = b.add(Rule::record(&[("event", event)]).shut().needing(&["event"]));
        let local = b.add(Rule::record(&[("functionCall", call)]).shut().needing(&["functionCall"]));
        let numeric = b.add(Rule::new(Kind::Numeric));
        let offset = b.union(&[binding, call, numeric]);
        b.common = HashMap::from([
            ("ComponentId", text),
            ("Child", text),
            ("CallId", text),
            ("DataBinding", binding),
            ("FunctionCall", call),
            ("DynamicString", dynamic_text),
            ("DynamicBoolean", dynamic_flag),
            ("DynamicNumber", dynamic_number),
            ("DynamicStringList", b.union(&[ids, binding, call])),
            ("DynamicValue", b.union(&[text, num, flag, any_list, binding, call, literal])),
            ("AccessibilityAttributes", about),
            ("Extensions", extensions),
            ("ChildList", b.union(&[ids, template])),
            ("CheckRule", check),
            ("Checkable", b.add(Rule::record(&[("checks", checks), ("@checks", checks)]))),
            ("Action", b.union(&[event, local])),
            ("@metadata", b.add(Rule::record(&[("extensions", extensions)]).shut())),
            ("@checks", checks),
            ("@index", b.add(Rule::record(&[("offset", offset)]))),
        ]);
        b
    }

    /// parse reads the rules of a catalog.
    pub fn parse(root: &Schema) -> Result<Rulebook, String> {
        let mut m = Maker { book: Rulebook::shared(), root, refs: HashMap::new(), wrong: None };
        let allowed = |union: &str, prefix: &str| {
            let union = root.get("$defs").get(union).get("oneOf");
            let names = union.list().iter().filter_map(|o| o.get("$ref").text().strip_prefix(prefix)).map(unescape);
            union.is_list().then(|| names.collect::<HashSet<_>>())
        };
        let known = allowed("anyComponent", "#/components/");
        for (name, s) in root.get("components").pairs() {
            if known.as_ref().is_none_or(|k| k.contains(name)) {
                let id = m.component(s);
                m.book.components.insert(name.clone(), id);
            }
        }
        let known = allowed("anyFunction", "#/functions/");
        for (name, f) in root.get("functions").pairs() {
            if f.is_object() && known.as_ref().is_none_or(|k| k.contains(name)) {
                let id = m.arguments(f);
                m.book.calls.insert(name.clone(), id);
                if f.get("allowedCallers").text() == "agentOnly" {
                    m.book.agent_only.insert(name.clone());
                }
                if f.get("requiresUserActivation").is(true) {
                    m.book.by_hand.insert(name.clone());
                }
            }
        }
        m.wrong.map_or(Ok(m.book), Err)
    }

    /// messages holds the rule of each message, in the same form as the ones of a catalog.
    pub fn messages() -> Rulebook {
        let mut b = Rulebook::shared();
        let (text, flag) = (b.common["ComponentId"], b.add(Rule::new(Kind::Boolean)));
        let (open, metadata) = (b.add(Rule::new(Kind::Record)), b.common["@metadata"]);
        let surface = b.add(Rule::texts(&["Surface"]));
        let surface = b.add(Rule::record(&[("component", surface)]).needing(&["component"]));
        let component = Rule::record(&[("id", text), ("component", text)]).needing(&["component", "id"]);
        let component = b.add(Rule { not: Some(surface), ..component });
        let some = b.add(Rule { low: 1.0, ..Rule::list(component) });
        let mut message = |name: &str, props: &[(&str, usize)], needs: &[&str]| {
            let body = [props, &[("surfaceId", text)]].concat();
            let body = b.add(Rule::record(&body).shut().needing(&[needs, &["surfaceId"]].concat()));
            let id = b.add(Rule::record(&[("version", text), (name, body)]).shut());
            b.calls.insert(name.into(), id);
        };
        let create = [("catalogId", text), ("sendDataModel", flag), ("components", some), ("dataModel", open), ("metadata", metadata)];
        message("createSurface", &[&create[..], &[("theme", 0)]].concat(), &[]);
        message("updateComponents", &[("components", some)], &["components"]);
        message("updateDataModel", &[("path", text), ("value", 0)], &[]);
        message("deleteSurface", &[], &[]);
        b
    }

    /// message says how a message breaks its form.
    pub fn message(&self, name: &str, m: &Value) -> Result<(), String> {
        self.breaks(self.calls[name], m, "")
    }

    /// index checks the arguments of the function @index.
    pub fn index(&self, args: &Value) -> Result<(), String> {
        self.breaks(self.common["@index"], args, "/args")
    }

    /// given checks and completes the resolved arguments of a function.
    pub fn given(&self, name: &str, acting: bool, args: Value) -> Result<Value, String> {
        let Some(id) = self.calls.get(name) else { return Ok(args) };
        if self.by_hand.contains(name) && !acting {
            return Err("it runs only in an action of a person".into());
        }
        let args = self.ready(*id, &args);
        self.breaks(*id, &args, "/args").map(|()| args)
    }

    /// breaks says how a value breaks a rule.
    fn breaks(&self, id: usize, v: &Value, at: &str) -> Result<(), String> {
        let r = &self.list[id];
        if r.not.is_some_and(|not| self.breaks(not, v, at).is_ok()) {
            return Err(format!("{} is not allowed", place(at)));
        }
        let wrong = |why: &str| Err(format!("{} {why}", place(at)));
        let type_is = |why: &str| Err(format!("{} {why}, it is {}", place(at), got(v)));
        let size = |n: usize| (n as f64) < r.low || (n as f64) > r.high;
        match (r.kind, v) {
            (Kind::Anything, _) | (Kind::Boolean, Value::Bool(_)) => Ok(()),
            (Kind::Never, _) => wrong("has a type that its catalog does not hold"),
            (Kind::Word, Value::Text(s)) => {
                let t = s.trim_matches(blank);
                if size(s.encode_utf16().count()) {
                    wrong("has a wrong length")
                } else if r.uri && (t.is_empty() || t.contains(blank)) {
                    wrong("is no address")
                } else {
                    Ok(())
                }
            }
            (Kind::Word, _) => type_is("is no text"),
            (Kind::Number, Value::Number(n)) => {
                let out = *n < r.low || *n > r.high || *n <= r.above || *n >= r.below || r.whole && *n != n.trunc();
                if out { wrong("is out of range") } else { Ok(()) }
            }
            (Kind::Numeric, _) if to_number(v).is_some() => Ok(()),
            (Kind::Number | Kind::Numeric, _) => type_is("is no number"),
            (Kind::Boolean, _) => type_is("is neither true nor false"),
            (Kind::Array, Value::List(l)) => {
                for (i, w) in l.iter().enumerate() {
                    deep(|| self.breaks(r.item, w, &format!("{at}/{i}")))?;
                }
                let unique = !r.unique || l.iter().map(Value::to_string).collect::<HashSet<_>>().len() == l.len();
                if size(l.len()) || !unique { wrong("has a wrong number of items") } else { Ok(()) }
            }
            (Kind::Array, _) => type_is("is no list"),
            (Kind::Record, Value::Object(o)) => self.object(r, o, at),
            (Kind::Record, _) => type_is("is no object"),
            (Kind::One, Value::List(_) | Value::Object(_)) => wrong("is none of the allowed values"),
            (Kind::One, _) => {
                if r.values.contains(v) {
                    Ok(())
                } else {
                    wrong("is none of the allowed values")
                }
            }
            (Kind::Either, _) => match r.options.iter().filter(|o| deep(|| self.breaks(**o, v, at)).is_ok()).count() {
                0 => type_is("has a wrong type"),
                n if r.exactly && n > 1 => type_is("has a wrong type"),
                _ => Ok(()),
            },
            (Kind::Every, _) => r.options.iter().try_for_each(|o| deep(|| self.breaks(*o, v, at))),
        }
    }

    fn object(&self, r: &Rule, o: &Object, at: &str) -> Result<(), String> {
        for (k, v) in o {
            let at = format!("{at}/{k}");
            if r.names && !identifier(k) {
                return Err(format!("{} is no identifier", place(&at)));
            }
            match r.props.get(k) {
                Some(id) => deep(|| self.breaks(*id, v, &at))?,
                None if r.closed => return Err(format!("{} is not known", place(&at))),
                None => {}
            }
        }
        if let Some(k) = r.needs.iter().find(|k| !o.contains_key(*k)) {
            return Err(format!("{} is missing", place(&format!("{at}/{k}"))));
        }
        if r.needs_one.is_empty() || r.needs_one.iter().any(|group| group.iter().all(|k| o.contains_key(k))) {
            return Ok(());
        }
        Err(format!("{} misses a property", place(at)))
    }

    /// ready gives the arguments that a function gets: nothing is missing that its schema fills in, and a boolean is one.
    fn ready(&self, mut id: usize, v: &Value) -> Value {
        while let (Kind::Every, [only]) = (self.list[id].kind, &self.list[id].options[..]) {
            id = *only;
        }
        let r = &self.list[id];
        if id == self.common["DynamicBoolean"] {
            return v.truth().into();
        }
        match (r.kind, v) {
            (Kind::Array, Value::List(l)) => l.iter().map(|w| deep(|| self.ready(r.item, w))).collect::<Vec<_>>().into(),
            (Kind::Record, Value::Object(o)) => {
                let one =
                    |(k, w): (&Rc<str>, &Value)| (k.clone(), r.props.get(k).map_or_else(|| w.clone(), |at| deep(|| self.ready(*at, w))));
                let mut out: Object = o.iter().map(one).filter(|(_, w)| !w.is_null()).collect();
                for (k, at) in r.props.iter().filter(|(_, at)| !self.list[**at].fill.is_null()) {
                    out.entry(k.clone()).or_insert_with(|| self.list[*at].fill.clone());
                }
                out.into()
            }
            _ => v.clone(),
        }
    }
}

fn unescape(t: &str) -> String {
    t.replace("~1", "/").replace("~0", "~")
}

fn texts(s: &Schema) -> Vec<Rc<str>> {
    s.list().iter().filter(|s| s.is_text()).map(|s| s.text().into()).collect()
}

fn shut(s: &Schema) -> bool {
    s.get("additionalProperties").is(false) || s.get("unevaluatedProperties").is(false)
}

fn open(s: &Schema) -> bool {
    ["additionalProperties", "unevaluatedProperties"].iter().any(|key| s.get(key).is(true) || s.get(key).is_object())
}

fn objects(s: &Schema) -> Vec<&Schema> {
    s.list().iter().filter(|o| o.is_object()).collect()
}

impl<'a> Maker<'a> {
    /// at follows a reference inside of the catalog.
    fn at(&self, reference: &str) -> Option<&'a Schema> {
        let mut s = self.root;
        for t in reference.strip_prefix("#/")?.split('/') {
            s = if s.is_list() { s.list().get(index(t)?)? } else { s.get(&unescape(t)) };
        }
        s.is_object().then_some(s)
    }

    /// shared gives the rule of a type that every catalog may name.
    fn shared(&self, reference: &str) -> Option<usize> {
        let (_, name) = reference.split_once("#/$defs/")?;
        self.book.common.get(name).copied().filter(|_| !name.starts_with('@'))
    }

    /// schema reads one schema and gives the number of its rule.
    fn schema(&mut self, s: &'a Schema) -> usize {
        if !s.is_object() {
            return 0;
        }
        let reference = s.get("$ref").text();
        if let Some(id) = self.shared(reference) {
            return id;
        }
        if reference.starts_with("#/") {
            if let Some(id) = self.refs.get(reference) {
                return *id;
            }
            let id = self.book.add(Rule::new(Kind::Never));
            self.refs.insert(reference.into(), id);
            if let Some(target) = self.at(reference) {
                let target = self.schema(target);
                self.book.list[id] = Rule { options: vec![target], ..Rule::new(Kind::Every) };
            }
            return id;
        }
        for key in ["oneOf", "anyOf"] {
            let options = objects(s.get(key));
            if !options.is_empty() {
                let options = options.into_iter().map(|o| self.schema(o)).collect();
                return self.book.add(Rule { exactly: key == "oneOf", options, ..Rule::new(Kind::Either) });
            }
        }
        let all = objects(s.get("allOf"));
        let mut r = if s.has("const") {
            Rule { values: vec![s.get("const").value()], ..Rule::new(Kind::One) }
        } else if !all.is_empty() {
            self.all(s, all)
        } else if !s.get("enum").list().is_empty() {
            Rule { values: s.get("enum").list().iter().map(Schema::value).collect(), ..Rule::new(Kind::One) }
        } else {
            self.typed(s)
        };
        if s.get("not").is_object() {
            r.not = Some(self.schema(s.get("not")));
        }
        r.fill = s.get("default").value();
        self.book.add(r)
    }

    fn typed(&mut self, s: &'a Schema) -> Rule {
        if let Some(key) = ["pattern", "patternProperties", "multipleOf"].iter().find(|key| s.has(key)) {
            self.wrong = Some(format!("the schema keyword '{key}' is not supported"));
        }
        let limit = |r: Rule, low: &str, high: &str| {
            let number = |key: &str, or: f64| s.get(key).value().as_number().unwrap_or(or);
            Rule { low: number(low, f64::NEG_INFINITY), high: number(high, f64::INFINITY), ..r }
        };
        match s.get("type").text() {
            "string" => limit(Rule { uri: s.get("format").text() == "uri", ..Rule::new(Kind::Word) }, "minLength", "maxLength"),
            kind @ ("integer" | "number") => {
                let r = limit(Rule::new(Kind::Number), "exclusiveMinimum", "exclusiveMaximum");
                limit(Rule { whole: kind == "integer", above: r.low, below: r.high, ..r }, "minimum", "maximum")
            }
            "boolean" => Rule::new(Kind::Boolean),
            "array" => {
                limit(Rule { unique: s.get("uniqueItems").is(true), ..Rule::list(self.schema(s.get("items"))) }, "minItems", "maxItems")
            }
            "object" => {
                let mut r = Rule::new(Kind::Record);
                if s.get("properties").is_object() {
                    self.properties(&mut r, s);
                    r.closed = shut(s);
                    r.keep(texts(s.get("required")));
                }
                r
            }
            _ => Rule::new(Kind::Anything),
        }
    }

    fn properties(&mut self, r: &mut Rule, s: &'a Schema) {
        for (k, p) in s.get("properties").pairs() {
            let id = self.schema(p);
            r.props.insert(Rc::from(&**k), id);
        }
    }

    /// parts gives the pieces in the order in which a later one counts: the shared types, the references, the inline schemas, the
    /// schema itself.
    fn parts(&self, s: &'a Schema, seen: &mut HashSet<&'a str>, signs: bool) -> Vec<Part<'a>> {
        let (mut mixins, mut local, mut inline) = (Vec::new(), Vec::new(), Vec::new());
        let mut mix = |mut props: Vec<(Rc<str>, usize)>| {
            props.retain(|(k, _)| signs || !k.starts_with('@'));
            mixins.push(Part::Shared(props));
        };
        for sub in objects(s.get("allOf")) {
            let reference = sub.get("$ref").text();
            if reference.is_empty() {
                inline.extend(self.parts(sub, seen, signs));
            } else if reference.starts_with("#/") {
                if let Some(target) = self.at(reference).filter(|_| seen.insert(reference)) {
                    local.extend(self.parts(target, seen, signs));
                }
            } else if reference.ends_with("/ComponentCommon") {
                let about = self.book.common["AccessibilityAttributes"];
                let metadata = self.book.common["@metadata"];
                mix(vec![("accessibility".into(), about), ("@accessibility".into(), about), ("@metadata".into(), metadata)]);
            } else if let Some(id) = self.shared(reference) {
                let r = &self.book.list[id];
                if r.kind == Kind::Record && r.needs_one.is_empty() {
                    mix(r.props.iter().map(|(k, id)| (k.clone(), *id)).collect());
                }
            }
        }
        mixins.extend(local);
        mixins.extend(inline);
        if s.get("properties").is_object() {
            mixins.push(Part::Schema(s));
        }
        mixins
    }

    fn join(&mut self, parts: &[Part<'a>]) -> (Rule, Vec<Rc<str>>) {
        let (mut r, mut names) = (Rule::new(Kind::Record), Vec::new());
        for p in parts {
            match p {
                Part::Shared(props) => r.props.extend(props.iter().cloned()),
                Part::Schema(s) => {
                    self.properties(&mut r, s);
                    names.extend(texts(s.get("required")));
                }
            }
        }
        (r, names)
    }

    fn all(&mut self, s: &'a Schema, all: Vec<&'a Schema>) -> Rule {
        let parts = self.parts(s, &mut HashSet::new(), false);
        if parts.is_empty() {
            return Rule { options: all.into_iter().map(|o| self.schema(o)).collect(), ..Rule::new(Kind::Every) };
        }
        let (mut r, mut names) = self.join(&parts);
        r.closed = shut(s) || parts.iter().any(|p| matches!(p, Part::Schema(s) if shut(s)));
        names.extend(texts(s.get("required")));
        r.keep(names);
        r
    }

    fn component(&mut self, s: &'a Schema) -> usize {
        let parts = self.parts(s, &mut HashSet::new(), true);
        let (mut r, names) = self.join(&parts);
        r.props.retain(|k, _| !matches!(&**k, "id" | "component" | "@catalogId"));
        r.keep(names);
        r.closed = !open(s);
        self.book.add(r)
    }

    /// arguments gives the rule of the arguments of a function.
    fn arguments(&mut self, f: &'a Schema) -> usize {
        let of = |s: &'a Schema| Some(s.get("properties").get("args")).filter(|args| args.is_object());
        let Some(args) = of(f).or_else(|| objects(f.get("allOf")).into_iter().rev().find_map(of)) else {
            return self.book.add(Rule::new(Kind::Record));
        };
        let (mut r, mut names, mut loose) = (Rule::new(Kind::Record), Vec::new(), open(args));
        self.collect(args, &mut HashSet::new(), &mut r, &mut names, &mut loose);
        r.keep(names);
        r.closed = !loose;
        self.book.add(r)
    }

    fn collect(&mut self, s: &'a Schema, seen: &mut HashSet<&'a str>, r: &mut Rule, names: &mut Vec<Rc<str>>, loose: &mut bool) {
        let reference = s.get("$ref").text();
        if !reference.is_empty() {
            match self.at(reference) {
                None => *loose = true,
                Some(target) if seen.insert(reference) => self.collect(target, seen, r, names, loose),
                Some(_) => {}
            }
        }
        for sub in objects(s.get("allOf")) {
            self.collect(sub, seen, r, names, loose);
        }
        let options = s.get("anyOf").list();
        let only = |o: &&Schema| o.pairs().len() == 1 && !texts(o.get("required")).is_empty();
        let groups: Vec<_> = options.iter().filter(only).map(|o| texts(o.get("required"))).collect();
        if !options.is_empty() && groups.len() == options.len() {
            r.needs_one = groups;
        } else {
            *loose |= !options.is_empty();
        }
        *loose |= s.has("oneOf") || open(s);
        self.properties(r, s);
        names.extend(texts(s.get("required")));
    }
}

/// to_number turns a value into a number as ECMAScript does.
pub(crate) fn to_number(v: &Value) -> Option<f64> {
    match v {
        Value::Null => Some(0.0),
        Value::Bool(b) => Some(f64::from(u8::from(*b))),
        Value::Number(n) => Some(*n),
        Value::Text(s) => {
            let t = s.trim_matches(blank);
            if t.is_empty() {
                return Some(0.0);
            }
            if t.contains(|c: char| !c.is_ascii_digit() && !"+-.eE".contains(c)) { None } else { t.parse().ok() }
        }
        Value::List(l) => match &l[..] {
            [] => Some(0.0),
            [Value::Bool(_)] => None,
            [only] => deep(|| to_number(only)),
            _ => None,
        },
        Value::Object(_) => None,
    }
}

/// got names the kind of a value that breaks a rule.
fn got(v: &Value) -> &'static str {
    match v {
        Value::Null => "null",
        Value::Bool(_) => "a boolean",
        Value::Number(_) => "a number",
        Value::Text(_) => "a text",
        Value::List(_) => "a list",
        Value::Object(_) => "an object",
    }
}

fn place(at: &str) -> String {
    if at.is_empty() { "it".into() } else { format!("'{at}'") }
}

/// blank is the space of ECMAScript.
fn blank(c: char) -> bool {
    c == '\u{feff}' || c != '\u{85}' && c.is_whitespace()
}

fn within(ranges: &[(u32, u32)], c: char) -> bool {
    let i = ranges.partition_point(|r| r.1 < c as u32);
    ranges.get(i).is_some_and(|r| r.0 <= c as u32)
}

/// identifier says whether a name is one of UAX #31.
pub(crate) fn identifier(name: &str) -> bool {
    let mut chars = name.chars();
    chars.next().is_some_and(|c| c == '_' || within(xid::START, c)) && chars.all(|c| within(xid::MORE, c))
}

/// pointer says whether a path is a JSON Pointer.
pub(crate) fn pointer(path: &str) -> bool {
    (path.is_empty() || path.starts_with('/')) && path.split('~').skip(1).all(|rest| rest.starts_with(['0', '1']))
}

/// The arguments of a call, as in the official core.
const MAX_ARGS: usize = 1000;

/// Checker checks one component before it changes anything.
pub(crate) struct Checker<'a> {
    pub catalogs: &'a HashMap<Rc<str>, Rc<Catalog>>,
    /// The catalog of the surface.
    pub home: Option<&'a Rc<Catalog>>,
    /// The catalog of the component.
    pub own: &'a Rc<Catalog>,
}

pub(crate) fn invalid(message: impl Into<String>) -> Error {
    fail("VALIDATION_FAILED", message)
}

impl Checker<'_> {
    /// component checks a component against its catalog.
    pub fn component(&self, id: &str, kind: &str, o: &Object) -> Result<(), Error> {
        if !identifier(id) {
            return Err(invalid(format!("the id '{id}' is no identifier")));
        }
        if !identifier(kind) {
            return Err(invalid(format!("the type '{kind}' is no identifier")));
        }
        let named = |why: String| invalid(format!("component '{id}': {why}"));
        let (b, mut props) = (&self.own.rules, o.clone());
        let rule = b.components.get(kind);
        for k in ["id", "component", "@catalogId"] {
            props.remove(k);
        }
        for (key, of) in [("@metadata", "@metadata"), ("@accessibility", "AccessibilityAttributes"), ("@checks", "@checks")] {
            let Some(v) = props.get(key) else { continue };
            let declared = rule.is_some_and(|r| b.list[*r].props.contains_key(key));
            if key == "@checks" && rule.is_some() && !declared {
                return Err(named("it takes no checks".into()));
            }
            if key != "@checks" || rule.is_some() {
                b.breaks(b.common[of], v, &format!("/{key}")).map_err(named)?;
            }
            if !declared {
                props.remove(key);
            }
        }
        if let Some(r) = rule {
            b.breaks(*r, &props.into(), "").map_err(named)?;
        }
        for beyond in [false, true] {
            for (k, v) in o.iter().filter(|(k, _)| !matches!(&***k, "id" | "component" | "@metadata" | "@catalogId")) {
                if reserved(k) && !matches!(&**k, "@accessibility" | "@checks") {
                    return Err(named(format!("'{k}' is reserved by the protocol")));
                }
                self.calls(v, beyond).map_err(|e| Error { message: format!("component '{id}': {}", e.message), ..e })?;
            }
        }
        Ok(())
    }

    /// calls checks the function calls in a value; beyond takes the ones of other catalogs.
    fn calls(&self, v: &Value, beyond: bool) -> Result<(), Error> {
        match v {
            Value::List(l) => l.iter().try_for_each(|w| deep(|| self.calls(w, beyond))),
            Value::Object(o) => {
                if let Some(k) = o.keys().find(|k| reserved(k)) {
                    return Err(invalid(format!("'{k}' is reserved by the protocol")));
                }
                if let Some(name) = v.get("@call").as_text() {
                    self.call(name, o, beyond)?;
                }
                o.values().try_for_each(|w| deep(|| self.calls(w, beyond)))
            }
            _ => Ok(()),
        }
    }

    fn call(&self, name: &str, call: &Object, beyond: bool) -> Result<(), Error> {
        let (named, system) = (call.get("catalogId"), name.starts_with('@'));
        let catalog = match named {
            None => self.home,
            Some(Value::Text(id)) => self.catalogs.get(id),
            Some(_) => return Err(invalid(format!("the call of '{name}' names no catalog"))),
        };
        if system && named.is_some() {
            return Err(invalid(format!("the function '{name}' belongs to no catalog")));
        }
        let here = catalog.is_some_and(|c| Rc::ptr_eq(c, self.own));
        if beyond && (system || here) {
            return Ok(());
        }
        if beyond && catalog.is_none() {
            return Err(fail("CATALOG_NOT_FOUND", format!("the catalog of the function '{name}' is not known")));
        }
        let none = Rc::new(Object::new());
        let args = match call.get("args") {
            None | Some(Value::Null) => &none,
            Some(Value::Object(args)) => args,
            Some(_) => return Err(invalid(format!("the arguments of '{name}' are no object"))),
        };
        if !identifier(name.strip_prefix('@').unwrap_or(name)) {
            return Err(invalid(format!("the function '{name}' is no identifier")));
        }
        if args.len() > MAX_ARGS {
            return Err(invalid(format!("the function '{name}' has too many arguments")));
        }
        if let Some(k) = args.keys().find(|k| !identifier(k)) {
            return Err(invalid(format!("the argument '{k}' is no identifier")));
        }
        let wrong = |why: String| invalid(format!("the function '{name}': {why}"));
        let args = Value::Object(args.clone());
        if name == "@index" {
            return self.own.rules.index(&args).map_err(wrong);
        }
        let Some(catalog) = catalog.filter(|_| !system && (beyond || here)) else { return Ok(()) };
        if catalog.rules.agent_only.contains(name) {
            return Err(invalid(format!("the function '{name}' is only for the agent")));
        }
        match catalog.rules.calls.get(name) {
            Some(r) => catalog.rules.breaks(*r, &args, "/args").map_err(wrong),
            None => Ok(()),
        }
    }
}

/// reserved says whether a key belongs to the protocol.
fn reserved(k: &str) -> bool {
    k.starts_with('@') && !k.starts_with("@@") && k != "@path" && k != "@call"
}
