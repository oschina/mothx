// System notifications for completed tasks. The user preference is the shared
// settings.json taskNotifications flag (default enabled); browser permission
// is requested only from a user gesture.

import { get } from 'svelte/store';
import { settings, sessions } from './stores.js';
import { t } from './preferences.js';

const MAX_REMEMBERED = 200;
const TASK_NOTIFICATION_ICON = '/mothx-small.png';
const armedRuns = new Map(); // sessionId -> runId ('' means armed without a run id)
const lastNotified = new Map(); // sessionId -> { runId, status }

export function resetTaskNotifications() {
	armedRuns.clear();
	lastNotified.clear();
}

function parseSettings(raw) {
	if (raw && typeof raw === 'object') return raw;
	if (typeof raw !== 'string' || !raw.trim()) return null;
	try {
		return JSON.parse(raw);
	} catch {
		return null;
	}
}

export function taskNotificationsEnabled(raw = get(settings)) {
	const config = parseSettings(raw);
	if (!config || typeof config !== 'object') return true;
	return config.taskNotifications !== false;
}

export function normalizeTaskNotificationStatus(status) {
	const value = String(status || '').trim().toLowerCase();
	switch (value) {
		case 'completed':
		case 'complete':
		case 'success':
		case 'end_turn':
		case 'end-turn':
			return 'completed';
		case 'failed':
		case 'failure':
		case 'error':
		case 'timed_out':
		case 'timed-out':
		case 'expired':
		case 'abandoned':
			return 'failed';
		case 'incomplete':
		case 'max_tokens':
		case 'max-tokens':
		case 'length':
		case 'max_output_tokens':
		case 'max-output-tokens':
		case 'refusal':
			return 'incomplete';
		default:
			return '';
	}
}

function isActiveTaskStatus(status) {
	return ['starting', 'queued', 'running', 'retrying', 'waiting_for_approval', 'waiting_for_question', 'cancelling', 'terminalizing'].includes(
		String(status || '').trim().toLowerCase()
	);
}

export function requestTaskNotificationPermission() {
	if (!taskNotificationsEnabled()) return;
	const NotificationCtor = globalThis.Notification;
	if (typeof NotificationCtor !== 'function' || NotificationCtor.permission !== 'default') return;
	try {
		const pending = NotificationCtor.requestPermission?.();
		if (pending && typeof pending.catch === 'function') pending.catch(() => {});
	} catch {
		// Permission prompts are best-effort and may be blocked outside a user gesture.
	}
}

// armTaskNotification starts a fresh completion cycle for a run once the page
// knows its run id (from an accepted submission or a live runtime snapshot).
// Replayed historical run events never pass through this path, so opening a
// session cannot notify for old completions.
export function armTaskNotification(sessionId, runId = '') {
	if (!sessionId) return;
	const nextRunId = String(runId || '').trim();
	const currentRunId = armedRuns.get(sessionId) || '';
	const next = nextRunId || currentRunId;
	if (!currentRunId || (nextRunId && currentRunId !== nextRunId)) {
		lastNotified.delete(sessionId);
	}
	armedRuns.set(sessionId, next);
}

export function observeTaskRuntimeSnapshot(sessionId, snapshot) {
	if (!sessionId || !snapshot) return;
	const execution = snapshot.execution;
	const activeRun = execution?.activeRun || snapshot.activeRun || null;
	const activeRunId = String(activeRun?.runId || '').trim();
	const running = execution
		? Boolean(execution.running || execution.busy)
		: isActiveTaskStatus(activeRun?.status);
	if (running && activeRunId) {
		armTaskNotification(sessionId, activeRunId);
	}
}

export function completeTaskNotification(sessionId, status, runId = '') {
	if (!sessionId || !armedRuns.has(sessionId)) return false;
	const armedRunId = armedRuns.get(sessionId) || '';
	const completedRunId = String(runId || '').trim();
	if (armedRunId && completedRunId && armedRunId !== completedRunId) return false;
	armedRuns.delete(sessionId);
	const normalized = normalizeTaskNotificationStatus(status);
	if (!normalized) return false;
	return deliverTaskNotification(sessionId, normalized, completedRunId || armedRunId);
}

export function handleTaskRunEvent(sessionId, event) {
	if (!sessionId || !event) return false;
	const eventType = String(event.eventType || event.event || '').trim().toLowerCase();
	const status = String(event.status || '').trim().toLowerCase();
	const runId = String(event.runId || event.data?.runId || '').trim();
	const active = eventType === 'started' || eventType === 'run_retrying' || eventType === 'retrying'
		|| isActiveTaskStatus(status);
	if (active) {
		const currentRunId = armedRuns.get(sessionId);
		if (currentRunId !== undefined && runId && currentRunId && currentRunId !== runId) {
			armTaskNotification(sessionId, runId);
		}
		return false;
	}
	const terminal = eventType === 'finished' || eventType === 'completed' || eventType === 'failed'
		|| eventType === 'canceled' || eventType === 'cancelled' || eventType === 'incomplete'
		|| eventType === 'timed_out'
		|| ['completed', 'failed', 'canceled', 'cancelled', 'incomplete', 'timed_out', 'expired'].includes(status);
	if (!terminal) return false;
	return completeTaskNotification(sessionId, status || eventType, runId);
}

function taskNotificationTitleKey(status) {
	switch (status) {
		case 'completed':
			return 'notifications.taskCompleted';
		case 'failed':
			return 'notifications.taskFailed';
		default:
			return 'notifications.taskIncomplete';
	}
}

function taskNotificationSessionTitle(sessionId) {
	const list = get(sessions) || [];
	const found = list.find((item) => item?.id === sessionId);
	const title = String(found?.title || found?.preview || '').trim();
	return title || 'MothX';
}

function trimRemembered() {
	while (lastNotified.size > MAX_REMEMBERED) {
		const oldest = lastNotified.keys().next().value;
		if (oldest === undefined) break;
		lastNotified.delete(oldest);
	}
}

function deliverTaskNotification(sessionId, status, runId) {
	const previous = lastNotified.get(sessionId);
	if (previous && previous.status === status && (previous.runId === runId || !previous.runId || !runId)) {
		return false;
	}
	if (!taskNotificationsEnabled()) return false;
	const NotificationCtor = globalThis.Notification;
	if (typeof NotificationCtor !== 'function') return false;
	if (NotificationCtor.permission === 'default') {
		requestTaskNotificationPermission();
		return false;
	}
	if (NotificationCtor.permission !== 'granted') return false;

	lastNotified.delete(sessionId);
	lastNotified.set(sessionId, { runId, status });
	trimRemembered();
	const translate = get(t);
	const note = new NotificationCtor(taskNotificationSessionTitle(sessionId), {
		body: translate(taskNotificationTitleKey(status)),
		icon: TASK_NOTIFICATION_ICON,
		badge: TASK_NOTIFICATION_ICON,
		tag: `mothx-task:${sessionId}`,
		renotify: false
	});
	note.onclick = () => {
		try {
			globalThis.window?.focus?.();
		} catch {
			// Focusing an unfocused or closed window is best-effort.
		}
		if (typeof window !== 'undefined') {
			window.location.hash = `#/chat?session=${encodeURIComponent(sessionId)}`;
		}
		try {
			note.close?.();
		} catch {
			// Closing is best-effort.
		}
	};
	return true;
}
