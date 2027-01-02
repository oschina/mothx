import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { createServer as createNetServer } from 'node:net';
import { existsSync, mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { extname, join } from 'node:path';
import { spawn } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('..', import.meta.url));
const dist = join(root, 'dist');
const chromium = process.env.CHROMIUM || '/usr/bin/chromium';
assert.ok(existsSync(join(dist, 'index.html')), 'build ui before running the browser smoke test');

const state = {
  patchCount: 0,
  toolPutCount: 0,
  lastToolBody: null,
  serveConfigPutCount: 0,
  lastServeConfigBody: null,
  settingsPutCount: 0,
  lastSettingsBody: null,
  settings: {
    defaultMode: 'agent',
    sandbox: { enabled: false, level: 'strict', allowNetwork: true },
    approval: { aiAutoReview: true, bashWhitelist: ['go '], bashBlacklist: ['rm '] },
  },
  loginCount: 0,
  unbindCount: 0,
  deleteCount: 0,
  sessionExists: true,
  deleteFailure: false,
};
const config = {
  listen: '127.0.0.1:7872',
  mode: 'agent',
  sandbox: { enabled: true, level: 'strict' },
  security: { smartApprovals: false },
  auth: { enabled: false, tokens: [] },
  features: { webUI: true, openaiAPI: true, wechat: false, feishu: false, cron: false, memory: false },
  channels: {
    wechat: { enabled: false, credPath: 'old.json', autoTyping: true, allowedUsers: [] },
    feishu: { enabled: false, appId: '', appSecret: '', allowedUsers: [] },
  },
  webUI: { enabled: true, dir: 'dist' },
};
const toolCatalog = [
  { name: 'read', available: true, default: true },
  { name: 'browser', available: false, default: false, unavailableReason: 'browser runtime is disabled' },
];
const toolState = toolCatalog.map((tool) => ({
  name: tool.name,
  requestedEnabled: tool.default,
  available: tool.available,
  effectiveEnabled: tool.available && tool.default,
  registered: false,
  willRegister: tool.available && tool.default,
}));

