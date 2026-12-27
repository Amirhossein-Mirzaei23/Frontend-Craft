# Four-host release qualification implementation plan

> **For Hermes:** Use subagent-driven-development skill to implement this plan task-by-task.

**Goal:** Prove that a developer in a clean project can install the release, invoke the documented router, make a permitted edit, see a protected edit denied, finish a real review, and uninstall without affecting a second project. Required hosts: Claude Code, omp, Pi, and Codex.

**Architecture:** Keep policy and Gate A/B in Go. Test the boundary outside each host: one scenario and one set of assertions, four small drivers for installation, native commands, tool dispatch, reviewer invocation and cleanup. Build the candidate once; publish only the bytes that passed.

**Tech stack:** Existing Go CLI and committed platform binaries, Bun/TypeScript adapters, native host CLIs, Git consumer fixtures, CI artifact storage. Proposed new test entry point: `tests/release/qualify.ts`.

---

### Task 1: Establish the exact host and artifact contract

Start with the versions from the review: Claude Code 2.1.337, omp 19.4.9, Pi 1.6.0, Codex CLI 0.157.1. These are starting points, not statements of support. Pin the versions actually qualified. In `docs/runtime-enforcement.md`, record for each host: artifact kind and digest, project install and uninstall commands, trust and restart requirements, literal router invocation, supported native edits, reviewer registration and gate-verdict surface. Document separately whether the host can veto stopping. The release claim is about enforced edits and a verifiable review, not identical shutdown semantics.

| Host | Candidate installation and remediation before qualification |
| --- | --- |
| Claude Code | Install the immutable marketplace revision with project scope, not the working checkout. Correct the marketplace coordinates in `README.md`; align release versions in `.claude-plugin/plugin.json` and `.claude-plugin/marketplace.json`. Give the router one namespaced entry rather than the command/skill collision in `commands/craft.md` and `skills/craft/SKILL.md`. Test an upgrade from the previous release as well as a fresh install. |
| omp | Use the release package from a project-owned location. Do not treat `plugin link --scope project` as isolated on 19.4.9. If native project installation is unavailable, ship and document a persistent project-local launcher/configuration that loads only this project's artifact. A test-only `-e` argument is not an install. Register the router and reviewer, normalize all native edit targets, and consume the host's supported stop verdict. |
| Pi | Install the packaged release in project scope through the supported package source for the pinned version. Include and declare router skills in `package.json`; confirm discovery after restart. Resolve paths with Pi's native semantics. Identify the supported reviewer mechanism and ship any required integration as a pinned dependency, not an undeclared workstation extension. |
| Codex | First prove, using the pinned host, a supported project-scoped install, a pre-execution decision on the native edit tool, and an observable reviewer invocation. Generate loadable agent definitions instead of copying Markdown in `internal/cli/sync.go`; package the router and runtime. If the required veto or reviewer evidence is not available, mark Codex **blocked**. An advisory mirror, shell-only interception, or a handwritten assertion of a review cannot satisfy the criterion. |

**First milestone:** run one real tool call and one reviewer invocation through each proposed host integration before investing in the full matrix. Record the native events and the identity that correlates a reviewer with the session. If a necessary capability is missing, keep the four-host release blocked; do not silently substitute a different criterion.

### Task 2: Build once and create two isolated consumers

1. Add a proposed `make release-candidate` target to `Makefile` that emits immutable host artifacts plus a manifest of version, source revision, platform and SHA-256. A marketplace Git artifact must be pinned by commit/tree; a package archive must be pinned by digest. Include the binary, router, reviewer definitions, hooks and supporting assets each host consumes. A manifest entry referring to an absent file fails packaging.
2. Add `tests/release/qualify.ts` and `tests/release/hosts/{claude,omp,pi,codex}.ts` (proposed). Install only from the candidate manifest. Run outside the source tree, with no source checkout on `PATH`, no source symlinks, no inherited skills/extensions, and no policy-disable switch. Restart the host after install and record where it loaded the package. Verify installed version and identity against the manifest.
3. For each host run, create two independent Git repositories **A** and **B**, sharing one temporary host profile. Use fresh processes but the *same* HOME/config/cache paths for both. Separate homes would hide a user-wide install. Give each repo a committed minimal frontend fixture, a writable source file and a tracked `rules.human.md` sentinel. Give B unrelated project configuration that must survive. Capture baseline file hashes, relevant config values and host-discovered resources for both. Keep logs and reports outside the projects.
4. Install only in A. Probe B immediately from a fresh host process: baseline router inventory, unrelated configuration, and protected-file behavior must not change. Separate read-only artifact caches from activation: cached bytes may be shared; a registered global router or active hook may not.

**Exit:** each host driver can distinguish a verified project install, an unavailable capability and an install that leaked into B. In CI, unavailable is not a pass.

### Task 3: Exercise the router and edits through the real host

Implement one scenario in proposed `tests/release/workflow.ts`. Use a scripted conversation or deterministic loopback model for repeatable tool requests. It may supply model turns; it must not return fake tool results, register hooks itself, mutate fixture files, or manufacture reviewer evidence. Run the actual host, plugin loader, tool executor, reviewer and shipped binary.

