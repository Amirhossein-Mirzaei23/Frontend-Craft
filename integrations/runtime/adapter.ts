import { resolve } from "node:path";
import { checkRuntime } from "./runtime-client.ts";

type EditInput = { path?: string; filePath?: string; file_path?: string; oldText?: string; newText?: string; old_string?: string; new_string?: string };
type Input = { command?: string; path?: string; filePath?: string; file_path?: string; content?: string; oldText?: string; newText?: string; old_string?: string; new_string?: string; subagentType?: string; subagent_type?: string; description?: string; prompt?: string; model?: string; edits?: EditInput[] };
type Event = { toolName?: string; toolCallId?: string; input?: Input; content?: unknown; isError?: boolean };
type Context = { cwd: string; sessionManager?: {getSessionId(): string} };
type Handler = (event: Event, ctx: Context) => Promise<unknown>;
interface Host { on(name: string, handler: Handler): unknown }

export function register(host: Host, packageRoot: string) {
  const handle = (event: string): Handler => async (e, ctx) => {
    const normalizedName = e.toolName?.replace(/[^a-z0-9]/gi, "").toLowerCase();
    const name = normalizedName === "bash" ? "bash" : normalizedName === "write" ? "write" : normalizedName === "edit" || normalizedName === "multiedit" ? "edit" : normalizedName === "agent" ? "agent" : normalizedName === "task" ? "task" : undefined;
    if (event === "pre_tool" && !["bash", "write", "edit", "agent", "task"].includes(name ?? "")) return;
    if (event === "post_tool" && !["bash", "agent", "task"].includes(name ?? "")) return;
    try {
      const a = e.input ?? {};
      const targetValues = (value: string | undefined) => typeof value === "string" && value ? [value] : [];
      const topTargets = [...targetValues(a.path), ...targetValues(a.filePath), ...targetValues(a.file_path)];
      const topPath = topTargets[0];
      const file = topPath ? resolve(ctx.cwd, topPath) : undefined;
      const multi = name === "edit" && (normalizedName === "multiedit" || Array.isArray(a.edits));
      const editTargets = (edit: EditInput) => {
        const nested = [...targetValues(edit.path), ...targetValues(edit.filePath), ...targetValues(edit.file_path)];
        return nested.length > 0 ? nested : topTargets;
      };
      const normalizedTopTargets = topTargets.map(target => resolve(ctx.cwd, target));
      const normalizedTargets = [...normalizedTopTargets, ...(a.edits ?? []).flatMap(editTargets).map(target => resolve(ctx.cwd, target))];
      if (event === "pre_tool" && (name === "write" || name === "edit") && new Set(normalizedTopTargets).size > 1) {
        return {block: true, reason: "frontend-craft cannot safely enforce conflicting path aliases; use one path for the target."};
      }
      if (event === "pre_tool" && multi && new Set(normalizedTargets).size > 1) {
        return {block: true, reason: "frontend-craft cannot safely enforce multi-target edits; use one edit call per file."};
      }
      const target = normalizedTargets[0];
      const canonicalName = name === "bash" ? "Bash" : name === "write" ? "Write" : name === "agent" ? "Agent" : name === "task" ? "Task" : multi ? "MultiEdit" : "Edit";
      const translatedEdits = a.edits?.map(edit => {
        const editTarget = editTargets(edit)[0];
        const translated: Record<string, unknown> = {
          old_string: edit.oldText ?? edit.old_string,
          new_string: edit.newText ?? edit.new_string,
        };
        if (editTarget || target) {
          const normalizedTarget = resolve(ctx.cwd, editTarget ?? target!);
          if ("path" in edit) translated.path = normalizedTarget;
          if ("filePath" in edit) translated.filePath = normalizedTarget;
          if ("file_path" in edit) translated.file_path = normalizedTarget;
          if (!("path" in edit) && !("filePath" in edit) && !("file_path" in edit)) translated.file_path = normalizedTarget;
        }
        return translated;
      });
      const response = await checkRuntime({ version: 1,
        event: event === "post_tool" && e.isError ? "post_tool_failure" : event,
        session_id: ctx.sessionManager?.getSessionId(), cwd: ctx.cwd, tool_use_id: e.toolCallId,
        tool_name: canonicalName,
        tool_arguments: { ...a, file_path: target ?? file, old_string: a.oldText ?? a.old_string, new_string: a.newText ?? a.new_string,
          subagent_type: a.subagentType ?? a.subagent_type, edits: translatedEdits },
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
