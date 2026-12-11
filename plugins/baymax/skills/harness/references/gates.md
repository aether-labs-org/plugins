# Scripts and gates (`.agents/bmax.yml`)

`bmax schema config` prints the JSON Schema; `bmax validate` is the authority. This page is the writer's guide.

## The shape

```yaml
version: 1
guides: [AGENTS.md, CLAUDE.md, docs/review.md]
githooks: { mode: native, pre-commit: commit, pre-push: slow, commit-msg: commit-message }
scripts:
  test:
    run: npx vitest run --reporter=junit --outputFile={report}
    format: junit
    reports: "{report}"
    class: correctness
gates:
  fast:   { scripts: [guard, secrets, typecheck, lint], changes: worktree, ceiling: 30s }
  commit: { scripts: [guard, secrets-staged, memory, lint], changes: staged, ceiling: 30s }
  slow:   { scripts: [guard, test, merge-check], changes: branch, ceiling: 10m }
```

One entity, the **script**: a plain command (the exit code is the verdict) or the expanded form. A **gate** is an ordered list of
scripts. `fast`, `commit` and `slow` are required, and each must list `guard` (`guard` is reserved: it is the guard builtin and
cannot be redeclared).

## Fields that matter

- `run` is a shell string run with `bash -o pipefail -c` from the repository root; `{report}` expands to a fresh path in the
  run's evidence directory. A `run:` that contains `{report}` inside a flow mapping `{ ... }` must be quoted, or use the block
  form: an unquoted `{` there breaks the YAML.
- `files: "*.{ts,tsx}"` globs the changed files; matches are appended as arguments (`pass_files: true` by default). No match is a
  `skip` ("no changed files in scope"), never a silent pass. `pass_files: false` runs the command once without file arguments
  (tools that must see the whole project: `tsc`, `mypy`).
