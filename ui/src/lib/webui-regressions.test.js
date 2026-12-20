import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { compile } from 'svelte/compiler';

const root = new URL('../', import.meta.url).pathname;

function read(path) {
  return readFileSync(join(root, path), 'utf8');
}

test('FilesPanel is remounted per target and rejects stale list/preview/refresh results', () => {
  const workbench = read('components/workbench/Workbench.svelte');
  assert.match(workbench, /\{#key filesTargetKey\}[\s\S]*?<FilesPanel/);

  const files = read('components/workbench/FilesPanel.svelte');
  assert.match(files, /requestGate\.begin\('target'\)/);
  assert.match(files, /requestGate\.begin\('refresh'\)/);
  assert.match(files, /requestGate\.isCurrent\('target', targetToken\)/);
  assert.match(files, /requestGate\.isCurrent\('refresh', refreshToken\)/);
  assert.match(files, /requestGate\.begin\('preview'\)/);
  assert.match(files, /requestGate\.isCurrent\('preview', previewToken\)/);
});

test('FilesPanel exposes Open in on hover and keyboard focus', () => {
  const source = read('components/workbench/FilesPanel.svelte');
  const { css } = compile(source, { filename: 'FilesPanel.svelte', generate: 'client' });

  // The row wrapper is a real element authored by FilesPanel, so these scoped
  // rules are emitted instead of being dropped as unused across TreeItemLabel.
  assert.match(css.code, /\.wb-files-row[^{]*:hover[^{]*\.wb-files-openin/);
  assert.match(css.code, /\.wb-files-row[^{]*:focus-within[^{]*\.wb-files-openin/);
  assert.match(css.code, /\.wb-files-openin[^{]*:focus-visible/);
  assert.doesNotMatch(css.code, /\(unused\)[^\n]*wb-files-row:hover/);
  // Hidden-until-hover must stay focusable (opacity, not display:none).
  assert.match(css.code, /\.wb-files-openin[^{]*\{[^}]*opacity:\s*0/);
  assert.match(css.code, /wb-files-tree-scope[^\n]*\[data-slot="tree-label"\]/);
});

test('Knowledge save only closes the editor instance that started it', () => {
  const source = read('views/Knowledge.svelte');
  assert.match(source, /const editorGate = createRequestGate\(\)/);
  assert.match(source, /function openEditor[\s\S]*?editorGate\.begin\('editor'\)/);
  assert.match(source, /function closeEditor[\s\S]*?editorGate\.begin\('editor'\)/);
  assert.match(
    source,
    /async function save\(\)[\s\S]*?const editorToken = editorGate\.current\('editor'\)[\s\S]*?if \(stillCurrent\(\)\) closeEditor\(\)/
  );
});

test('ChangesPanel is remounted per target and rejects stale list/diff results', () => {
  const workbench = read('components/workbench/Workbench.svelte');
  assert.match(workbench, /\{#key changesTargetKey\}[\s\S]*?<ChangesPanel/);

  const source = read('components/workbench/ChangesPanel.svelte');
  assert.match(source, /requestGate\.begin\('target'\)/);
  assert.match(source, /requestGate\.begin\('refresh'\)/);
  assert.match(source, /requestGate\.isCurrent\('target', targetToken\)/);
  assert.match(source, /requestGate\.isCurrent\('refresh', refreshToken\)/);
  assert.match(source, /requestGate\.begin\('diff'\)/);
  assert.match(source, /requestGate\.isCurrent\('diff', diffToken\)/);
  assert.match(source, /changeSectionsForScope\(sections, scope\)/);
});

test('Skills session selection requests target and installed state with the selected id', () => {
  const source = read('views/Skills.svelte');
  assert.match(source, /function selectSession\(id\) \{[\s\S]*?loadTargets\(id\);\s*loadInstalled\(id\);/);
  assert.match(source, /async function loadTargets\(id = selectedSession\)[\s\S]*?selectedSession === id/);
  assert.match(source, /async function loadInstalled\(id = selectedSession\)[\s\S]*?selectedSession === id/);
  assert.match(source, /if \(!stillCurrent\(\)\) return;/);
  assert.match(source, /if \(stillCurrent\(\)\) setError\(err\)/);
  assert.match(source, /if \(stillCurrent\(\)\) targetLoading = false/);
  assert.match(source, /loadInstalled\(initialSession\), loadTargets\(initialSession\)/);
});

test('Skills batch selection carries install identity across pages', () => {
  const source = read('views/Skills.svelte');
  assert.match(source, /let selectedBatch = new Map\(\)/);
  assert.match(source, /selectedBatch = toggleSkillSelection\(selectedBatch, item\)/);
  assert.match(source, /const skills = selectedSkillPayload\(selectedBatch\)/);
  assert.match(source, /selectedBatch = clearSubmittedSkills\(selectedBatch, submittedKeys\)/);
  assert.doesNotMatch(source, /items\.filter\(\(item\) => selectedBatch/);
});

test('Knowledge query responses, errors, and busy state are editor-scoped', () => {
  const source = read('views/Knowledge.svelte');
  assert.match(source, /queryGate\.begin\('query'\)/);
  assert.match(source, /queryGate\.isCurrent\('query', token\)/);
  assert.match(source, /const stillCurrent = \(\) => editing\?\.id === id/);
  assert.match(source, /if \(!stillCurrent\(\)\) return;/);
  assert.match(source, /if \(stillCurrent\(\)\) queryBusy = false;/);
  assert.doesNotMatch(source, /busy = `query:/);
  assert.match(source, /panelGate\.begin\('panels'\)/);
});

test('ChatComposer command trigger list explicitly depends on $t', () => {
  const composer = read('components/chat/ChatComposer.svelte');
  assert.match(composer, /\$:\s*commandTriggerItems\s*=\s*buildCommandTriggerItems\(\$t\)/);
  assert.doesNotMatch(composer, /function slashCommandItems\(\)/);
  assert.doesNotMatch(composer, /function esmCommandItems\(\)/);
});

test('ChatTranscript uses the named accessible Collapsible for activity summaries', () => {
  const source = read('components/chat/ChatTranscript.svelte');
  const { warnings } = compile(source, { filename: 'ChatTranscript.svelte', generate: 'client' });

  // The trigger is the SDK's native-button part, so Enter/Space and
  // aria-expanded/focus behavior stay in the accessible primitive.
  assert.match(source, /import \{ Collapsible, CollapsibleTrigger, CollapsiblePanel \} from '@ui-sdk\/svelte\/collapsible'/);
  assert.match(source, /<Collapsible\s/);
  assert.match(source, /<CollapsibleTrigger[^>]*aria-label=/);
  assert.match(source, /<CollapsiblePanel>/);
  assert.match(source, /onOpenChange=\{\(open\) => setActivityOpen\(row\.key, open\)\}/);
  assert.match(source, /open=\{row\.open\}/);
  assert.match(source, /activityDefaultOpen\(row, runtimeDisplayMode, activityOpenOverrides\)/);
  assert.match(source, /\{#each row\.items as item/, 'expanded activity renders its items in transcript order');
  assert.match(source, /data-final-response=\{row\.final \? 'true' : undefined\}/);
  assert.match(source, /activityOpenOverrides = \{\}/, 'switching sessions resets overrides');
  assert.doesNotMatch(source, /work-tool-group/, 'the old bottom-wide tool summary is gone');

  const style = read('style.css');
  assert.match(style, /\.activity-trigger[^{]*:focus-visible/);
  assert.equal(warnings.filter((warning) => String(warning.code).startsWith('a11y')).length, 0);
});
