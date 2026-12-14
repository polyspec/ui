// Writes one JSON file with the components, the tokens, the icons, the themes and the element of the gallery, for the examples of other languages:
// node examples/gallery/export.mjs <file> [module that gives the element by a function SCREEN]
import { readFileSync, writeFileSync } from "node:fs";
import { pathToFileURL } from "node:url";
import { gallery } from "./gallery.mjs";
import { THEMES } from "./parts.mjs";
const read = (path) => JSON.parse(readFileSync(new URL(path, import.meta.url))), tokens = read("../../contracts/ui/tokens.json"), icons = read("icons.json"), whole = gallery(read("../../contracts/ui/components.json"));
const [, , file, module] = process.argv, element = module ? (await import(pathToFileURL(module).href)).SCREEN() : whole.page();
writeFileSync(file, JSON.stringify({ components: whole.components, tokens, icons, themes: THEMES, element }));
