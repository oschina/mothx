#!/bin/bash

# Decide whether `make npm-publish-all` may reuse the cross-platform binaries
# already present in bin/ instead of running `build-all` again.
#
# Usage: check-npm-build-reuse.sh <version> <binary>...
#
# Exit 0 when the existing artifacts are safe to publish, printing why they are
# reused. Exit 1 when they must be rebuilt, printing the reason on stdout.
#
# `build-all` writes bin/.build-provenance recording the version and git
# revision it built from. Reuse requires that stamp to match the current
# release and no non-test build input newer than the oldest expected binary.
# This deliberately conservative check must never publish a stale artifact:
#   - UPX-compressed binaries cannot be inspected with `go version -m`, so
#     provenance is taken from the stamp instead of the binaries themselves;
#   - a new tag or a newly dirty tree changes the embedded version (VERSION
#     already carries git describe's dirty marker), which the stamp
#     comparison catches;
#   - edits made after the build are caught by the mtime comparison.

set -u

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"
cd "$PROJECT_ROOT" || exit 1

STAMP="$PROJECT_ROOT/bin/.build-provenance"
VERSION="${1:-}"
shift || true

if [ "$#" -eq 0 ]; then
  echo "no platform binaries were provided"
  exit 1
fi

missing=""
oldest_bin=""
for f in "$@"; do
  if [ ! -s "$f" ]; then
    missing="$missing $f"
    continue
  fi
  if [ -z "$oldest_bin" ] || [ "$f" -ot "$oldest_bin" ]; then
    oldest_bin="$f"
  fi
done
if [ -n "$missing" ]; then
  echo "missing platform binaries:$missing"
  exit 1
fi

# Provenance stamped by build-all.
if [ ! -f "$STAMP" ]; then
  echo "no build provenance stamp ($STAMP); run build-all to record one"
  exit 1
fi
stamp_version=$(sed -n 's/^version=//p' "$STAMP" | head -n 1)
stamp_revision=$(sed -n 's/^revision=//p' "$STAMP" | head -n 1)
if [ "$stamp_version" != "$VERSION" ]; then
  echo "existing binaries were built for version $stamp_version, current version is $VERSION"
  exit 1
fi
if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  head_rev=$(git rev-parse HEAD 2>/dev/null || true)
  if [ "$stamp_revision" != "$head_rev" ]; then
    echo "existing binaries were built from revision $stamp_revision, current HEAD is $head_rev"
    exit 1
  fi
fi

# Freshness: no Go source or embedded build input may be newer than the oldest
# artifact. Test files and testdata do not contribute to the binary.
newer_source=$(find cmd internal agent bootstrap ui/dist go.mod go.sum \
  -type f -not -name '*_test.go' -not -path '*/testdata/*' \
  -newer "$oldest_bin" -print 2>/dev/null | head -n 1)
if [ -n "$newer_source" ]; then
  echo "$newer_source is newer than $oldest_bin"
  exit 1
fi

echo "Reusing existing platform binaries in bin/ (validated against $VERSION; set NPM_FORCE_BUILD=1 to rebuild)"
