use std::cell::RefCell;
use std::collections::{HashMap, HashSet};
use std::rc::Rc;

use crate::catalog::Catalog;
use crate::check::{Checker, Rulebook, invalid, pointer};
use crate::node::{Action, Binding, Node, NodeId, Place, Scope, Settling, Told};
use crate::value::{join, Object, Value, read, write};

/// Function is a function of a catalog. An error gives the call no value and is reported.
pub type Function = Box<dyn Fn(&Object) -> Result<Value, String>>;

/// Error is a problem that the protocol reports to the agent.
#[derive(Clone, PartialEq, Eq, Hash, Debug)]
pub struct Error {
    pub code: &'static str,
    pub surface: Rc<str>,
    pub message: String,
    // The place in the tree, when it is an error of one.
    pub component: Rc<str>,
    pub path: Rc<str>,
}

impl std::fmt::Display for Error {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        write!(f, "{}: {}", self.code, self.message)
    }
}

impl std::error::Error for Error {}

pub(crate) fn fail(code: &'static str, message: impl Into<String>) -> Error {
    Error { code, surface: "".into(), message: message.into(), component: "".into(), path: "".into() }
}

/// Event is an invoked action that the agent receives.
#[derive(Clone, PartialEq, Debug)]
pub struct Event {
    pub surface: Rc<str>,
    pub component: Rc<str>,
    pub name: Rc<str>,
    pub context: Option<Object>,
    pub user_message: Option<Rc<str>>,
    pub metadata: Value,
    /// The values that the context read, by their paths.
    pub takes: Object,
}

/// ChangeKind says what happened to a node.
#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub enum ChangeKind {
    Created,
    Updated,
    MetadataUpdated,
    Destroyed,
}

/// Change names a node whose drawing has to follow. A destroyed node is no more on its surface.
#[derive(Clone, PartialEq, Debug)]
pub struct Change {
    pub node: NodeId,
    pub kind: ChangeKind,
    pub component: Rc<str>,
    pub path: Rc<str>,
}

/// Update is all that one call changed.
#[derive(Default, Debug)]
pub struct Update {
    pub changes: Vec<Change>,
    pub errors: Vec<Error>,
    pub event: Option<Event>,
}

/// Core holds the catalogs, the functions and the surfaces.
pub struct Core {
    pub(crate) catalogs: HashMap<Rc<str>, Rc<Catalog>>,
    pub(crate) functions: HashMap<String, Function>,
    surfaces: HashMap<Rc<str>, Surface>,
    messages: Rulebook,
    /// Numbers the nodes of all surfaces, so that none is ever taken for another one.
    last: u64,
}

/// Component is one of a surface. Its version stays while its type stays, and with it its nodes.
pub(crate) struct Component {
    pub version: u64,
    pub kind: Rc<str>,
    pub props: Object,
    pub metadata: Value,
    pub catalog: Option<Rc<Catalog>>,
}

/// Surface is one tree of nodes over one data model.
pub struct Surface {
    pub id: Rc<str>,
    pub send_data_model: bool,
    pub(crate) catalog: Option<Rc<Catalog>>,
    pub(crate) components: HashMap<Rc<str>, Rc<Component>>,
    versions: u64,
    pub(crate) data: Value,
    pub(crate) root: Option<NodeId>,
    pub(crate) nodes: HashMap<NodeId, Node>,
    /// The errors of the tree now, each reported once while it lasts.
    pub(crate) errors: HashSet<Told>,
    pub(crate) found: RefCell<Vec<Told>>,
    pub(crate) acting: bool,
    /// The cyclic nodes of each place.
    pub(crate) cycles: HashMap<Place, usize>,
    /// The places that cannot be drawn and why.
    pub(crate) told: HashMap<Place, &'static str>,
}

impl Surface {
    fn new(id: Rc<str>, send_data_model: bool, catalog: Option<Rc<Catalog>>, data: Value) -> Surface {
        Surface {
            id,
            send_data_model,
            catalog,
            components: HashMap::new(),
            versions: 0,
            data,
            root: None,
            nodes: HashMap::new(),
            errors: HashSet::new(),
            found: RefCell::default(),
            acting: false,
            cycles: HashMap::new(),
            told: HashMap::new(),
        }
    }

    /// root returns the node of the component "root", or none before it arrives.
    pub fn root(&self) -> Option<&Node> {
        self.node(self.root?)
    }

    /// node returns a node that is not destroyed.
    pub fn node(&self, id: NodeId) -> Option<&Node> {
        self.nodes.get(&id)
    }

    /// data returns the value at an absolute path.
    pub fn data(&self, path: &str) -> Value {
        read(&self.data, path)
    }

