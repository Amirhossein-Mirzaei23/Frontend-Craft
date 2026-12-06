# UI state model

`frontend-craft ui-state` emits the versioned, read-only board model from this
package. The top-level `schema` is `frontend-craft/ui-state/v1`.

The model contains `active_spec` (metadata, criteria, and persisted trace
status), `scenarios`, `gate_a` (trace plus each required check), `gate_b`
(lens floor, review rounds, reviewer-spawn evidence, findings, and blocking
findings), `session`, and `cost_per_agent`. Cost is deliberately `null` until
real cost accounting exists; this package never estimates it.

Missing or malformed optional state is represented as empty or unknown. The
command does not create directories, update trace state, or write any host
repository file. Slices used by the board are sorted where their source state
is not already ordered.
