use std::collections::{BTreeMap, HashMap};
use std::rc::Rc;

use crate::catalog::{Catalog, Kind, Shape};
use crate::check::to_number;
use crate::core::{Change, ChangeKind, Component, Core, Error, Surface, Update, fail};
use crate::deep;
use crate::value::{Object, Value, index, join, read, same};

/// State says whether a node can be drawn.
#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub enum State {
    Resolved,
    /// Its component has not arrived.
    Pending,
    /// Its catalog does not know its type.
    UnknownType,
    /// It is inside itself.
    Cyclic,
}

impl State {
    pub fn name(self) -> &'static str {
        match self {
            State::Resolved => "resolved",
            State::Pending => "pending",
            State::UnknownType => "unknown-type",
            State::Cyclic => "cyclic",
        }
    }
}

/// NodeId names a node. It is never given to another one.
#[derive(Clone, Copy, PartialEq, Eq, Hash, PartialOrd, Ord, Debug)]
pub struct NodeId(u64);

/// Binding is the value of a dynamic property. A writable one has the absolute path that Core::write stores at.
#[derive(Clone, PartialEq, Debug, Default)]
pub struct Binding {
    pub value: Value,
    pub path: Option<Rc<str>>,
}

/// Action is a property that Core::invoke runs.
#[derive(Clone, PartialEq, Debug)]
pub struct Action {
    pub(crate) node: NodeId,
    pub(crate) raw: Rc<Object>,
}

pub type Props = BTreeMap<Rc<str>, Prop>;

/// Prop is a property of a node: what the protocol resolves, or plain JSON, also inside lists and objects.
#[derive(Clone, PartialEq, Debug)]
pub enum Prop {
    Plain(Value),
    Binding(Binding),
    Action(Action),
    Node(NodeId),
    List(Vec<Prop>),
    Group(Group),
}

/// Group is an object of properties. A key that holds nothing is as good as missing.
#[derive(Clone, Debug, Default)]
pub struct Group(pub Props);

impl PartialEq for Group {
    fn eq(&self, other: &Group) -> bool {
        same(&self.0, &other.0, &Prop::Plain(Value::Null))
    }
}

/// Node is one place of the tree. It keeps its id while its component, its type and its place stay.
pub struct Node {
    pub id: NodeId,
    /// The id of its component.
    pub component: Rc<str>,
    pub kind: Rc<str>,
    /// The data path that its relative paths start from.
    pub path: Rc<str>,
    pub state: State,
    pub props: Props,
    pub metadata: Value,

    fresh: bool,
    /// The version of its component, or none when that has not arrived.
    model: Option<u64>,
    parent: Option<NodeId>,
    children: HashMap<Edge, NodeId>,
    /// The children as they come in the tree.
    order: Vec<Edge>,
}

/// Edge is the place of a child: the property, the component, the data and its number among equal ones of the parent.
#[derive(Clone, PartialEq, Eq, Hash)]
struct Edge {
    slot: Rc<str>,
    place: Place,
    nth: usize,
}

/// Place is a component with the data it shows.
#[derive(Clone, PartialEq, Eq, Hash)]
pub(crate) struct Place {
    component: Rc<str>,
    path: Rc<str>,
}

const MAX_CHILDREN: usize = 10000;

/// Told is an error of one node. A node tells it once while it lasts.
#[derive(Clone, PartialEq, Eq, Hash)]
pub(crate) struct Told {
    node: NodeId,
    pub error: Error,
}

/// Settling is a surface on the way to what its components and its data say.
pub(crate) struct Settling<'a> {
    pub core: &'a Core,
    pub surface: &'a mut Surface,
    pub update: &'a mut Update,
    pub last: &'a mut u64,
}

/// Pass is one resolution of one node.
struct Pass {
    node: NodeId,
    path: Rc<str>,
    children: HashMap<Edge, NodeId>,
    next: HashMap<Edge, NodeId>,
    order: Vec<Edge>,
    /// How often the node has named a place.
    nth: HashMap<Place, usize>,
}

