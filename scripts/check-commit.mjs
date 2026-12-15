// Checks the form of a commit message: `type(scope): Subject (#T1.2)`, at most 50 characters of subject, a body wrapped at 72 characters.
import { readFileSync } from "node:fs";
const text = readFileSync(process.argv[2], "utf8").replace(/^#.*$/gm, "").trim(), [head, blank, ...body] = text.split("\n"), found = [];
const form = /^(feat|fix|docs|style|refactor|test|chore)(?:\([a-z0-9-]+\))?: ([A-Z].*?)(?: \(#(T\d+(?:\.\d+)+(?:-\d+)*)\))?$/.exec(head);
if (!form) found.push(`the first line is not "type(scope): Subject (#T1.2)": ${head}`);
else {
  if (form[2].length > 50) found.push(`the subject has ${form[2].length} characters, at most 50`);
  if (form[2].endsWith(".")) found.push("the subject ends with a period");
  if (!form[3]) found.push("the commit names no row of the checklist");
  else if (!readFileSync("docs/plans/first-version/checklist.md", "utf8").includes(`| ${form[3]} |`)) found.push(`the checklist has no row ${form[3]}`);
}
if (blank) found.push("the second line is not empty");
// A commit names its author only: no trailer of a co-author and no footer of a tool.
if (/^(Co-Authored-By|Signed-off-by):/im.test(text) || /Generated with/i.test(text)) found.push("the message has a trailer or a footer of a tool");
body.forEach((line, i) => { if (line.length > 72 && line.includes(" ")) found.push(`line ${i + 3} has ${line.length} characters, at most 72`); });
for (const line of found) console.error(line);
if (found.length) process.exitCode = 1;
