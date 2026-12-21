// Transcript activity grouping and final-response projection. Pure helpers so
// the Svelte view only renders rows and node --test can verify ordering,
// grouping, and terminal conditions without a DOM.

import { shouldRenderAssistantMessage } from "./session-view.js";

const ACTIVITY_ROLES = new Set(["thinking", "toolCall", "toolResult"]);

function eventData(event) {
  if (!event || typeof event !== "object") return {};
  if (event.data && typeof event.data === "object") return event.data;
  if (typeof event.data === "string") {
    try {
      return JSON.parse(event.data) || {};
    } catch {
      return {};
    }
  }
  return {};
}

function eventType(event) {
  return String(event?.eventType || event?.event || "").toLowerCase();
}

// Only a successfully completed Run contributes its persisted assistant entry.
// Tool-before messages, streaming placeholders, failures, cancellation, and
// waiting-for-input Runs never appear here.
export function completedAssistantEntryIDs(runEvents = []) {
  const ids = new Set();
  for (const event of runEvents || []) {
    if (eventType(event) !== "finished" && eventType(event) !== "completed") continue;
    if (String(event?.status || "").toLowerCase() !== "completed") continue;
    const id = normalizeAssistantEntryKey(eventData(event).assistantEntryId);
    if (id) ids.add(id);
  }
  return ids;
}

export function normalizeAssistantEntryKey(id) {
  return String(id || "").trim().replace(/:assistant$/, "");
}

export function isFinalAssistantMessage(message, completedIDs = new Set()) {
  if (!message || message.role !== "assistant") return false;
  if (message.transientError || message.isError) return false;
  if (!String(message.content || "").trim() && !(message.attachments?.length > 0)) return false;
  const id = normalizeAssistantEntryKey(message.id);
  if (!id) return false;
  // completedAssistantEntryIDs normalizes ids once; a caller may still pass a
  // plain Set, so only normalize the message side here.
  const ids = completedIDs instanceof Set ? completedIDs : new Set(completedIDs || []);
  return ids.has(id);
}

function timestampMs(value) {
  const time = Date.parse(String(value || ""));
  return Number.isFinite(time) ? time : 0;
}

export function formatDuration(ms) {
  const value = Number(ms);
  if (!(value > 0)) return "";
  if (value < 10000) return `${Math.round(value / 100) / 10}s`;
  if (value < 60000) return `${Math.round(value / 1000)}s`;
  const minutes = Math.floor(value / 60000);
  const seconds = Math.round((value % 60000) / 1000);
  return `${minutes}m ${seconds}s`;
}

function compactPreview(text = "", limit = 180) {
  const normalized = String(text || "").replace(/\s+/g, " ").trim();
  if (normalized.length <= limit) return normalized;
  return `…${normalized.slice(-limit)}`;
}

function activityStats(items, live) {
  const thinkingItems = items.filter((item) => item.message?.role === "thinking");
  const toolItems = items.filter((item) => item.message?.role === "toolCall" || item.message?.role === "toolResult");
  const calls = items.filter((item) => item.message?.role === "toolCall");
  const results = items.filter((item) => item.message?.role === "toolResult");
  const completed = new Set(results.map((item) => item.message.toolCallId));
  const pendingCalls = calls.filter((item) => !completed.has(item.message.toolCallId));
  for (const item of pendingCalls) item.running = live;
  const failed = results.some((item) => item.message?.isError);
  const lastItem = items[items.length - 1];
  const endIndex = lastItem.index;
  const running = live && (pendingCalls.length > 0 || lastItem.message.role === "thinking");
  const thinkingRunning = running && lastItem?.message?.role === "thinking";
  const toolRunning = running && pendingCalls.length > 0 && lastItem?.message?.role !== "thinking";
  const thinkingText = thinkingItems.map((item) => String(item.message?.content || "")).filter(Boolean).join("\n\n");
  const toolNames = [...new Set(items
    .map((item) => item.message?.toolName)
    .filter(Boolean))];
  // Sum only each reasoning segment's positive duration; time spent between
  // segments (tool calls, approvals) is not thinking time.
  let durationMs = 0;
  for (const item of thinkingItems) {
    const started = timestampMs(item.message?.startedAt);
    const completed = timestampMs(item.message?.completedAt);
    if (started && completed && completed > started) durationMs += completed - started;
  }
  return {
    thinkingItems,
    toolItems,
    toolNames,
    toolCount: new Set(toolItems.map((item) => item.message?.toolCallId || item.message?.id || item.index)).size,
    pendingToolCount: pendingCalls.length,
    failed,
    live,
    running,
    thinkingRunning,
    toolRunning,
    thinkingText,
    thinkingPreview: compactPreview(thinkingText),
    durationMs,
    endIndex
  };
}

