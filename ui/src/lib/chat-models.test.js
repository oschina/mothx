import assert from 'node:assert/strict';
import test from 'node:test';

import {
  defaultModelForProvider,
  resolveEffectiveProvider,
  resolveSelectedProvider
} from './chat-models.js';

const catalog = {
  providers: ['p1', 'p2'],
  defaultProvider: 'p2',
  defaultModel: 'p2-default',
  models: [
    { id: 'p1-model', provider: 'p1' },
    { id: 'p2-default', provider: 'p2' },
    { id: 'p2-other', provider: 'p2' }
  ]
};
const options = [
  { value: 'p1', label: 'p1' },
  { value: 'p2', label: 'p2' }
];

test('defaultModelForProvider prefers the catalog default within the provider', () => {
  assert.equal(defaultModelForProvider('p2', catalog), 'p2-default');
  assert.equal(defaultModelForProvider('p1', { ...catalog, defaultModel: 'p2-default' }), 'p1-model');
  assert.equal(defaultModelForProvider('missing', catalog), '');
  assert.equal(defaultModelForProvider('', catalog), '');
});

test('provider resolution follows the model, then server default, then first option', () => {
  assert.equal(resolveSelectedProvider('p1-model', catalog, options), 'p1');
  assert.equal(resolveSelectedProvider('unknown', catalog, options), 'p2');
  assert.equal(resolveSelectedProvider('unknown', { ...catalog, defaultProvider: '' }, options), 'p1');
  assert.equal(resolveSelectedProvider('p1-model', catalog, []), '');

  assert.equal(resolveEffectiveProvider('p1', 'p1-model', catalog, options), 'p1');
  assert.equal(resolveEffectiveProvider('p2', 'p1-model', catalog, options), 'p1');
  assert.equal(resolveEffectiveProvider('p2', 'unknown', catalog, options), 'p2');
});
