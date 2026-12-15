import assert from 'node:assert/strict';
import test from 'node:test';

import { formatArgs, formatFileSize } from './format.js';

test('formatFileSize renders KB and MB with a one KB floor', () => {
  assert.equal(formatFileSize(0), '');
  assert.equal(formatFileSize(100), '1 KB');
  assert.equal(formatFileSize(1536), '2 KB');
  assert.equal(formatFileSize(1024 * 1024 * 2.5), '2.5 MB');
});

test('formatArgs pretty-prints JSON payloads', () => {
  assert.equal(formatArgs(null), '');
  assert.equal(formatArgs({ a: 1 }), '{\n  "a": 1\n}');
});
