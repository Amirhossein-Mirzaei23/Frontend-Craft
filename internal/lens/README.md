# lens

Computes the lens floor from the changed paths (committed + uncommitted + untracked). The reviewer may go below the floor never; it may add a lens the diff earns.

The floor is computed from three sets of paths, because a diff that only
looks at the working tree misses half of the work:

| Set | Read from | Status |
|---|---|---|
| committed | `git diff --name-status <base>..HEAD` | `committed` |
| uncommitted | `git diff --name-status HEAD` | `modified`, `deleted` |
| untracked | `git ls-files --others --exclude-standard` | `untracked` |

The base is the session's own base, or the merge base with the default
branch. The plugin's own namespace (`.claude/`) and the build output are out
of scope: they are the workflow's bookkeeping, not the developer's code.

## The routing

Each path is matched against the paths map of the pack that owns it — the
nearest owning stack directory, not the repository root — and the lenses of
the groups it matches are required.

| Group | Lenses |
|---|---|
| `components` | spec, style, component, accessibility |
| `routes` | spec, style, component, state |
| `hooks` | spec, style, state |
| `state` | spec, style, state |
| `styles` | style, performance |
| `api` | spec, style, security, logic |
| `auth` | spec, style, security |
| `payments` | spec, style, security, logic |

Two rules shape the result:

- **A test file earns the spec lens and nothing else.** The test has to
  prove the criterion; the implementation it covers is reviewed under the
  lenses of the implementation's own paths.
- **A path that matched `routes` is a page, not a reusable component**, so
  the `components` group does not apply to it.

A source file the pack does not classify earns spec and style, so a changed
file is never silently ignored. `Risk: high` adds `logic` and `security`
unconditionally.

The result is the plan's routing table:

| Changed path | Lenses |
|---|---|
| `app/checkout/page.tsx` | spec, style, component, state, security, logic |
| `app/globals.css` | style, performance |
| `components/ui/Button.tsx` | spec, style, component, accessibility |
| `e2e/checkout.spec.ts` | spec |

## The order

The lenses have one fixed order — spec, style, component, accessibility,
state, performance, security, logic — so a floor, a review round and a
report all read the same way twice.

## The failures

The package never fails on a missing repository, a broken pack or an
unavailable git: the problem becomes an issue on the floor, and the floor is
computed from what could be read. A gate that locks a developer out of their
editor because a tool is missing gets uninstalled.

## The public entry points

`Compute` — the floor. `CollectChanges` and `ResolveBase` — the git side.
`NewPackMatcher` and `Route` — the routing, without git. `Floor.Covers` and
`Floor.Missing` — the coverage check the Stop hook reads.

See PLAN.md §9 for the design.
