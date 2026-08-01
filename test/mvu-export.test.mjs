import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const source = readFileSync(new URL('../src/App.tsx', import.meta.url), 'utf8');

assert.match(source, /MVU_INITIAL_COMMENT = '\[initvar\]/);
assert.match(source, /nextInitial\.enabled = false/);
assert.match(source, /comment\.includes\('\[initvar\]'\)/);
assert.match(source, /<JSONPatch>/);
assert.match(source, /ST_CARD_WRITER_MVU_TYPES_START/);
assert.match(source, /delta is allowed only for numbers/);
assert.match(source, /Never write display_data strings/);
assert.match(source, /testingcf\.jsdelivr\.net\/gh\/MagicalAstrogy\/MagVarUpdate@master\/artifact\/bundle\.js/);
assert.match(source, /MVU_RUNTIME_ID = '[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}'/);
assert.match(source, /prepareMvuCardForExport\(card\)/);
assert.match(source, /mergeLorebookEntries\(payload, project\.lorebook\.entries\)/);
assert.match(source, /MVU entries are edited through the MVU designer and remain its source of truth/);
assert.match(source, /candidate\.id === target\.entryId/);
assert.match(source, /syncMvuTypeContract\(rules\.content, clean\)/);
assert.match(source, /template === 'generate_mvu'/);
assert.match(source, /applyGeneratedMvuPatch\(project, payload\)/);
assert.match(source, /initial_variables and\/or update_rules/);
assert.match(source, /applyGeneratedCardPatch/);
assert.doesNotMatch(source.match(/const cardOnlyKeys = \[[\s\S]*?\];/)?.[0] ?? '', /extensions|character_book/);
assert.match(source, /applyGeneratedLorebookPatch/);
for (const template of ['generate_card', 'generate_lorebook', 'generate_mvu']) {
  assert.match(source, new RegExp(`runTask\\('${template}', buildGuidedTaskPrompt\\('${template}', props\\.input\\)\\)`));
}
assert.match(source, /使用者補充的生成方向/);
assert.match(source, /normalizeMvuInitialValue/);
assert.match(source, /object\.initvar/);
assert.match(source, /object\.stat_data/);
assert.match(source, /Object\.prototype\.hasOwnProperty\.call\(object, 'value'\)/);
assert.match(source, /sanitizeMvuUpdateRules/);
assert.match(source, /operation\\1\\s\*:/);
assert.match(source, /replace\(\/\\\/stat_data\\\/\/g, '\/'\)/);
assert.match(source, /The patch root is stat_data itself/);
assert.match(source, /Every patch object must use the key "op"/);
assert.match(source, /function hasCanonicalMvuProtocol/);
assert.match(source, /<JSONPatch>\\s\*\\\[/);
assert.match(source, /變數更新規則\|Variable Update Rules/);
assert.match(source, /Never output a bare array directly under <UpdateVariable>/);
assert.doesNotMatch(source, /content\.includes\('<JSONPatch>'\)/);
assert.match(source, /MVU_HIDE_DISPLAY_REGEX_ID = '[0-9a-f-]+'/);
assert.match(source, /MVU_HIDE_PROMPT_REGEX_ID = '[0-9a-f-]+'/);
assert.match(source, /MVU_HIDE_UPDATE_REGEX = '\/<UpdateVariable>/);
assert.match(source, /setBundledMvuRegexOnData\(data, enabled\)/);
assert.match(source, /if \(!enabled\) \{[\s\S]*?tavernHelper\.scripts = scripts\.filter/);
assert.match(source, /script\?\.id !== MVU_RUNTIME_ID && script\?\.id !== MVU_LEGACY_RUNTIME_ID/);
assert.match(source, /function removeBundledMvuRegexFromData/);
assert.match(source, /script\?\.id !== MVU_HIDE_DISPLAY_REGEX_ID && script\?\.id !== MVU_HIDE_PROMPT_REGEX_ID/);
assert.match(source, /markdownOnly: true, promptOnly: false/);
assert.match(source, /markdownOnly: false, promptOnly: true/);
assert.match(source, /placement: \[2\]/);

console.log('MVU export compatibility test passed');
