# Rendering contract

Cartography currently has two production HTML renderers for shopping-list
items and sections. They intentionally produce equivalent user-facing
structures, but they are not one shared template:

- Go templates under `templates/partials/` render the initial online page and
  server responses used for partial updates.
- HTMX requests and swaps server-rendered fragments into the online document.
  The server remains the source of truth for those fragments.
- Alpine owns client-side interaction state and event handling in the rendered
  document (for example, disclosure state, inline editing, quick-add controls,
  and visibility). Alpine expressions are part of the renderer contract, not
  a separate HTML renderer.
- `static/offline-view.js` renders item and section fragments when offline
  changes need to be shown without a server response. Its output uses the
  same public DOM hooks and Alpine-facing actions as the online templates.
- The offline queue/reconnection flow synchronizes locally queued changes with
  the server and refreshes/reconciles the online view. It must not depend on
  the server being reachable to render or operate the offline list.

## Ownership boundaries

| Concern | Owner |
| --- | --- |
| Initial online HTML | Go templates |
| Online partial HTML after HTMX requests | Go templates, inserted by HTMX |
| In-document interaction and transient UI state | Alpine |
| Offline item/section HTML | `static/offline-view.js` |
| Durable data and synchronization result | Go server/API and the offline queue |
| Compatibility between online and offline fragments | Semantic parity tests |

The Go templates and offline renderer both own markup for item rows and
section groups. This is the principal duplication. They independently encode
root IDs and data attributes, checkbox semantics, item text/quantity,
completion grouping, action hooks, accessible names, and section controls.
There are also smaller differences that are intentional or implementation
specific: the online templates can use HTMX for server mutations, while the
offline renderer must call local Alpine handlers; offline sections retain
some hidden containers to support local state and visibility behavior.

## Maintenance strategy

Keep the two renderers independent at runtime for now. A shared HTML/template
runtime would either require shipping a Go-template interpreter to the browser
or move offline rendering onto a different runtime, increasing complexity and
risking offline reliability. A wholesale rewrite or a generated-template
pipeline is not justified by the current scope.

Instead, treat the semantic DOM contract as the shared interface:

1. Keep corresponding item and section structures aligned in the Go partials
   and `OfflineView`.
2. Add semantic parity assertions in Go tests that render the production Go
   templates and invoke the production JavaScript renderer with equivalent
   fixtures. Assert meaningful DOM structure, state, labels, and action hooks;
   do not require byte-for-byte HTML equality.
3. Keep offline-only behavior covered by the Node test suite, and keep the
   online HTTP/HTMX path covered by Go integration tests where practical.
4. When a change intentionally differs between online and offline behavior,
   document the reason and test the observable behavior in both modes.

PR #38 established the first automated semantic parity layer for item rows,
section grouping, completion state, action hooks, and accessibility-related
attributes. Future parity changes should extend those production-renderer
tests rather than add a second set of source-text-only checks.

## Evaluation: should item and section markup be shared?

The duplication is real, but the two renderers do not implement the same
execution contract. The Go templates emit server-owned mutation forms and
HTMX targets, while the offline renderer must emit locally actionable Alpine
markup and remain usable without a server. Their item and section structures
overlap semantically, but their event wiring, state lifecycle, and some
containers are intentionally different.

Three possible reductions were considered:

- **A browser-side Go-template runtime:** rejected. It would add a template
  runtime and a second way to execute server templates in the browser, while
  still leaving online-only and offline-only behavior to be expressed
  conditionally.
- **A generated/shared HTML template source:** rejected for this increment.
  It would introduce a build-time generation pipeline, generated-file
  ownership, and debugging indirection for a relatively small number of
  fragments. There is no demonstrated reduction in total complexity.
- **Shared presentation constants or fragments:** not currently justified.
  Most duplicated markup is not a stable, behavior-free fragment: it embeds
  renderer-specific Alpine expressions, server actions, data serialization,
  and accessibility state. Extracting fragments would either duplicate the
  conditional logic in a new location or obscure the differences.

**Decision:** do not change runtime rendering in #92. The smallest safe
improvement is to make the semantic DOM contract explicit and enforce it with
production-renderer parity tests. That approach reduces the risk of drift
without adding a shared runtime or build step. PR #38 provides the baseline;
issue #93 owns the remaining parity-coverage work, and issue #94 owns
offline/reconnection behavior coverage. If future changes reveal a genuinely
identical, behavior-free fragment used by both renderers, it can be extracted
then with a focused test. Do not introduce an abstraction solely to reduce
line count.

## Verification expectations

For changes to item or section rendering, verify at minimum:

- Empty, active-only, mixed, and completed-only sections, with completed items
  both visible and hidden.
- Item identity, section identity, completion/uncertainty state, sort metadata,
  accessible checkbox names and checked state.
- Section counters, completed-item grouping, visibility, and disclosure
  accessibility state.
- Quick-add, edit, move, delete, toggle, and mobile-action hooks.
- Escaping of user-controlled names and descriptions in text and attributes.
- Offline edits remain renderable without a network connection, and queued
  changes reconcile after connectivity returns.

Run `go test ./...` (which invokes Node for the production offline renderer
parity tests) and `npm test` when available in the project environment. CI
should remain the authoritative verification when a local environment is not
available.
