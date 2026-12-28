import { describe, expect, test } from "bun:test";
import { RELEASE_POLICY, validateStepOrder } from "./policy.ts";
import { normalizeArchitecture, reviewerEvidenceFromResults, validateQualificationReport } from "./qualify.ts";
import type { QualificationResult } from "./hosts/types.ts";

describe("release qualification policy", () => {
  test("freezes the four required lanes and ordered scenario", () => {
    expect(RELEASE_POLICY.requiredHosts.map((host) => host.host)).toEqual(["claude", "omp", "pi", "codex"]);
    expect(validateStepOrder([...RELEASE_POLICY.requiredSteps])).toEqual([]);
  });

  test("rejects a minimal fabricated pass report", () => {
    const errors = validateQualificationReport({ status: "pass", schema: 1 }, { schema: 1, product: "frontend-craft", version: "0.1.0", artifactIdentity: "identity" });
    expect(errors.some((error) => error.includes("report policy"))).toBe(true);
    expect(errors.some((error) => error.includes("qualification steps"))).toBe(true);
  });

  test("normalizes Node x64 to the frozen amd64 architecture", () => {
    expect(normalizeArchitecture("x64")).toBe("amd64");
    expect(normalizeArchitecture("arm64")).toBe("arm64");
    expect(() => normalizeArchitecture("ia32")).toThrow("unsupported Node architecture: ia32");
  });

  test("copies reviewer evidence only from a passing review execution", () => {
    const passing: QualificationResult = {
      status: "pass", step: "review-execution", expected: "review", observed: "review passed",
      reviewerSpawnId: "spawn-1", reviewerResultId: "result-1", transcriptSha256: "c".repeat(64),
    };
    expect(reviewerEvidenceFromResults([passing])).toEqual({
      reviewerSpawnId: "spawn-1", reviewerResultId: "result-1", transcriptSha256: "c".repeat(64),
    });
    expect(reviewerEvidenceFromResults([{ ...passing, status: "fail" }])).toEqual({});
  });
});
