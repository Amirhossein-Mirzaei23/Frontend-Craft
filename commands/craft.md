---
description: Route a frontend request through the Craft workflow
argument-hint: <what you want done>
---

Load the `craft` skill first, then handle this request:

$ARGUMENTS

Run `frontend-craft spec status`, `frontend-craft stack detect`, and
`frontend-craft stack checks` before choosing the workflow. State `quick`, `task`,
or `project` and one reason. Follow the skill's route exactly: quick work stays
quick; task and project work require the spec, approvals, recorded checks, and
review steps that apply. Do not approve a spec, adjudicate findings, or claim a
check ran without its command output.
