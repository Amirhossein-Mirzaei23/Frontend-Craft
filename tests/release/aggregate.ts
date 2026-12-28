import { lstatSync, readdirSync, readFileSync } from "node:fs";
import { basename, isAbsolute, join, resolve } from "node:path";
import { artifactIdentity, canonicalPath, manifestEntriesEqual, sha256File, type Manifest } from "./artifact.ts";
import { extractCandidateArchive } from "./host-support.ts";
import { RELEASE_POLICY, policyHost } from "./policy.ts";
import { validateQualificationReport } from "./qualify.ts";
import type { QualificationReport } from "./hosts/types.ts";

export type TrustedJob = { host: string; jobName: string; conclusion: string; runId: string; runAttempt: string };
export type AggregateResult = {
  status: "pass" | "fail";
  policyId: string;
  requiredHosts: readonly string[];
  reports: string[];
  archiveSha256: string;
  errors: string[];
};

type DigestEntry = { path: string; sha256: string; size: number };

function flag(args: string[], name: string): string | undefined {
  const index = args.indexOf(name);
  return index >= 0 ? args[index + 1] : undefined;
}

function collectReports(directory: string, output: string[] = []): string[] {
  for (const name of readdirSync(directory).sort()) {
    const path = join(directory, name);
    if (lstatSync(path).isDirectory()) collectReports(path, output);
    else if (name.endsWith(".json") && !name.endsWith("aggregate.json")) output.push(path);
  }
  return output;
}

export function readTrustedJobs(path: string | undefined): TrustedJob[] {
  if (!path) return [];
  const value = JSON.parse(readFileSync(resolve(path), "utf8")) as { jobs?: Array<Record<string, unknown>> } | Array<Record<string, unknown>>;
  const jobs = Array.isArray(value) ? value : value.jobs ?? [];
  return jobs.map((job) => ({
    host: String(job.host ?? String(job.name ?? "").replace(/^qualify_/, "")),
    jobName: String(job.jobName ?? job.name ?? ""),
    conclusion: String(job.conclusion ?? ""),
    runId: String(job.runId ?? job.run_id ?? ""),
    runAttempt: String(job.runAttempt ?? job.run_attempt ?? ""),
  }));
}

function validDigest(value: unknown): value is string {
  return typeof value === "string" && /^[0-9a-f]{64}$/.test(value);
}

function validEvidenceId(value: unknown): value is string {
  return typeof value === "string" && value.trim().length > 0 && !/[\r\n]/.test(value);
}

function validDigestEntries(value: unknown): value is DigestEntry[] {
  return Array.isArray(value) && value.every((entry) => entry && typeof entry.path === "string" && validDigest(entry.sha256) && Number.isInteger(entry.size) && entry.size >= 0);
}

function validateManifestShape(manifest: Manifest): string[] {
  const errors: string[] = [];
  const files = manifest.files;
  if (!Array.isArray(files) || files.length === 0) {
    errors.push("candidate manifest file entries are missing");
    return errors;
  }
  const seen = new Set<string>();
  let validEntries = true;
  for (const entry of files) {
    if (!entry || typeof entry.path !== "string" || !validDigest(entry.sha256) || !Number.isInteger(entry.size) || entry.size < 0) {
      errors.push("candidate manifest contains an invalid file entry");
      validEntries = false;
      continue;
    }
    try {
      const path = canonicalPath(entry.path);
      if (path !== entry.path) errors.push(`candidate manifest path is not canonical: ${entry.path}`);
      if (seen.has(path)) errors.push(`candidate manifest contains a duplicate path: ${path}`);
      seen.add(path);
    } catch (error) {
      errors.push(error instanceof Error ? error.message : String(error));
      validEntries = false;
    }
  }
  if (validEntries && artifactIdentity(files) !== manifest.artifactIdentity) errors.push("candidate manifest artifactIdentity is inconsistent with its file entries");
  return errors;
}

function absolutePathError(label: string, value: unknown, rejectCheckout = false): string | undefined {
  if (typeof value !== "string" || !isAbsolute(value) || value.includes("\0")) return `${label} must be an absolute path`;
  if (resolve(value) !== value) return `${label} must be normalized`;
  if (rejectCheckout && resolve(value) === process.cwd()) return `${label} must not be the checkout root`;
  return undefined;
}

