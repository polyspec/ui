import { Drawer, Expander } from "../../packages/ts/dist/index.js";
import { PARTS, text } from "./parts.mjs";

/** The share of boxes whose place or size is not a multiple of the unit, each with the component that holds it. */
export function offGrid(root, unit) {
  const origin = root.getBoundingClientRect(), off = []; let count = 0;
  for (const el of root.querySelectorAll("[data-piece]")) {
    if (getComputedStyle(el).animationName !== "none") continue; // the outline of a turned icon is no place
    const r = el.getBoundingClientRect(); count++;
    const bad = [r.left - origin.left, r.top - origin.top, r.width, r.height].map((n) => Math.abs(n / unit - Math.round(n / unit)) > 0.02);
    if (bad.some(Boolean)) off.push(`${el.dataset.piece} ${bad.map((b, i) => (b ? `${"xywh"[i]}=${[r.left - origin.left, r.top - origin.top, r.width, r.height][i].toFixed(2)}` : "")).join("")} ${(el.textContent ?? "").slice(0, 24)}`);
  }
  for (const el of root.querySelectorAll('[data-piece=text]')) if (el.scrollWidth > el.clientWidth + 1 && !/^A long text/.test(el.textContent)) off.push(`cut: ${el.textContent}`);
  // A text that says many lines breaks only when its row is full; a break with room beside it means that its width was measured wrong.
  for (const el of root.querySelectorAll("[data-piece=text]")) { const range = el.ownerDocument.createRange(); range.selectNodeContents(el); const lines = new Set([...range.getClientRects()].map((r) => Math.round(r.top / 4))), own = el.getBoundingClientRect().width, wanted = Number.parseFloat(el.style.width); if (lines.size > 1 && !el.textContent.includes("\n") && !el.childElementCount && own >= wanted - 0.01) off.push(`broken: ${el.textContent.slice(0, 40)}`); }
  return { count, off };
}

export function start(document, { components, tokens, icons }) {
  const host = { icon: (name) => icons[name] && { box: "0 0 16 16", svg: `<g fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">${icons[name]}</g>` }, view: (source, place) => { place.textContent = source; place.style.cssText = "font:12px/18px ui-monospace,Menlo,monospace;padding:8px;background:var(--ui-sunken);color:var(--ui-muted)"; } };
  // The frame gives a part that stands over others a place of its own. It belongs to this page.
  const expander = new Expander({ ...components, Frame: { about: "", props: { height: { type: "length" }, child: { type: "child" } }, root: { piece: "box", css: { height: { prop: "height" }, flexDirection: "column", alignItems: "stretch" }, children: [{ piece: "slot", slot: "child" }] } } }, tokens);
  const drawer = new Drawer(document, tokens, host, { sans: "-apple-system, system-ui, sans-serif", mono: "ui-monospace, Menlo, monospace" });
  const show = (element) => drawer.draw(expander.expand(element));
  const h = (component, props, weight) => ({ component, props, ...(weight === undefined ? {} : { weight }) });
  const card = (name, samples) => h("Surface", { line: "all", corner: "large", child: h("Column", { padding: [12, 12, 12, 12], gap: 12, children: [h("Column", { gap: 0, children: [text(name, { size: "title", emphasis: "strong" }), text(components[name].about, { size: "small", tone: "muted" })] }), ...samples.map(([props, note, around]) => { const part = h(name, props), shown = around ? around(part) : ["Row", "Column", "Grid", "Divider", "Surface", "Text", "RichText", "Progress", "Select", "TextField", "Slider", "Item", "List", "Field", "Section"].includes(name) ? part : h("Row", { children: [part] }); return note ? h("Column", { gap: 4, children: [text(note, { size: "caption", tone: "muted" }), shown] }) : shown; })] }) });
  return { show, expander, drawer, page: () => h("Column", { gap: 32, children: Object.entries(PARTS).map(([group, parts]) => h("Column", { gap: 12, children: [text(group, { size: "heading", emphasis: "strong" }), h("Grid", { column: 320, gap: 16, children: Object.entries(parts).map(([name, samples]) => card(name, samples)) })] })) }) };
}
