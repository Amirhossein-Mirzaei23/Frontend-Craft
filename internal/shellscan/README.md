# shellscan

The Bash write-effect scanner. It reads a command line and says what it could
write.

Phase 2

## What it does

`Scan(command)` reads the command text and returns one `Command` per simple
command, each with an effect:

| Effect | Meaning |
|---|---|
| `read-only` | it cannot write |
| `write-known` | it writes, and the files it writes are known |
| `unknown` | it might write, and the text does not say what |

## The lexer

It is a small shell lexer, not a shell. It reads:

- quoting: `'...'`, `"..."`, backslash
- substitutions: `$(...)` and backticks — the command **inside** them is read,
  so `rm $(echo src)` is a write
- here-documents: the body is data, not commands, so it is skipped
- separators: `;`, `&&`, `||`, `|`, `&`, newline
- redirections: `>`, `>>`, `>|`, `<`, `<<`, `2>`, `&>`, and the `>&`
  descriptor duplication, which names no file
- `VAR=value` prefixes: a variable, not a command

Text it cannot read — an unclosed quote, an unclosed `$(`, a here-document that
never ends — comes back with `Unparseable` set. It is never guessed at.

## The write-known set

The set the plan names (PLAN.md §6.4): `tee`, `rm`, `touch`, `mv`, `cp`,
`ln`, `truncate`, `install`, `dd`, `sed -i`, `perl -i`, `patch`, and
`git checkout/restore/apply/clean`, plus the redirections.

Git's read-only forms (`status`, `log`, `diff`, `add`, `commit`, `push`,
`fetch`, `config`, `branch`, `tag`, …) are read-only, because they change the
repository's own metadata and not a file in the working tree. The forms that
do change the working tree (`merge`, `rebase`, `stash`, `reset`, `pull`,
`cherry-pick`, `revert`, `switch`) are writes.

A command that writes files the text does not name — `git checkout .`,
`git apply patch.diff` — is a write with `TargetsUnknown` set. The gate treats
that as a possible write to any file in the repository.

## What is read-only

Everything that only reads, plus the runners that do not write:

- the file and text readers (`ls`, `cat`, `grep`, `rg`, `find`, `diff`, …)
- git's read-only forms
- the package managers' safe scripts (`npm test`, `npm run lint`,
  `npm run typecheck`, …)
- the test runners, the linters and the formatters, when they are not told to
  write (`eslint --fix` rewrites the source it lints, so it is not read-only)

`npm run build` is **not** on the list: a build can emit into the source
tree, and a gate that cannot tell is a gate that guesses. A project that
wants its build to run can allowlist it in `.claude/fe/config.json`.

## Interpreters

`node -e`, `python -c`, `bash -c` and their kin run code the scanner cannot
read. They are read-only only when the code text carries no write form. The
check is deliberately blunt: a comparison such as `a > b` reads as a write,
because the cost of a rare false refusal is lower than the cost of a hole.

## The tests

`shellscan_test.go` asserts both directions for every command class:

- the no-false-deny direction: `npm test`, `git status`, `vitest run` and the
  rest of a developer's ordinary day must not look like writes
- the no-false-allow direction: every command on the write-known list is
  found, with the files it writes

The policy half — what the gate does with a command — is tested in
`internal/gate`, where the gate state lives.
