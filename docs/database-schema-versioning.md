# Database schema compatibility

Cartography's application release version and SQLite schema version are independent. A release can change without changing the database, and a release can introduce a schema migration without matching the two numbers.

The durable schema-version record is SQLite's `PRAGMA user_version` header field. Version 0 is reserved for databases created before schema versioning; startup runs the legacy migration path and upgrades those databases. The current version and minimum supported version are defined by `db.CurrentSchemaVersion` and `db.MinimumSupportedSchemaVersion`.

Startup performs a SQLite integrity check and rejects invalid or newer schema versions before schema creation or migration code can modify the database. It then runs the legacy migration sequence, validates the required current tables and columns, and records the current version in a transaction. A failed migration returns an error to application startup; the application must not serve requests against an incomplete schema.

## Restart and failure behavior

The migration sequence is deliberately idempotent. Each step checks or creates its target table, column, or index so a restart can safely retry after a process stops between steps. The workspace history table rebuild is performed in its own SQLite transaction. The schema-version marker is written only after all migrations and compatibility validation succeed, and that marker update is transactional. The full legacy migration sequence is not one monolithic transaction; individual DDL/data operations are designed to be safe to retry.

When adding a schema migration:

1. Make the step idempotent and return errors rather than logging and continuing.
2. Use a transaction for multi-statement data transformations and schema changes where SQLite permits it.
3. Preserve existing data and add tests for fresh initialization, upgrades from representative existing databases, retries after partial completion, and unsupported versions.
4. Increment `CurrentSchemaVersion` only when the new schema contract is implemented and tested. Adjust `MinimumSupportedSchemaVersion` only when the application intentionally stops supporting an older numbered schema.
5. Do not manually change `user_version` to bypass a compatibility error.

Schema version is a persistence compatibility contract, not a build or release identifier.

## Required rollout policy

This document describes the current schema-version guard and legacy startup migration behavior. All new schema and data changes must also follow the [expand/contract database migration policy](expand-contract-migration-policy.md), including stable-build compatibility, bounded backfills, staged transitions, contraction timing, and rollback/recovery requirements. The policy's current-implementation assessment records known gaps in the legacy migration sequence; do not treat the existing idempotence checks as proof of expand/contract compatibility.
