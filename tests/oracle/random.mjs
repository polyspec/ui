// Scenarios from a seed: messages, writes and invocations over every kind of property, also wrong ones.
const D = n => ({$ref: `common_types.json#/$defs/${n}`}), str = {type: 'string'}, any = D('DynamicValue');
const part = (name, props) => [name, {type: 'object', allOf: [D('Checkable')], properties: {component: {const: name}, ...props}, required: ['component']}];
export const catalog = {catalogId: 'urn:own', protocolVersion: '1.0', components: Object.fromEntries([
  part('Box', {children: D('ChildList'), header: D('Child'), hidden: D('DynamicBoolean'), tone: any}),
  part('Label', {text: D('DynamicString'), size: D('DynamicNumber'), hidden: D('DynamicBoolean'), kind: str}),
  part('Field', {value: D('DynamicString'), on: D('DynamicBoolean'), tags: D('DynamicStringList'), commit: D('Action')}),
  part('Cases', {on: any, cases: {type: 'array', items: {type: 'object', properties: {name: str, title: D('DynamicString'), child: D('Child')}, required: ['name']}}, style: {type: 'object', properties: {color: any, pad: {type: 'number'}}}}),
])};
export function rng(seed) { let a = seed >>> 0; return () => { a = (a + 0x6D2B79F5) | 0; let t = Math.imul(a ^ (a >>> 15), 1 | a); t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t; return ((t ^ (t >>> 14)) >>> 0) / 4294967296; }; }
const WORDS = ['', 'a', '한글', 'true', 'False', '/x', '0', '"q" <&>', '{a}'], NUMBERS = [0, 1, -1, 1.5, 1e21, 1e-7, 123456789012, 0.1 + 0.2];
const IDS = ['root', 'a', 'b', 'c', 'd', 'e', 'f', 'g'], ROOTS = ['/n', '/t', '/o/p', '/o/k~1l', '/list', '/list/0', '/list/1/v', '/list/2/in', '/none/x'], NEAR = ['v', 'in', 'on', 'deep/x'];
export function scenario(seed) {
  const r = rng(seed), int = n => Math.floor(r() * n), pick = a => a[int(a.length)], chance = p => r() < p;
  const scalar = () => pick([() => pick(WORDS), () => pick(NUMBERS), () => chance(.5), () => null])();
  const row = () => ({v: scalar(), on: scalar(), in: Array.from({length: int(3)}, () => ({v: scalar()}))});
  const value = () => pick([scalar, scalar, row, () => Array.from({length: int(4)}, row), () => ({valid: chance(.5), message: pick(WORDS)})])();
  const bind = () => ({'@path': pick(chance(.6) ? ROOTS : NEAR)});
  const dyn = (d = 0) => pick([bind, bind, () => scalar() ?? '', () => ({'@call': 'eq', args: {a: dyn(d + 1), b: dyn(d + 1)}}), () => ({'@call': 'empty', args: {value: bind()}}), () => ({'@call': 'not', args: {value: bind()}}),
    () => ({'@call': 'format', args: {template: 'x{a}y{b}', values: {a: bind(), b: d < 2 ? dyn(d + 1) : 1}}}), () => (chance(.5) ? {'@call': '@index', args: chance(.5) ? {} : {offset: 1}} : {'@call': chance(.5) ? 'fail' : 'nowhere', args: {value: 1}})])();
  const strOf = () => (chance(.4) ? pick(WORDS) : pick([bind, () => ({'@call': 'format', args: {template: '{a}', values: {a: bind()}}})])()), flag = () => (chance(.3) ? chance(.5) : pick([bind, () => ({'@call': 'eq', args: {a: bind(), b: bind()}})])());
  const action = () => ({event: {name: pick(['go', 'keep']), ...(chance(.7) ? {context: {a: dyn(), b: bind()}} : {})}});
  const component = id => {
    const c = {id, ...pick([
      () => ({component: 'Box', children: chance(.4) ? {componentId: pick(IDS), path: pick(['/list', 'in', '/o'])} : Array.from({length: int(4)}, () => pick(IDS)), ...(chance(.3) ? {header: pick(IDS)} : {}), ...(chance(.5) ? {tone: dyn()} : {}), ...(chance(.3) ? {hidden: flag()} : {})}),
      () => ({component: 'Label', text: strOf(), ...(chance(.4) ? {size: chance(.5) ? pick(NUMBERS) : bind()} : {}), ...(chance(.4) ? {hidden: flag()} : {}), ...(chance(.3) ? {kind: 'x'} : {})}),
      () => ({component: 'Field', value: strOf(), on: flag(), ...(chance(.4) ? {tags: chance(.5) ? ['a'] : bind()} : {}), commit: action()}),
      () => ({component: 'Cases', on: dyn(), cases: Array.from({length: int(3)}, () => ({name: pick(['a', 'true']), title: strOf(), ...(chance(.7) ? {child: pick(IDS)} : {})})), ...(chance(.4) ? {style: {color: dyn(), pad: 4}} : {})}),
    ])()};
    if (chance(.2)) c['@checks'] = Array.from({length: 1 + int(2)}, () => ({condition: pick([bind, () => ({'@call': 'eq', args: {a: bind(), b: 1}}), () => ({'@call': 'fail', args: {value: 1}})])(), ...(chance(.6) ? {message: 'm'} : {})}));
    if (chance(.2)) c['@accessibility'] = {label: strOf(), hidden: flag()}; if (chance(.2)) c['@metadata'] = {extensions: {k: pick(WORDS)}};
    return c;
  };
  const v = m => ({version: '1.0', ...m}), box = id => ({id, component: 'Box', children: ['a', 'b', 'c'].slice(0, 1 + int(3))}), data = () => ({n: scalar(), t: scalar(), o: {p: scalar(), 'k/l': scalar()}, list: Array.from({length: int(4)}, row)});
  const addresses = (tree, f) => tree.flatMap(n => Object.entries(n.props).filter(([, p]) => p && typeof p === 'object' && f(p)).map(([k]) => [n.n, [k]]));
  const steps = 8;
  return (i, last) => {
    if (i === 0) return {messages: [v({createSurface: {surfaceId: 's', catalogId: catalog.catalogId, components: [box('root'), ...IDS.slice(1).filter(() => chance(.8)).map(component)], dataModel: data()}})]};
    if (i > steps) return i === steps + 1 ? {messages: [v({deleteSurface: {surfaceId: 's'}})]} : undefined;
    const writes = addresses(last.tree, p => p.writable === true), actions = addresses(last.tree, p => p.action === true), k = r();
    if (k < .2 && writes.length) { const [write, at] = pick(writes); return {write, at, value: scalar()}; }
    if (k < .35 && actions.length) { const [invoke, at] = pick(actions); return {invoke, at, ...(chance(.3) ? {metadata: {extensions: {k: 'v'}}} : {})}; }
    if (k < .7) return {messages: Array.from({length: 1}, () => v({updateDataModel: {surfaceId: 's', path: pick([...ROOTS, '/list/1', '/list/3', '/']), value: undefined}})).map(m => { const u = m.updateDataModel; u.value = u.path === '/' ? data() : u.path === '/list' ? Array.from({length: int(5)}, row) : value(); return m; })};
    return {messages: [v({updateComponents: {surfaceId: 's', components: Array.from({length: 1 + int(2)}, () => { const id = pick(IDS); return id === 'root' && chance(.7) ? box(id) : component(id); })}})]};
  };
}
