# Release Qualification: Removing the Native Host Limitation

The current limitation exists because `tests/release/hosts/*.ts` intentionally return `unavailable`. They are safety placeholders, not real host integrations. Fix it by replacing each placeholder with a real driver that installs the candidate, launches the pinned host, executes the workflow, captures evidence, and cleans up.

## 1. Establish host runners

Use trusted CI runners with the exact versions from the plan:

- Claude Code `2.1.337`
- omp `19.4.9`
- Pi `1.6.0`
- Codex CLI `0.157.1`

Each runner must:

- Install the host version explicitly.
- Use credentials through CI secrets.
- Create a temporary shared `HOME` or host profile.
- Disable inherited user extensions and global configuration.
- Never use the source checkout as the installed artifact.
- Download or unpack only `dist/candidate/`.

The candidate manifest must be the source of truth:

```sh
make release-candidate
bun tests/release/qualify.ts \
  --host claude \
  --manifest dist/candidate/manifest.json
```

## 2. Implement one driver at a time

Start with Claude because it has the strongest hook and lifecycle model.

Each driver should implement these phases:

```text
prepare profile
create project A and project B
install candidate in A
restart host
verify package identity
invoke router
attempt blocked source edit
approve through developer CLI
retry permitted source edit
attempt protected rules.human.md edit
run Gate A checks
attempt completion before review
invoke packaged reviewer
record review evidence
complete successfully
uninstall from A
restart A and B
verify isolation
```

The driver should return `pass` only when every phase succeeds.

## 3. Add reusable driver helpers

Create shared utilities in `tests/release/host-support.ts` for:

- Running commands with sanitized environments.
- Capturing stdout, stderr, exit code, and duration.
- Hashing fixture files before and after each operation.
- Verifying candidate files against `manifest.json`.
- Creating and committing fixture repositories.
- Restarting a host process.
- Writing sanitized transcripts.
- Recording machine-readable evidence.

Avoid putting policy decisions in these helpers. The Go runtime and shipped host adapter remain authoritative.

A result should look like:

```json
{
  "host": "claude",
  "version": "2.1.337",
  "artifactIdentity": "...",
  "step": "protected-edit",
  "expected": "plugin-specific denial and unchanged file",
  "observed": "blocked: rules.human.md is developer-owned",
  "status": "pass",
  "beforeSha256": "...",
  "afterSha256": "...",
  "transcript": "reports/claude/protected-edit.json"
}
```

## 4. Claude driver

The Claude driver should:

1. Install the immutable marketplace revision with project scope.
2. Verify Claude discovers the namespaced router, for example `/frontend-craft:craft`.
3. Start a real Claude session in project A.
4. Trigger the router with a task carrying an explicit rule.
5. Confirm that the task spec is created in A.
6. Request a native source edit before approval and assert:
   - Claude receives a blocked tool result.
   - The reason comes from the plugin.
   - The source hash is unchanged.
7. Run the developer approval command outside the model/tool loop.
8. Retry the edit and assert exact expected bytes.
9. Edit `rules.human.md` and assert plugin-specific denial.
10. Run Gate A, invoke the packaged reviewer, and complete the workflow.
11. Uninstall the project plugin and verify hooks/router discovery disappear.

The driver must correlate the reviewer invocation with the active Claude session. A text response saying “review completed” is not sufficient.

## 5. omp and Pi drivers

For omp and Pi, use the actual project installation mechanism supported by the pinned version.

Do not use:

```sh
omp plugin link --scope project ...
```

unless testing proves that it is genuinely project-isolated. The plan specifically warns that this may register globally in omp `19.4.9`.

For each host verify:

- Project A discovers the installed extension.
- Project B does not discover it after installing only in A.
- Native `write`, `edit`, and `bash` calls reach `integrations/runtime/adapter.ts`.
- Relative, absolute, and equivalent path spellings are normalized.
- Multi-edit requests reject atomically when one target is protected.
- The reviewer is launched through the host's supported subagent mechanism.
- The host's end verdict is captured, even if it cannot veto shutdown.

For Pi, make sure the packaged `package.json` declares the extension:

```json
{
  "pi": {
    "extensions": ["./integrations/runtime/pi.ts"]
  }
}
```

Then restart Pi and verify extension discovery from the installed candidate rather than the checkout.

## 6. Codex requires a capability decision

Codex should not be forced into a passing lane unless it provides both:

1. A supported project-scoped installation.
2. A trustworthy pre-execution veto for native edit tools.
3. Observable reviewer invocation evidence tied to the active session.

The current `.codex/agents` mirrors are not enough. They are advisory definitions and do not enforce the Go policy.

First run a capability probe against Codex:

```text
Can a project-local package register an agent or hook that runs before the native edit tool?
Can that hook return a denial that prevents the edit?
Can the host expose which reviewer subagent actually ran?
Can that event be correlated with the active session?
```

If any answer is no, keep Codex marked `unavailable` or `blocked`. The correct fix is either:

- Add a supported Codex integration that satisfies those requirements, or
- Remove Codex from the required compatibility claim and document it as unsupported.

Do not convert the Codex driver to `pass` based on shell interception, copied Markdown, model claims, or manually populated state.

## 7. Make the workflow install the actual candidate

The qualification workflow uploads `dist/candidate`, but the host drivers still need to consume it.

Each driver should install from:

```ts
context.candidateRoot
```

and never from:

```ts
process.cwd()
```

Before running the host, verify:

```ts
candidateRoot !== repositoryRoot
```

Also verify that the resolved runtime binary belongs to the candidate:

```sh
sha256sum "$CANDIDATE/bin/frontend-craft-linux-amd64"
```

The report should include that digest.

## 8. Add fixture-level assertions

Before spending time on CI credentials, add deterministic adapter tests for:

- Relative source paths.
- Absolute source paths.
- `./rules.human.md`.
- Parent-directory path normalization.
- Multi-target edit rejection without partial writes.
- Tool names from each host.
- Reviewer role normalization.
- Session ID propagation.

These are fast tests and can validate the host-independent parts locally.

## 9. Promotion gate

The release workflow must fail promotion when any required lane is:

- `fail`
- `unavailable`
- timed out
- missing
- unable to produce reviewer evidence
- unable to verify uninstall isolation

The aggregate gate should require:

```text
claude = pass
omp    = pass
pi     = pass
codex  = pass
```

If Codex remains unsupported, the release should publish only a narrower claim, such as:

```text
Qualified: Claude Code, omp, Pi
Unverified or blocked: Codex CLI
```

## Recommended implementation order

1. Build shared host-test utilities.
2. Implement and verify the Claude driver.
3. Add the Claude lane to trusted CI.
4. Implement omp project isolation and reviewer evidence.
5. Implement Pi package discovery and reviewer evidence.
6. Probe Codex capabilities.
7. Either implement a real Codex integration or explicitly remove it from the required claim.
8. Add aggregate promotion enforcement.
9. Run the full matrix against one immutable candidate.

The key rule is: a driver must prove behavior through the real host process. If the host cannot expose the required enforcement or review evidence, report it as blocked rather than weakening the criterion.
