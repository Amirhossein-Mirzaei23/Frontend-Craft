# Pi and OMP Runtime Enforcement Implementation Plan

> **For Hermes:** Use subagent-driven-development skill to implement this plan task-by-task.

**Goal:** Add native runtime-enforcement adapters for Pi and OMP so frontend-craft can block unsafe agent tool calls while preserving one shared Go policy engine and the existing Claude Code plugin.

**Architecture:** Keep policy, state, approvals, gate decisions, shell scanning, and review evidence in the existing Go binary. Add two thin TypeScript host adapters: one using Pi's `tool_call` extension event and one using OMP's compatible extension runner. Both adapters send canonical JSON requests to the Go runtime command and translate the result into the host's block/allow contract. Package both adapters from one cross-host package without claiming identical coverage where host events differ.

**Tech Stack:** Go standard library, existing `internal/hookproto`, `internal/gate`, `internal/state`, and `internal/cli`; TypeScript/Bun host extensions; Pi and OMP package manifests; focused Go, Bun, Pi, OMP, and end-to-end fixture tests.

---

## 1. Repository Context and Decisions

- Claude Code currently loads `hooks/hooks.json` and invokes the Go binary for Claude-specific `PreToolUse`, `PostToolUse`, `Stop`, and agent events.
- The existing Go implementation already owns the important decisions: spec/scenario gates, shell classification, approval protection, human-owned files, review-agent gating, check expiry, traceability, and Gate A/B verification.
- `frontend-craft sync` produces `AGENTS.md`, `.agents/skills/`, and `.codex/agents/`; those mirrors are advisory in hosts that do not execute Claude hooks. They are not runtime enforcement.
- OMP exposes an extension runner with pre-execution `tool_call` interception, post-execution `tool_result`, session/agent lifecycle events, installed-plugin manifests, and `omp.extensions` package entries. A blocked `tool_call` prevents the underlying tool from running.[1][2][3]
- OMP's safety-hook example demonstrates blocking a dangerous Bash call before execution.[4]
- Pi exposes TypeScript extensions and `tool_call` interception. Official examples block dangerous Bash commands and protected paths by returning `{ block: true, reason }`.[5][6][7]
- Pi and OMP extensions execute with the host process permissions; this feature is policy enforcement, not a sandbox. The adapters must document that boundary.[3][5]
- The third-party `pi-yaml-hooks` package demonstrates a shared hook configuration for Pi and OMP, but frontend-craft should keep its own adapters and policy engine.[8]
- Existing untracked files `eval-report.json` and `evals/cases/routes-quick-component/PresentationalComponent.jsx` are outside this plan. The implementer must preserve them until the developer decides whether to remove them.

### Non-goals

- Rewriting the Go gate engine in TypeScript.
- Providing a general OS sandbox or restricting code that bypasses the host tool loop.
- Making Pi or OMP behave exactly like Claude Code where their event models differ.
- Adding a model provider or changing the behaviour-eval runner contract.
- Supporting Windows in the first adapter release unless the host/runtime test proves the required process and path semantics.

---

## 2. Canonical Runtime Contract

### Task 2.1: Inventory Claude hook payloads and decisions

**Objective:** Freeze the request/response fields that Pi and OMP adapters must share with the existing Claude integration.

**Files:**
- Read: `hooks/hooks.json`
- Read: `internal/hookproto/protocol.go`
- Read: `internal/hookproto/protocol_test.go`
- Read: hook implementations under `internal/`
- Create: `docs/runtime-enforcement.md`

**Steps:**

1. List every current Claude event and the Go decision it invokes: pre-tool, post-tool, post-tool-failure, agent/task, session start, and stop.
2. Record the minimum canonical fields: event, session id, cwd, tool name, raw tool arguments, tool result/error, plugin root, and kill-switch state.
3. Document which decisions are fail-open on malformed input and which decisions are intentionally fail-closed while a gate is shut.
4. Add a contract table to `docs/runtime-enforcement.md`; do not change behaviour yet.
5. Verify the table against `go test ./internal/hookproto ./internal/gate ./internal/state`.

**Acceptance:** A host adapter implementer can map a Pi/OMP event without guessing the required Go payload or expected decision.

### Task 2.2: Add a one-shot Go runtime command

**Objective:** Expose the existing policy engine through a stable stdin/stdout command that both TypeScript adapters can call without duplicating decisions.