- `files:` selects when a script runs, so a script that is skipped for lack of a match is a check that did not happen. See
  [Skipping a script by `files:`](#skipping-a-script-by-files) below.
- `format`: `junit`, `sarif`, `checkstyle`, `eslint-json` or `errorformat` (one regular expression with the named groups `file`,
  `line`, `col`, `rule`, `severity`, `message`; indented lines after a match continue its message). A parser enriches a failure;
  it never turns a non-zero exit into a pass. No format means only the exit code and a generic reduction.
- `reports`: where a report file lands, when the tool does not write to stdout. A declared report that is missing, or older than
  the run, is an error. Gradle skips up-to-date tasks, so clean the task first (`cleanTest test --build-cache`: the cache restores the report with a fresh mtime, see [stack-jvm](stack-jvm.md)).
- `class`: `security` (never a baseline; a skipped one fails the gate), `correctness`, `heuristic` (the only class that takes a TSV
  baseline).
- `baseline`: a TSV baseline makes the script a ratchet: findings per file may only shrink, and the tool's exit code is ignored in
  favour of the comparison. A script without one is strict.
- `requires`: executables that must be on the PATH; absent means `skip` naming the tool. Exit 127 without `requires` is the same.
- `reuse: false` opts a script out of result reuse (see below): it always runs. Use it for scripts with inputs git does not see.
- `timeout` (default 10m), `retries` (0 to 3, on `fail` only; `error` is never retried; a pass after a retry is `pass (flaky: k/n)`).
- `config`: files whose change is a loosening (the linter configuration, the architecture tool configuration, a mutation
  threshold file). They are protected and `guard` reports any change.
- `decision`, `doc`, `guidance`, `exemplar`, `legacy`, `exceptions: [{path, until}]` (a deadline that can only shrink).
- `builtin` + `with`: `file-size`, `code-language`, `folder-layout`, `pattern`, `architecture-grep`, `test-presence`,
  `dependencies`, `memory`, `scope`, `merge-check`, `commit-message`, `branch-name`, `guard`. `with` is decoded strictly: an
  unknown key is an error. `exec: file.sh` is the escape hatch (line 1 of its output is `id<TAB>class<TAB>status<TAB>summary`).

## Builtins and their `with:` keys

`with` is decoded strictly: an unknown key or a wrong type is a `bmax validate` error. `sh .agents/bin/bmax schema config` prints the same
table as JSON Schema (`$defs.with.<builtin>`: keys, types, defaults, one example), generated from the code, so it never drifts.
`include` and `exclude` take a directory (`src`), a file or a glob (`*.ts` matches the base name at any depth, `src/**/*.py` the
whole path). Counting builtins feed a TSV baseline (class `heuristic`); the others are strict.

| Builtin | What it checks | `with:` keys (default) | Example |
| --- | --- | --- | --- |
| `file-size` | Lines per file over a limit | `limit` (300), `include`, `exclude` | `builtin: file-size`, `with: { limit: 300, include: [src] }` |
| `code-language` | Identifier and comment words outside the code language | `include`, `exclude`, `stoplist` (`pt`, or a repository path) | `builtin: code-language`, `with: { include: [src], stoplist: pt }` |
| `folder-layout` | Every file under `include` matches an allowed pattern | `include`, `exclude`, `allowed` (required; shell patterns where `*` crosses `/`) | `builtin: folder-layout`, `with: { include: [src], allowed: ["src/app/*", "src/domain/*"] }` |
| `pattern` | Lines matching a regular expression, per file | `pattern` (required, RE2), `include`, `exclude`, `message`, `fix` | `builtin: pattern`, `with: { pattern: 'console\.log\(', include: [src] }` |
| `test-presence` | A changed main file has a test at a mapped path | `mappings` (required; see below), `include`, `exclude` | `builtin: test-presence`, `with: { include: [src], mappings: [see below] }` |
| `architecture-grep` | Imports across layer boundaries (Java, Kotlin, Python) | `lang`, `layers` (`name`, `path`, `import`, `allowed`), `forbidden` (`layer`, `prefix`) | `builtin: architecture-grep`, `with: { lang: java, layers: [...] }` |
| `dependencies` | A new direct dependency with no ADR naming the manifest | `include`, `exclude` | `builtin: dependencies` |
| `guard` | The harness was loosened since the base (reserved id) | none | `builtin: guard` |
| `memory` | Plans, progress and lessons: format and leaks | none | `builtin: memory` |
| `scope` | Changed files outside the active plan's `Scope` | none | `builtin: scope` |
| `merge-check` | Conflicts with the upstream, commits behind | none | `builtin: merge-check` |
| `commit-message` | The commit message's first line matches | `pattern` (required, RE2) | `builtin: commit-message`, `with: { pattern: '^(feat\|fix): .+' }` |
| `branch-name` | The branch name matches | `pattern` (required, RE2) | `builtin: branch-name`, `with: { pattern: '^(feat\|fix)/[a-z0-9-]+$' }` |

**`test-presence` mappings** are not globs. Each line is `'<regex>|<replacement>'`: an RE2 regular expression matched against the main
file's path, a pipe, and the test path it maps to, with `$1`, `$2` (or `\1`) for the groups. Several lines are tried in order; a file
no line matches is not covered by the rule.

```yaml
test-presence:
  builtin: test-presence
  class: heuristic
  with:
    include: [src]
    mappings:
      - '^src/(.*)\.ts$|test/$1.test.ts'     # src/a/b.ts is expected to have test/a/b.test.ts
```

## Result reuse

A gate does not run a script a second time on the exact same state. Each script has a **key**: the bmax version, OS and
architecture, HEAD, a digest of the index, the work tree (every record of one `git status`, plus the content of each path
whose work-tree copy git does not name: unstaged and untracked files, conflicted paths, and files flagged skip-worktree or
assume-unchanged), the base of the gate's `changes` (a ref in `BMAX_GUARD_BASE` counts as the commit it
resolves to), the script's configuration, the files it receives, and the path, size and mtime of every `requires:` binary
(a JDK or gitleaks upgrade invalidates it). A PASS is stored under `.agents/run/reuse.json` and reused by any gate (the Stop
hook, `bmax gate`, the pre-commit and pre-push hooks) while the key is the same and the entry is younger than **24 hours**; the
output says `PASS (reused from run <id>, <age> ago)` and the JSON result carries `reused_from`. Staging a file, committing or
editing anything changes the key, so the evidence of the earlier run is never presented for another state.

What is never reused:

- a script with `reuse: false` (put it on integration and e2e tests, and on an SCA scanner with its own advisory database: their
  inputs are outside git; the guard treats turning it back on as a loosening);
- a PASS after a retry (it was flaky), a failure, a skip, an error;
- `merge-check` and `branch-name` (they read the upstream and the branch name, which are not in the key), the commit message check;
- anything in a repository with `.gitmodules`; anything in a gate run with `bmax gate <name> --fresh` or `BMAX_FRESH=1` (for
  example `BMAX_FRESH=1 git push`); `bmax run <script>` always runs and stores nothing: only gates store a PASS;
