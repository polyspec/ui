import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
const T = JSON.parse(readFileSync(new URL("../../contracts/ui/tokens.json", import.meta.url)));
const even = (n) => n % T.unit === 0;

test("every length is on the grid and every scale rises", () => {
  for (const n of [T.layer.gap, T.layer.edge, T.move.arrow]) assert.ok(T.space.includes(n)); assert.ok(even(T.move.scroll));
  for (const list of [T.space, T.icon, T.control]) { assert.ok(list.every(even), String(list)); assert.deepEqual(list, [...new Set(list)].sort((a, b) => a - b)); }
  for (const [name, [size, line]] of Object.entries(T.text)) { assert.ok(even(line), name); assert.ok(line >= size * 1.35, `${name}: the line is too low`); }
  for (const [name, n] of Object.entries(T.corner)) assert.ok(name === "full" || even(n), name);
});
test("no component has a name that A2UI keeps", () => { for (const name of ["Surface", "Placeholder"]) assert.ok(!(name in JSON.parse(readFileSync(new URL("../../contracts/ui/components.json", import.meta.url))))); });
test("what stands in the middle of another keeps the grid", () => { for (const n of [...T.icon, ...T.control, ...Object.values(T.text).map(([, line]) => line)]) assert.equal(n % (2 * T.unit), 0, String(n)); });
test("the text of a control fits in the control", () => { for (const h of T.control) assert.ok(Math.min(...Object.values(T.text).map(([, line]) => line)) <= h); });
const channel = (hex) => [1, 3, 5].map((i) => Number.parseInt(hex.slice(i, i + 2), 16) / 255).map((v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
const light = (hex) => { const [r, g, b] = channel(hex); return 0.2126 * r + 0.7152 * g + 0.0722 * b; };
const contrast = (a, b) => { const [x, y] = [light(a), light(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };
test("texts can be read on every ground of the default theme", () => {
  for (const mode of ["light", "dark"]) {
    for (const ground of ["page", "panel", "sunken", "raised"]) for (const text of ["text", "soft", "muted"]) assert.ok(contrast(T.color[text][mode], T.color[ground][mode]) >= 4.5, `${mode}: ${text} on ${ground} is ${contrast(T.color[text][mode], T.color[ground][mode]).toFixed(2)}`);
    assert.ok(contrast(T.color.onAccent[mode], T.color.accent[mode]) >= 4.5, `${mode}: onAccent`);
  }
});
