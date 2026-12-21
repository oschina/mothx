// Pure per-session transcript view reducers.
//
// The chat view renders one session at a time, but run events arrive for every
// subscribed session. These reducers apply stream events to a plain "view"
// object without any DOM/Svelte side effects, so background sessions update
// their own state directly instead of swapping the visible transcript.
//
// A view looks like:
// {
//   messages, toolEvents, hostedItems, runEvents, capabilityEvents,
//   runtime, cursor: { entrySeq, runSeq, capabilitySeq },
//   streamCompleted, subAgents, subAgentTranscripts
// }
//
// Reducers take (view, ...) and return { view, effects }. `effects` carries
// intent for UI-only side effects (scrolling, sub-agent refresh) that the
// caller applies only when the session is currently visible.

import { approvalRequestOwnership, applyApprovalRequestToRuntime } from './approval.js';
import { canRetryError, errorDisplayMessage, normalizeErrorInfo, normalizeRetryInfo } from './run-error.js';

export function emptySessionView() {
  return {
    messages: [],
    toolEvents: [],
    hostedItems: [],
    runEvents: [],
    capabilityEvents: [],
    runtime: null,
    cursor: { entrySeq: 0, runSeq: 0, capabilitySeq: 0 },
    streamCompleted: false,
    currentRunId: '',
    intentId: '',
    attempt: 0,
    retry: null,
    lastError: null,
    subAgents: [],
    subAgentTranscripts: {}
  };
}

export function viewFromSessionState(state = {}) {
  return {
    messages: state.messages || [],
    toolEvents: state.toolEvents || [],
    hostedItems: state.hostedItems || [],
    runEvents: state.runEvents || [],
    capabilityEvents: state.capabilityEvents || [],
    runtime: state.runtime || null,
    cursor: state.cursor || { entrySeq: 0, runSeq: 0, capabilitySeq: 0 },
    streamCompleted: Boolean(state.streamCompleted),
    currentRunId: state.currentRunId || '',
    intentId: state.intentId || '',
    attempt: Number(state.attempt || 0) || 0,
    retry: state.retry || null,
    lastError: state.lastError || null,
    subAgents: state.subAgents || [],
    subAgentTranscripts: state.subAgentTranscripts || {}
  };
}

export function sessionStateWithView(state, view) {
  return {
    ...state,
    messages: view.messages,
    toolEvents: view.toolEvents,
    hostedItems: view.hostedItems,
    runEvents: view.runEvents,
    capabilityEvents: view.capabilityEvents,
    runtime: view.runtime,
    cursor: view.cursor,
    streamCompleted: view.streamCompleted,
    currentRunId: view.currentRunId,
    intentId: view.intentId,
    attempt: view.attempt,
    retry: view.retry,
    lastError: view.lastError,
    subAgents: view.subAgents,
    subAgentTranscripts: view.subAgentTranscripts
  };
}

// A manual /compact only has a pending command. Automatic compaction is
// replayed with the owning run, including when the pane is reopened.
export function isContextCompacting(view, optimisticID = '') {
  if (view.streamCompleted) return false;
  for (let i = view.runEvents.length - 1; i >= 0; i--) {
    const event = view.runEvents[i];
    if (event.id === optimisticID && event.data?.optimistic) {
      return event.eventType === 'started' && Boolean(event.data.compacting);
    }
    if (!view.currentRunId || event.runId !== view.currentRunId) continue;
    if (event.eventType === 'compaction_started') return true;
    if (event.eventType === 'compaction_finished' || event.eventType === 'finished'
      || isFailedRunEvent(event.eventType, event.status) || isCompletedRunEvent(event.eventType, event.status)) return false;
  }
  return false;
}

// --- generic helpers ---

export function isPlainObject(value) {
  return value && typeof value === 'object' && !Array.isArray(value);
}

export function normalizeJSONValue(value) {
  if (typeof value !== 'string') return value;
  const trimmed = value.trim();
  if (!trimmed) return value;
  if (!['{', '[', '"'].includes(trimmed[0]) && !/^(true|false|null|-?\d)/.test(trimmed)) return value;
  try {
    return JSON.parse(trimmed);
  } catch {
    return value;
  }
}

export function stringFrom(value) {
  if (value === undefined || value === null) return '';
  if (typeof value === 'string') return value;
  return String(value);
}

// Capability data is optional for older servers. Only an explicit negative
// report disables attachment downloads; an absent report preserves provider
// availability and lets the server-side resolver decide.
export function supportsAttachmentDownload(capabilities) {
	if (capabilities && capabilities.attachmentDownload === false) return false;
	return capabilities?.responses?.supportsAttachmentDownload !== false;
}

export function maxSeq(items = []) {
  return items.reduce((max, item) => {
    const seq = Number(item?.seq || 0);
    return seq > max ? seq : max;
  }, 0);
}

function bumpCursorFromSeq(view, key, seq) {
  const value = Number(seq || 0);
  if (value > (view.cursor?.[key] || 0)) {
    return { ...view, cursor: { ...view.cursor, [key]: value } };
  }
  return view;
}

function countTextLines(text = '') {
  if (!text) return 0;
  return String(text).split('\n').length;
}

function compactText(text = '', limit = 120) {
  const normalized = String(text || '').replace(/\s+/g, ' ').trim();
  if (normalized.length <= limit) return normalized;
  return `${normalized.slice(0, Math.max(0, limit - 1))}...`;
}

function browserTarget(value = {}) {
  return value.url
    || value.selector
    || value.outputPath
    || value.text
    || value.value
    || value.key
    || value.attr
    || value.targetId
    || value.session
    || '';
}

export function textFromContents(contents = []) {
  return contents
    .filter((block) => block.type === 'text' && block.text)
    .map((block) => block.text)
    .join('\n');
}

function sameOptional(left, right) {
  const a = String(left || '').trim();
  const b = String(right || '').trim();
  return !a || !b || a === b;
}

function isBlankAssistantPlaceholder(message) {
  return Boolean(message
    && message.role === 'assistant'
    && !String(message.content || '')
    && !message.id
    && !message.isError
    && !message.transientError
    && !message.images?.length
    && !message.attachments?.length);
}

// --- tool result parsers ---

export function parseReadResult(content = '') {
  if (!content) return [];
  const lines = content.split('\n').filter((line) => line.length > 0);
  const parsed = [];
  for (const line of lines) {
    const match = line.match(/^(\d+)\t(.*)$/);
    if (!match) return [];
    parsed.push({ number: match[1], text: match[2] });
  }
  return parsed;
}

export function parseLsResult(content = '') {
  if (!content || content === '(empty directory)') return [];
  const entries = [];
  for (const line of content.split('\n')) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const dir = trimmed.match(/^📁\s+(.+)\/$/);
    if (dir) {
      entries.push({ type: 'dir', name: dir[1], size: '' });
      continue;
    }
    const file = trimmed.match(/^📄\s+(.+)\s+\(([^)]+)\)$/);
    if (file) {
      entries.push({ type: 'file', name: file[1], size: file[2] });
      continue;
    }
    return [];
  }
  return entries;
}

export function parseGrepResult(content = '') {
  const result = { matches: [], note: '' };
  if (!content || content === '(no matches found)') return result;
  for (const line of content.split('\n')) {
    if (!line) continue;
    if (line.startsWith('... (truncated')) {
      result.note = line;
      continue;
    }
    const match = line.match(/^(.+):(\d+):(.*)$/);
    if (!match) return { matches: [], note: '' };
    result.matches.push({ path: match[1], line: match[2], text: match[3] });
  }
  return result;
}

function parseTaggedSections(content = '') {
  const sections = { __prefix: [] };
  let current = '__prefix';
  for (const line of content.split('\n')) {
    const match = line.match(/^\[([a-z_]+)\]$/);
    if (match) {
      current = match[1];
      if (!sections[current]) sections[current] = [];
      continue;
    }
    sections[current].push(line);
  }
  const out = {};
  for (const [key, lines] of Object.entries(sections)) {
    out[key] = lines.join('\n').trim();
  }
  return out;
}

export function parseBashResult(content = '') {
  if (!content) return null;
  const sections = parseTaggedSections(content);
  if (!sections.runtime && !sections.command && !sections.stdout && !sections.stderr && !sections.exit_code) {
    return null;
  }
  let command = sections.command || '';
  let note = '';
  const noteIndex = command.indexOf("\nUse 'jobs' tool");
  if (noteIndex >= 0) {
    note = command.slice(noteIndex + 1).trim();
    command = command.slice(0, noteIndex).trimEnd();
  }
  return {
    runtime: sections.runtime || '',
    command,
    cwd: sections.cwd || '',
    stdout: sections.stdout || '',
    stderr: sections.stderr || '',
    exitCode: sections.exit_code || '',
    note,
    prefix: sections.__prefix || ''
  };
}

