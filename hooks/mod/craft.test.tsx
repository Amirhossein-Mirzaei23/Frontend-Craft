import { expect, test } from "bun:test";
import { CraftBoard, type BoardActions, type Model } from "./craft.tsx";

type Node = { type: string; props: Record<string, unknown> & { children?: unknown } };

function children(node: Node): Node[] {
  const visit = (value: unknown): Node[] => {
    if (Array.isArray(value)) return value.flatMap(visit);
    return value && typeof value === "object" && "type" in value ? [value as Node] : [];
  };
  return visit(node.props.children);
}

function find(node: Node, predicate: (node: Node) => boolean): Node | undefined {
  if (predicate(node)) return node;
  for (const child of children(node)) {
    const match = find(child, predicate);
    if (match) return match;
  }
  return undefined;
}

const model: Model = {
  schema: "frontend-craft/ui-state/v1",
  gate_b: { findings: [{ id: "F-1", severity: "medium", title: "selection works" }] },
};

test("finding selection is host-owned and visible on the next render", () => {
  let selectedFindingId: string | undefined;
  let refreshes = 0;
  const actions: BoardActions = {
    get selectedFindingId() { return selectedFindingId; },
    selectFinding: (id) => { selectedFindingId = id; },
    refresh: () => { refreshes += 1; },
  };

  const first = find(CraftBoard({ model, actions }) as Node, (node) =>
    node.type === "button" && String(node.props.className).includes("finding"),
  );
  expect(first).toBeDefined();
  (first!.props.onClick as () => void)();
  expect(selectedFindingId).toBe("F-1");
  expect(refreshes).toBe(1);

  const second = find(CraftBoard({ model, actions }) as Node, (node) =>
    node.type === "button" && String(node.props.className).includes("finding"),
  );
  expect(String(second?.props.className)).toContain("selected");
});

test("keyboard actions invoke their public callbacks and refresh", () => {
  const calls: string[] = [];
  const actions: BoardActions = {
    selectedFindingId: "F-1",
    openFiles: () => calls.push("open"),
    approve: () => calls.push("approve"),
    openThemePicker: () => calls.push("theme"),
    adjudicateFinding: (id) => calls.push(`adjudicate:${id}`),
    refresh: () => calls.push("refresh"),
  };
  const board = CraftBoard({ model: { ...model, active_spec: { name: "demo" } }, actions }) as Node;
  const onKeyDown = board.props.onKeyDown as (event: { key: string }) => void;

  onKeyDown({ key: "o" });
  onKeyDown({ key: "a" });
  onKeyDown({ key: "7" });
  onKeyDown({ key: "d" });

  expect(calls).toEqual([
    "open", "refresh", "approve", "refresh", "theme", "adjudicate:F-1", "refresh",
  ]);
});

test("stale review rounds render their non-passing status", () => {
  const board = CraftBoard({
    model: {
      ...model,
      gate_b: { review_rounds: [{ agent: "reviewer", at: "2026-12-28T10:00:00Z", status: "stale" }] },
    },
  }) as Node;
  const badge = find(board, (node) => node.type === "span" && node.props["data-state"] === "stale");
  expect(badge).toBeDefined();
  expect(badge?.props.className).toContain("blocked");
});
