# Cartography development

## Fast local checks

Requirements: Go 1.26.6, Node.js 22, npm, and Bash. The script has been exercised on Linux; on Windows use a Bash shell such as Git Bash or WSL.

Run the standard pre-PR checks with one command from the repository root:

```sh
scripts/verify.sh
```

It runs these steps in the same order as the CI `unit` job, prints a `==> [verify]` banner before each one, and stops at the first failure with a non-zero exit code and a `FAILED at step: ...` line naming the step:

```sh
npm ci
npm run build:css
npm test
go test ./...
go build ./...
```

`npm ci` reinstalls `node_modules` from `package-lock.json`, so the script does not depend on previously installed packages. `npm run build:css` regenerates `static/app.css`; if the result differs from the committed file the script prints a note (CI does not fail on this), and you should commit the regenerated file when your change affects templates or Tailwind sources.

`scripts/verify.sh` does not run the browser suite. Run it with `--browser` to add it (see below). Run the script before opening a PR and again after review fixes. CI remains authoritative.

## Run the full browser suite with one command

```sh
scripts/verify.sh --browser
```

After the standard checks, this mirrors the CI `browser` job:

1. Installs Playwright 1.58.2 into a cache directory outside the repository (default `~/.cache/cartography-verify/playwright-1.58.2`, override with `CARTOGRAPHY_PLAYWRIGHT_PREFIX`) and runs `playwright install chromium`. A different globally installed Playwright version is not used.
2. Builds a fresh production Docker image from the `Dockerfile`.
3. Starts an isolated container with `DISABLE_AUTH=true` and a disposable database at `/data/shopping.db`, published on `127.0.0.1:8080` (override with `CARTOGRAPHY_E2E_PORT`). The script fails before building anything if that port is already in use.
4. Waits up to 60 seconds for `/login`, then runs `node --test e2e/*.test.cjs` against it, with a 5-minute timeout when the `timeout` command is available (it is not installed by default on macOS; the script warns and runs without the limit).

The image and container names include the script's process ID, so concurrent runs do not collide (use different `CARTOGRAPHY_E2E_PORT` values for concurrent runs). Both are removed when the script exits, whether it passes, fails, or is interrupted. Application logs are printed if the browser tests fail.

Requirements: a running Docker daemon, `curl`, and network access to download the Playwright package and Chromium. On Linux, Chromium also needs system libraries; install them once with `sudo npx playwright@1.58.2 install-deps chromium` (CI does this with `playwright install-deps chromium`).

The sections below describe the same steps manually.

## Run an isolated production-like container

Build the same Docker image used by the browser CI job:

```sh
docker build --tag cartography-e2e .
docker run --rm --name cartography-e2e \
  --publish 127.0.0.1:8080:8080 \
  --env PORT=8080 \
  --env DISABLE_AUTH=true \
  --env DB_PATH=/data/shopping.db \
  cartography-e2e
```

This uses a disposable container filesystem and database. Do not mount a household database into a test container.

## Run browser tests

The CI workflow currently pins Playwright 1.58.2. Install the same version and its Chromium browser once on your development machine:

```sh
npm install --global playwright@1.58.2
playwright install chromium
```

In Git Bash:

```sh
export NODE_PATH="$(npm root --global)"
node --test e2e/*.test.cjs
```

In PowerShell:

```powershell
$env:NODE_PATH = npm root -g
node --test e2e/*.test.cjs
```

Keep the isolated application container running in another terminal. Set `BASE_URL` if it is listening somewhere other than `http://127.0.0.1:8080`.

## Security scanning

Dependabot version updates (`.github/dependabot.yml`) check Go modules, npm packages, and GitHub Actions weekly. Minor and patch updates are grouped into one pull request per ecosystem. Major updates arrive as individual pull requests, except for GitHub Actions, where major bumps are grouped into one pull request because workflows pin major tags. Nothing is merged automatically: review each update and let CI pass first.

Dependabot alerts and Dependabot security updates are separate repository settings (Settings, Code security) that the repository owner can enable; this configuration only sets up version updates.

Some versions are not managed by Dependabot and must be updated by hand:

- The Docker base images. The `Dockerfile` takes their tags from the `GO_VERSION`, `ALPINE_VERSION`, and `NODE_VERSION` build arguments, which Dependabot does not resolve. Keep `GO_VERSION` in step with `go.mod`, `ci.yml`, and `codeql.yml`.
- The Playwright version pinned in `.github/workflows/ci.yml` (and in the commands above).

CodeQL (`.github/workflows/codeql.yml`) analyzes Go, JavaScript, and the GitHub Actions workflows on pull requests, pushes to `main`, and once a week. Go is built manually with `go build ./...` using the same Go version as CI.

CodeQL skips these paths, because they are not code maintained in this repository:

- `node_modules/`: third-party packages installed by npm. They are not part of the checkout and are kept current by Dependabot version updates rather than analyzed by code scanning.
- `static/*.min.js` (Alpine.js, the Alpine collapse plugin, htmx, SortableJS): vendored, minified upstream libraries. Findings in them cannot be fixed here and would only add noise; they are updated by replacing the upstream file.
- `static/app.css`: generated by Tailwind from `tailwind/`; it contains no executable code.

## Home Assistant packaging

The Home Assistant add-on definitions and Dockerfiles are maintained in [cartography-home-assistant](https://github.com/jimboradley/cartography-home-assistant). The application CI now builds its test add-on against the exact application commit being checked, then verifies that the packaged container starts and serves its login page.

The Home Assistant test add-on CI pins both the application commit and the Home Assistant packaging commit, including the branding assets used during the build. Update the packaging revision deliberately when preparing a new test build.

After CI succeeds on `main`, `.github/workflows/notify-home-assistant.yml` can send a `cartography-main-green` event so that the Home Assistant repository opens a PR pinning the production add-on to that exact commit. This is opt-in. Without the `HA_DISPATCH_TOKEN` secret the workflow does nothing, and the Home Assistant repository's daily scheduled run picks up `main` instead. That is the default setup and needs no cross-repository secret.

To opt in, create a fine-grained token limited to `jimboradley/cartography-home-assistant` with **Contents: Read and write**, which GitHub requires for `repository_dispatch`. Give it a short expiry. That permission is effectively push access to the Home Assistant repository, so also make sure its `main` branch protection or ruleset cannot be bypassed. Nothing is merged or deployed automatically; see that repository's README section "Automated add-on update PRs".

## Database migration policy

Every PR that changes persistent schema or stored data must include a **Migration impact** section and follow [the expand/contract migration policy](docs/expand-contract-migration-policy.md). That policy defines stable-build compatibility, safe expand/transition/contract sequencing, bounded restartable backfills, rollback/recovery, coordinated-upgrade approval, and required validation. The current legacy migration gaps are documented there.
