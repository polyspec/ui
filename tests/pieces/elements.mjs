/** Gives elements with properties of every type, the same ones for the same seed. */
export function maker(components, seed, words) {
  const next = () => (seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0) / 2 ** 32, one = (list) => list[Math.floor(next() * list.length)], names = Object.keys(components);
  const options = words.map((label, i) => ({ value: i ? label : 3, label, ...(i % 2 ? { icon: "plus", note: "2" } : {}) }));
  const VALUE = {
    text: () => one([...words, "a", "b"]), number: () => one([0, 0.1, 0.3, 1, 3, 7]), icon: () => one(["plus", "gear"]), length: () => one([0, 40, 320]), space: () => one([0, 8]), padding: () => [2, 4, 6, 8],
    boolean: () => next() < 0.5, options: () => options.slice(Math.floor(next() * options.length)), action: () => ({ event: { name: "go", context: { n: 1 } } }),
    child: (deep) => element(deep - 1), children: (deep) => Array.from({ length: Math.floor(next() * 4) }, () => element(deep - 1)),
    blocks: () => [{ kind: "paragraph", runs: [{ text: one(words) }, { text: "b", strong: true }] }, { kind: "code", runs: [{ text: "x" }] }],
  };
  const value = (p, deep) => { if (p.values) return one(p.values); const make = VALUE[p.type]; if (!make) throw new Error(`no value for a property of type ${p.type}`); return make(deep); };
  const fill = (component, deep) => { const props = {}; for (const [name, p] of Object.entries(components[component].props)) if (next() < 0.5 && (deep > 0 || !p.type.startsWith("child"))) props[name] = value(p, deep); return { component, props }; };
  const element = (deep) => ({ ...fill(deep > 0 ? one(names) : "Text", deep), ...(next() < 0.2 ? { weight: one([0, 1, 2.5]) } : {}) });
  return {
    element, one, part: () => Math.round(next() * 999) / 1000,
    /** An element that holds others as deep as asked. */
    big: (deep) => { const props = {}; const component = one(["Row", "Column", "Grid", "List"]); for (const [name, p] of Object.entries(components[component].props)) if (p.type === "children") props[name] = Array.from({ length: 2 + Math.floor(next() * 4) }, () => element(deep)); else if (next() < 0.5) props[name] = value(p, deep); return { component, props }; },
    /** One element for every value of every property of every component. */
    each: () => names.flatMap((component) => Object.entries(components[component].props).flatMap(([name, p]) => (p.values ?? (p.type === "boolean" ? [true, false] : [value(p, 1)])).map((v) => { const base = fill(component, 1); return { component, props: { ...base.props, [name]: v } }; }))),
  };
}
