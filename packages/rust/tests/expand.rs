//! The cases are written by the web package, so a difference is a difference between the languages.

use polyspec_ui::{Expander, Object, Piece, Value};

fn read(path: &str) -> Value {
    Value::parse(&std::fs::read_to_string(format!("{}/../../{path}", env!("CARGO_MANIFEST_DIR"))).unwrap()).unwrap()
}

fn value(p: &Piece) -> Value {
    let mut o =
        Object::from([("piece".into(), p.kind.clone().into()), ("at".into(), (*p.at).into()), ("css".into(), p.css.clone().into())]);
    let states: Object = [("hover", &p.hover), ("focus", &p.focus)]
        .into_iter()
        .filter(|(_, css)| !css.is_empty())
        .map(|(name, css)| (name.into(), css.clone().into()))
        .collect();
    if !states.is_empty() {
        o.insert("states".into(), states.into());
    }
    if !p.content.is_empty() {
        o.insert("content".into(), p.content.clone().into());
    }
    if !p.children.is_empty() {
        o.insert("children".into(), p.children.iter().map(|p| value(p)).collect::<Vec<_>>().into());
    }
    o.into()
}

#[test]
fn pieces_are_the_ones_of_the_web() {
    let x = Expander::new(&read("contracts/ui/components.json"), &read("contracts/ui/tokens.json")).unwrap();
    let cases = read("tests/pieces/cases.json");
    let cases = cases.as_list().unwrap();
    assert!(cases.len() > 500);
    for (i, c) in cases.iter().enumerate() {
        let got = x.expand(c.get("element")).map_or(Value::Null, |p| value(&p));
        assert!(got == *c.get("piece"), "case {i} {}\n got {got}\nwant {}", c.get("element"), c.get("piece"));
    }
}
