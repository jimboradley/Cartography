# Cartography development

## Fast local checks

Requirements: Go 1.26.6, Node.js 22, and npm.

```sh
npm ci
npm run build:css
npm test
go test ./...
go build ./...
```

## Run an isolated production-like container

Build the same Docker image used by the browser CI job:

```sh
docker build --tag cartography-e2e .
docker run --rm --name cartography-e2e \
  --publish 8080:8080 \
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

## Home Assistant packaging

The Home Assistant add-on definitions and Dockerfiles are maintained in [cartography-home-assistant](https://github.com/jimboradley/cartography-home-assistant). The application CI now builds its test add-on against the exact application commit being checked, then verifies that the packaged container starts and serves its login page.

The Home Assistant test add-on uses a pinned application commit for reproducibility. Update that pin deliberately when preparing a new test build; do not assume that changing the application repository's `main` branch automatically updates an already-built add-on.
