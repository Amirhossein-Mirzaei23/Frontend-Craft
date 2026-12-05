# state

Everything the plugin writes into a host repository, under `.claude/fe/`.

Implemented in Phase 1:

- `WriteFileAtomic` — temp file, `fsync`, `rename`, then the directory entry.
  A hook that dies mid-write must not leave a truncated `session.json`.
- `Digest` and `FileDigest` — SHA-256, the binding between an approval and the
  bytes it covered.
- The approval model. A spec approval is bound to the digest of `spec.md`; a
  scenarios approval is bound to the digest of `scenarios.md` **and** the digest
  of the `spec.md` it was written against. A spec edit after either approval
  closes that gate.
- The session, its recorded checks, the snapshots and the backups.
- `FindHostRoot` — the closest directory at or above the working directory that
  holds a `.git` entry.

The contract is craft-workflow's, with the namespace changed. See PLAN.md §7.

## Phase 4 — the review records

Three more files live in the state directory:

| File | Holds |
|---|---|
| `reviews.json` | the review rounds: the lenses that ran, and the findings they produced |
| `findings.json` | the findings, with their status and their ruling |
| `spawns.json` | the agents the plugin let run |

**A review round is evidence only when a reviewer really ran.** The
`agent-gate` hook records the spawn before the agent starts, and the Stop
hook refuses a round that has no spawn behind it. A round the agent wrote by
hand is a round nobody performed.

**A finding is closed by the developer, not by the reviewer.** A finding
carries a status (`open`, `confirmed`, `rejected`) and, once the developer
has ruled on it, an adjudication. A confirmed finding of severity critical
or high blocks the end of the session until the ruling is recorded — the
`protect-approval` hook refuses the agent running the adjudication, the same
way it refuses the agent approving its own spec.
