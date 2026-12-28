# Gate B and Release Review Fixes Implementation Plan

> **For Hermes:** Use subagent-driven-development skill to implement this plan task-by-task.

**Goal:** Repair the eight review findings so Gate B accepts only completed, provenance-bound reviews, all supported host lanes emit valid qualification evidence, and the UI does not present stale reviews as passed.

**Architecture:** Keep Go state and Gate B as the authority for reviewer identity, completion, session binding, and current-work validity. Treat Claude hooks and Pi/OMP adapters as event-transport layers that must preserve the same correlation IDs. Make qualification reports derive platform and reviewer evidence from validated runtime results, then aggregate only artifacts matching the exact workflow run and attempt.

**Tech Stack:** Go, Bun/TypeScript, GitHub Actions, Claude hook JSON, existing Gate B/state/release test suites.

---

## Current context and assumptions

- `internal/gate/gate_b.go` already requires `Completed`, `CompletedAt`, `SpawnID`, and matching `ResultID`; the integration fixture is stale rather than the contract being weakened.
- `internal/cli/runtime.go` already routes Agent/Task completion for Pi/OMP, but Claude's `PostToolUse` and `PostToolUseFailure` manifest entries only match Bash.
- `integrations/runtime/adapter.ts` forwards `session_id` only when `sessionManager` exists. Go admission falls back to the stored current session; completion must use the same fallback or an equivalent persisted correlation.
- `tests/release/qualify.ts` has enough result-level review evidence to populate report-level evidence, but currently discards it and writes Node's raw `process.arch`.
- The current `review record` path binds a round to an eligible completed spawn but accepts caller-supplied lenses/findings without proving they came from that review result. The implementation must introduce a canonical reviewer receipt/content digest rather than merely adding another caller-controlled flag.
- Preserve existing user changes and do not weaken fail-open behavior for malformed hook payloads.

## Proposed approach

1. Update all fixtures to model the new admission -> successful completion -> bound review lifecycle.
2. Wire Claude's Agent/Task completion events and make completion resolve an omitted parent session from the current host session.
3. Add a runtime-owned reviewer receipt containing result identity, transcript digest, and canonical review-content digest; require `review record` to match that receipt.
4. Normalize release platform architecture at report creation, copy review evidence from the passing `review-execution` result, and correct the artifact download glob.
5. Reuse Gate B eligibility in the UI and render an explicit round status instead of hard-coding `passed`.
6. Run focused Go and Bun checks after each implementation slice, then the relevant full suites once all edits are complete.

---

## Implementation plan

### Task 1: Repair Gate B integration fixtures and strengthen review provenance

**Objective:** Make the integration test represent a completed reviewer and prevent a parent from recording arbitrary review content under a real spawn.

**Files:**
- Modify: `tests/integration_test.go:84-115`
- Modify: `internal/state/spawns.go`
- Modify: `internal/state/reviews.go`
- Modify: `internal/cli/hook_agent_gate.go`
- Modify: `internal/cli/review.go`
- Test: `internal/cli/hook_agent_gate_test.go`
- Test: `internal/cli/review_test.go`
- Test: `internal/state/state_test.go`
- Test: `internal/gate/gate_test.go`

**Steps:**

1. Change the synthetic integration fixture to add a reviewer spawn with `Completed: true`, non-empty `CompletedAt`, and `ResultID`; add the review with matching `SpawnID`, `ResultID`, session, and current binding fields. Keep the negative Gate B assertion for an empty evidence set.
2. Define a runtime-owned reviewer receipt on the spawn/completion evidence. It must include the matched parent session, `ResultID`, transcript SHA-256, and a canonical SHA-256 of the structured review payload (lenses, findings, and notes). Do not use a raw caller-supplied hash as proof.
3. Populate the receipt only in successful Agent/Task completion handling, using the host result/transcript channel. Failed, cancelled, timed-out, malformed, or mismatched completion events must leave the receipt absent and the spawn ineligible.
4. Make `review record` select the completed reviewer spawn, derive the session/agent/result identity from it, and verify that the submitted review document canonicalizes to the stored reviewer-content digest. Reject a document with fabricated lenses/findings, a different result ID, a different transcript digest, or no receipt.
5. Preserve the existing `--spawn-id` disambiguation, but make it select among measured completed reviewer spawns rather than authorize arbitrary metadata. Keep historical records readable while only receipt-bound rounds count for Gate B.
6. Add negative tests for pre-tool-only spawns, failed completion, wrong session, mismatched result ID, fabricated review content, and review-before-completion; retain the valid successful-review test.

