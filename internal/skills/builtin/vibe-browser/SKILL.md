# Vibe Browser

Use this skill when the user asks to inspect, test, automate, or capture a web page with the `browser` tool.

The `browser` tool exposes browser automation through an action field. Prefer this loop:

1. `open` or `navigate` to the page.
2. `snapshot` with `interactive=true` to inspect controls and their refs/locators.
3. Interact with `click`, `click_at`, `dblclick`, `dblclick_at`, `fill`, `type`, `press`, `select`, `check`, `uncheck`, `scroll`, `move_mouse`, or `drag`.
4. After page-changing actions, wait with `wait_for_selector`, `wait_for_text`, `wait_for_url`, or a short `wait_ms`.
5. Re-run `snapshot` or read with `get_text`, `get_html`, `get_attr`, `get_url`, or `get_title`.
6. Use `screenshot` for visual verification; pass `outputPath` to save under the project.

## Targets and refs

`snapshot` assigns a live `[N]` ref to each node. Pass `@N` as the `selector` for the next action:

- `@N` (or `ref=N`) is a snapshot ref. Refs are cleared by navigation, reload, back/forward, tab changes, or a new snapshot. If a ref is unknown, re-run `snapshot`; never guess a stale ref or silently fall back to a CSS selector.
- Plain CSS matches the first element (`button.submit`).
- `loc=css:button.submit` is strict CSS and fails when more than one element matches.
- `xpath=//button[@id='go']` selects by XPath.
- `loc=href:/login` selects an anchor by its href.
- `loc=role:button[name="Save"]` selects by accessibility role and name.

Every selector-taking action (`click`, `fill`, `get_text`, `wait_for_selector`, and so on) accepts all of these forms.

Use `snapshot` with `locators=true` to append a stable `loc=role:...` locator to ref-bearing lines when the role/name pair is unique:

```json
{"action":"snapshot","interactive":true,"locators":true}
```

Then prefer `loc=role:...` when the target must survive a re-snapshot; keep `@N` for the immediate next action. Role/name locators resolve against the latest snapshot, then the live accessibility tree, and fail clearly when ambiguous. In direct (non-daemon) mode, take the snapshot and act on the ref in the same client session.

With `interactive=true`, contenteditable rich-text editors (ProseMirror, Quill, etc.) appear as `editor` nodes with an `[editable:…]` marker. If a page has no interactive elements, snapshot reports `(no interactive elements found; page has N top-level nodes, retry without interactive=true)`; retry without `interactive` instead of dumping `get_html` on `body`.

Common actions:

- Navigation: `open`, `navigate` (with `waitUntil` for load state), `back`, `forward`, `reload`, `close` (`close` also shuts down a daemon session and its browser).
- Inspection: `snapshot` (pass `selector` to scope the tree to one subtree, `compact` for a denser tree, `depth` to bound depth, `urls` to include link targets, `locators` for stable role/name locators), `get_text`, `get_html` (capped at ~50KB; `maxBytes=0` for full doc), `get_value`, `get_attr`, `get_url`, `get_title`, `eval`.
- State checks: `is_visible`, `is_enabled`, `is_checked`.
- Waiting: `wait_ms`; `wait_for_selector`, `wait_for_text`, and `wait_for_url` accept an optional `timeout` in milliseconds (default 30000).
- Coordinate mouse: `click_at`, `dblclick_at`, `move_mouse`, `drag` (x/y are viewport CSS pixels). `scroll` accepts optional `x`/`y` to scroll at a point.
- Browser state: `set_viewport`, `set_geolocation`, `set_offline`, `set_headers`, `cookies_get`, `set_cookie`, `cookies_clear`, `tab_new`, `tab_close`.
- Capture: `screenshot` (with `clipX`/`clipY`/`clipWidth`/`clipHeight` for a region, or `fullPage` for everything).

Keep selectors specific and prefer refs/locators observed in a fresh snapshot. Never claim a UI state changed until you verify it with a snapshot, read, URL/title check, or screenshot.
