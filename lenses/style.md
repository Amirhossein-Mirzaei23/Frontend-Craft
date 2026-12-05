# The `style` lens

**Severity ceiling:** Medium

**Covers:** Naming, component props shape, developer English, idiom of the stack.

The style lens is about the shape of the code, not about its correctness. It
is the lens with the lowest ceiling: a style finding is never critical, and
a reviewer who wants to report something critical has the wrong lens.

## What to check

- **Naming.** Names say what the thing is. `handleClick` for a function that
  submits a form is a name that lies; `data` for everything is a name that
  says nothing. A name that has to be explained in a comment is the wrong
  name.
- **The shape of a component's props.** Props are a contract. Optional props
  that change the component's behaviour (`isLoading`, `size`, `variant`) are a
  component with several modes, and a component with several modes has to be
  split.
- **Developer English.** The prose in the code — comments, commit messages,
  error messages, test names — is read by people. Write it as a colleague
  would say it out loud.
- **The idiom of the stack.** The conventions the framework's own
  documentation uses. `useState` and not a store for one boolean. A
  `composable` and not a helper. The pack's `lenses.md` names the traps.

## What a finding looks like

A finding here is a name that misleads, a props contract with too many
modes, prose nobody would say out loud, or an idiom the stack has moved
past. It is never a correctness problem — that is `logic`, `state` or
`security`.

## How to record it

```
frontend-craft review record --lenses style \
  --finding '{"id":"F-2","lens":"style","severity":"medium","status":"confirmed","title":"the handler is named for the click, not for the submit"}'
```

## The stack addendum

The pack's `lenses.md` says what this lens means for the stack.
