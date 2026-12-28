import { cpSync, existsSync, mkdirSync, rmSync, writeFileSync, lstatSync, readFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { join, relative } from "node:path";
import { artifactIdentity, collectFiles, PLATFORM_ARTIFACTS, REQUIRED_REVIEWER_FILES, sha256File } from "./artifact.ts";

const root = join(import.meta.dir, "../..");
const out = join(root, "dist/candidate");
const version = JSON.parse(readFileSync(join(root, ".claude-plugin/plugin.json"), "utf8")).version as string;
const revision = Bun.spawnSync(["git", "rev-parse", "HEAD"], { cwd: root }).stdout.toString().trim();
const files = [
  "package.json", "bun.lock", "README.md", "LICENSE", "Makefile",
  ".claude-plugin", ".codex", "agents", "commands", "docs", "hooks", "integrations",
  "lenses", "skills", "stacks", "standards", "bin",
];

rmSync(out, { recursive: true, force: true });
mkdirSync(out, { recursive: true });
for (const source of files) {
  const from = join(root, source);
  if (!existsSync(from)) throw new Error(`candidate input is missing: ${source}`);
  cpSync(from, join(out, source), { recursive: true, force: true });
}
for (const platform of PLATFORM_ARTIFACTS) {
  const path = join(out, "bin", `frontend-craft-${platform}`);
  if (!existsSync(path) || !lstatSync(path).isFile() || lstatSync(path).isSymbolicLink()) {
    throw new Error(`required platform binary is missing or not a regular file: bin/frontend-craft-${platform}`);
  }
}
for (const path of REQUIRED_REVIEWER_FILES) {
  if (!existsSync(join(out, path))) throw new Error(`required reviewer file is missing: ${path}`);
}
// Qualification needs the shipped runtime, not the repository's test suite.
for (const path of ["integrations/runtime", "tests"]) {
  const result = Bun.spawnSync(["find", join(out, path), "-type", "f", "-name", "*.test.ts", "-delete"]);
  if (result.exitCode !== 0 && existsSync(join(out, path))) throw new Error(result.stderr.toString());
}

const entries = collectFiles(out);
const identity = artifactIdentity(entries);
const manifest = {
  schema: 1,
  product: "frontend-craft",
  version,
  sourceRevision: revision || "unknown",
  artifactIdentity: identity,
  builtAt: new Date().toISOString(),
  platformArtifacts: PLATFORM_ARTIFACTS.map((platform) => ({
    path: `bin/frontend-craft-${platform}`,
    sha256: entries.find((entry) => entry.path === `bin/frontend-craft-${platform}`)?.sha256 ?? null,
  })),
  files: entries,
};
writeFileSync(join(out, "manifest.json"), `${JSON.stringify(manifest, null, 2)}\n`);
const tarball = join(root, "dist", `frontend-craft-candidate-${version}-${identity.slice(0, 12)}.tar.gz`);
const tar = Bun.spawnSync(["tar", "-czf", tarball, "-C", out, "."]);
if (tar.exitCode !== 0) throw new Error(tar.stderr.toString());
const archiveSha256 = sha256File(tarball);
writeFileSync(join(out, "candidate.json"), `${JSON.stringify({ version, sourceRevision: revision || "unknown", artifactIdentity: identity, archiveSha256 }, null, 2)}\n`);
console.log(JSON.stringify({ manifest: relative(root, join(out, "manifest.json")), tarball: relative(root, tarball), artifactIdentity: identity, archiveSha256 }, null, 2));
