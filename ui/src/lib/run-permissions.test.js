import test from 'node:test';
import assert from 'node:assert/strict';
import { projectRunPermissions, runPermissionsSummary } from './run-permissions.js';

function runtimeWith(overrides = {}) {
  return {
    sessionId: 'session-a',
    execution: { activeRun: { runId: 'run-a', status: 'running' } },
    runPermissions: {
      runId: 'run-a',
      mode: 'agent',
      sandboxLevel: 'standard',
      backend: 'bwrap',
      target: 'ssh',
      hosting: 'exec-server-resident',
      reviewer: 'user',
      restrictions: ['strict_read_only']
    },
    ...overrides
  };
}

test('projects a matching active run permission view', () => {
  const result = projectRunPermissions(
    runtimeWith(),
    { sessionId: 'session-a', completion: { runId: 'run-a', status: 'running' } },
    'agent'
  );
  assert.deepEqual(result, {
    runId: 'run-a',
    mode: 'agent',
    sandboxLevel: 'standard',
    backend: 'bwrap',
    target: 'ssh',
    hosting: 'exec-server-resident',
    reviewer: 'user',
    restrictions: ['strict_read_only'],
    selectedMode: 'agent',
    nextMode: ''
  });
});

test('marks a different selected mode as the next mode without changing the run mode', () => {
  const result = projectRunPermissions(
    runtimeWith(),
    { sessionId: 'session-a', completion: null },
    'plan'
  );
  assert.equal(result.mode, 'agent');
  assert.equal(result.selectedMode, 'plan');
  assert.equal(result.nextMode, 'plan');
  const summary = runPermissionsSummary(result, (key) => key);
  assert.match(summary, /chat.runtime.permissions.mode.agent/);
  assert.equal(summary.includes('chat.runtime.permissions.mode.plan'), false);
});

test('rejects a starting completion without an admitted run identity', () => {
  assert.equal(
    projectRunPermissions(
      runtimeWith(),
      { sessionId: 'session-a', completion: { runId: '', status: 'starting' } }
    ),
    null
  );
});

test('rejects terminal completions while the old run snapshot is still running', () => {
  const runtime = runtimeWith({ execution: { activeRun: { runId: 'run-a', status: 'running' } } });
  for (const status of ['completed', 'failed', 'cancelled']) {
    assert.equal(
      projectRunPermissions(runtime, { sessionId: 'session-a', completion: { runId: 'run-a', status } }),
      null
    );
  }
});

test('keeps permissions visible while the matching completion is cancelling', () => {
  const result = projectRunPermissions(
    runtimeWith(),
    { sessionId: 'session-a', completion: { runId: 'run-a', status: 'cancel_requested' } }
  );
  assert.equal(result?.runId, 'run-a');
  assert.equal(result?.mode, 'agent');
});

test('keeps refreshing active runs without a local completion', () => {
  const result = projectRunPermissions(runtimeWith(), { sessionId: 'session-a', completion: null });
  assert.equal(result?.runId, 'run-a');
});

test('rejects a stale active run when execution is explicitly idle or not busy', () => {
  const staleRun = { runId: 'run-a', status: 'running' };
  assert.equal(
    projectRunPermissions(
      runtimeWith({ execution: { busy: false, running: false, activeRun: staleRun } }),
      { sessionId: 'session-a' }
    ),
    null
  );
  assert.equal(
    projectRunPermissions(
      runtimeWith({ execution: { busy: true, running: true, state: 'idle', activeRun: staleRun } }),
      { sessionId: 'session-a' }
    ),
    null
  );
});

test('rejects an execution session that does not match the runtime and selected session', () => {
  const permissions = runtimeWith().runPermissions;
  assert.equal(
    projectRunPermissions(
      runtimeWith({ execution: { sessionId: 'session-other', activeRun: { runId: 'run-a', status: 'running' } }, runPermissions: permissions }),
      { sessionId: 'session-a' }
    ),
    null
  );
  assert.equal(
    projectRunPermissions(
      runtimeWith({ execution: { sessionId: 'session-a', activeRun: { runId: 'run-a', status: 'running' } }, runPermissions: permissions }),
      { sessionId: 'session-b' }
    ),
    null
  );
});

test('requires an active run identity and rejects terminal runs', () => {
  assert.equal(projectRunPermissions(null, { sessionId: 'session-a' }), null);
  assert.equal(projectRunPermissions({ sessionId: 'session-a', runPermissions: runtimeWith().runPermissions }, { sessionId: 'session-a' }), null);
  assert.equal(projectRunPermissions(runtimeWith({ execution: { activeRun: { runId: 'run-a', status: 'completed' } } }), { sessionId: 'session-a' }), null);
  assert.equal(projectRunPermissions(runtimeWith({ execution: null, activeRun: { runId: 'run-a', status: 'failed' } }), { sessionId: 'session-a' }), null);
});

