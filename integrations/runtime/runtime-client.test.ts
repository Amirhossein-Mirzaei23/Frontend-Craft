import { expect, test } from 'bun:test';
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { binaryPath } from './bin-resolver.ts';
import { checkRuntime } from './runtime-client.ts';

for (const [label, script, expected] of [
  ['allow', `echo '{"version":1,"action":"allow"}'`, 'allow'],
  ['block', `echo '{"version":1,"action":"block","reason":"no"}'`, 'block'],
  ['invalid JSON', 'echo bad', 'error'], ['wrong version', `echo '{"action":"allow"}'`, 'error'],
  ['nonzero exit', 'exit 1', 'error'], ['timeout', 'exec sleep 5', 'error'],
  ['buffer limit', 'head -c 150000 /dev/zero', 'error'],
] as const) test(`transport: ${label}`, async () => {
  const packageRoot = mkdtempSync(join(tmpdir(), 'craft transport '));
  try {
    mkdirSync(join(packageRoot, 'bin'));
    writeFileSync(binaryPath(packageRoot), `#!/bin/sh\ncat >/dev/null\n${script}\n`, {mode:0o755});
    const result = checkRuntime({ version:1, event:'pre_tool' }, {packageRoot, timeoutMs:label === 'timeout' ? 50 : 2500});
    if (expected === 'error') await expect(result).rejects.toThrow();
    else expect((await result).action).toBe(expected);
  } finally { rmSync(packageRoot, {recursive:true, force:true}); }
});
