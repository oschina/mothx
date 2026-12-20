import test from "node:test";
import assert from "node:assert/strict";
import { createStreamEventCoalescer } from "./stream-coalesce.js";

function transcript(wsSeq, type, content, options = {}) {
  return {
    wsSeq,
    type: "session_event",
    sessionId: options.sessionId || "s1",
    event: "transcript",
    data: JSON.stringify({
      type,
      runId: options.runId || "r1",
      timestamp: options.timestamp || "2026-12-20T00:00:00Z",
      message: { id: options.messageId || "", role: "assistant", content, agentId: options.agentId || "" }
    })
  };
}

function objectTranscript(wsSeq, type, content, options = {}) {
  return {
    wsSeq,
    type: "session_event",
    sessionId: options.sessionId || "s1",
    event: "transcript",
    data: {
      type,
      runId: options.runId || "r1",
      timestamp: options.timestamp || "2026-12-20T00:00:00Z",
      message: { id: options.messageId || "", role: "assistant", content, agentId: options.agentId || "" }
    }
  };
}

function harness() {
  const emitted = [];
  const timers = [];
  const coalescer = createStreamEventCoalescer({
    emit: (item) => emitted.push(item),
    setTimer: (fn, ms) => {
      const timer = { fn, ms, cleared: false };
      timers.push(timer);
      return timer;
    },
    clearTimer: (timer) => {
      if (timer) timer.cleared = true;
    }
  });
  return { emitted, timers, coalescer };
}

test("emits the first delta immediately and merges later deltas in one fixed window", () => {
  const { emitted, timers, coalescer } = harness();
  coalescer.push(transcript(1, "assistant_delta", "Hello"));
  assert.equal(emitted.length, 1, "first chunk must be visible immediately");
  assert.equal(JSON.parse(emitted[0].data).message.content, "Hello");

  coalescer.push(transcript(2, "assistant_delta", " world"));
  coalescer.push(transcript(3, "assistant_delta", "  again"));
  assert.equal(emitted.length, 1, "same-key deltas wait for the window");
  assert.equal(timers.length, 1, "one fixed timer per group");

  timers[0].fn();
  assert.equal(emitted.length, 2);
  assert.equal(JSON.parse(emitted[1].data).message.content, " world  again", "whitespace and order are preserved");
  assert.equal(emitted[1].wsSeq, 3, "the merged frame carries the latest dedupe sequence");
  assert.equal(timers[0].cleared, true, "the timer is cleared after flushing");
});

test("tool, status, and non-delta frames flush the pending delta first", () => {
  const { emitted, coalescer } = harness();
  coalescer.push(transcript(1, "assistant_delta", "answer"));
  coalescer.push(transcript(2, "assistant_delta", " tail"));
  coalescer.push({
    wsSeq: 3,
    type: "session_event",
    sessionId: "s1",
    event: "tool_event",
    data: JSON.stringify({ tool: "read", status: "running", toolCallId: "c1" })
  });
  assert.deepEqual(
    emitted.map((item) => item.event),
    ["transcript", "transcript", "tool_event"]
  );
  assert.equal(JSON.parse(emitted[1].data).message.content, " tail");
  assert.equal(emitted[2].wsSeq, 3);
});

test("different type, message, agent, or run never merge", () => {
  for (const second of [
    transcript(2, "thinking_delta", "think"),
    transcript(2, "assistant_delta", "other", { messageId: "m2" }),
    transcript(2, "assistant_delta", "child", { agentId: "a1" }),
    transcript(2, "assistant_delta", "other-run", { runId: "r2" })
  ]) {
    const { emitted, coalescer } = harness();
    coalescer.push(transcript(1, "assistant_delta", "head"));
    coalescer.push(second);
    assert.equal(emitted.length, 2, "a different key must not be merged");
    assert.equal(JSON.parse(emitted[1].data).message.content, JSON.parse(second.data).message.content);
    coalescer.stop();
  }
});

test("after a window flush the next same-group token waits for the next window", () => {
  const { emitted, timers, coalescer } = harness();
  coalescer.push(transcript(1, "assistant_delta", "Hello"));
  assert.equal(emitted.length, 1, "first chunk is immediate");
  coalescer.push(transcript(2, "assistant_delta", " world"));
  assert.equal(timers.length, 1);
  timers[0].fn();
  assert.equal(emitted.length, 2, "window emits the accumulated text");

  coalescer.push(transcript(3, "assistant_delta", "!"));
  assert.equal(emitted.length, 2, "the token after a flush must not bypass the window");
  assert.equal(timers.length, 2, "a new window starts for the continuation");
  timers[1].fn();
  assert.equal(emitted.length, 3);
  assert.deepEqual(JSON.parse(emitted[2].data), {
    type: "assistant_delta",
    runId: "r1",
    timestamp: "2026-12-20T00:00:00Z",
    message: { id: "", role: "assistant", content: "!", agentId: "" }
  });
  assert.equal(JSON.parse(emitted[2].data).message.content, "!");
  assert.equal(emitted[2].wsSeq, 3);
});

test("a post-flush continuation keeps the complete payload for object and JSON input", () => {
  for (const make of [objectTranscript, transcript]) {
    const { emitted, timers, coalescer } = harness();
    coalescer.push(make(1, "assistant_delta", "Hello", { agentId: "a1" }));
    assert.equal(emitted.length, 1, "first chunk is immediate");
    coalescer.push(make(2, "assistant_delta", " world", { agentId: "a1" }));
    assert.equal(timers.length, 1);
    timers[0].fn();
    assert.equal(emitted.length, 2);
    const data = typeof emitted[1].data === "string" ? JSON.parse(emitted[1].data) : emitted[1].data;
    assert.deepEqual(data, {
      type: "assistant_delta",
      runId: "r1",
      timestamp: "2026-12-20T00:00:00Z",
      message: { id: "", role: "assistant", content: " world", agentId: "a1" }
    });
    coalescer.stop();
  }
});

test("stop flushes buffered text and clears the timer", () => {
  const { emitted, timers, coalescer } = harness();
  coalescer.push(transcript(1, "thinking_delta", "first"));
  coalescer.push(transcript(2, "thinking_delta", " second"));
  coalescer.stop();
  assert.equal(emitted.length, 2);
  assert.equal(JSON.parse(emitted[1].data).message.content, " second");
  assert.equal(timers[0].cleared, true);
});

test("the envelope run id also separates delta groups", () => {
  const { emitted, coalescer } = harness();
  const first = { ...transcript(1, "assistant_delta", "head"), runId: "run-a" };
  const second = { ...transcript(2, "assistant_delta", "other-run"), runId: "run-b" };
  coalescer.push(first);
  coalescer.push(second);
  assert.equal(emitted.length, 2, "a different envelope run id must not merge");
  assert.equal(JSON.parse(emitted[1].data).message.content, "other-run");
});
