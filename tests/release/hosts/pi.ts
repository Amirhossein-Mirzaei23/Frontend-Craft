import type { HostDriver } from "./types.ts";

export const qualify: HostDriver = async (context) => [{
  status: "unavailable",
  step: "install",
  expected: `Pi ${context.hostVersion} discovers the project candidate after restart and emits native edit events`,
  observed: "Pi project installation and native lifecycle evidence are not available on this runner",
  reason: "No pinned Pi executable with a supported project-profile driver was supplied; the required lane remains failing",
}];