function validateReportShape(report: Partial<QualificationReport>, expectedFiles: readonly DigestEntry[], expectedArchiveSha256: string, host: string): string[] {
  const errors: string[] = [];
  const archive = report.candidateArchive;
  if (!archive || typeof archive !== "object") errors.push(`${host}: candidate archive evidence is missing`);
  else {
    const archivePathError = absolutePathError(`${host}: candidate archive path`, archive.path);
    if (archivePathError) errors.push(archivePathError);
    else if (!basename(archive.path).endsWith(".tar.gz")) errors.push(`${host}: candidate archive path is not a tarball`);
    if (!validDigest(archive.sha256) || archive.sha256 !== expectedArchiveSha256) errors.push(`${host}: archive digest does not match candidate`);
  }
  const manifestPathError = absolutePathError(`${host}: manifest path`, report.manifest?.path);
  if (manifestPathError) errors.push(manifestPathError);
  const installedRootError = absolutePathError(`${host}: installed candidate root`, report.installedRoot, true);
  if (installedRootError) errors.push(installedRootError);
  if (!report.projects || typeof report.projects !== "object") errors.push(`${host}: project roots are missing`);
  else {
    const projectAError = absolutePathError(`${host}: project A root`, report.projects.A);
    const projectBError = absolutePathError(`${host}: project B root`, report.projects.B);
    if (projectAError) errors.push(projectAError);
    if (projectBError) errors.push(projectBError);
    if (report.projects.A === report.projects.B) errors.push(`${host}: project roots must be distinct`);
  }
  const profileRootError = absolutePathError(`${host}: profile root`, report.profileRoot);
  if (profileRootError) errors.push(profileRootError);
  const roots = [report.installedRoot, report.projects?.A, report.projects?.B, report.profileRoot].filter((root): root is string => typeof root === "string");
  if (new Set(roots).size !== roots.length) errors.push(`${host}: installed, project, and profile roots must be distinct`);

  const installed = report.installedFileDigests;
  if (!validDigestEntries(installed) || !manifestEntriesEqual(installed, expectedFiles)) {
    errors.push(`${host}: installed file digest set does not exactly match the candidate manifest`);
  }
  const review = Array.isArray(report.results) ? report.results.find((result) => result && result.step === "review-execution") : undefined;
  const evidence = report.evidence;
  if (!evidence || !validEvidenceId(evidence.reviewerSpawnId) || !validEvidenceId(evidence.reviewerResultId) || !validDigest(evidence.transcriptSha256)) {
    errors.push(`${host}: reviewer execution evidence has an invalid shape`);
  } else if (!review || review.status !== "pass" || review.reviewerSpawnId !== evidence.reviewerSpawnId || review.reviewerResultId !== evidence.reviewerResultId || review.transcriptSha256 !== evidence.transcriptSha256) {
    errors.push(`${host}: reviewer execution evidence is not bound to the passing review step`);
  }
  return errors;
}