export function parseBrowserResult(content = '') {
  const parsed = normalizeJSONValue(content);
  if (isPlainObject(parsed)) {
    return {
      status: stringFrom(parsed.status || parsed.message || parsed.result || parsed.action || 'browser result'),
      title: stringFrom(parsed.title || parsed.pageTitle || ''),
      url: stringFrom(parsed.url || parsed.href || parsed.currentURL || parsed.currentUrl || ''),
      content: JSON.stringify(parsed, null, 2)
    };
  }
  const text = String(content || '').trim();
  if (!text) return null;
  const lines = text.split('\n').map((line) => line.trim()).filter(Boolean);
  const first = lines[0] || '';
  const titleLine = lines.find((line) => line.toLowerCase().startsWith('title:'));
  const urlLine = lines.find((line) => line.toLowerCase().startsWith('url:'));
  return {
    status: first,
    title: titleLine ? titleLine.replace(/^title:\s*/i, '') : '',
    url: urlLine ? urlLine.replace(/^url:\s*/i, '') : '',
    content: text
  };
}

export function parseSubAgentResult(content = '') {
  if (isPlainObject(content)) return content;
  const text = String(content || '').trim();
  if (!text) return null;
  try {
    const parsed = JSON.parse(text);
    if (parsed && typeof parsed === 'object') return parsed;
  } catch {
    // fall through to plain text
  }
  return { result: text };
}

export function parseWorkflowLintResult(content = '') {
  const parsed = normalizeJSONValue(content);
  if (!isPlainObject(parsed) || !Object.prototype.hasOwnProperty.call(parsed, 'valid')) return null;
  return {
    valid: parsed.valid === true,
    status: stringFrom(parsed.status || (parsed.valid ? 'done' : 'error')),
    error: stringFrom(parsed.error || ''),
    tasks: Array.isArray(parsed.tasks) ? parsed.tasks.map(stringFrom).filter(Boolean) : [],
    results: Array.isArray(parsed.results) ? parsed.results.map(stringFrom).filter(Boolean) : [],
    raw: JSON.stringify(parsed, null, 2)
  };
}

export function isSubAgentTool(toolName) {
  return ['subagent_spawn', 'subagent_status', 'subagent_send', 'subagent_destroy'].includes(toolName);
}

export function toolResultKind(toolName, content) {
  if (toolName === 'read' && parseReadResult(content).length > 0) return 'read';
  if (toolName === 'ls' && (parseLsResult(content).length > 0 || content === '(empty directory)')) return 'ls';
  if (toolName === 'grep' && (parseGrepResult(content).matches.length > 0 || content === '(no matches found)')) return 'grep';
  if (toolName === 'bash' && parseBashResult(content)) return 'bash';
  if (toolName === 'browser') return 'browser';
  if (toolName === 'skill_ref') return 'skill-ref';
  if (toolName === 'workflow_lint' && parseWorkflowLintResult(content)) return 'workflow-lint';
  if (isSubAgentTool(toolName)) return 'subagent';
  return 'text';
}

// --- tool call view / message normalization ---

export function buildToolCallView(toolName, args, invalidArguments = '', tr = (k) => k) {
  const name = toolName || 'tool';
  const raw = normalizeJSONValue(args);
  const value = isPlainObject(raw) ? raw : {};
  if (name === 'read') {
    const details = [];
    if (value.offset) details.push(tr('chat.tool.read.offset', { offset: value.offset }));
    if (value.limit) details.push(tr('chat.tool.read.limit', { limit: value.limit }));
    if (value.imageMode) details.push(tr('chat.tool.read.imageMode', { mode: value.imageMode }));
    if (value.maxLongEdge) details.push(tr('chat.tool.read.maxLongEdge', { value: value.maxLongEdge }));
    if (value.crop) details.push(tr('chat.tool.read.crop', { value: `${value.crop.width || 0}x${value.crop.height || 0}+${value.crop.x || 0}+${value.crop.y || 0}` }));
    return {
      kind: 'read',
      label: tr('chat.tool.read.label'),
      target: value.path || tr('chat.tool.read.missing'),
      details,
      raw,
      invalidArguments
    };
  }
  if (name === 'ls') {
    return {
      kind: 'ls',
      label: tr('chat.tool.ls.label'),
      target: value.path || '.',
      details: [],
      raw,
      invalidArguments
    };
  }
  if (name === 'grep') {
    const details = [];
    if (value.path) details.push(value.path);
    if (value.include) details.push(`include ${value.include}`);
    if (value.maxResults) details.push(tr('chat.tool.grep.maxResults', { count: value.maxResults }));
    return {
      kind: 'grep',
      label: tr('chat.tool.grep.label'),
      target: value.pattern || tr('chat.tool.grep.missing'),
      details,
      raw,
      invalidArguments
    };
  }
  if (name === 'find') {
    const details = [];
    if (value.path) details.push(tr('chat.tool.find.path', { path: value.path }));
    if (value.maxDepth !== undefined && value.maxDepth !== null) {
      details.push(tr('chat.tool.find.maxDepth', { depth: value.maxDepth }));
    }
    if (value.maxResults !== undefined && value.maxResults !== null) {
      details.push(tr('chat.tool.find.maxResults', { count: value.maxResults }));
    }
    return {
      kind: 'find',
      label: tr('chat.tool.find.label'),
      target: value.pattern || tr('chat.tool.find.missing'),
      details,
      pattern: value.pattern || '',
      path: value.path || '.',
      maxDepth: value.maxDepth ?? '',
      maxResults: value.maxResults ?? '',
      raw,
      invalidArguments
    };
  }
  if (name === 'bash') {
    const details = [];
    if (value.async) details.push(tr('chat.tool.bash.async'));
    if (value.timeout !== undefined && value.timeout !== null) {
      details.push(Number(value.timeout) === 0 ? tr('chat.tool.bash.noTimeout') : tr('chat.tool.bash.timeout', { seconds: value.timeout }));
    }
    return {
      kind: 'bash',
      label: tr('chat.tool.bash.label'),
      description: typeof value.description === 'string' ? value.description.trim() : '',
      target: value.command || tr('chat.tool.bash.missing'),
      details,
      raw,
      invalidArguments
    };
  }
  if (name === 'edit') {
    const edits = Array.isArray(value.edits)
      ? value.edits
        .filter(isPlainObject)
        .map((item, index) => {
          const oldText = String(item.oldText ?? '');
          const newText = String(item.newText ?? '');
          return {
            index: index + 1,
            oldText,
            newText,
            oldLines: countTextLines(oldText),
            newLines: countTextLines(newText)
          };
        })
      : [];
    return {
      kind: 'edit',
      label: tr('chat.tool.edit.label'),
      target: value.path || tr('chat.tool.edit.missing'),
      details: [edits.length === 1 ? tr('chat.tool.edit.oneEdit') : tr('chat.tool.edit.manyEdits', { count: edits.length })],
      edits,
      raw,
      invalidArguments
    };
  }
  if (name === 'write') {
    const content = typeof value.content === 'string' ? value.content : '';
    const lines = countTextLines(content);
    const chars = content.length;
    return {
      kind: 'write',
      label: tr('chat.tool.write.label'),
      target: value.path || tr('chat.tool.write.missing'),
      details: [
        tr('chat.tool.write.lines', { count: lines }),
        tr('chat.tool.write.chars', { count: chars })
      ],
      content,
      lines,
      chars,
      raw,
      invalidArguments
    };
  }
  if (name === 'insert') {
    const content = typeof value.content === 'string' ? value.content : '';
    const lines = countTextLines(content);
    const chars = content.length;
    const pos = isPlainObject(value.position) ? value.position : {};
    const posType = String(pos.type || '').trim();
    const posLine = Number.isInteger(pos.line) ? pos.line : Number(pos.line) || 0;
    const details = [];
    if (posType === 'head') details.push(`${tr('chat.tool.insert.position')}: ${tr('chat.tool.insert.positionHead')}`);
    else if (posType === 'tail') details.push(`${tr('chat.tool.insert.position')}: ${tr('chat.tool.insert.positionTail')}`);
    else if (posType === 'before_line' && posLine > 0) details.push(`${tr('chat.tool.insert.position')}: ${tr('chat.tool.insert.positionBeforeLine', { line: posLine })}`);
    else if (posType === 'after_line' && posLine > 0) details.push(`${tr('chat.tool.insert.position')}: ${tr('chat.tool.insert.positionAfterLine', { line: posLine })}`);
    details.push(tr('chat.tool.insert.lines', { count: lines }));
    details.push(tr('chat.tool.insert.chars', { count: chars }));
    if (value.dry_run) details.push(tr('chat.tool.insert.dryRun'));
    if (isPlainObject(value.dedupe) && value.dedupe.enabled) details.push(tr('chat.tool.insert.dedupe', { mode: value.dedupe.mode || 'exact' }));
    if (value.create_if_missing) details.push(tr('chat.tool.insert.createIfMissing'));
    return {
      kind: 'insert',
      label: tr('chat.tool.insert.label'),
      target: value.path || tr('chat.tool.insert.missing'),
      details,
      content,
      lines,
      chars,
      positionType: posType,
      positionLine: posLine,
      raw,
      invalidArguments
    };
  }
  if (name === 'browser') {
    const details = [];
    const action = String(value.action || '').trim();
    if (value.selector) details.push(tr('chat.tool.browser.selector', { selector: value.selector }));
    if (value.outputPath) details.push(tr('chat.tool.browser.output', { path: value.outputPath }));
    if (value.fullPage) details.push(tr('chat.tool.browser.fullPage'));
    if (value.interactive) details.push(tr('chat.tool.browser.interactive'));
    if (value.width || value.height) details.push(tr('chat.tool.browser.viewport', { width: value.width || '?', height: value.height || '?' }));
    if (value.viewportWidth || value.viewportHeight) details.push(tr('chat.tool.browser.viewport', { width: value.viewportWidth || '?', height: value.viewportHeight || '?' }));
    if (value.format) details.push(String(value.format));
    return {
      kind: 'browser',
      label: tr('chat.tool.browser.label'),
      target: browserTarget(value) || tr('chat.tool.browser.missing'),
      details,
      action,
      selector: value.selector || '',
      url: value.url || '',
      value: value.value ?? value.text ?? value.key ?? '',
      expression: value.expression || '',
      raw,
      invalidArguments
    };
  }
  if (name === 'skill_ref') {
    return {
      kind: 'skill-ref',
      label: tr('chat.tool.skillRef.label'),
      target: value.skill && value.ref ? `${value.skill}/${value.ref}` : tr('chat.tool.skillRef.missing'),
      details: [
        value.skill ? tr('chat.tool.skillRef.skill', { skill: value.skill }) : '',
        value.ref ? tr('chat.tool.skillRef.ref', { ref: value.ref }) : ''
      ].filter(Boolean),
      skill: value.skill || '',
      ref: value.ref || '',
      raw,
      invalidArguments
    };
  }
  if (name === 'workflow_lint') {
    const source = typeof value.source === 'string' ? value.source : '';
    const firstLine = source.split('\n').map((line) => line.trim()).find(Boolean) || '';
    const lines = countTextLines(source);
    const chars = source.length;
    return {
      kind: 'workflow-lint',
      label: tr('chat.tool.workflowLint.label'),
      target: firstLine ? compactText(firstLine, 120) : tr('chat.tool.workflowLint.missing'),
      details: [
        tr('chat.tool.workflowLint.lines', { count: lines }),
        tr('chat.tool.workflowLint.chars', { count: chars })
      ],
      source,
      lines,
      chars,
      raw,
      invalidArguments
    };
  }
  if (name === 'subagent_spawn') {
    const details = [];
    if (value.mode) details.push(tr('chat.tool.subagent.mode', { mode: value.mode }));
    if (value.work_dir) details.push(tr('chat.tool.subagent.workDir', { path: value.work_dir }));
    if (Array.isArray(value.tools) && value.tools.length > 0) details.push(tr('chat.tool.subagent.tools', { tools: value.tools.join(', ') }));
    if (value.max_iterations) details.push(tr('chat.tool.subagent.maxIterations', { count: value.max_iterations }));
    return {
      kind: 'subagent-task',
      label: tr('chat.tool.subagent.spawn'),
      target: compactText(value.task || tr('chat.tool.subagent.taskMissing'), 140),
      details,
      task: value.task || '',
      raw,
      invalidArguments
    };
  }
  if (name === 'subagent_status' || name === 'subagent_destroy' || name === 'subagent_send') {
    const details = [];
    if (name === 'subagent_send' && value.message) details.push(compactText(value.message, 120));
    return {
      kind: 'subagent-handle',
      label: name === 'subagent_status'
        ? tr('chat.tool.subagent.status')
        : name === 'subagent_destroy'
          ? tr('chat.tool.subagent.destroy')
          : tr('chat.tool.subagent.send'),
      target: value.handle || tr('chat.tool.subagent.handleMissing'),
      details,
      handle: value.handle || '',
      message: value.message || '',
      raw,
      invalidArguments
    };
  }
  return {
    kind: 'generic',
    label: name,
    target: '',
    details: [],
    raw,
    invalidArguments
  };
}

