import assert from 'node:assert/strict';
import test from 'node:test';

import { buildTeamExpertOptions, localizedExpertName, teamExpertLabel } from './chat-experts.js';

test('expert labels follow the active locale with a fallback', () => {
  const displayName = { zh: '软件工程师', en: 'Software Engineer' };
  assert.equal(localizedExpertName(displayName, 'zh'), '软件工程师');
  assert.equal(localizedExpertName(displayName, 'en'), 'Software Engineer');
  assert.equal(localizedExpertName(null, 'en'), '');
  assert.equal(teamExpertLabel({ id: 'sw', displayName }, 'zh'), '软件工程师 · sw');
  assert.equal(teamExpertLabel({ id: 'sw' }, 'en'), 'sw · sw');
});

test('team options include the empty choice and disable invalid experts', () => {
  const tr = (key) => key;
  const options = buildTeamExpertOptions([
    { id: 'valid', displayName: { en: 'Valid' } },
    { id: 'broken', invalid: true, displayName: { en: 'Broken' } }
  ], tr, 'en');
  assert.deepEqual(options, [
    { value: '', label: 'chat.expertTeam.none' },
    { value: 'valid', label: 'Valid · valid', disabled: false },
    { value: 'broken', label: 'Broken · broken · experts.invalid', disabled: true }
  ]);
});
