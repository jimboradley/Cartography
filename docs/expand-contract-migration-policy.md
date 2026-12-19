# Expand/contract database migration policy

**Status:** Required engineering policy  
**Applies to:** Every Cartography release that reads or writes a persistent database  
**Related:** [Epic #71](https://github.com/jimboradley/Cartography/issues/71), [schema versioning](database-schema-versioning.md), [stable database fixture](https://github.com/jimboradley/Cartography/issues/75)

## Purpose and compatibility target

Cartography's stable release and production early-access functionality share one application deployment and one SQLite database. During an early-access rollout, the currently deployed stable release remains a supported rollback target. Therefore, a database change is safe only when both the candidate release and that stable release can continue to use the database correctly.

The compatibility target is explicit for every rollout:

- **Stable compatibility build:** the exact currently deployed stable release/commit that operators may roll back to.
- **Candidate build:** the release introducing or using the change.
- **Database states:** the schema and data before expansion, after expansion, during transition, and after contraction.

A successful startup on the candidate alone is not proof of rollback safety.

## The lifecycle

Schema and data changes follow four independently reviewable phases. A phase may be combined with another only when the change is provably additive, bounded, and safe for the stable compatibility build; explain that decision in the PR.

### 1. Expand

Add the new representation without removing or changing the meaning of the old one.

Permitted while stable remains supported:

- Add nullable columns, tables, indexes, or constraints that do not invalidate existing writes.
- Add new tables with defaults/nullable fields and compatible foreign keys.
- Add new API or persistence fields while retaining old fields and their semantics.
- Add indexes using an operationally safe strategy for the SQLite version in use.
- Add code that can read both old and new representations but continues to write the old representation until the transition is explicitly enabled.

Do not assume that a new NOT NULL column with a default is harmless across every SQLite version or old application query. Prove compatibility against the actual SQLite runtime and stable build.

### 2. Migrate / transition

Move data and behavior while both representations remain available.

- Backfills must be restartable and idempotent. Re-running a completed batch must not duplicate, lose, or regress data.
- Backfills must be bounded by a stable key/range or batch limit, commit progress, and yield between batches. Do not perform an unbounded full-table rewrite synchronously during normal application startup or on a latency-sensitive request.
- Record durable progress/checkpoints. A checkpoint may advance only in the same transaction as the corresponding batch's data changes.
- Make dual-write behavior consistent and test conflict/ordering semantics. If old and new application versions may write concurrently, define which representation is authoritative and how divergence is reconciled.
- Switch reads only after backfill completion and validation. Keep the old representation and compatibility reads/writes until the rollback window has ended.
- Make the transition reversible where practical. If it is not reversible, identify the point of no return and require explicit coordinated-upgrade approval before crossing it.

### 3. Contract

Remove obsolete schema or behavior only after the stable compatibility build is no longer a supported rollback target.

Contraction includes dropping/renaming columns or tables, tightening constraints that reject stable writes, changing stored-value meaning, removing compatibility code, and deleting old data.

Before contraction:

1. Verify every deployed instance runs a release that no longer needs the old representation.
2. Verify no old application instance, worker, offline client, queued job, or integration can still write the old representation.
3. Confirm the rollback target has moved forward and the old stable release is no longer an allowed rollback.
4. Confirm a tested backup/restore or forward-recovery plan exists.
5. Ship contraction as a separate release/stage from expansion and transition unless the coordinated-upgrade exception below is approved.

Do not contract merely because the early-access feature is enabled for all current users.

### 4. Rollback and recovery

Application rollback and database rollback are different operations. Reverting a binary does not reverse a migration.

- The normal rollback path is to restore the stable application build while retaining the expanded, backward-compatible database.
- Do not automatically restore a database snapshot as part of an application rollback; doing so can discard writes made after the snapshot.
- Never run destructive reverse migrations automatically. A reverse transformation may be lossy or unsafe after new-version writes.
- If a candidate has written data the stable build cannot interpret, stop and use the documented forward-recovery or coordinated restore procedure. Do not point the stable build at an incompatible database and hope it works.
- Before any destructive recovery, preserve a copy of the database and relevant logs. Record the chosen recovery point and expected data-loss window.
- Startup must fail closed on an unsupported or structurally invalid schema. It must not silently downgrade, rewrite the schema marker, or continue serving partially migrated data.

## Compatibility rules while stable remains supported

| Change | Allowed during compatibility window? | Conditions |
|---|---|---|
| Add table / nullable column | Yes | Stable build ignores it safely; candidate handles absence/presence as designed |
| Add index | Usually | Verify SQLite locking/runtime behavior and test startup/upgrade cost |
| Add optional field or endpoint | Yes | Existing contracts and defaults remain unchanged |
| Add a new required field | Not directly | Expand nullable/defaulted, backfill, validate, then enforce after stable is retired |
| Change a column's meaning or units | No | Introduce a new representation and transition explicitly |
| Rename/drop column or table | No | Defer to contract after stable retirement |
| Tighten constraints or defaults that reject stable writes | No | Defer or use a compatible staged transition |
| Destructive data rewrite/delete | No | Preserve old data until rollback window closes; require a reviewed recovery plan |
| Change serialization/API shape incompatibly | No | Version or dual-read/write the contract |
| Add early-access-only tables/columns | Yes, additively | Stable build must ignore them; feature gates must not be the only protection against incompatible schema changes |

SQLite-specific caution: SQLite schema operations can take database locks and SQLite does not provide every online DDL facility available in server databases. Measure realistic migration duration, use transactions for atomic multi-statement changes where possible, and do not hold a write transaction open while doing expensive computation or network I/O.

## Coordinated-upgrade exception

A genuinely incompatible migration may be necessary, but it is an explicit operational event—not a shortcut around expand/contract.

It requires all of the following:

- A written rationale explaining why expand/contract cannot safely represent the change.
- A dedicated issue and PR explicitly marked as a coordinated upgrade.
- Confirmation that every deployment target and integration is included in the upgrade plan.
- A maintenance window or traffic-drain procedure that prevents old and new binaries from concurrently accessing the database.
- A verified, restorable pre-upgrade backup and a tested restore/forward-recovery procedure.
- A migration tested against copies of representative production-shaped databases, including interruption and restart.
- A declared point of no return, expected downtime, recovery owner, and data-loss implications.
- An explicit decision to retire the old stable rollback target before the incompatible schema is exposed.

Do not use this exception for early-access feature rollout. If users must continue on stable while early access evolves, the change must remain backward compatible.

## Migration implementation requirements

Every migration must:

1. Have a stable identifier and an explicit source/target schema or data contract.
2. Be deterministic, idempotent, and safe to retry after process termination.
3. Return errors to startup/operation callers; never log an error and continue with a partially applied migration.
4. Use a transaction for related schema/data changes when SQLite permits it. Keep transactions short.
5. For large data changes, use bounded batches, durable checkpoints, progress logging, and a cancellation/restart-safe boundary.
6. Validate postconditions before marking the migration complete.
7. Preserve a recoverable copy of data until the relevant rollback window closes.
8. Avoid doing expensive backfills on every process start. Startup should validate state and resume only explicitly pending, bounded migration work according to the rollout plan.
9. Never change PRAGMA user_version until all migrations for that version and schema validation have succeeded.
10. Keep schema versioning monotonic. Do not edit old migration behavior in a way that changes what an already-versioned database receives; add a new migration instead.

The migration record/checkpoint and its data changes must be committed atomically whenever they describe the same batch. A migration must not be marked complete before its postconditions hold.

### Schema-version marker versus candidate migration state

Cartography's current startup guard rejects a database when `PRAGMA user_version` is newer than the binary's supported schema version. Consequently, incrementing `user_version` for an additive candidate-only expansion can make the still-supported stable binary refuse to open the database, even when the added schema is otherwise backward-compatible. That is not an acceptable rollback path.

While a stable compatibility build remains a supported rollback target:

- Treat `PRAGMA user_version` as the compatibility baseline understood by that stable build. Do not advance it beyond the stable build's maximum supported value during the compatibility window.
- Track candidate-only expansion, transition, and backfill progress in a separate durable migration ledger with stable migration IDs, phase/status, and transactional checkpoints. The ledger must be additive and ignorable by the stable build.
- Candidate startup must consult the ledger and safely resume incomplete work. It must not infer that candidate migrations are complete merely because `user_version` has an expected value.
- Verify the stable binary's actual startup guard and representative reads/writes against the expanded database. An additive schema change is not rollback-compatible if the old binary rejects its version marker or if old queries/writes fail.
- Only after the old stable rollback target is formally retired may a release advance `user_version` to a newer compatibility contract. That version transition must itself have a documented upgrade path for every still-supported binary/database combination.

Do not implement this by silently weakening the existing newer-version rejection or by rewriting `user_version` downward during rollback. The version guard remains fail-closed; the migration architecture must preserve the stable-compatible marker until contraction/retirement makes advancing it safe.

## Review, testing, logging, and release gates

Every PR that changes persistent schema, stored data, migration behavior, or database compatibility must include a **Migration impact** section covering:

- Change classification: expand, transition/backfill, contract, or coordinated upgrade.
- Stable compatibility build and candidate build.
- Before/after schema and data contract.
- Old and new application read/write behavior, including offline sync and integrations.
- Backfill size estimate, batch size, expected lock duration, progress/checkpoint behavior, and retry semantics where applicable.
- Rollback behavior and any point of no return.
- Tests and evidence listed below.

Required validation, as applicable:

- Fresh database initialization.
- Upgrade from every still-supported schema version and representative legacy database fixtures.
- Candidate build against the expanded database.
- Stable compatibility build against the expanded database, including representative reads and writes.
- Backfill idempotence, partial-batch interruption, restart/resume, duplicate execution, and concurrent-write behavior.
- Rollback/re-entry behavior: candidate writes, stable rollback and writes using only the old representation, candidate redeployment, stale-derived-data detection/reconciliation, and interruption/restart during reconciliation.
- Schema-version compatibility: prove the stable binary accepts the expanded database's `user_version` and can perform representative reads/writes while ignoring candidate-only ledger entries and additive schema.
- Contracted schema only after the stable compatibility target is retired.
- Failure injection for interrupted DDL/data work and failed validation.
- SQLite integrity check and application-level invariants after migration.
- Integration/offline-sync compatibility tests for changed data contracts.

CI should make the compatibility claim executable: retain a fixture for the stable database contract and run candidate and stable compatibility checks against the same expanded database fixture. A test that merely opens the database or checks user_version is insufficient.

Migration logs should include migration ID, phase, schema version, batch/checkpoint, rows processed, duration, and outcome. Do not log passwords, tokens, or user data. Logs must make it possible to determine whether a migration started, which batches committed, and whether it completed. On failure, report the migration ID and leave the database in a state that can be safely retried or recovered.

Release sequencing for a normal change:

1. Release A: expand schema and deploy code that remains compatible with old and new representations.
2. Release B: run/resume bounded backfill; validate; switch reads/writes while retaining compatibility.
3. Release C: after the stable rollback window is formally closed, contract obsolete schema and remove compatibility code.

If a phase has no work, state why it is safely omitted. Do not silently combine phases.

## Current implementation assessment (2026-12-18)

This assessment describes the repository at the time this policy was introduced; it is not a claim that all listed gaps have already been fixed.

### Existing safeguards

- SQLite user_version is independent of the application version; current and minimum supported schema versions are declared in db/schema_version.go.
- Startup checks the schema version and SQLite integrity before schema creation/migration. It rejects newer/invalid versions and validates the legacy/current required table and column contracts.
- Startup fails rather than serving if migration or current-schema validation fails.
- The schema marker is written only after the migration sequence and current-schema validation succeed.
- Several migrations use IF NOT EXISTS or column-existence checks; the workspace-history table rebuild uses a transaction. The per-list history backfill has a one-time marker.

### Gaps requiring follow-up

1. **No staged migration framework or per-migration ledger.** The code has a single runMigrations sequence and one special-purpose backfill marker. Add stable migration IDs, ordered versioned steps, and durable completion/checkpoint records before the next substantial schema evolution.
2. **Legacy migration work runs at startup.** sections.updated_at and items.updated_at null backfills scan all matching rows on each startup; other migration helpers also run on every startup. Move data work into explicit, resumable migration steps and keep ordinary startup bounded.
3. **Backfills are not generally bounded/checkpointed.** The item-list-history backfill is guarded against repeating but is one unbounded INSERT ... SELECT; it does not expose batch progress. Introduce keyset-batched backfills with transactional checkpoints for large datasets.
4. **Compatibility is not proven against the stable build.** Current validation checks the candidate's schema shape, but does not demonstrate that the previous stable application can read and write an expanded database. Extend the stable database fixture/CI workflow to execute both binaries against the same expanded database fixture.
5. **Schema version 1 represents a consolidated legacy migration.** CurrentSchemaVersion and MinimumSupportedSchemaVersion are both 1, and version 0 is the sole legacy input. This is adequate as the initial compatibility guard but is not yet a staged migration history. Future migration behavior must not be retroactively added to the version-1 path for databases already marked version 1.
6. **Migration logging and recovery evidence are incomplete.** Some helpers log generic start/completion messages, but there is no consistent migration ID, batch progress, duration, or recovery checkpoint log. Add structured progress/outcome logging with the migration ledger.

These are policy gaps, not permission to make an unreviewed change to existing production data. Track implementation separately and preserve the current stable rollback target until compatibility tests prove it safe.

## Contributor checklist

Before requesting review, confirm:

- [ ] I classified the change and identified the stable compatibility build.
- [ ] The stable build can safely use the expanded schema and data.
- [ ] Any backfill is idempotent, bounded, checkpointed, and restartable.
- [ ] Read/write transition preserves old behavior until validation passes.
- [ ] No contraction occurs while the stable rollback target remains supported.
- [ ] Migration completion is recorded only after validation and atomically with its batch where applicable.
- [ ] Tests cover fresh install, upgrade, interruption/retry, stable/candidate compatibility, and failure paths as applicable.
- [ ] Logs and recovery instructions are sufficient for an operator to diagnose and resume or recover.
- [ ] The PR's Migration impact section records the above decisions.


## Concrete examples

### Safe: introduce a normalized item name without breaking stable

Assume the current stable release reads and writes items.name, while the candidate needs a normalized_name field for new search behavior.

1. **Release A — expand:** add nullable items.normalized_name. Keep `PRAGMA user_version` at the stable-compatible value and record candidate migration state in the separate ledger. Deploy code that continues writing items.name and safely tolerates normalized_name being NULL. Stable continues to read and write items.name and ignores both the added column and ledger.
2. **Release B — backfill:** run a bounded keyset migration over item IDs, computing normalized_name from the current name. Commit each batch and its checkpoint together. Candidate writes must keep both fields synchronized. Verify every eligible row has the expected normalized value.
3. **Release C — transition:** candidate reads normalized_name only when it is known to match the current source value; otherwise it uses a safe fallback and schedules/retries reconciliation. Keep items.name authoritative and dual-write it with normalized_name while candidate runs. Test stable and candidate reads/writes against the same expanded fixture.
4. **Rollback and re-entry:** if candidate is rolled back, stable may change items.name without knowing about normalized_name. On candidate redeployment, do not trust the previous backfill-complete marker as proof that derived values are current. Reconcile rows whose normalized value no longer matches the deterministic normalization of items.name, using bounded restartable batches; or use an equivalent durable source-version/change-detection mechanism. The candidate must not expose stale normalized values while reconciliation is pending. Test the full sequence: candidate deploy/backfill/write, stable rollback, stable edit to items.name, candidate redeploy, interrupted reconciliation/restart, and correct final reads.
5. **Release D — contract:** only after the stable rollback target is formally retired and no old writer can return, stop maintaining the old representation and remove it in a separately reviewed release. If the old field remains useful for display or integrations, do not remove it merely to complete the lifecycle.

This is safe only when each intermediate database state remains usable by the stable build, the schema-version guard does not reject stable, and candidate re-entry repairs or detects changes made by old writers. A one-time backfill-complete flag is insufficient for derived data that can become stale during rollback.

### Unsafe: rename/drop a column in the early-access release

Do not rename items.name to items.label, copy values, drop items.name, and deploy only the candidate in one release while stable is still a supported rollback target. The old stable binary still issues queries against items.name and will fail immediately after rollback. A successful candidate migration does not make that rollback safe.

The acceptable alternative is to add items.label, dual-read/write or backfill while retaining items.name, validate both builds, and defer dropping items.name until the stable rollback window has closed. If the change cannot be staged, it must use the coordinated-upgrade exception and explicitly retire stable rollback before the incompatible schema is exposed.
