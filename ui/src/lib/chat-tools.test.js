import assert from 'node:assert/strict';
import test from 'node:test';

import { filterHiddenSessionTools, isToolToggleVisible, isWebSearchAvailable } from './chat-tools.js';

test('web search is only offered when the effective runtime enables it', () => {
  assert.equal(isWebSearchAvailable({}), false);
  assert.equal(isWebSearchAvailable({ webSearch: true }), true);
  assert.equal(isToolToggleVisible({ key: 'webSearch' }, { webSearch: false }), false);
  assert.equal(isToolToggleVisible({ key: 'webSearch' }, { webSearch: true }), true);
  assert.equal(isToolToggleVisible({ key: 'a2aMaster' }, { a2aMaster: false }), false);
  assert.equal(isToolToggleVisible({ key: 'browser' }, {}), true);
});

test('hidden session tools are cleared instead of sent to the server', () => {
  const tools = filterHiddenSessionTools(
    { webSearch: true, a2aMaster: true, browser: true, multiAgent: true },
    { webSearch: false, a2aMaster: true }
  );
  assert.deepEqual(tools, {
    webSearch: false,
    a2aMaster: true,
    browser: true,
    multiAgent: true
  });
});