**Verification:** `go test ./internal/state ./internal/gate ./internal/cli ./tests -count=1` passes, and `TestSyntheticTaskWorkflow` no longer fails at Gate B.

**Risk:** Claude, Pi, and OMP may expose different result/transcript shapes. Normalize those shapes at the adapter/protocol boundary and fail closed for missing reviewer receipts; do not make Gate B infer provenance from timestamps alone.

### Task 2: Wire Claude Agent/Task completion hooks

**Objective:** Ensure native Claude reviewer spawns reach the same completion path as Pi/OMP runtime events.

**Files:**
- Modify: `hooks/hooks.json:76-95`
- Modify: `internal/cli/doctor_test.go` if hook inventory assertions need updating
- Test: `internal/cli/runtime_test.go`
- Test: `internal/cli/hook_agent_gate_test.go`
- Test: `internal/cli/hooks_test.go` if manifest-level hook behavior is covered there

**Steps:**

1. Add `Agent|Task` matchers under both `PostToolUse` and `PostToolUseFailure`, invoking the completion hook rather than the admission hook. Leave the existing Bash matcher unchanged.
2. Confirm the Claude payload field used for successful tool output is decoded into the runtime result field; if Claude uses a different native key, add the narrow protocol alias and test both successful and failed payloads. Do not treat a missing result as successful completion.
3. Add manifest/doctor coverage proving Agent and Task completion hooks are wired for both success and failure events.
4. Exercise a successful Claude-shaped completion and assert the stored spawn becomes completed with the extracted result ID; exercise cancellation/failure and assert it remains incomplete.

**Verification:** `go test ./internal/cli -count=1` passes, including hook wiring and completion tests.

### Task 3: Preserve omitted adapter session identity

**Objective:** Allow Pi/OMP completions to correlate with the session selected during admission even when no `sessionManager` is available.

**Files:**
- Modify: `internal/cli/hook_agent_gate.go:96-106`
- Modify: `integrations/runtime/adapter.ts:45-62` only if transport-side correlation is required
- Test: `internal/cli/runtime_test.go`
- Test: `internal/cli/hook_agent_gate_test.go`
- Test: `integrations/runtime/adapter.test.ts`
- Test: `integrations/runtime/cross-host.test.ts`

**Steps:**

1. In completion handling, resolve an empty payload session through the same `Store.CurrentSessionID()` fallback used by admission before calling `CompleteSpawn`. Keep explicit non-empty sessions strict: a wrong session must not complete the spawn.
2. If the adapter needs state to preserve a session between tool call and result, store only the tool-call correlation needed for the lifecycle and clear it after completion; do not cache a global mutable session that can cross requests.
3. Add a runtime test whose admission has a stored current session but whose completion request omits `session_id`; assert successful completion and matching result ID. Add a wrong-session negative case.
4. Keep adapter wire tests asserting that an explicitly available session is forwarded unchanged and that omitted sessions remain safe.

**Verification:** `go test ./internal/cli -count=1` and `bun test integrations/runtime/adapter.test.ts integrations/runtime/cross-host.test.ts` pass.

### Task 4: Fix qualification artifact discovery, platform normalization, and evidence propagation

**Objective:** Make every valid x64 report pass the frozen platform policy and make aggregation receive the reviewer evidence it requires.

**Files:**
- Modify: `.github/workflows/release-qualification.yml:76`
- Modify: `tests/release/qualify.ts:20-40,114-120`
- Modify: `tests/release/policy.ts` if a shared architecture normalizer belongs there
- Modify: `tests/release/hosts/types.ts` only if the receipt fields need to be represented
- Test: `tests/release/qualification.test.ts`
- Test: `tests/release/aggregate.test.ts`

**Steps:**

