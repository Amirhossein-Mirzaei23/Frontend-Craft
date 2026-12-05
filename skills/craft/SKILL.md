---
name: craft
description: "The Frontend Craft workflow router. Load it at the start of any frontend coding request to classify the route (quick, task, or project) and then run the work that route calls for. Use it when the developer runs /frontend-craft, asks which route a request needs, or asks how this workflow operates."
---

# craft — the frontend workflow router

This skill decides **how much process a frontend request gets**, and then runs it. It
classifies the request into a route **first**, and only then selects the workflow that
route runs. On `task` and `project` the process is spec-driven: a written spec the
developer approves comes first, and everything after it is checked against that spec.

**A component does not need a spec by default.** It needs one when it carries a rule.
That is the whole boundary, and it is in the table below.

## Resolve paths first

Every path in this workflow resolves against the **plugin root**, the directory that
holds `.claude-plugin/plugin.json`. Use `${CLAUDE_PLUGIN_ROOT}` when the host
substitutes it; otherwise the plugin root is two directories above this file.
`bin/frontend-craft` here means `<plugin root>/bin/frontend-craft`. Run it from the
host repository root — it finds `.claude/fe/` from there. **Give every subagent the
plugin root as an absolute path.** A subagent cannot see where this skill was loaded
from.

## Step 1 — Read the state and the stack

```bash
frontend-craft spec status
frontend-craft stack detect
frontend-craft stack checks
frontend-craft stack skills
```

When a spec is active, the request may be the next step of that spec. Say so, and
continue it instead of starting over.

The stack decides the skills you load, the checks that prove Gate A, and the lens
notes the reviewer reads.

## Step 2 — Classify the request into a route

**Classify before you select the workflow.** State the route and **one** reason in
one line, then continue. Do not ask for confirmation. The developer overrides with
"use route X".

```
Route: task — a new component with a props contract other pages depend on.
```

Promote, never demote. A request that looks like `quick` but carries one of the rules
below runs as `task`. Say why. When a `quick` request grows, stop, say so, and restate
the route.

The table below is `PLAN.md` §3.1, verbatim. It is the classification contract; do not
paraphrase it, do not simplify it, and do not add a trigger that is not in it.

### 3.1 Route classification for frontend (decided)

The backend's rule is "a `quick` request that touches money, auth, migrations,
concurrency, or an external contract is promoted to `task`". Frontend needs its own
list, and it needs one that a model can apply without guessing.

**Decided: a component needs a spec only when it carries a rule.**

A component that carries *nothing but presentation* stays on the `quick` route. A
component is promoted to `task` the moment it carries any of these:

| The component carries | Why it cannot be `quick` |
|---|---|
| A **props contract** that other code depends on | The contract is an interface; a spec names it and pins it |
| **Own state** (local, store, or server state) | State has transitions and failure paths the spec must name |
| An **accessibility requirement** (role, name, keyboard behaviour) | A11y is a criterion with an observable outcome |
| A **route, layout, or server boundary** integration | SSR/CSR boundaries are a correctness and security boundary |
| A **visual** contract that other components match | The design system treats it as an interface |

Everything else — a presentational component with one prop, a wrapper, a layout that
renders static markup — is `quick`.

The frontend promotion list, in full. Any one of these forces at least `task`:

- An authentication, authorization, session, or token path.
- A payment, checkout, billing, or money path.
- A route, middleware, proxy, or redirect rule.
- An SSR / CSR boundary: a server component, a server action, a Nitro server route,
  or data that crosses the boundary.
- A change to an API contract the frontend consumes.
- i18n, SEO metadata, or a sitemap/robots rule.
- A form that mutates data, or any new async mutation path.
- A change to a shared component that more than one route uses.

And these force `project` (multi-session, or a design question to settle first):

- A change to the rendering model (SPA to SSR, SSR to static, adding streaming).
- A state-management migration (Redux to Zustand, Pinia to X, adding a query cache).
- A design-system change that touches more than one application.
- A performance rework with a measurable budget attached.

**This table is the single most-read artifact in the plugin.** It has to be right, and
it has to be *readable by a model*, not clever. Phase 5 writes 15–20 worked examples
of the table — one line each, showing the request and the route it takes — and the
`craft` skill carries the table verbatim. The eval cases `routes-quick-typo`,
`routes-task-component` and `routes-promote-auth` measure it against the base model.

## Step 3 — Run the route

### quick

A `quick` request carries no rule. There is no spec, no scenario file, and no gate.

1. Make the change in this session. Load the skills `frontend-craft stack skills`
   names for the detected pack, and the stack's own lens notes
   (`frontend-craft stack lens`) before you write.
2. Run the focused checks from `frontend-craft stack checks` through
   `frontend-craft check --label <name> -- <command>`, so the exit code is recorded
   rather than remembered.
3. Read your own diff once against the `style` lens.
4. Report what changed and which checks ran.

No files under `.claude/fe/specs/`. No reviewer subagent.

### task

The request carries a rule. The spec comes before the code.

1. **Specify.**
   ```bash
   frontend-craft spec new <slug> --route task --title "<title>" --risk <low|high>
   ```
   Write `spec.md` — the problem, the non-goals, the acceptance criteria with their
   IDs, the invariants — present it, and stop for the developer's approval. The
   developer records it with `! "<plugin root>/bin/frontend-craft approve"`. **Never
   run the approval yourself** — the hook refuses it. While the spec is unapproved
   the gate refuses source writes; test writes wait for the scenarios approval too.
   `--risk high` is the right risk when the change touches auth, payments,
   routing/middleware, an SSR/CSR boundary, i18n, SEO metadata, an API contract or
   an accessibility-critical flow: it adds the `logic` and `security` lenses to the
   review floor whatever the diff touches.