**Files:**
- Create: `internal/runtime/runtime.go`
- Create: `internal/runtime/runtime_test.go`
- Modify: `cmd/frontend-craft/main.go`
- Modify: `internal/cli/` command registration and help tests
- Modify: `docs/runtime-enforcement.md`

**Steps:**

1. Write tests for a canonical pre-tool allow response, a gate denial, malformed payload handling, and the `CRAFT_FRONTEND_HOOKS=off` bypass.
2. Run the focused tests and confirm the new package/command is absent or failing.
3. Implement `frontend-craft runtime check` as a JSON-lines or single-request command with machine-readable stdout and diagnostics only on stderr.
4. Reuse `internal/hookproto`, `internal/gate`, `internal/state`, and existing hook decision functions; do not copy policy branches into the new command.
5. Define a versioned response containing at least `action: allow|block`, `reason`, and optional `state/evidence` fields.
6. Add tests asserting stable output for the same request and no writes outside `.claude/fe/`.
7. Run `go test ./internal/runtime ./internal/hookproto ./internal/gate ./internal/state` and `go vet ./...`.

**Acceptance:** A host-independent process can send one canonical event to the Go binary and receive a deterministic allow/block decision.

### Task 2.3: Measure process-call overhead

**Objective:** Confirm that invoking the static Go binary per tool event is acceptable before designing a persistent daemon.

**Files:**
- Create: `internal/runtime/benchmark_test.go` or a temporary benchmark removed after measurement
- Modify: `docs/runtime-enforcement.md`

**Steps:**

1. Benchmark 100 and 500 no-op runtime checks using a small synthetic repository.
2. Measure cold-start and warm filesystem-cache latency separately.
3. Set an explicit budget for adapter calls; document the result.
4. If the budget is missed, design a versioned long-lived JSON-lines mode before writing adapters. Do not silently add a background daemon.
5. Remove any temporary benchmark helper not intended for the repository.

**Acceptance:** The adapter invocation strategy is selected using measured latency, not assumption.

---

## 3. Shared Pi/OMP Package

### Task 3.1: Define the package manifest and binary resolution

**Objective:** Make the repository installable by both Pi and OMP without breaking the Claude marketplace plugin.

**Files:**
- Create: `package.json`
- Create: `integrations/runtime/README.md`
- Create: `integrations/runtime/bin-resolver.ts`
- Test: `integrations/runtime/bin-resolver.test.ts`

**Steps:**

1. Add a package manifest with both host entry declarations:
   - `omp.extensions` pointing to the OMP adapter.
   - `pi.extensions` pointing to the Pi adapter.
2. Keep the package dependency-free at runtime; host SDK imports must be type-only or resolved by the host.
3. Resolve the matching `frontend-craft` binary from the installed package root using OS and architecture, matching the existing POSIX shim behaviour.
4. Refuse missing or non-executable binaries with a clear diagnostic; never silently allow a policy decision because the adapter cannot start unless the documented fail-open contract applies.
5. Add unit tests for Linux/macOS and amd64/arm64 mappings, unsupported platforms, and package-root resolution.
6. Run the TypeScript/Bun static validation used by the repository and `git diff --check`.

**Acceptance:** `pi install` and `omp plugin install` can identify the correct host entry point and the adapter can locate a shipped binary without relying on the caller's `PATH`.

### Task 3.2: Add the shared adapter transport

**Objective:** Provide one host-neutral transport helper for sending canonical JSON to `frontend-craft runtime check`.

**Files:**
- Create: `integrations/runtime/runtime-client.ts`
- Test: `integrations/runtime/runtime-client.test.ts`
- Modify: `docs/runtime-enforcement.md`

**Steps:**

1. Write tests using a fake executable for valid allow/block JSON, malformed stdout, non-zero exit, timeout, and oversized output.
2. Implement argument-safe process spawning without shell interpolation.
3. Pass the repository cwd and plugin root explicitly; do not inherit mutable policy configuration from model text.
4. Normalize transport failures into a documented adapter result and diagnostic path.
5. Ensure the kill switch is checked by the Go engine and not reimplemented inconsistently in TypeScript.
6. Add a timeout appropriate for a synchronous pre-tool hook and document the failure mode.

**Acceptance:** Both host adapters can call the same client and receive a typed result without shell injection or output ambiguity.

---

## 4. OMP Runtime Adapter

### Task 4.1: Implement OMP pre-tool interception

