# Stable database baseline

The initial compatibility baseline is pinned to the latest commit on `main`
selected for issue #79:

- Commit: `acf783711610d726db7b4b640def15715282a947`
- Version file: `0.1.0`
- Commit: [acf7837](https://github.com/jimboradley/Cartography/commit/acf783711610d726db7b4b640def15715282a947)
- Lock metadata: [baseline.json](baseline.json)

This is a deliberately explicit **development compatibility baseline**, not a
verified production Home Assistant baseline. The selected commit was chosen
from the repository's main branch; it has not been independently matched to
the commit currently installed in the production HA stable channel. Do not
describe test results against this fixture as proof of production-upgrade
compatibility. Before making that claim, record the deployed stable add-on
version and resolve its exact Cartography commit (including any downstream
packaging changes). If it differs, update the lock file and regenerate the
fixture from the verified deployed source.

## Generate or refresh

Run from a checkout with the pinned commit available from the configured
`origin` remote:

```bash
# Requires git, Go 1.26.6, Python 3 with sqlite3, and network access to origin.
bash scripts/generate-stable-database-fixture.sh
```

The script fetches the exact locked commit, creates a detached worktree, verifies that the checkout SHA and its `VERSION` file agree with `baseline.json`, injects the small generator test, and runs that revision's own `db.Init()` and migration code. It then exports the resulting self-contained database to
`stable-database.sql`. Generation therefore requires the historical commit to
remain fetchable from `origin`; normal application builds and tests that load
the checked-in SQL fixture do not need network access or historical Git
history. The checked-in SQL dump is the artifact consumed by follow-on tests.

Generated timestamps, webhook envelope values, and synthetic credentials are
normalized so repeated runs produce byte-for-byte stable SQL. The dedicated
GitHub Actions verifies the checked-in fixture against a fresh generation,
runs the generator a second time to confirm byte-for-byte reproducibility,
checks SQLite integrity and foreign keys, and publishes the fixture as a
short-lived artifact for review.

The fixture contains the default Home workspace and two independent synthetic
workspaces, users, memberships, lists, sections, items, completion/quantity
state, sessions, global and per-list item history, offline temporary-ID
mappings and operation receipts, a pending webhook outbox event, and a
template with a child item. Empty tables are intentional only where the
baseline has no corresponding persisted application data; do not invent
records for tables that have no valid domain-level record in this revision.

The fixture includes a synthetic account with a known test-only password:
`fixture-alpha-user` / `correct horse battery`. Never reuse this credential
outside isolated tests or deploy the fixture database as application data.
The pending webhook row is synthetic and must only be loaded into isolated
test databases; never point a real webhook dispatcher at this fixture.

Do not generate the baseline by running the current candidate's migrations.
The generator is intentionally executed against the pinned source revision.
Review the SQL diff and the baseline lock metadata together whenever refreshing.

## Use in tests

The Go test helpers in `db/stable_database_fixture_helpers_test.go` provide the
supported entry points:

- `loadStableDatabaseFixture(t)` loads the SQL into a new temporary SQLite
  database and returns its path without running candidate migrations.
- `stableFixtureColumns(t, db, table)` inspects the fixture schema.
- `initStableDatabaseFixture(t)` loads an isolated copy and invokes the
  application's normal `Init()` startup path, including its candidate
  migrations. The helper registers database cleanup with the test.

Each call creates a distinct database. Never mutate the checked-in fixture in
place. The helper tests verify copy isolation, schema inspection, and that
candidate startup preserves representative baseline records.

Issue #80 owns the broader cross-version read/write, offline-sync, template,
and webhook behavioral assertions. Issue #81 owns the release-gating CI
integration. Passing fixture-generation,
SQLite integrity, or foreign-key checks alone does **not** establish that a
candidate can safely migrate the database; those compatibility assertions are
the responsibility of #80 and #81.
