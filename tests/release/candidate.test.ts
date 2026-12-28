import { describe, expect, test } from "bun:test";
import { mkdirSync, mkdtempSync, symlinkSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { artifactIdentity, collectFiles, PLATFORM_ARTIFACTS, REQUIRED_REVIEWER_FILES, verifyManifest } from "./artifact.ts";
import { listSafeArchiveEntries } from "./host-support.ts";

describe("candidate artifact", () => {
  test("keeps hidden files, reviewer definitions, and platform binaries in the identity", () => {
    const root = mkdtempSync(join(process.env.TMPDIR ?? "/tmp", "frontend-craft-artifact-"));
    mkdirSync(join(root, ".codex"));
    writeFileSync(join(root, ".codex", "config"), "hidden\n");
    for (const path of REQUIRED_REVIEWER_FILES) {
      mkdirSync(join(root, dirname(path)), { recursive: true });
      writeFileSync(join(root, path), path);
    }
    for (const platform of PLATFORM_ARTIFACTS) {
      mkdirSync(join(root, "bin"), { recursive: true });
      writeFileSync(join(root, "bin", `frontend-craft-${platform}`), platform);
    }
    const files = collectFiles(root);
    const manifest = {
      schema: 1, product: "frontend-craft", artifactIdentity: artifactIdentity(files), files,
      platformArtifacts: PLATFORM_ARTIFACTS.map((platform) => ({ path: `bin/frontend-craft-${platform}`, sha256: files.find((entry) => entry.path === `bin/frontend-craft-${platform}`)!.sha256 })),
    };
    expect(verifyManifest(root, manifest)).toEqual([]);
    expect(files.some((entry) => entry.path === ".codex/config")).toBe(true);
    expect(files.some((entry) => entry.path === "agents/reviewer.md")).toBe(true);
  });

  test("rejects a null platform digest", () => {
    const errors = verifyManifest("/tmp/does-not-exist", { schema: 1, product: "frontend-craft", files: [], platformArtifacts: [{ path: "bin/frontend-craft-linux-amd64", sha256: null }] });
    expect(errors.some((error) => error.includes("linux-amd64"))).toBe(true);
  });

  test("rejects symlink entries before extraction", () => {
    const root = mkdtempSync(join(process.env.TMPDIR ?? "/tmp", "frontend-craft-archive-"));
    mkdirSync(join(root, "payload"));
    writeFileSync(join(root, "payload", "file"), "payload");
    symlinkSync("file", join(root, "payload", "link"));
    const archive = join(root, "candidate.tar.gz");
    const result = Bun.spawnSync(["tar", "-czf", archive, "-C", join(root, "payload"), "."]);
    expect(result.exitCode).toBe(0);
    expect(() => listSafeArchiveEntries(archive)).toThrow("link entry");
  });
});