- a gate run under another index than `.git/index` (`git commit -a` and `git commit <paths>` hand the hook a temporary one):
  nothing is looked up and nothing is stored, and the Stop-hook check is false;
- the PASSes of a gate that changed the work tree: nothing is stored, and the output warns `the gate changed the tree: <paths> -
  add build outputs to .gitignore, or make the script not write`.

A failure, an error or a PASS that needed a retry on the state a PASS was stored for **forgets** that PASS (after a gate, also under
`--fresh`, and after `bmax run <script>`), so the next gate runs the script again.

Variables that change what a script selects or how it runs (`PYTEST_ADDOPTS`, `MAVEN_ARGS`, `GRADLE_OPTS`, `JAVA_TOOL_OPTIONS`, ...)
are not in the key: run the gate with `--fresh` when they are set.

The 24 hours cap the age of a verdict against drift outside git (tests that depend on the date, a republished `SNAPSHOT`, a tool
that is not in `requires:`); the key, `reuse: false` and `--fresh` are what keep a reuse correct. Evidence pruning keeps the run
behind the newest stored PASS of each script, so the evidence of a reused slow gate survives the gates in between.

## Choosing the gate of a script

| Gate | Runs | Put here | Keep out |
| --- | --- | --- | --- |
| `fast` (Stop hook, `changes: worktree`) | at the end of each agent turn | types, lint, secrets, cheap builtins; inside 30 seconds | anything that needs a network, a database, a browser |
| `commit` (pre-commit, `changes: staged`) | before each commit | secrets (`gitleaks git --staged`), memory, lint on staged files | the test suite |
| `slow` (pre-push, `changes: branch`) | before a push | the test suite, mutation, coverage, SCA, SAST, `merge-check` | nothing: this is where the cost goes |

`staged` narrows the file list only; tools read content from disk. A tool-native "affected" selection (`vitest --changed`, `nx
affected`) is preferred over a file list when it exists.

## Skipping a script by `files:`

`files:` makes a script run only when a changed path matches its glob. That is the saving (a Maven compile and Checkstyle took 7.3 s
for a turn that touched only docs, and 25 ms with `files:`) and the risk: a script that is skipped checks nothing.

- **Never filter** `guard` (a builtin that always runs), a `security` script (`secrets`, `secrets-staged`: a skipped one fails the
  gate), `merge-check`, or the test script of the slow gate. Resources, migrations, configuration and a changed dependency change
  test results without touching a source file.
- **Put the build and tool configuration in the glob**, not only the sources: `pom.xml` and `.mvn/**`, `build.gradle*` and
  `gradle.properties`, `tsconfig*.json`, `package.json`, `pyproject.toml`, and the linter's own configuration file. A change there
  alters the verdict without touching a source file. So do the inputs of a code generator (an OpenAPI spec, `*.proto`, `*.xsd`,
  `*.avsc`, `*.g4`, jOOQ's schema, `lombok.config`), which change the generated sources, and the other files the tool reads
  (Checkstyle in Maven also checks the resources' `*.properties`).
- **A deletion counts when the script is handed no files** (`pass_files: false`, as for a compile or a type check): deleting a
  class that another one still uses runs the script, which then fails. A script that receives the files (a per-file linter)
  does not run after a deletion alone, because it would receive an empty list. This needs a bmax that has the rule (0.6.1 or
  newer); an older one skips the compile and the gate passes.
- **Adding or changing `files:` on a script that already exists is a loosening**: the guard reports it as `files narrowed`, so the
  human confirms it like any other loosening (the ADR names the script and the glob). Narrowing a glob later is the same.

## Ratchet or strict

Brownfield findings become a baseline (`bmax measure <script>` prints it; the agent writes it with the human's confirmation) so the
count can only shrink. Greenfield scripts are strict. Never baseline a `security` or `correctness` script: for correctness use
the tool's own baseline (ArchUnit `FreezingArchRule`, `depcruise-baseline`), for security fix or `exceptions:` with a deadline.

## Check it

`sh .agents/bin/bmax validate` must be silent. Then run each new script once over the whole tree (`bmax run --all <id>`; plain `bmax run <id>` sees only the changes and skips on a clean tree) and read its output before trusting it:
an errorformat pattern that matches nothing reports a clean run. See [verify](verify.md).
