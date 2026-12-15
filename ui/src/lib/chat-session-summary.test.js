import assert from 'node:assert/strict';
import test from 'node:test';

import {
  buildSessionEventSummary,
  buildSubAgentSummary,
  compactPath,
  compactWorkDir,
  formatCacheRate,
  formatCompactTokens,
  formatContextUsageRate,
  isCronRun,
  mergeRunEvents,
  mergeSubAgents,
  normalizeContextUsage,
  normalizeRunUsage,
  planStatusLabel,
  sessionEventTooltip,
  sessionRunLabel,
  sessionRunStateClass,
  subAgentStateClass,
  subAgentStatusLabel
} from './chat-session-summary.js';

const tr = (key, params = {}) => `${key}${params.count !== undefined ? `:${params.count}` : ''}`;

test('mergeRunEvents keeps the newest event per run and parses usage/context', () => {
  const runs = mergeRunEvents([
    {
      runId: 'r1',
      eventType: 'started',
      status: 'running',
      model: 'm1',
      source: 'webui',
      timestamp: '2026-12-15T10:00:00Z',
      data: { workDir: '/repo' }
    },
    {
      runId: 'r1',
      eventType: 'finished',
      status: 'completed',
      model: 'm1',
      timestamp: '2026-12-15T10:00:05Z',
      data: {
        workDir: '/repo',
        usage: { prompt_tokens: 100, completion_tokens: 50, cache_read_tokens: 25 },
        contextUsage: { total_tokens: 128, context_window: 1000 }
      }
    },
    {
      runId: 'r2',
      eventType: 'started',
      status: 'running',
      source: 'cron',
      timestamp: '2026-12-15T10:01:00Z',
      data: { cronJobId: 'c1', cronJobName: 'nightly' }
    }
  ]);

  assert.equal(runs.length, 2);
  assert.equal(runs[0].runId, 'r2');
  assert.equal(runs[1].runId, 'r1');
  assert.equal(runs[1].status, 'completed');
  assert.deepEqual(runs[1].usage, {
    promptTokens: 100,
    completionTokens: 50,
    totalTokens: 150,
    cacheReadTokens: 25,
    cacheWriteTokens: 0
  });
  assert.deepEqual(runs[1].contextUsage, { totalTokens: 128, contextWindow: 1000, percent: 12.8 });
  assert.equal(isCronRun(runs[0]), true);
  assert.equal(isCronRun(runs[1]), false);
});

test('usage and context normalization reject empty or invalid payloads', () => {
  assert.equal(normalizeRunUsage({}), null);
  assert.equal(normalizeRunUsage(null), null);
  assert.deepEqual(normalizeRunUsage({ inputTokens: 10, outputTokens: 5 }), {
    promptTokens: 10,
    completionTokens: 5,
    totalTokens: 15,
    cacheReadTokens: 0,
    cacheWriteTokens: 0
  });
  assert.equal(normalizeContextUsage({ totalTokens: 10 }), null);
  assert.deepEqual(normalizeContextUsage({ tokens: 50, contextWindow: 200 }), {
    totalTokens: 50,
    contextWindow: 200,
    percent: 25
  });
});

test('buildSessionEventSummary aggregates runs and matches the active model/workDir', () => {
  const summary = buildSessionEventSummary([
    {
      runId: 'r1', eventType: 'finished', status: 'completed', model: 'm1',
      timestamp: '2026-12-15T10:00:00Z',
      data: { workDir: '/repo/a', usage: { prompt_tokens: 100, completion_tokens: 20, cache_read_tokens: 50 } }
    },
    {
      runId: 'r2', eventType: 'finished', status: 'completed', model: 'm2',
      timestamp: '2026-12-15T10:01:00Z',
      data: { workDir: '/repo/a', usage: { prompt_tokens: 200, completion_tokens: 30, cache_read_tokens: 100 }, contextUsage: { totalTokens: 50, contextWindow: 100 } }
    }
  ], [{ id: 'cap1' }], '/repo/a', 'm1');

  assert.equal(summary.visible, true);
  assert.equal(summary.runCount, 2);
  assert.equal(summary.capabilityCount, 1);
  assert.equal(summary.matchingRuns, 1);
  assert.equal(summary.totalTokens, 350);
  assert.equal(summary.promptTokens, 300);
  assert.equal(summary.cacheReadTokens, 150);
  assert.equal(summary.model, 'm1');
  assert.equal(summary.workDir, '/repo/a');
  assert.equal(summary.contextUsage.contextWindow, 100);
});

test('formatting helpers and localized labels', () => {
  assert.equal(formatCompactTokens(999), '999');
  assert.equal(formatCompactTokens(1500), '1.5K');
  assert.equal(formatCompactTokens(2_500_000), '2.5M');
  assert.equal(formatCacheRate({ promptTokens: 0 }), '--');
  assert.equal(formatCacheRate({ promptTokens: 100, cacheReadTokens: 33 }), '33%');
  assert.equal(formatContextUsageRate({ contextWindow: 100, percent: 42.6 }), '43%');
  assert.equal(compactPath('/a/b/c/d'), '.../c/d');
  assert.equal(compactPath('/a'), '/a');
  assert.equal(compactWorkDir('/a/b/repo'), 'repo');
  assert.equal(planStatusLabel('done', tr), 'chat.plan.done');
  assert.equal(sessionRunLabel({ status: 'running' }, tr), 'common.running');
  assert.equal(sessionRunStateClass({ status: 'failed' }), 'error');
  assert.match(sessionEventTooltip({
    lastRun: { status: 'running', timestamp: '2026-12-15T10:00:00Z' },
    workDir: '/repo',
    model: 'm1',
    totalTokens: 1500,
    promptTokens: 100,
    cacheReadTokens: 50,
    contextUsage: { contextWindow: 100, percent: 10 }
  }, tr), /m1.*1\.5K tokens/);
});

test('sub-agent summary, status helpers, and merge ordering', () => {
  const summary = buildSubAgentSummary([
    { id: 'b', status: 'done' },
    { id: 'a', status: 'running' }
  ], tr);
  assert.equal(summary.visible, true);
  assert.equal(summary.running, 1);
  assert.equal(summary.label, 'chat.subagents.running:1');
  assert.equal(subAgentStateClass({ status: 'error' }), 'error');
  assert.equal(subAgentStatusLabel('destroyed', tr), 'chat.subagents.destroyed');

  const merged = mergeSubAgents(
    [{ id: 'slow', startedAt: '2026-12-15T10:00:00Z', status: 'running' }],
    [
      { id: 'fast', startedAt: '2026-12-15T09:00:00Z', status: 'done' },
      { id: 'slow', status: 'done' }
    ]
  );
  assert.deepEqual(merged.map((item) => item.id), ['fast', 'slow']);
  assert.equal(merged[1].status, 'done');
});