test('does not show permissions for an older server without the field', () => {
  const withoutPermissions = runtimeWith();
  delete withoutPermissions.runPermissions;
  assert.equal(projectRunPermissions(withoutPermissions, { sessionId: 'session-a' }), null);
  assert.equal(projectRunPermissions({ ...runtimeWith(), runPermissions: null }, { sessionId: 'session-a' }), null);
});

test('prefers the authoritative execution run identity over stale legacy run data', () => {
  const runtime = runtimeWith({
    activeRun: { runId: 'run-stale', status: 'running' },
    execution: { activeRun: { runId: 'run-a', status: 'running' } }
  });
  assert.equal(projectRunPermissions(runtime, { sessionId: 'session-a' })?.runId, 'run-a');
  runtime.activeRun.runId = 'run-a';
  runtime.execution.activeRun.runId = 'run-new';
  assert.equal(projectRunPermissions(runtime, { sessionId: 'session-a' }), null);
});

test('rejects mismatched permission, completion, and session identities', () => {
  const runtime = runtimeWith();
  const permissions = { ...runtime.runPermissions, runId: 'run-other' };
  assert.equal(projectRunPermissions(runtimeWith({ runPermissions: permissions }), { sessionId: 'session-a' }), null);
  assert.equal(projectRunPermissions(runtime, { sessionId: 'session-a', completion: { runId: 'run-other', status: 'running' } }), null);
  assert.equal(projectRunPermissions(runtime, { sessionId: 'session-b' }), null);
});

test('keeps projections isolated when the selected session changes', () => {
  const sessionA = {
    runtime: runtimeWith(),
    state: { sessionId: 'session-a', completion: { runId: 'run-a', status: 'running' } }
  };
  const sessionB = {
    runtime: runtimeWith({ sessionId: 'session-b' }),
    state: { sessionId: 'session-b', completion: { runId: 'run-b', status: 'running' } }
  };
  const resultA = projectRunPermissions(sessionA.runtime, sessionA.state);
  const resultB = projectRunPermissions(sessionB.runtime, sessionB.state);
  assert.equal(resultA.runId, 'run-a');
  assert.equal(resultB, null);
  assert.equal(projectRunPermissions(sessionA.runtime, sessionB.state), null);
});

test('only exposes known optional fields and restrictions', () => {
  const runtime = runtimeWith();
  runtime.runPermissions.backend = '/private/backend';
  runtime.runPermissions.target = 'user@private-host';
  runtime.runPermissions.hosting = 'private-host';
  runtime.runPermissions.restrictions = ['sandbox_unavailable', '/private/path', 'planning', 'sandbox_unavailable'];
  const result = projectRunPermissions(runtime, { sessionId: 'session-a' });
  assert.equal(result.backend, '');
  assert.equal(result.target, '');
  assert.equal(result.hosting, '');
  assert.deepEqual(result.restrictions, ['sandbox_unavailable', 'planning']);
  assert.equal(JSON.stringify(result).includes('/private'), false);
  assert.equal(JSON.stringify(result).includes('private-host'), false);
});

test('hides absent optional fields instead of adding defaults', () => {
  const runtime = runtimeWith({
    runPermissions: {
      runId: 'run-a',
      mode: 'yolo',
      sandboxLevel: 'none',
      reviewer: 'none'
    }
  });
  const result = projectRunPermissions(runtime, { sessionId: 'session-a' });
  assert.equal(result.backend, '');
  assert.equal(result.target, '');
  assert.equal(result.hosting, '');
  assert.deepEqual(result.restrictions, []);
});

test('rejects unknown required permission values', () => {
  const runtime = runtimeWith();
  runtime.runPermissions.mode = 'raw-mode';
  assert.equal(projectRunPermissions(runtime, { sessionId: 'session-a' }), null);
  runtime.runPermissions.mode = 'agent';
  runtime.runPermissions.sandboxLevel = 'raw-sandbox';
  assert.equal(projectRunPermissions(runtime, { sessionId: 'session-a' }), null);
  runtime.runPermissions.sandboxLevel = 'standard';
  runtime.runPermissions.reviewer = 'raw-reviewer';
  assert.equal(projectRunPermissions(runtime, { sessionId: 'session-a' }), null);
});

test('summarizes only available localized fields for the inline status', () => {
  const translated = [];
  const translate = (key, params = {}) => {
    translated.push(key);
    return params.reviewer ? `${key}:${params.reviewer}` : key;
  };
  const runtime = runtimeWith();
  runtime.runPermissions.backend = '';
  const view = projectRunPermissions(runtime, { sessionId: 'session-a' });
  const summary = runPermissionsSummary(view, translate);
  assert.match(summary, /chat.runtime.permissions.mode.agent/);
  assert.match(summary, /chat.runtime.permissions.sandbox.standard/);
  assert.match(summary, /chat.runtime.permissions.target.ssh/);
  assert.match(summary, /chat.runtime.permissions.reviewer.user/);
  assert.equal(summary.includes('chat.runtime.permissions.backend'), false);
  assert.equal(translated.includes('chat.runtime.permissions.hosting.exec-server-resident'), false);
});
