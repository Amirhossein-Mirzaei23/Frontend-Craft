# Release Qualification Review Fixes Implementation Plan

> **For Hermes:** Use subagent-driven-development skill to implement this plan task-by-task.

**Goal:** Make release qualification evidence-based and promotion-safe, close the Gate B and protected-path bypasses, and preserve valid single-file multi-hunk edits.

**Architecture:** Build one immutable candidate archive, extract and verify that archive for every host lane, and publish only the exact candidate whose complete evidence set passes a frozen host policy. Keep enforcement decisions in the Go runtime; make host adapters and release drivers transport/evidence layers only. Bind reviewer evidence and approvals to the current session, spec, and diff rather than caller-supplied metadata or historical state.

**Tech Stack:** Go standard library, existing `internal/gate` and `internal/state`, Bun/TypeScript release scripts, GitHub Actions, GoReleaser staging, Pi/omp/Claude/Codex host integrations.

---

## Current context and constraints

- The worktree already contains user changes in release, adapter, hook, documentation, and binary files. Do not reset, checkout, or overwrite unrelated changes; make edits against the current files.
- `tests/release/hosts/*.ts` currently return only `unavailable`, so the required matrix can never produce a passing aggregate. Implement real native drivers where the pinned host exposes the required evidence. Do not turn unavailable or model-written claims into synthetic passes.
- The candidate copy list omits root `agents/`, and `package.json.files` omits it, even though `internal/cli/hook_agent_gate.go` resolves reviewer definitions below the installed plugin root.
- `qualify.ts` currently verifies the manifest's sibling directory rather than the tarball and reports only a shallow evidence shape. `aggregate.ts` accepts a minimal `status: pass` record.
- Gate B currently treats a pre-tool spawn record as proof of execution, accepts caller-provided review/session metadata, and does not bind a review to the current diff. `protectedRelative` and `gate.relative` make lexical path decisions without resolving symlinks, and `.claude/fe/specs/ACTIVE` is not protected.
- `integrations/runtime/adapter.ts` blocks every non-empty `edits` array, including multiple hunks for one file.

## Proposed approach

1. Define one versioned qualification/evidence contract and one frozen required-lane policy.
2. Package all host-consumed files, including reviewer definitions, and make the tarball the only install input.
3. Extract into a clean staging root, reject unsafe archive entries, and verify payload hashes before any host starts.
4. Implement shared native-driver support and a complete scenario; fill Claude, omp, and Pi drivers with real host calls. Probe Codex and either implement a real supported integration or explicitly exclude it from the required claim/document it as blocked.
5. Harden Gate B around successful reviewer completion, authenticated spawn/session identity, current spec/diff digests, and current source hashes.
6. Resolve protected paths through existing symlink chains, protect `ACTIVE`, and apply the same canonicalization to direct writes and shell-scanned targets.
7. Allow same-file multi-hunk adapter edits while rejecting multi-target edits atomically.
8. Aggregate only complete, same-run evidence and make a protected promotion job consume the already-qualified bytes without rebuilding them.

## Implementation plan

### Task 1: Freeze the release policy and evidence schemas

**Objective:** Make the required hosts, required steps, identity fields, and evidence provenance explicit before implementing drivers or promotion.

**Files:**
- Create: `tests/release/policy.ts`
- Modify: `tests/release/hosts/types.ts`
- Modify: `tests/release/qualify.ts`
- Modify: `tests/release/aggregate.ts`
- Test: `tests/release/qualification.test.ts`, `tests/release/aggregate.test.ts`
- Document: `docs/runtime-enforcement.md`

**Steps:**
1. Define a versioned policy containing the required host/version tuples, advertised platform tuples, required step order, and whether a host is required for the current release claim. Default the four-host claim to Claude, omp, Pi, and Codex; do not silently drop a blocked host.
2. Define report types for host/version, OS/arch, workflow run and attempt, job name/conclusion, candidate archive digest, manifest identity, installed root, installed file digests, router/native tool evidence, reviewer session/spawn/result IDs, transcript hashes, and A/B uninstall observations.
3. Require each required step exactly once in scenario order. Include explicit cases for install, router, protected edit, approved edit, human-owned edit, review-before-completion, review execution, review-after-completion, and uninstall/isolation; use case IDs if a step has multiple operations.
4. Add negative fixtures for missing fields, duplicate steps, empty IDs, wrong session, wrong artifact identity, stale workflow attempt, unavailable status, missing transcript hash, and a report that otherwise says `status: pass`.
5. Document that `unavailable` is non-passing for a required lane; a narrower compatibility claim requires a separate frozen policy and documentation change, not an aggregator shortcut.

