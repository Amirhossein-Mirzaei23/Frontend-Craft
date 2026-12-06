---
description: Run the frontend review workflow and record Gate B evidence
argument-hint: [target or empty for the current diff]
---

Load the `craft` skill and `review-protocol` skill first. Read the active spec and
run `frontend-craft lens floor --json`, `frontend-craft stack lens`, and the
applicable `frontend-craft lens show <name>` commands. Spawn the `reviewer` agent;
use `deep-reviewer` for high-risk work or a follow-up review.

Review the complete diff, including untracked files, and record the actual round
with `frontend-craft review record --agent <agent> --lenses <a,b,c>`. Report every
finding and missing evidence. Do not edit the reviewed code, approve the spec, or
adjudicate findings; adjudication belongs to the developer.
