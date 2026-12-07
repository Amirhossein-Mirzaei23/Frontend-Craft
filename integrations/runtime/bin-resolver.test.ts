import { describe, expect, test } from "bun:test";
import { chmodSync, mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { packageRootFrom, platformFor, resolveBinary } from "./bin-resolver.ts";

describe("binary resolution", () => {
  test("maps supported platforms", () => {
    expect(platformFor("linux", "x64")).toBe("linux-amd64");
    expect(platformFor("linux", "arm64")).toBe("linux-arm64");
    expect(platformFor("darwin", "x64")).toBe("darwin-amd64");
  });
  test("rejects unsupported platforms", () => {
    expect(() => platformFor("win32", "x64")).toThrow();
  });
  test("resolves an executable beneath the package root", () => {
    const root = `/tmp/frontend-craft-resolver-${crypto.randomUUID()}`;
    mkdirSync(join(root, "bin"), { recursive: true });
    const binary = join(root, "bin", "frontend-craft-linux-amd64");
    writeFileSync(binary, "#!/bin/sh\n"); chmodSync(binary, 0o755);
    expect(resolveBinary(root, "linux", "x64")).toBe(binary);
  });
  test("resolves package root from a module URL", () => {
    expect(packageRootFrom("file:///tmp/pkg/integrations/runtime/adapter.ts")).toBe("/tmp/pkg");
  });
});