**Verification:** `bun test tests/release/qualification.test.ts tests/release/aggregate.test.ts` accepts one complete fixture and rejects every incomplete/fabricated fixture.

### Task 2: Package reviewer definitions and harden candidate identity

**Objective:** Ensure the installable candidate contains every reviewer/runtime file and that its manifest describes the exact archive payload.

**Files:**
- Modify: `package.json`
- Modify: `tests/release/build-candidate.ts`
- Modify: `tests/release/artifact.ts`
- Create or modify: `tests/release/candidate.test.ts`
- Modify: `Makefile`

**Steps:**
1. Add root `agents` to `package.json.files` and the candidate copy list. Assert `agents/reviewer.md`, `agents/deep-reviewer.md`, and `agents/coder.md` exist in the candidate; preserve `.codex` and `.claude-plugin` dotfiles.
2. Make manifest paths canonical and reject absolute, `..`, duplicate, directory, or symlink entries. Require a non-null SHA-256 for every `PLATFORM_ARTIFACTS` entry and fail candidate creation if any platform binary is absent.
3. Keep `manifest.json` as metadata outside the payload identity, or explicitly exclude it from payload collection during verification; avoid a self-referential manifest. Include the manifest in the archive and verify it separately.
4. Add a tarball round-trip helper/test that lists archive entries before extraction, rejects path traversal and links, extracts beneath a fresh directory, preserves executable modes, recomputes payload hashes and `artifactIdentity`, and proves hidden files and reviewer definitions survive.
5. Make `make release-candidate` fail when the candidate lacks a required host/runtime/reviewer file. Keep the candidate archive name and digest deterministic enough for downstream identity checks; record the archive SHA-256 in the build output/report.

**Verification:** `bun test tests/release/candidate.test.ts` covers missing agents, hidden files, null platform digest, altered binary, unsafe archive path, symlink entry, and successful tarball extraction.

### Task 3: Make qualification consume the archive, not its sibling directory

**Objective:** Prove every host loads the exact installable bytes produced by the candidate build.

**Files:**
- Create: `tests/release/host-support.ts`
- Modify: `tests/release/qualify.ts`
- Modify: `tests/release/hosts/types.ts`
- Modify: `.github/workflows/release-qualification.yml`

**Steps:**
1. Change the qualifier interface to accept the candidate archive plus its expected manifest/identity. Extract it into a clean temporary root after safe-entry validation, and run `verifyManifest` against the extracted payload.
2. Reject use of `process.cwd()` or the repository checkout as an installed candidate. Pass the extracted root and archive digest to every driver; record the resolved installed root and the digest of the actual loaded binary, adapter, hook, router, and reviewer files.
3. Add shared process execution with explicit environment allowlists, timeouts, process-tree cleanup, sanitized stdout/stderr capture, file hashing, Git fixture creation, profile cleanup, and evidence bundle hashing. Never place reports or transcripts inside A or B.
4. Add baseline capture for both fixtures before install and post-uninstall comparisons for tracked files, relevant project configuration, discovery, hook behavior, and unrelated resources. Preserve failure evidence before cleanup.
5. Upload both the tarball and candidate directory only if needed for diagnostics; set `include-hidden-files: true` on every `actions/upload-artifact@v4` step that carries candidate payloads or reports. Treat the archive as canonical so artifact upload behavior cannot drop `.claude-plugin` or `.codex`.

**Verification:** A local archive qualification with a deliberately altered extracted file fails before any host driver starts; a valid archive reports the same identity and installed-file digests end to end.

### Task 4: Implement native host drivers without weakening the claim

**Objective:** Replace placeholder host drivers with real, pinned host execution and evidence, while keeping unsupported capabilities visibly blocked.

**Files:**
- Modify: `tests/release/hosts/claude.ts`
- Modify: `tests/release/hosts/omp.ts`
- Modify: `tests/release/hosts/pi.ts`
- Modify: `tests/release/hosts/codex.ts`
- Create or modify: `tests/release/workflow.ts`
- Modify: `.github/workflows/release-qualification.yml`
- Modify: `docs/runtime-enforcement.md`
- Modify: `README.md` if install commands or claims change

