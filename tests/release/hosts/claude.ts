import type { HostDriver } from "./types.ts";

// Claude's marketplace install is intentionally not replaced with a local link:
// qualification must exercise the immutable candidate revision.
export const qualify: HostDriver = async () => [{
  status: "unavailable",
  step: "native-host",
  expected: "Claude Code loads the candidate marketplace revision and exposes hooks",
  observed: "No deterministic Claude Code marketplace driver is configured",
  reason: "run this lane on the trusted release runner with the pinned Claude Code version",
}];
