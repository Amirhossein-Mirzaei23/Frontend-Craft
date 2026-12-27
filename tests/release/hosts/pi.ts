import type { HostDriver } from "./types.ts";

export const qualify: HostDriver = async () => [{
  status: "unavailable",
  step: "native-host",
  expected: "Pi discovers the candidate package after restart and vetoes protected native edits",
  observed: "No deterministic Pi project-profile driver is configured",
  reason: "run this lane on the trusted release runner with the pinned Pi version",
}];
