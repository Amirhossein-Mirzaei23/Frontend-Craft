import { execFile } from "node:child_process";
import { resolveBinary } from "./bin-resolver.ts";

export type RuntimeRequest = {
  version: 1; event: string; session_id?: string; cwd?: string; plugin_root?: string;
  tool_name?: string; tool_use_id?: string; tool_arguments?: unknown;
  tool_result?: unknown; tool_error?: string;
};
export type RuntimeResponse = { version: 1; action: "allow" | "block"; reason?: string };
type Runner = (binary: string, input: string, timeout: number, cwd?: string, root?: string) => Promise<{ code: number; stdout: string; stderr: string }>;

const run: Runner = (binary, input, timeout, cwd, root) => new Promise((resolve, reject) => {
  const child = execFile(binary, ["runtime", "check"], {
    cwd, env: { ...process.env, CLAUDE_PLUGIN_ROOT: root }, timeout,
    killSignal: "SIGKILL", maxBuffer: 128 * 1024, encoding: "utf8",
  }, (error, stdout, stderr) => error ? reject(error) : resolve({ code: 0, stdout, stderr }));
  child.stdin?.on("error", reject).end(input);
});

export async function checkRuntime(request: RuntimeRequest, options: { packageRoot: string; timeoutMs?: number; runner?: Runner }): Promise<RuntimeResponse> {
  const root = options.packageRoot;
  const result = await (options.runner ?? run)(resolveBinary(root), JSON.stringify({ ...request, plugin_root: root }), options.timeoutMs ?? 2500, request.cwd, root);
  if (result.code !== 0) throw new Error(result.stderr || `runtime exited with ${result.code}`);
  if (result.stderr.trim()) console.error(result.stderr.trim());
  let response: RuntimeResponse;
  try { response = JSON.parse(result.stdout); } catch { throw new Error("runtime returned malformed JSON"); }
  if (response?.version !== 1 || !["allow", "block"].includes(response.action) || (response.action === "block" && typeof response.reason !== "string")) throw new Error("invalid runtime decision");
  return response;
}
