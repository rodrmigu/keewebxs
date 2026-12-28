#!/usr/bin/env bash
set -euo pipefail

# Single-source version manager for KeeWebXS.
# Usage:
#   scripts/set-version.sh <semver>   # Validate & sync VERSION + all standalone files
#   scripts/set-version.sh --check    # Verify all files match root VERSION (exits non-zero on mismatch)

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

SEMVER_REGEX='^[0-9]+\.[0-9]+\.[0-9]+(-(alpha|beta)\.[0-9]+)?$'

usage() {
  echo "Usage: $0 <semver> | --check" >&2
  echo "  Allowed SemVer formats: X.Y.Z, X.Y.Z-alpha.N, X.Y.Z-beta.N (leading 'v' is stripped)" >&2
  exit 1
}

validate_semver() {
  local v="$1"
  if [[ ! "$v" =~ $SEMVER_REGEX ]]; then
    echo "Error: invalid SemVer '$v'. Expected X.Y.Z, X.Y.Z-alpha.N, or X.Y.Z-beta.N" >&2
    exit 1
  fi
}

read_version_file() {
  if [[ ! -f VERSION ]]; then
    echo "Error: VERSION file not found" >&2
    exit 1
  fi
  tr -d '[:space:]' < VERSION
}

if [[ $# -ne 1 ]]; then
  usage
fi

if [[ "$1" == "--check" ]]; then
  EXPECTED="$(read_version_file)"
  validate_semver "$EXPECTED"

  node - "$EXPECTED" <<'NODE'
const fs = require('node:fs');

const expected = process.argv[2];
const errors = [];

function check(label, actual) {
  if (actual !== expected) {
    errors.push(`  - ${label}: expected "${expected}", found "${actual ?? '<missing>'}"`);
  }
}

// 1. package.json
const pkg = JSON.parse(fs.readFileSync('package.json', 'utf8'));
check('package.json (.version)', pkg.version);

// 2. package-lock.json
if (fs.existsSync('package-lock.json')) {
  const lock = JSON.parse(fs.readFileSync('package-lock.json', 'utf8'));
  check('package-lock.json (.version)', lock.version);
  if (lock.packages && lock.packages['']) {
    check('package-lock.json (.packages[""].version)', lock.packages[''].version);
  }
}

// 3. index.html meta tag
const indexHtml = fs.readFileSync('index.html', 'utf8');
const metaMatch = indexHtml.match(/<meta\s+name="keewebxs-version"\s+content="([^"]+)"\s*\/?>/);
check('index.html (<meta name="keewebxs-version">)', metaMatch ? metaMatch[1] : null);

// 4. src/App.vue fallback version
const appVue = fs.readFileSync('src/App.vue', 'utf8');
const appMatch = appVue.match(/__APP_VERSION__\s*!==\s*'undefined'\s*\?\s*__APP_VERSION__\s*:\s*'([^']+)'/);
check('src/App.vue (appVersion fallback)', appMatch ? appMatch[1] : null);

// 5. src/components/ConfigDialog.vue fallback version
const cfgVue = fs.readFileSync('src/components/ConfigDialog.vue', 'utf8');
const cfgMatch = cfgVue.match(/appVersion\s*\|\|\s*'([^']+)'/);
check('src/components/ConfigDialog.vue (appVersion fallback)', cfgMatch ? cfgMatch[1] : null);

if (errors.length > 0) {
  console.error(`Version mismatch against VERSION (${expected}):`);
  for (const e of errors) console.error(e);
  process.exit(1);
}

console.log(`OK: all files match VERSION (${expected})`);
NODE
  exit 0
fi

NEW_VERSION="${1#v}"
validate_semver "$NEW_VERSION"

printf '%s\n' "$NEW_VERSION" > VERSION

node - "$NEW_VERSION" <<'NODE'
const fs = require('node:fs');

const version = process.argv[2];

function updateFile(path, updater) {
  const before = fs.readFileSync(path, 'utf8');
  const after = updater(before);
  if (after !== before) {
    fs.writeFileSync(path, after, 'utf8');
  }
}

// 1. package.json
updateFile('package.json', (content) => {
  const replaced = content.replace(
    /("version"\s*:\s*)"[^"]+"/,
    `$1"${version}"`
  );
  if (replaced === content && !content.includes(`"version": "${version}"`)) {
    throw new Error('Could not locate version field in package.json');
  }
  return replaced;
});

// 2. package-lock.json (top-level version and packages[""].version)
if (fs.existsSync('package-lock.json')) {
  updateFile('package-lock.json', (content) => {
    const lock = JSON.parse(content);
    lock.version = version;
    if (lock.packages && lock.packages['']) {
      lock.packages[''].version = version;
    }
    return JSON.stringify(lock, null, 2) + '\n';
  });
}

// 3. index.html meta tag
updateFile('index.html', (content) => {
  const re = /(<meta\s+name="keewebxs-version"\s+content=")[^"]+(")/;
  if (!re.test(content)) {
    throw new Error('Could not locate <meta name="keewebxs-version"> in index.html');
  }
  return content.replace(re, `$1${version}$2`);
});

// 4. src/App.vue fallback version
updateFile('src/App.vue', (content) => {
  const re = /(__APP_VERSION__\s*!==\s*'undefined'\s*\?\s*__APP_VERSION__\s*:\s*')[^']+(')/;
  if (!re.test(content)) {
    throw new Error('Could not locate appVersion fallback in src/App.vue');
  }
  return content.replace(re, `$1${version}$2`);
});

// 5. src/components/ConfigDialog.vue fallback version
updateFile('src/components/ConfigDialog.vue', (content) => {
  const re = /(appVersion\s*\|\|\s*')[^']+(')/;
  if (!re.test(content)) {
    throw new Error('Could not locate appVersion fallback in src/components/ConfigDialog.vue');
  }
  return content.replace(re, `$1${version}$2`);
});
NODE

echo "Updated version to ${NEW_VERSION}"
"$0" --check
