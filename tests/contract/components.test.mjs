import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
const read = (name) => JSON.parse(readFileSync(new URL(`../../contracts/ui/${name}.json`, import.meta.url)));
const T = read("tokens"), C = read("components");
const PIECES = ["box", "text", "icon", "field", "image", "slot", "view"];
const TYPES = ["text", "number", "boolean", "icon", "length", "space", "padding", "choice", "options", "blocks", "child", "children", "action"];
const FIELDS = ["piece", "css", "when", "each", "variants", "children", "text", "runs", "icon", "image", "view", "placeholder", "name", "rows", "secret", "set", "slot", "role", "label", "checked", "value", "press", "drag", "number", "enter", "done", "escape"];
const isColor = (x) => x === "none" || x in T.color || x === "onHue";
const length = (n) => typeof n === "number" && n % T.unit === 0 && n >= 0;
const one = (...values) => (x) => values.includes(x);
const size = (x) => length(x) || x === "auto" || x === "100%" || x === "none" || x === "50%";
const sides = (check) => (x) => Array.isArray(x) && x.length === 4 && x.every(check);
const inSpace = (x) => T.space.includes(x);
const CSS = {
  display: one("grid"), flexDirection: one("row", "column"), flexWrap: one("wrap", "nowrap"), alignItems: one("flex-start", "center", "flex-end", "stretch"), alignSelf: one("stretch"),
  justifyContent: one("flex-start", "center", "flex-end", "space-between"), gap: inSpace, padding: sides(inSpace), flexGrow: one(0, 1), flexShrink: one(0, 1), flexBasis: one(0, "auto"), gridTemplateColumns: () => true,
  width: size, height: size, minWidth: size, maxWidth: size, minHeight: size, maxHeight: size, position: one("absolute"), inset: sides(length), anchor: () => true, overflow: one("hidden", "auto hidden", "hidden auto"),
  background: isColor, color: isColor, divide: isColor, borderColor: isColor, borderWidth: sides(one(0, T.line)), borderStyle: one("dashed"), borderRadius: (x) => x in T.corner, boxShadow: (x) => T.shadow.includes(x), outline: one("focus"),
  textStyle: (x) => x in T.text, fontWeight: (x) => x in T.weight, fontFamily: (x) => T.font.includes(x), textAlign: one("start", "center", "end"), whiteSpace: one("nowrap", "normal", "pre-wrap"), textOverflow: one("ellipsis"), textDecoration: one("line-through"),
  size: (x) => T.icon.includes(x), cursor: one("pointer", "col-resize", "row-resize"), animation: one("turn"), userSelect: one("text"), theme: () => true,
};
/** Every value that a css word can take for the properties of the component. */
function values(v, c, at) {
  if (v === null || typeof v !== "object" || Array.isArray(v)) return [v];
  if ("prop" in v) {
    const p = c.props[v.prop]; assert.ok(p, `${at}: no property ${v.prop}`);
    if (p.type === "choice") return p.values.map((x) => { if (!v.map) return x; assert.ok(x in v.map, `${at}: the map has no ${x}`); return v.map[x]; }).flatMap((x) => values(x, c, at));
    assert.ok(["space", "padding", "length", "text"].includes(p.type), `${at}: ${p.type}`); return p.default === undefined ? [] : [p.default];
  }
  if ("color" in v) { assert.ok(T.part.includes(v.part), `${at}: part ${v.part}`); return values(v.color, c, at); }
  if ("part" in v || "hue" in v || "repeat" in v) { for (const x of Object.values(v)) if (x?.prop) assert.ok(c.props[x.prop], `${at}: no property ${x.prop}`); return []; }
  assert.fail(`${at}: ${JSON.stringify(v)}`);
}
function walk(node, c, at, visit) { visit(node, at); (node.children ?? []).forEach((n, i) => walk(n, c, `${at}/${i}`, visit)); }
const condition = (when, c, at) => { for (const key of Object.keys(when)) assert.ok(key === "state" || key.startsWith("item.") || c.props[key], `${at}: no property ${key}`); };

for (const [name, c] of Object.entries(C)) test(name, () => {
  assert.ok(c.about.endsWith("."), "about is a sentence");
  for (const [prop, p] of Object.entries(c.props)) {
    assert.ok(TYPES.includes(p.type), `${prop}: ${p.type}`); assert.ok(!["id", "component", "weight", "checks", "accessibility"].includes(prop), `${prop} is a name of A2UI`);
    if (p.type === "choice") assert.ok(p.values.includes(p.default), `${prop}: default`);
  }
  const used = new Set(), slots = new Set(), writes = /"(set|open)":"(value|open)"/.test(JSON.stringify(c.root));
  if (writes) { assert.equal(c.props.change?.type, "action", "a value that a person changes has the action change"); used.add("change"); } // the screen runs it
  JSON.stringify(c.root, (key, v) => { if (v?.prop) { assert.ok(c.props[v.prop], `no property ${v.prop}`); used.add(v.prop); } return v; });
  walk(c.root, c, name, (n, at) => {
    assert.ok(PIECES.includes(n.piece), `${at}: piece ${n.piece}`);
    for (const key of Object.keys(n)) assert.ok(FIELDS.includes(key), `${at}: ${key}`);
    if (n.when) { condition(n.when, c, at); Object.keys(n.when).forEach((k) => used.add(k)); }
    if (n.each) used.add(n.each); if (n.slot) { slots.add(n.slot); assert.ok(["child", "children"].includes(c.props[n.slot]?.type), `${at}: slot ${n.slot}`); }
    for (const prop of [n.set, n.press?.set, n.press?.open, n.drag?.set]) if (prop) { assert.ok(c.props[prop], `${at}: no property ${prop}`); used.add(prop); }
    for (const [css, where] of [[n.css ?? {}, at], ...(n.variants ?? []).map((v, i) => [v.css, `${at}, variant ${i}`])]) for (const [word, v] of Object.entries(css)) {
      assert.ok(CSS[word], `${where}: ${word} is not a word of looks`);
      for (const x of values(v, c, `${where}: ${word}`)) assert.ok(CSS[word](x), `${where}: ${word} is ${JSON.stringify(x)}`);
    }
    for (const v of n.variants ?? []) { condition(v.when, c, at); Object.keys(v.when).forEach((k) => used.add(k)); }
  });
  for (const [prop, p] of Object.entries(c.props)) if (p.type === "child" || p.type === "children") assert.ok(slots.has(prop), `nothing shows ${prop}`); else assert.ok(used.has(prop), `nothing reads ${prop}`);
});
test("what a person presses or writes in has a height of the tokens", () => {
  for (const name of ["Button", "Select", "TextField", "Stepper", "ChoicePicker", "Chip", "Tab", "Toggle", "Badge", "Key", "Tooltip", "Slider"]) for (const css of [C[name].root.css, ...(C[name].root.variants ?? []).map((x) => x.css)]) if (typeof css.height === "number") assert.ok(T.control.includes(css.height), `${name}: ${css.height}`);
});
test("no component is the copy of another", () => { const seen = new Map(); for (const [name, c] of Object.entries(C)) { const key = JSON.stringify(c.root); assert.ok(!seen.has(key), `${name} is ${seen.get(key)}`); seen.set(key, name); } });
