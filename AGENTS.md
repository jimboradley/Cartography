# Cartography contributor and coding-agent instructions

## Project shape

- Cartography is a Go web application derived from Koffan.
- Server-side code and HTTP handlers are in Go.
- HTML templates are in `templates/`; Tailwind source is in `tailwind/`; generated CSS is `static/app.css`.
- Browser-side behavior and offline synchronization live in the static assets and are covered by Node tests and browser tests.
- The Home Assistant add-on packaging and branding live in the separate `jimboradley/cartography-home-assistant` repository.
- Preserve upstream attribution and license terms. Do not remove or weaken the Commons Clause notice.

## Architecture boundary: core versus integrations

Cartography's core must remain deployment-platform agnostic. Home Assistant is one integration and distribution target, not an architectural dependency or the assumed runtime.

- Keep application behavior in this repository: authentication, authorization, business rules, persistence, migrations, HTTP/API behavior, UI, and application lifecycle.
- Keep platform-specific packaging and orchestration in the relevant integration repository. For Home Assistant, that includes add-on metadata, Supervisor options, ingress configuration, HA service/API interactions, lifecycle hooks, storage mounts, backups, and HA-specific health checks.
- The core must build, test, and run independently without Home Assistant installed, configured, or reachable.
- Do not add Home Assistant libraries, imports, API calls, Supervisor assumptions, HA-specific startup branches, or HA-specific configuration names to core application code.
- Core configuration and deployment interfaces must be generic and documented. Environment variables such as `DB_PATH` are acceptable when they describe application needs rather than a particular host. An integration translates its platform's settings into those generic interfaces.
- Do not make core behavior conditional on which integration launched it. If a capability is genuinely platform-specific, implement it in the integration or define a narrow, platform-neutral interface that the core can use without knowing the host.
- Keep core unit, integration, and browser tests in this repository. Keep tests of platform packaging, platform lifecycle, platform configuration translation, and platform-specific persistence mounts in the integration repository.
- When changing a core interface used by integrations, document the contract and consider all known integration consumers. Do not move integration-specific concerns into core merely to simplify one integration.

A useful test of this boundary: a person should be able to deploy and use Cartography without knowing that the Home Assistant add-on exists. Conversely, the Home Assistant add-on should be able to package and configure Cartography through its documented generic interfaces without forking or embedding core application logic.

## Before changing code

1. Read the relevant implementation and its existing tests.
2. Identify the user-visible workflow and any offline, synchronization, API, or persistence paths it touches.
3. Check the current branch and working tree. Do not overwrite unrelated user changes.
4. Prefer the smallest complete change. Avoid opportunistic refactors and unrelated formatting.

## Required verification

Run the checks relevant to the change. `scripts/verify.sh` runs all of the following in order and stops at the first failure, naming the failing step:

- `npm ci`
- `npm run build:css`
- `npm test`
- `go test ./...`
- `go build ./...`

For UI, responsive-layout, drag-and-drop, offline, or browser-interaction changes, also run the browser suite against a fresh production Docker image. The CI workflow installs Playwright 1.58.2 and runs `node --test e2e/*.test.cjs` against an isolated container. `scripts/verify.sh --browser` runs the standard checks followed by that browser suite. See `DEVELOPMENT.md` for requirements and manual commands.

For changes to Home Assistant packaging, branding, add-on configuration, or startup behavior, also verify the corresponding add-on build and startup smoke test in `jimboradley/cartography-home-assistant`.

**Database changes:** Before changing persistent schema, stored data, migration behavior, or database compatibility, read `docs/expand-contract-migration-policy.md`. Every such PR must include a **Migration impact** section identifying the change phase, stable compatibility build, candidate build, data/read/write transition, bounded backfill and restart behavior, rollback/recovery plan, and relevant compatibility tests. Do not contract schema while the stable rollback target remains supported. A coordinated incompatible upgrade requires explicit approval and its documented operational gates.

Report exactly which checks ran and which did not. Never describe a build as browser-tested unless the browser suite actually ran.

## Test discipline

- Add a focused regression test for each confirmed bug fix.
- Add tests for primary behavior and meaningful failure/edge cases when introducing a feature.
- Prefer assertions about user-visible behavior and externally observable outcomes.
- Do not test private implementation details unless they protect an important invariant.
- Do not add large batches of tests without a clear coverage gap.
- Never delete, skip, weaken, or rewrite a failing test merely to make CI green. Fix the underlying issue or explain why the test is invalid.
- Keep tests isolated. Use temporary databases, unique test records, and disposable containers.
- Do not point tests at a household or production database.

## Data and compatibility safety

- Treat SQLite migrations, offline storage, synchronization, and API compatibility as high-risk areas.
- Preserve existing data and backward compatibility unless the task explicitly calls for a breaking change.
- Inspect all call sites before changing shared data structures, routes, or response formats.
- Do not silently change ordering, completion, or synchronization semantics.
- Do not deploy to a user's Home Assistant instance or alter production configuration without explicit approval.

## Git and review

- Work on a focused feature or maintenance branch; do not commit directly to `main`.
- Keep each PR scoped to one coherent outcome.
- Do not force-push shared branches or rewrite history.
- Review the complete diff for unintended changes before requesting review.
- Address actionable correctness, regression, security, accessibility, and maintainability findings.
- Re-run affected checks after every fix.
- Do not merge unless required CI checks pass and the user has authorized the merge.
- For issue-to-PR work with a separate coder and reviewer, follow [`docs/agent-workflow.md`](docs/agent-workflow.md): handoff template, independent review checklist, fix → re-review → CI sequence, and when to split PRs.

## Completion report

Summarize:

1. What changed.
2. Which files and workflows were affected.
3. Exact checks run and their results.
4. Any checks not run and why.
5. Remaining risks or follow-up work.
