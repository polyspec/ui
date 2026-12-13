// Writes tests/cases/layout/*.json: the fixtures with the boxes that Chrome gives them. With --check it compares instead.
// The page runs in a Chrome of its own, without a window and with an empty profile. The fixtures run no script.
import {execFileSync} from 'node:child_process'; import {existsSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync} from 'node:fs'; import {tmpdir} from 'node:os'; import {join} from 'node:path';
const C = new URL('../../contracts/layout/', import.meta.url), out = new URL('../cases/layout/', import.meta.url), check = process.argv.includes('--check');
const chrome = process.env.CHROME ?? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome', css = readFileSync(new URL('base.css', C), 'utf8');
function collect(all, css) {
  const result = {}, frame = document.createElement('iframe'); frame.sandbox = 'allow-same-origin'; frame.width = 1200; frame.height = 1000;
  const number = n => Math.round(n * 1e4) / 1e4;
  const names = ['width', 'height', 'min-width', 'min-height', 'max-width', 'max-height', 'top', 'right', 'bottom', 'left', ...['margin', 'padding'].flatMap(p => ['top', 'right', 'bottom', 'left'].map(s => `${p}-${s}`)), ...['top', 'right', 'bottom', 'left'].map(s => `border-${s}-width`),
    'flex-direction', 'flex-wrap', 'flex-grow', 'flex-shrink', 'flex-basis', 'align-items', 'align-self', 'align-content', 'justify-content', 'justify-items', 'justify-self', 'row-gap', 'column-gap', 'aspect-ratio', 'overflow-x', 'overflow-y', 'order',
    'grid-template-columns', 'grid-template-rows', 'grid-template-areas', 'grid-auto-columns', 'grid-auto-rows', 'grid-auto-flow', 'grid-column-start', 'grid-column-end', 'grid-row-start', 'grid-row-end', 'float', 'clear', 'text-align', 'writing-mode', 'contain'];
  const walk = (e, parent, win) => {
    const computed = win.getComputedStyle(e), style = {display: computed.display, position: computed.position}; for (const n of names) { const v = e.style.getPropertyValue(n); if (v) style[n] = v; }
    for (const s of ['top', 'right', 'bottom', 'left']) if (style[`border-${s}-width`] && computed[`border-${s}-style`] === 'none') delete style[`border-${s}-width`];
    for (const side of ['start', 'end']) { const v = e.style.getPropertyValue(`margin-inline-${side}`); if (v) style[(side === 'start') === (computed.direction === 'ltr') ? 'margin-left' : 'margin-right'] = v; }
    if (e.style.boxSizing) style['box-sizing'] = e.style.boxSizing; if (e.style.direction) style.direction = e.style.direction;
    const b = e.getBoundingClientRect(), p = parent.getBoundingClientRect(), text = e.childElementCount === 0 ? e.textContent.trim() : '';
    return {tag: e.tagName, style, ...(text ? {text} : {}), box: [b.x - p.x, b.y - p.y, b.width, b.height].map(number), children: [...e.children].map(c => walk(c, e, win))};
  };
  const run = async () => {
    for (const variant of ['border-box ltr', 'content-box ltr', 'border-box rtl', 'content-box rtl']) for (const [name, body] of Object.entries(all)) {
      await new Promise(done => { frame.onload = done; frame.srcdoc = `<!DOCTYPE html><style>${css}</style><body class="${variant}">${body}`; if (!frame.isConnected) document.body.append(frame); });
      await frame.contentDocument.fonts.load('10px ahem'); await frame.contentDocument.fonts.ready;
      const root = frame.contentDocument.querySelector('#test-root'), holder = root.parentElement, view = holder.classList.contains('viewport') ? {width: holder.style.width || 'max-content', height: holder.style.height || 'max-content'} : undefined;
      (result[name] ??= {...(view ? {viewport: view} : {}), variants: {}}).variants[variant] = walk(root, root, frame.contentWindow);
    }
    const pre = document.createElement('pre'); pre.id = 'result'; pre.textContent = btoa(unescape(encodeURIComponent(JSON.stringify(result)))); frame.remove(); document.body.append(pre);
  };
  return run();
}
let failed = false;
// LAYOUT_IN and LAYOUT_OUT name one file of fixtures and its answers, for random trees.
for (const file of process.env.LAYOUT_IN ? [process.env.LAYOUT_IN] : readdirSync(C).filter(f => f.endsWith('.json')).sort()) {
  if (!process.env.LAYOUT_IN && process.env.ONLY && !file.startsWith(process.env.ONLY)) continue;
  const all = JSON.parse(readFileSync(process.env.LAYOUT_IN ?? new URL(file, C))), dir = mkdtempSync(join(tmpdir(), 'a2ui-layout-')), result = {}; let names = Object.keys(all);
  try {
    while (names.length) {
      const part = Object.fromEntries(names.splice(0, 100).map(n => [n, all[n]])), page = join(dir, 'page.html');
      writeFileSync(page, `<!DOCTYPE html><meta charset="utf-8"><body><script>(${collect})(${JSON.stringify(part).replaceAll('</', '<\\/').replaceAll('<!--', '<\\!--')}, ${JSON.stringify(css)})</script>`);
      const html = execFileSync(chrome, ['--headless=new', `--user-data-dir=${join(dir, 'profile')}`, '--no-first-run', '--disable-background-networking', '--disable-component-update', '--disable-sync', '--disable-features=MacAppCodeSignClone', '--virtual-time-budget=600000', '--dump-dom', `file://${page}`], {maxBuffer: 1 << 30, stdio: ['ignore', 'pipe', 'ignore'], timeout: 180000}).toString();
      const found = /<pre id="result">([^<]*)<\/pre>/.exec(html); if (!found) throw new Error(`${file}: the page gave no result`);
      Object.assign(result, JSON.parse(Buffer.from(found[1], 'base64').toString()));
    }
  } finally { rmSync(dir, {recursive: true, force: true}); }
  const url = process.env.LAYOUT_OUT ?? new URL(file, out), text = `${JSON.stringify(result)}\n`;
  if (!check) writeFileSync(url, text); else if (!existsSync(url) || readFileSync(url, 'utf8') !== text) { failed = true; console.error(`${file} differs`); }
  console.log(file, Object.keys(result).length);
}
process.exitCode = failed ? 1 : 0;
