import test from "node:test";
import assert from "node:assert/strict";
import {
  activityDefaultOpen,
  activitySummary,
  buildTranscriptRows,
  completedAssistantEntryIDs,
  formatDuration,
  isFinalAssistantMessage
} from "./chat-activity.js";

test("final response requires a completed run entry with visible final content", () => {
  const runEvents = [
    { eventType: "finished", status: "completed", data: { assistantEntryId: "run-assistant-r1" } },
    { eventType: "failed", status: "failed", data: { assistantEntryId: "run-assistant-r2" } },
    { eventType: "finished", status: "cancelled", data: { assistantEntryId: "run-assistant-r3" } },
    { eventType: "finished", status: "completed", data: {} }
  ];
  const ids = completedAssistantEntryIDs(runEvents);
  assert.deepEqual([...ids], ["run-assistant-r1"]);

  const final = { id: "run-assistant-r1:assistant", role: "assistant", content: "final answer" };
  assert.equal(isFinalAssistantMessage(final, ids), true);
  assert.equal(isFinalAssistantMessage({ ...final, content: "", attachments: [{ name: "report.md" }] }, ids), true);
  assert.equal(isFinalAssistantMessage({ ...final, id: "run-assistant-r4:assistant", content: "streaming" }, ids), false);
  assert.equal(isFinalAssistantMessage({ ...final, content: "   " }, ids), false);
  assert.equal(isFinalAssistantMessage({ ...final, isError: true }, ids), false);
  assert.equal(isFinalAssistantMessage({ ...final, transientError: true }, ids), false);
  assert.equal(isFinalAssistantMessage({ ...final, id: "run-assistant-r2:assistant" }, ids), false);
  assert.equal(isFinalAssistantMessage({ ...final, id: "" }, ids), false);
  assert.equal(isFinalAssistantMessage({ ...final, content: "waiting" }, completedAssistantEntryIDs([
    { eventType: "finished", status: "waiting_for_input", data: { assistantEntryId: "run-assistant-r1" } }
  ])), false);
});

test("activity rows group thinking and tools between user, answer, and plan boundaries", () => {
  const messages = [
    { role: "user", content: "question" },
    { role: "thinking", content: "inspect", startedAt: "2026-12-20T00:00:00Z", completedAt: "2026-12-20T00:00:02Z", runId: "r1" },
    { role: "toolCall", toolName: "read", toolCallId: "c1", runId: "r1" },
    { role: "toolResult", toolName: "read", toolCallId: "c1", summary: "ok", runId: "r1" },
    { role: "assistant", content: "answer", id: "run-assistant-r1:assistant", runId: "r1" },
    { role: "plan", plan: { steps: [] } }
  ];
  const rows = buildTranscriptRows(messages, { busy: false, sessionKey: "s1" });
  assert.deepEqual(rows.map((row) => row.kind), ["message", "activity", "message", "message"]);
  const activity = rows[1];
  assert.equal(activity.toolCount, 1);
  assert.deepEqual(activity.toolNames, ["read"]);
  assert.equal(activity.thinkingText, "inspect");
  assert.equal(activity.durationMs, 2000);
  assert.equal(activity.running, false);
  assert.equal(formatDuration(activity.durationMs), "2s");
  assert.equal(activitySummary(activity, (key, params) => `${key}:${params?.count ?? params?.duration ?? ""}`), "chat.activity.thoughtFor:2s · chat.activity.tool:1");
});

test("thinking duration sums each segment and ignores the gaps between tools", () => {
  const rows = buildTranscriptRows([
    { role: "thinking", content: "first", runId: "r1", startedAt: "2026-12-20T00:00:00Z", completedAt: "2026-12-20T00:00:02Z" },
    { role: "toolCall", toolName: "bash", toolCallId: "c1", runId: "r1" },
    { role: "toolResult", toolName: "bash", toolCallId: "c1", runId: "r1" },
    { role: "thinking", content: "second", runId: "r1", startedAt: "2026-12-20T00:00:05Z", completedAt: "2026-12-20T00:00:07Z" },
    { role: "thinking", content: "still open", runId: "r1", startedAt: "2026-12-20T00:00:08Z" }
  ], { busy: false, sessionKey: "s1" });
  assert.equal(rows[0].durationMs, 4000, "only the two completed reasoning segments count");
  assert.equal(formatDuration(rows[0].durationMs), "4s");
});

test("a running thinking tail stays open only while it is the current end", () => {
  const thinking = { role: "thinking", content: "working", runId: "r1", startedAt: "2026-12-20T00:00:00Z" };
  let rows = buildTranscriptRows([{ role: "user", content: "q" }, thinking], { busy: true, sessionKey: "s1" });
  assert.equal(rows[1].running, true);
  assert.equal(rows[1].thinkingRunning, true);
  rows = buildTranscriptRows([{ role: "user", content: "q" }, thinking], { busy: false, sessionKey: "s1" });
  assert.equal(rows[1].running, false);
  rows = buildTranscriptRows([
    { role: "user", content: "q" },
    thinking,
    { role: "assistant", content: "partial" }
  ], { busy: true, sessionKey: "s1" });
  assert.equal(rows[1].running, false, "answer start closes the activity's running state");
});

