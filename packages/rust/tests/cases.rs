//! Gives the operations of the cases to the core and compares with what the official core answers to them.

use std::cell::RefCell;
use std::collections::{BTreeSet, HashMap};
use std::fmt::Write;
use std::rc::Rc;

use polyspec_a2ui::{Catalog, ChangeKind, Core, NodeId, Object, Prop, Surface, Value, number};

struct Runner {
    core: Core,
    ids: HashMap<NodeId, usize>,
    nodes: Vec<NodeId>,
    calls: Rc<RefCell<Vec<Value>>>,
    /// Every change, error and event in the order that the core gives them.
    log: String,
}

/// clean takes away the keys that hold nothing: a missing value and null are one.
fn clean(v: &Value) -> Value {
    match v {
        Value::List(l) => l.iter().map(clean).collect::<Vec<_>>().into(),
        Value::Object(o) => o.iter().map(|(k, v)| (k.clone(), clean(v))).filter(|(_, v)| !v.is_null()).collect::<Object>().into(),
        v => v.clone(),
    }
}

fn word(v: &Value) -> String {
    match v {
        Value::Null => String::new(),
        Value::Text(s) => s.to_string(),
        v => v.to_string(),
    }
}

fn arg<'a>(args: &'a Object, name: &str) -> &'a Value {
    args.get(name).unwrap_or(Value::NULL)
}

/// format puts values in the place of {name}.
fn format(args: &Object) -> Result<Value, String> {
    let (template, mut out) = (word(arg(args, "template")), String::new());
    let mut rest = &*template;
    while let Some(at) = rest.find('{') {
        let name = &rest[at + 1..];
        let end = name.find(|c: char| !c.is_ascii_alphanumeric() && c != '_').unwrap_or(name.len());
        if end == 0 || !name[end..].starts_with('}') {
            out += &rest[..=at];
            rest = name;
            continue;
        }
        out += &rest[..at];
        out += &word(&clean(arg(args, "values").get(&name[..end])));
        rest = &name[end + 1..];
    }
    Ok((&*(out + rest)).into())
}

fn empty(args: &Object) -> Result<Value, String> {
    Ok(match arg(args, "value") {
        Value::Null => true,
        Value::Text(s) => s.is_empty(),
        Value::List(l) => l.is_empty(),
        Value::Object(o) => o.is_empty(),
        _ => false,
    }
    .into())
}

impl Runner {
    fn new(catalogs: &[&str]) -> Runner {
        let (mut core, calls) = (Core::new(), Rc::new(RefCell::new(Vec::new())));
        for catalog in catalogs {
            core.add_catalog(Catalog::parse(catalog).unwrap());
        }
        for name in ["strict", "group", "loose", "none", "agent"] {
            core.set_function(name, |_| Ok(Value::Null));
        }
        core.set_function("typed", |a| Ok(a.clone().into()));
        let list = calls.clone();
        core.set_function("click", move |a| {
            list.borrow_mut().push([("name", "click".into()), ("args", a.clone().into())].into());
            Ok(Value::Null)
        });
        core.set_function("not", |a| Ok((*arg(a, "value") != Value::Bool(true)).into()));
        core.set_function("empty", empty);
        core.set_function("eq", |a| Ok((clean(arg(a, "a")) == clean(arg(a, "b"))).into()));
        core.set_function("format", format);
        core.set_function("fail", |_| Err("fail".into()));
        let list = calls.clone();
        core.set_function("openUrl", move |a| {
            list.borrow_mut().push([("name", "openUrl".into()), ("args", a.clone().into())].into());
            Ok(Value::Null)
        });
        Runner { core, ids: HashMap::new(), nodes: Vec::new(), calls, log: String::new() }
    }

    fn tree(&mut self) -> Vec<Value> {
        let (Runner { core, ids, nodes, .. }, mut out) = (self, Vec::new());
        if let Some(s) = core.surface("s") {
            if let Some(root) = s.root() {
                Writer { s, ids, nodes, out: &mut out }.visit(root.id);
            }
        }
        out
    }