    /// define checks every component before it changes one.
    fn define(&mut self, catalogs: &HashMap<Rc<str>, Rc<Catalog>>, list: &Value) -> Result<(), Error> {
        let list = list.as_list().ok_or_else(|| fail("VALIDATION_FAILED", "components is no list"))?;
        let (mut next, mut seen) = (Vec::with_capacity(list.len()), HashSet::with_capacity(list.len()));
        for v in list.iter() {
            let (id, kind): (Rc<str>, _) = (v.word("id").into(), v.word("component"));
            if !seen.insert(id.clone()) {
                return Err(fail("INTEGRITY_ERROR", format!("component '{id}' comes twice in one message")));
            }
            if id.is_empty() {
                return Err(invalid("a component needs an id"));
            }
            let named = v.as_object().and_then(|o| o.get("@catalogId"));
            let catalog = match named {
                Some(Value::Text(c)) => {
                    Some(catalogs.get(c).ok_or_else(|| fail("CATALOG_NOT_FOUND", format!("there is no catalog '{c}'")))?)
                }
                _ => self.catalog.as_ref(),
            };
            let nothing = || fail("CATALOG_NOT_FOUND", format!("component '{id}' names no catalog, and its surface has none"));
            let own = catalog.ok_or_else(nothing)?;
            if named.is_some_and(|c| c.as_text().is_none()) {
                return Err(invalid(format!("the catalog of component '{id}' is no text")));
            }
            let check = Checker { catalogs, home: self.catalog.as_ref(), own };
            check.component(&id, kind, v.as_object().unwrap_or(&Rc::default()))?;
            let mut props = v.as_object().map(|o| Object::clone(o)).unwrap_or_default();
            for own in ["id", "component", "@metadata", "@catalogId"] {
                props.remove(own);
            }
            next.push((
                id,
                Component { version: 0, kind: kind.into(), props, metadata: v.get("@metadata").clone(), catalog: Some(own.clone()) },
            ));
        }
        self.errors.retain(|e| !seen.contains(&e.error.component)); // the new properties tell their errors again
        for (id, mut component) in next {
            let same = |old: &&Rc<Component>| {
                let (a, b) = (old.catalog.as_ref().map(Rc::as_ptr), component.catalog.as_ref().map(Rc::as_ptr));
                old.kind == component.kind && a == b
            };
            component.version = self.components.get(&id).filter(same).map_or_else(
                || {
                    self.versions += 1;
                    self.versions
                },
                |old| old.version,
            );
            self.components.insert(id, Rc::new(component));
        }
        Ok(())
    }
}

const ENVELOPE: [&str; 4] = ["createSurface", "updateComponents", "updateDataModel", "deleteSurface"];

impl Default for Core {
    fn default() -> Core {
        Core::new()
    }
}

impl Core {
    /// new returns a core without catalogs.
    pub fn new() -> Core {
        Core { catalogs: HashMap::new(), functions: HashMap::new(), surfaces: HashMap::new(), messages: Rulebook::messages(), last: 0 }
    }

    /// add_catalog makes a catalog known to the surfaces that name it.
    pub fn add_catalog(&mut self, catalog: Catalog) {
        self.catalogs.insert(catalog.id.clone(), Rc::new(catalog));
    }

    /// set_function gives a function its code.
    pub fn set_function(&mut self, name: &str, f: impl Fn(&Object) -> Result<Value, String> + 'static) {
        self.functions.insert(name.into(), Box::new(f));
    }

    /// surface returns a surface by its id.
    pub fn surface(&self, id: &str) -> Option<&Surface> {
        self.surfaces.get(id)
    }

    /// with gives a surface that is taken out for the time of a change, so that the functions and the catalogs stay readable.
    fn with<T>(&mut self, id: &str, update: &mut Update, change: impl FnOnce(&mut Settling) -> T) -> Option<T> {
        let (id, mut surface) = self.surfaces.remove_entry(id)?;
        let mut last = self.last;
        let out = change(&mut Settling { core: self, surface: &mut surface, update, last: &mut last });
        self.last = last;
        self.surfaces.insert(id, surface);
        Some(out)
    }

    /// receive applies messages in order. A message that is wrong is reported and changes nothing.
    pub fn receive(&mut self, messages: &[Value]) -> Update {
        let mut update = Update::default();
        for m in messages {
            let mut id = Rc::from("");
            match self.apply(m, &mut id, &mut update) {
                Err(e) => update.errors.push(Error { surface: id, ..e }),
                Ok(()) => {
                    self.with(&id, &mut update, |s| s.settle());
                }
            }
        }
        update
    }

