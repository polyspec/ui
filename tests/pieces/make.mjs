// Writes tests/pieces/cases.json: elements and the pieces that the web package makes of them. Go and Rust must make the same ones.
// node tests/pieces/make.mjs, or with --check to see whether the file is the one of the present contracts.
import { readFileSync, writeFileSync } from "node:fs";
import { Expander } from "../../packages/ts/dist/index.js";
const at = (path) => new URL(`../../${path}`, import.meta.url), read = (name) => JSON.parse(readFileSync(at(`contracts/ui/${name}.json`)));
const C = read("components"), x = new Expander(C, read("tokens")), FILE = at("tests/pieces/cases.json");
let seed = 20261214; const next = () => (seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0) / 2 ** 32, one = (list) => list[Math.floor(next() * list.length)];
const WORDS = ["", "words", "한글 낱말", "𝒳 🙂", "a\"b\\\n"], OPTIONS = [{ value: "a", label: "A" }, { value: "b", label: "B", icon: "plus", note: "2" }, { value: 3, label: "셋" }, { label: "none" }];
const element = (deep) => ({ component: deep ? one(Object.keys(C)) : "Text", props: {}, ...(next() < 0.2 ? { weight: one([0, 1, 2.5]) } : {}) });
const VALUE = {
  text: () => one([...WORDS, "a", "b"]), number: () => one([0, -1, 0.1, 0.3, 1, 3, 7, 1e21]), icon: () => one(["plus", "gear"]), length: () => one([0, 40, 320]), space: () => one([0, 8]), padding: () => [2, 4, 6, 8],
  boolean: () => next() < 0.5, options: () => OPTIONS.slice(Math.floor(next() * 4)), action: () => ({ event: { name: "go", context: { n: 1 } } }),
  child: (deep) => fill(element(deep - 1), deep - 1), children: (deep) => Array.from({ length: Math.floor(next() * 4) }, () => fill(element(deep - 1), deep - 1)),
  blocks: () => [{ kind: "paragraph", runs: [{ text: "a" }, { text: "b", strong: true }] }, { kind: "code", runs: [{ text: "x" }] }],
};
const unknown = new Set(), give = (p, deep) => { if (p.values) return one(p.values); const make = VALUE[p.type]; if (!make) { unknown.add(p.type); return undefined; } return make(deep); };
function fill(e, deep) { for (const [name, p] of Object.entries(C[e.component].props)) if (next() < 0.5) { if (deep <= 0 && p.type.startsWith("child")) continue; const v = give(p, deep); if (v !== undefined) e.props[name] = v; } return e; }
const elements = [{ component: "Box" }, { component: "Text", props: { margin: 2 } }, { component: "Text", props: { size: "huge" } }, { component: "Text", props: { text: null } }];
for (const [component, c] of Object.entries(C)) for (const [name, p] of Object.entries(c.props)) for (const v of p.values ?? (p.type === "boolean" ? [true, false] : [give(p, 1)])) if (v !== undefined) { const base = fill({ component, props: {} }, 1); elements.push({ component, props: { ...base.props, [name]: v } }); }
for (let i = 0; i < 300; i++) elements.push(fill(element(3), 3));
if (unknown.size) throw new Error(`no value for properties of type ${[...unknown].join(", ")}`);
const clean = (v) => Array.isArray(v) ? v.map(clean) : v && typeof v === "object" ? Object.fromEntries(Object.entries(v).filter(([, w]) => w !== undefined && w !== null).map(([k, w]) => [k, clean(w)])) : v;
const text = `[\n${elements.map((e) => { let piece = null; try { piece = clean(x.expand(e)); } catch { /* an error is null */ } return JSON.stringify({ element: e, piece }); }).join(",\n")}\n]\n`;
if (process.argv[2] !== "--check") { writeFileSync(FILE, text); console.log(`${elements.length} cases, ${text.length} bytes`); } else if (readFileSync(FILE, "utf8") !== text) { console.error("tests/pieces/cases.json is not the one of the contracts: make pieces"); process.exit(1); }
