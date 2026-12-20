import { isActiveRunStatus, isCompletionActive } from './session-runs.js';

const VALID_MODES = ['plan', 'agent', 'yolo', 'os'];
const VALID_SANDBOX_LEVELS = ['standard', 'strict', 'none'];
const VALID_BACKENDS = ['bwrap', 'windows-token', 'sandbox-exec', 'none'];
const VALID_TARGETS = ['local', 'ssh'];
const VALID_HOSTINGS = ['exec-server', 'exec-server-resident'];
const VALID_REVIEWERS = ['ai', 'user', 'none'];
const VALID_RESTRICTIONS = ['sandbox_unavailable', 'strict_read_only', 'planning', 'source_forced'];

function record(value) {
  return value && typeof value === 'object' && !Array.isArray(value) ? value : null;
}

function trimmed(value) {
  return typeof value === 'string' ? value.trim() : '';
}

function known(value, allowed) {
  const token = trimmed(value);
  return allowed.includes(token) ? token : '';
}

function runIdentity(run) {
  const view = record(run);
  return view ? trimmed(view.runId) : '';
}

function expectedRunIdentity(runtime) {
  const execution = record(runtime.execution);
  if (execution) {
    const activeRun = record(execution.activeRun);
    if (!activeRun || !isActiveRunStatus(trimmed(activeRun.status))) return '';
    return runIdentity(activeRun);
  }
  const activeRun = record(runtime.activeRun);
  if (!activeRun || !isActiveRunStatus(trimmed(activeRun.status))) return '';
  return runIdentity(activeRun);
}

function sameSession(runtime, state) {
  const runtimeSession = trimmed(runtime.sessionId);
  const stateSession = trimmed(state?.sessionId);
  return !runtimeSession || !stateSession || runtimeSession === stateSession;
}

function executionMatchesSession(execution, runtime, state) {
  const executionSession = trimmed(execution.sessionId);
  if (!executionSession) return true;
  return executionSession === trimmed(runtime.sessionId) && executionSession === trimmed(state?.sessionId);
}

export function projectRunPermissions(runtime, state, selectedMode = '') {
  const snapshot = record(runtime);
  if (!snapshot || !sameSession(snapshot, state)) return null;
  const execution = record(snapshot.execution);
  if (execution) {
    if (!executionMatchesSession(execution, snapshot, state)) return null;
    if (execution.busy === false || trimmed(execution.state) === 'idle') return null;
  }
  const permissions = record(snapshot.runPermissions);
  if (!permissions) return null;
  const runId = expectedRunIdentity(snapshot);
  if (!runId || trimmed(permissions.runId) !== runId) return null;
  const completion = record(state?.completion);
  if (completion) {
    const completionRunId = trimmed(completion.runId);
    if (!isCompletionActive(state) || !completionRunId || completionRunId !== runId) return null;
  }
  const mode = known(permissions.mode, VALID_MODES);
  const sandboxLevel = known(permissions.sandboxLevel, VALID_SANDBOX_LEVELS);
  const reviewer = known(permissions.reviewer, VALID_REVIEWERS);
  if (!mode || !sandboxLevel || !reviewer) return null;
  const restrictions = [];
  if (Array.isArray(permissions.restrictions)) {
    for (const item of permissions.restrictions) {
      const restriction = known(item, VALID_RESTRICTIONS);
      if (restriction && !restrictions.includes(restriction)) restrictions.push(restriction);
    }
  }
  const currentMode = known(selectedMode, VALID_MODES);
  const nextMode = currentMode && currentMode !== mode ? currentMode : '';
  return {
    runId,
    mode,
    sandboxLevel,
    backend: known(permissions.backend, VALID_BACKENDS),
    target: known(permissions.target, VALID_TARGETS),
    hosting: known(permissions.hosting, VALID_HOSTINGS),
    reviewer,
    restrictions,
    selectedMode: currentMode,
    nextMode
  };
}

export function runPermissionsSummary(view, translate) {
  const permissions = record(view);
  if (!permissions) return '';
  const label = typeof translate === 'function' ? translate : (key) => key;
  const mode = known(permissions.mode, VALID_MODES);
  const sandboxLevel = known(permissions.sandboxLevel, VALID_SANDBOX_LEVELS);
  const reviewer = known(permissions.reviewer, VALID_REVIEWERS);
  if (!mode || !sandboxLevel || !reviewer) return '';
  const backend = known(permissions.backend, VALID_BACKENDS);
  const target = known(permissions.target, VALID_TARGETS);
  return [
    label(`chat.runtime.permissions.mode.${mode}`),
    label(`chat.runtime.permissions.sandbox.${sandboxLevel}`),
    backend ? label(`chat.runtime.permissions.backend.${backend}`) : '',
    target ? label(`chat.runtime.permissions.target.${target}`) : '',
    label('chat.runtime.permissions.reviewerShort', {
      reviewer: label(`chat.runtime.permissions.reviewer.${reviewer}`)
    })
  ].filter(Boolean).join(' · ');
}