function normalizePlan(value) {
  value = normalizeJSONValue(value);
  if (!value || !Array.isArray(value.steps) || value.steps.length === 0) return null;
  const steps = value.steps
    .map((step) => ({
      title: String(step?.title || '').trim(),
      status: normalizePlanStatus(step?.status)
    }))
    .filter((step) => step.title);
  if (steps.length === 0) return null;
  return {
    title: String(value.title || '').trim(),
    note: String(value.note || '').trim(),
    steps
  };
}

function normalizePlanStatus(status) {
  const s = String(status || '').trim().toLowerCase();
  if (['pending', 'running', 'done', 'failed'].includes(s)) return s;
  return 'pending';
}

function formatToolResultSummary(toolName, summary, isError = false, tr = (k) => k) {
  if (isError) return summary;
  if (toolName === 'workflow_lint') {
    const parsed = parseWorkflowLintResult(summary);
    if (parsed) {
      if (parsed.valid) return `${tr('chat.tool.workflowLint.valid')} · ${parsed.status}`;
      return `${tr('chat.tool.workflowLint.invalid')} · ${parsed.error || parsed.status}`;
    }
  }
  return summary;
}

// A persisted assistant entry can carry thinking and text blocks in one
// message. Split them into ordered transcript entries so the renderer can keep
// reasoning separate from the answer and never paint a thinking-only entry as
// an empty assistant bubble.
function assistantMessageParts(message, tr) {
  const contents = Array.isArray(message.contents) ? message.contents : [];
  const parts = [];
  let text = '';
  const flushText = () => {
    if (!text) return;
    parts.push({ kind: 'assistant', content: text });
    text = '';
  };
  for (const block of contents) {
    if (block?.type === 'thinking' && typeof block.thinking === 'string' && block.thinking) {
      flushText();
      parts.push({ kind: 'thinking', content: block.thinking });
    } else if (block?.type === 'text' && typeof block.text === 'string' && block.text) {
      text += (text ? '\n' : '') + block.text;
    }
  }
  flushText();

  const body = typeof message.content === 'string' ? message.content : '';
  if (body) {
    const assistantParts = parts.filter((part) => part.kind === 'assistant');
    if (assistantParts.length === 0) {
      parts.push({ kind: 'assistant', content: body });
    } else if (assistantParts.length === 1) {
      const only = assistantParts[0];
      const joined = only.content;
      // A shorter persisted body that is only a prefix of the richer content
      // block is not authoritative.
      if (!(joined.startsWith(body) && joined.length > body.length)) only.content = body;
    } else {
      const joined = assistantParts.map((part) => part.content).join('\n');
      const last = assistantParts[assistantParts.length - 1];
      if (body.startsWith(joined) && body.length > joined.length) {
        // The persisted body repeats the earlier segments and appends more text;
        // keep the earlier parts and extend only the final answer segment.
        const suffix = body.slice(joined.length).replace(/^\s+/, '');
        if (suffix) last.content = `${last.content}\n${suffix}`;
      }
    }
  }
  if (parts.length === 0) parts.push({ kind: 'assistant', content: body });
  else if (message.attachments?.length && !parts.some((part) => part.kind === 'assistant')) {
    parts.push({ kind: 'assistant', content: body });
  }

  const baseID = typeof message.id === 'string' ? message.id : '';
  const assistantParts = parts.filter((part) => part.kind === 'assistant');
  const lastAssistantPart = assistantParts[assistantParts.length - 1];
  const assistantCount = assistantParts.length;
  let assistantIndex = 0;
  let thinkingIndex = 0;
  return parts.map((part) => {
    const isThinking = part.kind === 'thinking';
    let id = baseID;
    if (isThinking) {
      id = baseID ? `${baseID}:thinking:${thinkingIndex}` : '';
      thinkingIndex += 1;
    } else if (assistantCount > 1 && assistantIndex < assistantCount - 1) {
      id = baseID ? `${baseID}:text:${assistantIndex}` : '';
      assistantIndex += 1;
    } else {
      assistantIndex += 1;
    }
    if (isThinking) {
      return {
        ...(id ? { id } : {}),
        ...(message.seq ? { seq: message.seq } : {}),
        role: 'thinking',
        ...(message.agentId ? { agentId: message.agentId } : {}),
        ...(message.runId ? { runId: message.runId } : {}),
        content: part.content
      };
    }
    // Reuse normalizeSessionMessage for the segment shape, but only the final
    // answer segment receives the persisted images/attachments. Earlier text
    // segments stay independent so one attachment is not painted repeatedly.
    const isLast = part === lastAssistantPart;
    const normalized = normalizeSessionMessage({
      ...(id ? { id } : {}),
      ...(message.seq ? { seq: message.seq } : {}),
      role: 'assistant',
      ...(message.agentId ? { agentId: message.agentId } : {}),
      ...(message.runId ? { runId: message.runId } : {}),
      content: part.content,
      isError: Boolean(message.isError),
      ...(isLast && Array.isArray(message.contents) ? { contents: message.contents } : {}),
      ...(isLast ? { attachments: message.attachments } : {})
    }, tr);
    return normalized;
  });
}

