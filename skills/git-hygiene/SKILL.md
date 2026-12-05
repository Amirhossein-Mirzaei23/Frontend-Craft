---
name: git-hygiene
description: "Loads before editing, reviewing, or reporting a frontend repository change to preserve existing work and keep the diff scoped."
---

# git-hygiene — preserve the repository while you work

Load [`craft`](../craft/SKILL.md) first when route classification matters. This skill
controls repository handling, not approval or review decisions.

## Before and during edits

- Inspect `git status --short` before editing.
- Read staged, unstaged, and untracked changes before touching related files.
- Preserve unrelated user or agent work, including untracked files. Include
  untracked files when reviewing or reporting a change.
- Never use `git reset`, `git checkout`, `git stash`, `git clean`, or other
  destructive commands to isolate work. Do not use broad formatting.
- Keep changes scoped to the task. Avoid generated binaries, build output,
  temporary files, and credentials.

## Before completion

- Run `git diff --check`.
- Report mixed staged/unstaged state honestly.
- Do not claim a clean tree when unrelated changes remain.
- Do not commit or push unless explicitly requested.

When reviewing, follow [`review-protocol`](../review-protocol/SKILL.md) and read the
complete change, including staged, unstaged, untracked, and deleted files. When
checks or debugging are involved, use [`validation-discipline`](../validation-discipline/SKILL.md)
and [`debugging`](../debugging/SKILL.md) rather than treating Git state as test evidence.
