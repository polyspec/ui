// The official web core, unchanged, behind the operations of a case. Its answers are the expectations of every implementation.
import {Catalog, createFunctionImplementation as fn} from './web_core.mjs';
import * as W from './web_core.mjs';
const any = W.z.any(), isObject = v => v !== null && typeof v === 'object' && !Array.isArray(v);
// A missing value and null are one, and a key without a value is no key.
export const clean = v => v === undefined || v === null ? undefined : v instanceof W.ResolvedBinding ? binding(v) : W.isComponentNode(v) ? v : typeof v === 'function' ? {action: true}
  : Array.isArray(v) ? Array.from(v, x => clean(x) ?? null) : isObject(v) ? Object.fromEntries(Object.entries(v).map(([k, x]) => [k, clean(x)]).filter(([, x]) => x !== undefined)) : Object.is(v, -0) ? 0 : v;
const binding = b => { const value = clean(b.value), writable = 'path' in b; return value === undefined && !writable ? undefined : {...(value === undefined ? {} : {value}), writable}; };
const text = v => v == null ? '' : typeof v === 'string' ? v : canonical(clean(v));
const eq = (a, b) => canonical(clean(a) ?? null) === canonical(clean(b) ?? null);
export const canonical = v => Array.isArray(v) ? `[${Array.from(v, canonical).join()}]` : isObject(v) ? `{${Object.keys(v).sort().map(k => `${JSON.stringify(k)}:${canonical(v[k])}`).join()}}` : JSON.stringify(v ?? null);
// The functions that every runner gives to its implementation.
const own = (calls, declared = new Map()) => [...declared.values()].filter(f => !NAMES.includes(f.name)).map(f => fn(f, a => { if (f.name === 'click') calls.push({name: f.name, args: clean(a)}); return f.name === 'typed' ? a : null; })).concat(OWN(calls).map(f => (declared.has(f.name) ? fn(declared.get(f.name), f.execute) : f)));
const NAMES = ['not', 'empty', 'eq', 'format', 'fail', 'openUrl'], OWN = calls => [
  fn({name: 'not', returnType: 'boolean', schema: W.z.object({value: any})}, a => a.value !== true),
  fn({name: 'empty', returnType: 'boolean', schema: W.z.object({value: any})}, a => a.value == null || a.value === '' || (typeof a.value === 'object' && Object.keys(a.value).length === 0)),
  fn({name: 'eq', returnType: 'boolean', schema: W.z.object({a: any, b: any})}, a => eq(a.a, a.b)),
  fn({name: 'format', returnType: 'string', schema: W.z.object({template: any, values: any})}, a => text(a.template).replace(/\{(\w+)\}/g, (m, k) => text(a.values?.[k]))),
  fn({name: 'fail', returnType: 'any', schema: W.z.object({value: any})}, () => { throw new Error('fail'); }),
  fn({name: 'openUrl', returnType: 'any', schema: W.z.object({url: any})}, a => { calls.push({name: 'openUrl', args: clean(a)}); return null; }),
];
const settle = () => new Promise(r => setTimeout(r, 0));