export function normalizeSessionMessages(message, tr = (k) => k) {
  if (!message?.role) return [];
  if (message.role === 'assistant') return assistantMessageParts(message, tr);
  const normalized = normalizeSessionMessage(message, tr);
  return normalized ? [normalized] : [];
}

export function normalizeSessionMessage(message, tr = (k) => k) {
  if (!message?.role) return null;
  if (message.role === 'toolCall') {
    const args = normalizeJSONValue(message.arguments);
    const plan = normalizePlan(message.plan || (message.toolName === 'plan' ? args : null));
    if (message.toolName === 'plan' && plan) {
      return {
        id: message.id,
        seq: message.seq,
        role: 'plan',
        agentId: message.agentId,
        toolCallId: message.toolCallId,
        toolName: message.toolName,
        plan
      };
    }
    return {
      id: message.id,
      seq: message.seq,
      role: 'toolCall',
      agentId: message.agentId,
      toolCallId: message.toolCallId,
      toolName: message.toolName || 'tool',
      arguments: args,
      invalidArguments: message.invalidArguments,
      callView: buildToolCallView(message.toolName || 'tool', args, message.invalidArguments, tr)
    };
  }
  if (message.role === 'toolResult') {
    if (message.toolName === 'plan' && !message.isError) return null;
    return {
      id: message.id,
      seq: message.seq,
      role: 'toolResult',
      agentId: message.agentId,
      toolCallId: message.toolCallId,
      toolName: message.toolName || 'tool',
      summary: formatToolResultSummary(message.toolName || 'tool', message.summary || tr('chat.tool.result'), message.isError, tr),
      isError: message.isError,
      hasDetail: message.hasDetail,
      detailLoaded: false,
      detailLoading: false,
      detailError: '',
      detail: null
    };
  }
  const images = [];
  for (const block of message.contents || []) {
    if (block.type !== 'image' || !block.image?.data || !block.image?.mimeType) continue;
    images.push({
      name: block.image.mimeType,
      type: block.image.mimeType,
      size: block.image.bytes || block.image.originalBytes || 0,
      dataUrl: `data:${block.image.mimeType};base64,${block.image.data}`
    });
  }
  return {
    id: message.id,
    seq: message.seq,
    role: message.role,
    agentId: message.agentId,
    content: message.content || textFromContents(message.contents),
    isError: Boolean(message.isError),
    images,
    attachments: normalizeAttachments(message.attachments)
  };
}

function messageContentLength(message) {
  return String(message?.content || '').length;
}

// Duplicate replay payloads may only collapse within the current user turn.
// An identical answer from an earlier turn is a new message, not a replay.
function hasSameTurnMessage(list, item) {
  if (!item) return false;
  let start = 0;
  if (item.role === 'user') {
    start = Math.max(0, list.length - 1);
  } else {
    for (let i = list.length - 1; i >= 0; i -= 1) {
      if (list[i]?.role === 'user') {
        start = i + 1;
        break;
      }
    }
  }
  for (let i = start; i < list.length; i += 1) {
    if (sameMessagePayload(list[i], item)) return true;
  }
  return false;
}

function sameMessagePayload(left, right) {
  if (!left || !right || left.role !== right.role) return false;
  if (left.toolCallId || right.toolCallId) return left.toolCallId === right.toolCallId;
  return String(left.content || '') === String(right.content || '');
}

// Replay payloads can be older than the live stream. Merge them field by
// field so a persisted projection with an empty/short body cannot erase text
// that was already rendered from assistant_delta frames.
function mergeMessagePayload(existing, next) {
  const merged = { ...existing, ...next };
  const existingContent = String(existing?.content || '');
  const nextContent = String(next?.content || '');
  if (existingContent && (!nextContent
    || (existingContent.length > nextContent.length && existingContent.startsWith(nextContent)))) {
    merged.content = existingContent;
  }
  if ((existing?.images?.length || 0) > (next?.images?.length || 0)) merged.images = existing.images;
  if ((existing?.attachments?.length || 0) > (next?.attachments?.length || 0)) merged.attachments = existing.attachments;
  if (existing?.isError && !next?.isError) merged.isError = true;
  // A persisted REST snapshot does not carry live presentation timing or the
  // stable streaming key. Keep them so grouping and duration do not jump when
  // the history snapshot merges into the streaming tail.
  if (!merged.streamKey && existing?.streamKey) merged.streamKey = existing.streamKey;
  if (!merged.startedAt && existing?.startedAt) merged.startedAt = existing.startedAt;
  if (!merged.completedAt && existing?.completedAt) merged.completedAt = existing.completedAt;
  return merged;
}

function mergePayloadTextCompatible(existing, item) {
  const currentText = String(existing?.content || '');
  const nextText = String(item?.content || '');
  return !currentText || !nextText || currentText === nextText
    || currentText.startsWith(nextText) || nextText.startsWith(currentText);
}

function findLiveMergeIndex(merged, item) {
  if (!item || (item.role !== 'assistant' && item.role !== 'thinking')) return -1;
  for (let i = merged.length - 1; i >= 0; i -= 1) {
    const existing = merged[i];
    // A user turn closes the previous live merge window: identical text from a
    // new turn must not fold back into the previous answer.
    if (existing?.role === 'user') break;
    if (existing?.role !== item.role) continue;
    if (!sameOptional(existing.agentId, item.agentId)) continue;
    if (!sameOptional(existing.runId, item.runId)) continue;
    if (existing.id && item.id && existing.id !== item.id) continue;
    if (!mergePayloadTextCompatible(existing, item)) continue;
    return i;
  }
  return -1;
}

// Merge a server history snapshot into the current view without dropping a
// live tail. A snapshot can be taken between the run's terminal event and its
// conversation commit, while the WebUI already has the assistant delta. The
// persisted rows remain authoritative when present, but richer live content
// survives an older/partial snapshot.
export function mergeLoadedSessionMessages(loaded = [], current = []) {
  let merged = [...loaded];
  for (const item of current || []) {
    if (!item || !item.role) continue;
    const contentLength = messageContentLength(item);
    const hasLiveContent = contentLength > 0 || item.images?.length || item.attachments?.length || item.isError;
    if (item.id) {
      const index = merged.findIndex((candidate) => candidate?.id === item.id);
      if (index >= 0) {
        const existing = merged[index];
        if (contentLength >= messageContentLength(existing)
          || (item.attachments?.length || 0) > (existing.attachments?.length || 0)
          || (item.images?.length || 0) > (existing.images?.length || 0)) {
          merged[index] = mergeMessagePayload(existing, item);
        }
      } else if (hasLiveContent || item.role === 'user') {
        merged = upsertMessageInList(merged, item);
      }
      continue;
    }

    // Optimistic user messages and streaming thinking/assistant messages do
    // not have a durable id yet. Avoid duplicating them when the snapshot
    // already caught up, and prefer the richer live text when it only contains
    // a prefix. Thinking and answer entries merge independently so a persisted
    // entry split in history stays aligned with the live reasoning stream.
    const mergeIndex = findLiveMergeIndex(merged, item);
    if (mergeIndex >= 0) {
      const existing = merged[mergeIndex];
      if (contentLength >= messageContentLength(existing)
        || (item.attachments?.length || 0) > (existing.attachments?.length || 0)
        || (item.images?.length || 0) > (existing.images?.length || 0)) {
        merged[mergeIndex] = mergeMessagePayload(existing, item);
      }
      continue;
    }
    if (hasSameTurnMessage(merged, item)) continue;
    if (hasLiveContent || item.role === 'user') merged = [...merged, item];
  }
  return merged;
}

