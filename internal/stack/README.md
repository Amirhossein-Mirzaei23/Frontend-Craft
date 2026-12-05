# stack

Loads schema-v2 stack packs, detects stacks at the repository root and two directory levels below it, resolves nearest-directory ownership, and resolves safe check commands.

Detection uses direct `package.json` dependencies and framework config files. Package managers
come only from supported lockfiles; missing or ambiguous lockfiles leave `{pm}` commands
unresolved. Higher-priority matches remain visible as secondary packs.

The public entry points are `LoadPacks`, `DetectRepository`, `Repository.Owner`,
`ResolvePackageManager`, and `ResolveChecks`.

See PLAN.md for the design.
