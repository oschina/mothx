export function workdirFormFromConfig(config = {}) {
  const allowed = findAllowedWorkDirs(config);
  return {
    defaultWorkDir: readDefaultWorkDir(config),
    restrictWorkDirs: Array.isArray(allowed),
    allowedWorkDirs: Array.isArray(allowed) ? allowed.map((dir) => String(dir ?? '')) : []
  };
}

export function buildWorkdirConfig(config, form) {
  const nextDir = String(form.defaultWorkDir || '').trim();
  if (nextDir) config.defaultWorkDir = nextDir;
  else delete config.defaultWorkDir;
  delete config.workDir;
  clearLegacyWorkDirFields(config.api);
  clearLegacyWorkDirFields(config.gateway);

  if (form.restrictWorkDirs) config.allowedWorkDirs = cleanList(form.allowedWorkDirs);
  else delete config.allowedWorkDirs;
  clearAllowedWorkDirs(config.api);
  clearAllowedWorkDirs(config.gateway);

  return config;
}

function readDefaultWorkDir(config) {
  for (const source of [config, config?.api, config?.gateway]) {
    if (!source || typeof source !== 'object') continue;
    const value = source.defaultWorkDir || source.workDir || source.workingDir;
    if (value) return String(value);
  }
  return '';
}

function findAllowedWorkDirs(config) {
  for (const source of [config, config?.api, config?.gateway]) {
    if (!source || typeof source !== 'object') continue;
    if (Object.prototype.hasOwnProperty.call(source, 'allowedWorkDirs') && Array.isArray(source.allowedWorkDirs)) {
      return source.allowedWorkDirs;
    }
  }
  return undefined;
}

function cleanList(values = []) {
  return values.map((dir) => String(dir ?? '').trim()).filter(Boolean);
}

function clearLegacyWorkDirFields(source) {
  if (!source || typeof source !== 'object') return;
  delete source.defaultWorkDir;
  delete source.workDir;
  delete source.workingDir;
}

function clearAllowedWorkDirs(source) {
  if (!source || typeof source !== 'object') return;
  delete source.allowedWorkDirs;
}
