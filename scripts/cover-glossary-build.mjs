// Convert a glassgate glossary-dictionary.json into Cover rule files.
// Usage: node scripts/cover-glossary-build.mjs <source.json> [out-dir]
// out-dir defaults to the git-ignored dist/private-rules directory.
import { createHash } from 'node:crypto';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';

const [source, outDir = 'dist/private-rules'] = process.argv.slice(2);
if (!source) throw new Error('usage: node scripts/cover-glossary-build.mjs <source.json> [out-dir]');
const data = JSON.parse(await readFile(source, 'utf8'));
if (!Array.isArray(data)) throw new Error('source must be a JSON array');
const seen = new Set();
const seenLower = new Set();
const rules = [];
for (const item of data) {
  if (!item || typeof item.value !== 'string') throw new Error('every entry needs a string value');
  const value = item.value;
  if (!value || value.length > 4096 || /[\x00-\x1f\x7f]/.test(value)) throw new Error('invalid rule value');
  if (seen.has(value) || seenLower.has(value.toLocaleLowerCase('en-US'))) throw new Error('duplicate rule value (including case-folded duplicates)');
  seen.add(value);
  seenLower.add(value.toLocaleLowerCase('en-US'));
  rules.push({ value, regex: item.regex === true, ignoreCase: typeof item.ignoreCase === 'boolean' ? item.ignoreCase : true });
}
const revision = 'glossary-' + createHash('sha256').update(JSON.stringify(rules)).digest('hex').slice(0, 12);
await mkdir(outDir, { recursive: true });
await writeFile(join(outDir, 'cover-glossary.rules.json'), JSON.stringify(rules, null, 2) + '\n');
await writeFile(join(outDir, 'cover-glossary.subscription.json'), JSON.stringify({ schema: 'cover.rules/v1', revision, rules }, null, 2) + '\n');
console.log(`wrote ${rules.length} rules (${revision}) to ${outDir}`);
