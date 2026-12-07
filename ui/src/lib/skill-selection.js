// Batch skill selection survives market/page switches, so each selected entry
// carries everything the install request needs instead of resolving against the
// currently rendered items.

export function skillSelectionKey(item) {
  return `${item.market}:${item.id}`;
}

export function toggleSkillSelection(selection, item) {
  const next = new Map(selection);
  const key = skillSelectionKey(item);
  if (next.has(key)) {
    next.delete(key);
  } else {
    next.set(key, { market: item.market, id: item.id, version: item.version || '' });
  }
  return next;
}

export function selectedSkillPayload(selection) {
  return [...selection.values()].map(({ market, id, version }) => ({ market, id, version }));
}

// A successful batch request may only clear the entries it submitted; anything
// selected while the request was in flight stays selected.
export function clearSubmittedSkills(selection, submittedKeys) {
  const next = new Map(selection);
  for (const key of submittedKeys) next.delete(key);
  return next;
}