export function aggregateReports(manifest: Manifest, reports: Array<{ path: string; report: Partial<QualificationReport> }>, jobs: TrustedJob[], archiveSha256?: string): AggregateResult {
  const errors: string[] = [];
  const expectedFiles = Array.isArray(manifest.files) && manifest.files.every((entry) => entry && typeof entry.path === "string" && validDigest(entry.sha256) && Number.isInteger(entry.size) && entry.size >= 0)
    ? manifest.files
    : [];
  if (manifest.schema !== 1 || manifest.product !== "frontend-craft" || !manifest.version || !validDigest(manifest.artifactIdentity)) errors.push("candidate manifest is incomplete");
  errors.push(...validateManifestShape(manifest));
  if (!archiveSha256) errors.push("candidate archive digest is required; pass --archive");
  else if (!validDigest(archiveSha256)) errors.push("candidate archive digest is invalid");
  if (manifest.archiveSha256 !== undefined && manifest.archiveSha256 !== archiveSha256) errors.push("candidate archive digest does not match the manifest");
  const expectedRunId = jobs[0]?.runId;
  const expectedAttempt = jobs[0]?.runAttempt;
  if (!jobs.length || !expectedRunId || !expectedAttempt) errors.push("trusted workflow job metadata is missing");
  if (jobs.some((job) => job.runId !== expectedRunId || job.runAttempt !== expectedAttempt)) errors.push("trusted job metadata spans multiple workflow runs or attempts");
  for (const hostPolicy of RELEASE_POLICY.requiredHosts.filter((entry) => entry.required)) {
    const matching = reports.filter(({ report }) => report.host === hostPolicy.host);
    if (matching.length !== 1) {
      errors.push(`${hostPolicy.host}: expected exactly one report, found ${matching.length}`);
      continue;
    }
    const { report } = matching[0];
    try {
      errors.push(...validateQualificationReport(report, manifest).map((error) => `${hostPolicy.host}: ${error}`));
    } catch {
      errors.push(`${hostPolicy.host}: report shape is invalid`);
    }
    errors.push(...validateReportShape(report, expectedFiles, archiveSha256 ?? "", hostPolicy.host));
    if (report.status !== "pass") errors.push(`${hostPolicy.host}: qualification status is ${report.status ?? "missing"}`);
    const job = jobs.find((entry) => entry.host === hostPolicy.host || entry.jobName === hostPolicy.jobName);
    if (!job) errors.push(`${hostPolicy.host}: trusted job metadata is missing`);
    else {
      if (job.jobName !== hostPolicy.jobName) errors.push(`${hostPolicy.host}: unexpected trusted job name`);
      if (job.conclusion !== "success") errors.push(`${hostPolicy.host}: trusted job conclusion is ${job.conclusion || "missing"}`);
      if (report.runId !== job.runId || report.runAttempt !== job.runAttempt) errors.push(`${hostPolicy.host}: report is from a different workflow run or attempt`);
      if (report.jobConclusion !== job.conclusion) errors.push(`${hostPolicy.host}: report/job conclusion mismatch`);
    }
    if (Array.isArray(report.results) && report.results.some((result) => !result || result.status !== "pass")) errors.push(`${hostPolicy.host}: every required step must pass`);
  }
  for (const { report } of reports) if (!policyHost(report.host ?? "")) errors.push(`unexpected host report: ${report.host ?? "missing"}`);
  return {
    status: errors.length === 0 ? "pass" : "fail",
    policyId: RELEASE_POLICY.id,
    requiredHosts: RELEASE_POLICY.requiredHosts.map((entry) => entry.host),
    reports: reports.map(({ path }) => path),
    archiveSha256: archiveSha256 ?? "",
    errors: [...new Set(errors)],
  };
}

async function main() {
  const args = Bun.argv.slice(2);
  const manifestPath = flag(args, "--manifest");
  const reportsRoot = flag(args, "--reports");
  const archiveArg = flag(args, "--archive");
  if (!manifestPath || !reportsRoot || !archiveArg) {
    console.error("usage: bun tests/release/aggregate.ts --manifest <path> --reports <directory> --jobs <path> --archive <path>");
    process.exitCode = 2;
    return;
  }
  const archivePath = resolve(archiveArg);
  try {
    const info = lstatSync(archivePath);
    if (!info.isFile() || info.isSymbolicLink()) throw new Error("candidate archive must be a real regular file");
  } catch (error) {
    console.error(`candidate archive is not available: ${error instanceof Error ? error.message : String(error)}`);
    process.exitCode = 2;
    return;
  }
  const manifest = JSON.parse(readFileSync(resolve(manifestPath), "utf8")) as Manifest;
  const reportPaths = collectReports(resolve(reportsRoot));
  const reports = reportPaths.map((path) => ({ path, report: JSON.parse(readFileSync(path, "utf8")) as Partial<QualificationReport> }));
  const archiveSha256 = sha256File(archivePath);
  const result = aggregateReports(manifest, reports, readTrustedJobs(flag(args, "--jobs")), archiveSha256);
  try {
    const extracted = extractCandidateArchive(archivePath, archiveSha256);
    const archiveManifest = JSON.parse(readFileSync(extracted.manifestPath, "utf8")) as Manifest;
    if (archiveManifest.version !== manifest.version || archiveManifest.artifactIdentity !== manifest.artifactIdentity || !manifestEntriesEqual(archiveManifest.files ?? [], manifest.files ?? [])) {
      result.status = "fail";
      result.errors.push("candidate archive manifest does not exactly match the supplied manifest");
    }
  } catch (error) {
    result.status = "fail";
    result.errors.push(`candidate archive is invalid: ${error instanceof Error ? error.message : String(error)}`);
  }
  result.errors = [...new Set(result.errors)];
  console.log(JSON.stringify(result, null, 2));
  process.exitCode = result.status === "pass" ? 0 : 1;
}

if (import.meta.main) await main();