impl Settling<'_> {
    fn change(&mut self, id: NodeId, kind: ChangeKind) {
        let n = &self.surface.nodes[&id];
        self.update.changes.push(Change { node: id, kind, component: n.component.clone(), path: n.path.clone() });
    }

    /// flush reports what is found outside of the tree.
    pub fn flush(&mut self) {
        self.update.errors.extend(self.surface.found.take().into_iter().map(|e| e.error));
    }

    /// clear destroys the tree.
    pub fn clear(&mut self) {
        if let Some(root) = self.surface.root.take() {
            self.destroy(root);
        }
    }

    /// settle brings the tree to the components and the data of now.
    pub fn settle(&mut self) {
        let model = self.surface.components.get("root").map(|c| c.version);
        if self.surface.root().is_some_and(|root| root.model != model) {
            self.clear();
        }
        if model.is_some() {
            let root = self.surface.root.unwrap_or_else(|| self.node("root".into(), "/".into(), None));
            self.surface.root = Some(root);
            self.resolve(root);
        }
        let found = self.surface.found.take();
        let new = found.iter().filter(|e| !self.surface.errors.contains(e)).map(|e| e.error.clone());
        self.update.errors.extend(new);
        self.surface.errors = found.into_iter().collect();
    }

    fn node(&mut self, component: Rc<str>, path: Rc<str>, parent: Option<NodeId>) -> NodeId {
        *self.last += 1;
        let id = NodeId(*self.last);
        let model = self.surface.components.get(&component).cloned();
        let state = self.state_of(&component, &path, parent, model.as_deref());
        let kind = model.as_ref().filter(|_| state != State::Cyclic).map_or_else(|| "Placeholder".into(), |m| m.kind.clone());
        let at = Place { component: component.clone(), path: path.clone() };
        let why = match state {
            State::UnknownType => {
                Some(("UNKNOWN_COMPONENT_TYPE", format!("component '{component}' has the type '{kind}', which its catalog does not know")))
            }
            State::Cyclic => Some(("CYCLIC_REFERENCE", format!("component '{component}' at '{path}' is inside itself"))),
            State::Pending | State::Resolved => None,
        };
        let n = Node {
            id,
            component,
            kind,
            path,
            state,
            props: Props::new(),
            metadata: Value::Null,
            fresh: true,
            model: model.map(|m| m.version),
            parent,
            children: HashMap::new(),
            order: Vec::new(),
        };
        self.surface.nodes.insert(id, n);
        self.change(id, ChangeKind::Created);
        if state == State::Resolved {
            self.surface.told.remove(&at);
        }
        if state == State::Cyclic {
            *self.surface.cycles.entry(at.clone()).or_default() += 1;
        }
        if let Some((code, message)) = why {
            self.once(at, code, message);
        }
        id
    }

    /// once tells that a place of the tree cannot be drawn, until a node of it resolves.
    fn once(&mut self, at: Place, code: &'static str, message: String) {
        if self.surface.told.get(&at) == Some(&code) {
            return;
        }
        let (component, path) = (at.component.clone(), at.path.clone());
        self.surface.told.insert(at, code);
        self.update.errors.push(Error { code, surface: self.surface.id.clone(), message, component, path });
    }

    fn state_of(&self, component: &str, path: &str, parent: Option<NodeId>, model: Option<&Component>) -> State {
        let mut at = parent;
        while let Some(p) = at.map(|id| &self.surface.nodes[&id]) {
            if &*p.component == component && &*p.path == path {
                return State::Cyclic;
            }
            at = p.parent;
        }
        match model {
            None => State::Pending,
            Some(m) if !m.catalog.as_ref().is_some_and(|c| c.components.contains_key(&*m.kind)) => State::UnknownType,
            Some(_) => State::Resolved,
        }
    }

    fn destroy(&mut self, id: NodeId) {
        let n = &self.surface.nodes[&id];
        let children: Vec<NodeId> = n.order.iter().map(|e| n.children[e]).collect();
        children.into_iter().for_each(|c| deep(|| self.destroy(c)));
        self.change(id, ChangeKind::Destroyed);
        let Some(n) = self.surface.nodes.remove(&id) else { return };
        if n.state == State::Cyclic {
            let at = Place { component: n.component, path: n.path };
            let left = self.surface.cycles.get(&at).map_or(0, |count| count - 1);
            if left > 0 {
                self.surface.cycles.insert(at, left);
            } else {
                self.surface.cycles.remove(&at);
                self.surface.told.remove(&at); // a cycle that comes back is told again
            }
        }
    }

    fn resolve(&mut self, id: NodeId) {
        let Some(n) = self.surface.nodes.get_mut(&id) else { return };
        let fresh = std::mem::take(&mut n.fresh);
        let model = n.model.and_then(|_| self.surface.components.get(&n.component).cloned());
        if let Some(m) = model.as_ref().filter(|m| n.state != State::Cyclic && n.metadata != m.metadata) {
            n.metadata = m.metadata.clone();
            if !fresh {
                self.change(id, ChangeKind::MetadataUpdated);
            }
        }
        let Some(n) = self.surface.nodes.get_mut(&id).filter(|n| n.state == State::Resolved) else { return };
        let Some((m, catalog)) = model.as_ref().and_then(|m| Some((m, m.catalog.as_ref()?))) else { return };
        let Some(shape) = catalog.components.get(&*m.kind) else { return };
        let (children, order) = (std::mem::take(&mut n.children), std::mem::take(&mut n.order));
        let next = HashMap::with_capacity(children.len());
        let mut p = Pass { node: id, path: n.path.clone(), children, next, order: Vec::new(), nth: HashMap::new() };
        let props = self.group(&mut p, &m.props, shape, "");
        for e in order.iter().filter(|e| p.next.get(e) != p.children.get(e)) {
            self.destroy(p.children[e]);
        }
        let now: Vec<NodeId> = p.order.iter().map(|e| p.next[e]).collect();
        if let Some(n) = self.surface.nodes.get_mut(&id) {
            (n.children, n.order) = (p.next, p.order);
        }
        now.into_iter().for_each(|c| deep(|| self.resolve(c)));
        let Some(n) = self.surface.nodes.get_mut(&id) else { return };
        let props = Group(props);
        let old = Group(std::mem::take(&mut n.props));
        let changed = !fresh && old != props;
        n.props = if fresh || changed { props.0 } else { old.0 };
        if changed {
            self.change(id, ChangeKind::Updated);
        }
    }

    fn group(&mut self, p: &mut Pass, raw: &Object, s: &Shape, slot: &str) -> Props {
        let mut out = Props::new();
        let mut each = |k: &Rc<str>, v: &Value, shape: &Shape| {
            if let (Kind::Checks, Value::List(rules)) = (shape.kind, v) {
                return self.check(p, rules, &mut out);
            }
            let at = if slot.is_empty() { k.to_string() } else { format!("{slot}.{k}") };
            out.insert(k.clone(), self.value(p, v, shape, &at));
        };
        for (k, shape) in &s.props {
            if let Some(v) = raw.get(k) {
                each(k, v, shape);
            }
        }
        let plain = Shape::default();
        let rest = s.rest.as_deref().unwrap_or(&plain);
        for (k, v) in raw.iter().filter(|(k, _)| !s.props.iter().any(|(known, _)| known == *k)) {
            each(k, v, rest);
        }
        out
    }

    fn value(&mut self, p: &mut Pass, raw: &Value, s: &Shape, slot: &str) -> Prop {
        match (s.kind, raw) {
            (Kind::Dynamic, Value::Null) if !s.truth => Prop::Binding(Binding::default()),
            (Kind::Dynamic, _) => {
                let mut value = self.scope(p.node).map(|n| n.eval(raw, 0).unwrap_or_else(|Failed(rest)| rest)).unwrap_or_default();
                if s.truth {
                    value = value.truth().into();
                }
                Prop::Binding(Binding { value, path: bound(raw).map(|path| join(&p.path, path)) })
            }
            (Kind::Action, Value::Object(raw)) => Prop::Action(Action { node: p.node, raw: raw.clone() }),
            (Kind::Child, _) => self.named(p, raw, slot),
            (Kind::Children, Value::List(l)) => Prop::List(l.iter().take(MAX_CHILDREN).map(|id| self.named(p, id, slot)).collect()),
            (Kind::Children, Value::Object(_)) => {
                let (id, path) = (raw.word("componentId"), raw.word("path"));
                if id.is_empty() || path.is_empty() {
                    return Prop::Plain(raw.clone());
                }
                let (id, path): (Rc<str>, _) = (id.into(), join(&p.path, path));
                let count = read(&self.surface.data, &path).as_list().map_or(0, |l| l.len());
                let row = |i: usize| Prop::Node(self.child(p, slot, id.clone(), join(&path, &i.to_string())));
                Prop::List((0..count.min(MAX_CHILDREN)).map(row).collect())
            }
            (Kind::Group, Value::Object(o)) => Prop::Group(Group(self.group(p, o, s, slot))),
            (Kind::List, Value::List(l)) => {
                let plain = Shape::default();
                let item = s.item.as_deref().unwrap_or(&plain);
                Prop::List(l.iter().enumerate().map(|(i, v)| self.value(p, v, item, &format!("{slot}[{i}]"))).collect())
            }
            _ => Prop::Plain(raw.clone()),
        }
    }

    /// named gives the node of a component that a property names by its id.
    fn named(&mut self, p: &mut Pass, raw: &Value, slot: &str) -> Prop {
        match raw.as_text().filter(|id| !id.is_empty()) {
            Some(id) => Prop::Node(self.child(p, slot, id.clone(), p.path.clone())),
            None => Prop::Plain(raw.clone()),
        }
    }

    fn child(&mut self, p: &mut Pass, slot: &str, component: Rc<str>, path: Rc<str>) -> NodeId {
        let model = self.surface.components.get(&component).map(|c| c.version);
        let place = Place { component: component.clone(), path: path.clone() };
        let nth = p.nth.entry(place.clone()).or_default();
        *nth += 1;
        let e = Edge { slot: slot.into(), place, nth: *nth };
        let old = p.children.get(&e).copied().filter(|c| self.surface.nodes[c].model == model);
        let c = old.unwrap_or_else(|| self.node(component, path, Some(p.node)));
        p.next.insert(e.clone(), c);
        p.order.push(e);
        c
    }

    /// check gives the results of validation rules to the properties of their component.
    fn check(&self, p: &Pass, rules: &[Value], out: &mut Props) {
        let (mut valid, mut messages, mut results) = (true, Vec::new(), Vec::new());
        for rule in rules {
            let given = rule.as_object().and_then(|o| o.get("condition"));
            let condition = given.unwrap_or(rule);
            let named = rule.get("message").as_text();
            let value = self.scope(p.node).map(|n| n.eval(condition, 0).unwrap_or_else(|Failed(rest)| rest)).unwrap_or_default();
            let (mut good, mut message) = (false, Value::from(named.map_or("Validation failed", |s| s)));
            let (mut severity, mut code) = ("error", None);
            match &value {
                Value::Object(o) => {
                    good = o.get("valid").is_none_or(|v| *v == Value::Bool(true));
                    let own = o.get("message").filter(|m| !m.is_null() && o.contains_key("valid"));
                    if let Some(own) = own.filter(|_| bound(condition).is_some() || named.is_none()) {
                        message = text(own);
                    }
                    code = o.get("code").filter(|c| c.as_text().is_some());
                    severity = match o.get("severity").and_then(Value::as_text).map(|s| &**s) {
                        Some("warning") => "warning",
                        Some("info") => "info",
                        _ => "error",
                    };
                }
                Value::Null | Value::Bool(false) => {}
                Value::Text(s) => good = !s.is_empty(),
                Value::Number(n) => good = *n != 0.0,
                _ => good = true,
            }
            if good {
                continue;
            }
            let mut result =
                Object::from([("valid".into(), false.into()), ("message".into(), message.clone()), ("severity".into(), severity.into())]);
            if let Some(code) = code {
                result.insert("code".into(), code.clone());
            }
            results.push(result.into());
            if severity == "error" {
                valid = false;
                messages.push(message);
            }
        }
        out.insert("isValid".into(), Prop::Plain(valid.into()));
        out.insert("validationErrors".into(), Prop::Plain(messages.into()));
        out.insert("validationResults".into(), Prop::Plain(results.into()));
    }

    pub fn scope(&self, id: NodeId) -> Option<Scope<'_>> {
        Some(Scope { core: self.core, surface: self.surface, node: self.surface.nodes.get(&id)? })
    }
}

