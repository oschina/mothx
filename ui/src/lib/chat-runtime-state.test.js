import assert from "node:assert/strict";
import test from "node:test";
import { agentModeOptionsFromCapabilities, createSessionRuntimeManager, displayModeFromSnapshot, mediaPreview, mediaPreviews } from "./chat-runtime-state.js";

test('only eligible media consume the shared budget, in attachment order', () => {
  const clip = { mediaType: 'audio/wav', dataUrl: 'data:audio/wav;base64,AA==', size: 6 };
  const attachments = [{ ...clip, mediaType: 'video/mp4' }, clip, clip, { ...clip, size: 4 }];
  const statuses = (total) => mediaPreviews(attachments, ['audio'], 10, total).map((item) => item.status);
  assert.deepEqual(statuses(10), ['soundtrack', 'eligible', 'overBudget', 'eligible']);
  assert.deepEqual(statuses(undefined), ['soundtrack', 'eligible', 'eligible', 'eligible']);
});

test('video hints distinguish direct input, frames and audio without enabling unsupported inputs', () => {
  const video = { mediaType: 'video/mp4', size: 4, dataUrl: 'data:video/mp4;base64,AA==' };
  const status = (inputs) => mediaPreview(video, inputs, 10).status;
  assert.equal(status(['text']), 'fileOnly');
  assert.equal(status(['text', ' Image ']), 'frames');
  assert.equal(status(['AUDIO']), 'soundtrack');
  assert.equal(status(['image', 'audio']), 'framesAndAudio');
  assert.equal(status(['image', 'audio', 'video']), 'eligible');
  assert.equal(mediaPreview({ ...video, mediaType: 'audio/wav' }, ['image', 'video'], 2).status, 'fileOnly');
});

test('media hints follow model changes and the server inline limit', () => {
  for (const kind of ['audio', 'video']) {
    const file = { kind: 'file', mediaType: `${kind}/mp4`, size: 100, dataUrl: `data:${kind}/mp4;base64,AA==` };
    assert.deepEqual(mediaPreview(file, [kind], 100), { kind, status: 'eligible' });
    assert.equal(mediaPreview(file, ['text'], 100).status, 'fileOnly');
    assert.equal(mediaPreview(file, [kind], 99).status, 'overLimit');
    assert.equal(mediaPreview(file, undefined, 100).status, 'unknown');
    assert.equal(mediaPreview(file, [kind], undefined).status, 'unknown');
    assert.equal(mediaPreview({ ...file, dataUrl: 'https://example.invalid' }, [kind], 100), null);
  }
});

function harness(overrides = {}) {
	let runtime = null;
	let snapshots = [];
	const calls = { patched: 0, persisted: 0, errors: [] };
	const deps = {
		store: {
			get: () => runtime,
			set: (next) => { runtime = next; }
		},
		currentSession: () => "session-a",
		runLifecycle: () => 1,
		isBusy: () => false,
		getSessionRuntime: async () => ({ sessionId: "session-a", mode: "yolo", displayMode: "work" }),
		patchSessionRuntime: async (id, patch) => {
			calls.patched += 1;
			return { sessionId: id, mode: patch.mode || "yolo", displayMode: patch.displayMode || "work" };
		},
		getSessionTools: () => ({}),
		setSessionTools: () => {},
		upsertSession: () => {},
		refreshSessions: async () => {},
		onError: (err) => calls.errors.push(err),
		onSnapshot: (next) => snapshots.push(next),
		onDisplayMode: () => {},
		onNewSessionMode: () => {},
		onUpdatingChange: () => {},
		...overrides
	};
	return { deps, calls, snapshots, get runtime() { return runtime; } };
}

test("load publishes the canonical snapshot into the injected store", async () => {
	const h = harness();
	const manager = createSessionRuntimeManager(h.deps);
	await manager.load("session-a");
	assert.equal(h.runtime?.sessionId, "session-a");
	assert.equal(h.snapshots.length, 1);
});

test("update applies the optimistic snapshot and keeps the authoritative response", async () => {
	const h = harness();
	const manager = createSessionRuntimeManager(h.deps);
	await manager.update({ mode: "plan" });
	assert.equal(h.runtime?.mode, "plan");
	assert.equal(h.calls.patched, 1);
});

test("update rolls back to the previous snapshot when the patch fails", async () => {
	const h = harness({
		patchSessionRuntime: async () => { throw new Error("patch failed"); }
	});
	const manager = createSessionRuntimeManager(h.deps);
	h.deps.store.set({ sessionId: "session-a", mode: "agent", displayMode: "work" });
	await manager.update({ mode: "plan" });
	assert.equal(h.runtime?.mode, "agent");
	assert.equal(h.calls.errors.length, 1);
});

test("a stale load cannot overwrite a newer mutation", async () => {
	let resolveLoad;
	const h = harness({
		getSessionRuntime: () => new Promise((resolve) => { resolveLoad = resolve; })
	});
	const manager = createSessionRuntimeManager(h.deps);
	h.deps.store.set({ sessionId: "session-a", mode: "agent", displayMode: "work" });
	const pending = manager.load("session-a");
	await manager.update({ mode: "plan" });
	resolveLoad({ sessionId: "session-a", mode: "agent", displayMode: "work" });
	await pending;
	assert.equal(h.runtime?.mode, "plan");
});

test("display mode normalization collapses unknown modes to work", () => {
	assert.equal(displayModeFromSnapshot({ displayMode: "code" }), "code");
	assert.equal(displayModeFromSnapshot({ displayMode: "work" }), "work");
	assert.equal(displayModeFromSnapshot(null), "work");
});

test("agent mode options fall back to the legacy modes only when modes are unavailable", () => {
	assert.deepEqual(agentModeOptionsFromCapabilities(null), ["agent", "yolo", "os"]);
	assert.deepEqual(agentModeOptionsFromCapabilities(undefined), ["agent", "yolo", "os"]);
	assert.deepEqual(agentModeOptionsFromCapabilities({}), ["agent", "yolo", "os"]);
});

test("agent mode options return an empty list for explicit invalid capability responses", () => {
	assert.deepEqual(agentModeOptionsFromCapabilities(false), []);
	assert.deepEqual(agentModeOptionsFromCapabilities(0), []);
	assert.deepEqual(agentModeOptionsFromCapabilities(""), []);
});

test("agent mode options preserve server order and remove duplicates", () => {
	assert.deepEqual(
		agentModeOptionsFromCapabilities({ modes: ["os", "agent", "os", "yolo"] }),
		["os", "agent", "yolo"]
	);
});

test("agent mode options keep only non-empty string modes", () => {
	assert.deepEqual(
		agentModeOptionsFromCapabilities({ modes: ["agent", " yolo ", "", "   ", 7, null, { value: "os" }] }),
		["agent", "yolo"]
	);
});

test("agent mode options keep an explicit empty server list empty", () => {
	assert.deepEqual(agentModeOptionsFromCapabilities({ modes: [] }), []);
});

test("agent mode options do not expand permissions for malformed payloads", () => {
	assert.deepEqual(agentModeOptionsFromCapabilities({ modes: null }), []);
	assert.deepEqual(agentModeOptionsFromCapabilities({ modes: "agent" }), []);
	assert.deepEqual(agentModeOptionsFromCapabilities({ modes: { 0: "agent" } }), []);
	assert.deepEqual(agentModeOptionsFromCapabilities("agent"), []);
	assert.deepEqual(agentModeOptionsFromCapabilities(["agent"]), []);
});
