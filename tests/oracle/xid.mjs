// Writes the characters of identifiers (UAX #31) for both languages, so that one version of Unicode counts in all of them.
import {readFileSync, writeFileSync} from 'node:fs';
const ranges = name => { const re = new RegExp(`\\p{${name}}`, 'u'), out = []; for (let c = 0, from = -1; c <= 0x110000; c++) { const is = c < 0x110000 && re.test(String.fromCodePoint(c)); if (is && from < 0) from = c; if (!is && from >= 0) { out.push([from, c - 1]); from = -1; } } return out; };
const hex = n => `0x${n.toString(16)}`, rows = (list, f) => { const out = []; for (let i = 0; i < list.length; i += 8) out.push(list.slice(i, i + 8).map(f).join(' ')); return out; };
const start = ranges('XID_Start'), more = ranges('XID_Continue'), root = new URL('../../packages/', import.meta.url), note = `Unicode ${process.versions.unicode}, written by tests/oracle/xid.mjs.`;
const go = (name, doc, list) => `// ${name} ${doc}\nvar ${name} = [][2]rune{\n${rows(list, r => `{${hex(r[0])}, ${hex(r[1])}},`).map(r => `\t${r}\n`).join('')}}\n`;
const rust = (name, doc, list) => `/// ${doc}\n#[rustfmt::skip]\npub(crate) const ${name}: &[(u32, u32)] = &[\n${rows(list, r => `(${hex(r[0])}, ${hex(r[1])}),`).map(r => `    ${r}\n`).join('')}];\n`;
const files = {'go/xid.go': `package a2ui\n\n// ${note}\n\n${go('xidStart', 'are the characters that an identifier may start with.', start)}\n${go('xidMore', 'are the characters after the first one.', more)}`,
  'rust/src/xid.rs': `//! ${note}\n\n${rust('START', 'The characters that an identifier may start with.', start)}\n${rust('MORE', 'The characters after the first one.', more)}`};
for (const [file, text] of Object.entries(files)) if (!process.argv.includes('--check')) writeFileSync(new URL(file, root), text); else if (readFileSync(new URL(file, root), 'utf8') !== text) { console.error(`${file} differs`); process.exitCode = 1; }
