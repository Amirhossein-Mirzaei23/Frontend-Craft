import { expect, test } from "bun:test";
import { register } from "./omp.ts";

test("OMP adapter registers pre-tool and lifecycle events", () => {
  const events: string[] = [];
  register({ on(name: string) { events.push(name); } }, "/tmp");
  expect(events).toEqual(["tool_call", "tool_result", "agent_end", "session_shutdown"]);
});
