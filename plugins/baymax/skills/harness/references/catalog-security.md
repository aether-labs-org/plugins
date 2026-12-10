# Catalog - Security

Secrets, known-vulnerable dependencies and static analysis. Security scripts have class `security`: they never take a baseline, and a skipped one fails the gate.

Each topic is a section with the same six labels: **Questions** (what to ask), **Measure** (how to read the as-is state), **Default** (how the proposal is derived), **Why** (the reason and its source), **Class and gate** (what enforces it and where), **Opinion** (where the default is judgement). Brownfield: derive the default from the measured distribution (the next round number at or above p90 and not below p75) and say so; greenfield: use the catalog default and say so. The tools per stack are in `stack-typescript.md`, `stack-python.md` and `stack-jvm.md`, one row per topic id. After setup the project's `.agents/bmax.yml` is the truth, not this catalog.

## secrets

**Questions**: Is a secret scanner already part of the workflow? Are there fake keys in fixtures that need an allow-list?
**Measure**: Run the scanner once over the tracked files and count leaks.
**Default**: gitleaks in its git modes: `gitleaks git --pre-commit` (unstaged changes to tracked files) in the fast gate and `gitleaks git --staged` (the content staged for the commit) as `secrets-staged` in the commit gate; `--redact` so the report holds no secret; `.gitleaks.toml` (from `templates/gitleaks.toml.tmpl`) extends the default rules and holds real exceptions only.
**Why**: A secret in the repository is a leak the moment it is pushed; scanning before the commit is the cheap place to stop it (https://github.com/gitleaks/gitleaks). `requires:` makes a missing scanner a `skip`, and a skipped security script fails the gate. The git modes read only what git tracks or stages (verified on gitleaks 8.30.1: a token in a git-ignored environment file does not fail `--pre-commit`, the same token staged in a tracked file fails `--staged` with exit 1 and a SARIF result; both modes write the report when nothing is found). The earlier shape, `gitleaks detect --no-git` (or `dir`), reads the disk, git-ignored files included: it failed the gate on a token in a local environment file, reported fixtures inside local worktrees under `.claude/worktrees/`, and a 200 MB binary in an ignored directory that was not allow-listed took 14 s. Gap: `--pre-commit` does not see a new untracked file; a secret in it is caught when it is staged, at the commit gate. `git commit -a` and `git commit <paths>` stage into a temporary index (`index.lock`), not `.git/index`: bmax passes it to scripts as `BMAX_GIT_INDEX_FILE` (it keeps `GIT_INDEX_FILE` itself out of their environment), so `secrets-staged` runs `GIT_INDEX_FILE="$BMAX_GIT_INDEX_FILE" gitleaks git --staged ...`; without the prefix the scanner reads the old index and a token committed with `-a` passes. A gate that runs under such an index is never served a reused PASS and stores none. `[extend] useDefault = true` is required: without it the default rules are dropped and the scan reports nothing. The scripts list the file in `config:`, so editing it later is a loosening that needs an ADR.
**Class and gate**: security; `secrets` in the fast gate, `secrets-staged` in the commit gate; format sarif; no baseline
**Opinion**: Which exceptions are real (a documented example key, a test fixture): one narrow `[[allowlists]]` entry each, with the reason.

## sca

**Questions**: Which ecosystems have manifests or lockfiles? Is a vulnerability scanner already in CI?
**Measure**: Run the scanner once and count advisories by severity.
**Default**: osv-scanner over the lockfiles, in the slow gate (it queries the OSV database; use its offline mode with a downloaded database if the gate must not use the network).
**Why**: OSV aggregates advisories across ecosystems (https://osv.dev/); osv-scanner reads lockfiles and emits SARIF (https://google.github.io/osv-scanner/). The network exception is why it is a slow-gate script.
**Class and gate**: security; slow gate; format sarif; no baseline
**Opinion**: The severity that blocks, and how long a known advisory may be accepted (use `exceptions:` with a deadline).

## sast

**Questions**: Is a static analyser already part of the build? Are there frameworks with known sink patterns?
**Measure**: Run the analyser with a committed rules file and count findings.
**Default**: semgrep with a committed rules file in the slow gate (`--metrics=off`, no login); extend the file with the project's own sinks.
**Why**: Semgrep rules are code patterns checked offline (https://semgrep.dev/docs/); `--config auto` needs the network and a login, so commit the rules instead. SpotBugs is the JVM-native alternative (https://spotbugs.github.io/).
**Class and gate**: security; slow gate; format sarif; no baseline
**Opinion**: Which rule packs and which severities block.
