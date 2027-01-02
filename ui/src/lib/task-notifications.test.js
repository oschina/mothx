import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';
import { get } from 'svelte/store';
import { runEvents, settings, sessions } from './stores.js';
import { sessionRunStates } from './session-runs.js';
import { language } from './preferences.js';
import { resetSessionStreamCursor, startSessionStreamDispatcher, stopSessionStreamDispatcher } from './session-stream.js';
import {
	armTaskNotification,
	completeTaskNotification,
	handleTaskRunEvent,
	normalizeTaskNotificationStatus,
	observeTaskRuntimeSnapshot,
	resetTaskNotifications,
	taskNotificationsEnabled
} from './task-notifications.js';

function fakeNotification(permission = 'granted') {
	const created = [];
	const requested = [];
	class FakeNotification {
		static permission = permission;
		static requestPermission = () => {
			requested.push(true);
			return Promise.resolve('granted');
		};
		constructor(title, options) {
			this.title = title;
			this.options = options;
			this.closed = false;
			created.push(this);
		}
		close() {
			this.closed = true;
		}
	}
	const previous = globalThis.Notification;
	globalThis.Notification = FakeNotification;
	return {
		created,
		requested,
		restore() {
			if (previous === undefined) delete globalThis.Notification;
			else globalThis.Notification = previous;
		}
	};
}

function resetStores() {
	settings.set(JSON.stringify({}));
	sessions.set([{ id: 's1', title: 'Fix build' }]);
	language.set('en');
	resetTaskNotifications();
}

test('task notification settings are exposed in both locales', async () => {
	const appSettings = await readFile(new URL('../views/settings/AppSettings.svelte', import.meta.url), 'utf8');
	const preferences = await readFile(new URL('./preferences.js', import.meta.url), 'utf8');
	for (const key of [
		'settings.app.taskNotifications',
		'settings.app.taskNotificationsHint',
		'notifications.taskCompleted',
		'notifications.taskFailed',
		'notifications.taskIncomplete'
	]) {
		const occurrences = preferences.split(`'${key}'`).length - 1;
		assert.equal(occurrences, 2, `${key} must be defined in both dictionaries`);
	}
	assert.match(appSettings, /cfg\.taskNotifications !== false/, 'missing settings must decode as enabled');
	assert.match(appSettings, /patch\[key\] = Boolean\(form\.defaults\.taskNotifications\)/, 'the switch must persist explicitly');
	assert.match(appSettings, /bind:checked=\{form\.defaults\.taskNotifications\}/, 'the settings view needs the switch');
});

test('task notifications default on and honor explicit false', () => {
	assert.equal(taskNotificationsEnabled('{}'), true);
	assert.equal(taskNotificationsEnabled(''), true);
	assert.equal(taskNotificationsEnabled('not json'), true);
	assert.equal(taskNotificationsEnabled('{"taskNotifications":true}'), true);
	assert.equal(taskNotificationsEnabled('{"taskNotifications":false}'), false);
});

test('status mapping distinguishes completion, failure, incomplete and cancellation', () => {
	assert.equal(normalizeTaskNotificationStatus('completed'), 'completed');
	assert.equal(normalizeTaskNotificationStatus('success'), 'completed');
	assert.equal(normalizeTaskNotificationStatus('end_turn'), 'completed');
	assert.equal(normalizeTaskNotificationStatus('failed'), 'failed');
	assert.equal(normalizeTaskNotificationStatus('timed_out'), 'failed');
	assert.equal(normalizeTaskNotificationStatus('incomplete'), 'incomplete');
	assert.equal(normalizeTaskNotificationStatus('max_tokens'), 'incomplete');
	assert.equal(normalizeTaskNotificationStatus('cancelled'), '');
});

test('armed runs notify once and replay or mismatched runs are ignored', () => {
	resetStores();
	const fake = fakeNotification('granted');
	try {
		assert.equal(handleTaskRunEvent('s1', { eventType: 'finished', status: 'completed', runId: 'old' }), false);
		armTaskNotification('s1', 'run-1');
		assert.equal(handleTaskRunEvent('s1', { eventType: 'finished', status: 'completed', runId: 'run-2' }), false);
		assert.equal(handleTaskRunEvent('s1', { eventType: 'finished', status: 'completed', runId: 'run-1' }), true);
		assert.equal(handleTaskRunEvent('s1', { eventType: 'finished', status: 'completed', runId: 'run-1' }), false);
		assert.equal(completeTaskNotification('s1', 'completed', 'run-1'), false);
		assert.equal(fake.created.length, 1);
		assert.equal(fake.created[0].title, 'Fix build');
		assert.equal(fake.created[0].options.body, 'Task completed');
		assert.equal(fake.created[0].options.icon, '/mothx-small.png');
		assert.equal(fake.created[0].options.badge, '/mothx-small.png');
	} finally {
		fake.restore();
	}
});