// Empty assistant entries are often persisted around tool-call boundaries.
// They are useful as a live streaming placeholder, but should not render as
// repeated "MothX / completed" rows after history replay.
export function shouldRenderAssistantMessage(message, index, total, busy) {
  if (message?.role !== 'assistant') return false;
  if (String(message.content || '').trim() || message.images?.length || message.attachments?.length || message.isError) return true;
  return Boolean(busy && index === total - 1);
}

function normalizeAttachments(items) {
  if (!Array.isArray(items)) return [];
  return items.filter((item) => item && typeof item === 'object').map((item) => ({
    kind: String(item.kind || 'attachment'),
    name: String(item.name || ''),
    url: String(item.url || ''),
    mediaType: String(item.mediaType || ''),
    providerRef: String(item.providerRef || '')
  })).filter((item) => item.url || item.providerRef || item.name);
}

// --- list upserts ---

function shallowEqualMessage(a, b) {
  if (a === b) return true;
  if (!a || !b) return false;
  const keys = Object.keys(a);
  if (keys.length !== Object.keys(b).length) return false;
  return keys.every((k) => {
    const va = a[k];
    const vb = b[k];
    if (va === vb) return true;
    // Object fields (images, plan, callView) are rebuilt on every replay;
    // compare them structurally so identical replays stay no-ops.
    if (va && vb && typeof va === 'object' && typeof vb === 'object') {
      return JSON.stringify(va) === JSON.stringify(vb);
    }
    return false;
  });
}

export function upsertMessageInList(list, next) {
  if (!next) return list;
  if (next.id) {
    const existing = list.findIndex((m) => m.id === next.id);
    if (existing >= 0) {
      const copy = [...list];
      copy[existing] = { ...copy[existing], ...next };
      return copy;
    }
  }
  if (next.role === 'toolCall' || next.role === 'plan') {
    const toolCallId = next.toolCallId || '';
    const existing = toolCallId ? list.findIndex((m) => m.toolCallId === toolCallId && (m.role === 'toolCall' || m.role === 'plan')) : -1;
    if (existing >= 0) {
      const copy = [...list];
      copy[existing] = { ...copy[existing], ...next };
      return copy;
    }
  }
  if (next.role === 'toolResult') {
    const toolCallId = next.toolCallId || '';
    const existing = toolCallId ? list.findIndex((m) => m.role === 'toolResult' && m.toolCallId === toolCallId) : -1;
    if (existing >= 0) {
      const copy = [...list];
      copy[existing] = { ...copy[existing], ...next };
      return copy;
    }
    const callIdx = toolCallId ? list.findIndex((m) => m.toolCallId === toolCallId && (m.role === 'toolCall' || m.role === 'plan')) : -1;
    if (callIdx >= 0) {
      return [...list.slice(0, callIdx + 1), next, ...list.slice(callIdx + 1)];
    }
  }
  return [...list, next];
}

// mergeOrInsertReplayMessage places a persisted (replay) message into the
// transcript in seq order, ahead of the live streaming tail (live messages
// carry no id/seq). When the live tail already holds the streaming copy of
// this message (same role, no id), the persisted version is merged into that
// copy instead of duplicating or reordering it.
function mergeOrInsertReplayMessage(view, next) {
  const seq = Number(next.seq || 0);
  let insertAt = view.messages.length;
  for (let i = 0; i < view.messages.length; i++) {
    const mSeq = Number(view.messages[i]?.seq || 0);
    if (mSeq === 0 || (seq > 0 && mSeq > seq)) {
      insertAt = i;
      break;
    }
  }
  for (let i = insertAt; i < view.messages.length; i++) {
    const candidate = view.messages[i];
    if (Number(candidate?.seq || 0) > 0) break;
    if (!candidate?.id && candidate?.role === next.role
      && sameOptional(candidate.agentId, next.agentId)
      && sameOptional(candidate.runId, next.runId)) {
      const merged = mergeMessagePayload(candidate, next);
      if (shallowEqualMessage(candidate, merged)) return view;
      const messages = [...view.messages];
      messages[i] = merged;
      return { ...view, messages };
    }
  }
  return { ...view, messages: [...view.messages.slice(0, insertAt), next, ...view.messages.slice(insertAt)] };
}

function upsertTranscriptToolCallInView(view, next) {
  const toolCallId = next.toolCallId || '';
  const idx = toolCallId ? view.messages.findIndex((m) => m.toolCallId === toolCallId && (m.role === 'toolCall' || m.role === 'plan')) : -1;
  if (idx >= 0) {
    const messages = [...view.messages];
    messages[idx] = { ...messages[idx], ...next };
    return { ...view, messages };
  }
  if (next.id && Number(next.seq || 0) > 0) return mergeOrInsertReplayMessage(view, next);
  let messages = view.messages;
  const last = messages[messages.length - 1];
  if (last?.role === 'assistant' && !last.content && !last.images?.length) {
    messages = messages.slice(0, -1);
  }
  return { ...view, messages: [...messages, next] };
}

function upsertTranscriptToolResultInView(view, next) {
  const toolCallId = next.toolCallId || '';
  const existing = toolCallId ? view.messages.findIndex((m) => m.role === 'toolResult' && m.toolCallId === toolCallId) : -1;
  if (existing >= 0) {
    const messages = [...view.messages];
    messages[existing] = { ...messages[existing], ...next };
    return { ...view, messages };
  }
  const callIdx = toolCallId ? view.messages.findIndex((m) => m.toolCallId === toolCallId && (m.role === 'toolCall' || m.role === 'plan')) : -1;
  if (callIdx >= 0) {
    return {
      ...view,
      messages: [
        ...view.messages.slice(0, callIdx + 1),
        next,
        ...view.messages.slice(callIdx + 1)
      ]
    };
  }
  if (next.id && Number(next.seq || 0) > 0) return mergeOrInsertReplayMessage(view, next);
  let messages = view.messages;
  const last = messages[messages.length - 1];
  if (last?.role === 'assistant' && !last.content && !last.images?.length) {
    messages = messages.slice(0, -1);
  }
  return { ...view, messages: [...messages, next] };
}

export function upsertTranscriptMessageInView(view, next, options = {}) {
  if (!next) return view;
  if (options.advanceCursor !== false) view = bumpCursorFromSeq(view, 'entrySeq', next.seq);
  if (next.id) {
    const existing = view.messages.findIndex((m) => m.id === next.id);
    if (existing >= 0) {
      const merged = mergeMessagePayload(view.messages[existing], next);
      // Replay dedupe: identical merges keep the view untouched so callers
      // can skip rendering and scrolling for replayed history.
      if (shallowEqualMessage(view.messages[existing], merged)) return view;
      const messages = [...view.messages];
      messages[existing] = merged;
      return { ...view, messages };
    }
  }
  if (next.role === 'toolResult') {
    return upsertTranscriptToolResultInView(view, next);
  }
  if (next.role === 'toolCall' || next.role === 'plan') {
    return upsertTranscriptToolCallInView(view, next);
  }
  // Persisted replay messages merge into (or insert ahead of) the live
  // streaming tail; live messages append at the end.
  if (next.id && Number(next.seq || 0) > 0) return mergeOrInsertReplayMessage(view, next);
  return { ...view, messages: [...view.messages, next] };
}

function appendStreamDelta(messages, role, delta, meta = {}) {
  if (!delta) return messages;
  const runId = String(meta.runId || '').trim();
  const agentId = String(meta.agentId || '').trim();
  const messageId = String(meta.messageId || '').trim();
  let next = [...messages];
  let last = next[next.length - 1];
  if (role === 'thinking' && isBlankAssistantPlaceholder(last) && sameOptional(last.runId, runId)) {
    next.pop();
    last = next[next.length - 1];
  }
  const sameRun = !runId || !last?.runId || last.runId === runId;
  const sameMessage = !messageId || !last?.id || last.id === messageId;
  if (last?.role === role
    && sameRun
    && sameMessage
    && sameOptional(last.agentId, agentId)) {
    next[next.length - 1] = {
      ...last,
      content: `${last.content || ''}${delta}`,
      ...(runId && !last.runId ? { runId } : {}),
      ...(agentId && !last.agentId ? { agentId } : {}),
      ...(messageId && !last.id ? { id: messageId } : {})
    };
    return next;
  }
  next.push({
    role,
    content: delta,
    ...(messageId ? { id: messageId } : {}),
    ...(runId ? { runId } : {}),
    ...(agentId ? { agentId } : {}),
    ...(meta.timestamp ? { startedAt: meta.timestamp } : {}),
    streamKey: `${role}:${runId}:${agentId}:${meta.timestamp || ''}:${next.length}`
  });
  return next;
}

