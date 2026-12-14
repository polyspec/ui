// Writes the A2UI catalog of the kit from its components, and the copies of the contracts that the Go package holds. With --check it only
// compares.
import { existsSync, readFileSync, writeFileSync } from "node:fs";
const at = (p) => new URL(`../contracts/ui/${p}.json`, import.meta.url), { components = null, ...rest } = JSON.parse(readFileSync(at("components"))), all = components ?? rest;
const ref = (name) => ({ $ref: `common_types.json#/$defs/${name}` }), bound = [ref("DataBinding"), ref("FunctionCall")];
const TYPES = { text: "DynamicString", icon: "DynamicString", number: "DynamicNumber", length: "DynamicNumber", space: "DynamicNumber", boolean: "DynamicBoolean", padding: "DynamicValue", options: "DynamicValue", blocks: "DynamicValue", child: "ComponentId", children: "ChildList", action: "Action" };
const schema = ({ type, values }) => { if (type === "choice") return { oneOf: [{ type: "string", enum: values }, ...bound] }; if (!TYPES[type]) throw new Error(`no schema for ${type}`); return ref(TYPES[type]); };
const catalog = {
  $schema: "https://json-schema.org/draft/2020-12/schema", $id: "urn:polyspec:ui:catalog", protocolVersion: "1.0", title: "The components of polyspec/ui", catalogId: "polyspec:ui",
  components: Object.fromEntries(Object.entries(all).filter(([, c]) => c?.root).map(([name, c]) => [name, { type: "object", description: c.about,
    properties: { component: { const: name }, ...Object.fromEntries(Object.entries(c.props).map(([k, p]) => [k, schema(p)])), weight: { type: "number" } }, required: ["component"] }])),
};
const text = `${JSON.stringify(catalog, null, 1)}\n`;
const go = (name) => new URL(`../packages/go/contracts/${name}.json`, import.meta.url), files = [[at("catalog"), text], [go("catalog"), text], ...["components", "tokens"].map((name) => [go(name), readFileSync(at(name), "utf8")])];
for (const [file, now] of files) if (!process.argv.includes("--check")) writeFileSync(file, now); else if (!existsSync(file) || readFileSync(file, "utf8") !== now) { console.error(`${file.pathname} is old: run node scripts/catalog.mjs`); process.exitCode = 1; }
