// Makes the trees that differ from Chrome as small as they can be: node shrink.mjs <from> <count> [how many].
import {execFileSync, spawnSync} from 'node:child_process'; import {existsSync, readFileSync, rmSync, writeFileSync} from 'node:fs'; import {fileURLToPath} from 'node:url';
const root = fileURLToPath(new URL('../..', import.meta.url)), tmp = n => `${root}/tests/cases/shrink-${n}.tmp`;
const parse = html => { const out = [], stack = [{children: out}]; for (const m of html.matchAll(/<div([^>]*)>|<\/div>|([^<]+)/g)) { const top = stack.at(-1); if (m[2]) top.text = m[2]; else if (m[0] === '</div>') stack.pop(); else { const n = {style: /style="([^"]*)"/.exec(m[1])[1].split(';').map(x => x.trim()).filter(Boolean), children: []}; top.children.push(n); stack.push(n); } } return out[0]; };
const print = (n, d = 0) => `<div${d ? '' : ' id="test-root"'} style="${n.style.map(s => `${s};`).join(' ')}">${n.text ?? n.children.map(c => print(c, d + 1)).join('')}</div>`;
const copy = n => ({...n, style: [...n.style], children: n.children.map(copy)});
function* smaller(tree) {
  const paths = []; const walk = (n, p) => { paths.push(p); n.children.forEach((c, i) => walk(c, [...p, i])); }; walk(tree, []);
  const at = (t, p) => p.reduce((n, i) => n.children[i], t);
  for (const p of paths) {
    if (p.length) { const t = copy(tree); at(t, p.slice(0, -1)).children.splice(p.at(-1), 1); yield t; const u = copy(tree), parent = at(u, p.slice(0, -1)); parent.children.splice(p.at(-1), 1, ...parent.children[p.at(-1)].children); yield u; }
    
    const n = at(tree, p); for (let i = 0; i < n.style.length; i++) if (!/^display: flex/.test(n.style[i]) && !(p.length === 0 && /^(width|height)/.test(n.style[i]))) { const t = copy(tree); at(t, p).style.splice(i, 1); yield t; if (/^display/.test(n.style[i])) { const u = copy(tree); at(u, p).style[i] = 'display: flex'; yield u; } }
    if (n.text) { const t = copy(tree), words = n.text.split('&#8203;'); if (words.length > 1) at(t, p).text = words.slice(1).join('&#8203;'); else delete at(t, p).text; yield t; }
  }
}
function failing(all) {
  writeFileSync(tmp('in'), JSON.stringify(all)); rmSync(tmp('failed'), {force: true});
  execFileSync('node', [`${root}/tests/oracle/layout.mjs`], {env: {...process.env, LAYOUT_IN: tmp('in'), LAYOUT_OUT: tmp('out')}});
  const run = spawnSync('go', ['test', '.', '-count=1'], {cwd: `${root}/packages/go/layout`, env: {...process.env, CGO_ENABLED: '0', CASES: tmp('out'), FAILED: tmp('failed')}, maxBuffer: 1 << 30});
  globalThis.log = run.stdout.toString(); return new Set(existsSync(tmp('failed')) ? readFileSync(tmp('failed'), 'utf8').split('\n').filter(Boolean) : []);
}
const [from, count, many] = [process.argv[2], process.argv[3], +(process.argv[4] ?? 12)];
execFileSync('node', [`${root}/tests/oracle/random-layout.mjs`, from, count, tmp('seed')]);
const seeds = JSON.parse(readFileSync(tmp('seed'))), bad = failing(seeds); console.log(`${bad.size} of ${count} trees differ`);
let trees = [...bad].map(n => [n, parse(seeds[n])]).sort((a, b) => print(a[1]).length - print(b[1]).length).slice(0, many);
for (let open = new Set(trees.map(t => t[0])); open.size;) {
  const all = {}, of = {}; for (const [n, t] of trees) if (open.has(n)) { let i = 0; for (const s of smaller(t)) { all[`${n}_${i}`] = print(s); of[`${n}_${i++}`] = [n, s]; } }
  if (!Object.keys(all).length) break; const still = failing(all), next = new Map();
  for (const k of still) if (of[k]) { const [n, s] = of[k], old = next.get(n); if (!old || print(s).length < print(old).length) next.set(n, s); }
  trees = trees.map(([n, t]) => [n, next.get(n) ?? t]); open = new Set(next.keys());
}
const last = Object.fromEntries(trees.map(([n, t]) => [n, print(t)])); failing(last); const seen = new Set();
for (const [n, html] of Object.entries(last)) { if (seen.has(html)) continue; seen.add(html); console.log(`## ${n}\n   ${html}\n   ${[...log.matchAll(new RegExp(`${n} \\(([^)]*)\\): (.*)`, 'g'))].map(m => `${m[1]}: ${m[2]}`).slice(0, 2).join('\n   ')}`); }
for (const n of ['in', 'out', 'failed', 'seed']) rmSync(tmp(n), {force: true});
