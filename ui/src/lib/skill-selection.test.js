import test from 'node:test';
import assert from 'node:assert/strict';
import {
  clearSubmittedSkills,
  selectedSkillPayload,
  skillSelectionKey,
  toggleSkillSelection
} from './skill-selection.js';

const alpha = { market: 'skillhub.cn', id: 'alpha', version: '1.2.0' };
const beta = { market: 'clawhub.ai', id: 'beta', version: '2.0.0' };

test('batch selection keeps market/id/version across page switches', () => {
  let selection = new Map();
  selection = toggleSkillSelection(selection, alpha);
  // The next page replaces the rendered items, but the first selection remains.
  selection = toggleSkillSelection(selection, beta);

  assert.equal(skillSelectionKey(alpha), 'skillhub.cn:alpha');
  assert.deepEqual(selectedSkillPayload(selection), [
    { market: 'skillhub.cn', id: 'alpha', version: '1.2.0' },
    { market: 'clawhub.ai', id: 'beta', version: '2.0.0' }
  ]);
});

test('deselecting one item leaves the rest selected', () => {
  let selection = new Map();
  selection = toggleSkillSelection(selection, alpha);
  selection = toggleSkillSelection(selection, beta);
  selection = toggleSkillSelection(selection, alpha);

  assert.deepEqual([...selection.keys()], ['clawhub.ai:beta']);
});

test('a successful batch clears only the submitted entries', () => {
  let selection = new Map();
  selection = toggleSkillSelection(selection, alpha);
  selection = toggleSkillSelection(selection, beta);
  const submittedKeys = [skillSelectionKey(alpha)];

  // A new item selected while the request is in flight must survive.
  selection = toggleSkillSelection(selection, { market: 'yuandun', id: 'gamma', version: '3.0.0' });
  const remaining = clearSubmittedSkills(selection, submittedKeys);

  assert.equal(remaining.has('skillhub.cn:alpha'), false);
  assert.equal(remaining.has('clawhub.ai:beta'), true);
  assert.equal(remaining.has('yuandun:gamma'), true);
});
