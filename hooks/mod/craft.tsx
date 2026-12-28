/**
 * frontend-craft board renderer.
 *
 * This file deliberately has no Claude Code imports: the installed Claude Code
 * CLI exposes plugins, hooks, commands, skills and agents, but no public TSX
 * mod/board runtime. The exported renderer is therefore a host-neutral TSX
 * entry point. A future supported mod host can bind its callbacks without
 * moving workflow logic into this file.
 */

/* @jsx h */

 type Child = VNode | string | number | null | undefined | Child[];
 type Props = Record<string, unknown> & { children?: Child };
 type Component = (props: Props) => VNode;
 type VNode = { type: string | Component; props: Props };

 function h(type: string | Component, props: Props | null, ...children: Child[]): VNode {
   const nextProps = { ...(props || {}), children };
   return typeof type === "function" ? type(nextProps) : { type, props: nextProps };
 }

declare global {
  namespace JSX {
    interface IntrinsicElements { [element: string]: Props }
  }
}

export type Status = string | null | undefined;
export type Finding = {
  id?: string; lens?: string; severity?: string; status?: string;
  title?: string; path?: string; note?: string;
};
export type Model = {
  schema?: string; repository_root?: string;
  active_spec?: {
    name?: string; title?: string; route?: string; risk?: string;
    state?: Status; criteria?: Array<{ id?: string; text?: string; trace?: Status; tests?: string[] }>;
  } | null;
  scenarios?: { state?: Status; known?: boolean };
  gate_a?: {
    status?: Status; trace?: { state?: Status; missing?: string[]; multiple?: string[] };
    checks?: Array<{ group?: string; command?: string; reason?: string; resolved?: boolean; status?: Status }>;
  };
  gate_b?: {
    status?: Status; lens_floor?: string[]; covered_lenses?: string[]; missing_lenses?: string[];
    review_rounds?: Array<{ at?: string; agent?: string; status?: Status; lenses?: string[]; findings?: Finding[] }>;
    reviewer_spawns?: Array<{ agent?: string; model?: string; at?: string }>;
    findings?: Finding[]; blocking_findings?: Finding[];
  };
  cost_per_agent?: number | null;
};

export type BoardActions = {
  /** The host must open files; the board never reads or writes them. */
  openFiles?: (files: string[]) => void;
  /** The host must invoke the protected `frontend-craft approve` workflow. */
  approve?: () => void;
  /** The host must invoke the protected CLI adjudication command. */
  adjudicateFinding?: (id: string) => void;
  /** Supported mod hosts may provide a theme picker. */
  openThemePicker?: () => void;
  /** Re-read ui-state after a host action, when the host supports it. */
  refresh?: () => void;
  /** The host-owned finding selection. A selection change should trigger a re-render. */
  selectedFindingId?: string;
  /** Update the host-owned finding selection. */
  selectFinding?: (id: string) => void;
};

const unknown = (value: Status) => value || "unknown";
const list = <T,>(value: T[] | undefined): T[] => Array.isArray(value) ? value : [];
const text = (value: unknown, fallback = "unknown") => typeof value === "string" && value ? value : fallback;
const tone = (value: Status) => {
  const state = unknown(value).toLowerCase();
  if (["passed", "approved", "accepted", "ok"].includes(state)) return "passed";
  if (["blocked", "failed", "missing", "stale", "unresolved"].includes(state)) return "blocked";
  if (["not_applicable", "none"].includes(state)) return "na";
  return "unknown";
};

function Badge({ value }: { value?: Status }) {
  const state = unknown(value);
  return <span className={`badge ${tone(value)}`} data-state={state}>{state.replace(/_/g, " ")}</span>;
}
function Section({ title, children }: { title: string; children?: Child }) {
  return <section className="craft-section"><h2>{title}</h2>{children}</section>;
}
function Empty({ children = "No evidence available." }: { children?: Child }) {
  return <p className="empty">{children}</p>;
}

function Spec({ model, actions }: { model: Model; actions: BoardActions }) {
  const spec = model.active_spec;
  if (!spec) return <Section title="Active spec"><Empty>No active spec. The board is waiting for developer direction.</Empty></Section>;
  const files = ["spec.md", "scenarios.md", "design.md", "tasks.md"].map(file => `${model.repository_root || "."}/.claude/fe/specs/${spec.name || ""}/${file}`);
  return <Section title="Active spec">
    <div className="spec-head"><strong>{text(spec.title, text(spec.name))}</strong><Badge value={spec.state} /></div>
    <dl className="facts"><dt>name</dt><dd>{text(spec.name)}</dd><dt>route</dt><dd>{text(spec.route)}</dd><dt>risk</dt><dd>{text(spec.risk)}</dd></dl>
    <p className="actions"><kbd>o</kbd> open spec files · <kbd>a</kbd> developer approval · <kbd>7</kbd> theme picker</p>
    <div className="criteria"><h3>Acceptance criteria</h3>{list(spec.criteria).length === 0 ? <Empty /> : list(spec.criteria).map((criterion, index) =>
      <div className="criterion" key={criterion.id || index}><Badge value={criterion.trace} /><span><b>{text(criterion.id)}</b> {text(criterion.text)}</span></div>
    )}</div>
    <button className="open-files" onClick={() => actions.openFiles?.(files)}>Open spec files</button>
  </Section>;
}

