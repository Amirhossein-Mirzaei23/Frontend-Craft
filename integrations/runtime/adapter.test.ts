import { expect, test } from 'bun:test';
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { binaryPath } from './bin-resolver.ts';
import { register } from './adapter.ts';

 type Handler = (event: { toolName?: string; toolCallId?: string; input?: object; content?: unknown; isError?: boolean }, ctx: { cwd: string; sessionManager?: { getSessionId(): string } }) => Promise<unknown>;

function fixture() {
  const root = mkdtempSync(join(tmpdir(), 'craft-adapter-'));
  const cwd = join(root, 'worktree');
  const capture = join(root, 'request.json');
  mkdirSync(cwd);
  mkdirSync(join(root, 'bin'));
  const binary = binaryPath(root);
  const quotedCapture = `'${capture.replaceAll("'", "'\\''")}'`;
  writeFileSync(binary, `#!/bin/sh\ncat > ${quotedCapture}\nprintf '%s' '{"version":1,"action":"allow"}'\n`);
  chmodSync(binary, 0o755);
  const handlers = new Map<string, Handler>();
  register({on(name, handler) { handlers.set(name, handler as Handler); }}, root);
  const callWithContext = (toolName: string, input: object, context: { cwd: string; sessionManager?: { getSessionId(): string } } = {cwd}) => handlers.get('tool_call')!({toolName, input, toolCallId: 'adapter-test'}, context);
  const call = (toolName: string, input: object) => callWithContext(toolName, input);
  const result = (toolName: string, content: unknown, isError = false) => handlers.get('tool_result')!({toolName, content, isError, toolCallId: 'adapter-test'}, {cwd});
  return {root, cwd, capture, call, callWithContext, result};
}

function cleanup(root: string) {
  rmSync(root, {recursive: true, force: true});
}

test('allows same-file multi-hunk edits and keeps each nested target', async () => {
  const f = fixture();
  try {
    expect(await f.call('Edit', {
      edits: [
        {path: './src/../src/app.ts', oldText: 'one', newText: 'first'},
        {filePath: 'src/app.ts', old_string: 'two', new_string: 'second'},
      ],
    })).toBeUndefined();
    const request = JSON.parse(readFileSync(f.capture, 'utf8'));
    const target = resolve(f.cwd, 'src/app.ts');
    expect(request.tool_name).toBe('MultiEdit');
    expect(request.tool_arguments.file_path).toBe(target);
    expect(request.tool_arguments.edits[0].path).toBe(target);
    expect(request.tool_arguments.edits[1].filePath).toBe(target);
    expect(request.tool_arguments.edits[0].old_string).toBe('one');
    expect(request.tool_arguments.edits[1].new_string).toBe('second');
  } finally { cleanup(f.root); }
});

test('rejects two-file edits before invoking the runtime', async () => {
  const f = fixture();
  try {
    expect(await f.call('edit', {
      edits: [
        {path: 'src/one.ts', oldText: 'one', newText: '1'},
        {path: 'src/two.ts', oldText: 'two', newText: '2'},
      ],
    })).toMatchObject({block: true});
    expect(existsSync(f.capture)).toBe(false);
  } finally { cleanup(f.root); }
});

test('rejects mixed protected and allowed targets atomically', async () => {
  const f = fixture();
  try {
    expect(await f.call('Edit', {
      edits: [
        {file_path: 'rules.human.md', oldText: 'one', newText: '1'},
        {path: 'src/allowed.ts', oldText: 'two', newText: '2'},
      ],
    })).toMatchObject({block: true});
    expect(existsSync(f.capture)).toBe(false);
  } finally { cleanup(f.root); }
});

test('rejects conflicting top-level path aliases before invoking the runtime', async () => {
  const f = fixture();
  try {
    expect(await f.call('Write', {
      path: 'src/allowed.ts',
      file_path: 'rules.human.md',
      content: 'blocked',
    })).toMatchObject({block: true});
    expect(existsSync(f.capture)).toBe(false);
  } finally { cleanup(f.root); }
});

test('forwards successful and failed Agent results to the runtime bridge', async () => {
  const successful = fixture();
  try {
    expect(await successful.result('Agent', {success: true, result_id: 'result-1'})).toBeUndefined();
    const request = JSON.parse(readFileSync(successful.capture, 'utf8'));
    expect(request.event).toBe('post_tool');
    expect(request.tool_name).toBe('Agent');
    expect(request.tool_use_id).toBe('adapter-test');
    expect(request.tool_result).toEqual({success: true, result_id: 'result-1'});
  } finally { cleanup(successful.root); }

  const failed = fixture();
  try {
    expect(await failed.result('Task', {success: false, error: 'cancelled'}, true)).toBeUndefined();
    const request = JSON.parse(readFileSync(failed.capture, 'utf8'));
    expect(request.event).toBe('post_tool_failure');
    expect(request.tool_name).toBe('Task');
    expect(request.tool_error).toBe('tool failed');
    expect(request.tool_result).toEqual({success: false, error: 'cancelled'});
  } finally { cleanup(failed.root); }
});
test('preserves top-level alias fields for one normalized write target', async () => {
  const f = fixture();
  try {
    const relative = './src/../src/app.ts';
    const absolute = resolve(f.cwd, 'src/app.ts');
    expect(await f.call('Write', {path: relative, filePath: absolute, content: 'one'})).toBeUndefined();
    const request = JSON.parse(readFileSync(f.capture, 'utf8'));
    expect(request.tool_arguments.path).toBe(relative);
    expect(request.tool_arguments.filePath).toBe(absolute);
    expect(request.tool_arguments.file_path).toBe(absolute);
  } finally { cleanup(f.root); }
});
test('normalizes path aliases when deciding the unique target', async () => {
  const f = fixture();
  try {
    expect(await f.call('MultiEdit', {
      edits: [
        {path: './src/../src/app.ts', oldText: 'one', newText: '1'},
        {file_path: resolve(f.cwd, 'src/app.ts'), oldText: 'two', newText: '2'},
        {filePath: 'src/./app.ts', oldText: 'three', newText: '3'},
      ],
    })).toBeUndefined();
    const request = JSON.parse(readFileSync(f.capture, 'utf8'));
    const target = resolve(f.cwd, 'src/app.ts');
    expect(request.tool_arguments.file_path).toBe(target);
    expect(request.tool_arguments.edits.map((edit: Record<string, string>) => edit.path ?? edit.filePath ?? edit.file_path)).toEqual([target, target, target]);
  } finally { cleanup(f.root); }
});

test('forwards an available session and omits unavailable session state', async () => {
  const f = fixture();
  try {
    await f.callWithContext('Agent', {}, {cwd: f.cwd, sessionManager: {getSessionId: () => 'session-9'}});
    expect(JSON.parse(readFileSync(f.capture, 'utf8')).session_id).toBe('session-9');
    await f.call('Agent', {});
    expect(JSON.parse(readFileSync(f.capture, 'utf8')).session_id).toBeUndefined();
  } finally { cleanup(f.root); }
});

for (const [toolName, expected] of [
  ['BASH', 'Bash'], ['Write', 'Write'], ['EDIT', 'Edit'], ['multi-edit', 'MultiEdit'], ['AGENT', 'Agent'], ['task', 'Task'],
] as const) test(`canonicalizes host tool name ${toolName}`, async () => {
  const f = fixture();
  try {
    expect(await f.call(toolName, toolName.toLowerCase() === 'multi-edit' ? {edits: []} : {})).toBeUndefined();
    expect(JSON.parse(readFileSync(f.capture, 'utf8')).tool_name).toBe(expected);
  } finally { cleanup(f.root); }
});
