use std::collections::{BTreeMap, HashMap};
use std::rc::Rc;

use crate::behave::Act;
use crate::catalog::Catalog;
use crate::core::{Core, Error, Event};
use crate::node::{Node, NodeId, Prop, State};
use crate::value::{Object, Value};

/// What the application is told: a person changed the value at a path of the data, or ran an action, which gives an event.
#[derive(Clone, Debug, PartialEq)]
pub enum Told {
    Write { path: Rc<str>, value: Value },
    Event(Event),
}

/// One screen of an application: its A2UI messages and its data as components, and what is done to them as writes and events
/// (docs/spec/screen.md).
pub struct Screen {
    pub id: Rc<str>,
    core: Core,
    /// The type of every property of every component.
    props: HashMap<Rc<str>, BTreeMap<Rc<str>, Rc<str>>>,
    nodes: HashMap<Rc<str>, NodeId>,
}

fn name_of(id: &str, path: &str) -> Rc<str> {
    if path.is_empty() || path == "/" { id.into() } else { format!("{id}@{path}").into() }
}

impl Screen {
    /// A screen without a component. The components and the catalog are the contracts of the kit.
    pub fn new(id: &str, components: &Value, catalog: &str) -> Result<Screen, String> {
        let mut core = Core::new();
        core.add_catalog(Catalog::parse(catalog)?);
        let of = |c: &Value| {
            let props = c.get("props").as_object().cloned().unwrap_or_default();
            props.iter().map(|(k, p)| (k.clone(), p.word("type").into())).collect()
        };
        let known = components.as_object().cloned().unwrap_or_default();
        let props = known.iter().map(|(name, c)| (name.clone(), of(c))).collect();
        Ok(Screen { id: id.into(), core, props, nodes: HashMap::new() })
    }

    /// Takes messages of A2UI in their order and gives what is wrong with them.
    pub fn receive(&mut self, messages: &[Value]) -> Vec<Error> {
        self.core.receive(messages).errors
    }

    fn node(&self, id: NodeId) -> Option<&Node> {
        self.core.surface(&self.id)?.node(id).filter(|n| n.state == State::Resolved)
    }

    /// The components of now, or nothing before the root has arrived.
    pub fn element(&mut self) -> Option<Value> {
        self.nodes.clear();
        let root = self.core.surface(&self.id)?.root()?.id;
        let mut names = HashMap::new();
        self.name(&Prop::Node(root), &mut names);
        self.build(root, &names, true)
    }

    fn name(&mut self, v: &Prop, names: &mut HashMap<NodeId, Rc<str>>) {
        match v {
            Prop::Node(id) => {
                let Some(n) = self.core.surface(&self.id).and_then(|s| s.node(*id)) else { return };
                let own = name_of(&n.component, &n.path);
                let mut name = own.clone();
                for i in 2.. {
                    if !self.nodes.contains_key(&name) {
                        break;
                    }
                    name = format!("{own}#{i}").into();
                }
                let known = self.props.get(&n.kind).filter(|_| n.state == State::Resolved);
                let held: Vec<Prop> = known.into_iter().flat_map(|p| p.keys()).filter_map(|k| n.props.get(k).cloned()).collect();
                self.nodes.insert(name.clone(), *id);
                names.insert(*id, name);
                crate::deep(|| held.iter().for_each(|p| self.name(p, names)));
            }
            Prop::List(l) => l.iter().for_each(|p| self.name(p, names)),
            _ => {}
        }
    }

    fn build(&self, id: NodeId, names: &HashMap<NodeId, Rc<str>>, root: bool) -> Option<Value> {
        let n = self.node(id)?;
        let mut props = Object::new();
        for (k, kind) in self.props.get(&n.kind)? {
            let value = match n.props.get(k) {
                Some(Prop::Plain(v)) => v.clone(),
                Some(Prop::Binding(b)) => b.value.clone(),
                Some(Prop::Action(_)) => Object::from([("of".into(), names[&id].clone().into()), ("run".into(), k.clone().into())]).into(),
                Some(Prop::Node(c)) => match crate::deep(|| self.build(*c, names, false)) {
                    Some(e) => e,
                    None => continue,
                },
                Some(Prop::List(l)) if &**kind == "children" => {
                    let child = |p: &Prop| if let Prop::Node(c) = p { crate::deep(|| self.build(*c, names, false)) } else { None };
                    let list: Vec<Value> = l.iter().filter_map(child).collect();
                    if &**k == "children" && list.is_empty() && !root {
                        return None;
                    }
                    list.into()
                }
                _ => continue,
            };
            let there = value.as_text().filter(|_| &**k == "anchor").map(|a| name_of(a, &n.path)).filter(|a| self.nodes.contains_key(a));
            let value = there.map_or(value, Value::from);
            if !value.is_null() {
                props.insert(k.clone(), value);
            }
        }
        let mut e = Object::from([
            ("component".into(), n.kind.clone().into()),
            ("id".into(), names[&id].clone().into()),
            ("props".into(), props.into()),
        ]);
        if let Some(Prop::Plain(w @ Value::Number(_))) = n.props.get("weight") {
            e.insert("weight".into(), w.clone());
        }
        Some(e.into())
    }

    /// Does what a person did and gives what the application is told, and what went wrong.
    pub fn act(&mut self, acts: &[Act]) -> (Vec<Told>, Vec<Error>) {
        let (mut told, mut wrong) = (Vec::new(), Vec::new());
        let id = self.id.clone();
        for act in acts {
            let (at, name) = match act {
                Act::Set { at, set, .. } => (&**at, &**set),
                Act::Run { action, .. } => (action.word("of"), action.word("run")),
            };
            let Some(&at) = self.nodes.get(at) else { continue };
            let held = self.node(at).and_then(|n| n.props.get(name)).cloned();
            match (act, held) {
                (Act::Run { .. }, Some(Prop::Action(a))) => {
                    let done = self.core.invoke(&id, &a, Value::Null);
                    wrong.extend(done.errors);
                    told.extend(done.event.map(Told::Event));
                }
                (Act::Set { to, .. }, Some(Prop::Binding(b))) => {
                    let Some(path) = b.path.clone() else { continue };
                    let done = self.core.write(&id, at, &b, to.clone());
                    if done.errors.is_empty() {
                        told.push(Told::Write { path, value: to.clone() });
                        if let Some(Prop::Action(a)) = self.node(at).and_then(|n| n.props.get("change")).cloned() {
                            let done = self.core.invoke(&id, &a, Value::Null);
                            wrong.extend(done.errors);
                            told.extend(done.event.map(Told::Event));
                        }
                    }
                    wrong.extend(done.errors);
                }
                _ => {}
            }
        }
        (told, wrong)
    }
}
