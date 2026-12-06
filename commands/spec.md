---
description: Create or inspect the frontend spec and its trace
argument-hint: <request to specify, or status/trace>
---

Load the `craft` skill first, then the `spec` skill.

For a new task or project request, classify the route and run:
`frontend-craft spec new <slug> --route <task|project> --title "<title>" --risk <low|high>`.
Write only the spec or project design material required by the skill, present it,
and stop for developer approval. Never run `frontend-craft approve` yourself.

For `status`, run `frontend-craft spec status`. For `trace`, run
`frontend-craft spec trace` and report its output. Do not create a spec for quick
work, write code before approval, or use the unimplemented `scenarios` command.
