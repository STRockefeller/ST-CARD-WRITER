import assert from 'node:assert/strict';
import { readFileSync, mkdirSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';
import { build } from 'esbuild';

// Exercise the same production helpers and App entrypoints, rather than matching source strings.
const source = readFileSync(new URL('../src/App.tsx', import.meta.url), 'utf8');
const exports = '\nexport { buildExportCard, applyGeneratedMvuPatch, applyFieldTarget, parseMvuVariablesForMigration, syncMvuTypeContract };';
const result = await build({ stdin: { contents: source + exports, resolveDir: fileURLToPath(new URL('../src/', import.meta.url)), loader: 'tsx' }, bundle: true, platform: 'node', format: 'cjs', packages: 'external', write: false });
mkdirSync(new URL('../.cache/mvu-tests/', import.meta.url), { recursive: true });
const output = new URL('../.cache/mvu-tests/app.cjs', import.meta.url);
writeFileSync(output, result.outputFiles[0].text);
const require = createRequire(import.meta.url);
const app = require(fileURLToPath(output));
const domain = await build({ entryPoints: [fileURLToPath(new URL('../src/mvu.ts', import.meta.url))], bundle: true, platform: 'node', format: 'cjs', write: false });
writeFileSync(new URL('../.cache/mvu-tests/domain.cjs', import.meta.url), domain.outputFiles[0].text);
const m = require(fileURLToPath(new URL('../.cache/mvu-tests/domain.cjs', import.meta.url)));

for (const [type, raw] of [['number', ''], ['number', '1e400'], ['number', '"2"'], ['boolean', 'yes'], ['array', '{}'], ['object', '[]']]) {
  assert.throws(() => m.parseMvuValue(type, raw));
}
assert.equal(m.parseMvuValue('number', '0'), 0);
assert.equal(m.parseMvuValue('boolean', 'false'), false);
assert.deepEqual(m.parseMvuValue('array', '[1]'), [1]);

const tree = JSON.parse('{"角色":{"好感度":10,"信任度":20},"a.b":{" /~ ":true},"":null,"__proto__":{"safe":1}}');
const rows = m.flattenMvuVariables(tree);
assert(rows.some(r => r.path === '/a.b/ ~1~0 '));
assert(rows.some(r => r.path === '/'));
assert(m.hasMvuPath(tree, '/a.b/ ~1~0 '));
assert(!m.hasMvuPath({}, '/toString'));
assert.throws(() => m.renameMvuValue(tree, '/角色/好感度', '/角色/信任度', 10));
assert.throws(() => m.renameMvuValue(tree, '/角色/好感度', '/角色/好感度/child', 10));
const renamed = m.renameMvuValue(tree, '/角色/好感度', '/角色/親密度', 12);
assert.equal(renamed.角色.親密度, 12);
assert.equal(tree.角色.好感度, 10);
assert.equal({}.safe, undefined);
assert.throws(() => m.mvuPathParts('/bad~2escape'));

function project() {
  return { id: 'p1', title: 'test', card: { spec: 'chara_card_v2', spec_version: '2.0', data: { name: 'test', description: '', scenario: '', alternate_greetings: [], extensions: { vendor: 'keep' } } },
    lorebook: { entries: [], token_budget: 1000 }, settings: { embedLorebook: true, lorebookBudget: 1000 }, snapshots: [], llmHistory: [] };
}
const p = project();
app.applyGeneratedMvuPatch(p, { mvu: { initial_variables: { 角色: { 好感度: 10 } }, update_rules: '角色.好感度: only after evidence, ±2, 0–100' } });
const initial = p.lorebook.entries.find(m.isInitial);
const rules = p.lorebook.entries.find(e => e.comment.startsWith('[mvu_update]'));
p.card.data.description = "<% getvar('stat_data.角色.好感度') %> /角色/好感度; /角色/好感度上限";
p.card.data.alternate_greetings = ['好感度是故事的主題'];
const original = structuredClone(p);
const refs = m.scanReferences(p, [{ from: '/角色/好感度', to: '/角色/信任度' }]);
const cardRef = refs.find(r => r.location === 'card.description');
assert(cardRef.after.includes('stat_data.角色.信任度'));
assert(cardRef.after.includes('/角色/好感度上限'));
assert(refs.some(r => !r.certain && !r.selected));
const candidate = structuredClone(p);
m.applyReferences(candidate, refs.map(r => ({ ...r, selected: r === cardRef })));
assert(candidate.card.data.description.includes('信任度'));
assert.deepEqual(p, original); // cancellation leaves all source data intact
assert.equal(candidate.lorebook.entries.find(e => e.id === rules.id).content, rules.content);
candidate.card.data.description = 'changed while reviewing';
assert.throws(() => m.applyReferences(candidate, [cardRef]), /changed/);
assert.notEqual(m.projectFingerprint(candidate), m.projectFingerprint(p));
const deletes = m.scanReferences(p, [{ from: '/角色/好感度' }]);
assert(deletes.every(r => !r.selected && r.after === r.before));

const badField = { kind: 'loreEntry', index: 0, entryId: initial.id, key: 'content', label: 'MVU initial variables JSON' };
assert.throws(() => app.applyFieldTarget(p, badField, '[]'));
assert.equal(initial.content, original.lorebook.entries.find(m.isInitial).content);
for (const value of ['null', '[]', '{', '{"n":1e400}']) {
  const bad = structuredClone(p); bad.lorebook.entries.find(m.isInitial).content = value;
  assert.throws(() => app.buildExportCard(bad));
}
const exported = app.buildExportCard(p);
assert.equal(exported.data.extensions.vendor, 'keep');
assert.equal(exported.data.character_book.entries.find(m.isInitial).enabled, false);
assert.match(exported.data.character_book.entries.find(e => e.id === rules.id).content, /<JSONPatch>/);
const specialContract = app.syncMvuTypeContract('', JSON.stringify(tree));
assert(specialContract.includes('/a.b/ ~1~0 '));
assert.deepEqual(m.structuralChanges({ old: 10 }, { renamed: 10 }), [{ from: '/old', to: '/renamed' }]);
assert.deepEqual(m.structuralChanges({ old: 10 }, { other: 20 }), [{ from: '/old', to: undefined }]);
console.log('MVU behavior tests passed');

assert.deepEqual(m.structuralChanges({ old: { trust: 10 } }, { renamed: { trust: 10 } }), [{ from: '/old', to: '/renamed' }]);
const parentRefs = m.scanReferences({ ...p, card: { ...p.card, data: { ...p.card.data, description: "getvar('stat_data.角色')" } } }, [{ from: '/角色', to: '/人物' }]);
assert(parentRefs.some(r => r.after.includes('stat_data.人物')));
const specialRename = m.scanReferences(p, [{ from: '/角色/好感度', to: '/角色/a.b' }]);
assert(specialRename.find(r => r.location === 'card.description').after.includes('stat_data.角色.好感度'));

// Real downloaded card #231 uses YAML before conversion; it must pass through.
const external = project();
const externalYaml = readFileSync(new URL('./fixtures/external-mvu-initvar.yaml', import.meta.url), 'utf8');
external.lorebook.entries = [{ id: 231, comment: '[initvar] 初始', content: externalYaml, enabled: false, extensions: {} }];
external.card.data.extensions = { tavern_helper: { scripts: [{ id: 'external-runtime', content: 'keep me' }] } };
for (const yaml of [externalYaml, externalYaml.replaceAll('当前时间', '當前時間').replaceAll('无', '無')]) {
  external.lorebook.entries[0].content = yaml;
  const before = structuredClone(external);
  const card = app.buildExportCard(external);
  assert.equal(card.data.character_book.entries[0].content, yaml);
  assert.equal(card.data.character_book.entries[0].comment, '[initvar] 初始');
  assert.equal(card.data.character_book.entries[0].enabled, false);
  assert.deepEqual(card.data.extensions, external.card.data.extensions);
  assert.equal(card.data.character_book.entries.length, 1);
  assert.deepEqual(external, before);
}
