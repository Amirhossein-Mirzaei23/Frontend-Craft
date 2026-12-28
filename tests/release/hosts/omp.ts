import type { HostDriver } from "./types.ts";

export const qualify: HostDriver = async (context) => [{
  status: "unavailable",
  step: "install",
  expected: `omp ${context.hostVersion} installs the candidate with project scope and exposes native tool events`,
  observed: "omp project installation and native lifecycle evidence are not available on this runner",
  reason: "No pinned omp executable with a supported project-profile driver was supplied; the required lane remains failing",
}];
