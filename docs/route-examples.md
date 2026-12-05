# Route classification — worked examples

The route table in [`PLAN.md`](../PLAN.md) §3.1 is the plugin's front door: it decides
how much process a frontend request gets. These are the worked examples for it — one
line each, the request as a developer would type it, the route it takes, and the
**one** reason from the table that puts it there.

Three rules govern the list:

1. **One reason per example.** Each row names exactly one trigger. An example that
   tripped two triggers would not teach the boundary, it would hide it.
2. **Promote, never demote.** A request that *looks* quick but carries a rule runs as
   `task`. There is no example here that carries a rule and stays `quick`.
3. **A component is not a spec.** A component carries no rule by itself. It becomes
   `task` only when it carries one — and rows 2, 3 and 5, 6 are the same shape of
   component landing on different routes, which is the whole point of D1.

The `craft` skill carries this table **verbatim**. `tests/route_examples_test.go`
checks that: the rows here and the rows in `skills/craft/SKILL.md` are identical, the
skill carries `PLAN.md` §3.1 verbatim, and every row has exactly one reason.

## The examples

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

## The boundary, from both sides

Rows 2 and 3 are components. So are rows 5 and 6. The shape of the request is the
same in both pairs; what differs is whether the component **carries a rule**.

- Row 2 — an `Initials` component takes a `name` and renders two letters. It has no
  state, no behaviour, no accessibility requirement of its own beyond the text it
  renders, and no other code depends on its props yet. It carries nothing but
  presentation, so it stays `quick` and needs no spec.
- Row 5 — a `Tabs` component keeps the selected tab in its own state. State has
  transitions and failure paths, so the spec has to name them: `task`.
- Row 3 — a `PageShell` wrapper renders a container and a slot. The plan calls a
  wrapper `quick` explicitly, and it is.
- Row 6 — a `SearchField` component pages will call with `value` and `onChange` is a
  **props contract other code depends on**. The contract is an interface; a spec
  names it and pins it: `task`.

The mistake this list exists to prevent is the one in both directions: promoting every
new component to `task` because it is a component, and demoting a component that owns
state to `quick` because it is "just a component". Neither is a rule in §3.1.

## Coverage

Every trigger in `PLAN.md` §3.1 is exercised by at least one example.

| Trigger from `PLAN.md` §3.1 | Examples |
|---|---|
| A **props contract** that other code depends on | 6 |
| **Own state** (local, store, or server state) | 5 |
| An **accessibility requirement** (role, name, keyboard behaviour) | 7 |
| A **route, layout, or server boundary** integration | 8, 13 |
| A **visual** contract that other components match | 16 |
| An authentication, authorization, session, or token path | 9 |
| A payment, checkout, billing, or money path | 10 |
| A route, middleware, proxy, or redirect rule | 8 |
| An SSR / CSR boundary | 13 |
| A change to an API contract the frontend consumes | 11 |
| i18n, SEO metadata, or a sitemap/robots rule | 12 |
| A form that mutates data, or any new async mutation path | 14 |
| A change to a shared component that more than one route uses | 15 |
| A change to the rendering model | 17 |
| A state-management migration | 18 |
| A design-system change that touches more than one application | 19 |
| A performance rework with a measurable budget attached | 20 |
| *Nothing but presentation* — stays `quick` | 1, 2, 3, 4 |

The frameworks are spread across the list on purpose: the same rule reads the same in
a React component, a Vue component, an Angular component and a Next.js route. Rows 1,
4, 8, 12 and 17 are Next.js, rows 2, 6, 10 and 15 are React, rows 3, 9, 13, 14 and 18
are Vue and Nuxt, rows 7 and 11 are Angular, and row 16 is a token change that every
framework's components match.
