import { createHash } from "node:crypto";
import { lstatSync, readdirSync, readFileSync } from "node:fs";
import { join, relative } from "node:path";

export type ManifestEntry = { path: string; sha256: string; size: number };
export const PLATFORM_ARTIFACTS = ["linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64"] as const;
export const REQUIRED_REVIEWER_FILES = ["agents/reviewer.md", "agents/deep-reviewer.md", "agents/coder.md"] as const;

export function sha256(data: Uint8Array | string): string {
  return createHash("sha256").update(data).digest("hex");
}

export function sha256File(path: string): string {
  return sha256(readFileSync(path));
}

export function canonicalPath(path: string): string {
  const normalized = path.replaceAll("\\", "/");
  if (!normalized || normalized.startsWith("/") || /^[A-Za-z]:\//.test(normalized)) {
    throw new Error(`manifest path is not relative: ${path}`);
  }
  const parts = normalized.split("/");
  if (parts.some((part) => !part || part === "." || part === "..")) {
    throw new Error(`manifest path is unsafe: ${path}`);
  }
  return parts.join("/");
}

export function collectFiles(root: string): ManifestEntry[] {
  const entries: ManifestEntry[] = [];
  const walk = (directory: string) => {
    for (const name of readdirSync(directory).sort()) {
      const path = join(directory, name);
      const relativePath = canonicalPath(relative(root, path));
      const info = lstatSync(path);
      if (info.isSymbolicLink()) throw new Error(`candidate contains a symbolic link: ${relativePath}`);
      if (info.isDirectory()) {
        walk(path);
        continue;
      }
      if (!info.isFile()) throw new Error(`candidate contains a non-file entry: ${relativePath}`);
      // manifest.json describes this list and is deliberately outside its identity.
      if (relativePath === "manifest.json") continue;
      const data = readFileSync(path);
      entries.push({ path: relativePath, sha256: sha256(data), size: data.byteLength });
    }
  };
  walk(root);
  return entries.sort((a, b) => a.path.localeCompare(b.path));
}

export function artifactIdentity(entries: ManifestEntry[]): string {
  return sha256(entries.slice().sort((a, b) => a.path.localeCompare(b.path))
    .map((entry) => `${entry.path}\0${entry.sha256}\0${entry.size}\n`).join(""));
}

export function manifestEntriesEqual(left: readonly ManifestEntry[], right: readonly ManifestEntry[]): boolean {
  if (left.length !== right.length) return false;
  const normalize = (entries: readonly ManifestEntry[]) => entries
    .map((entry) => `${entry.path}\0${entry.sha256}\0${entry.size}`)
    .sort()
    .join("\n");
  return normalize(left) === normalize(right);
}

export type Manifest = {
  schema?: number;
  product?: string;
  version?: string;
  sourceRevision?: string;
  artifactIdentity?: string;
  archiveSha256?: string;
  files?: ManifestEntry[];
  platformArtifacts?: { path: string; sha256: string | null }[];
};

export function verifyManifest(root: string, manifest: Manifest): string[] {
  const errors: string[] = [];
  if (manifest.schema !== 1) errors.push(`unsupported manifest schema: ${manifest.schema}`);
  if (manifest.product !== "frontend-craft") errors.push(`unexpected manifest product: ${manifest.product}`);
  const declared = manifest.files ?? [];
  const seen = new Set<string>();
  for (const entry of declared) {
    try {
      const path = canonicalPath(entry.path);
      if (path !== entry.path) errors.push(`manifest path is not canonical: ${entry.path}`);
      if (seen.has(path)) {
        errors.push(`manifest contains a duplicate path: ${path}`);
        continue;
      }
      seen.add(path);
      const actual = readFileSync(join(root, path));
      if (sha256(actual) !== entry.sha256 || actual.byteLength !== entry.size) {
        errors.push(`${path} does not match its manifest digest or size`);
      }
    } catch (error) {
      errors.push(error instanceof Error ? error.message : String(error));
    }
  }

  let actual: ManifestEntry[] = [];
  try { actual = collectFiles(root); }
  catch (error) { errors.push(error instanceof Error ? error.message : String(error)); }
  const actualByPath = new Map(actual.map((entry) => [entry.path, entry]));
  for (const entry of declared) {
    try {
      const path = canonicalPath(entry.path);
      if (!actualByPath.has(path)) errors.push(`manifest declares a missing file: ${path}`);
    } catch { /* already reported above */ }
  }
  for (const entry of actual) if (!seen.has(entry.path)) errors.push(`candidate contains an undeclared file: ${entry.path}`);
  if (actual.length === declared.length && artifactIdentity(actual) !== manifest.artifactIdentity) {
    errors.push("candidate artifactIdentity does not match the manifest");
  }

  const platformArtifacts = manifest.platformArtifacts ?? [];
  const platformPaths = new Set<string>();
  for (const artifact of platformArtifacts) {
    let path: string;
    try { path = canonicalPath(artifact.path); }
    catch (error) { errors.push(error instanceof Error ? error.message : String(error)); continue; }
    if (platformPaths.has(path)) errors.push(`duplicate platform artifact metadata: ${path}`);
    platformPaths.add(path);
    if (!PLATFORM_ARTIFACTS.some((platform) => path === `bin/frontend-craft-${platform}`)) {
      errors.push(`unknown platform artifact metadata: ${path}`);
    }
  }
  for (const platform of PLATFORM_ARTIFACTS) {
    const path = `bin/frontend-craft-${platform}`;
    const artifact = platformArtifacts.find((entry) => entry.path === path);
    const declaredFile = declared.find((entry) => entry.path === path);
    if (!artifact || !artifact.sha256 || !declaredFile || artifact.sha256 !== declaredFile.sha256) {
      errors.push(`platform artifact digest is missing or inconsistent: ${path}`);
    }
    try {
      const info = lstatSync(join(root, path));
      if (!info.isFile() || info.isSymbolicLink()) errors.push(`required platform binary is not a regular file: ${path}`);
    } catch { errors.push(`required platform binary is missing: ${path}`); }
  }
  for (const path of REQUIRED_REVIEWER_FILES) {
    try {
      const info = lstatSync(join(root, path));
      if (!info.isFile() || info.isSymbolicLink()) errors.push(`required reviewer file is not a regular file: ${path}`);
    } catch { errors.push(`required reviewer file is missing: ${path}`); }
  }
  return [...new Set(errors)];
}