/// bound gives the path of a data binding.
fn bound(raw: &Value) -> Option<&str> {
    let o = raw.as_object()?;
    if o.contains_key("componentId") { None } else { o.get("@path")?.as_text().map(|s| &**s) }
}

fn text(v: &Value) -> Value {
    if v.as_text().is_some() { v.clone() } else { (&*v.to_string()).into() }
}

/// How deep the parts of a dynamic value may nest, as in the official core.
const MAX_DEPTH: usize = 1000;

/// Failed is the value of a dynamic property with a part that failed. That part is null and the rest stays.
pub(crate) struct Failed(pub Value);

/// live says whether a value has something to resolve in it.
fn live(raw: &Value) -> bool {
    match raw {
        Value::List(l) => deep(|| l.iter().any(live)),
        Value::Object(o) => deep(|| o.iter().any(|(k, v)| k.starts_with('@') || live(v))),
        _ => false,
    }
}

/// Scope is a node whose dynamic properties are read.
pub(crate) struct Scope<'a> {
    core: &'a Core,
    pub surface: &'a Surface,
    pub node: &'a Node,
}

impl Scope<'_> {
    pub fn note(&self, code: &'static str, message: String) {
        let (n, surface) = (self.node, self.surface.id.clone());
        let error = Error { code, surface, message, component: n.component.clone(), path: n.path.clone() };
        let (e, mut found) = (Told { node: n.id, error }, self.surface.found.borrow_mut());
        if !found.contains(&e) {
            found.push(e);
        }
    }

    /// eval gives the value of a dynamic property.
    pub fn eval(&self, raw: &Value, depth: usize) -> Result<Value, Failed> {
        if depth > MAX_DEPTH {
            self.note("EXPRESSION_ERROR", "a value is nested too deep".into());
            return Err(Failed(Value::Null));
        }
        if !live(raw) {
            return Ok(raw.clone());
        }
        let mut good = true;
        let mut part = |v: &Value| {
            deep(|| self.eval(v, depth + 1)).unwrap_or_else(|Failed(rest)| {
                good = false;
                rest
            })
        };
        let out = match raw {
            Value::List(l) => Value::from(l.iter().map(part).collect::<Vec<_>>()),
            Value::Object(o) => {
                if let Some(path) = bound(raw) {
                    return Ok(read(&self.surface.data, &join(&self.node.path, path)));
                }
                if let Some(name) = raw.get("@call").as_text() {
                    return self.call(name, raw, depth);
                }
                let mut out = Object::new();
                for (k, v) in o.iter() {
                    let name = if k.starts_with("@@") { &k[1..] } else { k };
                    if k.starts_with('@') && name.len() == k.len() {
                        self.note("INVALID_RESERVED_KEY", format!("'{k}' is reserved by the protocol"));
                        return Err(Failed(Value::Null));
                    }
                    out.insert(name.into(), part(v));
                }
                out.into()
            }
            _ => raw.clone(),
        };
        if good { Ok(out) } else { Err(Failed(out)) }
    }

    fn call(&self, name: &str, call: &Value, depth: usize) -> Result<Value, Failed> {
        let none = Object::new();
        let given = call.get("args").as_object().map_or(&none, |o| o);
        let wrong = |e: Error| {
            self.note(e.code, format!("{name}: {}: {}", e.code, e.message));
            Failed(Value::Null)
        };
        let catalog = self.allow(name, call, given).map_err(wrong)?;
        let (mut args, mut good) = (Object::new(), true);
        for (k, v) in given {
            match deep(|| self.eval(v, depth + 1)) {
                Ok(v) => drop(args.insert(k.clone(), v)),
                Err(_) if self.surface.acting => return Err(Failed(Value::Null)), // an action stops at its first failure
                Err(_) => good = false,
            }
        }
        if good { self.run(name, catalog, args).map_err(wrong) } else { Err(Failed(Value::Null)) }
    }

    /// allow checks a call before anything of it runs.
    fn allow(&self, name: &str, call: &Value, args: &Object) -> Result<&Catalog, Error> {
        let catalog = match call.get("catalogId") {
            Value::Text(id) => self.core.catalogs.get(id),
            _ => self.surface.components.get(&self.node.component).and_then(|m| m.catalog.as_ref()),
        };
        let catalog = catalog.ok_or_else(|| fail("CATALOG_ERROR", "its catalog is not known"))?;
        let declared = catalog.functions.get(name);
        let known = |k: &str| if name == "@index" { k == "offset" } else { declared.is_none_or(|d| d.contains(k)) };
        match args.keys().find(|k| !known(k)) {
            Some(k) => Err(fail("EXPRESSION_ERROR", format!("it has no argument '{k}'"))),
            None => Ok(catalog),
        }
    }

    fn run(&self, name: &str, catalog: &Catalog, args: Object) -> Result<Value, Error> {
        let (args, wrong) = (Value::from(args), |why: String| fail("EXPRESSION_ERROR", why));
        if name == "@index" {
            catalog.rules.index(&args).map_err(wrong)?;
            let mut at = Some(self.node);
            while let Some(n) = at {
                if let Some(i) = index(n.path.rsplit('/').next().unwrap_or("")) {
                    let offset = to_number(args.get("offset")).unwrap_or(0.0);
                    return Ok((i as f64 + offset).into());
                }
                at = n.parent.and_then(|p| self.surface.node(p));
            }
            return Err(self.failed("it works only inside a template".into()));
        }
        let f = self.core.functions.get(name).ok_or_else(|| fail("EXPRESSION_ERROR", "it has no code"))?;
        let args = catalog.rules.given(name, self.surface.acting, args).map_err(wrong)?;
        f(args.as_object().unwrap_or(&Rc::default())).map_err(|message| self.failed(message))
    }

    /// failed gives the error of a function that ran and failed.
    fn failed(&self, message: String) -> Error {
        fail(if self.surface.acting { "EXECUTION_ERROR" } else { "EXPRESSION_ERROR" }, message)
    }
}
