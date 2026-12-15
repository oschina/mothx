// Transcript scroll behavior for a ChatPane: follow-output, scroll restoration,
// top-zone history pagination trigger, and bottom scrolling.

export function createChatScrollController(deps = {}) {
  let historyAutoLoadReady = false;
  let lastChatScrollTop = -1;
  let shouldFollowOutput = true;
  let scrollFrame = 0;

  const getScrollEl = () => deps.scrollElement?.() || null;
  const currentSession = () => deps.currentSession?.() || '';
  const nextTick = () => deps.nextTick?.();
  const requestFrame = deps.requestAnimationFrame || ((cb) => requestAnimationFrame(cb));
  const cancelFrame = deps.cancelAnimationFrame || ((id) => cancelAnimationFrame(id));

  function isChatNearBottom() {
    const scrollEl = getScrollEl();
    if (!scrollEl) return true;
    const distance = scrollEl.scrollHeight - scrollEl.scrollTop - scrollEl.clientHeight;
    return distance < 96;
  }

  function saveCurrentScrollPosition() {
    const scrollEl = getScrollEl();
    const sessionId = currentSession();
    if (!sessionId || !scrollEl) return;
    deps.saveScrollPosition?.(sessionId, {
      top: scrollEl.scrollTop,
      following: isChatNearBottom()
    });
  }

  // Enable scroll-top auto-loading only after the initial scroll-to-bottom
  // completed. The double rAF runs after scrollChatToBottom's own rAF, so
  // scroll events fired by programmatic resets during loading are ignored.
  function markHistoryAutoLoadWhenScrolled(id) {
    requestFrame(() => {
      requestFrame(() => {
        if (id === currentSession()) historyAutoLoadReady = true;
      });
    });
  }

  function handleChatScroll() {
    const scrollEl = getScrollEl();
    if (!scrollEl) return;
    shouldFollowOutput = isChatNearBottom();
    saveCurrentScrollPosition();
    // Scroll to top: load more history. Edge-triggered: only a user scroll
    // that moves from outside into the top zone counts; programmatic scroll
    // resets (refresh, session switch, message reload after a run) fire
    // scroll events too and must not start a load cascade.
    const top = scrollEl.scrollTop;
    const enteredTopZone = top < 80 && lastChatScrollTop >= 80;
    lastChatScrollTop = top;
    if (historyAutoLoadReady && enteredTopZone && deps.canLoadMore?.()) {
      deps.onLoadMore?.();
    }
  }

  // restoreChatScroll restores the per-session position saved before the pane
  // was unmounted. A pane that was following the output goes back to the
  // bottom (new content may have arrived while hidden); a pane the user had
  // scrolled up keeps its exact offset.
  async function restoreChatScroll(id) {
    const saved = deps.getScrollPosition?.(id);
    await nextTick();
    const scrollEl = getScrollEl();
    if (!scrollEl || id !== currentSession()) return;
    if (!saved || saved.following) {
      shouldFollowOutput = true;
      await scrollChatToBottom({ force: true });
      saveCurrentScrollPosition();
      return;
    }
    scrollEl.scrollTop = saved.top;
    lastChatScrollTop = scrollEl.scrollTop;
    shouldFollowOutput = false;
    saveCurrentScrollPosition();
  }

  async function scrollChatToBottom({ force = false } = {}) {
    if (!getScrollEl()) return;
    if (!force && !shouldFollowOutput) return;
    await nextTick();
    if (!getScrollEl()) return;
    if (scrollFrame) cancelFrame(scrollFrame);
    scrollFrame = requestFrame(() => {
      scrollFrame = 0;
      const scrollEl = getScrollEl();
      if (!scrollEl) return;
      if (!force && !shouldFollowOutput) return;
      scrollEl.scrollTop = scrollEl.scrollHeight;
      shouldFollowOutput = true;
    });
  }

  function onScrollAdjusted(top) {
    lastChatScrollTop = top;
    saveCurrentScrollPosition();
  }

  function resetSessionState() {
    historyAutoLoadReady = false;
    lastChatScrollTop = -1;
  }

  function setFollowOutput(value) {
    shouldFollowOutput = Boolean(value);
  }

  function clearAutoLoadReady() {
    historyAutoLoadReady = false;
  }

  function dispose() {
    if (scrollFrame) cancelFrame(scrollFrame);
    scrollFrame = 0;
  }

  return {
    isChatNearBottom,
    saveCurrentScrollPosition,
    markHistoryAutoLoadWhenScrolled,
    handleChatScroll,
    restoreChatScroll,
    scrollChatToBottom,
    onScrollAdjusted,
    resetSessionState,
    setFollowOutput,
    clearAutoLoadReady,
    dispose
  };
}
