# Behaviour evals

The executable harness is `go run ./evals`. It never embeds a model provider or invents a score.
A runner is supplied explicitly and is invoked three times per case in each arm:

```bash
make validate-evals                         # validate all 15 fixtures and assertions
FRONTEND_CRAFT_EVAL_RUNNER='./runner' \
  go run ./evals --output eval-report.json  # real model run, WITH/W/OUT/Delta JSON
```

The runner receives `FRONTEND_CRAFT_EVAL_CASE`, `FRONTEND_CRAFT_EVAL_ARM`,
`FRONTEND_CRAFT_EVAL_RUN`, `FRONTEND_CRAFT_EVAL_PROMPT`,
`FRONTEND_CRAFT_EVAL_FIXTURE`, and `FRONTEND_CRAFT_EVAL_PLUGIN_ROOT`. It must print
`{"outcome":"pass|fail","evidence":"..."}`; the harness maps pass/fail to 1/0. Missing runners,
failed invocations, malformed output, or incomplete arms are reported as
`unavailable` with null aggregates and a non-zero exit; they are never scored.

The cases and their deterministic pass assertions are listed in `PLAN.md` §16 and
are stored under `evals/cases/`. CI validates the fixture set independently. The
optional model-eval job runs only when an explicit runner secret is configured.
