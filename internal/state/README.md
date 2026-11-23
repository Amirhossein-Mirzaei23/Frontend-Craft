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
