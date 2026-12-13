// Packs the fixtures of a Taffy checkout into contracts/layout: node tests/oracle/fixtures.mjs <taffy>.
import {readFileSync, readdirSync, writeFileSync} from 'node:fs'; import {join} from 'node:path';
const root = join(process.argv[2], 'test_fixtures'), out = new URL('../../contracts/layout/', import.meta.url);
// Some fixtures leave out the tags of the body.
const body = t => t.replace(/^[\s\S]*<\/head>/, '').replace(/<!DOCTYPE html>|<\/?(html|body)[^>]*>|<script[\s\S]*?<\/script>|<link[^>]*>/gi, '').trim();
for (const d of readdirSync(root).sort()) {
  if (d === 'float' || d === 'contain') continue; // no component floats or is contained
  const all = {}; for (const f of readdirSync(join(root, d)).sort()) if (f.endsWith('.html')) all[f.slice(0, -5)] = body(readFileSync(join(root, d, f), 'utf8'));
  writeFileSync(new URL(`${d}.json`, out), `${JSON.stringify(all, null, 1)}\n`); console.log(d, Object.keys(all).length);
}
