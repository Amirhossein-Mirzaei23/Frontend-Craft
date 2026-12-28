import type { HostDriver } from "./types.ts";

export const qualify: HostDriver = async (context) => [{
  status: "unavailable",
  step: "install",
  expected: `Claude Code ${context.hostVersion} loads the immutable project candidate and exposes native hook events`,
  observed: "Claude Code native marketplace/project installation is not available on this runner",
  reason: "No trusted Claude Code executable and credentials were supplied; the required lane remains failing",
}];