2. **Scenarios.** Write `scenarios.md`, one `## <criterion ID>` section per criterion,
   present it, and stop. The developer records it with
   `! "<plugin root>/bin/frontend-craft approve" --scenarios`. The gate keeps test
   files closed until it is approved.
3. **Implement.** Load the pack's skills, then write the code and **one** test per
   criterion that names the criterion ID. Write the session checklist into
   `tasks.md`; each line names a file and the criterion it serves.
4. **Gate A.** `frontend-craft spec trace` must show one test per criterion and no
   test without a criterion. Then the pack's required checks — tests, types, lint,
   format — each through `frontend-craft check --label <name> -- <command>`. The
   production build joins the required set **only** when the diff touches a route or
   server path (the pack's `routes` or `api` group); a component, style, hook or
   store change does not pay for it.
5. **Gate B.** `frontend-craft lens floor --json` gives the lenses the diff earns, and
   the reviewer may not go below that floor. Read those lens files, spawn the
   `reviewer` agent, and record the round:
   `frontend-craft review record --lenses <a,b,c> --agent <the agent that ran>`.
   The developer rules on the findings with
   `frontend-craft review adjudicate <finding-id> --status accepted|fixed|rejected`
   — the reviewer may not close its own finding.
6. **Fix and close.** Fix the confirmed findings, re-run the checks, and report.

### project

A `task` plus a design question to settle first, or work that spans sessions.

1. **Specify** exactly as on `task`, with `--route project`, and write `design.md`:
   the rendering model, the state ownership, the component contracts, the budgets.
2. **Plan.** Break the work into sessions in `tasks.md`, each with the criterion IDs it
   serves and the check that closes it.
3. **Per session:** implement one session, Gate A, Gate B, then the next.
4. The rendering model, a state-management migration, a design-system change across
   applications, and a performance rework with a budget are **not** split across
   sessions by accident — they are the reasons the route is `project`.

## The worked examples

Twenty requests, the route each takes, and the **one** reason from the table above
that puts it there. The same list lives in `docs/route-examples.md`; the rows are
identical, and a test keeps them so.

| # | Request, as a developer would type it | Route | Reason — one trigger from the table |
|---|---|---|---|
| 1 | `fix the typo in the pricing page headline` | `quick` | No rule carried — one word in static page copy. |
| 2 | `add an Initials component that takes a name prop and renders the initials` | `quick` | No rule carried — a presentational component with one prop. |
| 3 | `add a PageShell wrapper that renders a max-width container and the page slot` | `quick` | No rule carried — a wrapper around static markup. |
| 4 | `make the marketing footer stack vertically below 640px` | `quick` | No rule carried — a layout rule inside one page's stylesheet. |
| 5 | `add a Tabs component that keeps the selected tab in its own state` | `task` | Own state — the selected tab is local state with a transition. |
| 6 | `add a SearchField component that pages will call with value and onChange` | `task` | Props contract — the pages that call it depend on that contract. |
| 7 | `make the modal's close control reachable by keyboard and give it an accessible name` | `task` | Accessibility requirement — the control needs a name and keyboard behaviour. |
| 8 | `add a middleware that redirects /shop/old to /shop` | `task` | Route rule — a middleware redirect is a routing rule. |
| 9 | `add a useAuthSession composable that reads and refreshes the session token` | `task` | Authentication path — the composable handles the session token. |
| 10 | `add a Pay now button that opens the Stripe checkout session` | `task` | Payment path — the button opens a checkout session. |
| 11 | `render the order list from the new /api/orders response` | `task` | API contract — the list consumes a new response shape. |
| 12 | `add hreflang alternates and a sitemap.xml for the marketing pages` | `task` | i18n/SEO — the alternates and the sitemap are a metadata rule. |
| 13 | `add a product page that loads the catalogue with useAsyncData and renders it on the server` | `task` | SSR/CSR boundary — the data crosses the server/client boundary. |
| 14 | `post the newsletter signup form to /api/subscribe` | `task` | Mutation path — the form writes through a new async call. |
| 15 | `change the Button component's variant prop values` | `task` | Shared component — the Button is used by more than one route. |
| 16 | `change the --color-primary token so every button and link matches` | `task` | Shared visual contract — the token is what the other components match. |
| 17 | `move the app from the pages router to the app router` | `project` | Rendering model — the change alters how the app renders. |
| 18 | `replace Pinia with a query cache across the app` | `project` | State-management migration — the change moves where state lives. |
| 19 | `move the web app and the admin app onto one shared token package` | `project` | Design-system change — the tokens now span two applications. |
| 20 | `rework the image and font pipeline to hit an LCP and CLS budget` | `project` | Performance rework — the work carries a measurable budget. |

Read the table in both directions. Rows 2 and 3 are components that stay `quick`,
because a presentational component with one prop, and a wrapper, carry nothing but
presentation. Rows 5 and 6 are components that become `task`, because own state and a
props contract other code depends on are rules. **A new component is not a spec** —
it is a spec when it carries a rule, and the reason is the one you state.

## What this skill will not do

- It will not pick a cheaper route when the rules force a higher one.
- It will not write code on `task` or `project` before the spec is approved.
- It will not write a test before the scenarios are approved.
- It will not run the approval itself, and it will not edit the state files.
- It will not report a check as passed without running it, and it will not report
  `done` for a check it did not execute.
- It will not edit a `*.human.md` standard. It reports the fragment and its location
  to the developer.

## Related

- `PLAN.md` §3.1 — the route table, and the source of the table above.
- `docs/route-examples.md` — the worked examples, with the coverage map.
- `spec` — how to write and approve the spec.
- `review-protocol` — the reviewer contract, the lenses, and adjudication.
- `minimal-code`, `test-discipline`, `validation-discipline` — what to write, what to
  test, and what to check.
