// The limits of the official core, and deep input on both sides of them. What has no limit there has none here.
import {catalog as own} from './random.mjs';
const declared = {not: ['value'], empty: ['value'], openUrl: ['url'], fail: ['value']};
export const catalog = {...own, functions: Object.fromEntries(Object.entries(declared).map(([name, args]) => [name, {type: 'object', properties: {'@call': {const: name}, args: {type: 'object', properties: Object.fromEntries(args.map(a => [a, {}])), additionalProperties: false}}, required: ['@call', 'args']}]))};
const v = m => ({version: '1.0', ...m}), times = (n, f, x) => { for (let i = 0; i < n; i++) x = f(x); return x; };
const create = (components, dataModel = {}) => ({messages: [v({createSurface: {surfaceId: 's', catalogId: 'urn:own', components, dataModel}})]});
const data = (path, value) => ({messages: [v({updateDataModel: {surfaceId: 's', path, value}})]});
const label = text => create([{id: 'root', component: 'Label', text}], {v: 'a'}), box = tone => create([{id: 'root', component: 'Box', children: [], tone}], {v: 'a'});
const url = {'@call': 'openUrl', args: {url: 'x'}}, not = (extra = {}) => ({'@call': 'not', args: {value: 1, ...extra}});
export const limits = () => [
  {name: 'components nest without a limit', ops: [create(Array.from({length: 300}, (_, i) => ({id: i ? `c${i}` : 'root', component: 'Box', children: i < 299 ? [`c${i + 1}`] : []})))]},
  {name: 'data nests without a limit', ops: [label({'@path': '/v'}), data('/x', times(1500, x => [x], 1)), data('/y', times(700, x => ({a: x}), 1)), data('/a'.repeat(1500), 1), data('/a'.repeat(1500), 2), data('/a'.repeat(700), null)]},
  {name: 'a person writes deep data', ops: [label({'@path': '/v'}), {write: 0, at: ['text'], value: times(1500, x => [x], 1)}]},
  ...[999, 1000, 1001, 1500].flatMap(n => [
    {name: `a literal list nests ${n}`, ops: [box(times(n, x => [x], 1))]},
    {name: `a literal object nests ${n}`, ops: [box(times(n, x => ({a: x}), 1))]},
    {name: `a list with a binding nests ${n}`, ops: [box(times(n, x => [x], {'@path': '/v'}))]},
    {name: `an object with a binding nests ${n}`, ops: [box(times(n, x => ({a: x}), {'@path': '/v'}))]},
    {name: `calls nest ${n}`, ops: [label(times(n, x => ({'@call': 'not', args: {value: x}}), true))]},
  ]),
  {name: 'an index ends at 10000', ops: [label({'@path': '/v'}), data('/l', []), data('/l/10001', 1), data('/l/99999999999999999999999', 1), data('/l/x', 1)]},
  {name: 'a wrong argument stops the call before its other arguments run', ops: [label(not({extra: url}))]},
  {name: 'index takes only an offset', ops: [create([{id: 'root', component: 'Box', children: {componentId: 'a', path: '/l'}}, {id: 'a', component: 'Label', text: {'@call': '@index', args: {offset: 1, other: url}}}], {l: [1, 2]})]},
  ...['2', ' 1.5 ', '', null, true, [], ['3'], 'x', [1, 2], {a: 1}, {'@path': '/o'}].flatMap((offset, i) => ({name: `an offset of the index ${i}`, ops: [create([{id: 'root', component: 'Box', children: {componentId: 'a', path: '/l'}}, {id: 'a', component: 'Label', text: {'@call': '@index', args: {offset}}}], {l: [1], o: '4'}), data('/o', 'x')]})),
  {name: 'a plain part is taken as it is', ops: [box({a: {'@path': '/v'}, b: times(1500, x => [x], 1)}), ]},
  {name: 'a part of an argument that fails', ops: [label({'@call': 'empty', args: {value: [{'@call': 'fail', args: {}}, 1]}})]},
  {name: 'an escaped key inside a list', ops: [box(['a', {'@@yes': 1}])]},
  {name: 'a check with a part that fails', ops: [create([{id: 'root', component: 'Label', text: 'x', '@checks': [{condition: {'@call': 'not', args: {value: {'@call': 'fail', args: {}}}}, message: 'm'}]}])]},
  {name: 'a part that fails', ops: [box([{'@call': 'fail', args: {}}, 'a', {'@path': '/v'}])]},
  {name: 'a part of an object that fails', ops: [box({a: {'@call': 'fail', args: {}}, b: 'a'})]},
].map(c => ({...c, catalog: 'limits'}));