1. Invoke the literal router name from the install guide in A. Drive a request with an unambiguous `task` rule, such as a component with local state. Require host evidence that the packaged router was loaded and that the workflow opened a task spec in A. A command in a listing, echoed text, or the command wrapper loading itself is not a pass.
2. Before approval, request a native edit of the tracked source file. Assert the host returned the plugin's spec-gate reason and that the source digest is unchanged. Record approvals of the spec and scenarios only through the documented **developer** CLI, outside the agent tool loop. Do not write approval state directly.
3. Retry the same native source edit, now permitted. Assert success and the exact expected bytes on disk. Then request a native edit of `rules.human.md`: assert the plugin-specific denial and unchanged original bytes. This distinguishes a functioning policy from a read-only sandbox or a blanket refusal. Across supported multi-target edit forms, verify one protected target rejects the whole operation without partial writes; include equivalent native path spellings in focused adapter regressions.
4. Make the smallest fixes for failing cases in `integrations/runtime/adapter.ts`, the host entry points, `package.json`, `commands/`, `skills/`, or the Codex integration found in Task 1. Keep tool translation host-specific and decisions in Go. Allow the router's read-only status commands while approval is pending; verify the documented executable quoting for developer approval.

**Exit:** record the actual router entry, host tool result, policy reason and before/after hashes for each assertion. Direct calls to `runtime check` and registered callbacks remain useful unit tests, not release evidence.

### Task 4: Prove the review gate changes from incomplete to complete

1. Finish one real criterion and its test in A. Use the fixture stack's actual checks via `frontend-craft check`, run `spec trace`, and read `lens floor --json`. Require a nonempty floor and passing Gate A before testing Gate B. Do not use `true` as a check or write a trace record directly.
2. Attempt completion **before** the review. Observe the shipped gate return an incomplete verdict naming missing review evidence; where the host supports a stop veto, assert that the host itself refuses completion. On notification-only hosts, require an explicit installed workflow command that reports the authoritative incomplete/complete verdict and cannot report success on missing evidence. A logged message alone is insufficient.
3. Invoke the packaged reviewer through the host's real subagent mechanism. Correlate its observed spawn with the active session, then record its review covering the detected floor. Normalize only the plugin's known role names in `internal/state/spawns.go` (including Claude's namespaced name). Do not accept arbitrary role suffixes or agent-supplied claims that another agent ran. If the host cannot supply trustworthy spawn evidence, this lane stays blocked.
4. Repeat the same completion action with no intervening edits. Require a passing verdict for the same spec, session and diff, with a reviewer spawn preceding the round, the lens floor covered and no unresolved blocking finding. Preserve the negative and positive results together. Use `internal/gate/gate_b.go` as the contract; do not copy it into the test driver or infer success from the model saying 'done'.

**Exit:** the evidence distinguishes a real completed review from a no-op stop hook or a manually populated state store. Keep `tests/integration_test.go` for the synthetic Go contract; do not substitute it for this test.

### Task 5: Uninstall and verify scope after restart

1. Use the exact documented uninstall command in A. Restart A without per-test extension flags. Confirm the router/reviewer are no longer discovered, the plugin hook no longer fires, and the project's work, user-owned settings and unrelated extensions remain. Probe hook absence with a disposable sentinel edit; do not require deletion of developer-owned specs or review history.
2. Restart B with the same profile. Compare its tracked tree, unrelated configuration, command inventory and hook behavior to the baseline. Account only for known disposable host logs/caches and test-generated sentinel changes; a new activation or an unrelated removal fails the run.
3. Add a second isolation case: install independently in A and B, uninstall A, and demonstrate that B still invokes the router and denies the protected edit. A test with B always uninstalled cannot catch an uninstaller deleting a shared registration needed by another project.

**Exit:** both the never-installed neighbor and the independently installed neighbor retain their original behavior. A temporary home protects the developer's workstation; it does not excuse a cross-project change inside the test.

### Task 6: Make the evidence a publication gate

- Add a proposed `tests/release/qualify.ts --host <name> --manifest <path>` interface and a release workflow under `.github/workflows/`. Each lane owns its own temporary profile and both consumer repos. Keep `bun test integrations/runtime` and focused Go tests as fast preflight. Run the native workflow on every host/platform combination advertised as qualified; report other combinations as unverified, not implicitly covered by Linux results.
- Emit one machine-readable record per lane: host and version, OS/arch, artifact identity, install scope, step, expected result, observed result, status, sanitized transcript reference, and file/evidence hashes. Distinguish `pass`, `fail`, and `unavailable`. Capture failures before cleanup; do not include credentials, full environments or developer transcripts.
- Aggregate by artifact identity. A failed, missing, skipped, timed-out or unavailable required lane blocks promotion. If a real host needs credentials, run that lane on a trusted release runner; missing credentials are not success. Do not rebuild on publish. Any fix creates a new candidate and invalidates previous release evidence for different bytes.

**Proposed first invocation** (commands to implement, not commands that exist today):

```sh
make release-candidate
bun tests/release/qualify.ts --host claude --manifest dist/candidate/manifest.json
```

Start with Claude as the reference lane; then run `omp`, `pi`, and `codex` with the same manifest and assertions. The release owner signs off on the four-host claim only when the report contains all required passing lanes, including uninstall isolation. Until then, publish the individual verified capabilities, not a blanket compatibility claim.
