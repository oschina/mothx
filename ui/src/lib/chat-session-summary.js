// Pure projections for the chat session-event strip and sub-agent summary.
// Kept out of ChatPane so the formatting and aggregation rules are unit-testable.

import { upsertMessageInList } from './session-view.js';

export function buildSessionEventSummary(runEvents = [], capabilityEvents = [], workDir = '', model = '') {
  const runs = mergeRunEvents(runEvents);
  const currentModel = model && model !== 'default' ? model : '';
  const matchingRuns = runs.filter((run) => {
    if (!run.usage && !run.contextUsage) return false;
    if (currentModel && run.model && run.model !== currentModel) return false;
    if (workDir && run.workDir && run.workDir !== workDir) return false;
    return true;
  });
  const contextRun = matchingRuns.find((run) => run.contextUsage) || runs.find((run) => run.contextUsage);
  const totals = runs.reduce((acc, run) => {
    if (!run.usage) return acc;
    acc.promptTokens += run.usage.promptTokens;
    acc.completionTokens += run.usage.completionTokens;
    acc.totalTokens += run.usage.totalTokens;
    acc.cacheReadTokens += run.usage.cacheReadTokens;
    acc.cacheWriteTokens += run.usage.cacheWriteTokens;
    return acc;
  }, { promptTokens: 0, completionTokens: 0, totalTokens: 0, cacheReadTokens: 0, cacheWriteTokens: 0 });
  return {
    visible: runs.length > 0 || capabilityEvents.length > 0,
    lastRun: runs[0] || null,
    runCount: runs.length,
    capabilityCount: capabilityEvents.length,
    model: currentModel || runs[0]?.model || '',
    workDir: workDir || runs[0]?.workDir || '',
    matchingRuns: matchingRuns.length,
    contextUsage: contextRun?.contextUsage || null,
    ...totals
  };
}

export function buildSubAgentSummary(agents = [], tr = (key) => key) {
  const list = (agents || []).filter((item) => item?.id);
  const running = list.filter((item) => item.status === 'running' || item.status === 'ready').length;
  const failed = list.filter((item) => item.status === 'error' || item.status === 'failed').length;
  const done = list.filter((item) => item.status === 'done' || item.status === 'destroyed').length;
  return {
    visible: list.length > 0,
    count: list.length,
    running,
    failed,
    done,
    label: running > 0
      ? tr('chat.subagents.running', { count: running, total: list.length })
      : failed > 0
        ? tr('chat.subagents.failed', { count: failed, total: list.length })
        : tr('chat.subagents.done', { count: done || list.length, total: list.length })
  };
}

export function subAgentStateClass(agent) {
  if (!agent) return 'done';
  if (agent.status === 'error' || agent.status === 'failed') return 'error';
  if (agent.status === 'running' || agent.status === 'ready') return 'running';
  return 'done';
}

export function subAgentStatusLabel(status, tr = (key) => key) {
  if (status === 'running' || status === 'ready') return tr('common.running');
  if (status === 'error' || status === 'failed') return tr('common.failed');
  if (status === 'destroyed') return tr('chat.subagents.destroyed');
  return tr('common.completed');
}

export function mergeSubAgents(existing = [], incoming = []) {
  const byID = new Map();
  for (const item of existing) {
    if (item?.id) byID.set(item.id, item);
  }
  for (const item of incoming) {
    if (!item?.id) continue;
    byID.set(item.id, { ...byID.get(item.id), ...item });
  }
  return Array.from(byID.values()).sort((a, b) => {
    const left = Date.parse(a.startedAt || a.updatedAt || '') || 0;
    const right = Date.parse(b.startedAt || b.updatedAt || '') || 0;
    if (left !== right) return left - right;
    return String(a.id).localeCompare(String(b.id));
  });
}

export function mergeMessageLists(base = [], live = []) {
  let out = [...base];
  for (const item of live) {
    out = upsertMessageInList(out, item);
  }
  return out;
}

export function mergeRunEvents(events = []) {
  const byRun = new Map();
  for (const event of events) {
    const runId = event.runId || event.id || '';
    if (!runId) continue;
    const run = byRun.get(runId) || {
      runId,
      eventType: '',
      status: '',
      source: '',
      data: null,
      model: '',
      mode: '',
      workDir: '',
      timestamp: '',
      usage: null
    };
    const eventTime = Date.parse(event.timestamp || '') || 0;
    const runTime = Date.parse(run.timestamp || '') || 0;
    if (eventTime >= runTime) {
      run.timestamp = event.timestamp || run.timestamp;
      run.eventType = event.eventType || run.eventType;
      run.status = event.status || run.status;
    }
    if (event.model) run.model = event.model;
    if (event.mode) run.mode = event.mode;
    if (event.source) run.source = event.source;
    if (event.data && typeof event.data === 'object') run.data = { ...(run.data || {}), ...event.data };
    if (event.data?.workDir) run.workDir = event.data.workDir;
    const usage = normalizeRunUsage(event.data?.usage);
    if (usage) run.usage = usage;
    const contextUsage = normalizeContextUsage(event.data?.contextUsage || event.data?.context_usage);
    if (contextUsage) run.contextUsage = contextUsage;
    byRun.set(runId, run);
  }
  return Array.from(byRun.values())
    .sort((a, b) => (Date.parse(b.timestamp || '') || 0) - (Date.parse(a.timestamp || '') || 0));
}

