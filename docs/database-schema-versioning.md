# Database schema compatibility

Cartography's application release version and SQLite schema version are independent. A release can change without changing the database, and a release can introduce a schema migration without matching the two numbers.

The durable schema-version record is SQLite's PRAGMA user_version header field. Version 0 is reserved for databases created before schema versioning; startup runs the legacy migration path and upgrades those databases. The current version is defined by db.CurrentSchemaVersion.

Startup checks SQLite integrity and rejects databases with a newer schema version before schema creation or migration code can modify them. After the existing idempotent migration path completes, Cartography verifies that all required tables exist and records the current schema version in a transaction. A failed or interrupted migration does not publish the new version, so the legacy idempotent migration path is retried on the next startup.

When adding a schema migration, make it idempotent, preserve existing data, increment CurrentSchemaVersion only after the migration is implemented, and add upgrade/retry/newer-version compatibility tests. Do not manually change user_version to bypass a compatibility error.

Schema version is a persistence compatibility contract, not a build or release identifier.
