export const SERVE_TOKEN_MASK_PREFIX = '***mothx:';

export function serveConfigDefaults() {
  return {
    features: {
      webUI: true,
      openaiAPI: true,
      multiAgent: false,
      webSearch: false,
      browser: false,
      artifact: false,
      a2aMaster: false,
      workflows: false
    },
    webUI: { dir: 'ui/dist' },
    api: {
      listen: '127.0.0.1:7872',
      requestTimeoutSeconds: 1800,
      maxConcurrentRequests: '',
      systemPromptMode: 'append',
      auth: { enabled: false, tokens: [] },
      sandbox: { enabled: false, level: '' },
      session: { idleTimeoutSeconds: 1800, maxSessions: '' },
      cors: { enabled: false, allowOrigins: ['*'] },
      toolVisibility: { mode: 'content', detail: 'collapsed' }
    },
    cron: { enabled: true, interval: 30 },
    memory: { enabled: true, path: '' },
    security: { smartApprovals: true },
    agent: { maxTurns: 180, budgetPressureThreshold: 0.2, contextPressureThreshold: 0.55 },
    hooks: { preToolCall: '', postToolCall: '' },
    channels: { artifact: false },
    lobsterMode: false,
    lobsterConfigured: false
  };
}

export function parseServeConfig(rawText) {
  if (typeof rawText !== 'string' || rawText.trim() === '') {
    return { ok: false, error: 'serve config is not loaded' };
  }
  try {
    const config = JSON.parse(rawText);
    if (!config || typeof config !== 'object' || Array.isArray(config)) {
      return { ok: false, error: 'serve config is not an object' };
    }
    return { ok: true, config };
  } catch (err) {
    return { ok: false, error: err instanceof Error ? err.message : String(err) };
  }
}

export function serveFormFromConfig(config = {}) {
  const base = serveConfigDefaults();
  const legacyAPI = objectValue(config.api);
  const features = objectValue(config.features);
  const webUI = objectValue(config.webUI);
  const auth = mergeObjects(config.auth, legacyAPI.auth);
  const sandbox = mergeObjects(config.sandbox, legacyAPI.sandbox);
  const session = mergeObjects(config.session, legacyAPI.session);
  const cors = mergeObjects(config.cors, legacyAPI.cors);
  const toolVisibility = mergeObjects(config.toolVisibility, legacyAPI.toolVisibility);
  const cron = objectValue(config.cron);
  const memory = objectValue(config.memory);
  const security = objectValue(config.security);
  const agent = objectValue(config.agent);
  const hooks = objectValue(config.hooks);
  const channels = objectValue(config.channels);

  return {
    features: {
      webUI: pickBool(base.features.webUI, features.webUI, webUI.enabled),
      openaiAPI: pickBool(base.features.openaiAPI, features.openAIAPI, features.openaiAPI),
      multiAgent: pickBool(base.features.multiAgent, features.multiAgent, legacyAPI.enableSubAgents),
      webSearch: pickBool(base.features.webSearch, config.webSearch, legacyAPI.enableWebSearch),
      browser: pickBool(base.features.browser, config.browser, legacyAPI.enableBrowser),
      artifact: pickBool(base.features.artifact, config.artifact, legacyAPI.enableArtifact),
      a2aMaster: pickBool(base.features.a2aMaster, config.a2aMaster, legacyAPI.enableA2AMaster),
      workflows: pickBool(base.features.workflows, config.workflows, legacyAPI.enableWorkflows)
    },
    webUI: {
      dir: pickString(base.webUI.dir, webUI.dir)
    },
    api: {
      listen: pickString(base.api.listen, config.listen, legacyAPI.listen),
      requestTimeoutSeconds: pickNumber(base.api.requestTimeoutSeconds, config.requestTimeoutSeconds, legacyAPI.requestTimeoutSeconds),
      maxConcurrentRequests: pickOptionalNumber(config.maxConcurrentRequests, legacyAPI.maxConcurrentRequests),
      systemPromptMode: pickString(base.api.systemPromptMode, config.systemPromptMode, legacyAPI.systemPromptMode),
      auth: {
        enabled: pickBool(false, auth.enabled),
        tokens: pickArray([], auth.tokens)
      },
      sandbox: {
        enabled: pickBool(false, sandbox.enabled),
        level: pickString('', sandbox.level)
      },
      session: {
        idleTimeoutSeconds: pickNumber(base.api.session.idleTimeoutSeconds, session.idleTimeoutSeconds),
        maxSessions: pickOptionalNumber(session.maxSessions)
      },
      cors: {
        enabled: pickBool(false, cors.enabled),
        allowOrigins: pickArray(['*'], cors.allowOrigins)
      },
      toolVisibility: {
        mode: pickString(base.api.toolVisibility.mode, toolVisibility.mode),
        detail: pickString(base.api.toolVisibility.detail, toolVisibility.detail)
      }
    },
    cron: {
      enabled: pickBool(base.cron.enabled, features.cron, cron.enabled),
      interval: pickNumber(base.cron.interval, cron.interval)
    },
    memory: {
      enabled: pickBool(base.memory.enabled, features.memory, memory.enabled),
      path: pickString('', memory.path)
    },
    security: {
      smartApprovals: pickBool(base.security.smartApprovals, security.smartApprovals, security.smart_approvals)
    },
    agent: {
      maxTurns: pickNumber(base.agent.maxTurns, agent.maxTurns, agent.max_turns),
      budgetPressureThreshold: pickNumber(base.agent.budgetPressureThreshold, agent.budgetPressureThreshold, agent.budget_pressure_threshold),
      contextPressureThreshold: pickNumber(base.agent.contextPressureThreshold, agent.contextPressureThreshold, agent.context_pressure_threshold)
    },
    hooks: {
      preToolCall: pickString('', hooks.preToolCall, hooks.pre_tool_call),
      postToolCall: pickString('', hooks.postToolCall, hooks.post_tool_call)
    },
    channels: {
      artifact: pickBool(false, channels.artifact)
    },
    lobsterMode: pickBool(false, config.lobsterMode),
    lobsterConfigured: config.lobsterMode === true
  };
}