export function normalizeRunUsage(raw) {
  if (!raw || typeof raw !== 'object') return null;
  const promptTokens = readNumber(raw, ['prompt_tokens', 'promptTokens', 'inputTokens', 'input']);
  const completionTokens = readNumber(raw, ['completion_tokens', 'completionTokens', 'outputTokens', 'output']);
  const cacheReadTokens = readNumber(raw, ['cache_read_tokens', 'cacheReadTokens', 'cacheRead', 'cached_tokens']);
  const cacheWriteTokens = readNumber(raw, ['cache_write_tokens', 'cacheWriteTokens', 'cacheWrite']);
  const explicitTotal = readNumber(raw, ['total_tokens', 'totalTokens']);
  const totalTokens = explicitTotal || promptTokens + completionTokens;
  if (promptTokens === 0 && completionTokens === 0 && totalTokens === 0 && cacheReadTokens === 0 && cacheWriteTokens === 0) return null;
  return { promptTokens, completionTokens, totalTokens, cacheReadTokens, cacheWriteTokens };
}

export function normalizeContextUsage(raw) {
  if (!raw || typeof raw !== 'object') return null;
  const totalTokens = readNumber(raw, ['total_tokens', 'totalTokens', 'tokens']);
  const contextWindow = readNumber(raw, ['context_window', 'contextWindow']);
  if (contextWindow <= 0) return null;
  const reportedPercent = Number(raw.percent);
  const percent = Number.isFinite(reportedPercent)
    ? reportedPercent
    : (totalTokens / contextWindow) * 100;
  return { totalTokens, contextWindow, percent };
}

function readNumber(source, keys) {
  for (const key of keys) {
    const value = Number(source?.[key]);
    if (Number.isFinite(value) && value > 0) return value;
  }
  return 0;
}

export function sessionRunStateClass(run) {
  if (!run) return 'done';
  if (run.status === 'failed' || run.eventType === 'failed') return 'error';
  if (run.status === 'running' || run.eventType === 'started') return 'running';
  return 'done';
}

export function sessionRunLabel(run, tr = (key) => key) {
  if (!run) return tr('chat.sessionEvents.idle');
  if (run.status === 'running' || run.eventType === 'started') return tr('common.running');
  if (run.status === 'failed' || run.eventType === 'failed') return tr('common.failed');
  if (run.status === 'canceled' || run.eventType === 'canceled') return tr('chat.sessionEvents.canceled');
  return tr('common.completed');
}

export function isCronRun(run) {
  return run?.source === 'cron' || Boolean(run?.data?.cronJobId);
}

export function cronRunName(run) {
  return run?.data?.cronJobName || '';
}

export function formatCompactTokens(value) {
  const n = Number(value) || 0;
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(n >= 10_000_000 ? 0 : 1)}M`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(n >= 10_000 ? 0 : 1)}K`;
  return String(n);
}

export function formatCacheRate(summary) {
  if (!summary || summary.promptTokens <= 0) return '--';
  const pct = Math.min(100, Math.max(0, (summary.cacheReadTokens / summary.promptTokens) * 100));
  return `${Math.round(pct)}%`;
}

export function formatContextUsageRate(usage) {
  if (!usage || usage.contextWindow <= 0) return '--';
  return `${Math.round(Math.max(0, usage.percent))}%`;
}

export function compactPath(path) {
  if (!path) return '';
  const normalized = String(path).replace(/[\\/]+$/, '');
  const parts = normalized.split(/[\\/]/).filter(Boolean);
  if (parts.length <= 2) return normalized || '/';
  return `.../${parts.slice(-2).join('/')}`;
}

export function compactWorkDir(path) {
  if (!path) return '';
  const parts = String(path).split(/[\\/]/).filter(Boolean);
  if (parts.length === 0) return '/';
  return parts[parts.length - 1];
}

export function sessionEventTooltip(summary, tr = (key) => key) {
  if (!summary) return '';
  const parts = [];
  if (isCronRun(summary.lastRun)) {
    parts.push(tr('chat.sessionEvents.cron'));
    if (cronRunName(summary.lastRun)) parts.push(cronRunName(summary.lastRun));
  }
  if (summary.workDir) parts.push(summary.workDir);
  if (summary.model) parts.push(summary.model);
  parts.push(`${formatCompactTokens(summary.totalTokens)} tokens`);
  if (summary.contextUsage) {
    parts.push(tr('chat.sessionEvents.context', { rate: formatContextUsageRate(summary.contextUsage) }));
  }
  parts.push(`cache ${formatCacheRate(summary)}`);
  if (summary.lastRun?.timestamp) parts.push(formatEventTime(summary.lastRun.timestamp));
  return parts.join(' · ');
}

export function formatEventTime(value) {
  if (!value) return '';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '';
  return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' });
}

export function planStatusLabel(status, tr = (key) => key) {
  switch (status) {
    case 'done': return tr('chat.plan.done');
    case 'running': return tr('chat.plan.running');
    case 'failed': return tr('chat.plan.failed');
    default: return tr('chat.plan.pending');
  }
}
