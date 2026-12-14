// Writes tests/pieces/cases.json: elements and the pieces that the web package makes of them. Go and Rust must make the same ones.
// node tests/pieces/make.mjs, or with --check to see whether the file is the one of the present contracts.
import { readFileSync, writeFileSync } from "node:fs";
import { Expander } from "../../packages/ts/dist/index.js";
import { maker } from "./elements.mjs";
const at = (path) => new URL(`../../${path}`, import.meta.url), read = (name) => JSON.parse(readFileSync(at(`contracts/ui/${name}.json`)));
const C = read("components"), x = new Expander(C, read("tokens")), FILE = at("tests/pieces/cases.json"), make = maker(C, 20261214, ["", "words", "한글 낱말", "𝒳 🙂", "a\"b\\\n"]);
const elements = [{ component: "Box" }, { component: "Text", props: { margin: 2 } }, { component: "Text", props: { size: "huge" } }, { component: "Text", props: { text: null } }, ...make.each(), ...Array.from({ length: 300 }, () => make.element(3))];
const clean = (v) => Array.isArray(v) ? v.map(clean) : v && typeof v === "object" ? Object.fromEntries(Object.entries(v).filter(([, w]) => w !== undefined && w !== null).map(([k, w]) => [k, clean(w)])) : v;
const text = `[\n${elements.map((e) => { let piece = null; try { piece = clean(x.expand(e)); } catch { /* an error is null */ } return JSON.stringify({ element: e, piece }); }).join(",\n")}\n]\n`;
if (process.argv[2] !== "--check") { writeFileSync(FILE, text); console.log(`${elements.length} cases, ${text.length} bytes`); } else if (readFileSync(FILE, "utf8") !== text) { console.error("tests/pieces/cases.json is not the one of the contracts: make pieces"); process.exit(1); }
