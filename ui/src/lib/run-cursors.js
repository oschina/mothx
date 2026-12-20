// Durable WebSocket replay cursors address SQLite tables, not the in-memory
// broker sequence. Transcript replay frames carry the persisted entry cursor at
// data.message.seq; the outer broker seq must never advance entrySeq. Keeping
// the patch in one pure helper also preserves the other stream cursors when one
// stream advances.

export function runCursorPatch(item = {}) {
  if (!item?.sessionId) return null;
  if (item.stream === "transcript") {
    // A persisted assistant entry can expand to several transcript projections.
    // The sequence may only be acknowledged after the last projection arrives
    // (the server omits the flag there), so a disconnect before that frame must
    // replay the whole entry instead of skipping its remaining tool projections.
    if (item.data?.moreForSeq === true) return null;
    const seq = Number(item.data?.message?.seq || 0);
    if (!(seq > 0)) return null;
    return { sessionId: item.sessionId, key: "entrySeq", value: seq };
  }
  if (item.stream === "capability") {
    const seq = Number(item.data?.seq || 0);
    if (!(seq > 0)) return null;
    return { sessionId: item.sessionId, key: "capabilitySeq", value: seq };
  }
  // run_state and run frames keep the historical runSeq projection. Only
  // transcript frames are special: their outer seq is the broker cursor.
  const seq = Number(item.data?.seq || 0);
  if (!(seq > 0)) return null;
  return { sessionId: item.sessionId, key: "runSeq", value: seq };
}

export function applyRunCursorPatch(cursors = {}, item = {}) {
  const patch = runCursorPatch(item);
  if (!patch) return cursors;
  const current = cursors[patch.sessionId] || { entrySeq: 0, runSeq: 0, capabilitySeq: 0 };
  const value = Math.max(Number(current[patch.key] || 0), patch.value);
  if (value === Number(current[patch.key] || 0)) return cursors;
  return { ...cursors, [patch.sessionId]: { ...current, [patch.key]: value } };
}
