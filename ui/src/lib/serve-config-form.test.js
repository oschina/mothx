import assert from 'node:assert/strict';
import test from 'node:test';
import {
  SERVE_TOKEN_MASK_PREFIX,
  buildServeConfigPayload,
  parseServeConfig,
  serveConfigDefaults,
  serveFormFromConfig
} from './serve-config-form.js';

const maskedToken = `${SERVE_TOKEN_MASK_PREFIX}abc`;

function clone(value) {
  return JSON.parse(JSON.stringify(value));
}

test('reads explicit flat values, zeros, false flags, empty arrays, and masks', () => {
  const config = {
    listen: '0.0.0.0:9000',
    requestTimeoutSeconds: 300,
    maxConcurrentRequests: 0,
    systemPromptMode: 'ignore',
    workflows: false,
    webSearch: true,
    browser: false,
    artifact: true,
    a2aMaster: false,
    auth: { enabled: true, tokens: [maskedToken] },
    sandbox: { enabled: true, level: 'standard' },
    session: { idleTimeoutSeconds: 60, maxSessions: 0 },
    cors: { enabled: true, allowOrigins: [] },
    toolVisibility: { mode: 'sse_event', detail: 'expanded' },
    features: { openaiAPI: false, multiAgent: true },
    webUI: { enabled: false, dir: 'custom-ui' },
    cron: { enabled: false, interval: 5 },
    memory: { enabled: false, path: '' },
    security: { smartApprovals: false },
    agent: { maxTurns: 7, budgetPressure: false, contextPressure: false, budgetPressureThreshold: 0, contextPressureThreshold: 0.9 },
    hooks: { preToolCall: 'before.sh', postToolCall: 'after.sh' },
    channels: { artifact: true },
    lobsterMode: true
  };
  const form = serveFormFromConfig(config);

  assert.equal(form.features.webUI, false);
  assert.equal(form.features.openaiAPI, false);
  assert.equal(form.features.multiAgent, true);
  assert.equal(form.features.workflows, false);
  assert.equal(form.features.webSearch, true);
  assert.equal(form.api.listen, '0.0.0.0:9000');
  assert.equal(form.api.requestTimeoutSeconds, 300);
  assert.equal(form.api.maxConcurrentRequests, 0);
  assert.equal(form.api.session.maxSessions, 0);
  assert.equal(form.api.cors.enabled, true);
  assert.deepEqual(form.api.cors.allowOrigins, []);
  assert.equal(form.api.toolVisibility.mode, 'sse_event');
  assert.equal(form.api.toolVisibility.detail, 'expanded');
  assert.equal(form.cron.enabled, false);
  assert.equal(form.memory.enabled, false);
  assert.equal(form.security.smartApprovals, false);
  assert.equal(form.agent.maxTurns, 7);
  assert.equal(form.agent.budgetPressureThreshold, 0);
  assert.equal(form.agent.contextPressureThreshold, 0.9);
  assert.equal(form.lobsterMode, true);
});

test('prefers flat camelCase values over legacy aliases, including false', () => {
  const config = {
    webSearch: false,
    workflows: false,
    browser: false,
    artifact: false,
    a2aMaster: false,
    webUI: { enabled: false, dir: 'flat-ui' },
    features: {
      webUI: true,
      openaiAPI: false,
      multiAgent: false,
      cron: true,
      memory: true
    },
    api: {
      listen: 'legacy:1',
      enableWebSearch: true,
      enableBrowser: true,
      enableArtifact: true,
      enableA2AMaster: true,
      enableWorkflows: true,
      enableSubAgents: true,
      requestTimeoutSeconds: 1,
      auth: { enabled: true, tokens: ['legacy-token'] },
      sandbox: { enabled: true, level: 'strict' },
      cors: { enabled: true, allowOrigins: ['legacy'] }
    },
    cors: { enabled: false, allowOrigins: [] },
    agent: { maxTurns: 0, max_turns: 99, budgetPressureThreshold: 0, budget_pressure_threshold: 0.3 },
    hooks: { preToolCall: '', pre_tool_call: 'legacy-hook' },
    security: { smartApprovals: false, smart_approvals: true },
    cron: { enabled: false, interval: 0 },
    memory: { enabled: false, path: '' }
  };
  const form = serveFormFromConfig(config);

  assert.equal(form.features.webSearch, false);
  assert.equal(form.features.workflows, false);
  assert.equal(form.features.multiAgent, false);
  assert.equal(form.features.webUI, true, 'features.webUI matches backend precedence');
  assert.equal(form.api.listen, 'legacy:1');
  assert.equal(form.api.requestTimeoutSeconds, 1);
  assert.equal(form.api.auth.enabled, true);
  assert.deepEqual(form.api.auth.tokens, ['legacy-token']);
  assert.equal(form.api.sandbox.enabled, true);
  assert.equal(form.api.cors.enabled, false);
  assert.deepEqual(form.api.cors.allowOrigins, []);
  assert.equal(form.agent.maxTurns, 0);
  assert.equal(form.agent.budgetPressureThreshold, 0);
  assert.equal(form.hooks.preToolCall, '');
  assert.equal(form.security.smartApprovals, false);
  assert.equal(form.cron.enabled, true, 'features.cron matches backend precedence');
  assert.equal(form.memory.enabled, true, 'features.memory matches backend precedence');
});

