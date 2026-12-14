// Bundles the package into dist/web.js, the one module that a page loads, with dist/web.LICENSE.txt, the licenses of the packages in it.
import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import { build } from "esbuild";

const { metafile } = await build({ entryPoints: ["src/web.ts"], bundle: true, minify: true, format: "esm", target: ["es2023", "safari17"], outfile: "dist/web.js", metafile: true });
const folders = new Set(Object.keys(metafile.inputs).map((file) => /^(.*node_modules\/(?:@[^/]+\/)?[^/]+)\//.exec(file)?.[1]).filter((folder) => folder !== undefined));
const texts = [{ folder: "../..", name: "@polyspec/ui", license: "Apache-2.0" }, ...[...folders].sort().map((folder) => {
  const { name, version, license } = JSON.parse(readFileSync(`${folder}/package.json`, "utf8"));
  return { folder, name: `${name} ${version}`, license };
})].map(({ folder, name, license }) => {
  const files = readdirSync(folder).filter((file) => /^(licen[cs]e|notice)/i.test(file)).sort();
  // A package without a license file names the license whose text another package of the bundle holds.
  const text = files.map((file) => readFileSync(`${folder}/${file}`, "utf8").trim()).join("\n\n");
  return `# ${name} (${license})\n${text === "" ? "" : `\n${text}\n`}`;
});
writeFileSync("dist/web.LICENSE.txt", texts.join("\n"));