export function appendAssistantDeltaToView(view, delta, meta = {}) {
  if (!delta) return view;
  return { ...view, messages: appendStreamDelta(view.messages, 'assistant', delta, meta) };
}

export function appendThinkingDeltaToView(view, delta, meta = {}) {
  if (!delta) return view;
  return { ...view, messages: appendStreamDelta(view.messages, 'thinking', delta, meta) };
}

export function closeThinkingInView(view, timestamp = '') {
  // Only the still-open reasoning tail can be closed. Scanning the whole
  // transcript on every token would rewrite already-finished segments and is
  // needlessly expensive during a long streaming run.
  const messages = view.messages;
  const last = messages[messages.length - 1];
  if (last?.role !== 'thinking' || last.completedAt) return view;
  const completedAt = String(timestamp || '');
  if (!completedAt) return view;
  const next = [...messages];
  next[next.length - 1] = { ...last, completedAt };
  return { ...view, messages: next };
}

// --- sub-agents ---

export function subAgentStatusFromToolStatus(status, isError = false) {
  const s = String(status || '').toLowerCase();
  if (isError || s === 'error' || s === 'failed') return 'error';
  if (s === 'done' || s === 'completed' || s === 'complete') return 'done';
  if (s === 'destroyed') return 'destroyed';
  if (s === 'message_sent' || s === 'running' || s === 'ready') return 'running';
  return s || 'running';
}

export function ensureSubAgentInList(subAgents = [], agentID, patch = {}) {
  if (!agentID) return subAgents;
  const idx = subAgents.findIndex((item) => item.id === agentID);
  const now = new Date().toISOString();
  if (idx >= 0) {
    const copy = [...subAgents];
    copy[idx] = { ...copy[idx], updatedAt: now, ...patch };
    return copy;
  }
  return [...subAgents, {
    id: agentID,
    status: patch.status || 'running',
    active: true,
    messageCount: 0,
    startedAt: now,
    updatedAt: now,
    ...patch
  }];
}

function reduceSubAgentTranscriptMessage(view, message, type, tr) {
  const agentID = message?.agentId || '';
  if (!agentID) return view;
  let subAgents = ensureSubAgentInList(view.subAgents, agentID, { status: 'running' });
  const current = view.subAgentTranscripts[agentID] || [];
  if (type === 'assistant_delta' || type === 'thinking_delta') {
    const delta = message.content || '';
    if (!delta) return { ...view, subAgents };
    const role = type === 'thinking_delta' ? 'thinking' : 'assistant';
    const next = appendStreamDelta(current, role, delta, { agentId: agentID, runId: message.runId || '' });
    subAgents = ensureSubAgentInList(subAgents, agentID, { status: 'running', messageCount: next.length });
    return { ...view, subAgents, subAgentTranscripts: { ...view.subAgentTranscripts, [agentID]: next } };
  }
  const normalized = normalizeSessionMessages(message, tr).map((item) => ({
    ...item,
    ...(agentID && !item.agentId ? { agentId: agentID } : {})
  }));
  if (!normalized.length) return { ...view, subAgents };
  let next = current;
  for (const item of normalized) next = upsertMessageInList(next, item);
  subAgents = ensureSubAgentInList(subAgents, agentID, { status: 'running', messageCount: next.length });
  return { ...view, subAgents, subAgentTranscripts: { ...view.subAgentTranscripts, [agentID]: next } };
}

function reduceSubAgentStatus(view, agentID, status, summary = '') {
  if (!agentID) return view;
  const state = subAgentStatusFromToolStatus(status, status === 'error' || status === 'failed');
  const subAgents = ensureSubAgentInList(view.subAgents, agentID, {
    status: state,
    error: state === 'error' ? summary : ''
  });
  const current = view.subAgentTranscripts[agentID] || [];
  const next = upsertMessageInList(current, {
    id: `status:${agentID}:${state}:${summary}`,
    role: 'status',
    agentId: agentID,
    content: state,
    summary,
    isError: state === 'error'
  });
  return { ...view, subAgents, subAgentTranscripts: { ...view.subAgentTranscripts, [agentID]: next } };
}

function reduceSubAgentToolResultSummary(view, message) {
  if (!message || !isSubAgentTool(message.toolName)) return view;
  const result = parseSubAgentResult(message.content || message.summary || '');
  if (!result) return view;
  const handle = stringFrom(result.handle || result.id || result.agent_id || result.agentId);
  if (!handle) return view;
  const status = subAgentStatusFromToolStatus(result.status, message.isError);
  const patch = {
    status,
    lastResponse: stringFrom(result.result || result.last_response || result.partial_result || ''),
    error: stringFrom(result.error || '')
  };
  const messageCount = Number(result.message_count || 0);
  if (Number.isFinite(messageCount) && messageCount > 0) patch.messageCount = messageCount;
  return { ...view, subAgents: ensureSubAgentInList(view.subAgents, handle, patch) };
}

function reduceSubAgentToolStatus(view, item, tr) {
  const agentID = item?.agentId || '';
  if (!agentID) return view;
  let next = {
    ...view,
    subAgents: ensureSubAgentInList(view.subAgents, agentID, { status: subAgentStatusFromToolStatus(item.status, item.isError) })
  };
  if (item.status === 'running') {
    next = reduceSubAgentTranscriptMessage(next, {
      role: 'toolCall',
      agentId: agentID,
      toolCallId: item.toolCallId || '',
      toolName: item.tool,
      arguments: item.args
    }, 'message', tr);
  } else {
    next = reduceSubAgentTranscriptMessage(next, {
      role: 'toolResult',
      agentId: agentID,
      toolCallId: item.toolCallId || '',
      toolName: item.tool,
      summary: item.summary || (item.status === 'failed' ? tr('chat.tool.failed') : tr('chat.tool.completed')),
      isError: item.isError || item.status === 'failed',
      hasDetail: false
    }, 'message', tr);
  }
  return next;
}

// --- stream event reducers ---

// reduceTranscriptEvent applies a "transcript" stream frame (assistant_delta,
// message, subagent_status) to the view.
export function reduceTranscriptEvent(view, item, tr = (k) => k) {
  const effects = { scroll: true, forceScroll: false, subAgentRefresh: false, subAgentTranscriptAgent: '' };
  // Multiple transcript projections can share one persisted entry sequence.
  // Acknowledge the entry only after the last projection (no moreForSeq flag),
  // otherwise a disconnect would replay from the last frame with its earlier
  // tool projections omitted.
  const advanceEntrySeq = item?.moreForSeq !== true;
  const advanceEntryCursor = (next) => {
    const seq = Number(item?.message?.seq || 0);
    return advanceEntrySeq && seq > 0 ? bumpCursorFromSeq(next, 'entrySeq', seq) : next;
  };
	if (item?.type === 'hosted_item' && item.hostedItem) {
		const incoming = { ...item.hostedItem };
		const existing = view.hostedItems || [];
		const index = incoming.id ? existing.findIndex((entry) => entry.id === incoming.id) : -1;
		const hostedItems = [...existing];
		if (index >= 0) hostedItems[index] = { ...hostedItems[index], ...incoming };
		else hostedItems.push(incoming);
		return { view: { ...view, hostedItems: hostedItems.slice(-24) }, effects };
	}
  const message = item?.message;
  if (!message) return { view, effects: {} };
  if (message.agentId) {
    effects.subAgentTranscriptAgent = message.agentId;
    if (item.type === 'subagent_status') {
      effects.subAgentRefresh = true;
      return { view: reduceSubAgentStatus(view, message.agentId, message.content, message.summary || ''), effects };
    }
    return { view: reduceSubAgentTranscriptMessage(view, message, item.type, tr), effects };
  }
  if (item.type === 'attachments') {
    const next = mergeAssistantAttachments(view, message.attachments);
    return { view: advanceEntryCursor(next), effects };
  }
  if (item.type === 'thinking_delta') {
    const next = appendThinkingDeltaToView(view, message.content || '', {
      runId: item.runId || message.runId || '',
      agentId: message.agentId || '',
      messageId: message.id || '',
      timestamp: item.timestamp || ''
    });
    return { view: next, effects };
  }
  if (item.type === 'assistant_delta') {
    const next = closeThinkingInView(view, item.timestamp || '');
    return {
      view: appendAssistantDeltaToView(next, message.content || '', {
        runId: item.runId || message.runId || '',
        agentId: message.agentId || '',
        messageId: message.id || '',
        timestamp: item.timestamp || ''
      }),
      effects
    };
  }
  if (item.type === 'message') {
    if (message.role === 'user') {
      view = clearTransientStreamErrors(view);
    }
    let next = view;
    if (message.role === 'toolResult') {
      next = reduceSubAgentToolResultSummary(next, message);
      effects.subAgentRefresh = true;
    } else if (message.role === 'toolCall' && isSubAgentTool(message.toolName)) {
      effects.subAgentRefresh = true;
    }
    const normalized = normalizeSessionMessages(message, tr).map((entry) => ({
      ...entry,
      ...(item.runId && !entry.runId ? { runId: item.runId } : {})
    }));
    for (const entry of normalized) {
      // The entry cursor advances once for the projection below; bumping inside
      // each normalized segment would re-apply the same shared entry seq.
      next = upsertTranscriptMessageInView(next, entry, { advanceCursor: false });
      if (entry.role === 'assistant' && entry.isError && entry.content) {
        effects.forceScroll = true;
      }
    }
    // A final projection may carry no displayable content (for example a
    // filtered tool-only projection). It still acknowledges the entry.
    return { view: advanceEntryCursor(next), effects };
  }
  return { view, effects: {} };
}

