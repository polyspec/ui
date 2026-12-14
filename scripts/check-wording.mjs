// Checks that documents, sources and commit messages state facts only (PRINCIPLES.md, 10): no person, no conversation, no tool that wrote
// them, and no reference that a reader of this repository cannot open.
//   node scripts/check-wording.mjs                  all tracked files and all commit messages
//   node scripts/check-wording.mjs --message FILE   one commit message
// Names of persons do not belong in this file either: each clone keeps them in its own git configuration, `git config --add wording.name NAME`.
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";

const git = (...args) => execFileSync("git", args, { encoding: "utf8", maxBuffer: 1 << 28 });
const names = () => { try { return git("config", "--get-all", "wording.name").split("\n").filter(Boolean); } catch (error) { if (error.status === 1) return []; throw error; } };
const escape = (text) => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
const RULES = [
  ["tool", /\b(?:claude|anthropic|copilot|chatgpt|openai|gemini|codex)\b|generated (?:with|by) an? (?:ai|assistant)/i],
  ["trailer", /^(?:co-authored-by|signed-off-by|requested-by|approved-by|reviewed-by)\s*:/im],
  ["conversation", /\b(?:as (?:you|the (?:user|owner)) (?:asked|said|wanted|requested)|(?:the )?(?:user|owner|boss|client) (?:asked|said|wants|wanted|approved|decided|requested)|approved by|requested by|as discussed|per your)\b/i],
  ["honorific", /선배|사장님|대표님|팀장님|말씀하신|요청하신|지시하신|승인받/],
  ["private path", /\/Users\/[^\s/]+\/|\/private\/tmp\/|\/home\/[a-z][^\s/]*\//],
  // An item of another list: a letter and a number after # or (, or with three digits. A path of an svg such as M3.5 is none.
  ["foreign item", /[#(][A-SU-Z]{1,2}-?\d+(?:\.\d+)*(?:-\d+)*\b|\b[A-SU-Z]{1,2}\d{3,}\.\d+/],
];
const own = names(); if (own.length) RULES.push(["name", new RegExp(own.map(escape).join("|"), "i")]);

function check(where, text, found) {
  text.split("\n").forEach((line, i) => { for (const [rule, pattern] of RULES) { const hit = pattern.exec(line); if (hit) found.push(`${where}:${i + 1}: ${rule}: ${rule === "name" ? "a name of a person" : JSON.stringify(hit[0])}`); } });
}
const found = [];
const at = process.argv.indexOf("--message");
if (at > 0) check("message", readFileSync(process.argv[at + 1], "utf8").replace(/^#.*$/gm, ""), found);
else {
  // What other projects wrote stays as it is. This file holds the patterns themselves.
  const skip = /^(?:contracts\/(?:a2ui|layout)\/|tests\/cases\/|scripts\/check-wording\.mjs$)|(?:^|\/)(?:LICENSE|.*lock.*)$/;
  for (const file of git("ls-files", "-z", "--cached", "--others", "--exclude-standard").split("\0").filter((f) => f && !skip.test(f))) {
    const text = readFileSync(file, "utf8"); if (!text.includes("\0")) check(file, text, found);
  }
  for (const entry of git("log", "--format=%h%x00%B%x01").split("\x01")) { const [id, text] = entry.trim().split("\0"); if (text) check(`commit ${id}`, text, found); }
}
for (const line of found) console.error(line);
if (found.length) process.exitCode = 1; else console.log(at > 0 ? "the message is fine" : "documents, sources and messages are fine");
