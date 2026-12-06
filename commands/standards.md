---
description: Read the effective frontend standards for this repository
argument-hint: [section/name]
---

Run `frontend-craft std` to list effective standards and their source layer, or
run `frontend-craft std <section/name>` to read one. Use the existing repository
root and plugin-root conventions when flags are needed:
`--cwd DIR --plugin-root DIR`.

Project files in `aidocs/` override plugin defaults in `standards/`; project-only
files are included. Treat `.human.md` files as readable, human-owned content:
never edit or rename them. Do not write repository state or `.claude/fe/` files.
