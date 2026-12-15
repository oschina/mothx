<script>
  import { t } from '../../lib/preferences.js';
  import {
    compactPath,
    cronRunName,
    formatCacheRate,
    formatCompactTokens,
    formatContextUsageRate,
    isCronRun,
    sessionEventTooltip,
    sessionRunLabel,
    sessionRunStateClass
  } from '../../lib/chat-session-summary.js';

  export let summary = null;
</script>

{#if summary?.visible}
  <aside class="session-event-strip" title={sessionEventTooltip(summary, $t)}>
    <span class="dot {sessionRunStateClass(summary.lastRun)}"></span>
    <strong>{sessionRunLabel(summary.lastRun, $t)}</strong>
    {#if isCronRun(summary.lastRun)}
      <span class="event-kind cron">{$t('chat.sessionEvents.cron')}</span>
      {#if cronRunName(summary.lastRun)}<span>{cronRunName(summary.lastRun)}</span>{/if}
    {/if}
    {#if summary.workDir}<span class="path">{compactPath(summary.workDir)}</span>{/if}
    {#if summary.model}<span>{summary.model}</span>{/if}
    <span class="metric">{$t('chat.sessionEvents.tokens', { tokens: formatCompactTokens(summary.totalTokens) })}</span>
    {#if summary.contextUsage}
      <span class="metric context-usage">{$t('chat.sessionEvents.context', { rate: formatContextUsageRate(summary.contextUsage) })}</span>
    {/if}
    <span class="metric">{$t('chat.sessionEvents.cache', { rate: formatCacheRate(summary) })}</span>
    {#if summary.capabilityCount > 0}
      <span>{$t('chat.sessionEvents.capabilities', { count: summary.capabilityCount })}</span>
    {/if}
  </aside>
{/if}