function GateA({ gate, scenarios }: { gate: Model["gate_a"]; scenarios: Model["scenarios"] }) {
  const value = gate || {};
  return <Section title="Gate A · spec verification">
    <div className="gate-summary"><Badge value={value.status} /> <span>scenarios: </span><Badge value={scenarios?.state} /></div>
    <div className="trace"><b>Trace</b> <Badge value={value.trace?.state} />{list(value.trace?.missing).length > 0 && <span> missing: {list(value.trace?.missing).join(", ")}</span>}{list(value.trace?.multiple).length > 0 && <span> multiple: {list(value.trace?.multiple).join(", ")}</span>}</div>
    <div className="checks"><h3>Required checks</h3>{list(value.checks).length === 0 ? <Empty /> : list(value.checks).map((check, index) =>
      <div className="check" key={`${check.group}-${index}`}><Badge value={check.status} /><span><b>{text(check.group)}</b> <code>{text(check.command)}</code></span></div>
    )}</div>
  </Section>;
}

function GateB({ gate, selected, onSelect }: { gate: Model["gate_b"]; selected?: string; onSelect: (id: string) => void }) {
  const value = gate || {};
  const findings = list(value.findings);
  return <Section title="Gate B · review">
    <div className="gate-summary"><Badge value={value.status} /> <span>lens floor: {list(value.lens_floor).join(", ") || "unknown"}</span></div>
    <p>covered: {list(value.covered_lenses).join(", ") || "unknown"} · missing: {list(value.missing_lenses).join(", ") || "none"}</p>
    <h3>Review rounds</h3>{list(value.review_rounds).length === 0 ? <Empty /> : list(value.review_rounds).map((round, index) =>
      <div className="round" key={`${round.at}-${index}`}><Badge value={round.status} /><span>{text(round.agent)} · {text(round.at)} · {list(round.lenses).join(", ") || "unknown"}</span></div>
    )}
    <p>reviewer spawns: {list(value.reviewer_spawns).length || 0}</p>
    <h3>Findings <small>(select one, then press <kbd>d</kbd>)</small></h3>
    {findings.length === 0 ? <Empty>No findings recorded.</Empty> : findings.map((finding, index) => {
      const id = text(finding.id, `finding-${index + 1}`);
      const blocking = list(value.blocking_findings).some(item => item.id === finding.id);
      return <button className={`finding ${blocking ? "blocking" : ""} ${selected === id ? "selected" : ""}`} key={id} onClick={() => onSelect(id)}>
        <Badge value={finding.status || (blocking ? "blocked" : "unknown")} /><strong>{text(finding.severity)} · {id}</strong> <span>{text(finding.title)}</span>{finding.path && <code>{finding.path}</code>}
      </button>;
    })}
  </Section>;
}

export function parseUiState(raw: string): Model {
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object" || (parsed as Model).schema !== "frontend-craft/ui-state/v1") return {};
    return parsed as Model;
  } catch { return {}; }
}

export function CraftBoard({ model, actions = {} }: { model: Model | string; actions?: BoardActions }) {
  const state = typeof model === "string" ? parseUiState(model) : model;
  const selected = actions.selectedFindingId;
  const select = (id: string) => {
    actions.selectFinding?.(id);
    actions.refresh?.();
  };
  const key = (event: { key?: string }) => {
    if (event.key === "o" && state.active_spec) {
      actions.openFiles?.(["spec.md", "scenarios.md", "design.md", "tasks.md"].map(file => `${state.repository_root || "."}/.claude/fe/specs/${state.active_spec?.name || ""}/${file}`));
      actions.refresh?.();
    }
    if (event.key === "a" && state.active_spec) {
      actions.approve?.();
      actions.refresh?.();
    }
    if (event.key === "7") actions.openThemePicker?.();
    if (event.key === "d") {
      const id = selected || state.gate_b?.blocking_findings?.[0]?.id;
      if (id) {
        actions.adjudicateFinding?.(id);
        actions.refresh?.();
      }
    }
  };
  return <main className="craft-board" tabIndex={0} onKeyDown={key}>
    <header><div><span className="eyebrow">FRONTEND CRAFT / LIVE EVIDENCE</span><h1>Engineering board</h1></div><div className="schema">{text(state.schema)}</div></header>
    {Spec({ model: state, actions })}
    {GateA({ gate: state.gate_a, scenarios: state.scenarios })}
    {GateB({ gate: state.gate_b, selected, onSelect: select })}
    <footer><span>cost / agent: {state.cost_per_agent == null ? "unavailable" : state.cost_per_agent}</span><span>renderer only · unknown means unknown</span></footer>
  </main>;
}

export default CraftBoard;
