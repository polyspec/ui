// Runs a page in a Chrome of its own, without a window, with an empty profile and without a network, and gives the JSON that the page leaves.
import {execFileSync} from 'node:child_process'; import {existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from 'node:fs'; import {tmpdir} from 'node:os'; import {dirname, join} from 'node:path'; import {fileURLToPath, pathToFileURL} from 'node:url';
const chrome = process.env.CHROME ?? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome', modules = fileURLToPath(new URL('./node_modules/', import.meta.url));
const pick = e => typeof e === 'string' ? e : e && pick(['browser', 'import', 'module', 'default'].map(k => e[k]).find(Boolean));
// find gives the file of a bare import as a browser would choose it: never the build for Node or for development.
function find(spec) {
  const parts = spec.split('/'), name = parts.splice(0, spec[0] === '@' ? 2 : 1).join('/'), dir = join(modules, name), p = JSON.parse(readFileSync(join(dir, 'package.json'))), sub = parts.length ? `./${parts.join('/')}` : '.', file = pick(p.exports?.[sub] ?? (sub === '.' ? p.exports ?? p.module ?? p.main : undefined));
  return join(dir, file ?? sub);
}
// imports gives the import map of everything that a module reaches.
export function imports(specs) {
  const map = {}, seen = new Set(), file = f => {
    if (seen.has(f)) return; seen.add(f);
    for (const [, spec] of readFileSync(f, 'utf8').matchAll(/(?:from|import)\s*\(?\s*["']([^"'\n]+)["']/g)) if (/^\.{1,2}\//.test(spec)) { const g = join(dirname(f), spec); if (existsSync(g)) file(g); } else if (/^[@a-z]/.test(spec)) bare(spec);
  };
  const bare = spec => { if (map[spec]) return; let f; try { f = find(spec); } catch { return; } if (!existsSync(f)) return; const code = readFileSync(f, 'utf8');
    if (/\b(module\.)?exports\b/.test(code) && !/^\s*(import|export)\b/m.test(code)) { map[spec] = `data:text/javascript;base64,${Buffer.from(`const module = {exports: {}}, exports = module.exports;\n${code}\nexport default module.exports;`).toString('base64')}`; return; } // what Node gives for an old module
    map[spec] = pathToFileURL(f).href; file(f);
  };
  specs.forEach(bare); return {imports: map};
}
// run calls a function of the page; what it gives comes back as JSON.
export function run(main, args, map) {
  const dir = mkdtempSync(join(tmpdir(), 'a2ui-page-')), page = join(dir, 'page.html'), text = v => JSON.stringify(v).replaceAll('</', '<\\/').replaceAll('<!--', '<\\!--');
  const script = `const leave = r => { const pre = document.createElement('pre'); pre.id = 'result'; pre.textContent = btoa(unescape(encodeURIComponent(JSON.stringify(r)))); document.body.replaceChildren(pre); };
    try { leave({ok: await (${main})(...${text(args)})}); } catch (e) { leave({error: String(e?.stack ?? e)}); }`;
  try {
    writeFileSync(page, `<!DOCTYPE html><meta charset="utf-8">${map ? `<script type="importmap">${text(map)}</script>` : ''}<body><script type="module">${script}</script>`);
    const html = execFileSync(chrome, ['--headless=new', `--user-data-dir=${join(dir, 'profile')}`, '--no-first-run', '--disable-background-networking', '--disable-component-update', '--disable-sync', '--host-resolver-rules=MAP * ~NOTFOUND', '--disable-features=MacAppCodeSignClone', '--allow-file-access-from-files', '--lang=en-US', '--virtual-time-budget=600000', '--dump-dom', pathToFileURL(page).href], {maxBuffer: 1 << 30, stdio: ['ignore', 'pipe', 'ignore'], timeout: 180000, env: {...process.env, TZ: 'UTC'}}).toString();
    const found = /<pre id="result">([^<]*)<\/pre>/.exec(html); if (!found) throw new Error('the page gave no result');
    const r = JSON.parse(Buffer.from(found[1], 'base64').toString()); if (r.error) throw new Error(r.error); return r.ok;
  } finally { rmSync(dir, {recursive: true, force: true}); }
}
