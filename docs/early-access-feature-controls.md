# User-scoped stable and early-access feature controls

**Status:** Proposed design  
**Related:** [Epic #71](https://github.com/jimboradley/Cartography/issues/71), [design issue #72](https://github.com/jimboradley/Cartography/issues/72)

## Decision summary

Cartography will expose early-access functionality through **server-evaluated, account-scoped capabilities**. A user's preference is attached to the authenticated Cartography user account, never to a workspace, list, browser, device, or shared session.

Stable is the default and the only experience when identity or flag state cannot be established. A single production backend continues to serve every user. Early access changes which explicitly gated capabilities that backend exposes; it does not select a different backend build or authorize a different database schema.

The first release should support one coarse-grained capability, `early_access`. Keep the storage and evaluation model extensible to a small allowlist of future capabilities, but do not introduce percentage rollouts, cohorts, experiments, targeting rules, or a general-purpose flag-management platform.

## Current identity and authentication model

The current application has two distinct operating modes:

- With `MULTI_USER=true` (and authentication enabled), accounts are stored in `users`. The user record has a stable integer primary key, username, display name, and global `is_admin` bit. Workspaces are separate shared-resource containers; membership and owner/member role are represented by `workspace_members`.
- Without multi-user mode, the application uses a persisted shared single-user password. A session authenticates access to the installation but does not identify a distinct person.

The `sessions` table stores a session ID and expiry. The workspace migration adds nullable `user_id` and `workspace_id` columns. Multi-user login creates a user session with both IDs; single-user login creates a session without a user ID. The authentication middleware loads the session and places it in request-local context. The current account/workspace helpers therefore provide a reliable account identity only for authenticated multi-user sessions.

Important boundaries:

- **Workspace is not identity.** Several people can share one workspace, and one user can belong to several workspaces. A workspace-level flag would expose early access to everyone in a household and is explicitly rejected.
- **Single-user mode has no person-level identity.** It must remain stable-only; do not infer identity from the shared password, cookie, IP address, or device.
- **Authentication-disabled mode has no authenticated user identity.** It must remain stable-only.
- **The REST API's static bearer-token authentication identifies an integration, not a user account.** API-token requests remain stable-only unless a future, separately designed user-delegation mechanism is added.
- Background workers and webhook delivery have no interactive user identity. They remain stable-only unless a future job explicitly carries a trusted initiating user identity and is designed to honor user capabilities.
- Existing workspace membership/role and global administrator status are authorization concepts, not early-access enrollment.

This makes the existing multi-user `sessions.user_id` the correct identity anchor. No new identity provider or user/workspace redesign is required.

## Preference and flag model

Use a dedicated table rather than adding feature-specific columns to `users`:

```sql
CREATE TABLE user_feature_flags (
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    feature_key TEXT NOT NULL,
    enabled INTEGER NOT NULL DEFAULT 0 CHECK (enabled IN (0, 1)),
    updated_at INTEGER NOT NULL DEFAULT (strftime('%s', 'now')),
    updated_by_user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    PRIMARY KEY (user_id, feature_key)
);
```

Design rules:

1. The subject is always `user_id`; never `workspace_id`.
2. No row means disabled. An explicit `enabled = 0` also means disabled. Only an explicit `enabled = 1` for a recognized key enables a capability.
3. The initial recognized key is `early_access`. Feature keys are defined in server code (an allowlist), not accepted as arbitrary client-controlled values.
4. The table is intentionally small. Do not add rollout percentages, groups, rule expressions, or per-workspace overrides.
5. Deleting a user removes that user's flags through the foreign key. A flag must never be copied to another user when memberships or workspaces change.
6. The preference is persistent across devices and sessions because it belongs to the account.

A separate table keeps the flag lifecycle distinct from account identity and provides a clean place for minimal change metadata. The schema addition must follow the schema-versioning and expand/contract work in #73 and #74 before production use.

## Evaluation and enforcement

### Server is authoritative

Add one centralized feature-capability evaluator. Its inputs are the authenticated request identity and a recognized feature key; callers must not pass a user ID supplied by a form, query parameter, request body, or browser storage.

For a normal authenticated multi-user browser request:

1. Authentication middleware validates the session.
2. The server obtains the user ID from the validated session.
3. The evaluator checks the global emergency kill switch.
4. It loads the user's flag from `user_feature_flags`.
5. It returns enabled only when the user ID is present, the feature key is recognized, the row exists with `enabled = 1`, the database lookup succeeds, and the kill switch is not active.

Missing identity, missing row, unknown key, invalid value, or lookup error must never grant early access. Apply this exact failure rule:

- Continue through the stable implementation only when that implementation can safely and completely serve the request without knowing the flag state.
- Otherwise, return an appropriate service error (for example, HTTP 503 for a temporarily unavailable flag store). Do not guess, partially execute, or silently select the early-access path.
- Treat malformed stored values and database read errors exactly like an unavailable flag store. Log the failure without exposing internals or secrets.

Do not cache capability evaluations in the initial implementation. Read the authoritative flag state for each evaluation. This avoids stale enrollment after revocation and keeps the kill switch independent of cached positive results. If caching is introduced later, it requires a separate design decision specifying a strict maximum TTL, cross-instance invalidation on every flag change, and a kill-switch check that cannot be bypassed by a cached result.

Every server behavior that is not safe for stable users must enforce the capability at the actual protected operation boundary: handlers, service operations, database reads/writes, and relevant websocket inbound and outbound message handlers. An authorization check only at request or connection entry is insufficient when the operation later performs additional protected work. For workspace-scoped broadcasts, evaluate the capability independently for each recipient using that recipient's authenticated user identity; do not authorize delivery solely from the originating request, workspace membership, or the sender's capability. Early-access-only event types and payload fields must never be delivered to stable recipients. If a broadcast contains both stable and early-access data, construct separate recipient-safe payloads rather than broadcasting the superset. Hiding a button or route in the browser is not an authorization or compatibility boundary. A client cannot activate a capability by changing HTML, JavaScript state, request parameters, or local storage.

For long-running, streaming, queued, or multi-step operations, re-evaluate capability before each subsequent early-access-only read, write, side effect, and outbound data chunk/event. If revocation is detected at a boundary, cancel or terminate the remaining early-access work, prevent admission of further protected units, and close or downgrade the connection as appropriate. A capability check and a later side effect are not automatically atomic: a disable can commit between them. Therefore define each protected unit as a short, bounded operation with an explicit admission point. A unit whose capability check succeeds before the disable transaction commits is already admitted and may complete; revocation prevents admission of the next unit. Do not promise that no side effect or output can occur after the wall-clock instant of the disable commit for a unit admitted earlier. Where a protected database operation can be kept in one transaction, serialize its authorization read and protected mutation in that transaction so the unit has a clear commit/ordering boundary. For external side effects and streaming output, re-check immediately before each bounded unit/chunk and document that an already-admitted unit may complete. A stable-safe portion may continue only if it can be cleanly separated without leaking early-access data or effects.

### Frontend presentation

Expose the server-computed capability set in the authenticated page bootstrap data (and the equivalent websocket/session initialization payload where relevant). Frontend code may use it to show/hide or explain early-access controls, but it is presentation only.

Do not persist authoritative flags in localStorage, IndexedDB, cookies, or the service worker. Do not trust a capability value sent back by the client. On account/session changes, reload the server-provided capability set. If it is absent or malformed, render the stable experience.

### Non-user execution paths

- Single-user sessions: stable-only.
- `DISABLE_AUTH=true`: stable-only.
- API bearer-token requests: stable-only.
- Webhooks, scheduled/background work, and server startup: stable-only.
- A future operation initiated by a user may use that user's capability only if the server propagates the authenticated user ID through a trusted server-side job context. Never infer it from untrusted payload fields.

## Enrollment, disable, and administration

Enrollment is an explicit administrator action against one existing account. The initial UI should be a simple account-level toggle on the existing account-management surface; it should clearly identify the affected username and explain that this changes that account's experience across all its workspaces and devices.

- Only a global administrator (`users.is_admin`) may enable or disable another user's early-access flag.
- Workspace owners/members do not gain flag-management authority merely by owning or sharing a workspace.
- Do not offer self-service enrollment in the first iteration.
- Disabling a user's flag takes effect at the next protected-unit admission check after the disable transaction commits. Do not store a positive capability snapshot for the lifetime of a WebSocket. Re-evaluate the authenticated user's capability against the database before every inbound message that invokes early-access behavior and before sending any early-access-only outbound event or payload. Also re-evaluate before each later protected step, side effect, or streamed chunk in an operation already in progress. A bounded protected unit admitted before the disable commits may finish; do not claim that revocation retroactively cancels an already-admitted atomic unit. After the next check observes the disabled flag, stop admitting early-access work, cancel remaining units, prevent further protected reads/writes/output, and close the connection with a documented policy close code (or force a reconnect into the stable session); never continue using the capability from the connection handshake. If the flag lookup fails, suppress early-access behavior and close the connection when its stable behavior cannot safely continue.
- The flag mutation must commit before revocation is considered complete. Each protected-unit admission boundary re-reads authoritative state and evaluations are not cached, covering connections handled by another backend process; no process-local socket registry is the sole revocation mechanism. A local registry may be used only as an optimization to proactively close sockets. Add tests that disable a user during an in-flight multi-step or streaming operation: a unit admitted before commit may finish, but the next unit must be denied and no later early-access-only reads, writes, side effects, or output may be admitted. Add workspace-broadcast tests proving that an enrolled sender cannot cause early-access-only payloads to reach a non-enrolled recipient in the same workspace.
- The enrollment mutation endpoint must independently authenticate the actor and verify `users.is_admin` server-side for every request. Never rely on the visibility or disabled state of the admin UI.
- The first intended participant can be explicitly enabled by an administrator after the backend and compatibility gates are deployed. No user is opted in by default, including existing administrators.

Flag changes must update `enabled`, `updated_at`, and `updated_by_user_id` in one database transaction/atomic upsert. The `DEFAULT` on `updated_at` only covers initial insertion; every subsequent enable or disable must explicitly set `updated_at` (UTC Unix seconds) and the authenticated administrator's ID. The mutation must not leave the flag value changed while its metadata remains stale, or vice versa. A separate audit-log subsystem is not required for this first iteration; administrative changes should still be visible in normal application logs without logging secrets.

## Emergency disable and rollback

Provide an operator-controlled global kill switch, `EARLY_ACCESS_KILL_SWITCH`, read once at process startup. After trimming and case-folding, accept only the literal values `true` and `false`. An unset or empty value means disabled (`false`); `true` enables the switch and `false` disables it. Any other non-empty value is invalid configuration: fail process startup/readiness rather than silently treating a typo as `false`. The switch is off by default. The evaluator checks the process's effective switch value on every evaluation, before consulting the user's flag, and a true value always returns stable. The switch must not require a database migration or a flag-table write and must never be masked by cached state (the initial implementation has no capability cache). Add parser tests for unset, empty, whitespace, case variants of true/false, and malformed values.

This is a startup-snapshotted environment setting, not a dynamically reloaded value. The emergency runbook must therefore: (1) enumerate every backend instance/replica, including unhealthy, replacing, or temporarily out-of-rotation instances that could rejoin; (2) remove/drain all instances from serving traffic; (3) set `EARLY_ACCESS_KILL_SWITCH=true` for every instance; (4) restart every instance; (5) verify a machine-readable per-instance diagnostic/readiness field reporting the effective parsed value as `true` and the instance identity; and only then (6) restore traffic. An instance with an unknown, missing, or unverified effective value must fail readiness and must not receive traffic. Do not use a rolling restart that leaves old instances serving requests while new instances have the switch enabled. Before restoring traffic, reconcile the complete deployment inventory against the set of verified instances; any instance not verified must remain stopped/quarantined and must not be allowed to rejoin automatically. Document the exact platform-specific commands and the method for enumerating all replicas in deployment documentation.

This gives two independent controls:

- Per-user disable: an administrator turns off one account's enrollment.
- Global emergency disable: an operator turns off all early-access capabilities immediately, without changing individual preferences.

Turning off a feature is not the same as rolling back the backend. If the candidate backend itself is unhealthy or incompatible, use the release rollback procedure from #76 and the database recovery rules from #77. Never assume reverting the application binary reverses a database migration.

## Failure and safety matrix

| Condition | Required result |
|---|---|
| Existing account, no flag row | Stable |
| New account | Stable |
| Flag explicitly disabled | Stable |
| Unknown feature key | Stable / unsupported |
| Missing or invalid session user ID | Stable |
| Single-user shared-password session | Stable |
| Authentication disabled | Stable |
| API bearer token without delegated user identity | Stable |
| Flag database unavailable or malformed value | Stable path only if independently safe; otherwise service error; never early access |
| Flag lookup fails during WebSocket use | Suppress early-access behavior; close connection if stable continuation is unsafe |
| Per-user flag changed while WebSocket is connected | Re-read before each gated inbound/outbound operation; no stale handshake capability |
| Kill switch enabled on a process | Every evaluation on that process returns stable; all instances must be drained/restarted/verified before traffic resumes |
| Invalid non-empty kill-switch configuration | Process fails startup/readiness; it must not silently interpret malformed configuration as disabled |
| Kill-switch state unknown or unverified for an instance | Instance is not ready and must not receive traffic or rejoin the serving pool |
| Enrollment revoked during an in-flight operation | A protected unit admitted before the disable commit may finish; the next admission check denies further protected units and remaining work is cancelled or terminated |
| Per-user flag disabled | Stable on next evaluation; refresh/close stale websocket state |
| Global kill switch enabled | Stable for every user |
| User/workspace membership changes | No effect on enrollment |

## Dependencies and implementation sequence

This issue defines the design; it does not add the table, UI, or feature gates. Follow-on implementation should proceed in this order:

1. **#73 — schema versioning/startup compatibility:** establish the migration/versioning mechanism before adding the flag table to production.
2. **#74 — expand/contract policy:** document and enforce the migration rules that keep the current stable build compatible.
3. **#84 — Implement user-scoped early-access feature controls:** add the table and DB operations; implement the centralized server evaluator and kill switch; expose read-only capabilities to browser/websocket bootstrap; add admin-only enrollment controls; enforce gates at server boundaries and per recipient for workspace broadcasts; define and test protected-unit admission/linearization semantics for revocation; add tests for the failure matrix, live WebSocket revocation, mixed-enrollment workspace broadcasts, kill-switch startup/readiness/instance diagnostics, atomic metadata updates, and database failures. Verify that SQLite foreign-key enforcement (`PRAGMA foreign_keys = ON`) is enabled on every connection/pool connection used by the application, not merely on one initialization connection. Add a test that deleting a user cascades to their feature-flag rows and that the `updated_by_user_id` deletion behavior is correct.
4. **#75 and its children #79–#81:** use the stable fixture and cross-version compatibility suite to prove that the new schema and candidate behavior remain safe for the stable compatibility target.
5. **#76–#78:** complete promotion, incompatible-change, and HA isolation/recovery procedures before enabling production enrollment.

Do not enable any production early-access account until the required schema, compatibility, CI, and deployment safeguards from epic #71 are in place.

## Acceptance criteria mapping

- In-flight revocation: protected work is divided into bounded units with explicit admission checks; a unit admitted before the disable transaction commits may complete, while the next unit is denied. Tests prove no later protected unit is admitted after revocation is observed.
- Workspace broadcasts: every recipient is independently authorized; stable recipients never receive early-access-only event types or payload fields, including when the sender is enrolled.
- Kill-switch configuration and operations: malformed non-empty values fail startup/readiness, and every instance exposes a machine-readable diagnostic containing instance identity and the effective parsed kill-switch value. Readiness fails when configuration is invalid or the effective state cannot be verified; deployment automation/runbooks must verify every serving or rejoin-eligible instance before restoring traffic.

- Current identity model and limitations: documented above.
- Per-user, not per-workspace enrollment: dedicated `user_id` key and explicit workspace rejection.
- Stable default: absent/invalid identity or preference always resolves to stable.
- Server/frontend responsibilities: server evaluator is authoritative; frontend capabilities are presentation-only.
- Enable/disable/emergency rollback: administrator toggle, per-user disable, and a startup-snapshotted global kill switch with an all-instances drain/restart/verify procedure are defined.
- Dependencies and follow-on work: implementation sequence and prerequisites are listed above.
