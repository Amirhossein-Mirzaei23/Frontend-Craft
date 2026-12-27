export type HostName = "claude" | "omp" | "pi" | "codex";
export type QualificationStatus = "pass" | "fail" | "unavailable";
export type QualificationContext = {
  host: HostName;
  manifestPath: string;
  candidateRoot: string;
  projectA: string;
  projectB: string;
  profileRoot: string;
};
export type QualificationResult = {
  status: QualificationStatus;
  step: string;
  expected: string;
  observed: string;
  reason?: string;
};
export type HostDriver = (context: QualificationContext) => Promise<QualificationResult[]>;