export class Official {
  events = []; calls = []; errors = []; ids = new Map(); seen = new Map(); dead = [];
  constructor(catalog, others = []) {
    this.catalog = catalog; this.others = others; this.defs = new Map();
    const full = json => { const c = Catalog.fromJson(json); return new Catalog(c.id, '1.0', [...c.components.values()], own(this.calls, c.functions)); };
    this.processor = new W.MessageProcessor([catalog, ...others].map(full), a => { this.events.push(a); }, {errorHandler: e => this.errors.push(e.code ?? e.name)});
    this.processor.onSurfaceCreated?.subscribe?.(s => this.attach(s));
  }
  attach(surface) { if (!surface || this.surface === surface) return; this.surface = surface; surface.onError?.subscribe?.(e => this.errors.push(e.code)); this.resolver = new W.NodeResolver(surface); }
  root() { return this.resolver && !this.resolver.disposed ? W.sig.peekValue(this.resolver.rootNode) : undefined; }
  id(n) { if (!this.ids.has(n)) { const id = this.ids.size; this.ids.set(n, id); let first = true; this.seen.set(n, {props: 0, meta: 0});
    W.sig.effect(() => { W.sig.getValue(n.props); if (!first) this.seen.get(n).props++; }); W.sig.effect(() => { W.sig.getValue(n.metadata); if (!first) this.seen.get(n).meta++; }); first = false; n.onDestroyed.subscribe(() => this.dead.push(id)); } return this.ids.get(n); }
  // The nodes in the order of the tree; a child is named by its number.
  tree() {
    const out = [], visit = n => {
      const at = {n: this.id(n)}; out.push(at); const props = {};
      const value = v => W.isComponentNode(v) ? {node: visit(v)} : Array.isArray(v) ? v.map(value) : isObject(v) ? Object.fromEntries(Object.keys(v).sort().map(k => [k, value(v[k])])) : v;
      const given = W.sig.peekValue(n.props);
      for (const k of Object.keys(given).sort()) { if (k === 'accessibility') continue; const c = clean(given[k]); if (c !== undefined && !(typeof given[k] === 'function' && /^set/.test(k))) props[k] = value(c); }
      const metadata = clean(W.sig.peekValue(n.metadata));
      Object.assign(at, {id: n.componentId, type: n.type, state: n.state, path: n.dataPath, props, ...(metadata && n.state !== 'cyclic' ? {metadata} : {})}); return at.n;
    };
    const r = this.root(); if (r) visit(r); return out;
  }
  // An array written past its end has holes, which a template skips; JSON has no holes, so no case shows them.
  holes(v = this.surface?.dataModel.get('/')) { return Array.isArray(v) ? Object.keys(v).length !== v.length || v.some(x => this.holes(x ?? null)) : isObject(v) && Object.values(v).some(x => this.holes(x ?? null)); }
  find(n) { return [...this.ids].find(([, id]) => id === n)[0]; }
  // The errors of a new surface with the components and the data of now.
  async lasting() {
    const fresh = new Official(this.catalog, this.others), {catalogId} = this.catalog;
    fresh.processor.processMessages([structuredClone({version: '1.0', createSurface: {surfaceId: 's', catalogId, components: [...this.defs.values()], dataModel: this.surface.dataModel.get('/') ?? {}}})]);
    fresh.attach(fresh.processor.getSurface('s')); await settle(); const out = fresh.errors.filter(Boolean); fresh.resolver?.dispose(); return out;
  }
  async apply(op) {
    for (const s of this.seen.values()) s.props = s.meta = 0; this.events.length = this.calls.length = this.errors.length = this.dead.length = 0;
    const known = new Set(this.ids.values());
    const taken = []; if (op.messages) for (const [i, m] of structuredClone(op.messages).entries()) { try { this.processor.processMessages([m]); taken.push(op.messages[i]); } catch (e) { this.errors.push(W.mapErrorToRendererMessage(e, {version: '1.0'}).error.code); } this.attach(this.processor.getSurface('s')); if (this.surface && !this.processor.getSurface('s')) { this.resolver?.dispose(); this.resolver = this.surface = undefined; } }
    const prop = n => op.at.reduce((v, k) => v[k], W.sig.peekValue(n.props));
    if ('write' in op) { try { prop(this.find(op.write)).set(structuredClone(op.value)); } catch (e) { this.errors.push(e.code ?? e.name); } }
    if ('invoke' in op) await prop(this.find(op.invoke))(op.metadata ? {metadata: op.metadata} : undefined);
    await settle();
    const counts = k => Object.fromEntries([...this.ids].filter(([n, id]) => known.has(id) && !this.dead.includes(id) && this.seen.get(n)[k]).map(([, id]) => [id, 1]));
    const cycles = new Set((this.last ?? []).filter(n => n.state === 'cyclic').map(n => `${n.path} ${n.id}`)), before = new Map((this.last ?? []).map(n => [n.n, canonical(n.props)])), metadata = counts('meta'), emitted = counts('props'), tree = this.last = this.tree();
    // The core changes its data in place, so it misses the change of a value that is bound above the written path: a visible change counts as well.
    // null and a missing value are one, so a change between them alone is none. New components may change an action, which shows no value.
    const updated = Object.fromEntries(tree.filter(n => before.has(n.n) && (before.get(n.n) !== canonical(n.props) || (emitted[n.n] && op.messages?.some(m => m.updateComponents)))).map(n => [n.n, 1]));
    for (const n of Object.keys(metadata)) if (!tree.some(x => x.n === +n)) delete metadata[n];
    // Inside a message the core passes through trees that no one sees, and tells their errors. Only the errors of the tree after the message count.
    for (const m of taken) for (const c of (m.createSurface ?? m.updateComponents)?.components ?? []) this.defs.set(c.id, c);
    let codes = this.errors.filter(Boolean), unsure = []; const passing = ['CYCLIC_REFERENCE', 'EXPRESSION_ERROR'];
    if (op.messages?.some(m => m.updateComponents) && codes.some(c => passing.includes(c)) && this.surface) { const real = await this.lasting(); codes = codes.filter(c => !passing.includes(c) || real.includes(c)); unsure = passing.filter(c => codes.includes(c)); }
    // An error that lasts hides one of a passing tree with the same code, so whether this step tells it anew is unsure.
    // Whether a place that stays cyclic with a new node is told again depends on the inner order of the core.
    if (!unsure.includes('CYCLIC_REFERENCE') && tree.some(n => n.state === 'cyclic' && !before.has(n.n) && cycles.has(`${n.path} ${n.id}`))) unsure.push('CYCLIC_REFERENCE');
    // The core tells an error that lasts again when its text changes, and the text is not the same in every language.
    const lasts = this.surface && (this.lasts || codes.includes('EXPRESSION_ERROR')) ? (await this.lasting()).includes('EXPRESSION_ERROR') : false;
    if (lasts && this.lasts && !unsure.includes('EXPRESSION_ERROR')) unsure.push('EXPRESSION_ERROR'); this.lasts = lasts;
    return {...(unsure.length ? {unsure} : {}), tree, updated, metadata, destroyed: [...this.dead].sort((a, b) => a - b), errors: [...new Set(codes)].sort(), calls: structuredClone(this.calls),
      events: this.events.map(e => clean({name: e.name, component: e.sourceComponentId, context: e.context ?? {}, metadata: e.metadata, userMessage: e.userMessage})), data: clean(this.surface?.dataModel.get('/')) ?? null};
  }
}
