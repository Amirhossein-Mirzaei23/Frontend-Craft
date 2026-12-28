import { mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { RELEASE_POLICY, policyHost, validateStepOrder } from "./policy.ts";
import { extractCandidateArchive, installedFileDigests, type ExtractedCandidate } from "./host-support.ts";
import { verifyManifest, type Manifest } from "./artifact.ts";
import type { HostName, QualificationContext, QualificationReport, QualificationResult } from "./hosts/types.ts";
import { qualify as qualifyClaude } from "./hosts/claude.ts";
import { qualify as qualifyOmp } from "./hosts/omp.ts";
import { qualify as qualifyPi } from "./hosts/pi.ts";
import { qualify as qualifyCodex } from "./hosts/codex.ts";

export type ReleaseArchitecture = "amd64" | "arm64";

export function normalizeArchitecture(architecture: string): ReleaseArchitecture {
  if (architecture === "x64") return "amd64";
  if (architecture === "arm64") return "arm64";
  throw new Error(`unsupported Node architecture: ${architecture}`);
}

function validEvidenceId(value: unknown): value is string {
  return typeof value === "string" && value.trim().length > 0 && !/[\r\n]/.test(value);
}

function validDigest(value: unknown): value is string {
  return typeof value === "string" && /^[0-9a-f]{64}$/.test(value);
}

export function reviewerEvidenceFromResults(results: readonly QualificationResult[]): Pick<QualificationReport["evidence"], "reviewerSpawnId" | "reviewerResultId" | "transcriptSha256"> {
  const review = results.find((result) => result.step === "review-execution" && result.status === "pass");
  if (!review || !validEvidenceId(review.reviewerSpawnId) || !validEvidenceId(review.reviewerResultId) || !validDigest(review.transcriptSha256)) return {};
  return {
    reviewerSpawnId: review.reviewerSpawnId,
    reviewerResultId: review.reviewerResultId,
    transcriptSha256: review.transcriptSha256,
  };
}

const drivers = { claude: qualifyClaude, omp: qualifyOmp, pi: qualifyPi, codex: qualifyCodex } as const;

export function validateQualificationReport(report: Partial<QualificationReport>, manifest: Manifest): string[] {
  const errors: string[] = [];
  if (report.schema !== 1) errors.push(`unsupported report schema: ${report.schema}`);
  if (report.policyId !== RELEASE_POLICY.id) errors.push("report policy does not match the frozen release policy");
  const host = report.host ? policyHost(report.host) : undefined;
  if (!host) errors.push(`unknown qualification host: ${report.host ?? "missing"}`);
  else {
    if (report.hostVersion !== host.version) errors.push(`${host.host}: host version must be ${host.version}`);
    if (report.jobName !== host.jobName) errors.push(`${host.host}: unexpected job name`);
  }
  if (!report.version || report.version !== manifest.version) errors.push("report version does not match the candidate");
  if (!report.platform || !RELEASE_POLICY.advertisedPlatforms.some((platform) => platform.os === report.platform?.os && platform.arch === report.platform?.arch)) errors.push("report platform is not advertised by the frozen policy");
  if (!report.manifest?.artifactIdentity || report.manifest.artifactIdentity !== manifest.artifactIdentity) errors.push("report manifest identity does not match the candidate");
  if (!report.candidateArchive?.sha256) errors.push("candidate archive digest is missing");
  if (!report.installedRoot || report.installedRoot === process.cwd()) errors.push("installed candidate root is missing or is the checkout");
  if (!report.runId || !report.runAttempt) errors.push("workflow run identity is missing");
  if (!report.jobConclusion || !["success", "failure"].includes(report.jobConclusion)) errors.push("trusted job conclusion is missing");
  if (!report.evidence?.sourceFilesOutsideProjects) errors.push("sourceFilesOutsideProjects evidence is missing");
  const results = report.results ?? [];
  errors.push(...validateStepOrder(results.map((result) => result.step)));
  for (const result of results) {
    if (!["pass", "fail", "unavailable"].includes(result.status)) errors.push(`${result.step}: invalid qualification status`);
    if (!result.expected || !result.observed) errors.push(`${result.step}: expected and observed evidence are required`);
    if (result.status === "pass" && result.step === "review-execution" && (!result.reviewerSpawnId || !result.reviewerResultId || !result.transcriptSha256)) {
      errors.push("review-execution: reviewer IDs and transcript hash are required");
    }
  }
  if (report.status === "pass" && results.some((result) => result.status !== "pass")) errors.push("pass report contains a non-pass qualification step");
  if (report.status === "unavailable") errors.push("unavailable is not a passing release qualification status");
  if (!["pass", "fail", "unavailable"].includes(report.status ?? "")) errors.push("report status is missing or invalid");
  return [...new Set(errors)];
}

function flag(args: string[], name: string): string | undefined {
  const index = args.indexOf(name);
  return index >= 0 ? args[index + 1] : undefined;
}

async function main() {
  const args = Bun.argv.slice(2);
  const host = flag(args, "--host") as HostName | undefined;
  const manifestPathArg = flag(args, "--manifest");
  const archivePathArg = flag(args, "--archive");
  if (!host || !policyHost(host) || !manifestPathArg || !archivePathArg) {
    console.error("usage: bun tests/release/qualify.ts --host <claude|omp|pi|codex> --manifest <path> --archive <path> [--report <path>]");
    process.exitCode = 2;
    return;
  }
  const expectedManifest = JSON.parse(readFileSync(resolve(manifestPathArg), "utf8")) as Manifest;
  let extracted: ExtractedCandidate;
  try { extracted = extractCandidateArchive(resolve(archivePathArg)); }
  catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    console.error(message);
    process.exitCode = 1;
    return;
  }
  const manifest = JSON.parse(readFileSync(extracted.manifestPath, "utf8")) as Manifest;
  const manifestErrors = [...verifyManifest(extracted.root, manifest)];
  if (manifest.artifactIdentity !== expectedManifest.artifactIdentity || manifest.version !== expectedManifest.version) {
    manifestErrors.push("archive manifest does not match the expected candidate manifest");
  }
  const hostPolicy = policyHost(host)!;
  const profileRoot = mkdtempSync(join(tmpdir(), `frontend-craft-${host}-profile-`));
  const projectRoot = mkdtempSync(join(tmpdir(), `frontend-craft-${host}-projects-`));
  const projectA = join(projectRoot, "A");
  const projectB = join(projectRoot, "B");
  const git = (cwd: string, ...command: string[]) => Bun.spawnSync(["git", ...command], { cwd, stdout: "ignore", stderr: "pipe" });
  for (const project of [projectA, projectB]) {
    Bun.spawnSync(["mkdir", "-p", join(project, "src")]);
    git(project, "init", "-q");
    writeFileSync(join(project, "src.ts"), "export const value = 1;\n");
    writeFileSync(join(project, "rules.human.md"), "developer-owned sentinel\n");
    git(project, "add", ".");
    git(project, "-c", "user.name=release-qualifier", "-c", "user.email=release@example.invalid", "commit", "-qm", "fixture");
  }

  const results: QualificationResult[] = manifestErrors.length > 0 ? [{
    status: "fail", step: "install", expected: "candidate archive matches its complete manifest identity", observed: manifestErrors.join("; "),
  }] : [];
  if (results.length === 0) {
    const context: QualificationContext = {
      host, hostVersion: hostPolicy.version, manifestPath: extracted.manifestPath, candidateArchive: resolve(archivePathArg),
      candidateArchiveSha256: extracted.archiveSha256, candidateRoot: extracted.root, manifestIdentity: manifest.artifactIdentity!, version: manifest.version!,
      installedFileDigests: installedFileDigests(extracted.root, manifest.files ?? []), projectA, projectB, profileRoot,
      runId: process.env.GITHUB_RUN_ID ?? "local", runAttempt: process.env.GITHUB_RUN_ATTEMPT ?? "local", jobName: process.env.GITHUB_JOB ?? hostPolicy.jobName,
    };
    results.push(...await drivers[host](context));
  }
  const byStep = new Map(results.map((result) => [result.step, result]));
  const fallbackStatus = results.some((result) => result.status === "fail") ? "fail" : results.some((result) => result.status === "unavailable") ? "unavailable" : "fail";
  for (const step of RELEASE_POLICY.requiredSteps) {
    if (!byStep.has(step)) results.push({ status: fallbackStatus, step, expected: `driver reports ${step}`, observed: `missing ${step} evidence`, reason: "driver did not produce the required scenario record" });
  }
  results.sort((a, b) => RELEASE_POLICY.requiredSteps.indexOf(a.step) - RELEASE_POLICY.requiredSteps.indexOf(b.step));
  const orderingErrors = validateStepOrder(results.map((result) => result.step));
  const status = results.some((result) => result.status === "fail") || orderingErrors.length > 0 ? "fail" : results.some((result) => result.status === "unavailable") ? "unavailable" : results.length === RELEASE_POLICY.requiredSteps.length ? "pass" : "fail";
  const reviewerEvidence = reviewerEvidenceFromResults(results);
  const report: QualificationReport = {
    schema: 1, policyId: RELEASE_POLICY.id, host, hostVersion: hostPolicy.version, version: manifest.version!,
    platform: { os: process.platform, arch: normalizeArchitecture(process.arch) }, installScope: "project", status,
    runId: process.env.GITHUB_RUN_ID ?? "local", runAttempt: process.env.GITHUB_RUN_ATTEMPT ?? "local",
    jobName: process.env.GITHUB_JOB ?? hostPolicy.jobName, jobConclusion: process.env.GITHUB_JOB_CONCLUSION ?? (status === "pass" ? "success" : "failure"),
    candidateArchive: { path: resolve(archivePathArg), sha256: extracted.archiveSha256 },
    manifest: { path: extracted.manifestPath, artifactIdentity: manifest.artifactIdentity! }, installedRoot: extracted.root,
    installedFileDigests: installedFileDigests(extracted.root, manifest.files ?? []), projects: { A: projectA, B: projectB }, profileRoot,
    results, evidence: { sourceFilesOutsideProjects: true, ...reviewerEvidence },
  };
  const reportPath = flag(args, "--report") ?? join(profileRoot, `${host}.json`);
  writeFileSync(reportPath, `${JSON.stringify(report, null, 2)}\n`);
  console.log(JSON.stringify(report, null, 2));
  process.exitCode = status === "pass" ? 0 : 1;
}

if (import.meta.main) await main();
