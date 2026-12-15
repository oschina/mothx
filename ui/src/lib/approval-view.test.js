import assert from 'node:assert/strict';
import test from 'node:test';

import { approvalBashCommand, approvalBashWorkDir, approvalToolView } from './approval-view.js';

const tr = (key) => key;

test('approval bash helpers read details and argument fallbacks', () => {
  assert.equal(approvalBashCommand({
    tool: { details: { command: 'rm -rf tmp' }, args: { command: 'ignored' } }
  }), 'rm -rf tmp');
  assert.equal(approvalBashCommand({ tool: { args: { cmd: 'ls -la' } } }), 'ls -la');
  assert.equal(approvalBashCommand({}), '');
  assert.equal(approvalBashWorkDir({ tool: { details: { workDir: '/repo' } } }), '/repo');
  assert.equal(approvalBashWorkDir({ context: { workDir: '/ctx' } }), '/ctx');
});

test('approvalToolView projects tool args into the shared tool-call view', () => {
  const view = approvalToolView({
    tool: { name: 'read', args: { path: '/tmp/file.txt', offset: 10, limit: 20 } }
  }, tr);
  assert.equal(view.kind, 'read');
  assert.equal(view.label, 'chat.tool.read.label');
  assert.equal(view.target, '/tmp/file.txt');
  assert.deepEqual(view.details, ['chat.tool.read.offset', 'chat.tool.read.limit']);
});
