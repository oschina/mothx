#!/usr/bin/env node

const childProcess = require('child_process');
const fs = require('fs');
const path = require('path');
const {
  checkPackageVersion,
  getProxyUrl,
  isRetryableError,
  proxyLogValue,
  sleep,
} = require('./lib/npm-registry');

const PUBLISH_RETRIES = Number(process.env.NPM_PUBLISH_RETRIES) || 4;
const PUBLISH_RETRY_DELAY_MS = Number(process.env.NPM_PUBLISH_RETRY_DELAY_MS) || 5000;
const POST_FAILURE_CHECK_ATTEMPTS = Number(process.env.NPM_PUBLISH_CHECK_ATTEMPTS) || 3;
const POST_FAILURE_CHECK_DELAY_MS = Number(process.env.NPM_PUBLISH_CHECK_DELAY_MS) || 2000;

function usage() {
  console.error('Usage: npm-publish-if-needed.js [--tag <tag>] [--registry <url>] <package-dir> [-- <npm publish args>]');
}

function parseArgs(argv) {
  const args = {
    tag: 'latest',
    registry: process.env.NPM_REGISTRY || process.env.npm_config_registry || 'https://registry.npmjs.org',
    packageDir: '',
    publishArgs: [],
  };

  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === '--') {
      args.publishArgs = argv.slice(i + 1);
      break;
    }
    if (arg === '--tag') {
      i += 1;
      if (i >= argv.length) {
        throw new Error('--tag requires a value');
      }
      args.tag = argv[i];
      continue;
    }
    if (arg === '--registry') {
      i += 1;
      if (i >= argv.length) {
        throw new Error('--registry requires a value');
      }
      args.registry = argv[i];
      continue;
    }
    if (arg.startsWith('--')) {
      throw new Error(`Unknown option: ${arg}`);
    }
    if (args.packageDir) {
      throw new Error(`Unexpected extra package directory: ${arg}`);
    }
    args.packageDir = arg;
  }

  if (!args.packageDir) {
    args.packageDir = process.cwd();
  }
  args.packageDir = path.resolve(args.packageDir);
  args.registry = args.registry.replace(/\/+$/, '');
  return args;
}

function readPackageJSON(packageDir) {
  const pkgPath = path.join(packageDir, 'package.json');
  const pkg = JSON.parse(fs.readFileSync(pkgPath, 'utf8'));
  if (!pkg.name || !pkg.version) {
    throw new Error(`${pkgPath} must contain name and version`);
  }
  return pkg;
}

function runPublish(packageDir, tag, registry, extraArgs) {
  const npmCmd = process.env.NPM || 'npm';
  const args = ['publish', '--tag', tag, '--registry', registry, ...extraArgs];
  return childProcess.spawnSync(npmCmd, args, {
    cwd: packageDir,
    stdio: ['inherit', 'pipe', 'pipe'],
    encoding: 'utf8',
    maxBuffer: 10 * 1024 * 1024,
    env: process.env,
  });
}

function printOutput(result) {
  if (result.stdout) {
    process.stdout.write(result.stdout);
  }
  if (result.stderr) {
    process.stderr.write(result.stderr);
  }
}

function isRetryablePublishFailure(result) {
  const output = `${result.stdout || ''}\n${result.stderr || ''}`;
  if (/(E401|E403|E404|ENEEDAUTH|EPUBLISHCONFLICT|EUNSUPPORTEDPROTOCOL)/i.test(output)) {
    return false;
  }
  const errorCodes = output.match(/npm (?:ERR!|error) code (\w+)/gi) || [];
  for (const line of errorCodes) {
    const code = line.split(/\s+/).pop();
    if (isRetryableError({ code })) {
      return true;
    }
  }
  return /ETIMEDOUT|ECONNRESET|ECONNREFUSED|ESOCKETTIMEDOUT|EAI_AGAIN|ENOTFOUND|EPIPE|socket hang up|network timeout|request to .* failed|Gateway Timeout|Service Unavailable|Bad Gateway|Too Many Requests|HTTP 429|HTTP 5\d\d/i.test(output);
}

async function versionExists(registry, name, version, options) {
  try {
    return await checkPackageVersion(registry, name, version, options);
  } catch (err) {
    return { exists: false, error: err.message || String(err) };
  }
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  const pkg = readPackageJSON(args.packageDir);
  const label = `${pkg.name}@${pkg.version}`;
  const proxyUrl = getProxyUrl();

  if (proxyUrl) {
    console.log(`  use [proxy ${proxyLogValue(proxyUrl)}]`);
  }

  const initialCheck = await versionExists(args.registry, pkg.name, pkg.version);
  if (initialCheck.exists) {
    console.log(`  Skipping ${label}: already published`);
    return;
  }
  if (initialCheck.error && initialCheck.status !== 404) {
    console.error(`  Warning: could not verify ${label} (${initialCheck.error}); attempting publish anyway`);
  }

  for (let attempt = 1; attempt <= PUBLISH_RETRIES; attempt += 1) {
    console.log(`  Publishing ${label} with tag ${args.tag} (attempt ${attempt}/${PUBLISH_RETRIES})...`);
    const result = runPublish(args.packageDir, args.tag, args.registry, args.publishArgs);
    if (result.error) {
      throw result.error;
    }
    printOutput(result);
    if (result.status === 0) {
      return;
    }

    // npm can time out after the upload succeeded, so check before retrying.
    const published = await versionExists(args.registry, pkg.name, pkg.version, {
      attempts: POST_FAILURE_CHECK_ATTEMPTS,
      delayMs: POST_FAILURE_CHECK_DELAY_MS,
      retryNotFound: true,
    });
    if (published.exists) {
      console.log(`  ${label} was published despite the error above; continuing`);
      return;
    }

    if (!isRetryablePublishFailure(result) || attempt >= PUBLISH_RETRIES) {
      process.exit(result.status || 1);
    }

    const delay = PUBLISH_RETRY_DELAY_MS * attempt;
    console.error(`  Publish of ${label} failed (${result.status}); retrying in ${delay}ms (attempt ${attempt}/${PUBLISH_RETRIES})...`);
    await sleep(delay);
  }
}

main().catch((err) => {
  usage();
  console.error(err.message || err);
  process.exit(1);
});
