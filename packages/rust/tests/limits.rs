//! What has to hold for any size: no depth ends the program, and one changed value changes one node.

use std::time::Instant;

use polyspec_a2ui::{Catalog, Core, Prop, Value};

fn core(body: Value) -> Core {
    let path = concat!(env!("CARGO_MANIFEST_DIR"), "/../../contracts/a2ui/basic_catalog.json");
    let mut c = Core::new();
    c.add_catalog(Catalog::parse(&std::fs::read_to_string(path).unwrap()).unwrap());
    let u = c.receive(&[[("version", "1.0".into()), ("createSurface", body)].into()]);
    assert!(u.errors.is_empty(), "{:?}", u.errors);
    c
}

fn surface(components: Vec<Value>, data: Value) -> Core {
    let id = "https://a2ui.org/specification/v1_0/catalogs/basic/catalog.json";
    core([("surfaceId", "s".into()), ("catalogId", id.into()), ("dataModel", data), ("components", components.into())].into())
}

fn write(path: &str, value: Value) -> Value {
    [("version", "1.0".into()), ("updateDataModel", [("surfaceId", "s".into()), ("path", path.into()), ("value", value)].into())].into()
}

/// small runs on a stack that is smaller than the one of any platform.
fn small(run: fn()) {
    std::thread::Builder::new().stack_size(512 * 1024).spawn(run).unwrap().join().unwrap();
}

const DEEP: usize = 20_000;

#[test]
fn components_nest() {
    small(|| {
        let name = |i: usize| if i == 0 { "root".to_string() } else { format!("c{i}") };
        let column = |i| {
            Value::from([("id", (&*name(i)).into()), ("component", "Column".into()), ("children", vec![(&*name(i + 1)).into()].into())])
        };
        let mut c = surface((0..3000).map(column).collect(), [].into());
        let s = c.surface("s").unwrap();
        let (mut at, mut depth) = (s.root(), 0);
        while let Some(n) = at {
            depth += 1;
            at = match n.props.get("children") {
                Some(Prop::List(l)) => l.first().and_then(|p| if let Prop::Node(id) = p { s.node(*id) } else { None }),
                _ => None,
            };
        }
        assert_eq!(depth, 3001); // the last one waits for its component
        let gone = c.receive(&[[("version", "1.0".into()), ("deleteSurface", [("surfaceId", "s".into())].into())].into()]);
        assert_eq!(gone.changes.len(), 3001);
    });
}

#[test]
fn data_nests() {
    small(|| {
        let json = format!("{}1{}", "[".repeat(DEEP), "]".repeat(DEEP));
        let value = Value::parse(&json).unwrap();
        assert_eq!(value.to_string(), json);
        assert!(value == Value::parse(&json).unwrap());
        let root = [("id", "root".into()), ("component", "Divider".into())].into();
        let mut c = surface(vec![root], [].into());
        for v in [value, 1.0.into(), Value::Null] {
            assert!(c.receive(&[write(&"/a".repeat(DEEP), v)]).errors.is_empty());
        }
    });
}

#[test]
fn one_value_of_1000_rows() {
    let path = |p: &str| Value::from([("@path", p.into())]);
    let text = |id: &str| Value::from([("id", id.into()), ("component", "Text".into()), ("text", path(id))]);
    let list: Vec<Value> = (0..1000).map(|i| [("name", (&*format!("row {i}")).into()), ("note", "n".into())].into()).collect();
    let rows = [("componentId", "row".into()), ("path", "/list".into())];
    let components = vec![
        [("id", "root".into()), ("component", "Column".into()), ("children", rows.into())].into(),
        [("id", "row".into()), ("component", "Row".into()), ("children", vec!["name".into(), "note".into()].into())].into(),
        text("name"),
        text("note"),
    ];
    let start = Instant::now();
    let mut c = surface(components, [("list", list.into())].into());
    println!("open: {:?}", start.elapsed());
    let start = Instant::now();
    for i in 0..100 {
        let u = c.receive(&[write("/list/500/name", f64::from(i).into())]);
        assert_eq!(u.changes.len(), 1);
    }
    println!("one value: {:?}", start.elapsed() / 100);
}
