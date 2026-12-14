import type { Element, Piece, Tokens, Value } from "./contract.ts";
import { type Expander, tidy } from "./expand.ts";

/** What a person did to an element: a property gets a value, or an action runs. The application does it and shows the screen again. */
export type Act = { readonly at: string; readonly set: string; readonly to: Value; readonly held?: true } | { readonly at: string; readonly action: Value };
type Read = { readonly [key: string]: Value };
export type Key = { readonly key: string; readonly shift?: boolean };
/** What a key does: another piece takes the keys, something happens, or the layer on top is left. */
export type Keyed = { readonly focus?: Piece; readonly act?: Act; readonly open?: Piece; readonly leave?: true };

const read = (p: Piece, name: string) => p.content?.[name] as Read | undefined;
const role = (p: Piece) => p.content?.["role"];
const number = (v: Value, missing: number) => (typeof v === "number" ? v : missing);

/** Takes what stands over the page out of its place and puts it after the page, in its order. */
export function lift(main: Piece): Piece {
  const over: Piece[] = [];
  const walk = (p: Piece) => { if (p.children) p.children = p.children.filter((c) => { const up = c.css["anchor"] !== undefined; if (up) over.push(c); else walk(c); return !up; }); };
  walk(main); for (const one of over) walk(one); // one that stands over the page may hold the next one
  main.css["flexGrow"] = 1; main.css["minHeight"] = 0;
  return { piece: "box", at: "page", css: { flexDirection: "column", alignItems: "stretch", width: "100%", height: "100%" }, children: [main, ...over] };
}

/** The layers of a page that take the keys, the top one last. A tooltip takes none. */
export const layers = (page: Piece): Piece[] => (page.children ?? []).filter((p) => role(p) !== "tooltip");

/** The list of the options of a piece that opens one, as a layer. Every option writes the value of the element of that piece. */
export function options(x: Expander, opener: Piece, element: Element, width: number): Piece {
  const { open, set } = read(opener, "press") ?? {}, props = element.props ?? {}, all = (props[open as string] ?? []) as readonly Read[], now = props[set as string];
  const [id, ...row] = opener.at.split("@"); // the list is a part of the element, and not of the data of its row
  const items = all.map((o) => ({ component: "Item", props: { title: String(o["label"] ?? o["value"]), icon: o["icon"], selected: o["value"] !== undefined && o["value"] === now } }));
  const list = x.expand({ component: "Popover", props: { anchor: opener.at, name: props["name"], child: { component: "Column", props: { children: items } } } }, [`${id}/${String(open)}`, ...row].join("@"));
  list.css["minWidth"] = width; list.content = { ...list.content, role: "listbox" };
  list.children?.[0]?.children?.forEach((item, i) => { item.at = opener.at; item.css["cursor"] = "pointer"; item.content = { ...item.content, role: "option", checked: all[i]?.["value"] === now, value: all[i]?.["value"] as Value, press: { set, to: all[i]?.["value"] } }; });
  return list;
}

/** Whether a piece takes the keys. */
export const takes = (p: Piece): boolean => p.content !== undefined && (p.content["press"] !== undefined || p.content["drag"] !== undefined || p.content["set"] !== undefined);

/** The pieces of one kind beside each other are one stop, and the arrows go from one to the next. */
const TOGETHER = ["radio", "tab", "option", "listitem"];
const members = (holder: Piece): Piece[] => { const all = (holder.children ?? []).filter((c) => takes(c) && TOGETHER.includes(String(role(c)))); return all.length > 1 ? all : []; };
const within = (p: Piece, wanted: Piece | undefined): boolean => p === wanted || (p.children ?? []).some((c) => within(c, wanted));

/** The pieces that the Tab key reaches, in their order. */
export function stops(top: Piece, focus?: Piece): Piece[] {
  const out: Piece[] = [];
  const walk = (p: Piece) => {
    if (takes(p)) out.push(p);
    const group = members(p), chosen = group.find((m) => within(m, focus)) ?? group.find((m) => m.content?.["checked"] === true) ?? group[0];
    for (const c of p.children ?? []) if (!group.includes(c) || c === chosen) walk(c);
  };
  walk(top); return out;
}

