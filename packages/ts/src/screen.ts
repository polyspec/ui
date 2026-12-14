import { Catalog } from "@a2ui/web_core/catalog";
import { MessageProcessor, type ProcessableMessage } from "@a2ui/web_core/processing";
import { peekValue } from "@a2ui/web_core/reactivity";
import { type ComponentNode, DataContext, NodeResolver, ResolvedBinding, WritableBinding, isComponentNode } from "@a2ui/web_core/resolution";
import type { Act } from "./act.ts";
import type { Components, Element } from "./contract.ts";

/** What the application is told: a person changed the value at a path of the data, or ran an action. */
export type Told = { readonly path: string; readonly value: unknown } | { readonly event: string; readonly context: Readonly<Record<string, unknown>>; readonly takes: Readonly<Record<string, unknown>> };

const outside = (path: string) => path === "" || path === "/", nameOf = (id: string, path: string) => (outside(path) ? id : `${id}@${path}`);

const join = (base: string, path: string) => (path.startsWith("/") ? path : `${outside(base) ? "" : base}/${path}`);
const isObject = (v: unknown): v is Record<string, unknown> => typeof v === "object" && v !== null && !Array.isArray(v);
function same(a: unknown, b: unknown): boolean {
  if (Array.isArray(a) && Array.isArray(b)) return a.length === b.length && a.every((v, i) => same(v, b[i]));
  if (isObject(a) && isObject(b)) { const k = Object.keys(a); return k.length === Object.keys(b).length && k.every((n) => n in b && same(a[n], b[n])); }
  return a === b;
}
const keyOf = (row: unknown) => (isObject(row) ? row["key"] : undefined);

/** The data that an application gives after before, with what a person wrote into now where the application changed nothing. */
function kept(before: unknown, after: unknown, now: unknown): unknown {
  if (isObject(before) && isObject(after) && isObject(now)) return Object.fromEntries(Object.entries(after).map(([k, v]) => [k, k in before ? kept(before[k], v, now[k]) : v]));
  if (Array.isArray(before) && Array.isArray(after) && Array.isArray(now)) return after.map((row, i) => { const key = keyOf(row), at = key === undefined ? (keyOf(before[i]) === undefined ? i : -1) : before.findIndex((r) => same(keyOf(r), key)); return at >= 0 && at < before.length ? kept(before[at], row, now[at]) : row; });
  return now !== undefined && same(before, after) ? now : after;
}

/** One screen of an application: its A2UI messages and its data as components, and what is done to them as writes and events (docs/spec/screen.md). */
export class Screen {
  private nodes = new Map<string, ComponentNode>(); private written = new Set<string>(); private resolver: NodeResolver | undefined; private from: unknown; private given: unknown; private takes: Record<string, unknown> = {};
  private readonly processor: MessageProcessor<never>;
  readonly id: string; private readonly components: Components; private readonly tell: (told: Told) => void;
  constructor(id: string, components: Components, catalog: Record<string, unknown>, tell: (told: Told) => void, failed: (message: string) => void) {
    this.id = id; this.components = components; this.tell = tell;
    this.processor = new MessageProcessor([Catalog.fromJson(catalog)] as never, (a) => { const { name, context } = a as unknown as { name: string; context?: Record<string, unknown> }; tell({ event: name, context: context ?? {}, takes: this.takes }); }, { errorHandler: (e) => failed(e.error.message) });
  }

  /** Takes messages of A2UI, in their order. */
  receive(...messages: object[]) {
    for (const m of messages) { const c = (m as { createSurface?: { surfaceId: string; dataModel?: unknown } }).createSurface; if (c?.surfaceId === this.id) this.given = structuredClone(c.dataModel); }
    this.processor.processMessages(messages as ProcessableMessage[]);
  }

  /** Takes the whole data of the application. What a person wrote stays where the application changed nothing. */
  give(data: unknown) { const v = structuredClone(kept(this.given, data, this.data("/"))); this.given = structuredClone(data); this.write("/", v); }

  /** The application did what an event asked for: what the event took is the data of the application again, unless a person changed it since. */
  taken(takes: Readonly<Record<string, unknown>>) { for (const [path, value] of Object.entries(takes)) if (same(this.data(path), value)) this.write(path, structuredClone(this.read(path))); }
  private read(path: string) { return path.split("/").filter(Boolean).reduce<unknown>((v, k) => (v as Record<string, unknown> | undefined)?.[k.replaceAll("~1", "/").replaceAll("~0", "~")], this.given); }
  private data(path: string): unknown { return this.processor.model.getSurface(this.id)?.dataModel.get(path); }
  private write(path: string, value: unknown) { this.processor.processMessages([{ version: "1.0", updateDataModel: { surfaceId: this.id, path, ...(value === undefined ? {} : { value }) } }] as unknown as ProcessableMessage[]); }

