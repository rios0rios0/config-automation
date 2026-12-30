---
name: code-review
description: "Review pull requests and diffs in config-automation — the scheduled cross-repo hardening and refresh automation — against the rios0rios0/guide standards, with extra weight on the compliance-policy invariants, the per-owner PAT matrix, and SHA-pinned actions. Use when reviewing a PR, a branch, or staged changes here."
---

# Code review — `config-automation`

`config-automation` audits and hardens every repository of `rios0rios0`, `medhub-life`, and `municip` on a schedule, refreshes their AI-assistant docs, and reconciles missing releases. A policy change here propagates to every repository on the next run, so the blast radius of a wrong edit is the whole estate.

## When to use this skill

Use it whenever you are asked to review a pull request, a diff, a branch, or staged changes
in this repository — and before opening a pull request of your own, as a self-check. It is a
**review** skill: it produces findings, not commits.

## Source of truth

The canonical engineering standards live in the
**[rios0rios0/guide wiki](https://github.com/rios0rios0/guide/wiki)**. This file is a
repo-tailored index into that guide plus the rules that only apply here. Precedence, highest
first:

1. This repository's `.github/copilot-instructions.md`, `AGENTS.md`, and `CONTRIBUTING.md` —
   they describe *this* codebase and its load-bearing invariants.
2. The **rios0rios0/guide** wiki — the shared standard.
3. General language idiom.

When the guide and a general convention disagree, the guide wins. When this file and the
guide disagree, the guide wins and this file should be corrected in the same pull request.

### Guide pages that apply here

| Topic | Page |
|-------|------|
| Go — overview and proverbs | [GoLang](https://github.com/rios0rios0/guide/wiki/GoLang) |
| Go Conventions — file, command, repository and mapper naming | [GoLang-Conventions](https://github.com/rios0rios0/guide/wiki/GoLang-Conventions) |
| Go Formatting and Linting — gofmt, goimports, golangci-lint | [GoLang-Formatting-and-Linting](https://github.com/rios0rios0/guide/wiki/GoLang-Formatting-and-Linting) |
| Go Type System — interface design and prohibited patterns | [GoLang-Type-System](https://github.com/rios0rios0/guide/wiki/GoLang-Type-System) |
| Go Logging — Logrus, structured fields | [GoLang-Logging](https://github.com/rios0rios0/guide/wiki/GoLang-Logging) |
| Go Testing — BDD, parallelism, build tags | [GoLang-Testing](https://github.com/rios0rios0/guide/wiki/GoLang-Testing) |
| Go Project Structure | [GoLang-Project-Structure](https://github.com/rios0rios0/guide/wiki/GoLang-Project-Structure) |
| YAML Conventions — `.yaml`, single quotes, unquoted scalars | [YAML](https://github.com/rios0rios0/guide/wiki/YAML) |
| Architecture — Clean Architecture and SOLID | [Architecture](https://github.com/rios0rios0/guide/wiki/Architecture) |
| Backend Design — layers, actors, dependency direction | [Backend-Design](https://github.com/rios0rios0/guide/wiki/Backend-Design) |
| Tests — BDD structure, description patterns, test doubles | [Tests](https://github.com/rios0rios0/guide/wiki/Tests) |
| Mapper Design Pattern — replacing `switch`/`case` | [Mapper-Design-Pattern](https://github.com/rios0rios0/guide/wiki/Mapper-Design-Pattern) |
| Git Flow — branches, commits, SemVer, breaking changes | [Git-Flow](https://github.com/rios0rios0/guide/wiki/Git-Flow) |
| Documentation & Change Control — changelog and docs discipline | [Documentation-&-Change-Control](https://github.com/rios0rios0/guide/wiki/Documentation-&-Change-Control) |
| CHANGELOG Formatting — capitalisation and backticks | [CHANGELOG-Formatting](https://github.com/rios0rios0/guide/wiki/CHANGELOG-Formatting) |
| Security — OWASP checklist, secret hygiene, SAST | [Security](https://github.com/rios0rios0/guide/wiki/Security) |
| CI & CD — pipeline stages and the local quality gates | [CI-&-CD](https://github.com/rios0rios0/guide/wiki/CI-&-CD) |
| Code Style — baseline naming and the operations vocabulary | [Code-Style](https://github.com/rios0rios0/guide/wiki/Code-Style) |

## How to run the review

1. **Establish the range.** Resolve the default branch with
   `git symbolic-ref refs/remotes/origin/HEAD` (strip `refs/remotes/origin/`; fall back to `main`),
   then read the diff with `git diff <default>...HEAD` and the file list with
   `git diff <default>...HEAD --name-only`.
2. **Read whole files, not just hunks.** A hunk cannot show a layering violation, a missing
   test, or a duplicated helper. Open every changed file in full, plus the files it imports
   from the layer below.
3. **Check the change set as a unit** — not only the code. A change that alters behaviour,
   configuration, or architecture is incomplete without its changelog entry and its
   documentation update, and that omission is a finding in its own right.
4. **Map every finding to a rule.** Each finding must name the rule it breaks and link the
   guide page (or the repository file) that states it. A comment that cannot be traced to a
   rule is a suggestion, not a defect — label it as such.
5. **Report, do not rewrite.** Produce the review in the output format below. Only edit files
   when the request explicitly asks for fixes.

## What matters most in `config-automation`

These are the checks that catch real defects in this repository. Work through
them before the generic ones.

- **`AuditResult.ComputeIssues()` is the single source of truth for compliance.** Every carve-out lives there — forks skip Dependabot and secret scanning and must instead keep GitHub Actions disabled (`actions_enabled`; non-forks are never checked, nor are the forks in `DesiredForkActionsAllowlist()`, keyed by `owner/name`); private repos skip secret scanning, branch protection, and rulesets, but not immutable releases (`immutable_releases`), which every non-fork needs and no fork is checked for; `DesiredWikiAllowlist()` repos keep `has_wiki=true`; `AllowAutoMerge=true` is skipped on private repos because GitHub Free ignores the `PATCH`. A carve-out added anywhere else is a Critical finding.
- **Policy constants live in `internal/domain/entities/compliance_policy.go`.** `DesiredRepoSettings()` and `DesiredWikiAllowlist()` are functions returning fresh values so call sites cannot mutate the policy — turning one back into a package variable is a Critical finding.
- **`Repository.FindAllByOwner` has three branches** — authenticated self (`/user/repos`, which retains private visibility), `OwnerKind=User`, and `OwnerKind=Organization`. All three must stay in sync; a change to one only is a defect.
- **Ruleset compliance is a four-part check** (`Ruleset.IsCompliant`): name match, the `non_fast_forward` rule, `allowed_merge_methods` on the `pull_request` rule equal to `DesiredAllowedMergeMethods()` (`["merge"]`), and the repository's default branch (`Repository.ProtectedBranch()`) in the ref-name include list, as `refs/heads/<branch>` or `~DEFAULT_BRANCH`. A name-only match is not compliant, and `non_fast_forward` (blocks *force pushes*) is not `allowed_merge_methods` (restricts how a pull request lands) — conflating them leaves the fast-forward merge path open. `BypassActors` must retain `RepositoryAdminActorType` / `RepositoryAdminActorID` or the owner loses force-push.
- **The merge shape spans two layers.** `DesiredRepoSettings()` keeps `AllowRebaseMerge` on (the only toggle that surfaces *Update with rebase*) alongside `AllowMergeCommit` on, `AllowSquashMerge` off, and `AllowUpdateBranch` on; the ruleset's `allowed_merge_methods` narrows `main` to merge commits. A ruleset can only narrow what the repo allows, so weakening either half — dropping `AllowRebaseMerge`, or widening `DesiredAllowedMergeMethods()` beyond `["merge"]` — re-opens the fast-forward or kills the button, and is a defect.
- **Phase 4 creates a ruleset only when the audit found none, and updates a drifted one by ID.** GitHub rejects a POST whose name is taken with `422 Name must be unique`, so reverting `applyRuleset` to a bare `CreateRuleset` breaks every already-hardened repo — a Critical finding.
- **`SecuritySettingsRepository.FindByRepositoryName` returns `DependabotAlerts *bool`** where `nil` means "unknown / API failure" and pointer-to-false means "disabled"; `ActionsEnabled *bool` (the repository-level GitHub Actions switch) and `ImmutableReleases *bool` carry the same tri-state. Collapsing the two turns an outage into a false compliance report.
- **A read the audit token may be refused is never an issue.** The CI gate's checks (`GateChecksError`) and the code scans a branch rule requires (`CodeScansError`, `CodeScanStateUnreadable`) are counted and named in the summary when they cannot be read. As an issue, one missing token permission turns every repository red at once; as an `AuditError`, it makes phases 2-4 skip them all.
- **Phases 2/3/4 re-read the phase-1 audit, never the live API.** A per-repo round-trip added to an apply phase is a Critical finding.
- **The Sonar analysis policy is scoped by rule key, never by file.** `entities.DesiredSonarIssueExclusions()` excludes `githubactions:S7637` on `**/*.y*ml`; `entities.DesiredSonarTriagedRuleKeys()` is *derived* from that list, not written out by hand; `MergeSonarIssueExclusions` writes the union with the project's existing exclusions because `api/settings/set` replaces a property set wholesale; and the three sub-steps run independently behind the three separate `Administer` / `Administer Issues` / `Administer Security Hotspots` permissions. Widening the exclusion from a rule key to a `sonar.exclusions` file pattern silences real findings (`S7634`, `S7630`) and is a defect. A `--sonar-policy` change propagates to every project of the `rios0rios0` SonarQube Cloud organization on the next daily run.
- **Repositories are identified by `owner/name`** via `entities.Repository.QualifiedName()` — bare names collide across owners.
- **Each owner has its own token** (an organization's fine-grained PAT is bound to that one owner; `rios0rios0` takes `rios0rios0-bot`'s classic PAT, and the audits each owner's own read-only one, `AUDIT_*`), so every GitHub-facing scheduled workflow gives each matrix leg one owner plus that owner's token (`strategy.matrix.owner` in the audit and reconcile, `matrix.batch.credential` in the refresh); `sonar-analysis-policy.yaml` deliberately has no matrix, since only `rios0rios0` has a SonarQube Cloud organization. A change that sends several owners to one leg will fail with a confusing 404.
- **Every secret is named, one `case()` line per owner.** `GH_TOKEN` lists an owner's secrets in the order they are tried and ends in `''`, so a leg without a line fails. A secret looked up by a name computed from the matrix makes GitHub hand the runner every secret of the repository, and CodeQL scans only the Go code here, so nothing but the review catches it. That lookup, a misspelt secret, another owner's secret, a changed order, or a fallback outside the lines is a Critical finding: the leg can run on a weaker token and still pass.
- **Every step-level `actions/*` use is pinned to a full commit SHA** with a trailing `# vX.Y.Z` comment — a security decision from `0.3.8`. Reverting a SHA to a bare tag is a Critical finding, and a bump must land across all six scheduled workflows (`repo-compliance-audit.yaml`, `config-and-docs-refresh.yaml`, `release-reconcile.yaml`, `sonar-analysis-policy.yaml`, `auto-merge-marker.yaml`, `default-branch-audit.yaml`) in one commit.
- **`actions/setup-go` uses `go-version-file: 'go.mod'`**, never a hardcoded version — `setup-go` exports `GOTOOLCHAIN=local`, so a loose spec hard-fails every `go run` once `go.mod` needs a newer patch.
- **The refresh never hands a token to the agent or the clone.** git authenticates only through the host-scoped credential helper of `GitClonesRepository` (`-c credential.helper=` first, then a helper answering for the provider's host alone), and `ClaudeCodeAgentRepository` withholds every hosting token variable. A token in a clone URL, an argument vector, or `.git/config`, a hosting token left in the agent's environment, or an agent allowed to read `/proc` (where its parents' environments hold the token), is a Critical finding. The guard's diff must stay `--text --no-ext-diff --no-textconv`: without them a repository's `.gitattributes` hides its own added lines. gitforge's `CloneURL` embeds the token and must not be used; a new provider adds its host and username to `entities.Provider`.
- **A failure in one repository never aborts the batch.** Every step of `RefreshRepositoriesCommand` records its reason (`entities.FailureReason`) and returns; an error passed up through the batch loop, or a reason missing from the summary, is a defect. A safeguard refusal stays a skip with its warning annotation, not a failure.
- **Repository-controlled text reaches the CI only through `UntrustedNotice` or the agent writer**, which stop or defuse workflow and logging commands. `Notice` and `Warning` carry only text the host wrote: a path, git's stderr or anything the agent reports, printed through them, lets crafted text run a CI command.
- **An organization's names, URLs and identities belong in its consumer's configuration file**, never in this repository's code, prompts, tests or fixtures, which use placeholders such as `FixtureOrg` and `Fixture Project`.
- **Prompt audit precedes refresh.** `refresh-docs run` runs the bundled skill with only read tools, requires a successful, non-empty JSON result read from stdout, and passes the report to a separate edit phase. Both phases use `CLAUDE_MODEL`, start with stdin detached, and report failures to the batch. Derive exact edit grants, the prompt inventory, and drift/staging paths from the same `refresh-docs scope` manifest; there is no activity gate, so a change must not reintroduce one silently. Verify nested instructions, skills and references, agents, commands, README, and CONTRIBUTING are covered. Preserve metadata and directory overrides; findings outside the manifest remain for human review.
- **The refresh records no changelog entry, and holds no shell.** AutoBump releases any repository with a pending entry, so an entry for a documentation refresh releases a repository whose code did not change. Granting the refresh a changelog or a shell (`Bash` in `RefreshTools`, a fragment directory or `CHANGELOG.md` in its allowlist), staging anything beyond its drift, or a prompt that asks for an entry is a finding. This is about the repositories it refreshes: a change to this one still ships its fragment.
- **The host owns `.gitignore`, and `pipelines` owns its rules.** `SyncIgnoreRulesCommand` hands each clone to the `make gitignore` generator of the `--pipelines-dir` checkout through `PipelinesIgnoreRulesRepository`, which inherits only `PATH`, `TMPDIR`, the locale variables and `SCRIPTS_DIR`. Vendoring the fragments or porting the generator here (the refresh and a developer's `make gitignore` must write the same block), granting Claude `.gitignore`, handing it a symlinked `.gitignore`, or letting a token into the generator's environment is a finding.
- A policy change must arrive with updated tests under `internal/domain/entities/` and `internal/domain/commands/`, a `--dry-run` result that matches expectations, and synchronised `AGENTS.md`, `README.md`, and `.github/copilot-instructions.md`.

### Commands a reviewer should be able to quote

```bash
make build && make lint && make test && make sast
HARDEN_OWNER=rios0rios0,medhub-life,municip go run ./cmd/harden-repos --dry-run
HARDEN_OWNER=rios0rios0 go run ./cmd/harden-repos --phase 1
go run ./cmd/harden-repos --sonar-policy --dry-run   # preview the SonarQube Cloud analysis policy; needs no credential
go test -run TestAuditRepositoriesCommand ./internal/domain/commands/
go test -count=1 ./cmd/refresh-docs/...   # the refresh end to end against local repositories and a fake Claude CLI
```

### Local quality gates

`make lint`, `make test`, and the SAST targets (`make sast`, or the per-tool targets such as
`make semgrep` / `make gitleaks` where this repository's Makefile defines those instead) are
the gate. They import the shared targets from
[rios0rios0/pipelines](https://github.com/rios0rios0/pipelines), which load the correct
configuration before invoking each tool — so **never invoke the tool binaries directly**
(`golangci-lint`, `pytest`, `eslint`, `semgrep`, `trivy`, `hadolint`, `gitleaks`). A change
that adds a direct binary invocation to a script or workflow, or that edits a tool
configuration to make a finding disappear, is itself a finding.

## Architecture and layering

See [Architecture](https://github.com/rios0rios0/guide/wiki/Architecture) and [Backend Design](https://github.com/rios0rios0/guide/wiki/Backend-Design).

Dependencies point **inward**, always. Infrastructure depends on the domain; the domain
never imports infrastructure, a framework, a driver, or an SDK. The layer boundary is the
first thing to check on any new file:

- An import of a concrete client, ORM, HTTP library, or cloud SDK from inside the domain
  layer is a **Critical** finding, no matter how convenient.
- Entities hold business rules and stay framework-agnostic — no serialisation tags, no ORM
  annotations, no transport concerns. Tags belong on DTOs in the infrastructure layer.
- New external dependencies enter through a port (an interface owned by the consumer) and an
  adapter that implements it. Code that reaches past the port to the concrete type breaks
  the pattern even when it compiles.
- Mappers isolate the layers: a repository mapper converts between models and entities, a
  controller mapper between requests/responses and entities. Leaking a transport DTO into
  the domain is a finding.
- Operation names come from the standard vocabulary: `List`, `Get`, `Insert`, `Update`,
  `Delete`, `BatchInsert`, `BatchUpdate`, `BatchDelete`, `DeleteAll`.

## Go conventions

See [Go Conventions](https://github.com/rios0rios0/guide/wiki/GoLang-Conventions), [Go Type System](https://github.com/rios0rios0/guide/wiki/GoLang-Type-System),
[Go Logging](https://github.com/rios0rios0/guide/wiki/GoLang-Logging), and
[Formatting and Linting](https://github.com/rios0rios0/guide/wiki/GoLang-Formatting-and-Linting).

- File names are `snake_case` — `list_users_command.go`, never `listUsersCommand.go`.
- Receivers are a one- or two-letter abbreviation of the type (`c` for `Command`, `r` for
  `Repository`, `m` for `Mapper`), **consistent across every method of that type**. Never
  `self`, `this`, or `me`.
- Naming patterns: `<Operation><Entity>Command` in `<operation>_<entity>_command.go` with a
  single `Execute`; `<Entity>Repository` in `<entity>_repository.go` for the port;
  `<Library><Entity>Repository` in `<library>_<entity>_repository.go` for the adapter.
  Repository methods read `FindByX`, `FindAllByX`, `HasX`, `Save`, `SaveAll`, `DeleteByX`.
- **Accept interfaces, return structs**, and keep interfaces small — a consumer that needs
  one method should not depend on a ten-method interface.
- Logging uses Logrus imported as `logger`, with structured fields
  (`logger.WithFields(...)`/`WithError(...)`). `fmt.Println`, `println`, and the standard
  `log` package are not application logging.
- Errors are wrapped with context: `fmt.Errorf("…: %w", err)`. Never discard an error with
  `_` without a comment explaining why it cannot matter.
- No `any` in exported signatures — use a constraint or a real interface. Every `//nolint`
  directive carries a justification comment.
- Entities carry no struct tags.

### Dispatch tables over `switch`

See [Mapper Design Pattern](https://github.com/rios0rios0/guide/wiki/Mapper-Design-Pattern). Two or three stable cases may stay a
`switch`. Four or more, or a set that grows with features, becomes a map from key to handler
so that adding a case is a new entry rather than an edit to the dispatcher. Flag new
`switch`/`if-else` chains that dispatch on a string or enum key.

### YAML

See [YAML Conventions](https://github.com/rios0rios0/guide/wiki/YAML). The extension is `.yaml`, never `.yml`. String values are
single-quoted; double quotes appear only where interpolation or an escape needs them;
booleans and numbers are never quoted. This applies to workflows, compose files, manifests,
and YAML blocks inside Markdown.

## Tests

See [Tests](https://github.com/rios0rios0/guide/wiki/Tests).

- No build tag on unit tests (a `//go:build unit` tag hides them from a plain `go test ./...`), `_test` package suffix, `t.Parallel()` on every top-level test function.
- In-memory doubles under `test/domain/doubles/repositories/` are preferred over any mock library; builders live in `test/domain/builders/`.
- A compliance carve-out without a policy test that pins it is incomplete.

### Rules that hold for every test in this repository

- **BDD blocks are mandatory.** Every test body carries `// given` / `// when` / `// then`
  (`# given` / `# when` / `# then` in Python) delimiting preconditions, the action, and the
  assertions. A test without them is a finding.
- **Descriptions follow the layer.** Commands: `"should call <listener> when …"`.
  Controllers: `"should respond <HTTP_STATUS> when …"`. Services and repositories:
  `"should … when …"`, with at least one success and one failure case per public method.
- **Mock libraries are banned** — the category, not just the names: `testify/mock`,
  `golang/mock`, `mockery`, `go-sqlmock`, `httpmock`, `gock`, Mockito, EasyMock, PowerMock,
  `unittest.mock`, `pytest-mock`, `responses`, `requests-mock`, `jest.mock()` module mocking,
  `sinon`, `nock`, `testdouble`. Doubles are hand-rolled: stubs return canned answers,
  in-memory implementations hold state, and a spy that records calls is used only when
  nothing observable exists. Reaching for a mock library almost always means a port is
  missing — extract the interface the consumer needs instead.
- **Driver-level and transport-level mocks are the worst case.** SQL and HTTP behaviour is
  proven against the real thing: a real database with the real migrations for stores, a real
  local test server for outbound clients. Those are not mocks; they are real implementations
  under test control.
- **Builders construct test data.** Complex entities and DTOs come from builders, not from
  long literal structs repeated across files.
- A test deleted, skipped, or weakened to make a change pass is a Critical finding.

## Documentation and change control

See [Documentation & Change Control](https://github.com/rios0rios0/guide/wiki/Documentation-&-Change-Control) and
[CHANGELOG Formatting](https://github.com/rios0rios0/guide/wiki/CHANGELOG-Formatting).

This repository uses **chlog fragments**. `CHANGELOG.md` is generated and is never edited by
hand.

- Every change ships a fragment created with `chlog new --kind <Kind> --body '…'`, staged in
  the **same commit** as the code. Kinds: `Added`, `Changed`, `Deprecated`, `Removed`,
  `Fixed`, `Security`.
- A backward-incompatible change to the public interface additionally carries `--breaking`.
  The kind alone never triggers a major bump.
- A hand-edited `CHANGELOG.md`, or a code change with no fragment under
  `.changes/unreleased/`, is a **Critical** finding — `chlog check` fails the build for it.
- Fragment bodies start with a lowercase verb in simple past tense, capitalise proper nouns
  (GitHub, Go, Docker), and wrap code identifiers and versions in backticks.
- `README.md` is updated whenever usage, setup, configuration, or architecture changes;
  `.github/copilot-instructions.md` and `AGENTS.md` whenever the workflow, commands, or
  structure changes. `CLAUDE.md` holds only the `@AGENTS.md` import; anything more in it
  is a finding. Documentation and code ship in one commit.

## Git Flow and pull-request hygiene

See [Git Flow](https://github.com/rios0rios0/guide/wiki/Git-Flow) and [Merge Guide](https://github.com/rios0rios0/guide/wiki/Merge-Guide).

- Branch names are `feat/`, `fix/`, `refactor/`, `chore/`, `test/`, or `docs/` followed by a
  ticket ID or a short slug — `feat/TICKET-000`, `fix/input-mask`.
- Commit subjects are `type(SCOPE): message`: simple past tense (`added`, `fixed`, `changed`,
  `removed`), lowercase first word, no trailing period, code identifiers in backticks.
- Branches are synchronised with `git rebase`, never `git merge`. A merge commit from the
  default branch inside a feature branch is a finding.
- Breaking changes are flagged in **three** places: the commit footer
  (`**BREAKING CHANGE:** …`), the changelog, and the pull-request description. One or two of
  the three is not enough.
- Versions follow [SemVer](https://semver.org/): MAJOR for incompatible changes, MINOR for
  features, PATCH for fixes.

## Security

See [Security](https://github.com/rios0rios0/guide/wiki/Security).

- **No hard-coded secrets.** API keys, tokens, passwords, and private keys belong in
  environment variables or a secret manager — never in source, tests, fixtures, or the
  changelog. A secret that reaches a commit must be rotated, not merely deleted.
- **Never write a PEM header sentinel or a realistic key shape into a fixture**
  (GitHub `ghp_` prefixes, OpenAI `sk-` prefixes, AWS `AKIA` prefixes, Slack `xoxb`
  prefixes, JWT-shaped strings, or the dashed `BEGIN …` banners). Gitleaks matches
  the shape, not the value, so a placeholder that merely *looks* like a credential
  fails the pipeline. Use inert placeholders such as `fixture-token-placeholder`.
- **Suppressions must be justified.** Entries in `.gitleaksignore`, `.trivyignore`,
  `.semgrepignore`, or `.codeql-false-positives` need a fingerprint, a dated comment, and a
  reason. A suppression added to silence a real finding is a Critical.
- Validate and sanitise every external input; use parameterised queries; apply least
  privilege; keep secrets out of logs.
- Dependency manifest changes are reviewed for new transitive vulnerabilities. When a fix
  exists, bump the version rather than suppressing the finding.

## What not to flag

A review that raises noise gets ignored. Do not report these:

- The verbosity of the phase commands — the phase split is deliberate.
- Workflow YAML using single quotes and `.yaml` — that is the standard, not an error.
- Anything the guide does not require and this file does not list, unless it is a genuine correctness or security defect — say so plainly and label it a Suggestion.

## Review output format

```
## Code review: <branch or PR>

### Critical (must fix before merge)
- `path/to/file.ext:LINE` — <what is wrong> — violates <rule> (<guide page or repo file>)

### Warning (should fix)
- `path/to/file.ext:LINE` — <what is wrong> — violates <rule>

### Suggestion (optional)
- `path/to/file.ext:LINE` — <improvement>

### Change-control checklist
- [ ] Changelog entry present for every behavioural change
- [ ] `README.md` updated if usage, setup, or architecture changed
- [ ] `.github/copilot-instructions.md` and `AGENTS.md` updated if the workflow, commands, or structure changed
- [ ] Commit messages follow `type(SCOPE): message` in simple past tense
- [ ] Breaking changes flagged in the commit footer, the changelog, and the PR description

### Verdict: APPROVE / REQUEST CHANGES
<one paragraph: the blocking findings, or why the change is ready>
```

## Severity

| Severity       | Use for                                                                                                                            |
|----------------|------------------------------------------------------------------------------------------------------------------------------------|
| **Critical**   | Broken dependency direction, a leaked secret, an injection or authentication flaw, a missing changelog entry, a banned mock library, a load-bearing invariant broken, a test deleted rather than fixed. |
| **Warning**    | Naming that departs from the guide, a missing test for a new branch of logic, an unexplained magic value, a stale README or instructions file, a `switch` that should be a map. |
| **Suggestion** | Readability, consistency with neighbouring modules, and performance ideas that no rule mandates.                                     |

Rank findings most severe first, and state plainly when nothing blocks the merge — an empty
Critical section is a valid, useful review.