**Steps:**
1. Add a capability preflight that records the pinned host version, project-scoped install/removal command, restart/discovery result, native edit event shape, lifecycle verdict, and reviewer event correlation. A missing capability returns a precise `unavailable` result and fails a required lane.
2. Implement the shared scenario: install only in A, verify B remains baseline, invoke the literal router, perform a blocked source edit with unchanged bytes, perform a developer-approved source edit, reject a human-owned edit, complete Gate A, demonstrate Gate B failure before review, run the packaged reviewer, demonstrate the passing review verdict, uninstall, restart, and verify A/B isolation.
3. Claude must use the immutable candidate marketplace/project revision and record the actual loaded plugin revision. omp and Pi must use their supported persistent project installation, not a test-only launch flag or a global link that leaks to B.
4. Codex must first prove project-scoped activation, pre-execution native edit veto, and observable reviewer spawn/result IDs tied to the active session. If the pinned host cannot provide these, keep the lane blocked and change the advertised required policy explicitly rather than fabricating a pass. A four-host claim remains blocked until Codex satisfies the same evidence contract.
5. Record native session/tool IDs and host event evidence from the host channel only. Do not seed Go state, invoke adapter callbacks directly, accept model text as tool results, or treat a clean process exit as reviewer execution.

**Verification:** Run each lane separately against the same extracted archive. A lane exits 0 only with all required pass records and complete evidence; missing host binaries, credentials, native event support, or reviewer correlation exits nonzero.

### Task 5: Record reviewer execution only after successful completion

**Objective:** Prevent a failed or cancelled reviewer request from satisfying Gate B.

**Files:**
- Modify: `internal/state/spawns.go`
- Modify: `internal/state/reviews.go`
- Modify: `internal/cli/hook_agent_gate.go`
- Modify: `internal/cli/runtime.go`
- Modify: `internal/cli/review.go`
- Modify: `internal/cli/hooks.go` if a shared event helper is needed
- Tests: `internal/cli/hook_agent_gate_test.go`, `internal/cli/review_test.go`, `internal/cli/hook_verify_gates_test.go`, `internal/state/state_test.go`

**Steps:**
1. Split spawn lifecycle into a pre-tool admission record and a post-tool success record, or store a single record whose `completed`, `result`, and `completed_at` fields are set only by a successful matching `Agent`/`Task` result. Preserve the pre-tool cheap-model refusal.
2. Route `post_tool` and `post_tool_failure` Agent/Task events through the runtime bridge. Match by tool-use ID and parent session; failed, cancelled, timed-out, or mismatched results remain non-evidence.
3. Remove trust in caller-supplied `--agent`, `--session`, and arbitrary reviewer metadata. Require `review record` to reference a completed reviewer spawn or derive the only eligible completed reviewer from the current host session; reject unknown role names except explicitly mapped packaged roles.
4. Store the reviewer spawn ID/result ID, parent session ID, active spec name/digest, and review timestamp on `state.Review`. Keep raw host role names as evidence while normalizing only measured package-qualified reviewer identities.
5. Add tests for failed spawn, success after failure with a different ID, wrong parent session, review-before-success, arbitrary `--agent`, and a successful reviewer round. Update old tests that expected a pre-tool spawn to be sufficient.

**Verification:** `go test ./internal/cli ./internal/state ./internal/gate` rejects every failed/cancelled/manual-review case and accepts only a successful correlated reviewer.

### Task 6: Bind Gate B reviews to the current spec and diff

**Objective:** Prevent a reviewed old diff or old spec from being reused after source changes.

**Files:**
- Modify: `internal/state/reviews.go`
- Modify: `internal/state/session.go` if current diff identity is stored there
- Modify: `internal/gate/gate_b.go`
- Modify: `internal/cli/review.go`
- Reuse/extend: `internal/lens/diff.go`
- Tests: `internal/gate/gate_test.go`, `internal/cli/hook_verify_gates_test.go`, `internal/state/state_test.go`

