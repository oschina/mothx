import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import test from "node:test";

const root = new URL("../../", import.meta.url).pathname;

function read(path) {
	return readFileSync(join(root, path), "utf8");
}

test("workbench components do not reach back into the chat view", () => {
	for (const file of readdirSync(join(root, "components/workbench")).filter((name) => name.endsWith(".svelte"))) {
		const source = read(`components/workbench/${file}`);
		assert.equal(/views\/Chat\.svelte/.test(source), false, `${file} must not import Chat.svelte`);
	}
});

test("workbench model modules stay free of Svelte stores and API state", () => {
	for (const file of ["model.js", "normalize.js", "presets.js", "persistence.js"]) {
		const source = read(`lib/workbench/${file}`);
		assert.equal(/from ["']svelte\/store["']/.test(source), false, `${file} must stay store-free`);
		assert.equal(/from ["'].*stores\.js["']/.test(source), false, `${file} must not import stores.js`);
		assert.equal(/from ["'].*api\.js["']/.test(source), false, `${file} must not import api.js`);
	}
});

test("pane-scoped DOM ids cannot collide in split layouts", () => {
	const composer = read("components/chat/ChatComposer.svelte");
	assert.equal(/id="chat-command-suggestions"/.test(composer), false);
	assert.equal(/id=\{`chat-command-suggestion-/.test(composer), false);
	assert.match(composer, /id=\{`\$\{paneId\}-command-suggestions`\}/);
	assert.match(composer, /id=\{`\$\{paneId\}-command-suggestion-\$\{index\}`\}/);
	// ui-sdk TriggerMenu owns aria-activedescendant; the pane-local list id is
	// still the stable reference for the textarea's controlled listbox.
	assert.match(composer, /aria-controls=.*\$\{paneId\}-command-suggestions/);
});

test("terminal dock loads xterm styles and keeps recovery hooks", () => {
	const main = read("main.js");
	assert.match(main, /@xterm\/xterm\/css\/xterm\.css/);
	const pane = read("components/terminal/TerminalPane.svelte");
	assert.match(pane, /function restoreTerminal/);
	assert.match(pane, /function reconnectTerminal/);
	assert.match(pane, /sessionStorage/);
});
