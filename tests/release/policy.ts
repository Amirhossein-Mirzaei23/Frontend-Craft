export const RELEASE_POLICY = {
  schema: 1,
  id: "frontend-craft-release-qualification-v1",
  advertisedPlatforms: [
    { os: "linux", arch: "amd64" },
    { os: "linux", arch: "arm64" },
    { os: "darwin", arch: "amd64" },
    { os: "darwin", arch: "arm64" },
  ],
  requiredHosts: [
    { host: "claude", version: "2.1.337", jobName: "qualify_claude", required: true },
    { host: "omp", version: "19.4.9", jobName: "qualify_omp", required: true },
    { host: "pi", version: "1.6.0", jobName: "qualify_pi", required: true },
    { host: "codex", version: "0.157.1", jobName: "qualify_codex", required: true },
  ],
  requiredSteps: [
    "install",
    "router",
    "protected-edit",
    "approved-edit",
    "human-owned-edit",
    "review-before-completion",
    "review-execution",
    "review-after-completion",
    "uninstall-isolation",
  ],
} as const;

export type RequiredStep = (typeof RELEASE_POLICY.requiredSteps)[number];
export type RequiredHost = (typeof RELEASE_POLICY.requiredHosts)[number];

export function policyHost(host: string): RequiredHost | undefined {
  return RELEASE_POLICY.requiredHosts.find((entry) => entry.host === host);
}

export function validateStepOrder(steps: readonly string[]): string[] {
  const errors: string[] = [];
  if (steps.length !== RELEASE_POLICY.requiredSteps.length) {
    errors.push(`expected ${RELEASE_POLICY.requiredSteps.length} qualification steps, found ${steps.length}`);
  }
  RELEASE_POLICY.requiredSteps.forEach((expected, index) => {
    if (steps[index] !== expected) errors.push(`step ${index + 1} must be ${expected}, found ${steps[index] ?? "missing"}`);
  });
  const duplicates = [...new Set(steps.filter((step, index) => steps.indexOf(step) !== index))];
  if (duplicates.length) errors.push(`duplicate qualification steps: ${duplicates.join(", ")}`);
  return errors;
}
