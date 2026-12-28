import type { RequiredStep } from "../policy.ts";

export type HostName = "claude" | "omp" | "pi" | "codex";
export type QualificationStatus = "pass" | "fail" | "unavailable";
export type Platform = { os: string; arch: string };
export type InstalledFileDigest = { path: string; sha256: string; size: number };
export type QualificationEvidence = {
  nativeEventId?: string;
  sessionId?: string;
  reviewerSpawnId?: string;
  reviewerResultId?: string;
  transcriptSha256?: string;
  beforeSha256?: string;
  afterSha256?: string;
  observedAt?: string;
};
export type QualificationResult = QualificationEvidence & {
  status: QualificationStatus;
  step: RequiredStep;
  expected: string;
  observed: string;
  reason?: string;
};
export type QualificationContext = {
  host: HostName;
  hostVersion: string;
  manifestPath: string;
  candidateArchive: string;
  candidateArchiveSha256: string;
  candidateRoot: string;
  manifestIdentity: string;
  version: string;
  installedFileDigests: InstalledFileDigest[];
  projectA: string;
  projectB: string;
  profileRoot: string;
  runId: string;
  runAttempt: string;
  jobName: string;
};
export type QualificationReport = {
  schema: 1;
  policyId: string;
  host: HostName;
  hostVersion: string;
  version: string;
  platform: Platform;
  installScope: "project";
  status: QualificationStatus;
  runId: string;
  runAttempt: string;
  jobName: string;
  jobConclusion: string;
  candidateArchive: { path: string; sha256: string };
  manifest: { path: string; artifactIdentity: string };
  installedRoot: string;
  installedFileDigests: InstalledFileDigest[];
  projects: { A: string; B: string };
  profileRoot: string;
  results: QualificationResult[];
  evidence: {
    sourceFilesOutsideProjects: boolean;
    transcriptSha256?: string;
    reviewerSpawnId?: string;
    reviewerResultId?: string;
  };
};
export type HostDriver = (context: QualificationContext) => Promise<QualificationResult[]>;