function json(res, status, value) {
  const body = JSON.stringify(value);
  res.writeHead(status, { 'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(body) });
  res.end(body);
}

function body(req) {
  return new Promise((resolve) => {
    const chunks = [];
    req.on('data', (chunk) => chunks.push(chunk));
    req.on('end', () => resolve(Buffer.concat(chunks).toString('utf8')));
  });
}

const server = createServer(async (req, res) => {
  const url = new URL(req.url, 'http://127.0.0.1');
  if (url.pathname === '/__e2e/reset-delete-failure') {
    state.sessionExists = true;
    state.deleteFailure = true;
    return json(res, 200, { ok: true });
  }
  if (url.pathname === '/health') return json(res, 200, { status: 'ok' });
  if (url.pathname === '/api/auth/status') return json(res, 200, { authenticated: true, authEnabled: config.auth.enabled });
  if (url.pathname === '/api/auth/login' && req.method === 'POST') {
    state.loginCount += 1;
    return json(res, 200, { authenticated: true, authEnabled: config.auth.enabled });
  }
  if (url.pathname === '/api/status') return json(res, 200, {
    status: 'ok', features: { webUI: true, openaiAPI: true, cron: false, memory: false, multiAgent: false, browser: false, a2aMaster: false },
    channels: [{ name: 'wechat', enabled: false, connected: false }, { name: 'feishu', enabled: false, connected: false }],
  });
  if (url.pathname === '/api/channels') return json(res, 200, [{ name: 'wechat', enabled: false, connected: false }, { name: 'feishu', enabled: false, connected: false }]);
  if (url.pathname === '/api/sessions') {
    const sessions = state.sessionExists
      ? [{ id: 'session-e2e', title: 'E2E Session', channelType: 'wechat', channelId: 'user-e2e', bound: true, running: false }]
      : [];
    return json(res, 200, { sessions, total: sessions.length });
  }
  if (url.pathname === '/api/session-bindings') {
    return json(res, 200, state.sessionExists ? [{ sessionId: 'session-e2e', channelType: 'wechat', channelId: 'user-e2e' }] : []);
  }
  if (url.pathname === '/api/cron') return json(res, 200, { enabled: false, running: false, jobs: [] });
  if (url.pathname === '/api/serve/config') {
    if (req.method === 'PUT') {
      state.serveConfigPutCount += 1;
      state.lastServeConfigBody = JSON.parse(await body(req));
      Object.assign(config, state.lastServeConfigBody);
      if (config.auth.enabled) config.auth = { ...config.auth, tokens: ['***mothx:masked'] };
    }
    return json(res, 200, config);
  }
  if (url.pathname === '/api/provider/oauth') {
    const { action, choice } = JSON.parse(await body(req));
    const send = (stage, extra = {}) => json(res, 200, { stage, attempt: 'test', ...extra });
    if (action === 'status') return send(state.linked ? 'linked' : 'idle', { account: 'tester', space: 'team' });
    if (action === 'begin') return send('browser', { url: 'about:blank' });
    if (action === 'poll') return send('spaces', { choices: [{ id: 'p', label: 'tester' }, { id: 'o', label: 'team' }] });
    if (action === 'space' && choice === 'o') return send('keys', { space: 'team', newKey: 'MothX-demo', choices: [{ id: 'k', label: 'existing' }] });
    if (action === 'select' && choice === 'k') return send('ready');
    if (action === 'finish' || action === 'disconnect') {
      state.linked = action === 'finish';
      return send('done');
    }
    if (action === 'cancel') return send('idle');
    return json(res, 400, { error: 'unexpected OAuth action' });
  }
  if (url.pathname === '/api/settings') {
    if (req.method === 'PUT') {
      state.settingsPutCount += 1;
      state.lastSettingsBody = JSON.parse(await body(req));
      for (const [key, value] of Object.entries(state.lastSettingsBody)) {
        if (key === 'approval') state.settings.approval = { ...state.settings.approval, ...(value || {}) };
        else state.settings[key] = value;
      }
    }
    return json(res, 200, state.settings);
  }
  if (url.pathname === '/api/memory') return json(res, 200, { enabled: false, content: '' });
  if (url.pathname === '/api/stats/summary') return json(res, 200, {});
  if (url.pathname === '/v1/models') return json(res, 200, { data: [{ id: 'e2e-model', owned_by: 'test' }] });
  if (url.pathname === '/api/models/catalog') return json(res, 200, {
    object: 'list', providers: ['e2e'], defaultProvider: 'e2e', defaultModel: 'e2e-model',
    data: [{ id: 'e2e-model', name: 'E2E Model', object: 'model', owned_by: 'test', provider: 'e2e', input: ['text'] }],
  });
  if (url.pathname === '/api/session-tools/catalog') return json(res, 200, { platform: url.searchParams.get('platform'), tools: toolCatalog });
  if (url.pathname === '/api/sessions/session-e2e/channel-tools') {
    if (req.method === 'PUT') {
      state.toolPutCount += 1;
      state.lastToolBody = JSON.parse(await body(req));
      return json(res, 200, { sessionId: 'session-e2e', platform: 'wechat', generation: state.toolPutCount, appliesTo: 'next_run', tools: toolState });
    }
    return json(res, 200, { sessionId: 'session-e2e', platform: 'wechat', generation: 0, appliesTo: 'next_run', tools: toolState });
  }
  if (url.pathname === '/api/sessions/session-e2e/bindings' && req.method === 'DELETE') {
    state.unbindCount += 1;
    return json(res, 200, { sessionId: 'session-e2e', channelType: 'wechat', channelId: 'user-e2e' });
  }
  if (url.pathname === '/api/sessions/session-e2e' && req.method === 'DELETE') {
    state.deleteCount += 1;
    if (state.deleteFailure) return json(res, 500, { error: 'injected delete failure' });
    state.sessionExists = false;
    return json(res, 200, { deleted: true, sessionId: 'session-e2e' });
  }
  if (url.pathname === '/api/serve/config/channels/wechat' && req.method === 'PATCH') {
    state.patchCount += 1;
    const patch = JSON.parse(await body(req));
    Object.assign(config.channels.wechat, patch);
    return json(res, 200, { platform: 'wechat', configured: config.channels.wechat, effective: config.channels.wechat, restart: { platform: 'wechat', required: false } });
  }
  if (url.pathname.startsWith('/api/')) return json(res, 200, {});
  if (url.pathname === '/' || !extname(url.pathname)) {
    res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
    return res.end(readFileSync(join(dist, 'index.html')));
  }
  try {
    const file = join(dist, url.pathname);
    const contentTypes = {
      '.css': 'text/css; charset=utf-8',
      '.ico': 'image/x-icon',
      '.js': 'text/javascript; charset=utf-8',
      '.json': 'application/json; charset=utf-8',
    };
    res.writeHead(200, { 'Content-Type': contentTypes[extname(file)] || 'application/octet-stream' });
    return res.end(readFileSync(file));
  } catch {
    res.writeHead(404);
    return res.end();
  }
});

server.on('upgrade', (_req, socket) => socket.destroy());

function listen(server) {
  return new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
}

async function freePort() {
  const probe = createNetServer();
  await new Promise((resolve) => probe.listen(0, '127.0.0.1', resolve));
  const port = probe.address().port;
  await new Promise((resolve) => probe.close(resolve));
  return port;
}

async function cdpSession(url) {
  const debugPort = await freePort();
  const browser = spawn(chromium, [
    '--headless=new', '--no-sandbox', '--disable-gpu', '--disable-dev-shm-usage',
    `--remote-debugging-port=${debugPort}`, `--user-data-dir=${profile}`, url,
  ], { stdio: 'ignore' });
  let target;
  for (let i = 0; i < 100; i += 1) {
    try {
      const response = await fetch(`http://127.0.0.1:${debugPort}/json/list`);
      const targets = await response.json();
      target = targets.find((entry) => entry.type === 'page' && entry.webSocketDebuggerUrl);
      if (target) break;
    } catch {
      await new Promise((resolve) => setTimeout(resolve, 50));
    }
  }
  if (!target) {
    browser.kill('SIGTERM');
    throw new Error('Chromium page DevTools endpoint did not become ready');
  }
  const socket = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => { socket.onopen = resolve; socket.onerror = reject; });
  let id = 0;
  const pending = new Map();
  const events = [];
  socket.onmessage = (event) => {
    const message = JSON.parse(event.data);
    const waiter = pending.get(message.id);
    if (!waiter) {
      events.push(message);
      return;
    }
    pending.delete(message.id);
    if (message.error) waiter.reject(new Error(message.error.message));
    else waiter.resolve(message.result);
  };
  const call = (method, params = {}) => new Promise((resolve, reject) => {
    const requestID = ++id;
    pending.set(requestID, { resolve, reject });
    socket.send(JSON.stringify({ id: requestID, method, params }));
  });
  return { browser, socket, call, events };
}

async function evaluate(cdp, expression) {
  const result = await cdp.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
  if (result.exceptionDetails) throw new Error(result.exceptionDetails.text || 'browser evaluation failed');
  return result.result?.value;
}

async function waitFor(cdp, expression) {
  for (let i = 0; i < 100; i += 1) {
    if (await evaluate(cdp, expression)) return;
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
  const diagnostic = await evaluate(cdp, '({ href: location.href, title: document.title, text: document.body.innerText.slice(0, 1000) })');
  const errors = cdp.events.filter((event) => event.method === 'Runtime.exceptionThrown' || event.method === 'Log.entryAdded');
  throw new Error(`timed out waiting for ${expression}: ${JSON.stringify({ diagnostic, errors })}`);
}

await listen(server);
const address = server.address();
const profile = mkdtempSync(join(tmpdir(), 'mothx-ui-e2e-'));
let cdp;
try {
  cdp = await cdpSession(`http://127.0.0.1:${address.port}/#/settings/channels`);
  await cdp.call('Page.enable');
  await cdp.call('Runtime.enable');
  await cdp.call('Log.enable');
  await cdp.call('Emulation.setDeviceMetricsOverride', { width: 1310, height: 900, deviceScaleFactor: 1, mobile: false });
  await waitFor(cdp, `document.querySelector('.channel-settings-grid') !== null`);

  await evaluate(cdp, `window.location.hash = '#/chat'`);
  await waitFor(cdp, `document.querySelector('.wb-empty-cta') !== null`);
  assert.equal(await evaluate(cdp, `document.querySelector('.wb-empty')?.textContent.includes('开始一项新任务')`), true, 'empty workbench should show the start page');
  await evaluate(cdp, `document.querySelector('.wb-empty-history').click()`);
  await waitFor(cdp, `document.querySelector('.sessions-page') !== null`);
  assert.equal(await evaluate(cdp, `location.hash.startsWith('#/sessions')`), true, 'history shortcut should open the sessions view');

  await evaluate(cdp, `window.location.hash = '#/chat'`);
  await waitFor(cdp, `document.querySelector('.wb-empty-cta') !== null`);
  await evaluate(cdp, `document.querySelector('.wb-empty-cta').click()`);
  await waitFor(cdp, `document.querySelector('.welcome-workdir-hint') !== null`);
  assert.equal(await evaluate(cdp, `document.querySelector('.suggestions-primary')`), null, 'suggestions must stay hidden until a workdir is selected');
  assert.equal(await evaluate(cdp, `document.querySelector('.workdir-pill.primary')?.textContent.includes('选择工作目录')`), true, 'the existing workdir action should be the highlighted entry');
  assert.equal(await evaluate(cdp, `document.querySelector('.wb-empty')`), null, 'new task should leave the empty workbench');

  await evaluate(cdp, `window.location.hash = '#/settings/channels'`);
  await waitFor(cdp, `document.body.innerText.includes('下一次运行生效')`);
  await waitFor(cdp, `[...document.querySelectorAll('button')].some((button) => button.textContent.includes('保存工具') && !button.disabled)`);
  await evaluate(cdp, `(() => [...document.querySelectorAll('button')].find((button) => button.textContent.includes('保存工具') && !button.disabled).click())()`);
  for (let i = 0; i < 100 && state.toolPutCount === 0; i += 1) await new Promise((resolve) => setTimeout(resolve, 20));
  assert.equal(state.toolPutCount, 1, 'tool save did not reach the API');
  await evaluate(cdp, `(() => [...document.querySelectorAll('.channel-card-actions button')].find((button) => button.textContent.trim() === '保存').click())()`);
  for (let i = 0; i < 100 && state.patchCount === 0; i += 1) await new Promise((resolve) => setTimeout(resolve, 20));
  assert.equal(state.patchCount, 1, 'channel patch did not reach the API');

  await evaluate(cdp, `window.location.hash = '#/settings/serve'`);
  await waitFor(cdp, `document.querySelector('.settings-save-card button') !== null`);
  // Wait for the fetched serve config to be applied to the form. Clicking the
  // switch before that resolves can be overwritten by the late syncFromStore.
  await waitFor(cdp, `[...document.querySelectorAll('.settings-field')].find((field) => field.textContent.includes('Web UI 目录'))?.querySelector('input')?.value === 'dist'`);
  await new Promise((resolve) => setTimeout(resolve, 100));
  await waitFor(cdp, `[...document.querySelectorAll('.settings-switch-row')].some((row) => row.textContent.includes('Bearer Token'))`);
  await evaluate(cdp, `(() => [...document.querySelectorAll('.settings-switch-row')]
    .find((row) => row.textContent.includes('Bearer Token')).querySelector('[role="switch"]').click())()`);
  await waitFor(cdp, `[...document.querySelectorAll('.settings-switch-row')]
    .find((row) => row.textContent.includes('Bearer Token')).querySelector('[role="switch"]').getAttribute('aria-checked') === 'true'`);
  await evaluate(cdp, `document.querySelector('.list-editor button').click()`);
  await waitFor(cdp, `document.querySelector('.list-editor input[type="password"]') !== null`);
  await evaluate(cdp, `(() => {
    const token = document.querySelector('.list-editor input[type="password"]');
    token.value = 'e2e-auth-token';
    token.dispatchEvent(new Event('input', { bubbles: true }));
  })()`);
  await evaluate(cdp, `document.querySelector('.settings-save-card button').click()`);
  for (let i = 0; i < 100 && (state.serveConfigPutCount === 0 || state.lastServeConfigBody === null); i += 1) await new Promise((resolve) => setTimeout(resolve, 20));
  assert.equal(state.serveConfigPutCount, 1, 'serve auth save did not reach the API');
  assert.deepEqual(state.lastServeConfigBody.auth, { enabled: true, tokens: ['e2e-auth-token'] }, 'auth was not written using the serve config schema');
  assert.equal(state.lastServeConfigBody.api?.auth, undefined, 'legacy nested auth should not be saved');
  for (let i = 0; i < 100 && state.loginCount === 0; i += 1) await new Promise((resolve) => setTimeout(resolve, 20));
  assert.equal(state.loginCount, 1, 'saving enabled auth did not log the browser in');
  await waitFor(cdp, `Array.from(document.querySelectorAll('input')).some(input => input.value === '***mothx:masked')`);
  await waitFor(cdp, `document.body.innerText.includes('Serve 配置已保存')`);
  await evaluate(cdp, `document.querySelector('.settings-save-card button').click()`);
  for (let attempt = 0; attempt < 100 && state.serveConfigPutCount < 2; attempt += 1) await new Promise(resolve => setTimeout(resolve, 20));
  await waitFor(cdp, `document.body.innerText.includes('Serve 配置已保存')`);
  assert.equal(state.serveConfigPutCount, 2);
  assert.deepEqual(state.lastServeConfigBody.sandbox, { enabled: true, level: 'strict' });
  assert.equal(state.lastServeConfigBody.api?.sandbox, undefined);
  assert.equal(state.lastServeConfigBody.security.smartApprovals, false);

  await evaluate(cdp, `window.location.hash = '#/settings'`);
  await waitFor(cdp, `document.querySelector('.settings-save-title')?.textContent.includes('供应商与模型')`);
  await waitFor(cdp, `document.querySelector('.provider-defaults-section') !== null`);
  assert.equal(await evaluate(cdp, `document.querySelectorAll('.settings-nav-group').length`), 3, 'desktop settings nav should group by purpose');
  assert.equal(await evaluate(cdp, `document.querySelector('[data-nav-group="common"] .settings-nav-group-title')?.textContent.trim()`), '常用');
  assert.equal(await evaluate(cdp, `document.querySelector('.settings-nav-group .settings-nav-item')?.textContent.includes('供应商与模型')`), true, 'providers should lead the settings nav');
  assert.equal(await evaluate(cdp, `document.querySelector('.overview-page')`), null, '#/settings should open provider and model settings');
  assert.equal(await evaluate(cdp, `document.querySelector('[aria-label="默认模型"]') !== null`), true);

  await evaluate(cdp, `window.location.hash = '#/settings/providers'`);
  await waitFor(cdp, `document.querySelector('.provider-defaults-section') !== null`);
  assert.equal(await evaluate(cdp, `document.querySelector('.overview-page')`), null, '#/settings/providers should stay reachable');

  await evaluate(cdp, `window.location.hash = '#/settings/overview'`);
  await waitFor(cdp, `document.querySelector('.overview-page') !== null`);
  assert.equal(await evaluate(cdp, `document.querySelector('.overview-card')?.textContent.includes('供应商与模型')`), true, 'overview should lead with provider and model settings');
  assert.equal(await evaluate(cdp, `document.querySelector('.overview-status-card') !== null`), true, 'overview diagnostics should stay available');

  await evaluate(cdp, `window.location.hash = '#/settings/app'`);
  const review = `document.querySelector('[role="switch"][aria-label*="AI 自动审批"]')`;
  await waitFor(cdp, `${review}?.getAttribute('aria-checked') === 'true'`);
  await waitFor(cdp, `document.querySelectorAll('details.settings-card').length >= 4`);
  assert.equal(await evaluate(cdp, `[...document.querySelectorAll('details.settings-card')].every((item) => !item.open)`), true, 'advanced groups should start collapsed');
  await evaluate(cdp, `document.querySelector('[data-settings-group="tools"] summary').click()`);
  await waitFor(cdp, `document.querySelector('[data-settings-group="tools"]').open === true`);
  await waitFor(cdp, `document.querySelector('[data-settings-group="tools"]')?.textContent.includes('Plan 工具')`);
  await evaluate(cdp, `document.querySelector('[data-settings-group="tools"] summary').click()`);
  await waitFor(cdp, `document.querySelector('[data-settings-group="tools"]').open === false`);
  assert.equal(await evaluate(cdp, `document.querySelector('[data-settings-group="safety"]').open`), false);
  assert.equal(await evaluate(cdp, `document.querySelector('[aria-label="允许网络"]')`), null);
  await evaluate(cdp, `document.querySelector('[aria-label="默认模式"]').click()`);
  await waitFor(cdp, `[...document.querySelectorAll('[role="option"]')].some(item => item.textContent.trim() === 'Yolo')`);
  await evaluate(cdp, `[...document.querySelectorAll('[role="option"]')].find(item => item.textContent.trim() === 'Yolo').click()`);
  await waitFor(cdp, `document.querySelector('[aria-label="默认模式"]').textContent.includes('Yolo')`);
  assert.equal(await evaluate(cdp, `Boolean(${review})`), true, 'AI review switch must stay visible in non-agent mode');
  await waitFor(cdp, `${review}?.getAttribute('aria-checked') === 'true'`);
  await evaluate(cdp, `document.querySelector('details.settings-card summary').click()`);
  await waitFor(cdp, `document.querySelector('[aria-label="沙盒等级"]')?.textContent.includes('跟随模式')`);
  await evaluate(cdp, `document.querySelector('.settings-save-card button').click()`);
  for (let attempt = 0; attempt < 100 && state.settings.defaultMode !== 'yolo'; attempt += 1) await new Promise(resolve => setTimeout(resolve, 20));
  assert.equal(state.settings.defaultMode, 'yolo');
  assert.deepEqual(state.lastSettingsBody, { defaultMode: 'yolo' }, 'mode-only save must submit a sparse patch');
  assert.equal(state.settings.retry, undefined, 'untouched retry group was written');
  assert.equal(state.settings.contextFiles, undefined, 'untouched context group was written');
  assert.equal(state.settings.compaction, undefined, 'untouched compaction group was written');
  assert.equal(state.settings.toolExecution, undefined, 'untouched tool execution group was written');
  assert.equal(state.settings.imageGeneration, undefined, 'untouched image generation group was written');
  assert.equal(state.settings.webSearch, undefined, 'untouched web search group was written');
  assert.equal(state.settings.enablePlanTool, undefined, 'untouched plan tool was written');
  assert.equal(state.settings.enableArtifact, undefined, 'untouched artifact settings were written');
  assert.equal(state.settings.authored, undefined, 'untouched authored settings were written');
  assert.equal(state.settings.skillsDir, undefined, 'untouched path settings were written');
  assert.deepEqual(state.settings.sandbox, { enabled: false, level: 'strict', allowNetwork: true });
  assert.deepEqual(state.settings.approval, { aiAutoReview: true, bashWhitelist: ['go '], bashBlacklist: ['rm '] });
  await waitFor(cdp, `document.body.innerText.includes('应用设置已保存')`);
  await evaluate(cdp, `(${review}).click()`);
  await waitFor(cdp, `${review}?.getAttribute('aria-checked') === 'false'`);
  state.lastSettingsBody = null;
  await evaluate(cdp, `document.querySelector('.settings-save-card button').click()`);
  for (let attempt = 0; attempt < 100 && state.settings.approval.aiAutoReview !== false; attempt += 1) await new Promise(resolve => setTimeout(resolve, 20));
  assert.deepEqual(state.lastSettingsBody, { approval: { aiAutoReview: false } }, 'AI review toggle must send only the changed approval sub-key');
  assert.deepEqual(state.settings.approval, { aiAutoReview: false, bashWhitelist: ['go '], bashBlacklist: ['rm '] }, 'approval prefixes must survive an AI review toggle');
  await waitFor(cdp, `document.body.innerText.includes('应用设置已保存')`);
  await evaluate(cdp, `document.querySelector('[aria-label="沙盒等级"]').click()`);
  await waitFor(cdp, `[...document.querySelectorAll('[role="option"]')].some(item => item.textContent.trim() === 'Standard')`);
  await evaluate(cdp, `[...document.querySelectorAll('[role="option"]')].find(item => item.textContent.trim() === 'Standard').click()`);
  await waitFor(cdp, `document.querySelector('[aria-label="沙盒等级"]').textContent.includes('Standard')`);
  await evaluate(cdp, `document.querySelector('[data-settings-group="safety"] summary').click()`);
  await waitFor(cdp, `document.querySelector('[data-settings-group="safety"]').open === false`);
  await evaluate(cdp, `document.querySelector('.settings-save-card button').click()`);
  for (let attempt = 0; attempt < 100 && !state.settings.sandbox.enabled; attempt += 1) await new Promise(resolve => setTimeout(resolve, 20));
  assert.deepEqual(state.settings.sandbox, { enabled: true, level: 'standard', allowNetwork: true });

  await evaluate(cdp, `window.location.hash = '#/sessions'`);
  await waitFor(cdp, `document.querySelector('.session-action-delete') !== null`);
  assert.equal(state.loginCount, 1, 'masked token was sent to login');
  await evaluate(cdp, `window.confirm = () => true`);
  await evaluate(cdp, `document.querySelector('.session-action-delete').click()`);
  for (let i = 0; i < 100 && state.deleteCount === 0; i += 1) await new Promise((resolve) => setTimeout(resolve, 20));
  assert.equal(state.unbindCount, 1, 'bound session was not unbound before deletion');
  assert.equal(state.deleteCount, 1, 'session delete did not reach the API');
  await waitFor(cdp, `document.querySelector('.sessions-table .empty-cell, .session-cards .empty') !== null`);

  // Exercise the partial-success branch: the binding is removed, but the
  // session delete fails and the refreshed list must still show the session.
  await evaluate(cdp, `fetch('/__e2e/reset-delete-failure')`);
  await evaluate(cdp, `window.location.reload()`);
  await waitFor(cdp, `document.querySelector('.session-action-delete') !== null`);
  await evaluate(cdp, `window.confirm = () => true`);
  await evaluate(cdp, `document.querySelector('.session-action-delete').click()`);
  for (let i = 0; i < 100 && state.deleteCount < 2; i += 1) await new Promise((resolve) => setTimeout(resolve, 20));
  assert.equal(state.unbindCount, 2, 'partial-failure branch did not unbind first');
  assert.equal(state.deleteCount, 2, 'partial-failure branch did not attempt delete');
  await waitFor(cdp, `document.body.innerText.includes('已解绑，但删除失败')`);
  await waitFor(cdp, `document.querySelector('.session-action-delete') !== null`);

  await cdp.call('Emulation.setDeviceMetricsOverride', { width: 390, height: 844, deviceScaleFactor: 2, mobile: true });
  try {
    await evaluate(cdp, `window.location.hash = '#/settings/providers'`);
    await waitFor(cdp, `document.querySelector('.settings-save-title')?.textContent.includes('供应商与模型')`);
    await waitFor(cdp, `document.querySelector('.provider-editor-card') !== null`);
    const headerAdd = `document.querySelector('.provider-editor-card [data-slot="card-header"] button')`;
    await waitFor(cdp, `${headerAdd}?.textContent.trim() === '添加' && ${headerAdd}.getBoundingClientRect().width > 0`);
    assert.equal(await evaluate(cdp, `document.querySelector('.provider-detail') === null`), true, 'empty mobile provider list should not open an editor');
    const settingsPutsBeforeAdd = state.settingsPutCount;
    await evaluate(cdp, `(${headerAdd}).click()`);
    await waitFor(cdp, `document.querySelector('.provider-mobile-shell') !== null`);
    await waitFor(cdp, `document.querySelector('.provider-detail') !== null`);
    assert.equal(state.settingsPutCount, settingsPutsBeforeAdd, 'adding an unsaved provider draft must not submit settings');
    assert.equal(await evaluate(cdp, `Math.max(document.body.scrollWidth, document.documentElement.scrollWidth) <= window.innerWidth + 1`), true, 'mobile settings must not overflow horizontally');

    for (const viewport of [
      { width: 1050, mobile: false },
      { width: 901, mobile: false },
      { width: 1310, mobile: false },
      { width: 390, mobile: true }
    ]) {
      await cdp.call('Emulation.setDeviceMetricsOverride', {
        width: viewport.width,
        height: viewport.mobile ? 844 : 900,
        deviceScaleFactor: viewport.mobile ? 2 : 1,
        mobile: viewport.mobile
      });
      const shell = viewport.mobile ? '.provider-mobile-shell' : '.provider-editor';
      await waitFor(cdp, `document.querySelector('${shell}') !== null && document.querySelector('.provider-detail') !== null`);
      const layout = await evaluate(cdp, `(() => {
        const detail = document.querySelector('.provider-detail');
        const body = document.querySelector('.settings-body');
        return {
          detailWidth: detail.clientWidth,
          detailScrollWidth: detail.scrollWidth,
          bodyWidth: body.clientWidth,
          bodyScrollWidth: body.scrollWidth
        };
      })()`);
      assert.ok(layout.detailWidth >= 260, `provider detail is ${layout.detailWidth}px wide at ${viewport.width}px`);
      assert.ok(layout.detailScrollWidth <= layout.detailWidth + 1, `provider detail overflows at ${viewport.width}px`);
      assert.ok(layout.bodyScrollWidth <= layout.bodyWidth + 1, `settings body overflows horizontally at ${viewport.width}px`);
    }
    assert.equal(state.settingsPutCount, settingsPutsBeforeAdd, 'resizing the provider editor must not write the draft');
  } finally {
    await cdp.call('Emulation.clearDeviceMetricsOverride');
  }
  state.settings.providers = { moark: { api: 'openai-chat', baseUrl: 'https://api.moark.com/v1' } };
  await evaluate(cdp, 'window.location.reload()');
  const pressOAuth = async (label) => {
    const button = `Array.from(document.querySelectorAll('.oauth-actions button, .oauth-dialog button')).find(el => el.textContent.includes(${JSON.stringify(label)}) && !el.disabled)`;
    await waitFor(cdp, `Boolean(${button})`);
    await evaluate(cdp, `(${button}).click()`);
  };
  await pressOAuth('浏览器登录');
  await waitFor(cdp, `document.querySelector('.oauth-overlay') !== null && document.querySelector('.oauth-dialog') !== null`);
  const oauthLayout = await evaluate(cdp, `(() => {
    const overlay = document.querySelector('.oauth-overlay');
    const dialog = document.querySelector('.oauth-dialog');
    const outer = overlay.getBoundingClientRect();
    const rect = dialog.getBoundingClientRect();
    return {
      overlayLeft: outer.left,
      overlayTop: outer.top,
      overlayWidth: outer.width,
      overlayHeight: outer.height,
      left: rect.left,
      top: rect.top,
      width: rect.width,
      height: rect.height,
      viewportWidth: window.innerWidth,
      viewportHeight: window.innerHeight
    };
  })()`);
  assert.ok(oauthLayout.overlayLeft <= 1 && oauthLayout.overlayTop <= 1, 'oauth overlay should cover the viewport');
  assert.ok(oauthLayout.overlayWidth >= oauthLayout.viewportWidth - 1 && oauthLayout.overlayHeight >= oauthLayout.viewportHeight - 1, 'oauth overlay should fill the viewport');
  assert.ok(Math.abs(oauthLayout.left + oauthLayout.width / 2 - oauthLayout.viewportWidth / 2) <= 2, 'oauth dialog should be horizontally centered');
  assert.ok(Math.abs(oauthLayout.top + oauthLayout.height / 2 - oauthLayout.viewportHeight / 2) <= 2, 'oauth dialog should be vertically centered');
  await pressOAuth('组织 · team');
  await pressOAuth('使用此密钥');
  await waitFor(cdp, `document.body.innerText.includes('tester / team')`);
  assert.equal(state.linked, true);
  await pressOAuth('断开本机连接');
  await pressOAuth('确认');
  await waitFor(cdp, `document.body.innerText.includes('浏览器登录')`);
  assert.equal(state.linked, false);
} finally {
  if (cdp) {
    cdp.socket.close();
    if (cdp.browser.exitCode === null && cdp.browser.signalCode === null) {
      cdp.browser.kill('SIGTERM');
      await new Promise((resolve) => cdp.browser.once('close', resolve));
    }
  }
  for (let attempt = 0; attempt < 10; attempt += 1) {
    try {
      rmSync(profile, { recursive: true, force: true, maxRetries: 3, retryDelay: 50 });
      break;
    } catch (error) {
      if (attempt === 9) throw error;
      await new Promise((resolve) => setTimeout(resolve, 100));
    }
  }
  await new Promise((resolve) => server.close(resolve));
}
