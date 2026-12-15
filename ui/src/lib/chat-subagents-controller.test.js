import assert from 'node:assert/strict';
import test from 'node:test';

import { createChatSubAgentsController } from './chat-subagents-controller.js';
import { getSessionState, removeSessionState } from './session-runs.js';

function makeController(t, overrides = {}) {
  const sessionId = 'subagents-test';
  removeSessionState(sessionId);
  t.after(() => removeSessionState(sessionId));
  const ui = {
    modalOpen: false,
    selectedAgentID: '',
    modalMessages: [],
    modalLoading: false,
    modalError: '',
    transcripts: {}
  };
  const calls = { agents: [], messages: [] };
  const deps = {
    currentSession: () => sessionId,
    tr: () => (key) => key,
    getSubAgents: () => getSessionState(sessionId).subAgents,
    getTranscripts: () => ui.transcripts,
    isModalOpen: () => ui.modalOpen,
    getSelectedAgentID: () => ui.selectedAgentID,
    setSelectedAgentID: (id) => { ui.selectedAgentID = id; },
    setModalOpen: (open) => { ui.modalOpen = open; },
    setModalMessages: (messages) => { ui.modalMessages = messages; },
    setModalLoading: (loading) => { ui.modalLoading = loading; },
    setModalError: (error) => { ui.modalError = error; },
    loadAgents: async (id) => {
      calls.agents.push(id);
      return [
        { id: 'agent-b', status: 'done', startedAt: '2026-12-15T10:00:00Z' },
        { id: 'agent-a', status: 'running', startedAt: '2026-12-15T09:00:00Z' }
      ];
    },
    loadMessages: async (id, agentID) => {
      calls.messages.push([id, agentID]);
      return [{ id: 'remote-1', seq: 1, role: 'assistant', content: 'remote' }];
    },
    ...overrides
  };
  return { controller: createChatSubAgentsController(deps), ui, calls, sessionId };
}

test('openSubAgentModal loads agents, selects the newest, and merges live transcript', async (t) => {
  const { controller, ui, calls, sessionId } = makeController(t);
  ui.transcripts['agent-a'] = [{ id: 'live-1', role: 'assistant', content: 'live' }];

  controller.openSubAgentModal();
  await new Promise((resolve) => setTimeout(resolve, 10));

  assert.deepEqual(calls.agents, [sessionId]);
  assert.equal(ui.modalOpen, true);
  assert.equal(ui.selectedAgentID, 'agent-a');
  assert.deepEqual(calls.messages, [[sessionId, 'agent-a']]);
  assert.equal(ui.modalLoading, false);
  assert.ok(ui.modalMessages.some((message) => message.content === 'remote'));
  assert.ok(ui.modalMessages.some((message) => message.content === 'live'));
  assert.equal(getSessionState(sessionId).subAgents.length, 2);
});

test('selectSubAgent switches transcript immediately and reloads its messages', async (t) => {
  const { controller, ui, calls } = makeController(t);
  ui.transcripts['agent-b'] = [{ id: 'live-b', role: 'assistant', content: 'live b' }];

  controller.selectSubAgent('agent-b');
  assert.equal(ui.selectedAgentID, 'agent-b');
  assert.deepEqual(ui.modalMessages, [{ id: 'live-b', role: 'assistant', content: 'live b' }]);
  await new Promise((resolve) => setTimeout(resolve, 10));
  assert.deepEqual(calls.messages, [['subagents-test', 'agent-b']]);
});

test('handleSubAgentEffects refreshes live messages for the selected agent only', (t) => {
  const { controller, ui } = makeController(t);
  ui.modalOpen = true;
  ui.selectedAgentID = 'agent-a';
  ui.transcripts['agent-a'] = [{ id: 'live-a', role: 'assistant', content: 'new' }];

  controller.handleSubAgentEffects({ subAgentTranscriptAgent: 'agent-a' });
  assert.deepEqual(ui.modalMessages, [{ id: 'live-a', role: 'assistant', content: 'new' }]);

  ui.modalMessages = [];
  controller.handleSubAgentEffects({ subAgentTranscriptAgent: 'agent-b' });
  assert.deepEqual(ui.modalMessages, []);
});

test('closeSubAgentModal resets the modal state and dispose cancels pending refresh', async (t) => {
  const { controller, ui } = makeController(t);
  controller.openSubAgentModal('agent-a');
  await new Promise((resolve) => setTimeout(resolve, 10));
  controller.closeSubAgentModal();
  assert.equal(ui.modalOpen, false);
  assert.equal(ui.modalError, '');

  controller.scheduleSubAgentRefresh(20);
  controller.dispose();
  const before = ui.modalMessages;
  await new Promise((resolve) => setTimeout(resolve, 30));
  assert.equal(ui.modalMessages, before);
});
