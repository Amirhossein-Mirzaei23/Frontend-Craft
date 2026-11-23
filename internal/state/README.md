# state

Atomic JSON state under `.claude/fe/state/`: session, approvals, reviews, findings, trace. Writes are atomic (temp -> fsync -> rename). Holds the SHA-256 digests that bind an approval to a spec.

Phase 1

See PLAN.md for the design.
