import { createHash } from "node:crypto";
import { cpSync, existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { join, relative } from "node:path";

const root = join(import.meta.dir, "../..");
const out = join(root, "dist/candidate");
const version = JSON.parse(readFileSync(join(root, ".claude-plugin/plugin.json"), "utf8")).version as string;
const revision = Bun.spawnSync(["git", "rev-parse", "HEAD"], { cwd: root }).stdout.toString().trim();
const files = [
  "package.json", "bun.lock", "README.md", "LICENSE", "Makefile",
  ".claude-plugin", ".codex", "commands", "docs", "hooks", "integrations",
  "lenses", "skills", "stacks", "standards", "bin",
];

rmSync(out, { recursive: true, force: true });
mkdirSync(out, { recursive: true });
for (const source of files) {
  const from = join(root, source);
  if (!existsSync(from)) throw new Error(`candidate input is missing: ${source}`);
  cpSync(from, join(out, source), { recursive: true });
}
// Qualification needs the shipped runtime, not the repository's test suite.
for (const path of ["integrations/runtime", "tests"]) {
  const result = Bun.spawnSync(["find", join(out, path), "-type", "f", "-name", "*.test.ts", "-delete"]);
  if (result.exitCode !== 0 && existsSync(join(out, path))) throw new Error(result.stderr.toString());
}

const entries: { path: string; sha256: string; size: number }[] = [];
function addFiles(path: string) {
  const result = Bun.spawnSync(["find", path, "-type", "f", "-print0"], { cwd: out });
  if (result.exitCode !== 0) throw new Error(result.stderr.toString());
  for (const name of result.stdout.toString().split("\0").filter(Boolean)) {
    const data = readFileSync(join(out, name));
    entries.push({
      path: name,
      sha256: createHash("sha256").update(data).digest("hex"),
      size: data.byteLength,
    });
  }
}
addFiles(".");
entries.sort((a, b) => a.path.localeCompare(b.path));
const artifactIdentity = createHash("sha256")
  .update(entries.map((entry) => `${entry.path}\0${entry.sha256}\0${entry.size}\n`).join(""))
  .digest("hex");
const manifest = {
  schema: 1,
  product: "frontend-craft",
  version,
  sourceRevision: revision || "unknown",
  artifactIdentity,
  builtAt: new Date().toISOString(),
  platformArtifacts: ["linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64"].map((platform) => ({
    path: `bin/frontend-craft-${platform}`,
    sha256: entries.find((entry) => entry.path === `bin/frontend-craft-${platform}`)?.sha256 ?? null,
  })),
  files: entries,
};
writeFileSync(join(out, "manifest.json"), `${JSON.stringify(manifest, null, 2)}\n`);
const tarball = join(root, "dist", `frontend-craft-candidate-${version}-${artifactIdentity.slice(0, 12)}.tar.gz`);
const tar = Bun.spawnSync(["tar", "-czf", tarball, "-C", out, "."]);
if (tar.exitCode !== 0) throw new Error(tar.stderr.toString());
console.log(JSON.stringify({ manifest: relative(root, join(out, "manifest.json")), tarball: relative(root, tarball), artifactIdentity }, null, 2));
