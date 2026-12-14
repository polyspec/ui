//! Every screen gives the components that the official resolver gives on the web after every step, and the application is told the same.

use polyspec_ui::{Act, Object, Screen, Told, Value};

fn read(path: &str) -> String {
    std::fs::read_to_string(format!("../../{path}")).unwrap()
}

#[test]
fn screens_are_the_ones_of_the_web() {
    let (components, catalog) = (Value::parse(&read("contracts/ui/components.json")).unwrap(), read("contracts/ui/catalog.json"));
    let cases = Value::parse(&read("tests/screen/cases.json")).unwrap();
    for c in cases.as_list().unwrap().iter() {
        let mut s = Screen::new("s", &components, &catalog).unwrap();
        for (i, step) in c.get("steps").as_list().unwrap().iter().enumerate() {
            let list = |k: &str| step.get(k).as_list().cloned().unwrap_or_default();
            s.receive(&list("messages"));
            if !step.get("give").is_null() {
                s.give(step.get("give"));
            }
            let acts = list("acts");
            let act = |a: &Value| {
                let at = a.word("at").into();
                match a.get("set").as_text() {
                    Some(set) => Act::Set { at, set: set.clone(), to: a.get("to").clone(), held: *a.get("held") == true.into() },
                    None => Act::Run { at, action: a.get("action").clone() },
                }
            };
            let (done, _) = s.act(&acts.iter().map(act).collect::<Vec<_>>());
            let events: Vec<Object> =
                done.iter().filter_map(|t| if let Told::Event(e) = t { Some(e.takes.clone()) } else { None }).collect();
            let told = |t: Told| -> Value {
                match t {
                    Told::Write { path, value } => Object::from([("path".into(), path.into()), ("value".into(), value)]).into(),
                    Told::Event(e) => Object::from([
                        ("event".into(), e.name.into()),
                        ("context".into(), e.context.unwrap_or_default().into()),
                        ("takes".into(), e.takes.into()),
                    ])
                    .into(),
                }
            };
            let told: Value = done.into_iter().map(told).collect::<Vec<_>>().into();
            assert_eq!(told, *step.get("told"), "{} step {i} tells", c.word("name"));
            for takes in events.iter().filter(|_| *step.get("taken") == true.into()) {
                s.taken(takes);
            }
            assert_eq!(s.element().unwrap_or_default(), *step.get("then"), "{} step {i}", c.word("name"));
            for (at, asks) in step.get("asks").as_object().unwrap().iter() {
                let e = s.asks(at).unwrap();
                let got = Object::from([("event".into(), e.name.into()), ("context".into(), e.context.unwrap_or_default().into())]);
                assert_eq!(Value::from(got), *asks, "{} step {i}: {at}", c.word("name"));
            }
        }
    }
}