    /// at gives the node and the property that an operation names.
    fn at(&self, op: &Value, node: &str) -> (NodeId, Option<Prop>) {
        let id = self.nodes[op.get(node).as_number().unwrap() as usize];
        let mut keys = op.get("at").as_list().unwrap().iter().map(|k| k.as_text().unwrap());
        let first = keys.next().unwrap();
        // A node that is gone has no properties; its operation must change nothing.
        let mut prop = self.core.surface("s").and_then(|s| s.node(id)).map(|n| n.props[first].clone());
        for k in keys {
            let Some(Prop::Group(g)) = prop else { break };
            prop = g.0.get(k).cloned();
        }
        (id, prop)
    }

    fn apply(&mut self, op: &Value) -> Value {
        let known = self.nodes.len();
        self.calls.borrow_mut().clear();
        let u = if let Some(messages) = op.get("messages").as_list() {
            self.core.receive(messages)
        } else if !op.get("write").is_null() {
            let (node, prop) = self.at(op, "write");
            let binding = if let Some(Prop::Binding(b)) = prop { b } else { Default::default() };
            self.core.write("s", node, &binding, op.get("value").clone())
        } else if let (_, Some(Prop::Action(a))) = self.at(op, "invoke") {
            self.core.invoke("s", &a, op.get("metadata").clone())
        } else {
            Default::default()
        };
        let (mut updated, mut metadata, mut destroyed) = (Object::new(), Object::new(), BTreeSet::new());
        for c in &u.changes {
            writeln!(self.log, "{} {} {}", c.kind as u8, c.component, c.path).unwrap();
            let Some(id) = self.ids.get(&c.node).copied().filter(|id| *id < known) else { continue };
            let key: Rc<str> = number(id as f64).into();
            match c.kind {
                ChangeKind::Updated => drop(updated.insert(key, 1.0.into())),
                ChangeKind::MetadataUpdated => drop(metadata.insert(key, 1.0.into())),
                ChangeKind::Destroyed => drop(destroyed.insert(id)),
                ChangeKind::Created => {}
            }
        }
        for id in &destroyed {
            let key = number(*id as f64);
            updated.remove(&*key);
            metadata.remove(&*key);
        }
        for e in &u.errors {
            writeln!(self.log, "{} {} {} {} {}", e.code, e.surface, e.component, e.path, e.message).unwrap();
        }
        let codes: BTreeSet<&str> = u.errors.iter().map(|e| e.code).collect();
        let event = u.event.map(|e| {
            let context = Value::from(e.context.unwrap_or_default());
            let message = e.user_message.filter(|s| !s.is_empty()).map_or(Value::Null, Value::from);
            clean(&Value::from([
                ("name", e.name.into()),
                ("component", e.component.into()),
                ("context", context),
                ("metadata", e.metadata),
                ("userMessage", message),
            ]))
        });
        let tree = self.tree();
        let data = self.core.surface("s").map_or(Value::Null, |s: &Surface| clean(&s.data("/")));
        Value::from([
            ("updated", updated.into()),
            ("metadata", metadata.into()),
            ("destroyed", destroyed.into_iter().map(|id| Value::from(id as f64)).collect::<Vec<_>>().into()),
            ("errors", codes.into_iter().map(Value::from).collect::<Vec<_>>().into()),
            ("events", event.into_iter().collect::<Vec<_>>().into()),
            ("calls", clean(&self.calls.borrow().clone().into())),
            ("tree", tree.into()),
            ("data", data),
        ])
    }
}

/// Writer numbers the nodes of a tree in the order that they come.
struct Writer<'a> {
    s: &'a Surface,
    ids: &'a mut HashMap<NodeId, usize>,
    nodes: &'a mut Vec<NodeId>,
    out: &'a mut Vec<Value>,
}

