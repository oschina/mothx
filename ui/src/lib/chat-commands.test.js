import test from 'node:test';
import assert from 'node:assert/strict';
import {
  slashCommandItems,
  esmCommandItems,
  buildCommandTriggerItems
} from './chat-commands.js';

const zh = (key) => `zh:${key}`;
const en = (key) => `en:${key}`;

test('slash commands ask the supplied translator for every description', () => {
  const seen = [];
  const items = slashCommandItems((key) => {
    seen.push(key);
    return key;
  });
  assert.equal(items.length, 19);
  assert.equal(items.find(item => item.insert === '/endless').description, 'chat.command.endless');
  assert.equal(items.find(item => item.insert === '/plan ').description, 'chat.command.plan');
  assert.equal(seen.length, items.length);
  assert.equal(items[0].description, 'chat.command.clear');
});

test('esm commands keep their explicit insert text', () => {
  const items = esmCommandItems(zh);
  assert.equal(items.length, 6);
  assert.equal(items[1].value, '/esm edit <objective>');
  assert.equal(items[1].insert, '/esm edit ');
});

test('trigger items strip the leading slash and preserve command values', () => {
  const items = buildCommandTriggerItems(zh);
  assert.equal(items.length, 25);
  assert.equal(items[0].value, '/clear');
  assert.equal(items[0].label, 'clear');
  assert.equal(items[0].insert, '/clear');
  assert.equal(items[0].description, 'zh:chat.command.clear');
  assert.equal(items.at(-1).value, '/esm guide <text>');
  assert.equal(items.at(-1).label, 'esm guide <text>');
});

test('the same command list rebuilds localized descriptions for a new language', () => {
  const zhItems = buildCommandTriggerItems(zh);
  const enItems = buildCommandTriggerItems(en);
  assert.deepEqual(zhItems.map((item) => item.value), enItems.map((item) => item.value));
  assert.deepEqual(zhItems.map((item) => item.insert), enItems.map((item) => item.insert));
  assert.notDeepEqual(zhItems.map((item) => item.description), enItems.map((item) => item.description));
  assert.equal(zhItems[0].description, 'zh:chat.command.clear');
  assert.equal(enItems[0].description, 'en:chat.command.clear');
});
