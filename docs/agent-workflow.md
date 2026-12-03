# Issue-to-PR workflow

How an orchestrator, a coder, and an independent reviewer take a GitHub issue to a merge-ready pull request. It complements [`AGENTS.md`](../AGENTS.md), whose rules still apply in full.

Scale it to the change. For a trivial change (a typo, a comment, a one-line obvious fix), a one-sentence handoff and a quick review of the diff are enough; use the templates below when they help, not as ceremony.

## 1. Coder handoff

The orchestrator gives the coder a short handoff. Copy and fill in:

```markdown
- Issue / branch: #<N>, <branch>
- Problem / outcome: <what is wrong or missing, and what the user should see afterwards>
- Acceptance criteria:
  - [ ] <observable, checkable behaviour>
- Areas and constraints: <files, packages, workflows likely involved; compatibility, data, or offline/sync constraints>
- Regression risks: <behaviour nearby that could break>
- Required verification: <which checks from AGENTS.md "Required verification" apply, plus any targeted test>
- Out of scope: <related work not to do in this PR>
```

Take acceptance criteria from the issue. Where the issue is ambiguous, say so in the handoff rather than guessing silently.

## 2. Independent review

The reviewer is separate from the coder and does not rely on the coder's summary.

1. **Before reading the diff**, read the issue and the affected product behaviour, and write down the expected behaviour and acceptance criteria in your own words.
2. List the edge cases worth probing: empty, duplicate, and boundary inputs; offline and synchronization paths; multi-user/workspace scoping; migrations and existing data; API compatibility; accessibility and narrow layouts, as relevant.
3. Read the complete diff and check it against your own criteria, not the PR description. Look for unrelated changes.
4. Exercise the listed edge cases yourself: run the relevant tests and checks, reproduce the behaviour where feasible, and for a bug fix confirm the new test fails without the fix.
5. Check that tests cover the primary behaviour and the risky edge cases, and that no test was skipped or weakened.
6. Confirm the required checks actually ran (in CI or by running them yourself) and match the change.
7. Report findings with severity (blocking / non-blocking), location, and the expected versus actual behaviour. State explicitly when there are no blocking findings.

## 3. Fix, re-review, CI

1. The coder fixes blocking findings, and addresses or explicitly declines (with reasoning) non-blocking ones, on the same branch with new commits (no force-push) and re-runs the affected checks.
2. The reviewer re-reviews the fix commits and confirms each finding is resolved without introducing new problems. Repeat until there are no blocking findings. If coder and reviewer disagree on a finding, record both positions in the PR and let the user decide.
3. Required CI checks pass on the final commit.
4. Merge only with the user's authorization, as `AGENTS.md` requires.

## Splitting work

Split an issue into separate PRs when the parts are independently deliverable: each can be reviewed, tested, and released on its own and leaves `main` working. Do not split tightly coupled changes (for example a schema change and the code that depends on it) just to make PRs smaller, and do not apply fixed line-count limits; size follows from one coherent outcome per PR.