**Objective:** Block unsafe `bash`, `write`, and `edit` calls in OMP before the host executes them.

**Files:**
- Create: `integrations/runtime/omp.ts`
- Create: `integrations/runtime/omp.test.ts`
- Modify: `package.json`

**Steps:**

1. Write adapter tests with a mocked OMP `ExtensionAPI` for tool-call allow, block, malformed arguments, and runtime-client failure.
2. Map OMP tool names and arguments to the canonical runtime request without changing the original arguments.
3. Return OMP's `{ block: true, reason }` for a Go `block` response.
4. Preserve the existing frontend-craft fail-open rule for malformed host payloads; do not convert every transport failure into an allow without recording a diagnostic.
5. Ensure `CRAFT_FRONTEND_HOOKS=off` behaves exactly as in Claude mode.
6. Run the focused adapter tests and a local OMP session using `omp --extension` or the package manifest.

**Acceptance:** A blocked OMP tool call never reaches the underlying tool, and an ordinary allowed call remains unchanged.

### Task 4.2: Implement OMP post-tool and lifecycle events

**Objective:** Preserve post-Bash violation recording and stop/session verification in OMP.

**Files:**
- Modify: `integrations/runtime/omp.ts`
- Modify: `integrations/runtime/omp.test.ts`
- Modify: `internal/runtime/runtime.go` if a new event field is required
- Modify: `docs/runtime-enforcement.md`

**Steps:**

1. Write tests for `tool_result` success, `tool_result` failure, agent end, and session shutdown.
2. Map OMP `tool_result` to the canonical post-tool request, including `isError` and tool-call identity.
3. Invoke the existing Bash-after policy after Bash success and failure, preserving the snapshot/violation state model.
4. Invoke Gate A/B verification at the closest reliable OMP session/agent stop event.
5. Document event timing differences and any OMP surfaces that cannot be observed.
6. Run OMP extension tests and the synthetic workflow integration test.

**Acceptance:** OMP records post-tool violations and refuses a completed session when the existing Go verifier says evidence is missing or a high/critical finding is unresolved.

### Task 4.3: Package and trust the OMP adapter

**Objective:** Make the OMP adapter installable and inspectable as a normal OMP plugin.

**Files:**
- Modify: `package.json`
- Modify: `integrations/runtime/README.md`
- Modify: `.github/workflows/ci.yml`
- Modify: `README.md`

**Steps:**

1. Test local installation through `omp plugin install` or `omp plugin link`.
2. Test project-scoped and user-scoped installation without overwriting existing extensions.
3. Add CI validation for manifest fields, entry files, and adapter type checks.
4. Add an installation example and explain that extensions run with OMP process permissions.
5. Add an explicit capability report showing `full` enforcement only when the OMP adapter is loaded and the Go binary is available.

**Acceptance:** A fresh OMP installation can load the adapter, show it in its plugin/extension inventory, and report its runtime capability honestly.

---

## 5. Pi Runtime Adapter

### Task 5.1: Implement Pi pre-tool interception

**Objective:** Block unsafe `bash`, `write`, and `edit` calls in Pi before execution.

**Files:**
- Create: `integrations/runtime/pi.ts`
- Create: `integrations/runtime/pi.test.ts`
- Modify: `package.json`

**Steps:**

1. Write tests with a mocked Pi `ExtensionAPI` for allow, block, malformed payload, and transport failure.
2. Subscribe to Pi's `tool_call` event and map Pi inputs to the canonical runtime request.
3. Return `{ block: true, reason }` for policy denials.
4. Keep host UI interaction out of the core policy path; a later UI layer may show confirmation, but the first adapter must be deterministic in print/RPC mode.
5. Run the focused adapter tests and a local Pi session with `pi --extension`.

**Acceptance:** Pi blocks a denied tool call before execution and preserves allowed calls.

### Task 5.2: Implement Pi post-tool and lifecycle events

**Objective:** Preserve post-tool violation recording and session verification in Pi.

**Files:**
- Modify: `integrations/runtime/pi.ts`
- Modify: `integrations/runtime/pi.test.ts`
- Modify: `internal/runtime/runtime.go` if a new event field is required
- Modify: `docs/runtime-enforcement.md`

**Steps:**

1. Write tests for `tool_result`, failed tool results, `agent_end`, and session shutdown.
2. Map Pi results and errors to the canonical post-tool request.
3. Invoke Bash-after verification for successful and failed Bash calls.
4. Invoke Gate A/B verification at the most reliable Pi end-of-session event.
5. Document Pi's non-interactive behaviour and the fact that extensions are not a process sandbox.
6. Run Pi extension tests and the synthetic workflow integration test.

