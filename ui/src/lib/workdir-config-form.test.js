import assert from 'node:assert/strict';
import test from 'node:test';
import { buildWorkdirConfig, workdirFormFromConfig } from './workdir-config-form.js';

test('treats any allowedWorkDirs array as restriction on, including an empty one', () => {
  assert.equal(workdirFormFromConfig({}).restrictWorkDirs, false);
  const empty = workdirFormFromConfig({ allowedWorkDirs: [] });
  assert.equal(empty.restrictWorkDirs, true);
  assert.deepEqual(empty.allowedWorkDirs, []);

  const populated = workdirFormFromConfig({ allowedWorkDirs: ['/a', ''] });
  assert.equal(populated.restrictWorkDirs, true);
  assert.deepEqual(populated.allowedWorkDirs, ['/a', '']);
});

test('reads legacy aliases but prefers the flat top-level value', () => {
  const nested = workdirFormFromConfig({
    api: { defaultWorkDir: '/api-dir', allowedWorkDirs: ['/api-allowed'] }
  });
  assert.equal(nested.defaultWorkDir, '/api-dir');
  assert.equal(nested.restrictWorkDirs, true);
  assert.deepEqual(nested.allowedWorkDirs, ['/api-allowed']);

  const flat = workdirFormFromConfig({
    defaultWorkDir: '/top',
    workDir: '/legacy-work',
    allowedWorkDirs: [],
    api: { defaultWorkDir: '/api-dir', allowedWorkDirs: ['/api-allowed'] }
  });
  assert.equal(flat.defaultWorkDir, '/top');
  assert.equal(flat.restrictWorkDirs, true);
  assert.deepEqual(flat.allowedWorkDirs, []);
});

test('saves [] when restriction stays on without valid entries', () => {
  const config = {
    defaultWorkDir: '/old',
    workDir: '/old-alias',
    allowedWorkDirs: ['/keep'],
    api: {
      defaultWorkDir: '/old-api',
      allowedWorkDirs: ['/keep'],
      enableSubAgents: true
    },
    gateway: { workingDir: '/old-gateway', allowedWorkDirs: ['/keep'] },
    security: { allowedWorkDirs: ['/security'] },
    extra: { preserved: true }
  };
  const form = workdirFormFromConfig(config);
  form.defaultWorkDir = '/new-root';
  form.allowedWorkDirs = ['  ', ''];
  const payload = buildWorkdirConfig(config, form);

  assert.equal(payload.defaultWorkDir, '/new-root');
  assert.equal(payload.workDir, undefined);
  assert.deepEqual(payload.allowedWorkDirs, []);
  assert.equal(payload.api.defaultWorkDir, undefined);
  assert.equal(payload.api.allowedWorkDirs, undefined);
  assert.equal(payload.api.enableSubAgents, true);
  assert.equal(payload.gateway.workingDir, undefined);
  assert.equal(payload.gateway.allowedWorkDirs, undefined);
  assert.deepEqual(payload.security.allowedWorkDirs, ['/security']);
  assert.deepEqual(payload.extra, { preserved: true });
});

test('saves filtered directories while restriction is on and removes the list only when turned off', () => {
  const on = { allowedWorkDirs: [] };
  const form = workdirFormFromConfig(on);
  form.allowedWorkDirs = ['/a', ' ', '/b'];
  const payload = buildWorkdirConfig(on, form);
  assert.deepEqual(payload.allowedWorkDirs, ['/a', '/b']);

  const off = { allowedWorkDirs: ['/a'], api: { allowedWorkDirs: ['/a'] }, extra: { keep: true } };
  const offForm = workdirFormFromConfig(off);
  assert.equal(offForm.restrictWorkDirs, true);
  offForm.restrictWorkDirs = false;
  const offPayload = buildWorkdirConfig(off, offForm);
  assert.equal(offPayload.allowedWorkDirs, undefined);
  assert.equal(offPayload.api.allowedWorkDirs, undefined);
  assert.deepEqual(offPayload.extra, { keep: true });
});