/** Whether a Tab goes beyond the last stop of a page, or beyond the first one. */
export function leaves(page: Piece, focus: Piece | undefined, { key, shift }: Key): boolean {
  const all = layers(page), [top] = all; if (key !== "Tab" || all.length !== 1 || !top) return false;
  const list = stops(top, focus); return list.length === 0 || focus === (shift ? list[0] : list.at(-1));
}

/** Whether a piece stands in another one and takes the keys. */
export const stands = (top: Piece, p: Piece | undefined): boolean => p !== undefined && takes(p) && within(top, p);

/** The stops before a piece. */
export function before(top: Piece, focus: Piece): Piece[] { const all = stops(top, focus); return all.slice(0, Math.max(0, all.indexOf(focus))); }

/** Where a Tab goes when what had the keys is gone: on from the stop before it, or nothing beyond the last or the first one. */
export function onward(top: Piece, from: Piece | undefined, shift: boolean): Piece | undefined {
  if (shift) return from; const all = stops(top, from); return all[from ? all.indexOf(from) + 1 : 0];
}

/** The piece that takes the keys when a layer opens: the chosen option, else the first field, else the first stop. */
export function first(top: Piece): Piece | undefined {
  const all = stops(top); return all.find((p) => role(p) === "option") ?? all.find((p) => p.piece === "field") ?? all[0];
}

function group(top: Piece, focus: Piece): Piece[] {
  let found: Piece[] = []; const walk = (p: Piece) => { const all = members(p); if (all.includes(focus)) found = all; else p.children?.forEach(walk); };
  walk(top); return found;
}

export const action = (p: Piece, name: string): Act | undefined => { const v = read(p, name)?.["action"]; return v === undefined ? undefined : { at: p.at, action: v }; };

/** What a press of a piece does. */
export function press(p: Piece): Keyed {
  const v = read(p, "press"); if (!v) return {};
  if (v["open"] !== undefined) return { open: p };
  return { act: v["set"] === undefined ? { at: p.at, action: v["action"] } : { at: p.at, set: v["set"] as string, to: v["to"] } };
}

/** What leaving a layer does: the Escape key, or a press beside it. */
export const leave = (layer: Piece): Act | undefined => action(layer, "escape");

/** What the words of a field write when the field is left or Enter is pressed: a field of a number writes only a number, within its ends. */
export function written(p: Piece, text: string): Act | undefined {
  const ends = read(p, "number"); if (!ends || !/^\s*-?\d+(\.\d+)?\s*$/.test(text)) return undefined;
  const to = Math.max(Math.min(tidy(Number(text)), number(ends["max"], Infinity)), number(ends["min"], -Infinity));
  return to === p.content?.["text"] ? undefined : { at: p.at, set: p.content?.["set"] as string, to };
}

/** Writes the value of a drag, unless it is the one of before. A held one may still change. */
export function drag(p: Piece, to: number | undefined, before: unknown, held = false): Act | undefined {
  return to === undefined || to === before ? undefined : { at: p.at, set: read(p, "drag")?.["set"] as string, to, ...(held ? { held } : {}) };
}

/** The value of a drag within its ends. */
const bounded = (d: Read, to: number): number => tidy(d["axis"] === undefined ? Math.max(Math.min(to, number(d["max"], 100)), number(d["min"], 0)) : Math.max(0, to));

/** The value that a drag gives. `start` and `now` are places of the pointer, `value` is the value at its start, and `knob` is the part of the length that goes along. */
export function dragged(p: Piece, box: { readonly x: number; readonly w: number }, knob: number, start: readonly [number, number], now: readonly [number, number], value: number): number | undefined {
  const d = read(p, "drag"); if (!d) return undefined;
  if (d["axis"] !== undefined) { const i = d["axis"] === "vertical" ? 0 : 1; return bounded(d, value + now[i] - start[i]); }
  const min = number(d["min"], 0), max = number(d["max"], 100), step = number(d["step"], 1), room = box.w - knob; if (max <= min || room <= 0) return undefined;
  const at = Math.max(0, Math.min(1, (now[0] - box.x - knob / 2) / room)) * (max - min);
  return bounded(d, min + (step > 0 ? Math.floor(at / step + 0.5) * step : at));
}