**Steps:**
1. Define one canonical current-work digest from the session base and the normalized changed-path/content metadata used by the lens floor. Include the active spec and scenarios digests in the review binding.
2. Compute and record that digest at review time from the repository, not from caller input. Require the review's session ID, spec name/digest, base, floor digest, and current-work digest to match the live session and current floor at Gate B evaluation.
3. Reject reviews recorded before the latest source/test change, after an active spec switch, against another session, or with missing/invalid digest fields. Keep historical reviews for diagnostics but exclude them from the current verdict.
4. Ensure findings used by Gate B are from the current bound review set; do not let an old finding or a newly reused finding silently affect a different diff.
5. Add regression tests for mutate-after-review, change-active-spec-after-review, same diff in another session, changed scenarios/spec, and a valid unchanged review.

**Verification:** `go test ./internal/gate ./internal/cli` shows stale evidence cannot make Gate B pass, while an unchanged current session with completed reviewer, full floor coverage, and no blocking finding still passes.

### Task 7: Protect ACTIVE and resolve symlink aliases before policy checks

**Objective:** Make protected-file enforcement operate on the target path rather than a lexical alias.

**Files:**
- Modify: `internal/cli/hook_protect_approval.go`
- Modify: `internal/gate/policy.go`
- Modify: `internal/cli/hooks.go` if path canonicalization is shared there
- Modify: `internal/gate/classify.go` if canonical relative paths are centralized there
- Tests: `internal/cli/hooks_test.go`, `internal/gate/gate_test.go`, `internal/cli/hook_verify_gates_test.go`

**Steps:**
1. Add `.claude/fe/specs/ACTIVE` to the protected path set, with tests for direct writes, `rm`, rename/replace, and writes through shell-scanned targets.
2. Implement a shared resolver that makes an absolute path from the repository root, resolves existing symlink components, resolves the nearest existing parent for a new target, then appends the remaining lexical suffix. Keep paths outside the host repository outside the gate's scope.
3. Use the resolved repository-relative path in `protectApprovalPath`, shell command target checks, `Gate.CheckWrite`, `Gate.CheckBash`, and any hook path classification. Preserve lexical-path reporting in denial messages only as supplemental evidence; decisions use the resolved target.
4. Handle symlink-to-file, symlinked directory, `./`, parent segments, missing target, and symlink replacement safely. Do not follow a symlink outside the repository into a protected path; deny or classify it according to the existing outside-root policy rather than guessing.
5. Add tests proving aliases to `.claude/settings.json`, `.claude/fe/state`, `ACTIVE`, and `*.human.md` are denied with no bytes changed, while a non-protected in-repository alias remains governed by the resolved target's normal source/test policy.

**Verification:** `go test ./internal/cli ./internal/gate` covers direct and Bash paths, existing and not-yet-created targets, and symlink chains.

### Task 8: Allow same-file multi-hunk edits and preserve target identity

**Objective:** Enforce the documented single-target edit contract without rejecting valid same-file batches or dropping nested target paths.

**Files:**
- Modify: `integrations/runtime/adapter.ts`
- Modify: `integrations/runtime/cross-host.test.ts`
- Create or modify: `integrations/runtime/adapter.test.ts` if the repository's Bun test layout supports it
- Modify: `integrations/runtime/runtime-client.ts` only if the wire payload needs a typed target field
- Document: `docs/runtime-enforcement.md`

**Steps:**
1. Distinguish an edit array with one unique normalized target from an edit array containing multiple targets. Allow multiple hunks for one file and reject multi-target edits before calling `checkRuntime` or mutating any file.
2. Normalize relative, absolute, `./`, parent-segment, and host-specific target spellings against `ctx.cwd`. Preserve the target path in the translated tool arguments for every accepted hunk; do not silently discard nested `path`/`filePath`/`file_path` data.
3. Keep the rejection atomic for mixed batches, including a protected target plus an allowed target. Preserve existing behavior for a single edit and empty/invalid arrays according to the runtime contract.
4. Add tests for same-file two-hunk success, two-file rejection, mixed protected/allowed rejection with no partial call, path aliases, and all host tool-name variants. Update the documentation to say “single target, multiple hunks allowed.”

