//! Resolves A2UI 1.0 messages to a tree of nodes, and lays boxes out. It draws nothing and measures nothing. The Go package beside
//! this one has the same parts under the same names.

/// The contracts of the kit: its components, its tokens and the catalog of its components for A2UI.
pub const COMPONENTS: &str = include_str!("../../../contracts/ui/components.json");
pub const TOKENS: &str = include_str!("../../../contracts/ui/tokens.json");
pub const CATALOG: &str = include_str!("../../../contracts/ui/catalog.json");

mod act;
mod behave;
mod canonical;
mod catalog;
mod check;
mod core;
mod expand;
pub mod layout;
mod node;
mod paint;
mod place;
mod screen;
mod session;
mod value;
mod xid;

/// deep runs one step down into something that nests, on more stack when little is left: no depth of the input ends the program.
pub(crate) fn deep<T>(step: impl FnOnce() -> T) -> T {
    stacker::maybe_grow(256 * 1024, 4 * 1024 * 1024, step)
}

pub use act::room;
pub use behave::Act;
pub use canonical::number;
pub use catalog::Catalog;
pub use core::{Change, ChangeKind, Core, Error, Event, Function, Surface, Update};
pub use expand::{Expander, Piece};
pub use node::{Action, Binding, Node, NodeId, Prop, Props, State};
pub use paint::{Canvas, Color, Colors, Place, Run, SHADOW, View, Words};
pub use place::Measure;
pub use screen::{Screen, Told};
pub use session::Session;
pub use value::{Object, Value};