test('writes one flat schema and drops legacy aliases without touching unrelated fields', () => {
  const config = {
    listen: '127.0.0.1:8100',
    requestTimeoutSeconds: 1800,
    maxConcurrentRequests: 4,
    systemPromptMode: 'append',
    webSearch: true,
    browser: true,
    artifact: true,
    a2aMaster: false,
    workflows: true,
    auth: { enabled: true, tokens: [maskedToken] },
    sandbox: { enabled: true, level: 'standard', bwrapPath: 'legacy-bwrap' },
    session: { idleTimeoutSeconds: 1200, maxSessions: 0 },
    cors: { enabled: true, allowOrigins: [] },
    toolVisibility: { mode: 'content', detail: 'expanded' },
    features: {
      webUI: true,
      openaiAPI: true,
      multiAgent: true,
      wechat: true,
      feishu: false,
      cron: true,
      memory: true
    },
    webUI: { enabled: true, dir: 'dist' },
    cron: { enabled: true, interval: 15 },
    memory: { enabled: true, path: '.mothx/memory.md' },
    security: { smartApprovals: false, smart_approvals: true },
    agent: {
      maxTurns: 42,
      budgetPressure: false,
      contextPressure: false,
      budgetPressureThreshold: 0.1,
      contextPressureThreshold: 0.4,
      max_turns: 99,
      budget_pressure_threshold: 0.9,
      context_pressure_threshold: 0.8
    },
    hooks: { preToolCall: 'pre.sh', postToolCall: 'post.sh', pre_tool_call: 'old-pre' },
    channels: {
      artifact: true,
      wechat: { enabled: true, credPath: 'wechat-cred.json', workDir: '/work', autoTyping: false },
      feishu: { enabled: false, appId: 'app', appSecret: '***masked', workDir: '/feishu' }
    },
    defaultWorkDir: '/home/user/projects',
    allowedWorkDirs: [],
    terminal: { enabled: false, shell: '/bin/zsh', scrollbackBytes: 1234 },
    thinking: 'high',
    provider: 'openai',
    lobsterMode: false,
    extra: { keep: true }
  };
  const form = serveFormFromConfig(config);
  form.api.maxConcurrentRequests = 0;
  form.api.session.maxSessions = 0;
  const payload = buildServeConfigPayload(form, JSON.stringify(config));

  assert.equal(payload.api, undefined);
  assert.equal(payload.listen, '127.0.0.1:8100');
  assert.equal(payload.maxConcurrentRequests, 0);
  assert.equal(payload.session.maxSessions, 0);
  assert.equal(payload.session.idleTimeoutSeconds, 1200);
  assert.deepEqual(payload.cors.allowOrigins, []);
  assert.equal(payload.features.webUI, undefined);
  assert.equal(payload.features.cron, undefined);
  assert.equal(payload.features.memory, undefined);
  assert.equal(payload.features.openAIAPI, true);
  assert.equal(payload.features.openaiAPI, undefined);
  assert.equal(payload.features.multiAgent, true);
  assert.equal(payload.features.wechat, true);
  assert.equal(payload.features.feishu, false);
  assert.deepEqual(payload.auth.tokens, [maskedToken]);
  assert.equal(payload.security.smartApprovals, false);
  assert.equal(payload.security.smart_approvals, undefined);
  assert.equal(payload.agent.maxTurns, 42);
  assert.equal(payload.agent.max_turns, undefined);
  assert.equal(payload.agent.budgetPressureThreshold, 0.1);
  assert.equal(payload.agent.contextPressureThreshold, 0.4);
  assert.equal(payload.agent.budget_pressure_threshold, undefined);
  assert.equal(payload.agent.context_pressure_threshold, undefined);
  assert.equal(payload.agent.budgetPressure, false);
  assert.equal(payload.agent.contextPressure, false);
  assert.equal(payload.hooks.preToolCall, 'pre.sh');
  assert.equal(payload.hooks.pre_tool_call, undefined);
  assert.deepEqual(payload.terminal, config.terminal);
  assert.deepEqual(payload.allowedWorkDirs, []);
  assert.equal(payload.defaultWorkDir, '/home/user/projects');
  assert.equal(payload.thinking, 'high');
  assert.equal(payload.provider, 'openai');
  assert.deepEqual(payload.extra, { keep: true });
  assert.deepEqual(payload.channels.wechat, config.channels.wechat);
  assert.deepEqual(payload.channels.feishu, config.channels.feishu);
  assert.equal(payload.channels.artifact, true);
});