1. Change the download pattern to match the emitted artifact name exactly: `release-qualification-*-<run_id>-<run_attempt>`. Remove the extra wildcard segment that currently requires an impossible name shape.
2. Add one release-platform architecture normalizer mapping Node `x64` to policy `amd64`, preserving `arm64`, and rejecting unsupported values instead of inventing a platform. Use the normalized value in the emitted report.
3. After results are finalized, locate the `review-execution` result and copy its `reviewerSpawnId`, `reviewerResultId`, and `transcriptSha256` into report-level `evidence`. Copy only validated result fields; do not fabricate defaults when the step is unavailable or failed.
4. Keep `sourceFilesOutsideProjects` as independent evidence and ensure report validation still requires the three reviewer fields to match the passing `review-execution` result byte-for-byte.
5. Add a report fixture with `process.arch === "x64"` semantics and assert it emits `amd64`; add a complete report fixture that passes aggregate validation when top-level evidence is copied from the review step; retain the missing-evidence rejection.
6. Add a lightweight artifact-name/glob regression check if the workflow test harness supports it; otherwise validate the corrected pattern against the four emitted matrix names during CI review and document the expected match set in the test fixture.

**Verification:** `bun test tests/release/qualification.test.ts tests/release/aggregate.test.ts` passes, and the workflow pattern matches each `release-qualification-<host>-<run_id>-<run_attempt>` artifact while matching no other run/attempt.

**Risk:** `process.arch` is runtime-specific. Keep the normalizer at the report boundary so policy and artifact naming continue to use the frozen `amd64` vocabulary without changing unrelated Node behavior.

### Task 5: Stop fabricated review rounds from appearing as passed in the UI

**Objective:** Make stale, unbound, and rejected rounds visible as non-passing or omit them from the current review-round list, using the same eligibility rules as Gate B.

**Files:**
- Modify: `internal/ui/ui.go:87-105,229-236`
- Modify: `internal/gate/gate_b.go` only if an eligibility/status helper must be exported
- Modify: `hooks/mod/craft.tsx:45-50,125-128`
- Test: `internal/ui/ui_test.go`
- Test: `hooks/mod/craft.test.tsx`

**Steps:**

1. Add a review-round status field to the UI model, with at least `passed` for a current eligible round and `stale`/`rejected` for a session review excluded by current binding, completion, or result-ID rules.
2. Reuse the Gate B eligibility helper rather than duplicating binding checks in the UI. Keep stale rounds available for diagnostics if useful, but never classify them as current passed rounds.
3. Render `Badge value={round.status}` in `craft.tsx`; remove the hard-coded `passed` value. Keep the Gate B summary badge driven by the actual gate result.
4. Add a Go UI regression fixture with one valid bound review and one stale/mismatched review; assert only the valid review is passed and the stale one is not. Add a component test that renders a stale round and asserts its badge receives `stale` (or the chosen non-pass status).

**Verification:** `go test ./internal/ui -count=1` and `bun test hooks/mod/craft.test.tsx` pass.

### Task 6: Run the integrated verification pass

**Objective:** Prove the fixes work together without weakening unrelated enforcement.

**Files:**
- No new production files; update only focused assertions exposed by the preceding tasks.

**Steps:**

1. Run the focused Go suites: `go test ./internal/state ./internal/gate ./internal/cli ./internal/ui ./tests -count=1`.
2. Run the focused Bun suites: `bun test integrations/runtime/adapter.test.ts integrations/runtime/cross-host.test.ts hooks/mod/craft.test.tsx tests/release/qualification.test.ts tests/release/aggregate.test.ts`.
3. Run the TypeScript check: `bun run typecheck`.
4. Run `go test ./... -count=1` and `bun test integrations/runtime hooks/mod/craft.test.tsx` after the last edit. Record any unrelated pre-existing failure separately; do not relax an assertion to hide a regression.
5. Inspect the final diff for these invariants: no pre-tool spawn satisfies Gate B, every accepted review has matching spawn/result/session/binding/receipt evidence, Claude has Agent/Task completion hooks for success and failure, x64 reports as amd64, report-level reviewer evidence matches `review-execution`, and stale UI rounds are never labelled passed.

**Verification:** All commands above pass, or any unrelated pre-existing failure is explicitly reported with its command and cause.

## Open questions to resolve during implementation

- Confirm the exact Claude `PostToolUse` result field and whether its transcript path is readable by the hook process. If it differs from Pi/OMP, add a protocol adapter, not host-specific Gate B logic.
- Confirm the canonical structured review envelope emitted by reviewer agents. If the current hosts emit only prose, define the smallest versioned receipt format and require the reviewer runtime to emit it before allowing `review record` to persist a round.
- Decide whether stale rounds remain in the UI with a non-pass status or are omitted entirely. The safety requirement is fixed: only current Gate B-eligible rounds may display `passed`.
