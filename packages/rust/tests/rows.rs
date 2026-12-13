//! Lays a list out as applications have it. `cargo test --release --test rows -- --nocapture` tells the time for 1,000 rows.

use std::rc::Rc;
use std::time::Instant;

use polyspec_a2ui::layout::{Measure, Node, Style, compute};

fn node(set: &[(&str, &str)], children: Vec<Node>) -> Node {
    let mut style = Style::default();
    for (name, value) in set {
        style.set(name, value).unwrap();
    }
    Node::new(style, children)
}

fn text(measure: Measure) -> Node {
    let mut n = node(&[], Vec::new());
    n.measure = Some(measure);
    n
}

/// rows is a column of rows with an icon, a text that takes the room, and a button.
fn rows(count: usize) -> Node {
    let row = |_| {
        let label = node(&[("flex-grow", "1"), ("min-width", "0")], vec![text(Rc::new(|_| (120.0, 16.0, 12.0)))]);
        let (icon, button) = ([("width", "16px"), ("height", "16px")], [("width", "24px"), ("height", "24px")]);
        let set =
            [("display", "flex"), ("align-items", "center"), ("column-gap", "8px"), ("padding-left", "12px"), ("padding-right", "12px")];
        node(&set, vec![node(&icon, Vec::new()), label, node(&button, Vec::new())])
    };
    let set = [("display", "flex"), ("flex-direction", "column"), ("width", "320px"), ("row-gap", "4px")];
    node(&set, (0..count).map(row).collect())
}

/// nest puts boxes of all kinds into each other.
fn nest(depth: usize) -> Node {
    let kinds: [&[(&str, &str)]; 4] = [
        &[("display", "flex")],
        &[("display", "flex"), ("flex-direction", "column"), ("align-items", "center")],
        &[("display", "grid"), ("grid-template-columns", "1fr auto")],
        &[],
    ];
    let leaf = text(Rc::new(|width| if width < 80.0 { (40.0, 32.0, 12.0) } else { (80.0, 16.0, 12.0) }));
    (0..depth).fold(leaf, |n, d| node(kinds[d % kinds.len()], vec![n]))
}

fn boxes(n: &Node) -> Vec<[f64; 4]> {
    let mut out = vec![n.place()];
    out.extend(n.children.iter().flat_map(boxes));
    out
}

/// The same tree gives the same boxes again, also after it had another size in between.
#[test]
fn same_again() {
    for mut tree in [rows(50), nest(16)] {
        compute(&mut tree, 320.0, 800.0);
        let first = boxes(&tree);
        compute(&mut tree, 320.0, 800.0);
        assert_eq!(first, boxes(&tree));
        compute(&mut tree, 150.0, 90.0);
        compute(&mut tree, 320.0, 800.0);
        assert_eq!(first, boxes(&tree));
    }
}

/// A box must not ask its children more often the deeper it stands.
#[test]
fn depth() {
    fn most(n: &Node) -> usize {
        n.children.iter().map(|c| most(c).max(n.inputs())).max().unwrap_or(0)
    }
    let [shallow, deep] = [16, 64].map(|depth| {
        let mut tree = nest(depth);
        compute(&mut tree, 320.0, 800.0);
        most(&tree)
    });
    assert!(deep <= 2 * shallow, "a box gets {deep} inputs at a depth of 64, and {shallow} at 16");
}

#[test]
fn time() {
    let mut tree = rows(1000);
    compute(&mut tree, 320.0, 800.0);
    let start = Instant::now();
    for _ in 0..50 {
        compute(&mut tree, 320.0, 800.0);
    }
    println!("1,000 rows: {:?}", start.elapsed() / 50);
}
