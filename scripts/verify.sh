#!/usr/bin/env bash
# Run the standard pre-PR checks in the same order as the CI "unit" job.
#
# Usage:
#   scripts/verify.sh            # npm ci, CSS build, JS tests, Go tests, Go build
#   scripts/verify.sh --browser  # the above, then the Docker + Playwright browser suite
#
# CI (.github/workflows/ci.yml) remains authoritative. See DEVELOPMENT.md.
set -euo pipefail

PLAYWRIGHT_VERSION="1.58.2"

usage() {
    sed -n '2,8p' "$0" | sed 's/^# \{0,1\}//'
}

run_browser=false
for arg in "$@"; do
    case "$arg" in
        --browser) run_browser=true ;;
        -h|--help) usage; exit 0 ;;
        *) echo "verify.sh: unknown argument: $arg" >&2; usage >&2; exit 2 ;;
    esac
done

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

current_step=""
step() {
    current_step="$1"
    printf '\n==> [verify] %s\n' "$current_step"
}

cleanup_actions=()
cleanup() {
    local i
    for (( i=${#cleanup_actions[@]}-1; i>=0; i-- )); do
        eval "${cleanup_actions[$i]}" || true
    done
}

on_exit() {
    local status=$?
    if [ "$status" -ne 0 ] && [ -n "$current_step" ]; then
        printf '\n==> [verify] FAILED at step: %s (exit %s)\n' "$current_step" "$status" >&2
    fi
    cleanup
    exit "$status"
}
trap on_exit EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

require_command() {
    if ! command -v "$1" >/dev/null 2>&1; then
        echo "verify.sh: required command not found: $1" >&2
        return 1
    fi
}

step "Check required tools"
require_command npm
require_command node
require_command go
echo "node $(node --version), npm $(npm --version), $(go version)"

step "Install JavaScript dependencies (npm ci)"
npm ci

step "Build CSS (npm run build:css)"
npm run build:css
# CI rebuilds the CSS but does not compare it with the committed file, so a
# difference is reported here rather than treated as a failure.
if git rev-parse --is-inside-work-tree >/dev/null 2>&1 \
    && ! git diff --quiet -- static/app.css; then
    echo "verify.sh: note: static/app.css differs from the committed version after the build." >&2
    echo "verify.sh: commit the regenerated file if your change affects templates or Tailwind sources." >&2
fi

step "Run JavaScript tests (npm test)"
npm test

step "Run Go tests (go test ./...)"
go test ./...

step "Build Go application (go build ./...)"
go build ./...

if [ "$run_browser" != true ]; then
    current_step=""
    printf '\n==> [verify] Standard checks passed. Browser suite not run (use --browser).\n'
    exit 0
fi

# Browser suite: mirrors the CI "browser" job using a fresh production image,
# an isolated container with a disposable database, and Playwright $PLAYWRIGHT_VERSION.
port="${CARTOGRAPHY_E2E_PORT:-8080}"
suffix="$$"
image="cartography-verify:$suffix"
container="cartography-verify-$suffix"
base_url="http://127.0.0.1:$port"
playwright_prefix="${CARTOGRAPHY_PLAYWRIGHT_PREFIX:-${XDG_CACHE_HOME:-$HOME/.cache}/cartography-verify/playwright-$PLAYWRIGHT_VERSION}"

step "Check browser-suite tools"
require_command docker
require_command curl
docker info >/dev/null
if (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; then
    echo "verify.sh: port $port on 127.0.0.1 is already in use; stop that service or set CARTOGRAPHY_E2E_PORT to a free port" >&2
    exit 1
fi

step "Install Playwright $PLAYWRIGHT_VERSION and Chromium"
installed_version="$(node -p 'require(process.argv[1]).version' \
    "$playwright_prefix/node_modules/playwright/package.json" 2>/dev/null || true)"
if [ "$installed_version" != "$PLAYWRIGHT_VERSION" ]; then
    mkdir -p "$playwright_prefix"
    npm install --prefix "$playwright_prefix" --no-save --no-audit --no-fund "playwright@$PLAYWRIGHT_VERSION"
fi
"$playwright_prefix/node_modules/.bin/playwright" install chromium

step "Build production Docker image ($image)"
cleanup_actions+=("docker image rm --force '$image' >/dev/null 2>&1")
docker build --tag "$image" .

step "Start isolated application container ($container on $base_url)"
cleanup_actions+=("docker rm --force '$container' >/dev/null 2>&1")
docker run --detach --name "$container" \
    --publish "127.0.0.1:$port:8080" \
    --env PORT=8080 \
    --env DISABLE_AUTH=true \
    --env DB_PATH=/data/shopping.db \
    "$image" >/dev/null

step "Wait for application"
ready=false
for _ in $(seq 1 30); do
    if curl --fail --silent --max-time 5 "$base_url/login" >/dev/null; then
        ready=true
        break
    fi
    sleep 2
done
if [ "$ready" != true ]; then
    docker logs "$container" || true
    echo "verify.sh: application did not become ready at $base_url" >&2
    exit 1
fi

step "Run browser tests (node --test e2e/*.test.cjs)"
timeout_cmd=()
if command -v timeout >/dev/null 2>&1; then
    # --foreground keeps the tests in the terminal's process group so Ctrl-C reaches them.
    timeout_cmd=(timeout --foreground 5m)
else
    echo "verify.sh: warning: 'timeout' not found; running browser tests without the 5-minute limit CI uses" >&2
fi
e2e_status=0
${timeout_cmd[@]+"${timeout_cmd[@]}"} env NODE_PATH="$playwright_prefix/node_modules" BASE_URL="$base_url" \
    node --test e2e/*.test.cjs || e2e_status=$?
if [ "$e2e_status" -ne 0 ]; then
    if [ "$e2e_status" -eq 124 ] && [ "${#timeout_cmd[@]}" -gt 0 ]; then
        echo "verify.sh: browser tests timed out after 5 minutes" >&2
    fi
    echo "verify.sh: application logs:" >&2
    docker logs "$container" >&2 || true
    exit "$e2e_status"
fi

current_step=""
printf '\n==> [verify] Standard checks and browser suite passed.\n'
