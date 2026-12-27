import type { HostDriver } from "./types.ts";

export const qualify: HostDriver = async () => [{
  status: "unavailable",
  step: "native-host",
  expected: "omp loads a project-owned candidate and vetoes protected native edits",
  observed: "No deterministic omp project-profile driver is configured",
  reason: "run this lane on the trusted release runner with the pinned omp version",
}];
