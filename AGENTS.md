# Cartography contributor and coding-agent instructions

## Project shape

- Cartography is a Go web application derived from Koffan.
- Server-side code and HTTP handlers are in Go.
- HTML templates are in `templates/`; Tailwind source is in `tailwind/`; generated CSS is `static/app.css`.
- Browser-side behavior and offline synchronization live in the static assets and are covered by Node tests and browser tests.
- The Home Assistant add-on packaging and branding live in the separate `jimboradley/cartography-home-assistant` repository.
- Preserve upstream attribution and license terms. Do not remove or weaken the Commons Clause notice.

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
