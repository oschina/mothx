import test from 'node:test';
import assert from 'node:assert/strict';
import { createRequestGate } from './request-gate.js';

test('a request stays current until the same channel begins again', () => {
  const gate = createRequestGate();
  const first = gate.begin('target');
  assert.equal(first, 1);
  assert.equal(gate.current('target'), 1);
  assert.equal(gate.isCurrent('target', first), true);

  const second = gate.begin('target');
  assert.equal(second, 2);
  assert.equal(gate.isCurrent('target', first), false);
  assert.equal(gate.isCurrent('target', second), true);
});

test('channels are independent', () => {
  const gate = createRequestGate();
  const target = gate.begin('target');
  const preview = gate.begin('preview');
  gate.begin('refresh');
  assert.equal(gate.isCurrent('target', target), true);
  assert.equal(gate.isCurrent('preview', preview), true);
});

test('closing a preview or opening the next file invalidates the prior preview', () => {
  const gate = createRequestGate();
  const first = gate.begin('preview');
  const second = gate.begin('preview');
  assert.equal(gate.isCurrent('preview', first), false);
  assert.equal(gate.isCurrent('preview', second), true);

  // Closing the preview bumps the generation without starting a request.
  gate.begin('preview');
  assert.equal(gate.isCurrent('preview', second), false);
});

test('changing the target invalidates list, refresh, and preview results', () => {
  const gate = createRequestGate();
  const target = gate.begin('target');
  const refresh = gate.begin('refresh');
  const preview = gate.begin('preview');

  gate.begin('target');
  gate.begin('refresh');
  gate.begin('preview');

  assert.equal(gate.isCurrent('target', target), false);
  assert.equal(gate.isCurrent('refresh', refresh), false);
  assert.equal(gate.isCurrent('preview', preview), false);
});

test('unknown channels and missing tokens are never current', () => {
  const gate = createRequestGate();
  assert.equal(gate.current('missing'), 0);
  assert.equal(gate.isCurrent('missing', 0), false);
  assert.equal(gate.isCurrent('missing', undefined), false);
});
