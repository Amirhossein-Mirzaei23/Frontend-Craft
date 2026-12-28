import { expect, test } from 'bun:test';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { execFileSync } from 'node:child_process';
import { register } from './adapter.ts';
import { resolveBinary, packageRootFrom } from './bin-resolver.ts';
import manifest from '../../package.json';

for (const host of ['pi', 'omp'] as const) test(`${host}: packaged entry and Go policy`, async () => {
  const root = packageRootFrom(import.meta.url), cwd = mkdtempSync(join(tmpdir(), 'craft-host-'));
  try {
    type Handler = Parameters<Parameters<typeof register>[0]['on']>[1];
    const handlers = new Map<string, Handler>();
    const mod = await import(join(root, manifest[host].extensions[0]));
    mod.default({on: (name: string, handler: Handler) => handlers.set(name, handler)});
    const ctx = {cwd};
    const call = (toolName: string, input: object, toolCallId = 'c1') => handlers.get('tool_call')!({toolName, input, toolCallId}, ctx);
    const result = (toolName: string, content: unknown, isError = false, toolCallId = 'c1') => handlers.get('tool_result')!({toolName, content, isError, toolCallId}, ctx);
    expect(await call('Write', {filePath: 'src/index.ts', content: ''})).toBeUndefined();
    expect(await call('EDIT', {file_path: 'rules.human.md'})).toMatchObject({block: true});
    expect(await call('Bash', {command: 'frontend-craft approve'})).toMatchObject({block: true});
    expect(await call('Edit', {edits: [{path: 'src/index.ts', oldText: '', newText: ''}, {filePath: './src/../src/index.ts', oldText: '', newText: ''}]})).toBeUndefined();
    execFileSync(resolveBinary(root), ['spec', 'new', 'test'], {cwd});
    expect(await call('Write', {path: 'src/index.ts'})).toMatchObject({block: true});
    expect(await call('MultiEdit', {filePath: 'app.test.ts', edits: []})).toMatchObject({block: true});
    expect(await call('edit', {edits: [{path: 'src.ts', oldText: '1', newText: '2'}, {filePath: 'rules.human.md', oldText: 'x', newText: 'y'}]})).toMatchObject({block: true});
    expect(await call('Agent', {subagent_type: 'reviewer', description: 'review the change'}, 'agent-1')).toBeUndefined();
    expect(await result('Agent', {success: true, result_id: 'result-1'}, false, 'agent-1')).toBeUndefined();
    expect(await call('Task', {subagent_type: 'reviewer', description: 'review the change'}, 'task-1')).toBeUndefined();
    expect(await result('Task', {success: false, error: 'cancelled'}, true, 'task-1')).toBeUndefined();
    expect(await call('Bash', {command: 'rm src/App.tsx'})).toMatchObject({block: true});
    expect(await call('bash', {command: 'npm test'})).toBeUndefined();
    writeFileSync(join(cwd, 'app.ts'), 'changed');
    expect(await handlers.get('tool_result')!({toolName: 'bash', toolCallId: 'c1', isError: true}, ctx)).toMatchObject({isError: true});
  } finally { rmSync(cwd, {force:true, recursive:true}); }
});