test('turns off an already enabled lobster mode but leaves a disabled one alone', () => {
  const active = JSON.parse(JSON.stringify({ lobsterMode: true, listen: '127.0.0.1:7872' }));
  const form = serveFormFromConfig(active);
  form.lobsterMode = false;
  const payload = buildServeConfigPayload(form, JSON.stringify(active));
  assert.equal(payload.lobsterMode, false);

  const inactive = JSON.stringify({ lobsterMode: false, listen: '127.0.0.1:7872' });
  const inactiveForm = serveFormFromConfig(JSON.parse(inactive));
  assert.equal(inactiveForm.lobsterMode, false);
  assert.equal(buildServeConfigPayload(inactiveForm, inactive).lobsterMode, false);
});

test('merges legacy api sections field by field and keeps unrelated api fields', () => {
  const config = {
    auth: { enabled: true },
    cors: { enabled: true },
    api: {
      allowedWorkDirs: [],
      auth: { tokens: ['legacy-token'] },
      cors: { allowOrigins: ['https://legacy.example'] },
      customFlag: 'keep'
    },
    session: { idleTimeoutSeconds: 0, maxSessions: 0 }
  };
  const form = serveFormFromConfig(config);
  assert.equal(form.api.auth.enabled, true);
  assert.deepEqual(form.api.auth.tokens, ['legacy-token']);
  assert.equal(form.api.cors.enabled, true);
  assert.deepEqual(form.api.cors.allowOrigins, ['https://legacy.example']);
  assert.equal(form.api.session.idleTimeoutSeconds, 0);
  assert.equal(form.api.session.maxSessions, 0);

  const payload = buildServeConfigPayload(form, JSON.stringify(config));
  assert.deepEqual(payload.api.allowedWorkDirs, []);
  assert.equal(payload.api.customFlag, 'keep');
  assert.equal(payload.api.auth, undefined);
  assert.equal(payload.api.cors, undefined);
  assert.deepEqual(payload.auth.tokens, ['legacy-token']);
  assert.equal(payload.auth.enabled, true);
  assert.deepEqual(payload.cors.allowOrigins, ['https://legacy.example']);
  assert.equal(payload.cors.enabled, true);
  assert.equal(payload.session.idleTimeoutSeconds, 0);
  assert.equal(payload.session.maxSessions, 0);
});

test('saves modified non-default fields without replacing untouched values', () => {
  const config = {
    api: { allowedWorkDirs: [], customFlag: 1 },
    listen: '127.0.0.1:7872',
    requestTimeoutSeconds: 300,
    session: { idleTimeoutSeconds: 0 },
    features: { openAIAPI: true },
    agent: { budgetPressureThreshold: 0.3 }
  };
  const form = serveFormFromConfig(config);
  form.api.listen = '0.0.0.0:9999';
  form.api.requestTimeoutSeconds = 45;
  form.features.multiAgent = true;
  form.api.toolVisibility.mode = 'none';

  const payload = buildServeConfigPayload(form, JSON.stringify(config));
  assert.equal(payload.listen, '0.0.0.0:9999');
  assert.equal(payload.requestTimeoutSeconds, 45);
  assert.equal(payload.session.idleTimeoutSeconds, 0);
  assert.equal(payload.features.multiAgent, true);
  assert.equal(payload.features.openAIAPI, true);
  assert.equal(payload.api.customFlag, 1);
  assert.deepEqual(payload.api.allowedWorkDirs, []);
  assert.equal(payload.agent.budgetPressureThreshold, 0.3);
});

test('refuses to build from an unloaded or invalid config', () => {
  const defaults = serveConfigDefaults();
  assert.throws(() => buildServeConfigPayload(defaults, ''), /not loaded/);
  assert.throws(() => buildServeConfigPayload(defaults, '{'), /JSON/i);
  assert.equal(parseServeConfig('[]').ok, false);
  assert.equal(parseServeConfig('{}').ok, true);
});
