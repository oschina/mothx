#!/usr/bin/env node

const http = require('http');
const https = require('https');

const REQUEST_TIMEOUT_MS = Number(process.env.NPM_REGISTRY_TIMEOUT_MS) || 30000;
const REGISTRY_RETRIES = Number(process.env.NPM_REGISTRY_RETRIES) || 5;
const REGISTRY_RETRY_DELAY_MS = Number(process.env.NPM_REGISTRY_RETRY_DELAY_MS) || 2000;

function getProxyUrl() {
  return process.env.all_proxy || process.env.ALL_PROXY ||
         process.env.https_proxy || process.env.HTTPS_PROXY ||
         process.env.http_proxy || process.env.HTTP_PROXY || '';
}

function proxyLogValue(proxyUrl) {
  try {
    const proxy = new URL(proxyUrl);
    proxy.username = '';
    proxy.password = '';
    return proxy.toString();
  } catch {
    return '<invalid proxy URL>';
  }
}

function requestStatus(url) {
  return new Promise((resolve, reject) => {
    const parsed = new URL(url);
    const proxyUrl = getProxyUrl();
    const headers = {
      Accept: 'application/json',
      'User-Agent': 'mothx-release-script',
      Host: parsed.host,
    };

    if (!proxyUrl) {
      // No proxy: direct request
      const client = parsed.protocol === 'http:' ? http : https;
      const req = client.get(parsed, { headers }, (res) => {
        res.resume();
        res.on('end', () => resolve(res.statusCode));
      });
      req.setTimeout(REQUEST_TIMEOUT_MS, () => req.destroy(new Error(`Timed out checking ${url}`)));
      req.on('error', reject);
      return;
    }

    const proxy = new URL(proxyUrl);
    const isHttps = parsed.protocol === 'https:';

    if (!isHttps) {
      // HTTP over proxy: send full URL to proxy
      const req = http.request({
        hostname: proxy.hostname,
        port: proxy.port || (proxy.protocol === 'https:' ? 443 : 80),
        method: 'GET',
        path: url,
        headers,
      }, (res) => {
        res.resume();
        res.on('end', () => resolve(res.statusCode));
      });
      req.setTimeout(REQUEST_TIMEOUT_MS, () => req.destroy(new Error(`Timed out checking ${url}`)));
      req.on('error', reject);
      req.end();
      return;
    }

    // HTTPS over proxy: use CONNECT tunnel
    const connectReq = http.request({
      hostname: proxy.hostname,
      port: proxy.port || 8080,
      method: 'CONNECT',
      path: `${parsed.hostname}:${parsed.port || 443}`,
      headers: {
        Host: `${parsed.hostname}:${parsed.port || 443}`,
      },
    });

    connectReq.on('connect', (res, socket) => {
      if (res.statusCode !== 200) {
        socket.destroy();
        reject(new Error(`Proxy CONNECT failed with status ${res.statusCode}`));
        return;
      }

      const req = https.request({
        hostname: parsed.hostname,
        port: parsed.port || 443,
        method: 'GET',
        path: parsed.pathname + parsed.search,
        socket,
        agent: false,
        headers,
      }, (res) => {
        res.resume();
        res.on('end', () => resolve(res.statusCode));
      });
      req.setTimeout(REQUEST_TIMEOUT_MS, () => req.destroy(new Error(`Timed out checking ${url}`)));
      req.on('error', reject);
      req.end();
    });

    connectReq.setTimeout(REQUEST_TIMEOUT_MS, () => connectReq.destroy(new Error('Timed out connecting to proxy')));
    connectReq.on('error', reject);
    connectReq.end();
  });
}

function packageVersionURL(registry, name, version) {
  return `${registry}/${encodeURIComponent(name)}/${encodeURIComponent(version)}`;
}

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function isRetryableStatus(status) {
  return status === 404 || status === 408 || status === 425 || status === 429 || status >= 500;
}

function isRetryableError(err) {
  if (!err) {
    return false;
  }
  if (['ETIMEDOUT', 'ECONNRESET', 'ECONNREFUSED', 'EAI_AGAIN', 'ENOTFOUND',
       'EPIPE', 'EADDRINUSE', 'ESOCKETTIMEDOUT'].includes(err.code)) {
    return true;
  }
  return /timed? ?out|socket hang up|network|proxy connect failed/i.test(err.message || '');
}

/**
 * Check whether a package version exists in the registry.
 * Retries transient network errors, 429/5xx responses, and optionally 404s
 * (freshly published packages can take a moment to become visible).
 */
async function checkPackageVersion(registry, name, version, options = {}) {
  const attempts = options.attempts || REGISTRY_RETRIES;
  const delayMs = options.delayMs || REGISTRY_RETRY_DELAY_MS;
  const retryNotFound = Boolean(options.retryNotFound);
  const url = packageVersionURL(registry, name, version);
  let lastStatus;
  let lastError;

  for (let attempt = 1; attempt <= attempts; attempt += 1) {
    try {
      const status = await requestStatus(url);
      lastStatus = status;
      if (status === 200) {
        return { exists: true, status };
      }
      if (status === 404 && !retryNotFound) {
        return { exists: false, status };
      }
      lastError = `HTTP ${status}`;
      if (isRetryableStatus(status) && attempt < attempts) {
        console.error(`  Checking ${name}@${version} failed (${lastError}), retrying in ${delayMs * attempt}ms (attempt ${attempt}/${attempts})...`);
        await sleep(delayMs * attempt);
        continue;
      }
      return { exists: false, status, error: lastError };
    } catch (err) {
      lastError = err.message || String(err);
      if (isRetryableError(err) && attempt < attempts) {
        console.error(`  Checking ${name}@${version} failed (${lastError}), retrying in ${delayMs * attempt}ms (attempt ${attempt}/${attempts})...`);
        await sleep(delayMs * attempt);
        continue;
      }
      return { exists: false, error: lastError };
    }
  }

  return { exists: false, status: lastStatus, error: lastError || `HTTP ${lastStatus}` };
}

module.exports = {
  REQUEST_TIMEOUT_MS,
  REGISTRY_RETRIES,
  REGISTRY_RETRY_DELAY_MS,
  checkPackageVersion,
  getProxyUrl,
  isRetryableError,
  isRetryableStatus,
  packageVersionURL,
  proxyLogValue,
  requestStatus,
  sleep,
};
