import type { HostDriver } from "./types.ts";

export const qualify: HostDriver = async () => [{
  status: "unavailable",
  step: "native-host",
  expected: "Codex supplies a pre-execution veto and trustworthy reviewer spawn evidence",
  observed: "Codex does not currently expose both required capabilities through a supported project install",
  reason: "Codex remains blocked until its pinned host can provide native tool veto and reviewer evidence",
}];
