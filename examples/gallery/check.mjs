// Opens the gallery in Chrome, measures every box and fails while one is beside the grid: node examples/gallery/check.mjs [folder for pictures]
import { spawn } from "node:child_process";
import { createServer } from "node:http";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { ink, pixels } from "./ink.mjs";
import { extname, join, normalize } from "node:path";
const ROOT = new URL("../../", import.meta.url).pathname, TYPES = { ".html": "text/html", ".json": "application/json", ".mjs": "text/javascript", ".js": "text/javascript" };
const server = createServer((request, response) => { const path = normalize(new URL(request.url, "http://x").pathname); let body; try { body = readFileSync(join(ROOT, path)); } catch (error) { if (error.code !== "ENOENT" && error.code !== "EISDIR") throw error; response.writeHead(404).end(); return; } response.writeHead(200, { "content-type": TYPES[extname(path)] ?? "text/plain" }).end(body); });
await new Promise((ready) => server.listen(0, "127.0.0.1", ready));
const chrome = process.env.CHROME ?? "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", url = `http://127.0.0.1:${server.address().port}/examples/gallery/`;
const run = (width, hash, ...more) => new Promise((done, fail) => {
  const profile = mkdtempSync(join(tmpdir(), "gallery-")); const child = spawn(chrome, ["--headless=new", `--user-data-dir=${profile}`, "--hide-scrollbars", "--virtual-time-budget=4000", `--window-size=${width},${hash === "letters.html" ? 900 : 3600}`, ...more, url + hash], { stdio: ["ignore", "pipe", "ignore"], timeout: 60000 });
  let out = ""; child.stdout.on("data", (data) => { out += data; }); child.on("error", fail); child.on("close", (code) => { rmSync(profile, { recursive: true, force: true }); if (code) fail(new Error(`Chrome ended with ${code}`)); else done(out); });
});
const read = (text) => JSON.parse(text.replaceAll("&quot;", '"').replaceAll("&lt;", "<").replaceAll("&gt;", ">").replaceAll("&amp;", "&"));
// A capital letter, a small letter and a syllable block have their middles at three heights, more than a point apart. The mean of the three is in the
// middle of the line to half a point.
const SCALE = 4, LIMIT = 0.505;
async function letters() {
  const found = /data-report="([^"]*)"/.exec(await run(1280, "letters.html", "--dump-dom")); if (!found) throw new Error("the letters were not drawn");
  const folder = mkdtempSync(join(tmpdir(), "letters-")), file = join(folder, "letters.png"); await run(1280, "letters.html", `--force-device-scale-factor=${SCALE}`, `--screenshot=${file}`); const picture = pixels(readFileSync(file)); rmSync(folder, { recursive: true, force: true });
  const places = read(found[1]), off = []; let worst = 0;
  const styles = new Map();
  for (const place of places) { const rows = ink(picture, SCALE, place); if (!rows) { off.push(`${place.words} has no ink: ${place.style}`); continue; } const key = `${place.style} ${place.part}`; styles.set(key, { ...styles.get(key), [place.words]: (rows[0] + rows[1] - place.height) / 2 }); }
  const sums = { H: 0, x: 0, 한: 0 };
  for (const [style, shapes] of styles) { const mean = (shapes.H + shapes.x + shapes.한) / 3; for (const name in sums) sums[name] += shapes[name] / styles.size; worst = Math.max(worst, Math.abs(mean)); if (!(Math.abs(mean) <= LIMIT)) off.push(`${mean.toFixed(2)} (H ${shapes.H}, x ${shapes.x}, 한 ${shapes.한}): ${style}`); }
  console.log(`letters, mean of all styles: ${Object.entries(sums).map(([name, n]) => `${name} ${n.toFixed(2)}`).join(", ")}`);
  console.log(`letters: ${places.length} drawn, ${off.length} beside the middle, the farthest ${worst.toFixed(2)} points`); for (const line of off.slice(0, 60)) console.log(`  ${line}`); if (off.length) process.exitCode = 1;
}
try {
  await letters();
  // A browser that shows a page larger or smaller gives lengths with parts of a point, so every width is measured at the zooms that people use too.
  for (const [width, zoom] of [[1280, 1], [900, 2], [601, 1], ...[0.67, 0.75, 0.8, 0.9, 1.1, 1.25, 1.33, 1.5, 1.75, 2.2].map((zoom) => [1000, zoom])]) {
    const dom = await run(width, "index.html", "--dump-dom", `--force-device-scale-factor=${zoom}`), found = /data-report="([^"]*)"/.exec(dom); if (!found) throw new Error("the gallery did not finish; open it in a browser to see its error");
    const { count, off } = read(found[1]);
    console.log(`${width} points at ${zoom}: ${count} boxes, ${off.length} beside the grid`); for (const line of off.slice(0, 6)) console.log(`  ${line}`); if (off.length) process.exitCode = 1;
  }
  if (process.argv[2]) for (const mode of ["dark", "light"]) await run(1280, `index.html#${mode}`, `--screenshot=${join(process.argv[2], `${mode}.png`)}`);
} finally { server.close(); }
