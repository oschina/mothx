// Monotonic request generations for UI panels. A panel captures the current
// generation before awaiting a network request and only applies the response
// when that generation is still current. This keeps a response from a closed
// preview, a replaced knowledge-base editor, or a previous panel target from
// overwriting newer state.
//
// Generations are tracked per logical channel so changing a target can
// invalidate its list/refresh/preview requests independently.
export function createRequestGate() {
  const generations = new Map();

  function begin(channel) {
    const next = (generations.get(channel) || 0) + 1;
    generations.set(channel, next);
    return next;
  }

  function current(channel) {
    return generations.get(channel) || 0;
  }

  function isCurrent(channel, token) {
    // Generation zero means "no request started yet", so a caller must always
    // capture a positive token with begin().
    return token > 0 && token === current(channel);
  }

  return { begin, current, isCurrent };
}
