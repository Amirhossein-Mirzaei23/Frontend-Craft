import { createHash } from "node:crypto";
import { existsSync, mkdtempSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import type { HostName, QualificationContext, QualificationResult } from "./hosts/types.ts";
import { qualify as qualifyClaude } from "./hosts/claude.ts";
import { qualify as qualifyOmp } from "./hosts/omp.ts";
import { qualify as qualifyPi } from "./hosts/pi.ts";
import { qualify as qualifyCodex } from "./hosts/codex.ts";

type ManifestEntry = { path: string; sha256: string; size: number };
type Manifest = { schema: number; product: string; version: string; artifactIdentity: string; files: ManifestEntry[]; platformArtifacts: { path: string; sha256: string | null }[] };
const args = Bun.argv.slice(2);
function flag(name: string) { const i = args.indexOf(name); return i >= 0 ? args[i + 1] : undefined; }
const host = flag("--host") as HostName | undefined;
const manifestPath = flag("--manifest");
if (!host || !manifestPath || !["claude", "omp", "pi", "codex"].includes(host)) {
  console.error("usage: bun tests/release/qualify.ts --host <claude|omp|pi|codex> --manifest <path> [--report <path>]");
  process.exit(2);
}
const manifest = JSON.parse(readFileSync(resolve(manifestPath), "utf8")) as Manifest;
const candidateRoot = resolve(manifestPath, "..");
const profileRoot = mkdtempSync(join(tmpdir(), `frontend-craft-${host}-profile-`));
const projectRoot = mkdtempSync(join(tmpdir(), `frontend-craft-${host}-projects-`));
const projectA = join(projectRoot, "A");
const projectB = join(projectRoot, "B");
const git = (cwd: string, ...command: string[]) => Bun.spawnSync(["git", ...command], { cwd, stdout: "ignore", stderr: "pipe" });
for (const project of [projectA, projectB]) {
  Bun.spawnSync(["mkdir", "-p", project]);
  git(project, "init", "-q");
  writeFileSync(join(project, "src.ts"), "export const value = 1;\n");
  writeFileSync(join(project, "rules.human.md"), "developer-owned sentinel\n");
  git(project, "add", ".");
  git(project, "-c", "user.name=release-qualifier", "-c", "user.email=release@example.invalid", "commit", "-qm", "fixture");
}

const results: QualificationResult[] = [];
for (const entry of manifest.files ?? []) {
  const path = join(candidateRoot, entry.path);
  if (!existsSync(path) || !statSync(path).isFile()) {
    results.push({ status: "fail", step: "manifest", expected: `candidate contains ${entry.path}`, observed: "file is absent" });
    continue;
  }
  const data = readFileSync(path);
  const digest = createHash("sha256").update(data).digest("hex");
  if (digest !== entry.sha256 || data.byteLength !== entry.size) {
    results.push({ status: "fail", step: "manifest", expected: `${entry.path} matches ${entry.sha256}`, observed: `${digest} (${data.byteLength} bytes)` });
  }
}
if (results.length === 0) {
  const context: QualificationContext = { host, manifestPath: resolve(manifestPath), candidateRoot, projectA, projectB, profileRoot };
  const driver = { claude: qualifyClaude, omp: qualifyOmp, pi: qualifyPi, codex: qualifyCodex }[host];
  results.push(...await driver(context));
}
const status = results.some((result) => result.status === "fail") ? "fail" : results.some((result) => result.status === "unavailable") ? "unavailable" : "pass";
const report = {
  schema: 1, host, version: manifest.version, artifactIdentity: manifest.artifactIdentity,
  platform: `${process.platform}/${process.arch}`, installScope: "project", status,
  projects: { A: projectA, B: projectB }, profileRoot,
  results, evidence: { manifest: resolve(manifestPath), sourceFilesOutsideProjects: true },
};
const reportPath = flag("--report") ?? join(profileRoot, `${host}.json`);
writeFileSync(reportPath, `${JSON.stringify(report, null, 2)}\n`);
console.log(JSON.stringify(report, null, 2));
process.exit(status === "pass" ? 0 : 1);
