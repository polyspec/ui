// Writes tests/pieces/boxes.json: elements in a room, the box that Chrome gives to every piece, and what it draws for it in order: hover and focus are parts of the list of pieces, hits the piece at every
// point, -1 for none or null beside an edge, and rooms how far a piece scrolls in x and y. Go and Rust must give the same ones. Every letter of
// the test font is a square, so no font counts: node tests/pieces/boxes.mjs, or with --check to see whether the file is the one of the present contracts.
import { spawn } from "node:child_process";
import { createServer } from "node:http";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { extname, join, normalize } from "node:path";
import { maker } from "./elements.mjs";
const ROOT = new URL("../../", import.meta.url).pathname, TYPES = { ".html": "text/html", ".json": "application/json", ".js": "text/javascript", ".css": "text/css" }, FILE = `${ROOT}tests/pieces/boxes.json`;
const components = JSON.parse(readFileSync(`${ROOT}contracts/ui/components.json`)), WORDS = ["X", "XXXX", "XX​XXXXX​XXX", "XXXXXXXXXXXXXXXXXXXXXXXX"], make = maker(components, Number(process.env.SEED ?? 1214), WORDS);
const cases = [...make.each(), ...Array.from({ length: 400 }, () => make.big(Number(process.env.DEPTH ?? 4)))].map((element) => ({ element, width: make.one([96, 240, 400, 900]), height: make.one([60, 300, 700]), dark: make.one([false, true]), hover: make.part(), focus: make.part() }));
for (const c of cases) c.points = Array.from({ length: 12 }, () => [Math.floor(make.part() * c.width), Math.floor(make.part() ** 2 * c.height)]);
const THEMES = Object.fromEntries([...WORDS, "a", "b"].map((name) => [name, { accent: { light: "#0a6", dark: "#1fb" }, text: { light: "#210", dark: "#fed" } }]));
const server = createServer((q, a) => { const path = normalize(new URL(q.url, "http://x").pathname); let body; if (path.endsWith("boxes.tmp.json")) body = JSON.stringify(cases); else if (path.endsWith("themes.json")) body = JSON.stringify(THEMES); else try { body = readFileSync(join(ROOT, path)); } catch { a.writeHead(404).end(); return; } a.writeHead(200, { "content-type": TYPES[extname(path)] ?? "text/plain" }).end(body); });
await new Promise((ready) => server.listen(0, "127.0.0.1", ready));
const profile = mkdtempSync(join(tmpdir(), "boxes-")); let out = "";
await new Promise((done, fail) => { const child = spawn(process.env.CHROME ?? "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", ["--headless=new", `--user-data-dir=${profile}`, "--hide-scrollbars", "--window-size=1000,900", "--virtual-time-budget=20000", "--dump-dom", `http://127.0.0.1:${server.address().port}/tests/pieces/boxes.html`], { stdio: ["ignore", "pipe", "ignore"], timeout: 120000 }); child.stdout.setEncoding("utf8").on("data", (data) => { out += data; }); child.on("error", fail); child.on("close", done); });
server.close(); rmSync(profile, { recursive: true, force: true });
const found = /data-report="([^"]*)"/.exec(out); if (!found) throw new Error(`the boxes were not drawn: ${/data-wrong="([^"]*)"/.exec(out)?.[1]}`); const { boxes, marks, hits, rooms } = JSON.parse(found[1].replaceAll("&quot;", '"').replaceAll("&lt;", "<").replaceAll("&gt;", ">").replaceAll("&nbsp;", "\u00a0").replaceAll("&amp;", "&"));
const text = `[\n${cases.map((c, i) => JSON.stringify({ ...c, boxes: boxes[i], marks: marks[i], hits: hits[i], rooms: rooms[i] })).join(",\n")}\n]\n`;
if (process.argv[2] !== "--check") { writeFileSync(process.env.OUT ?? FILE, text); console.log(`${cases.length} cases, ${boxes.flat().length} boxes, ${marks.flat().length} marks, ${text.length} bytes`); } else if (readFileSync(FILE, "utf8") !== text) { console.error("tests/pieces/boxes.json is not the one of Chrome and the contracts: make pieces"); process.exit(1); }
