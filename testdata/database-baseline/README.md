# Stable database baseline

The initial compatibility baseline is pinned to the latest commit on `main`
selected for issue #79:

- Commit: `acf783711610d726db7b4b640def15715282a947`
- Version file: `0.1.0`
- Commit: [acf7837](https://github.com/jimboradley/Cartography/commit/acf783711610d726db7b4b640def15715282a947)
- Lock metadata: [baseline.json](baseline.json)

This is a deliberately explicit starting point, not a claim that this commit
has already been deployed to the production Home Assistant channel. If the
deployed stable commit is later established to be different, update the lock
file and regenerate the fixture before using it as a production compatibility
claim.

## Generate or refresh

Run from a checkout with the pinned commit available from `origin`:

```bash
# Requires git, Go 1.26.6, and Python 3 with its standard sqlite3 module.
bash scripts/generate-stable-database-fixture.sh
```

The script creates a detached worktree at the exact locked commit, injects the
small generator test, and runs that revision's own `db.Init()` and migration
code. It then exports the resulting self-contained database to
`stable-database.sql`. Generated timestamps and synthetic password hashes are
normalized so repeated runs produce byte-for-byte identical SQL. The dedicated
GitHub Actions verifies the checked-in fixture against a fresh generation,
runs the generator a second time to confirm byte-for-byte reproducibility,
checks SQLite integrity and foreign keys, and publishes the fixture as a
short-lived artifact for review.
The generated database includes the default Home workspace and representative
independent workspaces, users, memberships, lists, sections, items,
completion/quantity state, sessions, global item history, and per-list autocomplete
history.

Do not generate the baseline by running the current candidate's migrations.
The generator is intentionally executed against the pinned source revision.
Review the SQL diff and the baseline lock metadata together whenever refreshing.

## Use in tests

Tests should load this SQL into a fresh temporary SQLite database, then run the
candidate startup/migration path against that copy. Never mutate the checked-in
fixture in place. Cross-version read/write assertions and CI enforcement are
handled by the follow-on work items #80 and #81.
