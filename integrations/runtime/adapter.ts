import { resolve } from "node:path";
import { checkRuntime } from "./runtime-client.ts";

type Input = { command?: string; path?: string; content?: string; oldText?: string; newText?: string; edits?: {oldText?: string; newText?: string}[] };
type Event = { toolName?: string; toolCallId?: string; input?: Input; content?: unknown; isError?: boolean };
type Context = { cwd: string; sessionManager?: {getSessionId(): string} };
type Handler = (event: Event, ctx: Context) => Promise<unknown>;
interface Host { on(name: string, handler: Handler): unknown }

export function register(host: Host, packageRoot: string) {
  const handle = (event: string): Handler => async (e, ctx) => {
    const name = e.toolName;
    if (event === "pre_tool" && !["bash", "write", "edit"].includes(name ?? "")) return;
    if (event === "post_tool" && name !== "bash") return;
    try {
      const a = e.input ?? {};
      const file = typeof a.path === "string" && a.path ? resolve(ctx.cwd, a.path) : undefined;
      const multi = name === "edit" && Array.isArray(a.edits);
      const response = await checkRuntime({ version: 1,
        event: event === "post_tool" && e.isError ? "post_tool_failure" : event,
        session_id: ctx.sessionManager?.getSessionId(), cwd: ctx.cwd, tool_use_id: e.toolCallId,
        tool_name: name === "bash" ? "Bash" : name === "write" ? "Write" : multi ? "MultiEdit" : "Edit",
        tool_arguments: { ...a, file_path: file, old_string: a.oldText, new_string: a.newText,
          edits: a.edits?.map(edit => ({old_string: edit.oldText, new_string: edit.newText})) },
        tool_result: e.content, tool_error: e.isError ? "tool failed" : undefined,
      }, { packageRoot });
      if (response.action === "allow") return;
      if (event === "pre_tool") return {block: true, reason: response.reason};
      console.error(`[frontend-craft] ${response.reason}`);
      if (event === "post_tool") return {isError: true, content: [{type: "text", text: response.reason}]};
    } catch (error) {
      const reason = `frontend-craft runtime unavailable: ${String(error)}`;
      console.error(reason);
      if (event === "pre_tool") return {block: true, reason};
    }
  };
  host.on("tool_call", handle("pre_tool"));
  host.on("tool_result", handle("post_tool"));
  host.on("agent_end", handle("agent_end"));
  host.on("session_shutdown", handle("session_stop"));
}
