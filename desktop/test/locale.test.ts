import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';

const placeholders = (value: string) => [...value.matchAll(/\{([a-zA-Z]+)\}/g)].map(m => m[1]).sort();
for (const file of ['ui/index.html', 'ui/app.html', 'src/main.ts']) {
 test(`${file}: existing Chinese translations preserve placeholders; new upstream keys fall back to English`, () => {
  const source = fs.readFileSync(new URL('../'+file, import.meta.url), 'utf8');
  const tables = [...source.matchAll(/const (?:STRINGS|TRAY_STRINGS|SYNC_STRINGS|OPEN_WITH_STRINGS)(?:: (?:Bilingual|Record<string, \[en: string, tr: string, zh: string\]>))? = (\{[\s\S]*?\n\s*\});/g)];
  assert.ok(tables.length);
  for (const match of tables) {
   const entries = vm.runInNewContext('('+match[1]+')') as Record<string, string[]>;
   assert.ok(Object.values(entries).some(value => value.length === 3));
   for (const [key, value] of Object.entries(entries)) {
    assert.ok(value.length === 2 || value.length === 3, key);
    if (value.length === 2) continue;
    assert.ok(value[2].trim(), key);
    assert.deepEqual(placeholders(value[2]), placeholders(value[0]), key);
   }
  }
 });
}
for (const file of ['ui/index.html','ui/app.html']) {
 test(`${file}: system language supports Chinese and retains English/Turkish`, () => {
  const source=fs.readFileSync(new URL('../'+file,import.meta.url),'utf8');
  const expression=source.match(/(?:let|const) LANG = (.*);/)![1];
  for(const [language,want] of [['zh-CN','zh-CN'],['zh-Hans','zh-CN'],['zh-TW','zh-CN'],['en-US','en'],['tr-TR','tr'],['de-DE','en']]) {
   assert.equal(vm.runInNewContext(expression,{navigator:{language}}),want);
  }
 });
}
