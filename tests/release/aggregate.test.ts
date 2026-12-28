import { describe, expect, test } from "bun:test";
import { aggregateReports } from "./aggregate.ts";
import { artifactIdentity, type Manifest, type ManifestEntry } from "./artifact.ts";
import { RELEASE_POLICY } from "./policy.ts";
import type { QualificationReport } from "./hosts/types.ts";

const archiveSha256 = "a".repeat(64);
const installedEntry: ManifestEntry = { path: "agents/reviewer.md", sha256: "b".repeat(64), size: 1 };
const candidateManifest: Manifest = {
  schema: 1,
  product: "frontend-craft",
  version: "0.1.0",
  artifactIdentity: artifactIdentity([installedEntry]),
  files: [installedEntry],
};

function report(host: "claude" | "omp" | "pi" | "codex"): QualificationReport {
  const policy = RELEASE_POLICY.requiredHosts.find((entry) => entry.host === host)!;
  return {
    schema: 1, policyId: RELEASE_POLICY.id, host, hostVersion: policy.version, version: "0.1.0",
    platform: { os: "linux", arch: "amd64" }, installScope: "project", status: "pass", runId: "42", runAttempt: "1",
    jobName: policy.jobName, jobConclusion: "success", candidateArchive: { path: "/tmp/frontend-craft-candidate-0.1.0.tar.gz", sha256: archiveSha256 },
    manifest: { path: "/tmp/installed-candidate/manifest.json", artifactIdentity: candidateManifest.artifactIdentity! }, installedRoot: "/tmp/installed-candidate",
    installedFileDigests: [installedEntry], projects: { A: "/tmp/project-A", B: "/tmp/project-B" }, profileRoot: "/tmp/profile",
    results: RELEASE_POLICY.requiredSteps.map((step) => ({ status: "pass", step, expected: step, observed: `${step} passed`, ...(step === "review-execution" ? { reviewerSpawnId: "spawn-1", reviewerResultId: "result-1", transcriptSha256: "c".repeat(64) } : {}) })),
    evidence: { sourceFilesOutsideProjects: true, reviewerSpawnId: "spawn-1", reviewerResultId: "result-1", transcriptSha256: "c".repeat(64) },
  };
}

function reports(): Array<{ path: string; report: QualificationReport }> {
  return RELEASE_POLICY.requiredHosts.map((entry) => ({ path: `${entry.host}.json`, report: report(entry.host) }));
}

function jobs() {
  return RELEASE_POLICY.requiredHosts.map((entry) => ({ host: entry.host, jobName: entry.jobName, conclusion: "success", runId: "42", runAttempt: "1" }));
}

describe("release aggregation", () => {
  test("accepts one complete same-run evidence set", () => {
    const result = aggregateReports(candidateManifest, reports(), jobs(), archiveSha256);
    expect(result.status).toBe("pass");
    expect(result.archiveSha256).toBe(archiveSha256);
  });

  test("requires the candidate archive digest", () => {
    const result = aggregateReports(candidateManifest, reports(), jobs());
    expect(result.status).toBe("fail");
    expect(result.errors.some((error) => error.includes("--archive"))).toBe(true);
  });

  test("rejects installed evidence that is not exactly the manifest set", () => {
    const altered = reports();
    altered[0].report.installedFileDigests = [{ ...installedEntry, path: "agents/coder.md" }];
    const result = aggregateReports(candidateManifest, altered, jobs(), archiveSha256);
    expect(result.status).toBe("fail");
    expect(result.errors.some((error) => error.includes("installed file digest set"))).toBe(true);
  });

  test("rejects an archive digest that differs from every report", () => {
    const result = aggregateReports(candidateManifest, reports(), jobs(), "d".repeat(64));
    expect(result.status).toBe("fail");
    expect(result.errors.some((error) => error.includes("archive digest does not match"))).toBe(true);
  });

  test("rejects malformed reviewer evidence even when status says pass", () => {
    const altered = reports();
    altered[0].report.evidence = { sourceFilesOutsideProjects: true, reviewerSpawnId: "", reviewerResultId: "result-1", transcriptSha256: "not-a-digest" };
    const result = aggregateReports(candidateManifest, altered, jobs(), archiveSha256);
    expect(result.status).toBe("fail");
    expect(result.errors.some((error) => error.includes("reviewer execution evidence"))).toBe(true);
  });

  test("requires reviewer evidence to match every passing review field", () => {
    const altered = reports();
    altered[0].report.evidence = {
      sourceFilesOutsideProjects: true,
      reviewerSpawnId: "spawn-1",
      reviewerResultId: "result-2",
      transcriptSha256: "c".repeat(64),
    };
    const result = aggregateReports(candidateManifest, altered, jobs(), archiveSha256);
    expect(result.status).toBe("fail");
    expect(result.errors.some((error) => error.includes("not bound to the passing review step"))).toBe(true);
  });

  test("rejects reports without trusted job metadata", () => {
    const result = aggregateReports(candidateManifest, reports(), [], archiveSha256);
    expect(result.status).toBe("fail");
    expect(result.errors.some((error) => error.includes("trusted workflow job metadata"))).toBe(true);
  });
});
