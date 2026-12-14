import { Catalog } from "@a2ui/web_core/catalog";
import { MessageProcessor, type ProcessableMessage } from "@a2ui/web_core/processing";
import { peekValue } from "@a2ui/web_core/reactivity";
import { type ComponentNode, NodeResolver, ResolvedBinding, WritableBinding, isComponentNode } from "@a2ui/web_core/resolution";
import type { Act } from "./act.ts";
import type { Components, Element } from "./contract.ts";

/** What the application is told: a person changed the value at a path of the data, or ran an action. */
export type Told = { readonly path: string; readonly value: unknown } | { readonly event: string; readonly context: Readonly<Record<string, unknown>> };

const outside = (path: string) => path === "" || path === "/", nameOf = (id: string, path: string) => (outside(path) ? id : `${id}@${path}`);

/** One screen of an application: its A2UI messages and its data as components, and what is done to them as writes and events (docs/spec/screen.md). */
export class Screen {
  private nodes = new Map<string, ComponentNode>(); private resolver: NodeResolver | undefined; private from: unknown;
  private readonly processor: MessageProcessor<never>;
  readonly id: string; private readonly components: Components; private readonly tell: (told: Told) => void;
  constructor(id: string, components: Components, catalog: Record<string, unknown>, tell: (told: Told) => void, failed: (message: string) => void) {
    this.id = id; this.components = components; this.tell = tell;
    this.processor = new MessageProcessor([Catalog.fromJson(catalog)] as never, (a) => { const { name, context } = a as unknown as { name: string; context?: Record<string, unknown> }; tell({ event: name, context: context ?? {} }); }, { errorHandler: (e) => failed(e.error.message) });
  }

  /** Takes messages of A2UI, in their order. */
  receive(...messages: object[]) { this.processor.processMessages(messages as ProcessableMessage[]); }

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
    each(root); return this.build(root, names, true);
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

  /** Does what a person did, and tells the application. */
  do(act: Act) {
    if ("action" in act) { const { of, run } = act.action as { of: string; run: string }, f = this.prop(of, run); if (typeof f === "function") void f(); return; }
    const b = this.prop(act.at, act.set), from = this.nodes.get(act.at)?.dataPath ?? ""; if (b instanceof WritableBinding) { b.set(act.to); this.tell({ path: b.path.startsWith("/") ? b.path : `${outside(from) ? "" : from}/${b.path}`, value: act.to }); const f = this.prop(act.at, "change"); if (typeof f === "function") void f(); }
  }
  private prop(at: string, name: string) { const n = this.nodes.get(at); return n && !n.disposed ? peekValue(n.props)[name] : undefined; }
}
