import type { Component, Components, Css, Element, Piece, Template, Tokens, Value, When } from "./contract.ts";

type Item = { readonly [part: string]: Value };
type Scope = { readonly name: string; readonly component: Component; readonly props: { readonly [name: string]: unknown }; readonly item?: Item; readonly at: string };
const STATES = ["hover", "focus"] as const;
/** The content of a piece, without what decides about the piece itself. */
const CONTENT = ["text", "runs", "icon", "image", "view", "placeholder", "name", "rows", "secret", "set", "role", "label", "checked", "value", "press", "drag", "number", "enter", "done", "escape"];

const holds = (v: unknown): boolean => v !== undefined && v !== null && v !== false && v !== "" && !(Array.isArray(v) && v.length === 0);

/** A number without what adding parts of two leaves behind its sixth digit. */
export const tidy = (n: number): number => Math.floor(n * 1e6 + 0.5) / 1e6;

/** Turns the elements of a screen into pieces. It reads only its input, so equal input gives equal pieces. */
export class Expander {
  readonly components: Components;
  readonly tokens: Tokens;
  constructor(components: Components, tokens: Tokens) { this.components = components; this.tokens = tokens; }

  /** The piece of an element. `at` is the place of the element in the screen: its `id`, or the way to it from the one that holds it. */
  expand(element: Element, at = ""): Piece {
    at = element.id ?? at;
    const component = this.components[element.component];
    if (!component) throw new Error(`no component ${element.component}`);
    const props: { [name: string]: unknown } = {};
    for (const [name, p] of Object.entries(component.props)) props[name] = p.default;
    for (const [name, v] of Object.entries(element.props ?? {})) {
      const p = component.props[name];
      if (!p) throw new Error(`${element.component} has no property ${name}`);
      if (v === undefined || v === null) continue;
      if (p.values && !p.values.includes(v as string)) throw new Error(`${element.component}.${name} is not one of ${p.values.join(", ")}: ${String(v)}`);
      props[name] = v;
    }
    const [piece] = this.pieces(component.root, { name: element.component, component, props, at });
    if (!piece) throw new Error(`${element.component} shows nothing`);
    if (element.weight) Object.assign(piece.css, { flexGrow: element.weight, flexBasis: 0, minWidth: 0 });
    return piece;
  }

  private pieces(node: Template, scope: Scope): Piece[] {
    if (node.each !== undefined && !scope.item) {
      const items = (scope.props[node.each] ?? []) as readonly Item[];
      return items.flatMap((item) => this.pieces(node, { ...scope, item: { ...item, selected: item["value"] !== undefined && item["value"] === scope.props["value"] } }));
    }
    if (node.when && !this.matches(node.when, scope)) return [];
    if (node.piece === "slot") {
      const given = scope.props[node.slot ?? ""]; const list = given === undefined || given === null ? [] : Array.isArray(given) ? given as Element[] : [given as Element];
      const css = this.css(node.css ?? {}, scope);
      return list.map((element, i) => { const piece = this.expand(element, `${scope.at}/${node.slot}${Array.isArray(given) ? `/${i}` : ""}`); Object.assign(piece.css, css); return piece; });
    }
    const piece: Piece = { piece: node.piece, at: scope.at, css: this.look(node, scope) };
    const states: NonNullable<Piece["states"]> = {};
    for (const state of STATES) {
      const other = this.look(node, scope, state); const changed = Object.entries(other).filter(([word, v]) => JSON.stringify(v) !== JSON.stringify(piece.css[word]));
      if (changed.length) states[state] = Object.fromEntries(changed);
    }
    if (Object.keys(states).length) piece.states = states;
    const content: { [name: string]: Value } = {};
    for (const name of CONTENT) if (node[name] !== undefined) { const v = this.content(node[name] as Value, scope); if (holds(v) || v === false || v === 0) content[name] = v; }
    this.behave(content, scope); if (Object.keys(content).length) piece.content = content;
    const children = (node.children ?? []).flatMap((child) => this.pieces(child, scope));
    if (children.length) piece.children = children;
    return [piece];
  }

