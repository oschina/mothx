# ACP schema fixtures (test-only)

These files are the official Agent Client Protocol JSON Schemas, vendored as
read-only test fixtures. They are not compiled into the binary and must not be
edited by hand.

## Source

- Package: `@agentclientprotocol/sdk@2.12.1` (published 2026-12-03)
- Upstream repository: `agentclientprotocol/agent-client-protocol`
- Upstream paths: `schema/v1/schema.json`, `schema/v2/schema.json`
- Downloaded from the public npm registry when these fixtures were created.

## Contents

| File | Wire version | Notes |
|------|--------------|-------|
| `v1.schema.json` | `protocolVersion: 1` | Stable ACP v1 schema |
| `v2.schema.json` | `protocolVersion: 2` | Stable ACP v2 schema (Preview; not frozen upstream) |

## Integrity

Verify before replacing with a newer upstream revision:

```bash
sha256sum internal/acp/testdata/schema/*.json
```

Current checksums (2026-12-05):

```
d3ddaefbee593abf74beeda91bdf57b58ef99bf90219dc1cb4ae90be3ba18518  v1.schema.json
86dae71cce55d412b927383cb3838ea560bdbf683ea8903bede75785fc79c494  v2.schema.json
```

## Update procedure

1. Pick the upstream SDK release and record its version and publish date.
2. Replace the two JSON files with the exact upstream artifacts (do not
   reformat or trim them).
3. Recompute the checksums above and update this README.
4. Run the focused wire-conformance tests:

   ```bash
   go test ./internal/acp -run 'TestSchemaFixture|TestWireConformance'
   ```

## Why they are here

The schema files are the contract used by the wire-conformance tests to catch
drift between MothX's ACP encodings (v1 and the planned dual-stack v2) and the
protocol definition. Keeping the fixture versioned makes conformance runs
deterministic and independent of network access.
