import type { HostDriver } from "./types.ts";

export const qualify: HostDriver = async (context) => [{
  status: "unavailable",
  step: "install",
  expected: `Codex CLI ${context.hostVersion} provides project activation, native veto, and correlated reviewer evidence`,
  observed: "Codex does not expose the required project-scoped native veto and reviewer result channel",
  reason: "The pinned Codex lane is blocked by an unavailable host capability; no synthetic pass is permitted",
}];
