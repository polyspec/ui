const base = new URL('./node_modules/', import.meta.url), imp = p => import(new URL(p, base));
export const {z} = await imp('zod/index.js');
export const {Catalog, createFunctionImplementation} = await imp('@a2ui/web_core/src/catalog/types.js');
export const {MessageProcessor} = await imp('@a2ui/web_core/src/processing/message-processor.js');
export const {NodeResolver} = await imp('@a2ui/web_core/src/resolution/node-resolver.js');
export const {isComponentNode} = await imp('@a2ui/web_core/src/resolution/component-node.js');
export const {ResolvedBinding} = await imp('@a2ui/web_core/src/resolution/resolved-binding.js');
export const sig = await imp('@a2ui/web_core/src/reactivity/signals.js');
export const {mapErrorToRendererMessage} = await imp('@a2ui/web_core/src/processing/message-error-mapper.js');
