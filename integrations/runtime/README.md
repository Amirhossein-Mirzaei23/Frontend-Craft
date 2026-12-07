# Pi and OMP runtime adapter

This directory contains dependency-free TypeScript host adapters. `omp.ts` and `pi.ts` intercept pre-tool calls, call the shipped `frontend-craft` binary, and return the host block contract for policy denials.

The adapters do not duplicate policy. They resolve a platform binary from `bin/` and invoke `frontend-craft runtime check` without a shell. Missing binaries and transport failures block covered pre-tool calls with a diagnostic. End-of-session verdicts are logged, not host stop vetoes.

Supported binaries: Linux amd64/arm64 and macOS amd64/arm64. Extensions run with the host process permissions and are not an OS sandbox. See `docs/runtime-enforcement.md` for event coverage, trust, disable, and bypass details.
