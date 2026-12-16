#!/bin/bash

# Sync version from git tag to npm package.json (main + all platform packages)

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"
NPM_DIR="$PROJECT_ROOT/npm"
PACKAGE_JSONS=("$NPM_DIR/package.json" "$NPM_DIR/mothx/package.json")

# Get version from argument or git
if [ -n "$1" ]; then
  VERSION="$1"
else
  VERSION=$(git describe --tags --always 2>/dev/null)
  if [ -z "$VERSION" ]; then
    echo "Error: Could not determine version"
    exit 1
  fi
fi
VERSION="${VERSION#v}"
VERSION="${VERSION%-dirty}"
VERSION="${VERSION%%-[0-9]*-g[0-9a-f]*}"

if [[ ! "$VERSION" =~ ^[0-9A-Za-z][0-9A-Za-z.+-]*$ ]]; then
  echo "Error: Invalid version: $VERSION" >&2
  exit 1
fi

echo "Syncing npm version to: $VERSION"

# Update main package.json files version + optionalDependencies
for PACKAGE_JSON in "${PACKAGE_JSONS[@]}"; do
  if [ -f "$PACKAGE_JSON" ]; then
    PACKAGE_JSON="$PACKAGE_JSON" VERSION="$VERSION" node -e '
    const fs = require("fs");
    const pkgPath = process.env.PACKAGE_JSON;
    const version = process.env.VERSION;
    const pkg = JSON.parse(fs.readFileSync(pkgPath, "utf8"));
    pkg.version = version;
    if (pkg.optionalDependencies) {
      for (const key of Object.keys(pkg.optionalDependencies)) {
        pkg.optionalDependencies[key] = version;
      }
    }
    fs.writeFileSync(pkgPath, JSON.stringify(pkg, null, 2) + "\n");
    console.log("Updated: " + pkgPath);
    '
  fi
done

# Keep mothx-installer aligned with the compatibility package's platform
# optionalDependencies. The compatibility package has been the stable source of
# truth for automatic platform package selection during the rename transition.
LEGACY_PATH="$NPM_DIR/package.json" MOTHX_PATH="$NPM_DIR/mothx/package.json" node -e '
const fs = require("fs");
const legacyPath = process.env.LEGACY_PATH;
const mothxPath = process.env.MOTHX_PATH;
if (fs.existsSync(legacyPath) && fs.existsSync(mothxPath)) {
  const legacyPkg = JSON.parse(fs.readFileSync(legacyPath, "utf8"));
  const mothxPkg = JSON.parse(fs.readFileSync(mothxPath, "utf8"));
  if (legacyPkg.optionalDependencies) {
    mothxPkg.optionalDependencies = { ...legacyPkg.optionalDependencies };
    fs.writeFileSync(mothxPath, JSON.stringify(mothxPkg, null, 2) + "\n");
    console.log("Synced optionalDependencies from vibecoding-installer to mothx-installer");
  }
}
'

# Update all platform package.json files
PACKAGES_DIR="$NPM_DIR/packages"
if [ -d "$PACKAGES_DIR" ]; then
  for pkgDir in "$PACKAGES_DIR"/*/; do
    if [ -f "${pkgDir}package.json" ]; then
      PKG_PATH="${pkgDir}package.json" VERSION="$VERSION" node -e '
      const fs = require("fs");
      const pkgPath = process.env.PKG_PATH;
      const version = process.env.VERSION;
      const pkg = JSON.parse(fs.readFileSync(pkgPath, "utf8"));
      pkg.version = version;
      fs.writeFileSync(pkgPath, JSON.stringify(pkg, null, 2) + "\n");
      console.log("Updated: " + pkgPath);
      '
    fi
  done
fi

echo "Version sync complete: $VERSION"
