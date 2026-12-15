// Checks the documents: every English document has its Korean twin <name>.ko.md and the twin its English one, every relative link points
// to a file that exists, and no document names a private path of a computer.
import { existsSync, readFileSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { dirname, join } from "node:path";
const files = execFileSync("git", ["ls-files", "*.md"], { encoding: "utf8" }).split("\n").filter((f) => f && !f.startsWith("contracts/") && !f.startsWith("var/"));
const found = [];
for (const file of files) {
  const twin = file.endsWith(".ko.md") ? file.replace(/\.ko\.md$/, ".md") : file.replace(/\.md$/, ".ko.md");
  if (!/^(AGENTS|CHANGELOG|PRINCIPLES|README)/.test(file.split("/").pop()) || file.includes("/")) {
    if (!files.includes(twin) && !file.split("/").pop().startsWith("README")) found.push(`${file}: has no twin ${twin}`);
  }
  const text = readFileSync(file, "utf8");
  if (/\/Users\/|\/home\/[a-z]/.test(text)) found.push(`${file}: names a private path`);
  for (const [, link] of text.matchAll(/\]\(([^)#\s]+)(?:#[^)]*)?\)/g)) {
    if (/^[a-z]+:/.test(link)) continue;
    if (!existsSync(join(dirname(file), link))) found.push(`${file}: the link ${link} points to no file`);
  }
}
for (const line of found) console.error(line);
if (found.length) process.exitCode = 1;