**Acceptance:** Pi records violations and rejects a completed workflow when the Go verifier says required evidence is absent.

### Task 5.3: Package and trust the Pi adapter

**Objective:** Make the adapter installable from the repository or a release package using Pi's package system.

**Files:**
- Modify: `package.json`
- Modify: `integrations/runtime/README.md`
- Modify: `.github/workflows/ci.yml`
- Modify: `README.md`

**Steps:**

1. Test local installation with `pi install ./` or the final package path.
2. Test project-local installation and user installation separately.
3. Verify Pi's project trust flow before loading project-owned runtime code.
4. Add CI checks for the `pi.extensions` manifest and adapter type checks.
5. Document the install, trust, disable, update, and removal commands.

**Acceptance:** A fresh Pi installation loads the adapter from the package manifest and reports whether runtime enforcement is active.

---

## 6. Shared Capability and Diagnostics Surface

### Task 6.1: Add runtime capability detection

**Objective:** Let users see exactly which enforcement surfaces are active in each host.

**Files:**
- Modify: `internal/cli/` command routing
- Create: `internal/capability/` or extend the existing doctor package
- Modify: `cmd/frontend-craft/main.go`
- Test: focused CLI/doctor tests
- Modify: `README.md`

**Steps:**

1. Add `frontend-craft doctor --harness claude|omp|pi|all` or an equivalent machine-readable field to the existing doctor output.
2. Report binary version, adapter version, loaded entry path, supported events, kill-switch state, and enforcement mode.
3. Distinguish `full`, `advisory`, `degraded`, and `unavailable`; do not call a skills-only mirror “enforced.”
4. Add JSON tests for each mode and missing-binary conditions.
5. Run `make doctor`, focused doctor tests, and `go test ./...`.

**Acceptance:** Users can diagnose whether a host is actually enforcing frontend-craft before trusting it.

### Task 6.2: Add cross-host fixture tests

**Objective:** Prove that the same policy request has the same decision across Claude, OMP, and Pi adapters.

**Files:**
- Create: `tests/runtime/fixtures/` canonical request/response fixtures
- Create: `tests/runtime/omp_test.ts`
- Create: `tests/runtime/pi_test.ts`
- Modify: `tests/integration_test.go`
- Modify: `.github/workflows/ci.yml`

**Steps:**

1. Create fixtures for source-before-spec, test-before-scenarios, shell write, ordinary test command, approval protection, human-owned file, and Gate B missing evidence.
2. Assert Go, OMP, and Pi adapters produce equivalent allow/block decisions and equivalent reason categories.
3. Add both firing and non-firing tests for every adapter rule.
4. Add malformed-payload and kill-switch fixtures.
5. Run the fixture suite without network access and fail CI on drift.

**Acceptance:** Adapter differences are limited to host serialization and display text; policy outcomes remain consistent.

---

## 7. Distribution and Documentation

### Task 7.1: Define release packaging

**Objective:** Ship the Go binaries and TypeScript adapters together for Claude, OMP, and Pi.

**Files:**
- Modify: `.goreleaser.yaml`
- Modify: `Makefile`
- Modify: `.github/workflows/ci.yml`
- Modify: `.claude-plugin/marketplace.json`
- Modify: `README.md`
- Modify: `docs/runtime-enforcement.md`

**Steps:**

1. Decide whether the cross-host package is the repository root or a separate published package; prefer one package only if both hosts can consume its manifest safely.
2. Include adapter sources, package manifests, and all required platform binaries in release assets.
3. Add release checks that compare adapter and Go policy versions.
4. Add installation examples for Claude, OMP, Pi, and advisory Codex/Hermes mirrors.
5. Add a release smoke test that installs from a local release layout rather than the working tree.
6. Keep the first release platform matrix explicit; do not claim Windows support unless tested.

**Acceptance:** A release artifact can be installed by each supported host and `doctor --harness all` reports the correct capability.

### Task 7.2: Update generated mirrors and user-facing docs

**Objective:** Keep instructions honest and synchronized after adapters ship.

**Files:**
- Modify source skills/agent docs under `skills/` and `agents/`
- Regenerate: `AGENTS.md`, `.agents/skills/`, `.codex/agents/`
- Modify: `README.md`
- Modify: `docs/runtime-enforcement.md`

