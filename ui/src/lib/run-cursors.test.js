import test from "node:test";
import assert from "node:assert/strict";
import { applyRunCursorPatch, runCursorPatch } from "./run-cursors.js";

test("transcript replay advances entrySeq from data.message.seq, not the broker seq", () => {
  const item = {
    type: "session_event",
    sessionId: "s1",
    stream: "transcript",
    seq: 991,
    data: { type: "message", message: { id: "e1:assistant", seq: 7, role: "assistant" } }
  };
  assert.deepEqual(runCursorPatch(item), { sessionId: "s1", key: "entrySeq", value: 7 });
});

test("transcript frames without a persisted message seq do not advance a cursor", () => {
  const item = {
    type: "session_event",
    sessionId: "s1",
    stream: "transcript",
    seq: 88,
    data: { type: "assistant_delta", message: { content: "token" } }
  };
  assert.equal(runCursorPatch(item), null);
});

test("updating one stream preserves the other durable cursors", () => {
  const cursors = {
    s1: { entrySeq: 7, runSeq: 12, capabilitySeq: 3 }
  };
  const next = applyRunCursorPatch(cursors, {
    type: "session_event",
    sessionId: "s1",
    stream: "transcript",
    seq: 500,
    data: { type: "message", message: { id: "e8:assistant", seq: 8 } }
  });
  assert.deepEqual(next.s1, { entrySeq: 8, runSeq: 12, capabilitySeq: 3 });

  const run = applyRunCursorPatch(next, {
    type: "session_event",
    sessionId: "s1",
    stream: "run",
    data: { seq: 13 }
  });
  assert.deepEqual(run.s1, { entrySeq: 8, runSeq: 13, capabilitySeq: 3 });
});

test("a projection with moreForSeq waits for its last frame before acknowledging the entry", () => {
  const first = {
    type: "session_event",
    sessionId: "s1",
    stream: "transcript",
    seq: 900,
    data: { type: "message", moreForSeq: true, message: { id: "e7:assistant", seq: 7, role: "assistant" } }
  };
  const last = {
    type: "session_event",
    sessionId: "s1",
    stream: "transcript",
    seq: 901,
    data: { type: "message", message: { id: "e7:tool:0", seq: 7, role: "toolCall", toolCallId: "c1" } }
  };
  assert.equal(runCursorPatch(first), null);
  assert.deepEqual(runCursorPatch(last), { sessionId: "s1", key: "entrySeq", value: 7 });
});

test("same entry seq with several records stays idempotent", () => {
  const cursors = { s1: { entrySeq: 7, runSeq: 0, capabilitySeq: 0 } };
  const again = applyRunCursorPatch(cursors, {
    type: "session_event",
    sessionId: "s1",
    stream: "transcript",
    data: { type: "message", message: { id: "e7:tool:0", seq: 7 } }
  });
  assert.equal(again, cursors);
});
