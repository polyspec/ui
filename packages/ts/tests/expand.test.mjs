import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { Expander } from "../dist/index.js";
const read = (name) => JSON.parse(readFileSync(new URL(`../../../contracts/ui/${name}.json`, import.meta.url)));
const C = read("components"), x = new Expander(C, read("tokens"));
const all = (piece) => [piece, ...(piece.children ?? []).flatMap(all)];
const SAMPLE = { text: "words", number: 3, icon: "plus", length: 40, space: 8, padding: [2, 2, 2, 2], options: [{ value: "a", label: "A" }, { value: "b", label: "B", icon: "plus", note: "2" }], blocks: [{ kind: "paragraph", runs: [{ text: "a" }, { text: "b", strong: true }] }], child: { component: "Text", props: { text: "in" } }, children: [{ component: "Text", props: { text: "in" } }], action: { event: { name: "go" } } };

for (const [name, c] of Object.entries(C)) test(`${name}: every value of every property gives whole pieces`, () => {
  const full = Object.fromEntries(Object.entries(c.props).filter(([, p]) => SAMPLE[p.type] !== undefined).map(([k, p]) => [k, SAMPLE[p.type]]));
  for (const base of [{}, full]) for (const [prop, p] of [["", {}], ...Object.entries(c.props)]) for (const v of p.values ?? (p.type === "boolean" ? [true, false] : [undefined])) {
    const root = x.expand({ component: name, props: prop ? { ...base, [prop]: v } : base });
    for (const piece of all(root)) { assert.ok(!JSON.stringify(piece).includes('"prop"') && !JSON.stringify(piece.css).includes('"item"'), JSON.stringify(piece)); assert.equal(JSON.stringify(piece.css).includes("null"), false, JSON.stringify(piece.css)); }
  }
});
test("equal input gives equal pieces", () => { const e = { component: "Button", props: { label: "Go" } }; assert.deepEqual(x.expand(e), x.expand(e)); });
test("a later variant goes over an earlier one, and a state keeps only what it changes", () => {
  const button = x.expand({ component: "Button", props: { label: "Go", form: "solid", tone: "danger", size: "large" } });
  assert.equal(button.css.background, "danger"); assert.equal(button.css.height, 36); assert.deepEqual(button.states, { focus: { outline: "focus" } });
  assert.deepEqual(x.expand({ component: "Button", props: { label: "Go" } }).states, { hover: { background: "raised" }, focus: { outline: "focus" } });
});
test("a button without a label is as wide as high in every size", () => { for (const size of C.Button.props.size.values) { const { css } = x.expand({ component: "Button", props: { icon: "plus", name: "Add", size } }); assert.equal(css.width, css.height, size); } });
test("the option of the value is the chosen one", () => {
  const picker = x.expand({ component: "ChoicePicker", props: { options: SAMPLE.options, value: "b" } });
  assert.deepEqual(picker.children.map((o) => o.content.checked), [false, true]); assert.deepEqual(picker.children[1].content.press, { set: "value", to: "b" });
  assert.equal(x.expand({ component: "Select", props: { options: SAMPLE.options, value: "b" } }).children[0].content.text, "B");
});
test("a share is the place of the value between its ends", () => {
  const [before, , after] = x.expand({ component: "Slider", props: { value: 5, min: 0, max: 20 } }).children; assert.deepEqual([before.css.flexGrow, after.css.flexGrow], [{ share: 0.25 }, { share: 0.75 }]);
  for (const value of [-1, 2]) assert.ok([0, 1].includes(x.expand({ component: "Progress", props: { value } }).children[0].css.width.share));
});
test("weight gives a component its share of the room", () => assert.equal(x.expand({ component: "Text", weight: 2, props: { text: "a" } }).css.flexGrow, 2));
test("what the contract does not know is an error", () => {
  assert.throws(() => x.expand({ component: "Box" }), /no component Box/); assert.throws(() => x.expand({ component: "Text", props: { margin: 2 } }), /no property margin/); assert.throws(() => x.expand({ component: "Text", props: { size: "huge" } }), /not one of/);
});