function mergeAssistantAttachments(view, items) {
  const attachments = normalizeAttachments(items);
  if (attachments.length === 0) return view;
  const index = [...view.messages].map((message) => message?.role).lastIndexOf('assistant');
  if (index < 0) {
    return { ...view, messages: [...view.messages, { role: 'assistant', content: '', attachments }] };
  }
  const messages = [...view.messages];
  const existing = messages[index]?.attachments || [];
  const seen = new Set(existing.map((item) => `${item.kind}\u0000${item.url}\u0000${item.providerRef}`));
  messages[index] = {
    ...messages[index],
    attachments: [...existing, ...attachments.filter((item) => {
      const key = `${item.kind}\u0000${item.url}\u0000${item.providerRef}`;
      if (seen.has(key)) return false;
      seen.add(key);
      return true;
    })]
  };
  return { ...view, messages };
}

// reduceToolStatusEvent applies a "tool_event" stream frame to the view.
export function reduceToolStatusEvent(view, item, tr = (k) => k) {
  const effects = { scroll: true, forceScroll: false, subAgentRefresh: false, subAgentTranscriptAgent: item?.agentId || '' };
  let next = { ...view, toolEvents: [...view.toolEvents.slice(-49), { type: 'tool', ...item }] };
  if (item?.agentId) {
    return { view: reduceSubAgentToolStatus(next, item, tr), effects };
  }
  next = closeThinkingInView(next, item?.timestamp || '');
  if (!item?.tool || !item?.status) return { view: next, effects };
  if (item.status === 'running') {
    const normalized = normalizeSessionMessage({
      role: 'toolCall',
      agentId: item.agentId || '',
      toolCallId: item.toolCallId || '',
      toolName: item.tool,
      arguments: item.args
    }, tr);
    return { view: upsertTranscriptMessageInView(next, normalized), effects };
  }
  if (item.status === 'completed' || item.status === 'failed') {
    if (isSubAgentTool(item.tool)) {
      next = reduceSubAgentToolResultSummary(next, {
        toolName: item.tool,
        summary: item.summary || '',
        isError: item.isError || item.status === 'failed'
      });
      effects.subAgentRefresh = true;
    }
    if (item.tool === 'plan' && item.status !== 'failed' && !item.isError) {
      return { view: next, effects };
    }
    const normalized = normalizeSessionMessage({
      role: 'toolResult',
      agentId: item.agentId || '',
      toolCallId: item.toolCallId || '',
      toolName: item.tool,
      summary: item.summary || (item.status === 'failed' ? tr('chat.tool.failed') : tr('chat.tool.completed')),
      isError: item.isError || item.status === 'failed',
      hasDetail: Boolean(item.hasDetail && item.toolCallId)
    }, tr);
    return { view: upsertTranscriptMessageInView(next, normalized), effects };
  }
  return { view: next, effects };
}

// reduceRunSubmission records the accepted Run identity before its first event
// arrives. This makes a submit retry/reconcile safe even when the WebSocket is
// briefly behind the HTTP response.
export function reduceRunSubmission(view, submission = {}) {
  const runId = runIDFrom(submission) || view.currentRunId || '';
  const intentId = intentIDFrom(submission) || view.intentId || '';
  const attempt = positiveNumber(submission.attempt) || view.attempt || 0;
  return clearTransientStreamErrors({
    ...view,
    currentRunId: runId,
    intentId,
    attempt,
    retry: null,
    lastError: null,
    streamCompleted: false
  });
}

// reduceRunEvent upserts a run lifecycle event and bumps the run cursor.
export function reduceRunEvent(view, event) {
  if (!event) return view;
  const runId = runIDFrom(event);
  const intentId = intentIDFrom(event);
  const eventID = event.id || syntheticRunEventID(event, runId);
  if (!eventID) return view;
  const normalizedEvent = event.id === eventID ? event : { ...event, id: eventID };
  const eventType = String(normalizedEvent.eventType || normalizedEvent.event || '').toLowerCase();
  const retry = retryInfoFromEvent(normalizedEvent, runId, intentId);
  const error = errorInfoFromEvent(normalizedEvent, runId, intentId);
  const eventSeq = positiveNumber(normalizedEvent.seq);
  const staleForCurrentRun = eventSeq > 0
    && eventSeq < positiveNumber(view.cursor?.runSeq)
    && Boolean(runId)
    && runId !== view.currentRunId;
  let streamCompleted = view.streamCompleted;
  if (!staleForCurrentRun && (eventType === 'started' || eventType === 'run_retrying' || eventType === 'retrying' || normalizedEvent.status === 'running' || retry)) streamCompleted = false;
  const idx = view.runEvents.findIndex((item) => item.id === eventID);
  const runEvents = idx >= 0
    ? view.runEvents.map((item, i) => (i === idx ? { ...item, ...normalizedEvent } : item))
    : [...view.runEvents, normalizedEvent];
  let next = {
    ...view,
    runEvents,
    streamCompleted,
    ...(!staleForCurrentRun && runId ? { currentRunId: runId } : {}),
    ...(!staleForCurrentRun && intentId ? { intentId } : {}),
    ...(!staleForCurrentRun && positiveNumber(normalizedEvent.attempt || normalizedEvent.data?.attempt || retry?.attempt)
      ? { attempt: positiveNumber(normalizedEvent.attempt || normalizedEvent.data?.attempt || retry?.attempt) }
      : {})
  };
  if (eventType === 'hosted_item' && normalizedEvent.data?.hostedItem) {
    const incoming = { ...normalizedEvent.data.hostedItem };
    const existing = view.hostedItems || [];
    const itemIndex = incoming.id ? existing.findIndex((item) => item.id === incoming.id) : -1;
    const hostedItems = [...existing];
    if (itemIndex >= 0) hostedItems[itemIndex] = { ...hostedItems[itemIndex], ...incoming };
    else hostedItems.push(incoming);
    next = { ...next, hostedItems: hostedItems.slice(-24) };
  }
  next = bumpCursorFromSeq(next, 'runSeq', normalizedEvent.seq);
  if (staleForCurrentRun) return next;
  if (retry) {
    return clearTransientStreamErrors({ ...next, retry, lastError: null });
  }
  if (isActiveRunEvent(eventType, normalizedEvent.status)) {
    return clearTransientStreamErrors({ ...next, retry: null, lastError: null });
  }
  if (isCompletedRunEvent(eventType, normalizedEvent.status)) {
    next = closeThinkingInView(next, normalizedEvent.timestamp || '');
    return clearTransientStreamErrors({ ...next, retry: null, lastError: null });
  }
  if (isFailedRunEvent(eventType, normalizedEvent.status) && error) {
    next = closeThinkingInView(next, normalizedEvent.timestamp || '');
    return { ...next, retry: null, lastError: error };
  }
  return next;
}