impl Writer<'_> {
    fn visit(&mut self, id: NodeId) -> Value {
        let n = self.s.node(id).unwrap();
        let number = *self.ids.entry(id).or_insert_with(|| {
            self.nodes.push(id);
            self.nodes.len() - 1
        });
        let at = self.out.len();
        self.out.push(Value::Null);
        let props = self.group(&n.props);
        let mut o = Object::from([
            ("n".into(), (number as f64).into()),
            ("id".into(), n.component.clone().into()),
            ("type".into(), n.kind.clone().into()),
            ("state".into(), n.state.name().into()),
            ("path".into(), n.path.clone().into()),
            ("props".into(), props),
        ]);
        let metadata = clean(&n.metadata);
        if !metadata.is_null() {
            o.insert("metadata".into(), metadata);
        }
        self.out[at] = o.into();
        (number as f64).into()
    }

    fn group(&mut self, props: &polyspec_a2ui::Props) -> Value {
        let all = props.iter().map(|(k, v)| (k.clone(), self.value(v)));
        all.filter(|(_, v)| !v.is_null()).collect::<Object>().into()
    }

    fn value(&mut self, prop: &Prop) -> Value {
        match prop {
            Prop::Plain(v) => clean(v),
            Prop::Node(id) => [("node", self.visit(*id))].into(),
            Prop::Action(_) => [("action", true.into())].into(),
            Prop::List(l) => l.iter().map(|v| self.value(v)).collect::<Vec<_>>().into(),
            Prop::Group(g) => self.group(&g.0),
            Prop::Binding(b) => {
                let (value, writable) = (clean(&b.value), Value::from(b.path.is_some()));
                match (value, &b.path) {
                    (Value::Null, None) => Value::Null,
                    (Value::Null, Some(_)) => [("writable", writable)].into(),
                    (value, _) => [("writable", writable), ("value", value)].into(),
                }
            }
        }
    }
}

fn without(answer: &Value, codes: &[Value]) -> Value {
    let errors = answer.get("errors").as_list().unwrap().iter().filter(|c| !codes.contains(c)).cloned();
    errors.collect::<Vec<_>>().into()
}

#[test]
fn cases() {
    // What this file does with deep values goes down into them too; the core itself is tried on a small stack in limits.rs.
    std::thread::Builder::new().stack_size(1 << 30).spawn(compare).unwrap().join().unwrap();
}

fn compare() {
    let dir = concat!(env!("CARGO_MANIFEST_DIR"), "/../../tests/cases");
    let mut files = ["official", "random", "limits", "wrong"].map(|f| format!("{dir}/{f}.json")).to_vec();
    files.extend(std::env::var("CASES"));
    for file in files {
        let text = std::fs::read_to_string(&file).unwrap();
        // Catalogs keep the order of their keys, so they are read from their own text.
        let raw: HashMap<String, Box<serde_json::value::RawValue>> = serde_json::from_str(&text).unwrap();
        let catalogs: HashMap<String, Box<serde_json::value::RawValue>> = serde_json::from_str(raw["catalogs"].get()).unwrap();
        let all = Value::parse(raw["cases"].get()).unwrap();
        let (mut steps, mut answers) = (0, String::new());
        for case in all.as_list().unwrap().iter() {
            let name = case.word("name");
            let others = case.get("others").as_list().map_or(&[][..], |l| l).iter().map(|k| &**k.as_text().unwrap());
            let used: Vec<&str> = std::iter::once(case.word("catalog")).chain(others).map(|k| catalogs[k].get()).collect();
            let (mut r, mut again) = (Runner::new(&used), Runner::new(&used));
            for (i, step) in case.get("steps").as_list().unwrap().iter().enumerate() {
                let (op, expect) = (step.get("op"), step.get("expect"));
                let got = r.apply(op);
                assert_eq!(got.to_string(), again.apply(op).to_string(), "{name} step {i}: the same input gives another answer");
                assert_eq!(r.log, again.log, "{name} step {i}: the same input gives another order");
                write!(answers, "{name} {i} {got}\n{}", r.log).unwrap();
                (r.log, again.log) = (String::new(), String::new());
                // The official core gives no one answer for these, see tests/oracle/core.mjs.
                let unsure = expect.get("unsure").as_list().map_or(&[][..], |l| l);
                assert_eq!(without(expect, unsure), without(&got, unsure), "{name} step {i} errors\nop {op}");
                for k in ["tree", "data", "events", "calls", "destroyed", "updated", "metadata"] {
                    assert_eq!(expect.get(k).to_string(), got.get(k).to_string(), "{name} step {i} {k}\nop {op}");
                }
                steps += 1;
            }
        }
        let base = file.rsplit('/').next().unwrap();
        println!("{base}: {steps} equal steps");
        if let Ok(out) = std::env::var("ANSWERS") {
            std::fs::write(format!("{out}/{base}.rust.tmp"), answers).unwrap();
        }
    }
}
