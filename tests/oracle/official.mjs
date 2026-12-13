// The official cases of node_resolution.yaml as operations in the notation of 1.0. Cases that the suite wrote for 0.9 name the same
// things with other keys ({path}, {call}, checks, metadata); nothing else of them changes.
import {readFileSync} from 'node:fs';
import {parse} from 'yaml';
const C = new URL('../../contracts/a2ui/', import.meta.url), yaml = p => parse(readFileSync(new URL(p, C), 'utf8'));
const isObject = v => v !== null && typeof v === 'object' && !Array.isArray(v);
const now = v => Array.isArray(v) ? v.map(now) : !isObject(v) ? v : Object.fromEntries(Object.entries(v).map(([k, x]) => [k === 'path' && !('componentId' in v) && Object.keys(v).length === 1 ? '@path' : k === 'call' ? '@call' : k, now(x)]));
const component = ({checks, metadata, ...c}) => ({...now(c), ...(checks ? {'@checks': now(checks)} : {}), ...(metadata ? {'@metadata': metadata} : {})});
const v = m => ({version: '1.0', ...m});
export const files = {'../catalogs/basic/v0_9_1/catalog.json': 'basic_catalog.json', '../catalogs/basic/v1/catalog.json': 'basic_catalog.json', 'test_data/catalogs/direct_dynamic_catalog_v1_0.json': 'direct_dynamic_catalog_v1_0.json', 'test_data/catalogs/event_property_catalog_v1_0.json': 'event_property_catalog_v1_0.json'};
export function cases() {
  return yaml('node_resolution.yaml').map(c => {
    const f = yaml(`node/${c.fixture.split('/').at(-1)}`), catalog = files[f.catalog], {catalogId} = JSON.parse(readFileSync(new URL(catalog, C)));
    if (!catalog) throw new Error(`unknown catalog ${f.catalog}`);
    const ops = []; if (f.surface !== false) ops.push({messages: [v({createSurface: {surfaceId: 's', catalogId, ...(f.components?.length ? {components: f.components.map(component)} : {}), dataModel: f.data ?? {}}})]});
    for (const s of c.steps) {
      if (s.op === 'set_data') ops.push({messages: [v({updateDataModel: {surfaceId: 's', path: s.path, value: s.value}})]});
      else if (s.op === 'update_components') ops.push({messages: [v({updateComponents: {surfaceId: 's', components: s.components.map(component)}})]});
      else if (s.op === 'process_messages') ops.push({messages: s.messages.map(m => ({...m, version: '1.0', ...(m.updateComponents ? {updateComponents: {...m.updateComponents, components: m.updateComponents.components.map(component)}} : {})}))});
      else if (s.op === 'dispose') ops.push({messages: [v({deleteSurface: {surfaceId: 's'}})]});
      else if (s.op === 'write') ops.push({writeAt: s.node, at: [s.property], value: s.value});
      else if (s.op === 'invoke') ops.push({invokeAt: s.node, at: [s.property], ...(s.metadata ? {metadata: s.metadata} : {})});
      else if (s.op === 'remove_component') return {name: c.name, skip: 'the protocol has no message that removes a component'};
      else throw new Error(`unknown operation ${s.op}`);
    }
    return {name: c.name, catalog, ops};
  });
}
