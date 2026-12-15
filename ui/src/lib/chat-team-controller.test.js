import assert from 'node:assert/strict';
import test from 'node:test';

import { createChatTeamController } from './chat-team-controller.js';

function makeController(overrides = {}) {
  const state = {
    availableSkills: [],
    activeSkills: [],
    teamExperts: [],
    selectedTeamID: '',
    boundExpertID: '',
    boundExpertType: '',
    teamLoading: false,
    teamApplying: false,
    teamCatalogKey: 'key-1',
    newSession: false,
    busy: false,
    apiEnabled: true,
    sessionID: 's1',
    workDir: '/repo'
  };
  const calls = {
    errors: [],
    notices: [],
    navigated: [],
    patched: [],
    posted: [],
    refreshed: 0,
    cleared: 0
  };
  const deps = {
    tr: () => (key, params = {}) => `${key}${params.id ? `:${params.id}` : ''}`,
    currentSession: () => state.sessionID,
    currentWorkDir: () => state.workDir,
    isNewSession: () => state.newSession,
    isBusy: () => state.busy,
    apiEnabled: () => state.apiEnabled,
    getAvailableSkills: () => state.availableSkills,
    setAvailableSkills: (skills) => { state.availableSkills = skills; },
    getActiveSkills: () => state.activeSkills,
    setActiveSkills: (skills) => { state.activeSkills = skills; },
    getTeamExperts: () => state.teamExperts,
    setTeamExperts: (experts) => { state.teamExperts = experts; },
    getSelectedTeamID: () => state.selectedTeamID,
    setSelectedTeamID: (id) => { state.selectedTeamID = id; },
    getBoundExpertID: () => state.boundExpertID,
    setBoundExpertID: (id) => { state.boundExpertID = id; },
    setBoundExpertType: (type) => { state.boundExpertType = type; },
    setTeamLoading: (loading) => { state.teamLoading = loading; },
    getTeamApplying: () => state.teamApplying,
    setTeamApplying: (applying) => { state.teamApplying = applying; },
    getTeamCatalogKey: () => state.teamCatalogKey,
    setError: (err) => { calls.errors.push(err); },
    setNotice: (notice) => { calls.notices.push(notice); },
    clearBanners: () => { calls.cleared += 1; },
    refreshSessions: async () => { calls.refreshed += 1; },
    navigate: (path) => { calls.navigated.push(path); },
    request: async () => ({}),
    postJSON: async (path, body) => { calls.posted.push([path, body]); return {}; },
    patchJSON: async (path, body) => { calls.patched.push([path, body]); return { expert: { id: body.expertId, expertType: 'team' } }; },
    ...overrides
  };
  return { controller: createChatTeamController(deps), state, calls };
}

test('loadSkills requests installed skills for the session workDir', async () => {
  const requests = [];
  const { controller, state } = makeController({
    request: async (path) => {
      requests.push(path);
      return {
        installed: [
          { name: 'alpha', active: true },
          { name: 'beta', active: false }
        ],
        session: { activeSkills: ['beta'] }
      };
    }
  });

  await controller.loadSkills();

  assert.match(requests[0], /\/api\/skillhub\/installed\?sessionId=s1&workDir=%2Frepo/);
  assert.deepEqual(state.availableSkills, [
    { name: 'alpha', description: 'alpha', active: true },
    { name: 'beta', description: 'beta', active: false }
  ]);
  assert.deepEqual(state.activeSkills, ['beta']);
});

test('loadTeamExperts ignores stale responses and applies the bound expert', async () => {
  let resolveRequest;
  const { controller, state } = makeController({
    request: (path) => {
      if (path.startsWith('/api/experts')) {
        return new Promise((resolve) => { resolveRequest = resolve; });
      }
      return Promise.resolve({ expert: { id: 'team-1', expertType: 'team' } });
    }
  });

  const pending = controller.loadTeamExperts('key-1', 's1');
  state.teamCatalogKey = 'key-2';
  resolveRequest({ experts: [{ id: 'team-1', expertType: 'team' }] });
  await pending;

  // The newer key owns the loading flag; the stale response must not clear it.
  assert.equal(state.teamLoading, true);
  assert.deepEqual(state.teamExperts, []);
  assert.equal(state.boundExpertID, '');
  assert.equal(state.selectedTeamID, '');
});

test('applyTeamSelection patches the binding and updates notices', async () => {
  const { controller, state, calls } = makeController();
  state.teamExperts = [{ id: 'team-1', expertType: 'team' }];
  state.selectedTeamID = 'team-1';
  state.boundExpertID = '';

  await controller.applyTeamSelection();

  assert.deepEqual(calls.patched, [['/api/sessions/s1/expert', { expertId: 'team-1' }]]);
  assert.equal(state.boundExpertID, 'team-1');
  assert.equal(state.boundExpertType, 'team');
  assert.equal(state.selectedTeamID, 'team-1');
  assert.equal(state.teamApplying, false);
  assert.deepEqual(calls.notices, ['chat.expertTeam.bound:team-1']);
  assert.equal(calls.refreshed, 1);
});

test('changing a bound expert navigates to Experts instead of patching', async () => {
  const { controller, state, calls } = makeController();
  state.teamExperts = [{ id: 'team-2', expertType: 'team' }];
  state.selectedTeamID = 'team-2';
  state.boundExpertID = 'team-1';

  await controller.applyTeamSelection();

  assert.deepEqual(calls.patched, []);
  assert.deepEqual(calls.navigated, ['/experts']);
  assert.deepEqual(calls.notices, ['chat.expertTeam.switchInExperts']);
});

test('toggleSkill persists the new set and reloads on failure', async () => {
  let fail = false;
  let reloadRequests = 0;
  const { controller, state, calls } = makeController({
    request: async () => {
      reloadRequests += 1;
      return { installed: [{ name: 'alpha', active: true }] };
    },
    postJSON: async (path, body) => {
      calls.posted.push([path, body]);
      if (fail) throw new Error('offline');
      return {};
    }
  });
  state.activeSkills = ['alpha'];
  await controller.toggleSkill('beta', { currentTarget: { checked: true } });
  assert.deepEqual(state.activeSkills, ['alpha', 'beta']);
  assert.deepEqual(calls.posted[0], ['/api/skillhub/set-active', { sessionId: 's1', names: ['alpha', 'beta'] }]);
  assert.equal(reloadRequests, 0);

  fail = true;
  await controller.toggleSkill('alpha', { currentTarget: { checked: false } });
  assert.equal(calls.errors.length, 1);
  assert.equal(reloadRequests, 1);
});
