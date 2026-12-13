# Home Assistant test-channel automation

Cartography's `.github/workflows/notify-home-assistant.yml` requests an
event-driven test-channel sync after the complete `CI` workflow succeeds for
a push to `jimboradley/Cartography:main`.

## Credential setup

Create a **fine-grained personal access token** for the account that owns or
administers the Home Assistant companion repository:

1. Set **Resource owner** to `jimboradley`.
2. Under **Repository access**, select only
   `jimboradley/cartography-home-assistant`.
3. Under **Repository permissions**, grant **Contents: Read and write**.
   GitHub requires this permission for the repository-dispatch endpoint. Do
   not grant Actions, administration, pull-request, or other permissions.
4. Give the token an expiry and rotate it before it expires.
5. In `jimboradley/Cartography`, open **Settings → Secrets and variables →
   Actions → Repository secrets** and add a secret named
   `HA_DISPATCH_TOKEN` containing the token.

The token is used only by the post-CI `workflow_run` job. That job has no
checkout step and declares `permissions: {}`; it runs only when the completed
workflow is a successful push from this same repository's `main` branch.
Pull-request, failed, cancelled, and non-main runs do not receive or use the
secret. The token is passed to `gh` through an environment variable and is
never printed.

## Event and safety behavior

- The dispatcher waits for the entire `CI` workflow to complete successfully;
  it does not run from an individual job finishing early.
- It sends the `cartography-main-green` repository-dispatch event to the HA
  companion, including the triggering commit SHA for traceability.
- The HA companion's `.github/workflows/sync-release-channels.yml` remains
  responsible for resolving upstream `main`, verifying the required GitHub
  Actions check runs, and building/smoke-testing the test add-on before
  publishing its test-channel pin.
- The HA workflow's concurrency group and compare-before-publish behavior make
  repeated dispatches safe. Its five-minute schedule remains enabled as a
  fallback for missing events or temporary token/configuration problems.
- If `HA_DISPATCH_TOKEN` is absent, the dispatcher logs a notice and exits
  successfully; scheduled synchronization remains available. If the token is
  expired, revoked, or lacks permission, the dispatch request fails and the
  workflow reports that failure rather than silently treating it as a skip.

## Validation

After configuring the secret, push a commit to Cartography `main` and wait
for the `CI` workflow to complete successfully. The **Notify Home Assistant
add-on** workflow should then complete with a successful dispatch, and the HA
companion's **Sync Cartography release channels** workflow should start with
the `repository_dispatch` event. Confirm the HA run checks upstream required
checks and only advances the test channel after its own build and smoke test
pass.

A failed or cancelled CI run, or a CI run for any other branch or event, must
not start the HA sync.