export function buildServeConfigPayload(form, rawText) {
  const parsed = parseServeConfig(rawText);
  if (!parsed.ok) throw new Error(parsed.error);
  const config = parsed.config;

  migrateLegacyAPI(config);

  const features = ensureObject(config, 'features');
  features.openAIAPI = Boolean(form.features.openaiAPI);
  delete features.openaiAPI;
  features.multiAgent = Boolean(form.features.multiAgent);
  delete features.webUI;
  delete features.cron;
  delete features.memory;

  const webUI = ensureObject(config, 'webUI');
  webUI.enabled = Boolean(form.features.webUI);
  const webUIDir = String(form.webUI.dir || '').trim();
  if (webUIDir) webUI.dir = webUIDir;
  else delete webUI.dir;

  config.listen = String(form.api.listen || '').trim() || '127.0.0.1:7872';
  writeOptionalNumber(config, 'requestTimeoutSeconds', form.api.requestTimeoutSeconds);
  writeOptionalNumber(config, 'maxConcurrentRequests', form.api.maxConcurrentRequests);
  config.systemPromptMode = form.api.systemPromptMode || 'append';

  const auth = ensureObject(config, 'auth');
  auth.enabled = Boolean(form.api.auth.enabled);
  auth.tokens = cleanList(form.api.auth.tokens);

  const sandbox = ensureObject(config, 'sandbox');
  sandbox.enabled = Boolean(form.api.sandbox.enabled);
  if (form.api.sandbox.level) sandbox.level = form.api.sandbox.level;
  else delete sandbox.level;

  const session = ensureObject(config, 'session');
  writeOptionalNumber(session, 'idleTimeoutSeconds', form.api.session.idleTimeoutSeconds);
  writeOptionalNumber(session, 'maxSessions', form.api.session.maxSessions);

  const cors = ensureObject(config, 'cors');
  cors.enabled = Boolean(form.api.cors.enabled);
  cors.allowOrigins = cleanList(form.api.cors.allowOrigins);

  const toolVisibility = ensureObject(config, 'toolVisibility');
  toolVisibility.mode = form.api.toolVisibility.mode || 'content';
  toolVisibility.detail = form.api.toolVisibility.detail || 'collapsed';

  const cron = ensureObject(config, 'cron');
  cron.enabled = Boolean(form.cron.enabled);
  writeOptionalNumber(cron, 'interval', form.cron.interval);

  const memory = ensureObject(config, 'memory');
  memory.enabled = Boolean(form.memory.enabled);
  const memoryPath = String(form.memory.path || '').trim();
  if (memoryPath) memory.path = memoryPath;
  else delete memory.path;

  const security = ensureObject(config, 'security');
  security.smartApprovals = Boolean(form.security.smartApprovals);
  delete security.smart_approvals;

  const agent = ensureObject(config, 'agent');
  writeOptionalNumber(agent, 'maxTurns', form.agent.maxTurns);
  writeOptionalNumber(agent, 'budgetPressureThreshold', form.agent.budgetPressureThreshold);
  writeOptionalNumber(agent, 'contextPressureThreshold', form.agent.contextPressureThreshold);
  delete agent.max_turns;
  delete agent.budget_pressure_threshold;
  delete agent.context_pressure_threshold;

  const hooks = ensureObject(config, 'hooks');
  writeString(hooks, 'preToolCall', form.hooks.preToolCall);
  writeString(hooks, 'postToolCall', form.hooks.postToolCall);
  delete hooks.pre_tool_call;
  delete hooks.post_tool_call;

  const channels = ensureObject(config, 'channels');
  channels.artifact = Boolean(form.channels.artifact);

  config.webSearch = Boolean(form.features.webSearch);
  config.browser = Boolean(form.features.browser);
  config.artifact = Boolean(form.features.artifact);
  config.a2aMaster = Boolean(form.features.a2aMaster);
  config.workflows = Boolean(form.features.workflows);

  if (config.lobsterMode === true) config.lobsterMode = Boolean(form.lobsterMode);

  return config;
}