**Verification:** `bun test integrations/runtime/cross-host.test.ts integrations/runtime/adapter.test.ts` (or the repository's equivalent focused test set) passes, and `bun run typecheck` remains green.

### Task 9: Harden aggregation and wire protected promotion

**Objective:** Make no report-only shortcut capable of publishing an unqualified or rebuilt artifact.

**Files:**
- Modify: `tests/release/aggregate.ts`
- Create or modify: `tests/release/aggregate.test.ts`
- Modify: `.github/workflows/release-qualification.yml`
- Create or modify: `.github/workflows/release.yml` according to the repository's active release convention
- Modify: `Makefile`
- Modify: `.goreleaser.yaml` if staging needs a no-rebuild path
- Modify: `.github-example/workflows/release.yml` if it mirrors the active workflow

**Steps:**
1. Make the aggregator load the frozen policy and require exactly one report for each required host/version/platform tuple. Validate schema, status, step cardinality/order, candidate archive digest, manifest identity, host version, platform, workflow run/attempt, job name/conclusion, native IDs, reviewer evidence, transcript hashes, install identity, and both uninstall-isolation observations.
2. Query or consume trusted GitHub job metadata for the same workflow run and attempt. A failed, skipped, cancelled, timed-out, unavailable, stale, cross-run, or missing job blocks aggregation even if its JSON says `pass`. Require `actions: read` only where API lookup is used and keep report uploads sanitized.
3. Add negative aggregate tests for each review finding: four minimal pass JSON files, missing steps, fabricated IDs, stale attempt, wrong archive, missing hidden payload, failed job, absent reviewer result, stale transcript hash, and B changed by uninstall. Add one complete matching set that passes.
4. Replace direct `make release` publication with a guarded promotion target/job that requires the aggregate artifact and candidate digest. Stage release assets from the already-qualified candidate bytes; do not invoke a fresh GoReleaser build for promotion. Generate checksums from staged bytes and compare them with the build manifest before release-write credentials are available.
5. Add a protected promotion job after aggregate success. It must consume the candidate/archive from the build job, verify tag/version/source revision and asset checksums, and publish only those bytes. A repeated promotion refuses identity drift instead of overwriting different bytes.
6. Set `include-hidden-files: true` on candidate/report artifact uploads, use run-attempt-qualified artifact names, and ensure the aggregate runs with `always()` while still failing on missing required lane conclusions.

**Verification:** `bun test tests/release/aggregate.test.ts`; then exercise the workflow dry run with one missing report and one complete set. The missing report must prevent promotion; the complete set must stage exactly the candidate bytes.

### Task 10: Run repository gates and update claims

**Objective:** Verify the combined change and keep public release documentation honest.

**Files:**
- Modify only documentation files directly affected by the implemented host capabilities, especially `docs/runtime-enforcement.md` and `README.md`.

**Steps:**
1. Run focused Go tests for state, Gate B, hooks, and policy; focused Bun tests for release scripts and adapter behavior; run TypeScript typecheck.
2. Run the repository's release-candidate build and inspect the generated manifest/archive through the new extraction verifier.
3. Run the full Go test suite and existing Bun test command only after focused checks pass. Run `make fmt-check`, `make vet`, and the relevant Makefile check target.
4. Run each available native lane against one immutable candidate. Record unavailable/blocked capabilities as failures for required policy lanes; do not mark a lane pass from synthetic adapter tests.
5. Update host/version/platform claims, install/uninstall commands, and stop/reviewer semantics only from observed evidence. State explicitly if Codex remains blocked and therefore the four-host claim remains unpublished.

**Verification:** Report every command run and result. No release is considered qualified unless the protected aggregate and promotion path pass on the same candidate identity.

## Risks and decisions

- **Codex capability gap:** The safe choice is to block the four-host claim until Codex supplies native pre-execution veto plus correlated reviewer evidence. Publishing a narrower claim is a policy decision requiring an explicit required-host manifest and documentation update, not a hidden aggregator change.
- **Host event availability:** A host that exposes only notification callbacks cannot be credited with a stop veto. It may still qualify for edit enforcement and an observable end verdict if the policy says so.
- **Archive metadata:** Keep `manifest.json` outside the payload identity to avoid self-reference. Verify its declared payload and the archive digest separately.
- **Symlinks:** Canonicalization must resolve the nearest existing parent for new files and must not accidentally grant control over paths outside the repository. Prefer denial when the target cannot be safely resolved.
- **Dirty worktree:** Preserve all existing user changes and limit edits to the files listed by the implementation task that is being executed.
