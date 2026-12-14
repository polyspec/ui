# Screens

[한국어](screen.ko.md)

An application describes a screen with [A2UI](https://a2ui.org/) 1.0 and its data. A screen of the kit resolves the two to [components](components.md),
and tells the application what a person did. It knows no size and no place.

- **Catalog.** `contracts/ui/catalog.json` is the catalog of the kit, `polyspec:ui`. It is written from `contracts/ui/components.json`, so a component
  exists for A2UI as soon as it is data. On the web the official resolver reads it, in Go and Rust the one of the kit, and all give the same.
- **Name.** An element is named by the `id` of its component. One of a template has the path of its data behind it: `row@/files/2`. A component that stands
  at one path twice has its number behind the second one: `row#2`. An `anchor` names a component: the one at its own path when there is one, else the
  one outside of templates.
- **What may be absent.** A part that is there only sometimes is a template over a list that is empty or has one entry. There is no word for a condition. A
  component whose `children` are all absent is absent itself, so it leaves no gap; only the root stays.
- **Writing.** A value that a person changes is written to the path to which the property is bound, and the application is told the path and the value. A
  property that is not bound cannot be changed: the act does nothing.
- **Change.** Every component with a value that a person changes takes the action `change`, which runs after the value is written. It sees the new value
  at its path.
- **New data.** The words of a field that is being written in stay, whatever data comes, until the writing ends.
- **Data of the application.** The application gives its whole data again whenever it changed. A value that the application changed is the new one. One that
  it did not change stays as the person wrote it. A row of a list is the same row as long as it has the same `key`, wherever it stands; one without a `key` is
  known by its place.
- **Taken values.** `change` and `done` tell a value. The event of `action` takes values, and says which of the data. When the application has done what the event asks, it says so, and every one of them that
  the person did not change since is the one of the application again. So a secret is gone from its field once it is stored, and stays there when it is refused.
- **Actions.** An action gives the application its event with the context of that moment.
- **What an element asks.** A screen tells which event an element would give now: the first of `action`, `change`, `done` and `remove` that it has, with the
  context of now. A value at a path to which a component with `change` binds its `value` is one that a person writes, so it is left out, and a typed secret
  is never told before its action.
- **Nothing to draw.** A component that has not arrived, is unknown or is inside itself is left out, and the resolver reports it.