**Steps:**

1. Explain the difference between runtime enforcement and advisory instructions.
2. Document host-specific installation, update, disable, trust, and removal paths.
3. Document direct tool-loop bypasses and the process-permission boundary.
4. Run `frontend-craft sync` and `frontend-craft doctor --json`.
5. Run `claude plugin validate .`, `git diff --check`, and the repository's full focused checks.

**Acceptance:** No generated or user-facing document claims that Codex, OMP, or Pi has enforcement when only skills are loaded.

---

## 8. Verification Matrix

| Area | Check | Expected result |
|---|---|---|
| Go policy | `go test ./internal/... ./tests/... -count=1` | Shared decisions pass |
| Go quality | `make check` | Format, vet, tests, and build pass |
| OMP adapter | Bun/TypeScript focused tests | Allow/block/error cases pass |
| Pi adapter | Bun/TypeScript focused tests | Allow/block/error cases pass |
| OMP runtime | Local `omp` session with adapter | Denied tool never executes |
| Pi runtime | Local `pi` session with adapter | Denied tool never executes |
| Claude regression | Existing hook tests and `claude plugin validate .` | Existing plugin remains valid |
| Cross-host contract | `tests/runtime` fixture suite | Decisions match across hosts |
| Generated docs | `frontend-craft sync` then `frontend-craft doctor --json` | No stale mirrors |
| Release layout | Local packaged install smoke test | Binary and adapter resolve correctly |
| Security | Malformed payload, path traversal, shell quoting, missing binary | No unintended execution or policy bypass |

---

## 9. Risks and Mitigations

- **Host event drift:** Pin and test supported Pi/OMP versions; report unsupported versions instead of guessing.
- **Policy divergence:** Keep all decisions in Go and use canonical fixtures; TypeScript adapters only translate events.
- **Hook bypasses:** Document that host bridge calls, manually executed shell commands outside the agent tool loop, and external processes may not emit `tool_call` events.
- **Fail-open versus fail-closed mismatch:** Preserve the existing per-hook contract in the canonical runtime command and test it separately for malformed payloads, unavailable binary, and closed gates.
- **Process overhead:** Benchmark one-shot calls before introducing a persistent process; if needed, add a versioned JSON-lines mode with explicit lifecycle cleanup.
- **Package trust:** Require project trust before loading project-owned Pi/OMP code and document review of extensions before installation.
- **Binary/package mismatch:** Embed or resolve the matching binary version and make `doctor` report mismatches.
- **Conflicting installed extensions:** Use stable extension IDs, document disable controls, and add duplicate-load tests.
- **Untracked workspace artifacts:** Preserve the existing untracked eval report and fixture file until the developer explicitly decides their disposition.

---

## 10. Phase Gates

### Gate A — Shared contract

- Canonical runtime request/response is documented and tested.
- Go runtime command reuses existing policy code.
- No Claude hook regression.

### Gate B — OMP adapter

- OMP pre-tool blocking works for `bash`, `write`, and `edit`.
- Post-tool and lifecycle evidence is recorded.
- OMP package installation and capability diagnosis pass.

### Gate C — Pi adapter

- Pi pre-tool blocking works for `bash`, `write`, and `edit`.
- Post-tool and lifecycle evidence is recorded.
- Pi package installation, trust, and capability diagnosis pass.

### Gate D — Cross-host release

- Cross-host fixtures agree.
- `make check`, TypeScript checks, host smoke tests, plugin validation, and doctor pass.
- Documentation distinguishes full enforcement from advisory mirrors.
- A tagged release layout installs successfully on each claimed host.

---

## Sources

[1] https://raw.githubusercontent.com/can1357/oh-my-pi/main/docs/hooks.md
[2] https://raw.githubusercontent.com/can1357/oh-my-pi/main/docs/extensions.md
[3] https://raw.githubusercontent.com/can1357/oh-my-pi/main/docs/extension-loading.md
[4] https://raw.githubusercontent.com/can1357/oh-my-pi/main/docs/skills/examples/safety-hook/README.md
[5] https://pi.dev
[6] https://github.com/earendil-works/pi/tree/main/packages/coding-agent/examples/extensions/permission-gate.ts
[7] https://github.com/earendil-works/pi/tree/main/packages/coding-agent/examples/extensions/protected-paths.ts
[8] https://pi.dev/packages/pi-yaml-hooks
