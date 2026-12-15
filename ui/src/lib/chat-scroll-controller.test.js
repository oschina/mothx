import assert from 'node:assert/strict';
import test from 'node:test';

import { createChatScrollController } from './chat-scroll-controller.js';

function makeController(overrides = {}) {
  const scrollEl = { scrollHeight: 1000, scrollTop: 0, clientHeight: 200 };
  const saved = new Map();
  const frames = [];
  const state = {
    sessionID: 'scroll-s1',
    canLoadMore: true,
    loadMoreCalls: 0,
    saved: []
  };
  const deps = {
    currentSession: () => state.sessionID,
    scrollElement: () => scrollEl,
    nextTick: async () => {},
    getScrollPosition: (id) => saved.get(id) || null,
    saveScrollPosition: (id, position) => {
      saved.set(id, position);
      state.saved.push([id, position]);
    },
    canLoadMore: () => state.canLoadMore,
    onLoadMore: () => { state.loadMoreCalls += 1; },
    requestAnimationFrame: (cb) => {
      frames.push(cb);
      return frames.length;
    },
    cancelAnimationFrame: () => {},
    ...overrides
  };
  const controller = createChatScrollController(deps);
  const flushFrames = () => {
    while (frames.length) frames.shift()();
  };
  return { controller, scrollEl, state, saved, flushFrames };
}

test('handleChatScroll enters the top zone once and triggers history loading', () => {
  const { controller, scrollEl, state, flushFrames } = makeController();
  scrollEl.scrollTop = 300;
  controller.handleChatScroll();
  controller.markHistoryAutoLoadWhenScrolled('scroll-s1');
  flushFrames();

  scrollEl.scrollTop = 50;
  controller.handleChatScroll();
  assert.equal(state.loadMoreCalls, 1);

  scrollEl.scrollTop = 30;
  controller.handleChatScroll();
  assert.equal(state.loadMoreCalls, 1, 'staying in the top zone must not cascade loads');

  state.canLoadMore = false;
  scrollEl.scrollTop = 200;
  controller.handleChatScroll();
  scrollEl.scrollTop = 50;
  controller.handleChatScroll();
  assert.equal(state.loadMoreCalls, 1);
});

test('restoreChatScroll follows output or restores a scrolled-up offset', async () => {
  const { controller, scrollEl, saved, flushFrames } = makeController();
  scrollEl.scrollTop = 120;
  await controller.restoreChatScroll('scroll-s1');
  flushFrames();
  assert.equal(scrollEl.scrollTop, 1000);

  saved.set('scroll-s1', { top: 40, following: false });
  scrollEl.scrollTop = 0;
  await controller.restoreChatScroll('scroll-s1');
  assert.equal(scrollEl.scrollTop, 40);
  assert.equal(saved.get('scroll-s1').top, 40);
  flushFrames();
});

test('scrollChatToBottom respects follow state unless forced', async () => {
  const { controller, scrollEl, saved, flushFrames } = makeController();
  saved.set('scroll-s1', { top: 10, following: false });
  await controller.restoreChatScroll('scroll-s1');
  await controller.scrollChatToBottom();
  flushFrames();
  assert.equal(scrollEl.scrollTop, 10);

  await controller.scrollChatToBottom({ force: true });
  flushFrames();
  assert.equal(scrollEl.scrollTop, 1000);
});

test('resetSessionState disables auto-load until marked again', () => {
  const { controller, scrollEl, state, flushFrames } = makeController();
  scrollEl.scrollTop = 300;
  controller.handleChatScroll();
  controller.markHistoryAutoLoadWhenScrolled('scroll-s1');
  flushFrames();
  controller.resetSessionState();
  scrollEl.scrollTop = 50;
  controller.handleChatScroll();
  assert.equal(state.loadMoreCalls, 0);
});