test('runtime snapshot arms an active run for completion notification', () => {
	resetStores();
	const fake = fakeNotification('granted');
	try {
		observeTaskRuntimeSnapshot('s1', {
			execution: { running: true, activeRun: { runId: 'run-live' } }
		});
		assert.equal(completeTaskNotification('s1', 'failed', 'run-live'), true);
		assert.equal(fake.created.length, 1);
		assert.equal(fake.created[0].title, 'Fix build');
		assert.equal(fake.created[0].options.body, 'Task failed');
	} finally {
		fake.restore();
	}
});

test('disabled taskNotifications suppresses system notifications', () => {
	resetStores();
	settings.set(JSON.stringify({ taskNotifications: false }));
	const fake = fakeNotification('granted');
	try {
		armTaskNotification('s1', 'run-1');
		assert.equal(handleTaskRunEvent('s1', { eventType: 'finished', status: 'completed', runId: 'run-1' }), false);
		assert.equal(fake.created.length, 0);
	} finally {
		fake.restore();
	}
});

test('default browser permission requests permission instead of showing', () => {
	resetStores();
	const fake = fakeNotification('default');
	try {
		armTaskNotification('s1', 'run-1');
		assert.equal(handleTaskRunEvent('s1', { eventType: 'finished', status: 'completed', runId: 'run-1' }), false);
		assert.equal(fake.created.length, 0);
		assert.equal(fake.requested.length, 1);
	} finally {
		fake.restore();
	}
});

test('clicking a notification focuses the window and opens the session', () => {
	resetStores();
	const fake = fakeNotification('granted');
	const previousWindow = globalThis.window;
	let focused = false;
	globalThis.window = {
		focus() { focused = true; },
		location: { hash: '' }
	};
	try {
		armTaskNotification('s1', 'run-1');
		assert.equal(handleTaskRunEvent('s1', { eventType: 'finished', status: 'incomplete', runId: 'run-1' }), true);
		assert.equal(fake.created.length, 1);
		fake.created[0].onclick();
		assert.equal(focused, true);
		assert.equal(globalThis.window.location.hash, '#/chat?session=s1');
		assert.equal(fake.created[0].closed, true);
		assert.equal(get(settings).includes('"taskNotifications"'), false);
	} finally {
		if (previousWindow === undefined) delete globalThis.window;
		else globalThis.window = previousWindow;
		fake.restore();
	}
});

test('session stream arms from a live runtime snapshot and notifies on completion', () => {
	resetStores();
	stopSessionStreamDispatcher();
	sessionRunStates.set({});
	runEvents.set([]);
	resetSessionStreamCursor(0);
	const fake = fakeNotification('granted');
	startSessionStreamDispatcher();
	try {
		runEvents.set([
			{
				wsSeq: 1,
				type: 'session_event',
				sessionId: 's1',
				event: 'runtime_event',
				data: JSON.stringify({ sessionId: 's1', execution: { running: true, busy: true, activeRun: { runId: 'run-live', status: 'running' } } })
			},
			{
				wsSeq: 2,
				type: 'session_event',
				sessionId: 's1',
				event: 'run_event',
				data: JSON.stringify({ sessionId: 's1', runId: 'run-live', eventType: 'finished', status: 'completed', seq: 1 })
			}
		]);
		assert.equal(fake.created.length, 1);
		assert.equal(fake.created[0].title, 'Fix build');
		assert.equal(fake.created[0].options.body, 'Task completed');
	} finally {
		stopSessionStreamDispatcher();
		fake.restore();
	}
});

test('the notification icon asset is the MothX logo PNG', async () => {
	const icon = await readFile(new URL('../../public/mothx-small.png', import.meta.url));
	assert.deepEqual([...icon.subarray(0, 4)], [0x89, 0x50, 0x4e, 0x47]);
});