  /** The components of now, or nothing before the root has arrived. */
  element(): Element | undefined {
    const surface = this.processor.model.getSurface(this.id); if (!surface) return undefined;
    if (this.from !== surface) { this.resolver?.dispose(); this.resolver = new NodeResolver(surface); this.from = surface; }
    const root = peekValue((this.resolver as NodeResolver).rootNode) as ComponentNode | undefined; this.nodes = new Map(); if (!root) return undefined;
    const names = new Map<ComponentNode, string>(), each = (v: unknown): void => {
      if (isComponentNode(v)) {
        const own = nameOf(v.componentId, v.dataPath); let name = own; for (let n = 2; this.nodes.has(name); n++) name = `${own}#${n}`;
        this.nodes.set(name, v); names.set(v, name); for (const k of this.named(v)) each(peekValue(v.props)[k]);
      } else if (Array.isArray(v)) v.forEach(each);
    };
    each(root);
    this.written = new Set([...this.nodes].flatMap(([, n]) => { const b = peekValue(n.props)["value"]; return this.components[n.type]?.props["change"] && b instanceof WritableBinding ? [join(n.dataPath, b.path)] : []; }));
    return this.build(root, names, true);
  }

  private named(n: ComponentNode): string[] { return n.state === "resolved" ? Object.keys(this.components[n.type]?.props ?? {}).sort() : []; }

  private build(n: ComponentNode, names: Map<ComponentNode, string>, root = false): Element | undefined {
    if (n.state !== "resolved") return undefined;
    const id = names.get(n) as string, given = peekValue(n.props), known = this.components[n.type]?.props ?? {}, props: Record<string, unknown> = {};
    for (const k of this.named(n)) {
      const raw = given[k], type = known[k]?.type; let v = raw instanceof ResolvedBinding ? raw.value : raw; if (v === undefined || v === null) continue;
      if (type === "action") v = { of: id, run: k };
      else if (type === "child") v = isComponentNode(v) ? this.build(v, names) : undefined;
      else if (type === "children") v = (v as unknown[]).flatMap((c) => (isComponentNode(c) ? this.build(c, names) ?? [] : [])); if (k === "children" && !root && (v as unknown[] | undefined)?.length === 0) return undefined;
      else if (k === "anchor" && this.nodes.has(nameOf(String(v), n.dataPath))) v = nameOf(String(v), n.dataPath);
      if (v !== undefined) props[k] = v;
    }
    const weight = given["weight"]; return { component: n.type, id, props, ...(typeof weight === "number" ? { weight } : {}) } as Element;
  }

  /** The event that the element at would give now, the first of action, change, done and remove that it has, without the values that a person writes. */
  asks(at: string): { event: string; context: Record<string, unknown> } | undefined {
    const n = this.nodes.get(at), surface = this.processor.model.getSurface(this.id); if (!n || !surface) return undefined;
    const raw = surface.componentsModel.get(n.componentId)?.properties as Record<string, { event?: { name: string; context?: Record<string, unknown> } } | undefined> | undefined;
    const event = raw?.[["action", "change", "done", "remove"].find((k) => raw[k] !== undefined) ?? ""]?.event; if (!event) return undefined;
    const given = Object.entries(event.context ?? {}).filter(([, v]) => !(isObject(v) && typeof v["@path"] === "string" && this.written.has(join(n.dataPath, v["@path"]))));
    const now = new DataContext(surface, n.dataPath); return { event: event.name, context: Object.fromEntries(given.map(([k, v]) => [k, now.resolveDynamicValue(v)])) };
  }

  /** Does what a person did, and tells the application. */
  do(act: Act) {
    if ("action" in act) { const { of, run } = act.action as { of: string; run: string }; this.run(of, run); return; }
    const b = this.prop(act.at, act.set), from = this.nodes.get(act.at)?.dataPath ?? ""; if (b instanceof WritableBinding) { b.set(act.to); this.tell({ path: join(from, b.path), value: act.to }); if (!act.held) this.run(act.at, "change"); }
  }
  private run(at: string, name: string) {
    const f = this.prop(at, name), n = this.nodes.get(at); if (typeof f !== "function" || !n) return;
    const raw = this.processor.model.getSurface(this.id)?.componentsModel.get(n.componentId)?.properties[name] as { event?: { context?: Record<string, unknown> } } | undefined;
    const paths = Object.values((name === "action" && raw?.event?.context) || {}).flatMap((v) => (isObject(v) && typeof v["@path"] === "string" ? [join(n.dataPath, v["@path"])] : []));
    this.takes = Object.fromEntries(paths.map((p) => [p, structuredClone(this.data(p))])); void f();
  }
  private prop(at: string, name: string) { const n = this.nodes.get(at); return n && !n.disposed ? peekValue(n.props)[name] : undefined; }
}
