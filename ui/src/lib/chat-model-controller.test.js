import assert from 'node:assert/strict';
import test from 'node:test';

import { createChatModelController } from './chat-model-controller.js';
import {
  clearSessionPreferences,
  readSessionPreferences,
  writeSessionPreferences
} from './session-prefs.js';

function makeController(overrides = {}) {
  const state = {
    sessionID: '',
    model: '',
    provider: ''
  };
  const catalog = {
    defaultModel: 'p2-default',
    models: [
      { id: 'p1-model', provider: 'p1' },
      { id: 'p2-default', provider: 'p2' },
      { id: 'p2-other', provider: 'p2' }
    ]
  };
  const controller = createChatModelController({
    currentSession: () => state.sessionID,
    getSelectedModelID: () => state.model,
    setSelectedModelID: (id) => { state.model = id; },
    getSelectedProviderID: () => state.provider,
    setSelectedProviderID: (id) => { state.provider = id; },
    getCatalog: () => catalog,
    ...overrides
  });
  return { controller, state };
}

test('syncSession hydrates persisted preferences once per session transition', () => {
  const { controller, state } = makeController();
  controller.syncSession('', 'fallback-model');
  assert.equal(state.model, 'fallback-model');
  assert.equal(state.provider, '');

  writeSessionPreferences('model-s1', { model: 'p1-model', provider: 'p1' });
  controller.syncSession('model-s1', 'fallback-model');
  assert.equal(state.model, 'p1-model');
  assert.equal(state.provider, 'p1');

  // Later reactive updates for the same session must not reset the selection.
  state.model = 'p2-other';
  controller.syncSession('model-s1', 'fallback-model');
  assert.equal(state.model, 'p2-other');
  clearSessionPreferences('model-s1');
});

test('selectModel and provider changes persist the resolved model', () => {
  const { controller, state } = makeController();
  state.sessionID = 'model-s2';
  controller.syncSession('model-s2', 'p1-model');
  controller.selectModel('p1-model');
  assert.deepEqual(readSessionPreferences('model-s2'), { model: 'p1-model', provider: '' });

  state.provider = 'p1';
  controller.handleProviderChange('p2');
  assert.equal(state.provider, 'p2');
  assert.equal(state.model, 'p2-default');
  assert.deepEqual(readSessionPreferences('model-s2'), { model: 'p2-default', provider: 'p2' });

  controller.handleProviderChange('missing');
  assert.equal(state.provider, 'p2');
  clearSessionPreferences('model-s2');
});