    fn apply(&mut self, m: &Value, id: &mut Rc<str>, update: &mut Update) -> Result<(), Error> {
        if m.word("version") != "1.0" {
            return Err(fail("UNSUPPORTED_VERSION", format!("version {} is not 1.0", m.get("version"))));
        }
        let has = |k: &&str| m.as_object().is_some_and(|o| o.contains_key(*k));
        let mut kinds = ENVELOPE.into_iter().filter(has);
        let name = kinds.next().unwrap_or("");
        if let Some(other) = kinds.next() {
            return Err(fail("VALIDATION_FAILED", format!("a message has one of {name} and {other}")));
        }
        let body = m.get(name);
        *id = body.word("surfaceId").into();
        if !name.is_empty() {
            self.messages.message(name, m).map_err(|why| invalid(format!("the message: {why}")))?;
        }
        if name.is_empty() || id.is_empty() {
            return Err(fail("VALIDATION_FAILED", "a message needs a known kind and a surfaceId"));
        }
        let creates = name == "createSurface";
        if !creates && !self.surfaces.contains_key(id) {
            if name == "deleteSurface" {
                return Ok(()); // gone is gone
            }
            return Err(fail("INTEGRITY_ERROR", format!("there is no surface '{id}'")));
        }
        if creates && self.surfaces.contains_key(id) {
            return Err(fail("INTEGRITY_ERROR", format!("surface '{id}' already exists")));
        }
        if creates {
            let named = body.word("catalogId");
            let catalog = self.catalogs.get(named).cloned();
            if !named.is_empty() && catalog.is_none() {
                return Err(fail("CATALOG_NOT_FOUND", format!("there is no catalog '{named}'")));
            }
            let data = body.get("dataModel");
            let data = if data.as_object().is_some() { data.clone() } else { Object::new().into() };
            let send = matches!(body.get("sendDataModel"), Value::Bool(true));
            let mut s = Surface::new(id.clone(), send, catalog, data);
            if body.as_object().is_some_and(|o| o.contains_key("components")) {
                s.define(&self.catalogs, body.get("components"))?;
            }
            self.surfaces.insert(id.clone(), s);
        } else if name == "deleteSurface" {
            self.with(id, update, |s| s.clear());
            self.surfaces.remove(id);
        } else if let Some(s) = self.surfaces.get_mut(id) {
            if name == "updateComponents" {
                s.define(&self.catalogs, body.get("components"))?;
            } else {
                let path = body.word("path");
                if !pointer(path) {
                    return Err(invalid(format!("'{path}' is no path")));
                }
                s.data = write(&s.data, path, body.get("value").clone())?;
            }
        }
        Ok(())
    }

    /// write stores what a person entered at the path of a writable binding.
    pub fn write(&mut self, surface: &str, node: NodeId, b: &Binding, value: Value) -> Update {
        let mut update = Update::default();
        let alive = self.surfaces.get(surface).and_then(|s| s.node(node)).is_some();
        let Some(path) = b.path.as_ref().filter(|_| alive) else {
            let e = fail("READ_ONLY", "the property is not bound to a path, or its node is gone");
            update.errors.push(Error { surface: surface.into(), ..e });
            return update;
        };
        self.with(surface, &mut update, |s| match write(&s.surface.data, path, value) {
            Ok(data) => {
                s.surface.data = data;
                s.settle();
            }
            Err(e) => s.update.errors.push(Error { surface: s.surface.id.clone(), ..e }),
        });
        update
    }

    /// invoke runs an action with the data of now: an event is returned for the agent, a function runs here.
    pub fn invoke(&mut self, surface: &str, a: &Action, metadata: Value) -> Update {
        let mut update = Update::default();
        self.with(surface, &mut update, |s| {
            if s.surface.node(a.node).is_none() {
                return;
            }
            s.surface.acting = true;
            if let Some(scope) = s.scope(a.node) {
                s.update.event = scope.act(&a.raw, metadata);
            }
            s.surface.acting = false;
            s.flush();
            s.settle();
        });
        update
    }
}

impl Scope<'_> {
    fn act(&self, raw: &Object, metadata: Value) -> Option<Event> {
        if let Some(call) = raw.get("functionCall") {
            drop(self.eval(call, 0)); // what fails is noted
            return None;
        }
        let e = raw.get("event").filter(|e| e.as_object().is_some())?;
        let Some(name) = e.get("name").as_text().filter(|name| !name.is_empty()) else {
            self.note("INVALID_ACTION", "an event needs a name".into());
            return None;
        };
        let context = match e.get("context") {
            Value::Object(given) => Some(given.iter().map(|(k, v)| Some((k.clone(), self.eval(v, 0).ok()?))).collect::<Option<Object>>()?),
            _ => None,
        };
        let user_message = match &self.eval(e.get("userMessage"), 0).ok()? {
            Value::Null => None,
            Value::Text(s) => Some(s.clone()),
            _ => {
                self.note("INVALID_ACTION", "userMessage is no text".into());
                return None;
            }
        };
        let (surface, component) = (self.surface.id.clone(), self.node.component.clone());
        let took = |(k, v): (&Rc<str>, &Value)| Some((join(&self.node.path, v.get("@path").as_text()?), context.as_ref()?.get(k)?.clone()));
        let takes = e.get("context").as_object().map(|given| given.iter().filter_map(took).collect()).unwrap_or_default();
        Some(Event { surface, component, name: name.clone(), context, user_message, metadata, takes })
    }
}
