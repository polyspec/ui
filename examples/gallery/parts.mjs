// One sample of every component, with the properties whose values the gallery shows side by side.
export const h = (component, props = {}, weight) => ({ component, props, ...(weight === undefined ? {} : { weight }) });
export const text = (words, props = {}, weight) => h("Text", { text: words, ...props }, weight);
const options = [{ value: "a", label: "First" }, { value: "b", label: "Second" }, { value: "c", label: "Third" }];
const few = () => [h("Badge", { text: "One" }), h("Badge", { text: "Two", tone: "accent" }), h("Badge", { text: "Three", tone: "ok" })];
const go = { event: { name: "go" } };
export const PARTS = {
  Layout: {
    Row: [[{ children: few() }, "start"], [{ children: few(), justify: "between" }, "between"], [{ children: few(), justify: "end", gap: 2 }, "end, gap 2"]],
    Column: [[{ children: few(), align: "start", gap: 4 }, "start"], [{ children: [text("One"), text("Two")], gap: 0, lines: true }, "lines"]],
    Grid: [[{ column: 80, children: [1, 2, 3, 4, 5].map((n) => h("Panel", { ground: "raised", corner: "small", child: text(String(n), { align: "center" }) })) }, "as many as fit"]],
    Space: [[{}, "between two", (c) => h("Row", { children: [text("Left"), c, text("Right")] })]],
    Divider: [[{}, "line"], [{ label: "Today" }, "with words"], [{ axis: "vertical" }, "vertical", (c) => h("Row", { children: [text("A"), c, text("B")] })]],
    Panel: [...["page", "panel", "sunken", "raised", "accent", "warn"].map((ground) => [{ ground, line: ground === "page" ? "all" : "none", corner: "medium", child: h("Row", { padding: [8, 12, 8, 12], children: [text(ground)] }) }, null]), ...["api", "worker"].map((seed) => [{ seed, corner: "medium", child: h("Row", { padding: [8, 12, 8, 12], children: [text(`the color of ${seed}`)] }) }, null]), [{ theme: "forest", ground: "page", line: "all", corner: "medium", child: h("Row", { padding: [8, 12, 8, 12], children: [text("another theme"), h("Badge", { text: "Accent", tone: "accent" })] }) }, null]],
  },
  Content: {
    Text: [...["display", "heading", "title", "body", "small", "caption"].map((size) => [{ size, text: `${size}: The same on every screen` }, null]), [{ text: "These words can be chosen and copied.", selectable: true }, null], [{ text: "A long text in one line ends with three dots where its room ends, as here in this narrow card.", lines: "one" }, "one line"]],
    Icon: [[{ name: "settings" }, "small"], [{ name: "star", size: "large", tone: "warn" }, "large"], [{ name: "refresh", tone: "accent", turning: true }, "turning"]],
    Image: [[{ url: "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='120' height='60'%3E%3Crect width='120' height='60' fill='%237b82ff'/%3E%3Ccircle cx='90' cy='20' r='10' fill='%23fff'/%3E%3Cpath d='M0 60l40-34 26 22 20-12 34 24z' fill='%23333a80'/%3E%3C/svg%3E", description: "Hills", width: 120, height: 60 }, null]],
    Dot: ["neutral", "accent", "ok", "warn", "danger"].map((tone) => [{ tone, label: tone }, tone]),
    Avatar: ["Nora", "Weather", "Lab"].map((name) => [{ text: name[0], seed: name }, name]),
    Badge: [["neutral", "3"], ["accent", "New"], ["ok", "Ready"], ["warn", "Differs"], ["danger", "Missing"]].map(([tone, words]) => [{ tone, text: words, ...(tone === "ok" ? { icon: "ok" } : tone === "warn" ? { icon: "warn" } : {}) }, tone]),
    Key: [[{ text: "⌘K" }, null], [{ text: "Enter" }, null]],
    Progress: [[{ value: 0.6, label: "Copied" }, "0.6"]],
    RichText: [[{ blocks: [{ kind: "paragraph", runs: [{ text: "Words can be " }, { text: "strong", strong: true }, { text: " or " }, { text: "code", code: true }, { text: "." }] }, { kind: "item", runs: [{ text: "An item of a list" }] }, { kind: "code", runs: [{ text: "go test ./..." }] }] }, null]],
  },
  Controls: {
    Button: [[{ label: "Save", form: "solid" }, "solid"], [{ label: "Check again", icon: "refresh" }, "outline"], [{ label: "Cancel", form: "plain" }, "plain"], [{ label: "Read more", form: "link" }, "link"], [{ label: "Delete", tone: "danger" }, "danger"], [{ icon: "settings", name: "Settings", form: "plain" }, "icon"], [{ label: "Small", size: "small" }, "small"], [{ label: "Large", size: "large" }, "large"], [{ label: "Off", disabled: true }, "disabled"]],
    Toggle: [[{ value: true, name: "On" }, "on"], [{ name: "Off" }, "off"], [{ value: true, name: "Off", disabled: true }, "disabled"]],
    CheckBox: [[{ label: "Keep a copy", value: true }, "in"], [{ label: "Tell me" }, "out"]],
    ChoicePicker: [[{ options, value: "a", name: "Order" }, "segments"], [{ options: options.map((o, i) => ({ ...o, note: String(i + 2) })), value: "b", form: "chips", name: "Kind" }, "chips"]],
    Select: [[{ options, value: "b", name: "Order" }, null]],
    TextField: [[{ placeholder: "Find", icon: "search", key: "⌘F", name: "Find" }, "find"], [{ value: "htp://", mono: true, invalid: true, name: "Address" }, "invalid"], [{ value: "Two lines\nof words", rows: 3, name: "Note" }, "rows"]],
    Stepper: [[{ value: 13, unit: "px", name: "Size" }, "buttons"], [{ value: 13, unit: "px", name: "Size", form: "plain" }, "plain"]],
    Slider: [[{ value: 30, name: "Corner" }, "30"]],
    Chip: [[{ text: "files" }, null], [{ text: "network", removable: true, remove: go }, "removable"], [{ text: "gone", tone: "missing" }, "missing"]],
    Tab: [[{ label: "Notes", selected: true, closable: true }, "selected"], [{ label: "Log", closable: true }, "other"], [{ label: "main", selected: true, tone: "accent", mono: true }, "accent"]],
  },
  Groups: {
    Item: [[{ title: "Look", icon: "sun", selected: true, action: go }, "selected"], [{ title: "Updates", icon: "refresh", trail: h("Badge", { text: "3", tone: "warn" }), action: go }, "with a badge"], [{ title: "weather", text: "~/Projects/weather", lead: h("Avatar", { text: "W", seed: "Weather" }), trail: text("Yesterday", { size: "small", tone: "muted" }), action: go }, "two lines"]],
    List: [[{ name: "Files", children: ["src", "docs", "README.md"].map((title) => h("Item", { title, icon: title.includes(".") ? "file" : "folder" })) }, null]],
    Field: [[{ label: "Mode", help: "Light, dark or the one of the system.", child: h("Select", { options: [{ value: "d", label: "Dark" }], value: "d", name: "Mode" }) }, null], [{ label: "Address", error: "It starts with https://.", wide: true, child: h("TextField", { value: "htp://", invalid: true, name: "Address" }) }, "wide"]],
    Section: [[{ title: "Theme", text: "Gives the colors.", note: "Saved at once.", children: [h("List", { children: [h("Field", { label: "Dark", child: h("Toggle", { value: true, name: "Dark" }) })] })] }, "open"], [{ title: "More", foldable: true, open: false }, "folded"]],
  },
  Over: {
    Dialog: [[{ title: "Delete 2 files?", child: text("They go to the trash."), actions: [h("Button", { label: "Cancel" }), h("Button", { label: "Delete", form: "solid", tone: "danger" })] }, null, (c) => h("Frame", { height: 200, child: c })]],
    Layer: [[{ name: "Done", place: "bottom-end", child: h("Panel", { floating: true, line: "all", corner: "medium", child: h("Row", { padding: [8, 12, 8, 12], children: [text("Saved.")] }) }) }, null, (c) => h("Frame", { height: 80, child: c })], [{ name: "Find", scrim: true, child: h("Panel", { floating: true, line: "all", corner: "large", width: 240, child: h("Column", { padding: [8, 8, 8, 8], children: [text("Find a command")] }) }) }, null, (c) => h("Frame", { height: 80, child: c })]],
    Popover: [[{ name: "Menu", child: h("Column", { gap: 0, children: [h("Item", { title: "Rename", action: go }), h("Item", { title: "Close", action: go })] }) }, null, (c) => h("Frame", { height: 80, child: c })]],
    Tooltip: [[{ text: "Full window", key: "⌘⇧F" }, null, (c) => h("Frame", { height: 32, child: c })]],
    Splitter: [[{}, "drag", (c) => h("Row", { align: "stretch", gap: 0, children: [h("Panel", { ground: "raised", child: text("A", { align: "center" }) }, 1), c, h("Panel", { ground: "raised", child: text("B", { align: "center" }) }, 1)] })]],
    View: [[{ source: "terminal", name: "Terminal" }, null, (c) => h("Frame", { height: 64, child: c })]],
  },
};
/** Another theme, as an application gives it. */
export const THEMES = { forest: { page: { light: "#f3f8f1", dark: "#101a12" }, text: { light: "#17301c", dark: "#dcebdc" }, accent: { light: "#2f7a3d", dark: "#7bd08a" }, edge: { light: "#b9d2bd", dark: "#33523a" } } };
