import { existsSync, accessSync, constants } from "node:fs";
import { join, resolve, dirname } from "node:path";
import { fileURLToPath } from "node:url";

export type Platform = "linux-amd64" | "linux-arm64" | "darwin-amd64" | "darwin-arm64";

export function platformFor(os = process.platform, arch = process.arch): Platform {
  const key = `${os}-${arch}`;
  if (key === "linux-x64") return "linux-amd64";
  if (key === "linux-arm64") return "linux-arm64";
  if (key === "darwin-x64") return "darwin-amd64";
  if (key === "darwin-arm64") return "darwin-arm64";
  throw new Error(`frontend-craft runtime does not support ${key}`);
}

export function resolveBinary(packageRoot: string, os = process.platform, arch = process.arch): string {
  const platform = platformFor(os, arch);
  const candidate = resolve(packageRoot, "bin", `frontend-craft-${platform}`);
  if (!existsSync(candidate)) throw new Error(`frontend-craft binary is missing: ${candidate}`);
  try { accessSync(candidate, constants.X_OK); } catch { throw new Error(`frontend-craft binary is not executable: ${candidate}`); }
  return candidate;
}

export function packageRootFrom(importMetaUrl: string): string {
  return resolve(dirname(fileURLToPath(importMetaUrl)), "../..");
}

export const binaryPath = (root: string, platform?: Platform) =>
  join(root, "bin", `frontend-craft-${platform ?? platformFor()}`);