// Build render rows: user/assistant/plan entries stay standalone; contiguous
// thinking and tool entries between those boundaries become one in-place,
// collapsible activity group. A Run change also closes the current group so a
// streamed reasoning tail cannot bleed into another Run.
export function buildTranscriptRows(messages = [], options = {}) {
  const busy = Boolean(options.busy);
  const sessionKey = String(options.sessionKey || "");
  const rows = [];
  let activity = null;
  let activityRunId = "";

  const flush = (live = false) => {
    if (!activity) return;
    const first = activity.items[0];
    const anchor = first?.message?.streamKey
      || first?.message?.toolCallId
      || first?.message?.id
      || `index-${first?.index ?? 0}`;
    const stats = activityStats(activity.items, live);
    rows.push({
      kind: "activity",
      key: `${sessionKey}|${anchor}`,
      items: activity.items,
      startIndex: activity.startIndex,
      ...stats
    });
    activity = null;
    activityRunId = "";
  };

  messages.forEach((message, index) => {
    if (!message) return;
    if (ACTIVITY_ROLES.has(message.role)) {
      const runId = String(message.runId || "");
      if (activity && activityRunId && runId && runId !== activityRunId) flush();
      if (!activity) {
        activity = { items: [], startIndex: index };
        activityRunId = runId;
      }
      const identity = message.toolCallId || message.streamKey || message.id || index;
      activity.items.push({ message, index, key: message.role + ":" + identity });
      return;
    }
    // Empty assistant entries around tool calls do not start an answer.
    if (activity && message.role === "assistant" && !shouldRenderAssistantMessage(message, index, messages.length, false)) return;
    flush();
    rows.push({ kind: "message", message, index });
  });
  // Keep the tail mounted between a result and the next call in this run.
  flush(busy);
  return rows;
}

export function activityDefaultOpen(row, mode = "work", overrides = null) {
  if (!row) return false;
  if (overrides && Object.prototype.hasOwnProperty.call(overrides, row.key)) {
    return Boolean(overrides[row.key]);
  }
  if (row.live || row.running) return true;
  // Work mode keeps completed activity quiet. Code mode only opens the
  // tool-only groups by default; reasoning stays intentionally collapsed.
  return mode === "code" && row.toolCount > 0 && !(row.thinkingItems?.length);
}

export function activitySummary(row, tr = (key) => key) {
  if (!row) return "";
  const parts = [];
  if (row.thinkingRunning) {
    parts.push(tr("chat.activity.thinking"));
  } else if (row.toolRunning) {
    parts.push(tr(row.pendingToolCount === 1 ? "chat.activity.runningTool" : "chat.activity.runningTools", { count: row.pendingToolCount }));
  } else if (row.thinkingItems?.length) {
    if (row.durationMs) parts.push(tr("chat.activity.thoughtFor", { duration: formatDuration(row.durationMs) }));
    else parts.push(tr("chat.activity.thought"));
  }
  if (row.toolCount > 0 && !row.toolRunning) {
    parts.push(tr(row.toolCount === 1 ? "chat.activity.tool" : "chat.activity.tools", { count: row.toolCount }));
  }
  if (row.failed) parts.push(tr("chat.activity.failed"));
  return parts.join(" · ");
}