function migrateLegacyAPI(config) {
  const api = config.api;
  if (!api || typeof api !== 'object' || Array.isArray(api)) return;
  delete api.listen;
  delete api.requestTimeoutSeconds;
  delete api.maxConcurrentRequests;
  delete api.systemPromptMode;
  delete api.auth;
  delete api.sandbox;
  delete api.session;
  delete api.cors;
  delete api.toolVisibility;
  delete api.enableSubAgents;
  delete api.enableWebSearch;
  delete api.enableBrowser;
  delete api.enableArtifact;
  delete api.enableA2AMaster;
  delete api.enableWorkflows;
  if (Object.keys(api).length === 0) delete config.api;
}

function mergeObjects(...sources) {
  const out = {};
  for (const source of sources) {
    if (!source || typeof source !== 'object' || Array.isArray(source)) continue;
    for (const [key, value] of Object.entries(source)) {
      if (!(key in out)) out[key] = value;
    }
  }
  return out;
}

function objectValue(...values) {
  for (const value of values) {
    if (value && typeof value === 'object' && !Array.isArray(value)) return value;
  }
  return {};
}

function pickBool(fallback, ...values) {
  for (const value of values) {
    if (typeof value === 'boolean') return value;
  }
  return fallback;
}

function pickString(fallback, ...values) {
  for (const value of values) {
    if (typeof value === 'string') return value;
  }
  return fallback;
}

function pickNumber(fallback, ...values) {
  for (const value of values) {
    if (typeof value === 'number' && Number.isFinite(value)) return value;
    if (typeof value === 'string' && value.trim() !== '' && Number.isFinite(Number(value))) return Number(value);
  }
  return fallback;
}

function pickOptionalNumber(...values) {
  const n = pickNumber('', ...values);
  return n === '' ? '' : n;
}

function pickArray(fallback, ...values) {
  for (const value of values) {
    if (Array.isArray(value)) return value.map((item) => String(item ?? ''));
  }
  return [...fallback];
}

function ensureObject(parent, key) {
  if (!parent[key] || typeof parent[key] !== 'object' || Array.isArray(parent[key])) {
    parent[key] = {};
  }
  return parent[key];
}

function cleanList(values = []) {
  return values.map((item) => String(item ?? '').trim()).filter(Boolean);
}

function writeOptionalNumber(target, key, value) {
  if (value === '' || value === null || value === undefined) {
    delete target[key];
    return;
  }
  const n = Number(value);
  if (Number.isFinite(n)) target[key] = n;
  else delete target[key];
}

function writeString(target, key, value) {
  const text = String(value || '').trim();
  if (text) target[key] = text;
  else delete target[key];
}