// reduceCapabilityEvent upserts a capability change event.
export function reduceCapabilityEvent(view, event) {
  if (!event?.id) return view;
  const idx = view.capabilityEvents.findIndex((item) => item.id === event.id);
  const capabilityEvents = idx >= 0
    ? view.capabilityEvents.map((item, i) => (i === idx ? { ...item, ...event } : item))
    : [...view.capabilityEvents, event];
  const next = { ...view, capabilityEvents };
  return bumpCursorFromSeq(next, 'capabilitySeq', event.seq);
}

// reduceRuntimeSnapshot replaces the runtime snapshot.
export function reduceRuntimeSnapshot(view, snapshot) {
  return { ...view, runtime: snapshot };
}

// reduceStreamDone marks the stream as completed.
export function reduceStreamDone(view, timestamp = '') {
  return { ...closeThinkingInView(view, timestamp), streamCompleted: true };
}

// reduceStreamError projects one Runtime ErrorInfo as a transient error card.
// It replaces an existing transient card instead of appending another one when
// WS/SSE/replay deliver the same terminal failure through multiple paths.
export function reduceStreamError(view, message, tr = (k) => k, context = {}) {
  const effects = { scroll: true, forceScroll: true };
  const initialError = normalizeErrorInfo(message);
  const runId = stringValue(
    Object.prototype.hasOwnProperty.call(context, 'runId')
      ? context.runId
      : initialError?.runId || view.currentRunId || ''
  );
  const intentId = stringValue(
    Object.prototype.hasOwnProperty.call(context, 'intentId')
      ? context.intentId
      : initialError?.intentId || view.intentId || ''
  );
  const error = initialError
    ? { ...initialError, ...(runId ? { runId } : {}), ...(intentId ? { intentId } : {}) }
    : null;
  const text = errorDisplayMessage(error || message, tr, '').trim();
  if (!text) return { view, effects: {} };
  const content = `**${tr('chat.taskFailed')}**\n\n${text}`;
  const messages = view.messages.filter((item) => !item?.transientError);
  const last = messages[messages.length - 1];
  const card = {
    content,
    isError: true,
    transientError: true,
    error,
    runId,
    intentId,
    retryable: canRetryError(error)
  };
  if (last?.role === 'assistant' && !last.content && !last.images?.length) {
    messages[messages.length - 1] = { ...last, ...card };
  } else if (!last?.content?.includes(text)) {
    messages.push({ role: 'assistant', ...card });
  }
  return {
    view: {
      ...view,
      messages,
      ...(runId ? { currentRunId: runId } : {}),
      ...(intentId ? { intentId } : {}),
      retry: null,
      lastError: error || { message: text, runId, intentId }
    },
    effects
  };
}

function runIDFrom(value = {}) {
  const error = value?.data?.errorInfo || value?.data?.error || value?.errorInfo || value?.error;
  const retry = value?.data?.retry || value?.retry;
  return stringValue(value?.runId || value?.runID || value?.data?.runId || error?.runId || error?.runID || retry?.runId || retry?.runID);
}

function intentIDFrom(value = {}) {
  const error = value?.data?.errorInfo || value?.data?.error || value?.errorInfo || value?.error;
  const retry = value?.data?.retry || value?.retry;
  return stringValue(value?.intentId || value?.intentID || value?.data?.intentId || error?.intentId || error?.intentID || retry?.intentId || retry?.intentID);
}

function retryInfoFromEvent(event, runId, intentId) {
  const eventType = String(event?.eventType || event?.event || '').toLowerCase();
  const candidate = event?.data?.retry || event?.retry || (eventType === 'run_retrying' || eventType === 'retrying' ? event?.data : null);
  const retry = normalizeRetryInfo(candidate);
  if (!retry) return null;
  return { ...retry, ...(runId ? { runId } : {}), ...(intentId ? { intentId } : {}) };
}

function errorInfoFromEvent(event, runId, intentId) {
  const error = normalizeErrorInfo(event?.data?.errorInfo || event?.data?.error || event?.errorInfo || event?.error);
  if (!error) return null;
  return { ...error, ...(runId ? { runId } : {}), ...(intentId ? { intentId } : {}) };
}

function syntheticRunEventID(event, runId) {
  const seq = positiveNumber(event?.seq);
  if (seq) return `run-${runId || 'unknown'}-${seq}`;
  const eventType = String(event?.eventType || event?.event || '').trim();
  return runId && eventType ? `run-${runId}-${eventType}-${event?.timestamp || 'live'}` : '';
}

function isActiveRunEvent(eventType, status) {
  return eventType === 'started' || status === 'queued' || status === 'running' || status === 'cancelling' || status === 'terminalizing';
}

function isCompletedRunEvent(eventType, status) {
  return (eventType === 'finished' || eventType === 'completed') && status === 'completed';
}

function isFailedRunEvent(eventType, status) {
  return eventType === 'failed' || eventType === 'canceled' || eventType === 'cancelled' || ['failed', 'cancelled', 'canceled', 'timed_out', 'incomplete'].includes(status);
}

function positiveNumber(value) {
  const number = Number(value);
  return Number.isFinite(number) && number > 0 ? number : 0;
}

function stringValue(value) {
  return value === undefined || value === null ? '' : String(value).trim();
}

function clearTransientStreamErrors(view) {
  if (!view?.messages?.some((item) => item?.transientError)) return view;
  return { ...view, messages: view.messages.filter((item) => !item?.transientError) };
}

export function reduceQuestionRequest(view, item) {
  if (!item?.questionId) return { view, applies: false };
  const runtime = {
    ...(view.runtime || {}),
    pendingQuestions: [
      ...((view.runtime?.pendingQuestions || []).filter((question) => question?.questionId !== item.questionId)),
      item
    ]
  };
  return { view: { ...view, runtime }, applies: true };
}

export function reduceQuestionResolved(view, item) {
  if (!item?.questionId) return view;
  const runtime = view.runtime
    ? { ...view.runtime, pendingQuestions: (view.runtime.pendingQuestions || []).filter((question) => question?.questionId !== item.questionId) }
    : view.runtime;
  return { ...view, runtime };
}


export function reduceApprovalRequest(view, item, sessionID) {
  const ownership = approvalRequestOwnership(sessionID, item);
  if (!ownership.belongs) return { view, applies: false };
  return { view: { ...view, runtime: applyApprovalRequestToRuntime(view.runtime, sessionID, item) }, applies: true };
}

// reduceApprovalResolved removes a resolved approval from the runtime snapshot.
export function reduceApprovalResolved(view, item) {
  const runtime = view.runtime
    ? { ...view.runtime, pendingApprovals: (view.runtime?.pendingApprovals || []).filter((approval) => approval.approvalId !== item.approvalId) }
    : view.runtime;
  return { ...view, runtime };
}

// canForkAssistantMessage reports whether the assistant turn at index can be
// forked without orphaning tool calls or a following assistant turn.
export function canForkAssistantMessage(messages = [], index = -1, busy = false) {
  const message = messages[index];
  if (busy || !message || message.role !== 'assistant' || message.isError || !message.content || !Number.isInteger(message.seq) || message.seq <= 0) return false;
  for (let i = index + 1; i < messages.length; i += 1) {
    const next = messages[i];
    if (next?.role === 'toolCall' || next?.role === 'toolResult' || next?.role === 'plan') return false;
    if (next?.role === 'assistant') return false;
    if (next?.role === 'user') break;
  }
  return true;
}

// normalizeToolResultDetail projects a persisted tool result into the bounded
// render shapes used by the transcript.
export function normalizeToolResultDetail(detail) {
  if (!detail) return { content: '', images: [] };
  const images = [];
  for (const block of detail.contents || []) {
    if (block.type !== 'image' || !block.image?.data || !block.image?.mimeType) continue;
    images.push({
      name: block.image.mimeType,
      type: block.image.mimeType,
      size: block.image.bytes || block.image.originalBytes || 0,
      dataUrl: `data:${block.image.mimeType};base64,${block.image.data}`
    });
  }
  const content = detail.content || textFromContents(detail.contents);
  return {
    toolName: detail.toolName || '',
    kind: toolResultKind(detail.toolName, content),
    content,
    images,
    readLines: parseReadResult(content),
    lsEntries: parseLsResult(content),
    grepMatches: parseGrepResult(content),
    bashResult: parseBashResult(content),
    browserResult: parseBrowserResult(content),
    subAgentResult: parseSubAgentResult(content),
    workflowLintResult: parseWorkflowLintResult(content)
  };
}