/** What a key does to a page, or nothing when the key is none of the kit. */
export function keyed(page: Piece, focus: Piece | undefined, { key, shift }: Key, arrow: number): Keyed | undefined {
  const all = layers(page), top = all[all.length - 1]; if (!top) return undefined;
  if (focus && !within(top, focus)) focus = undefined;
  if (key === "Escape") { const act = leave(top); return all.length > 1 ? { leave: true, ...(act ? { act } : {}) } : undefined; }
  if (key === "Tab") { const list = stops(top, focus), i = focus ? list.indexOf(focus) : -1, next = list[shift ? (i <= 0 ? list.length : i) - 1 : (i + 1) % list.length]; return next ? { focus: next } : {}; }
  if (!focus) return undefined;
  if (focus.piece === "field") { const act = key === "Enter" && !shift ? action(focus, "enter") : undefined; return act && { act }; }
  if (key === "Enter" || key === " ") return read(focus, "press") ? press(focus) : undefined;
  const by = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[key], end = { Home: 0, End: 1 }[key]; if (by === undefined && end === undefined) return undefined;
  const d = read(focus, "drag");
  if (d) {
    const value = number(d["value"], 0), axis = d["axis"], across = key === "ArrowLeft" || key === "ArrowRight"; let to: number;
    if (axis !== undefined) { if (by === undefined || across !== (axis === "vertical")) return undefined; to = value + by * arrow; }
    else to = by === undefined ? number(end ? d["max"] : d["min"], end ? 100 : 0) : value + (across ? by : -by) * number(d["step"], 1);
    const act = drag(focus, bounded(d, to), d["value"]); return act ? { act } : {};
  }
  const list = group(top, focus);
  if (list.length) { const i = end === undefined ? list.indexOf(focus) + (by as number) : end * (list.length - 1), next = list[Math.max(0, Math.min(list.length - 1, i))] as Piece; return next === focus ? {} : { focus: next, ...(role(next) === "radio" ? press(next) : {}) }; }
  return by !== undefined && (key === "ArrowDown" || key === "ArrowUp") && read(focus, "press")?.["open"] !== undefined ? { open: focus } : undefined;
}

/** Where a layer stands: under what opened it, over it where only there is room, and within the page. In whole points. */
export function beside(anchor: readonly [number, number, number, number], size: readonly [number, number], page: readonly [number, number, number, number], { gap, edge }: Tokens["layer"]): [number, number] {
  const [x, y, , h] = anchor, [left, top, wide, high] = page, under = y + h + gap, over = y - gap - size[1];
  const at = under + size[1] > top + high - edge && over >= top + edge ? over : under, keep = (v: number, own: number, from: number, all: number) => Math.round(Math.max(Math.min(v, from + all - edge - own), from + edge));
  return [keep(x, size[0], left, wide), keep(at, size[1], top, high)];
}

/** Whether a piece scrolls in x and in y. */
export const scrolls = (p: Piece | undefined): [boolean, boolean] => { const o = p?.css["overflow"]; return [o === "auto hidden", o === "hidden auto"]; };

/** How far a holder scrolls on one axis until all of a thing is seen, or as much as finds room: not at all, or to the nearer edge. */
export function reveal(at: number, size: number, from: number, room: number): number {
  const before = at - from, after = at + size - from - room;
  if (before >= 0 && after <= 0 || before <= 0 && after >= 0) return 0;
  return (before < 0) === (size <= room) ? before : after;
}

/** How far a key scrolls in x and in y a piece of a height. */
export function steps(key: string, height: number, step: number): [number, number] {
  const ALL = 1e9;
  switch (key) {
    case "ArrowLeft": return [-step, 0]; case "ArrowRight": return [step, 0]; case "ArrowUp": return [0, -step]; case "ArrowDown": return [0, step];
    case "PageUp": return [0, step - height]; case "PageDown": return [0, height - step]; case "Home": return [0, -ALL]; case "End": return [0, ALL];
    default: return [0, 0];
  }
}