  /** Reads what a press writes, so a host only writes it. What is disabled takes nothing. */
  private behave(content: { [name: string]: Value }, scope: Scope) {
    if (scope.props["disabled"] === true && ["press", "drag", "set"].some((name) => content[name] !== undefined)) {
      for (const name of ["press", "drag", "set", "enter", "done"]) delete content[name];
      content["disabled"] = true;
    }
    const press = content["press"] as { readonly [key: string]: Value } | undefined, set = press?.["set"];
    if (!press || set === undefined || press["open"] !== undefined) return;
    const now = scope.props[set as string], n = typeof now === "number" ? now : 0, { add, take, min, max, to } = press as { readonly [key: string]: number };
    if (add !== undefined) content["press"] = { set, to: Math.min(tidy(n + add), max ?? Infinity) };
    else if (take !== undefined) content["press"] = { set, to: Math.max(tidy(n - take), min ?? -Infinity) };
    else if ((to as Value) === "not") content["press"] = { set, to: !holds(now) };
  }

  private look(node: Template, scope: Scope, state?: string) {
    const out = this.css(node.css ?? {}, scope);
    for (const variant of node.variants ?? []) if (this.matches(variant.when, scope, state)) Object.assign(out, this.css(variant.css, scope));
    return out;
  }

  private matches(when: When, scope: Scope, state?: string) {
    return Object.entries(when).every(([key, wanted]) => {
      if (key === "state") return wanted === state;
      const v = key.startsWith("item.") ? scope.item?.[key.slice(5)] : scope.props[key];
      if (typeof wanted === "boolean") return holds(v) === wanted;
      if (typeof wanted === "object" && "above" in wanted) return typeof v === "number" && v > wanted.above;
      if (typeof wanted === "object") return wanted.includes(v as string);
      return v === wanted;
    });
  }

  private css(css: Css, scope: Scope) {
    const out: { [word: string]: Value } = {};
    for (const [word, v] of Object.entries(css)) { const read = this.read(v, scope); if (read !== undefined && read !== null) out[word] = read; }
    return out;
  }

  /** The value of one word of a look. */
  private read(v: Value, scope: Scope): Value {
    if (v === null || typeof v !== "object" || Array.isArray(v)) return v;
    const o = v as { readonly [key: string]: Value };
    if ("prop" in o) { const p = scope.props[o["prop"] as string] as Value; return "map" in o ? this.read((o["map"] as { readonly [key: string]: Value })[p as string], scope) : p; }
    if ("item" in o) return scope.item?.[o["item"] as string];
    if ("color" in o) return { color: this.read(o["color"], scope), part: this.read(o["part"], scope) };
    if ("part" in o) {
      const at = this.number(o["part"], scope, 0), from = this.number(o["from"], scope, 0), to = this.number(o["to"], scope, 1);
      const share = to > from ? Math.min(1, Math.max(0, (at - from) / (to - from))) : 0;
      return { share: o["rest"] ? 1 - share : share };
    }
    if ("hue" in o) { let sum = 0; for (const c of String(this.read(o["hue"], scope) ?? "")) sum += c.codePointAt(0) ?? 0; return { hue: sum % this.tokens.hue.length }; }
    if ("repeat" in o) return { repeat: this.read(o["repeat"], scope) };
    throw new Error(`${scope.name}: ${JSON.stringify(v)} is no value of a look`);
  }

  private number(v: Value, scope: Scope, missing: number) { const n = v === undefined ? missing : this.read(v, scope); return typeof n === "number" && Number.isFinite(n) ? n : missing; }

  /** The content of a piece: values at any depth, and for a list the first one that holds something. */
  private content(v: Value, scope: Scope): Value {
    if (Array.isArray(v)) { for (const x of v as readonly Value[]) { const read = this.content(x, scope); if (holds(read)) return read; } return undefined; }
    if (v === null || typeof v !== "object") return v;
    const o = v as { readonly [key: string]: Value };
    if ("prop" in o || "item" in o) return this.read(v, scope);
    if ("chosen" in o) { const options = (scope.props["options"] ?? []) as readonly Item[]; return options.find((x) => x["value"] === scope.props["value"])?.[o["chosen"] as string]; }
    if (typeof o["when"] === "string" && !holds(scope.props[o["when"]])) return undefined;
    const out: { [key: string]: Value } = {};
    for (const [key, x] of Object.entries(o)) if (key !== "when") { const read = this.content(x, scope); if (read !== undefined) out[key] = read; }
    if ("action" in o && !holds(out["action"])) return undefined;
    return out;
  }
}