test("a run switch closes the activity group instead of mixing reasoning", () => {
  const rows = buildTranscriptRows([
    { role: "thinking", content: "first", runId: "r1" },
    { role: "thinking", content: "second", runId: "r2" }
  ], { busy: true, sessionKey: "s1" });
  assert.equal(rows.length, 2);
  assert.equal(rows[0].thinkingText, "first");
  assert.equal(rows[1].thinkingText, "second");
  assert.notEqual(rows[0].key, rows[1].key);
});

test("tool-only activity summaries report the tool count", () => {
  const rows = buildTranscriptRows([
    { role: "toolCall", toolName: "bash", toolCallId: "c1" },
    { role: "toolResult", toolName: "bash", toolCallId: "c1", isError: true }
  ], { busy: false, sessionKey: "s1" });
  assert.equal(rows.length, 1);
  assert.equal(rows[0].failed, true);
  assert.equal(rows[0].toolCount, 1);
  assert.equal(rows[0].thinkingItems.length, 0);
});

test("only the last activity group of a busy transcript is running", () => {
  const rows = buildTranscriptRows([
    { role: "user", content: "q" },
    { role: "toolCall", toolName: "bash", toolCallId: "c1", runId: "r1" },
    { role: "thinking", content: "new run", runId: "r2", startedAt: "2026-12-20T00:00:00Z" }
  ], { busy: true, sessionKey: "s1" });
  assert.equal(rows[1].running, false, "an earlier unmatched call stays historical");
  assert.equal(rows[2].running, true);
  assert.equal(rows[2].thinkingRunning, true);
  assert.equal(rows[2].toolRunning, false);
});

test("a running tool is distinct from thinking", () => {
  const rows = buildTranscriptRows([
    { role: "thinking", content: "planned", completedAt: "2026-12-20T00:00:02Z", runId: "r1" },
    { role: "toolCall", toolName: "bash", toolCallId: "c1", runId: "r1" }
  ], { busy: true, sessionKey: "s1" });
  assert.equal(rows[0].running, true);
  assert.equal(rows[0].thinkingRunning, false);
  assert.equal(rows[0].toolRunning, true);
  assert.equal(rows[0].pendingToolCount, 1);
  assert.equal(activitySummary(rows[0], (key, params) => `${key}:${params?.count ?? ""}`), "chat.activity.runningTool:1");
});

test("activity default expansion follows Work/Code mode and user overrides", () => {
  const thinking = { kind: "activity", key: "s1|a", running: false, toolCount: 1, thinkingItems: [{}] };
  const toolOnly = { kind: "activity", key: "s1|b", running: false, toolCount: 2, thinkingItems: [] };
  assert.equal(activityDefaultOpen(thinking, "work"), false, "Work collapses finished activity");
  assert.equal(activityDefaultOpen(toolOnly, "work"), false);
  assert.equal(activityDefaultOpen(toolOnly, "code"), true, "Code opens tool-only groups");
  assert.equal(activityDefaultOpen(thinking, "code"), false, "Code keeps reasoning collapsed");
  assert.equal(activityDefaultOpen(thinking, "work", { "s1|a": true }), true, "a user override wins");
  assert.equal(activityDefaultOpen({ ...toolOnly, running: true }, "work"), true, "a running group stays open");
});

test("tool results update status without closing the live group between calls", () => {
  const messages = [{ role: "thinking", content: "prepare" }, { role: "toolCall", toolCallId: "a" }];
  const current = () => buildTranscriptRows(messages, { busy: true })[0];
  const first = current();
  assert.equal(first.items[1].running, true);
  messages.push({ role: "toolResult", toolCallId: "a" }, { role: "assistant", content: "" });
  const gap = current();
  assert.equal(gap.running, false);
  assert.equal(activityDefaultOpen(gap, "work"), true);
  assert.equal(activityDefaultOpen(gap, "code"), true);
  messages.push({ role: "toolCall", toolCallId: "b" });
  assert.equal(current().key, first.key);
  assert.equal(current().pendingToolCount, 1);
  assert.equal(activityDefaultOpen(current(), "work", { [first.key]: false }), false);
  messages.push({ role: "toolResult", toolCallId: "b", isError: true });
  assert.equal(current().failed, true);
  assert.equal(activityDefaultOpen(current()), true);
  assert.equal(activityDefaultOpen(buildTranscriptRows(messages)[0]), false);
  messages.push({ role: "assistant", content: "answer" });
  assert.equal(activityDefaultOpen(current()), false);
});

test("parallel tool calls keep their keys when a result is inserted and replay supplies IDs", () => {
  const a = { role: "toolCall", toolCallId: "a" };
  const b = { role: "toolCall", toolCallId: "b" };
  const before = buildTranscriptRows([a, b], { busy: true })[0];
  const after = buildTranscriptRows([
    { ...a, id: "entry-a" }, { role: "toolResult", toolCallId: "a" }, b
  ], { busy: true })[0];
  assert.equal(after.items[0].key, before.items[0].key);
  assert.equal(after.items[2].key, before.items[1].key);
  assert.notEqual(after.items[0].key, after.items[1].key);
  assert.deepEqual(after.items.filter((item) => item.running).map((item) => item.message.toolCallId), ["b"]);
});
