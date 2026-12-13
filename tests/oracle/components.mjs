// Writes tests/cases/components/*.json: the official examples as the official components show them in Chrome. For each element: what it
// is, the computed styles that it does not share with a plain element or with its parent, and its box; for each text, its lines. With --check it compares instead.
import {existsSync, readFileSync, readdirSync, writeFileSync} from 'node:fs'; import {imports, run} from './browser.mjs';
const C = new URL('../../contracts/a2ui/examples/', import.meta.url), out = new URL('../cases/components/', import.meta.url), check = process.argv.includes('--check');
const sides = f => ['top', 'right', 'bottom', 'left'].map(f);
// The properties that decide the place or the look of a box, and those that its content gets too.
const own = ['display', 'position', ...sides(s => s), ...sides(s => `margin-${s}`), ...sides(s => `padding-${s}`), ...['width', 'style', 'color'].flatMap(p => sides(s => `border-${s}-${p}`)), 'border-top-left-radius', 'border-top-right-radius', 'border-bottom-right-radius', 'border-bottom-left-radius', 'box-sizing', 'min-width', 'min-height', 'max-width', 'max-height', 'overflow-x', 'overflow-y', 'flex-direction', 'flex-wrap', 'flex-grow', 'flex-shrink', 'flex-basis', 'align-items', 'align-self', 'justify-content', 'row-gap', 'column-gap', 'vertical-align', 'background-color', 'background-image', 'box-shadow', 'opacity', 'object-fit', 'outline-width', 'outline-style', 'outline-color', 'z-index', 'appearance', 'text-decoration-line'];
const passed = ['color', 'font-family', 'font-size', 'font-style', 'font-weight', 'font-variation-settings', 'font-feature-settings', 'line-height', 'letter-spacing', 'white-space-collapse', 'text-wrap-mode', 'text-align', 'text-transform', 'direction', 'list-style-type', 'list-style-position', 'cursor', 'visibility', 'fill', 'accent-color', 'color-scheme'];
async function show(messages, width, height, own, passed) {
  const [{MessageProcessor, NodeResolver}, {basicCatalog}, {renderA2uiNode}, {render}] = await Promise.all(['@a2ui/web_core', '@a2ui/web_core/catalogs/basic/v1', '@a2ui/web_core/universal', 'lit'].map(m => import(m)));
  document.documentElement.style.colorScheme = 'light'; document.body.style.margin = 0;
  const holder = document.body.appendChild(document.createElement('div')), errors = []; holder.style.cssText = `width: ${width}px; height: ${height}px`;
  const processor = new MessageProcessor([basicCatalog], () => {}, {errorHandler: e => errors.push(String(e.message ?? e))}); processor.processMessages(messages);
  const surface = [...processor.model.surfacesMap.values()][0], resolver = new NodeResolver(surface);
  render(renderA2uiNode(resolver.rootNode.peek()), holder);
  const settled = async () => { for (let n = 0; n < 50; n++) { const all = [...holder.querySelectorAll('*')].filter(e => e.updateComplete); await Promise.all(all.map(e => e.updateComplete)); await new Promise(r => setTimeout(r)); } await document.fonts.ready; };
  await settled();
  const round = n => Math.round(n * 1e4) / 1e4, frame = document.body.appendChild(document.createElement('iframe')), plain = frame.contentWindow.getComputedStyle(frame.contentDocument.body.appendChild(frame.contentDocument.createElement('a2ui-plain')));
  // look gives the values that are not the ones of a plain element; a value that came from the parent is not told again.
  const look = (e, root) => {
    const s = getComputedStyle(e), up = root ? plain : getComputedStyle(e.parentElement), style = {};
    for (const k of own) if (s.getPropertyValue(k) !== plain.getPropertyValue(k) && !(/color/.test(k) && s.getPropertyValue(k) === s.color && k !== 'background-color')) style[k] = s.getPropertyValue(k);
    for (const k of passed) if (s.getPropertyValue(k) !== up.getPropertyValue(k)) style[k] = s.getPropertyValue(k);
    return style;
  };
  const lines = (n, b) => { const r = document.createRange(); r.selectNodeContents(n); return [...r.getClientRects()].map(l => [l.x - b.x, l.y - b.y, l.width, l.height].map(round)); };
  const walk = (e, parent, root) => {
    const b = e.getBoundingClientRect(), shown = getComputedStyle(e).display !== 'contents', from = shown ? b : parent;
    const children = [...e.childNodes].flatMap(n => n.nodeType === 1 ? [walk(n, from)] : n.nodeType === 3 && n.data.trim() ? [{text: n.data, lines: lines(n, from)}] : []);
    return {tag: e.localName, ...(e.getAttribute('class') ? {class: e.getAttribute('class')} : {}), ...(e.localName === 'input' ? {type: e.type} : {}), style: look(e, root), ...(shown ? {box: [b.x - parent.x, b.y - parent.y, b.width, b.height].map(round)} : {}), children};
  };
  const root = holder.firstElementChild; if (!root) throw new Error(`nothing is shown: ${errors}`);
  const tree = walk(root, holder.getBoundingClientRect(), true); return {errors, tree};
}
const map = imports(['@a2ui/web_core', '@a2ui/web_core/catalogs/basic/v1', '@a2ui/web_core/universal', 'lit']); let failed = false;
for (const file of readdirSync(C).filter(f => f.endsWith('.json') && (!process.env.ONLY || f.startsWith(process.env.ONLY))).sort()) {
  const {messages} = JSON.parse(readFileSync(new URL(file, C)));
  try {
    const {errors, tree} = run(show, [messages, 800, 600, own, passed], map), text = `${JSON.stringify({errors, tree})}\n`, url = new URL(file, out);
    if (!check) writeFileSync(url, text); else if (!existsSync(url) || readFileSync(url, 'utf8') !== text) { failed = true; console.error(`${file} differs`); }
    const count = n => 1 + (n.children ?? []).reduce((s, c) => s + count(c), 0); console.log(file, count(tree), errors.join('; '));
  } catch (e) { failed = true; console.error(file, e.message.slice(0, 600)); }
}
process.exitCode = failed ? 1 : 0;
