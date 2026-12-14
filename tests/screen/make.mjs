// Writes the screens that Go and Rust must resolve as the web does with the official resolver: the components after every step, and what the
// application is told. With --check it only compares.
import { readFileSync, writeFileSync } from "node:fs";
import { Screen } from "../../packages/ts/dist/screen.js";
const read = (p) => JSON.parse(readFileSync(new URL(`../../contracts/ui/${p}.json`, import.meta.url))), file = new URL("cases.json", import.meta.url);
const components = read("components"), catalog = read("catalog"), path = (p) => ({ "@path": p }), event = (name, context = {}) => ({ event: { name, context } });
const create = (list, dataModel) => ({ version: "1.0", createSurface: { surfaceId: "s", catalogId: "polyspec:ui", components: list, dataModel } });
const data = (value, p = "/") => ({ version: "1.0", updateDataModel: { surfaceId: "s", path: p, value } });
const parts = [{ name: "a", state: [{ text: "ok", tone: "ok" }], run: [], on: true }, { name: "b", state: [{ text: "old", tone: "warn" }], run: [{ label: "Install" }], on: false }];
const CASES = {
  "a list with parts that may be absent": { messages: [create([
    { id: "root", component: "Column", children: ["head", "list"], gap: 12 }, { id: "head", component: "Row", children: ["words", "space", "all"], padding: [0, 8, 0, 8] },
    { id: "words", component: "Text", text: path("/summary"), tone: path("/tone"), weight: 2 }, { id: "space", component: "Space" }, { id: "all", component: "Button", label: "All", form: "solid", disabled: path("/done"), action: event("install", { names: path("/open") }) },
    { id: "list", component: "List", children: { componentId: "part", path: "/parts" } }, { id: "part", component: "Item", title: path("name"), trail: "trail" },
    { id: "trail", component: "Row", children: ["states", "runs", "on"] }, { id: "states", component: "Row", children: { componentId: "state", path: "state" } }, { id: "state", component: "Badge", text: path("text"), tone: path("tone") },
    { id: "runs", component: "Row", children: { componentId: "run", path: "run" } }, { id: "run", component: "Button", label: path("label"), size: "small", action: event("install", { names: path("/open") }) }, { id: "on", component: "Toggle", value: path("on"), name: path("name") },
  ], { summary: "1 of 2", tone: "warn", done: false, open: ["b"], parts })],
  steps: [{ acts: [{ at: "on@/parts/1", set: "value", to: true }] }, { acts: [{ at: "run@/parts/1/run/0", action: { of: "run@/parts/1/run/0", run: "action" } }] }, { messages: [data([], "/parts/1/run")] }, { acts: [{ at: "run@/parts/1/run/0", action: { of: "run@/parts/1/run/0", run: "action" } }] }, { messages: [data({ summary: "none", tone: "ok", done: true, open: [], parts: [] })] }] },
  "a form": { messages: [create([
    { id: "root", component: "Column", children: ["name", "kind", "size", "fixed", "menu", "tip"], scroll: true }, { id: "name", component: "TextField", value: path("/name"), placeholder: "name", action: event("save", { name: path("/name") }) },
    { id: "kind", component: "Select", value: path("/kind"), options: path("/kinds") }, { id: "size", component: "Slider", value: path("/size"), min: 10, max: 20 }, { id: "fixed", component: "Toggle", value: true },
    { id: "menu", component: "Popover", child: "words", anchor: "kind", close: event("close") }, { id: "words", component: "Text", text: "menu" }, { id: "tip", component: "Tooltip", text: "tip", anchor: "size" },
  ], { name: "", kind: "a", kinds: [{ value: "a", label: "A" }, { value: "b", label: "B" }], size: 12 })],
  steps: [{ acts: [{ at: "name", set: "value", to: "x" }, { at: "name", action: { of: "name", run: "action" } }] }, { acts: [{ at: "kind", set: "value", to: "b" }] }, { acts: [{ at: "size", set: "value", to: 13, held: true }, { at: "size", set: "value", to: 14 }] }, { acts: [{ at: "fixed", set: "value", to: false }] }, { acts: [{ at: "menu", action: { of: "menu", run: "close" } }] }, { acts: [{ at: "gone", set: "value", to: 1 }] }] },
  "what runs after a change": { messages: [create([
    { id: "root", component: "Column", children: ["name", "rows"] }, { id: "name", component: "TextField", value: path("/name"), change: event("name", { name: path("/name") }), done: event("done", { name: path("/name") }) },
    { id: "rows", component: "Column", children: { componentId: "row", path: "/rows" } }, { id: "row", component: "Toggle", value: path("on"), change: event("turn", { name: path("name"), on: path("on") }) },
  ], { name: "", rows: [{ name: "a", on: false }] })],
  steps: [{ acts: [{ at: "name", set: "value", to: "x" }] }, { acts: [{ at: "name", set: "value", to: "xy" }, { at: "name", action: { of: "name", run: "done" } }] }, { acts: [{ at: "row@/rows/0", set: "value", to: true }] }] },
  "what a person wrote stays until the application changes or takes it": { messages: [create([
    { id: "root", component: "Column", children: ["name", "rows"] }, { id: "name", component: "TextField", value: path("/name"), change: event("name", { name: path("/name") }) }, { id: "rows", component: "Column", children: { componentId: "row", path: "/rows" } },
    { id: "row", component: "Row", children: ["label", "secret", "set"] }, { id: "label", component: "Text", text: path("label") }, { id: "secret", component: "TextField", value: path("typed"), secret: true }, { id: "set", component: "Button", label: "Set", action: event("set", { id: path("key"), value: path("typed"), fixed: 1 }) },
  ], { name: "", rows: [{ key: "a", label: "A", typed: "" }, { key: "b", label: "B", typed: "" }] })],
  steps: [
    { acts: [{ at: "secret@/rows/1", set: "value", to: "x" }, { at: "name", set: "value", to: "n" }] },
    { give: { name: "", rows: [{ key: "b", label: "B2", typed: "" }, { key: "c", label: "C", typed: "" }] } },
    { give: { name: "m", rows: [{ key: "b", label: "B2", typed: "" }, { key: "c", label: "C", typed: "" }] } },
    { acts: [{ at: "set@/rows/0", action: { of: "set@/rows/0", run: "action" } }], taken: true },
    { acts: [{ at: "secret@/rows/1", set: "value", to: "y" }, { at: "set@/rows/1", action: { of: "set@/rows/1", run: "action" } }, { at: "secret@/rows/1", set: "value", to: "yz" }], taken: true },
    { give: { name: "m", rows: [{ key: "b", label: "B2", typed: "" }, { key: "c", label: "C", typed: "z" }] } },
    { give: { name: "m", rows: [] } },
  ] },
  "an anchor inside of a template": { messages: [create([
    { id: "root", component: "Column", children: { componentId: "row", path: "/rows" } }, { id: "row", component: "Row", children: ["open", "menus"] }, { id: "open", component: "Button", label: path("name"), action: event("open") },
    { id: "menus", component: "Popover", anchor: "open", child: "same" }, { id: "same", component: "Text", text: path("name") },
  ], { rows: [{ name: "a" }, { name: "b" }] })], steps: [{ messages: [data("c", "/rows/0/name")] }, { messages: [data([{ name: "z" }], "/rows")] }] },
  "what cannot be drawn is left out": { messages: [create([{ id: "root", component: "Column", children: ["here", "later", "here", "in"] }, { id: "here", component: "Text", text: "here" }, { id: "in", component: "Panel", child: "missing" }], {})],
    steps: [{ messages: [{ version: "1.0", updateComponents: { surfaceId: "s", components: [{ id: "later", component: "Text", text: path("/none") }] } }] }] },
  "nothing before the root arrives": { messages: [create([{ id: "other", component: "Space" }], {})], steps: [{ messages: [{ version: "1.0", updateComponents: { surfaceId: "s", components: [{ id: "root", component: "Space" }] } }] }] },
};
const out = [];
for (const [name, { messages, steps }] of Object.entries(CASES)) {
  let told = []; const screen = new Screen("s", components, catalog, (t) => told.push(t), () => {}), all = [];
  for (const step of [{ messages }, ...steps]) {
    told = []; if (step.messages) screen.receive(...structuredClone(step.messages)); if (step.give) screen.give(structuredClone(step.give)); for (const act of step.acts ?? []) { screen.do(act); await new Promise((r) => setTimeout(r, 0)); }
    if (step.taken) for (const t of told) if (t.takes) screen.taken(t.takes);
    const then = structuredClone(screen.element() ?? null), asks = {};
    const each = (e) => { if (!e) return; const a = screen.asks(e.id); if (a) asks[e.id] = a; for (const v of Object.values(e.props).flat()) if (v?.component) each(v); };
    each(then); all.push({ ...step, then, told, asks: structuredClone(asks) });
  }
  out.push({ name, steps: all });
}
const text = `[\n${out.map((c) => JSON.stringify(c)).join(",\n")}\n]\n`;
if (process.argv.includes("--check")) { if (readFileSync(file, "utf8") !== text) { console.error("tests/screen/cases.json is not what the web gives"); process.exit(1); } } else writeFileSync(file, text);
console.log(`${out.length} screens, ${out.reduce((n, c) => n + c.steps.length, 0)} steps`);
