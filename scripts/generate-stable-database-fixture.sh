#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BASELINE_FILE="$ROOT/testdata/database-baseline/baseline.json"
BASELINE_SHA="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["baseline_ref"])' "$BASELINE_FILE")"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

command -v git >/dev/null
command -v go >/dev/null
command -v python3 >/dev/null

git -C "$ROOT" fetch --quiet origin "$BASELINE_SHA"
git -C "$ROOT" worktree add --quiet --detach "$TMP/baseline" "$BASELINE_SHA"
trap 'git -C "$ROOT" worktree remove --force "$TMP/baseline" >/dev/null 2>&1 || true; rm -rf "$TMP"' EXIT

# Inject only the generator test into the historical checkout. Init(), all
# migrations, and the test helpers are therefore taken from the pinned commit.
cp "$ROOT/db/stable_fixture_generator_test.go" "$TMP/baseline/db/stable_fixture_generator_test.go"
mkdir -p "$TMP/output"
(
  cd "$TMP/baseline"
  STABLE_FIXTURE_DB_PATH="$TMP/output/stable.db" go test ./db -run '^TestWriteStableDatabaseFixture$' -count=1
)

mkdir -p "$ROOT/testdata/database-baseline"
python3 - "$TMP/output/stable.db" "$ROOT/testdata/database-baseline/stable-database.sql" <<'PY'
import sqlite3
import sys

source, destination = sys.argv[1:]
connection = sqlite3.connect(source)
try:
    with open(destination, "w", encoding="utf-8") as output:
        output.write("PRAGMA foreign_keys=OFF;" + chr(10))
        for statement in connection.iterdump():
            output.write(statement + chr(10))
finally:
    connection.close()
PY

echo "Generated testdata/database-baseline/stable-database.sql from $BASELINE_SHA"
