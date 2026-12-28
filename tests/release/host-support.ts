import { createHash } from "node:crypto";
import { mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { basename, join } from "node:path";
import { canonicalPath, sha256, sha256File, type Manifest, type ManifestEntry, verifyManifest } from "./artifact.ts";
import type { InstalledFileDigest } from "./hosts/types.ts";

export type CommandResult = { command: string[]; status: number; stdout: string; stderr: string; durationMs: number };
export type ExtractedCandidate = { root: string; archiveSha256: string; manifestPath: string };

function cleanOutput(value: Uint8Array | string, truncate = true): string {
  const output = String(value).replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f]/g, "?");
  return truncate ? output.slice(0, 64 * 1024) : output;
}

export function runCommand(command: string[], options: { cwd?: string; env?: Record<string, string>; timeoutMs?: number; completeOutput?: boolean } = {}): CommandResult {
  const started = Date.now();
  const result = Bun.spawnSync(command, {
    cwd: options.cwd,
    env: options.env ? { PATH: process.env.PATH ?? "/usr/bin:/bin", ...options.env } : undefined,
    stdout: "pipe",
    stderr: "pipe",
    timeout: options.timeoutMs ?? 30_000,
  });
  return {
    command,
    status: result.exitCode ?? 124,
    stdout: cleanOutput(result.stdout, !options.completeOutput),
    stderr: cleanOutput(result.stderr, !options.completeOutput),
    durationMs: Date.now() - started,
  };
}

function archiveName(name: string): string | undefined {
  const stripped = name.replace(/^\.\//, "").replace(/\/$/, "");
  if (!stripped || stripped === ".") return undefined;
  return canonicalPath(stripped);
}

export function listSafeArchiveEntries(archive: string): string[] {
  // Safety decisions must inspect the complete tar output, not a diagnostic prefix.
  const listed = runCommand(["tar", "-tzf", archive], { completeOutput: true });
  if (listed.status !== 0) throw new Error(`cannot list candidate archive: ${listed.stderr}`);
  const entries = new Set<string>();
  for (const raw of listed.stdout.split(/\r?\n/).filter(Boolean)) {
    const path = archiveName(raw);
    if (!path) continue;
    if (entries.has(path)) throw new Error(`candidate archive contains a duplicate entry: ${path}`);
    entries.add(path);
  }
  const verbose = runCommand(["tar", "-tvzf", archive], { completeOutput: true });
  if (verbose.status !== 0) throw new Error(`cannot inspect candidate archive: ${verbose.stderr}`);
  for (const line of verbose.stdout.split(/\r?\n/).filter(Boolean)) {
    const type = line[0];
    if (type === "l" || type === "h") throw new Error("candidate archive contains a link entry");
    if (!["-", "d"].includes(type)) throw new Error(`candidate archive contains unsupported entry type: ${type}`);
  }
  return [...entries].sort();
}

export function extractCandidateArchive(archive: string, expectedSha256?: string): ExtractedCandidate {
  const archiveSha256 = sha256File(archive);
  if (expectedSha256 && archiveSha256 !== expectedSha256) throw new Error(`candidate archive digest mismatch: expected ${expectedSha256}, got ${archiveSha256}`);
  const entries = listSafeArchiveEntries(archive);
  if (!entries.includes("manifest.json")) throw new Error("candidate archive does not contain manifest.json");
  const root = mkdtempSync(join(tmpdir(), "frontend-craft-candidate-"));
  const extracted = runCommand(["tar", "-xzf", archive, "--no-same-owner", "-C", root]);
  if (extracted.status !== 0) throw new Error(`cannot extract candidate archive: ${extracted.stderr}`);
  // Re-listing the extracted payload rejects tar implementations that materialize an unexpected link.
  const manifestPath = join(root, "manifest.json");
  const manifest = JSON.parse(readFileSync(manifestPath, "utf8")) as Manifest;
  const errors = verifyManifest(root, manifest);
  if (errors.length) throw new Error(`candidate archive manifest is invalid: ${errors.join("; ")}`);
  return { root, archiveSha256, manifestPath };
}

export function installedFileDigests(root: string, entries: ManifestEntry[]): InstalledFileDigest[] {
  return entries.map((entry) => {
    const path = join(root, entry.path);
    const data = readFileSync(path);
    return { path: entry.path, sha256: sha256(data), size: data.byteLength };
  }).sort((a, b) => a.path.localeCompare(b.path));
}

export function evidenceDigest(value: unknown): string {
  return sha256(Buffer.from(JSON.stringify(value)));
}

export function writeTranscript(path: string, value: unknown): string {
  const data = `${JSON.stringify(value, null, 2)}\n`;
  writeFileSync(path, data, { mode: 0o600 });
  return sha256(Buffer.from(data));
}

export function hostExecutable(host: string): string | undefined {
  const result = runCommand(["sh", "-c", `command -v -- "$1"`, "host", host], { timeoutMs: 2_000 });
  return result.status === 0 ? result.stdout.trim() : undefined;
}

export function describeUnavailable(host: string, expected: string, reason: string) {
  return {
    host,
    expected,
    observed: `${host} native capability is unavailable`,
    reason,
  };
}
