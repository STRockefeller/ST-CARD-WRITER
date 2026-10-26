import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import ts from 'typescript';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';

// Exercise the real controls and card patch function without a browser or API.
const source = readFileSync(new URL('../src/App.tsx', import.meta.url), 'utf8');
const ast = ts.createSourceFile('App.tsx', source, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
const names = ['CardModeSettings', 'applyGeneratedCardPatch'];
const functions = ast.statements.filter((node) => ts.isFunctionDeclaration(node) && names.includes(node.name?.text));
assert.equal(functions.length, names.length);
const i18nSource = readFileSync(new URL('../src/i18n.ts', import.meta.url), 'utf8');
const i18nAst = ts.createSourceFile('i18n.ts', i18nSource, ts.ScriptTarget.Latest, true);
const resourcesNode = i18nAst.statements.find((node) => ts.isVariableStatement(node) && node.declarationList.declarations.some((d) => d.name.getText(i18nAst) === 'resources'));
const code = ts.transpileModule([resourcesNode.getText(i18nAst), ...functions.map((node) => node.getText(ast))].join('\n'), {
  compilerOptions: { jsx: ts.JsxEmit.React, target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.CommonJS },
}).outputText;
let locale = 'en';
const context = vm.createContext({ React, useTranslation: () => ({ t: (key) => vm.runInContext('resources', context)[locale].translation[key] ?? key }) });
vm.runInContext(code, context);
const controls = context.CardModeSettings;
function nodes(element, type) {
  if (!element || typeof element !== 'object') return [];
  return [ ...(element.type === type ? [element] : []), ...React.Children.toArray(element.props?.children).flatMap((child) => nodes(child, type)) ];
}
const project = { settings: {}, card: { data: { name: 'Inn', description: 'An innkeeper and courier dispute a sealed letter.' } }, llmHistory: [{ response: 'Confirmed world facts' }] };
const originalCard = JSON.stringify(project.card);
const originalHistory = JSON.stringify(project.llmHistory);
const props = { project, updateDraft: (update) => update(project) };
let tree = controls(props);
assert.equal(nodes(tree, 'select').length, 1);
assert.equal(nodes(tree, 'select')[0].props.value, 'character');
nodes(tree, 'select')[0].props.onChange({ target: { value: 'storyteller' } });
tree = controls(props);
assert.equal(nodes(tree, 'select').length, 2);
assert.equal(nodes(tree, 'select')[1].props.value, 'auto');
for (const role of ['participant', 'director', 'auto']) {
  nodes(tree, 'select')[1].props.onChange({ target: { value: role } });
  tree = controls(props);
  assert.equal(nodes(tree, 'select')[1].props.value, role);
  for (locale of ['en', 'zh-TW']) {
    const markup = renderToStaticMarkup(controls(props));
    assert.match(markup, /Storyteller/);
    assert.ok(markup.includes(locale === 'en' ? 'Direct and advance the story' : '導演與劇情推進'));
  }
}
nodes(tree, 'select')[0].props.onChange({ target: { value: 'character' } });
assert.equal(nodes(controls(props), 'select').length, 1);
assert.equal(JSON.stringify(project.card), originalCard);
assert.equal(JSON.stringify(project.llmHistory), originalHistory);

// Storyteller output keeps the existing V2 card-only application boundary.
project.settings.cardType = 'storyteller';
const beforeSettings = JSON.stringify(project.settings);
context.applyGeneratedCardPatch(project, { data: { description: 'Host the inn and named NPCs.', personality: '', scenario: 'Await events or director instructions.', character_book: { entries: [{ content: 'Unexpected' }] }, extensions: { cardType: 'storyteller' } }, settings: { cardType: 'character' } });
assert.equal(project.card.data.description, 'Host the inn and named NPCs.');
assert.equal(project.card.data.personality, '');
assert.equal(project.card.data.character_book, undefined);
assert.equal(project.card.data.extensions, undefined);
assert.equal(JSON.stringify(project.settings), beforeSettings);
console.log('Storyteller controls and V2 patch compatibility tests passed');
