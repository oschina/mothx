// Coalesce adjacent streaming transcript deltas before they reach the shared
// run-event/session stores. The first delta of a group is emitted immediately
// so the user sees text without waiting. Every later delta in that same group
// is buffered and emitted at most once per fixed window, including right after
// a previous window flushed. Anything other than a matching delta flushes the
// pending group first, which keeps tool, status, run-switch, done/error, and
// disconnect order intact.

export const STREAM_COALESCE_WINDOW_MS = 50;

function payloadFrom(item) {
  if (item && typeof item.data === "object") return item.data;
  if (typeof item.data !== "string") return null;
  try {
    return JSON.parse(item.data);
  } catch {
    return null;
  }
}

function deltaIdentity(item) {
  if (item?.type !== "session_event" || item.event !== "transcript") return null;
  const payload = payloadFrom(item);
  const type = payload?.type;
  if (type !== "assistant_delta" && type !== "thinking_delta") return null;
  const content = payload?.message?.content;
  if (typeof content !== "string" || content.length === 0) return null;
  return {
    key: [
      item.sessionId || "",
      item.runId || "",
      payload?.runId || "",
      payload?.message?.agentId || "",
      payload?.message?.id || "",
      type
    ].join("\u0000"),
    content,
    payload
  };
}

function mergedDeltaItem(item, payload, text) {
  const message = { ...(payload?.message || {}), content: text };
  return {
    ...item,
    data: typeof item.data === "string"
      ? JSON.stringify({ ...(payload || {}), message })
      : { ...(payload || {}), message }
  };
}

// createStreamEventCoalescer returns push/flush/stop. Injection points keep the
// fixed-window behavior deterministic in tests without a DOM or fake timers.
export function createStreamEventCoalescer(options = {}) {
  const emit = typeof options.emit === "function" ? options.emit : () => {};
  const delayMs = Number(options.delayMs) > 0 ? Number(options.delayMs) : STREAM_COALESCE_WINDOW_MS;
  const setTimer = options.setTimer || setTimeout;
  const clearTimer = options.clearTimer || clearTimeout;
  let pending = null;
  // The group whose first chunk was already emitted. Continuing deltas for it
  // must wait for the next window instead of being emitted token by token after
  // each timer flush.
  let emittedGroupKey = "";

  function flush() {
    const group = pending;
    pending = null;
    if (!group) return;
    if (group.timer) clearTimer(group.timer);
    group.timer = 0;
    if (!group.text) return;
    emit(mergedDeltaItem(group.latestItem, group.latestPayload, group.text));
  }

  function startPending(item, delta, seedText) {
    pending = {
      key: delta.key,
      text: seedText,
      latestItem: item,
      latestPayload: delta.payload,
      timer: setTimer(() => {
        if (pending?.key === delta.key) flush();
      }, delayMs)
    };
  }

  function push(item) {
    const delta = deltaIdentity(item);
    if (!delta) {
      flush();
      emittedGroupKey = "";
      emit(item);
      return;
    }
    if (pending && pending.key === delta.key) {
      pending.text += delta.content;
      pending.latestItem = item;
      pending.latestPayload = delta.payload;
      return;
    }
    if (!pending && emittedGroupKey === delta.key) {
      startPending(item, delta, delta.content);
      return;
    }
    flush();
    emittedGroupKey = delta.key;
    emit(item);
  }

  function stop() {
    flush();
    emittedGroupKey = "";
  }

  return { push, flush, stop };
}
