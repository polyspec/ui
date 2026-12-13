// Writes tests/cases/*.json: the operations with the answers of the official web core. With --check it compares instead.
import {readFileSync, writeFileSync} from 'node:fs';
import {Official, canonical} from './core.mjs'; import {cases} from './official.mjs'; import {scenario, catalog as own} from './random.mjs'; import {scenario as wrong, catalog as strict, basic} from './wrong.mjs'; import {limits, catalog as declared} from './limits.mjs';
const C = new URL('../../contracts/a2ui/', import.meta.url), out = new URL('../cases/', import.meta.url), check = process.argv.includes('--check');
const numberOf = (tree, address) => address.split('/').slice(1).reduce(({at, v}, k) => { v = v === undefined ? at.props[k] : v[k]; return isNode(v) ? {at: tree.find(n => n.n === v.node)} : {at, v}; }, {at: tree[0]}).at.n;
const isNode = v => v && typeof v === 'object' && 'node' in v;
async function trace(name, catalogFile, catalog, next, others = {}) {
  const core = new Official(catalog, Object.values(others)), steps = []; let last = {tree: []};
  for (let op, i = 0; (op = next(i, last)); i++) {
    const {writeAt, invokeAt, ...o} = op;
    if (writeAt) o.write = numberOf(last.tree, writeAt); if (invokeAt) o.invoke = numberOf(last.tree, invokeAt);
    last = await core.apply(o); if (core.holes()) break; steps.push({op: o, expect: last});
  }
  return {name, catalog: catalogFile, ...(Object.keys(others).length ? {others: Object.keys(others)} : {}), steps};
}
const official = [], skipped = [];
for (const c of cases()) if (c.skip) skipped.push(c); else official.push(await trace(c.name, c.catalog, JSON.parse(readFileSync(new URL(c.catalog, C))), i => c.ops[i]));
const random = []; const n = +(process.env.RANDOM_CASES ?? 40), from = +(process.env.FROM ?? 1);
for (let seed = from; seed < from + n; seed++) random.push(await trace(`random ${seed}`, 'own', own, scenario(seed)));
const faulty = [];
for (let seed = from; seed < from + n; seed++) { const {catalog, next} = wrong(seed); faulty.push(await trace(`wrong ${seed}`, catalog === basic ? 'basic' : 'strict', catalog, next, catalog === basic ? {strict} : {basic})); }
const limit = []; for (const c of limits()) limit.push(await trace(c.name, 'limits', declared, i => c.ops[i]));
const write = (file, v) => { const text = `${canonical(v)}\n`, url = new URL(file, out); if (check) { if (readFileSync(url, 'utf8') !== text) { console.error(`${file} differs`); process.exitCode = 1; } } else writeFileSync(url, text); };
write('official.json', {catalogs: Object.fromEntries([...new Set(official.map(c => c.catalog))].map(f => [f, JSON.parse(readFileSync(new URL(f, C)))])), cases: official, skipped});
write('limits.json', {catalogs: {limits: declared}, cases: limit});
write(process.env.OUT ? process.env.OUT.replace('part', 'wrong') : 'wrong.json', {catalogs: {strict, basic}, cases: faulty});
write(process.env.OUT ?? 'random.json', {catalogs: {own}, cases: random});
console.log(`official ${official.length}, skipped ${skipped.length}, random ${random.length}`);
process.exit(process.exitCode);
