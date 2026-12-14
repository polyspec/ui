import { Drawer, Expander } from "../../packages/ts/dist/index.js";
import { PARTS, THEMES, text } from "./parts.mjs";

/** The element of the whole page. The frame gives a part that stands over others a place of its own; it belongs to this page. */
export function gallery(known) {
  const components = { ...known, Frame: { about: "", props: { height: { type: "length" }, child: { type: "child" } }, root: { piece: "box", css: { height: { prop: "height" }, flexDirection: "column", alignItems: "stretch" }, children: [{ piece: "slot", slot: "child" }] } } };
  const h = (component, props, weight) => ({ component, props, ...(weight === undefined ? {} : { weight }) });
  const card = (name, samples) => h("Surface", { line: "all", corner: "large", child: h("Column", { padding: [12, 12, 12, 12], gap: 12, children: [h("Column", { gap: 0, children: [text(name, { size: "title", emphasis: "strong" }), text(components[name].about, { size: "small", tone: "muted" })] }), ...samples.map(([props, note, around]) => { const part = h(name, props), shown = around ? around(part) : ["Row", "Column", "Grid", "Divider", "Surface", "Text", "RichText", "Progress", "Select", "TextField", "Slider", "Item", "List", "Field", "Section"].includes(name) ? part : h("Row", { children: [part] }); return note ? h("Column", { gap: 4, children: [text(note, { size: "caption", tone: "muted" }), shown] }) : shown; })] }) });
  return { components, page: () => h("Column", { gap: 32, children: Object.entries(PARTS).map(([group, parts]) => h("Column", { gap: 12, children: [text(group, { size: "heading", emphasis: "strong" }), h("Grid", { column: 320, gap: 16, children: Object.entries(parts).map(([name, samples]) => card(name, samples)) })] })) }) };
}

export function start(document, { components, tokens, icons }) {
  const host = { themes: THEMES, icon: (name) => icons[name] && { box: "0 0 16 16", svg: `<g fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">${icons[name]}</g>` }, view: (source, place) => { place.textContent = source; place.style.cssText = "font:12px/18px Menlo,monospace;padding:8px;background:var(--ui-sunken);color:var(--ui-muted)"; } };
  const { components: all, page } = gallery(components), expander = new Expander(all, tokens);
  const drawer = new Drawer(document, tokens, host, { sans: "-apple-system, system-ui, sans-serif", mono: "Menlo, monospace" });
  return { show: (element) => drawer.draw(expander.expand(element)), expander, drawer, page };
}
