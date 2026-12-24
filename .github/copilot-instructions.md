# GitHub Copilot Instructions — config-automation

This file gives AI assistants (GitHub Copilot, Cursor, Claude Code) the minimum context needed to work in this repository without first reading the whole codebase. Keep it in sync with `AGENTS.md` and `README.md`; any change to the compliance policy, CLI flags, workflows, or build commands must be reflected here in the same commit.

## Project Purpose

`config-automation` runs scheduled, cross-repo maintenance against every repository of [`rios0rios0`](https://github.com/rios0rios0), [`medhub-life`](https://github.com/medhub-life), and [`prefy`](https://github.com/prefy). Each GitHub-facing workflow gives each matrix leg one owner and that owner's own token, because an organization's fine-grained PAT is bound to that one owner (the `rios0rios0` leg holds `rios0rios0-bot`'s classic PAT instead, since a fine-grained PAT cannot reach a personal account's repositories as a collaborator) — the audit and reconcile through `strategy.matrix.owner` and `HARDEN_OWNER`, the refresh through per-owner batches (`matrix.batch.credential`); the SonarQube Cloud workflow has no matrix, because only `rios0rios0` has a SonarQube Cloud organization. Repositories are identified by their `owner/name` slug (`entities.Repository.QualifiedName()`), since bare names collide across owners:

1. **Daily compliance audit** — `.github/workflows/repo-compliance-audit.yaml` runs `go run ./cmd/harden-repos --phase 1 --fail-on-noncompliant` and fails CI when any repo drifts from the hardening policy. Uploads `/tmp/gh_hardening_audit_before.json` as an artifact. Runs on the owner's own read-only token (`AUDIT_*`, falling back to the owner's shared automation token), because its admin-only reads cannot run as `rios0rios0-bot`.
2. **Weekly config and docs refresh** — `.github/workflows/config-and-docs-refresh.yaml` runs the `refresh-docs` CLI (`cmd/refresh-docs`), which also runs on Azure DevOps through `azure-devops/jobs/refresh-config-and-docs.yaml`. `refresh-docs discover` lists every owner of `.config-automation.yaml` with that owner's own token and batches each owner's non-fork, non-archived, non-disabled repos (`batch_size`, default `10`), so a matrix leg carries one owner and the name of its secret (`credential`); an unreachable owner is recorded, the rest still run, and the terminal `verify` job turns the run red. A single-repo dispatch refuses a repo the schedule leaves out. GitHub listing reuses the go-github adapter through `commands.FindOwnedRepositories`; Azure DevOps listing and both providers' PRs go through gitforge. Each leg runs `scripts/install-refresh-tools.sh` (the one pin list for the Claude CLI range and the checksum-verified chlog), clones `rios0rios0/pipelines`, and then runs `refresh-docs run --pipelines-dir`, whose `RefreshRepositoriesCommand` clones each repo, applies the layout, writes the shared ignore rules into its `.gitignore` with the pipelines `make gitignore` generator (`SyncIgnoreRulesCommand`: the host's file, never granted, drift on its own, a symlink skipped with a warning, a generator failure recorded as `gitignore:`), runs the read-only audit and the scoped refresh, guards the changelog and the added lines, and opens or updates the PR on the force-pushed `chore/config-and-docs-refresh` branch. Every failure is recorded under its reason and never aborts the batch. git gets the token only from a credential helper scoped to the provider's host, so it is never in a URL, `argv` or `.git/config`, and Claude Code starts with every hosting token withheld, every `${NAME}` a configured provider token reads included, and may not read under `/proc`, where its parents' environments hold the token (only `CLAUDE_CODE_OAUTH_TOKEN` remains). The usage-limit wordings (`monthly usage limit`, `monthly spend limit`, `hit your weekly limit`, `hit your 5-hour limit`, the `usage_limit_reached` code) record `claude-quota:` and skip the rest of the batch as `quota_skipped`; a safeguard refusal (`flagged this message for a cybersecurity topic`, the phrase its old and current wordings share, plus `safeguards flagged`, `cyber-use-case`, `real-time-cyber-safeguards` and `cyber verification program`, as `entities.ClassifyAgentFailure` matches them) is `safeguard_skipped` plus a warning annotation and does not fail the leg (`SucceededWithIssues` on Azure Pipelines). The changelog target is enforced by the grant: `Bash(chlog new:*)` in a chlog repo (the `pipelines` basic-checks predicate), `Edit(/CHANGELOG.md)` otherwise (or `Edit(/<file>)` for a validated `changelog_path` from the repository's AutoBump configuration, none when that path is unusable), none without a changelog; in chlog mode a `CHANGELOG.md` or existing-fragment edit is restored and a fragment `chlog new` did not write fails the repo as `fragment:`. Every file grant is an `Edit(...)` rule, never `Write(...)`. The secret-shape guard reads the added lines of the drift and the staged changelog entry, taking the diff with `--text --no-ext-diff --no-textconv` so a repository's `.gitattributes` cannot hide them, fails closed, and refuses a credential shape as `secret-shape:`; the prompt template `internal/domain/entities/prompts/refresh_config_and_docs.md` carries the matching secret-hygiene wording, so the two move together. Repository-controlled output never acts as a CI command (`::stop-commands::` on GitHub Actions, `##vso[` defused on Azure Pipelines). Every run refreshes every target repository; there is no activity gate. Each leg prints `processed / no_drift / prs_created / prs_updated / quota_skipped / safeguard_skipped / failed` and exits non-zero only on `failed`. `workflow_dispatch` exposes `repo`, `batch_size`, `max_parallel`, and `max_turns` (defaults: `10`, `2`, `50`). Commits are authored as `refresh.git` (`config-automation[bot]`, `rios0rios0-bot`'s noreply e-mail) through `-c` only; with `SSH_SIGNING_KEY` set, the leg signs them through the global git configuration, holding the key in an ssh-agent so its file is gone before the Claude Code phases run, and an `always()` step stops the agent.
3. **Weekly release reconciliation** — `.github/workflows/release-reconcile.yaml` diffs every repo's released `CHANGELOG.md` versions against its git tags and re-pushes any missing tag at its bump commit, re-triggering the `pipelines` tag-push delivery path so a "bumped but never released" gap (a bump whose `main` run failed the quality gate) is recovered. Enumerates repos via `go run ./cmd/harden-repos --list-json`, delegates detection to the single-sourced `pipelines` primitive `global/scripts/shared/reconcile-releases.sh` (cloned at run time), and orchestrates via `scripts/reconcile-repos.sh`. Pushes with that owner's PAT (a `GITHUB_TOKEN`-pushed tag would not start delivery). `workflow_dispatch` exposes `repo`, `dry_run`, and `fail_on_gap` inputs; results go to `$GITHUB_STEP_SUMMARY`. Only a version above the repository's highest SemVer tag is pushed, since a tag push deploys and a lower gap is a bump a later release superseded.
4. **Daily Sonar analysis policy** — `.github/workflows/sonar-analysis-policy.yaml` runs `go run ./cmd/harden-repos --sonar-policy` against every project of the `rios0rios0` SonarQube Cloud organization (no owner matrix: `medhub-life` and `prefy` have no SonarQube Cloud organization). Per project it adds the missing `sonar.issue.ignore.multicriteria` pairs from `entities.DesiredSonarIssueExclusions()` (`POST api/settings/set`), accepts the still-open issues of those rules (`POST api/issues/bulk_change`, `do_transition=accept`), and marks their `TO_REVIEW` hotspots `REVIEWED`/`SAFE` (`POST api/hotspots/change_status`). The setting cannot be committed to the analyzed repo: automatic analysis reads only `sonar.sources`, `sonar.exclusions`, `sonar.inclusions`, `sonar.tests`, `sonar.test.exclusions`, `sonar.test.inclusions`, `sonar.sourceEncoding`, `sonar.cpd.exclusions`, `sonar.python.version` and `sonar.cfamily.reportingCppStandardOverride` from `.sonarcloud.properties`, with no issue-exclusion key among them. Exclusion and triage are two halves of one fix — the exclusion only binds the next analysis, the triage only clears what is already recorded. `workflow_dispatch` exposes `project` and `dry_run`; the secret is `SONAR_TOKEN` (a SonarQube Cloud *user* token whose user holds `Administer`, `Administer Issues` and `Administer Security Hotspots` on the projects).
5. **Auto-merge marker** — `.github/workflows/auto-merge-marker.yaml` runs `go run ./cmd/mark-auto-merge` every 15 minutes as `rios0rios0-bot` (`PERSONAL_ACCESS_TOKEN`, never `GITHUB_TOKEN`: a merge made with it starts no workflow) and turns GitHub's native auto-merge on (`enablePullRequestAutoMerge`, method `MERGE`) for the open pull requests `rios0rios0-bot` (`AUTO_MERGE_AUTHORS`) opened in `rios0rios0`'s public repositories; never `rios0rios0`'s own, since that is the account that approves (skipped as `owners_own`, and the CLI refuses an author list naming the owner). It is a dry run unless the repository variable `AUTO_MERGE_MARKER_ENABLED` is `true`. It only marks: it never approves, merges or bypasses a rule. It skips private repositories (GitHub Free has no auto-merge there, so `medhub-life` and `prefy` have no leg), forks, archived repositories, drafts, repositories that do not allow auto-merge, repositories whose default branch does not require the pipelines gate (`gate_not_required`: no ruleset rule requires a context that is `gate` or ends with ` / gate`, read from `defaultBranchRef.rules`), pull requests into any branch but the default one, and any pull request whose auto-merge was ever toggled, read through `timelineItems(itemTypes: ...) { filteredCount }` because `totalCount` ignores `itemTypes`. A listing failure fails the run and marks nothing; a refused pull request is logged and counted as `failed`. Because it marks only where the gate is required, an approval merges a marked pull request only once its CI passed; the owner's own pull requests still need someone else's approval.
6. **Default-branch audit** — `.github/workflows/default-branch-audit.yaml` runs `go run ./cmd/audit-default-branches` daily (05:30 UTC) per owner, over every private, non-fork, non-archived repository: `AuditDefaultBranchesCommand` over the harden-repos listing and `DefaultBranchActivityRepository` (GraphQL: the default branch's history with each commit's `associatedPullRequests`, and the pull requests merged into it). It reports `direct_push` (a commit in the window no pull request merged into the default branch introduced) and `merged_by_bot` (a merge by a `--forbidden-mergers` login, default `rios0rios0-bot`) over a 26-hour window, and exits `1` on any violation, unreadable repository or listing failure, `2` on bad arguments. Its token needs `Contents: read` and `Pull requests: read`.
7. **`cmd/harden-repos/`** — the Go CLI that implements the compliance policy and all phase commands.

## Prompt audit and refresh model

Before either phase, `refresh-docs layout` (`cmd/refresh-docs`) moves each repository into the
`AGENTS.md` layout: `AGENTS.md` holds the instructions and each `CLAUDE.md` beside
one contains only `@AGENTS.md`. A lone `CLAUDE.md` is renamed in its own commit so
history follows the file; text a `CLAUDE.md` adds beside an existing `AGENTS.md` is
appended under `## Migrated from CLAUDE.md` for the refresh to integrate; a missing
import or a symlink between the two becomes the import file. Other symlinks, ignored
paths, and non-UTF-8 files are reported, never changed. A second pass after the
refresh adds the import for an `AGENTS.md` the refresh created. Layout failures are
recorded as `layout:` and skip only that repository. The `agents`, `claude` and
`copilot` instruction-file settings (defaults per provider, Copilot off on Azure
DevOps; a flag beats the configuration) decide what may be created, and the layout
pass removes the files of a disabled kind, which the manifest lists under `removed`.

`refresh-docs run` runs the bundled `/checkup prompt-audit .` skill (an
alias of `/doctor prompt-audit`) in print mode before editing. Its audit sees
repository instruction files, `AGENTS.md` first, including nested guidance, rules,
skills, agents, and commands, with only `Read,Grep,Glob` available and user/project
settings and MCP servers disabled. It emits the report and proposed diff to the job
log; a failed, empty, or unsuccessful JSON result stops that repository before
editing and enters the existing batch failure handler. Git provenance is unavailable
to the audit, so ambiguous conflicts remain findings.

The second invocation verifies audit findings and factual documentation drift in
the exact files listed by the scope manifest. It covers root/nested `AGENTS.md`,
`.claude/CLAUDE.md`, `.claude/rules/`, Markdown skills and their references under
`.claude/skills/` and `.github/skills/`, agent definitions under `.claude/agents/`
and `.github/agents/`, `.claude/commands/`, Copilot instructions/prompts, root
README, and CONTRIBUTING at the root, `.github/`, `.azuredevops/`, or `docs/`.
Existing files only, plus the optional creation targets the instruction-file settings
allow; a one-line `CLAUDE.md` is never granted.
It holds `AGENTS.md` to Claude Code's under-200-lines guidance. Preserve frontmatter,
permissions, model pins, generated sections, and deliberate directory overrides.
Other findings stay in the log for human review. Both calls use
`CLAUDE_MODEL` (default `claude-opus-5-5`) and `CLAUDE_EFFORT` (default
`high`; Opus 5.5 otherwise runs at `medium`), detach stdin, skip the target
repository's settings, hooks, and MCP servers, run with `--permission-mode dontAsk`,
and have their own `MAX_TURNS` limit. The audit's JSON is read from stdout alone and
must be a successful, non-empty result before the refresh runs. The refresh lists its tools explicitly because
the default Linux tool set lacks `Grep` and `Glob`.

## Architecture

Clean Architecture with `domain` (contracts) / `infrastructure` (implementations) split. Dependencies always point inward; the domain layer never imports `github.com/google/go-github`.

```
config-automation/
├── cmd/
│   ├── audit-default-branches/     # the default-branch audit (`AuditDefaultBranchesCommand` over `DefaultBranchActivityRepository`)
│   ├── harden-repos/               # CLI entry point + composition root (`main.go`, `container.go`)
│   ├── mark-auto-merge/            # the auto-merge marker (`MarkAutoMergeCommand` over `OpenPullRequestsRepository`)
│   └── refresh-docs/               # `discover`, `run`, `layout`, `scope`: the refresh, its config, CI presenters
├── internal/
│   ├── domain/
│   │   ├── commands/               # one command per phase + `--list-json` + `--dry-run`; refresh discovery, batch, scope, layout
│   │   ├── entities/               # `Repository`, `SecuritySettings`, `BranchProtection`, `Ruleset`, `AuditResult`, `SonarProject`, `compliance_policy.go`, `sonar_analysis_policy.go`
│   │   └── repositories/           # ports: repos, security, branch protection, check runs, CODEOWNERS and code scanning (read-only), Sonar, git, agent, pull requests, refresh targets
│   └── infrastructure/
│       └── repositories/           # `GoGithub…Repository` adapters over `github.com/google/go-github/v93`, gitforge adapters, git and Claude Code CLI adapters, plus `SonarCloudSonarProjectsRepository` over the SonarQube Cloud Web API
├── test/
│   ├── domain/
│   │   ├── builders/               # `RepositoryBuilder`, `AuditResultBuilder`
│   │   ├── doubles/repositories/   # in-memory doubles preferred over `testify/mock`
│   │   └── fixtures/               # refresh paths shared by the scope and batch tests
│   └── scripts/                    # Go tests that run `scripts/reconcile-repos.sh` against local repositories
├── .github/workflows/              # `repo-compliance-audit.yaml`, `config-and-docs-refresh.yaml`, `release-reconcile.yaml`, `sonar-analysis-policy.yaml`, `auto-merge-marker.yaml`, `default.yaml`, `claude-mention.yaml`, `claude-review.yaml`
├── azure-devops/                   # jobs template that runs the refresh on Azure Pipelines
├── .config-automation.yaml         # the owners the GitHub refresh walks, with their token variables
└── scripts/
    ├── install-refresh-tools.sh    # Claude Code CLI range, checksum-verified chlog, refresh-docs build
    └── reconcile-repos.sh          # the release reconciliation's per-repository loop
```

## Load-Bearing Invariants

Do not change these without updating the policy tests and the audit flow together:

- **`AuditResult.ComputeIssues()`** (in `internal/domain/entities/`) is the single source of truth for compliance. Every carve-out lives here: forks skip Dependabot + secret scanning and must instead keep GitHub Actions disabled (`actions_enabled`, enforced by phase 3 through `SecuritySettingsRepository.DisableActions`; non-forks are never checked, nor is a fork in `DesiredForkActionsAllowlist()`, keyed by `owner/name`, which runs a workflow of its own); private repos skip secret scanning + branch protection + rulesets, but not immutable releases (`immutable_releases`, `DesiredImmutableReleases`), which every non-fork needs and no fork is checked for (phase 3 turns it on last, through `SecuritySettingsRepository.EnableImmutableReleases`); `DesiredWikiAllowlist()` repos keep `has_wiki=true`; `AllowAutoMerge=true` is skipped on private repos because GitHub Free silently ignores the `PATCH`.
- **Policy** lives in `internal/domain/entities/compliance_policy.go`: `DesiredRepoSettings()`, `DesiredWikiAllowlist()`, `DesiredForkActionsAllowlist()` and `DesiredGateStatusChecks()` are functions (returning fresh values so call sites cannot mutate the policy), while `DesiredReviewCount`, `DesiredForkActionsEnabled`, `DesiredCodeOwnerReview`, `DesiredRulesetName`, `DesiredDefaultBranch`, `DesiredGateScanSize`, `DesiredGateSampleSize`, `GitHubActionsAppID`, and `RepositoryAdminActorType` / `RepositoryAdminActorID` remain constants.
- **`Repository.FindAllByOwner`** (port in `internal/domain/repositories/repositories_repository.go`) has three branches — authenticated self (the login matches the owner case-insensitively; `/user/repos?affiliation=owner` retains private visibility), `OwnerKind=User`, and `OwnerKind=Organization`. Keep all three in sync. A `User` owner the token does not belong to (the bot on `rios0rios0`) is `/users/{owner}/repos` plus `/user/repos?affiliation=collaborator`, both narrowed to that owner's repositories and merged by ID, so the private ones stay in and another owner's repository never slips in; a failing collaborator listing is logged and the public listing stands. `BranchProtectionsRepository.FindRulesetByName` returns the sentinel `repositories.ErrRulesetNotFound` for "no ruleset configured"; callers short-circuit on that with `errors.Is` instead of treating it as an audit failure.
- **`SecuritySettingsRepository.FindByRepositoryName`** returns `DependabotAlerts *bool`: `nil` means "unknown / API failure", pointer-to-false means "disabled". Do not collapse the two. `ActionsEnabled *bool` (the repository-level GitHub Actions switch, from `GET /repos/{owner}/{repo}/actions/permissions`) carries the same tri-state: a fork with `nil` audits as `actions_enabled=unknown` and is still disabled by phase 3. So does `ImmutableReleases *bool`, from `GET /repos/{owner}/{repo}/immutable-releases`, which answers `200` with `enabled: false` when the setting is off (the `404` its documentation gives reads as off too): `nil` audits as `immutable_releases=unknown` and phase 3 still turns it on.
- **Ruleset compliance** (`Ruleset.IsCompliant`) is a four-part check: name match, the `non_fast_forward` rule, `allowed_merge_methods` on the `pull_request` rule equal to `DesiredAllowedMergeMethods()` (`["merge"]`), and the repository's default branch (`Repository.ProtectedBranch()`) in the ref-name include list, as `refs/heads/<branch>` or `~DEFAULT_BRANCH`. Name-only match is not compliant. `non_fast_forward` and `allowed_merge_methods` are not the same and the names mislead: `non_fast_forward` blocks *force pushes*; restricting merges to merge commits — the actual no-fast-forward-*merge* policy — is `allowed_merge_methods`. `AllowedMergeMethods` is nil when the repo has no `pull_request` rule at all, which the audit reports as `rule_missing`.
- **The ruleset requires the CI gate every recent gated merge carried, and only that.** Through `CheckRunsRepository`, the audit lists the last `DesiredGateScanSize` (20) merges into the default branch of each public repository of our own whose protection answers (`AuditResult.CoversCIGate`), reads the check runs GitHub Actions (`GitHubActionsAppID`) reported on each head commit, latest first, and keeps the merges that carried at least one gate check (`entities.IsGateCheck`, shared with the auto-merge marker: `gate` or `… / gate`, `GateCheckName`) until it has `DesiredGateSampleSize` (5); a merge with no gate predates the shared pipelines' gate or ran no CI, so one gated merge starts the requirement. `SplitGateChecks` requires only the gates **every** one of those merges carried — a caller job with a job-level `if:` skips its gate on some pull requests, and requiring it would hold them forever — and puts the rest in `PartialGateChecks`, named in the audit summary. A read that found merges holds the `required_status_checks` rule to exactly that intersection, none included, pinned to GitHub Actions (`integration_id`) and not strict, else `ruleset_required_checks=<current>(want <found>)`. Only a read that says nothing — unreadable (`GateChecksError`, never an `AuditError`) or no merged pull request (`MergedPullRequests` 0) — carries the current checks forward through `AuditResult.DesiredRequiredStatusChecks()`, because phase 4 rewrites the whole ruleset for any drift. Phase 4 decides on `AuditResult.IsRulesetCompliant()`, the same verdict the issues report; `DesiredRuleset(branch, checks, codeOwnerReview)` writes the rule only for a non-empty list.
- **Code-owner review** (`require_code_owner_review` on the `pull_request` rule, `DesiredCodeOwnerReview`) is required on repositories of our own and not on forks, whose `CODEOWNERS` is upstream's (`AuditResult.RequiresCodeOwnerReview`), so it sits outside `Ruleset.IsCompliant`: the audit reports `ruleset_code_owner_review=missing`, `AuditResult.IsRulesetCompliant()` agrees, and phase 4 writes it through `DesiredRuleset(branch, checks, codeOwnerReview)`, updating an existing ruleset by ID.
- **The CODEOWNERS audit is read-only.** For public repositories of our own whose protection answers (`AuditResult.CoversCodeowners`; forks skipped), the audit reads `GET /repos/{owner}/{repo}/codeowners/errors` through `CodeownersRepository`: 404 is `codeowners=missing`, a 200 listing errors is `codeowners=invalid`, a failed read `codeowners=unknown` (`CodeownersError`, never an `AuditError`). The port has no write method and no phase writes the file: each repository gets `.github/CODEOWNERS` through its own pull request.
- **The code scanning audit is read-only, and a scan it cannot read is never an issue.** A branch rule can require code scanning results, and GitHub then holds every pull request at `Waiting for Code Scanning results` until the tool has a result on the default branch too. For public, non-archived repositories of our own whose protection answers (`AuditResult.CoversCodeScanning`; forks skipped), the audit reads through `CodeScanningRepository` the tools the rules in force on the default branch require, whichever ruleset holds the rule (GraphQL `Ref.rules`), and only for those the tool's latest analyses there (`GET /repos/{owner}/{repo}/code-scanning/analyses`). `entities.ClassifyCodeScan` accepts one analysis without an `error`; none at all is `code_scanning=<tool>:missing(...)` and only failed ones `code_scanning=<tool>:failed(...)`, each naming the ways to fix it. A failed read is `CodeScanStateUnreadable` (`CodeScansError` for the rules), counted and named in the summary, never an issue or an `AuditError`: the analyses need `Code scanning alerts: read`, and a token without it would turn every repository red. The port has no write method, and no phase turns CodeQL on or edits that ruleset.
- **The ruleset's `pull_request` rule requires last-push approval** (`RequireLastPushApproval: true`), so a bot that pushes to a PR is never the approval that merges it. `Ruleset.IsCompliant` does not check it, so it adds no audit failure; an existing ruleset picks it up when phase 4 next rewrites it for another drift.
- **`BypassActors`** in every ruleset must retain `RepositoryAdminActorType` / `RepositoryAdminActorID` so the owner can force-push; GitHub scopes a bypass actor to the whole ruleset, so it also exempts admins from the merge-method rule.
- **Phases 2/3/4 re-read the Phase 1 audit**, not the live API — never add per-repo round-trips in the apply phases.
- **`api/issues/bulk_change` reports a refusal in its 200 body, not in the status line.** It answers with a `total`/`success`/`ignored`/`failures` tally, and an issue the caller may not transition (the token's user lacks `Administer Issues` there) lands in `ignored`. `SonarCloudSonarProjectsRepository.AcceptIssues` therefore decodes the tally, returns how many actually moved, and errors on any ignored or failed one; `ApplySonarPolicyCommand` logs that number rather than `len(keys)`. Treating a 2xx as success would log "26 issues accepted", exit 0, and leave all 26 open — the sibling write paths (`api/settings/set`, `api/hotspots/change_status`) only avoid that hole because they answer 403.
- **The Sonar policy is scoped by rule key, never by file.** `entities.DesiredSonarIssueExclusions()` excludes `githubactions:S7637` on `**/*.y*ml` (the pattern also covers composite `action.yaml` files, analysed by the same language). Every other rule keeps firing on those files — `S7634`, `S7630` and the rest are real findings that must stay reported — which is why this is an issue exclusion and not a `sonar.exclusions` entry or a deactivated quality-profile rule. `entities.DesiredSonarTriagedRuleKeys()` is *derived* from that list so the two cannot drift, `MergeSonarIssueExclusions` writes the union with whatever the project already had (`api/settings/set` replaces a property set wholesale), and the three sub-steps are attempted independently because `Administer`, `Administer Issues` and `Administer Security Hotspots` are three separate SonarQube Cloud permissions.

## Build / Test / Lint / Run

```bash
make build                          # compile bin/harden-repos
make test                           # go test -race over cmd/ and internal/ via rios0rios0/pipelines
make lint                           # golangci-lint run ./...
make sast                           # full SAST suite via rios0rios0/pipelines
go test -run TestAuditRepositoriesCommand ./internal/domain/commands/
go test -count=1 ./cmd/refresh-docs/...  # the refresh end to end against local repositories and a fake Claude CLI
go test -count=1 ./test/scripts/...      # the release reconciliation's shell
```

CLI phases:

```bash
HARDEN_OWNER=rios0rios0,medhub-life,prefy go run ./cmd/harden-repos --phase 1   # read-only audit
HARDEN_OWNER=rios0rios0,medhub-life,prefy go run ./cmd/harden-repos --phase 2   # repo settings
HARDEN_OWNER=rios0rios0,medhub-life,prefy go run ./cmd/harden-repos --phase 3   # security settings
HARDEN_OWNER=rios0rios0,medhub-life,prefy go run ./cmd/harden-repos --phase 4   # branch protection + ruleset
HARDEN_OWNER=rios0rios0,medhub-life,prefy go run ./cmd/harden-repos --phase 5   # re-audit + diff the phase-1 snapshot (--repo narrows it)
HARDEN_OWNER=rios0rios0,medhub-life,prefy go run ./cmd/harden-repos --dry-run   # phases 1-4, no mutations; exits 1 if a repo went unread
HARDEN_OWNER=rios0rios0,medhub-life,prefy go run ./cmd/harden-repos --list-json # matrix input for release-reconcile

SONAR_TOKEN=<user-token> go run ./cmd/harden-repos --sonar-policy               # SonarQube Cloud analysis policy
go run ./cmd/harden-repos --sonar-policy --dry-run                              # preview; needs no credential

GH_TOKEN=<token> go run ./cmd/mark-auto-merge --owner rios0rios0 --authors rios0rios0-bot --dry-run  # preview the auto-merge marker
GH_TOKEN=<token> go run ./cmd/audit-default-branches --owner medhub-life --window 168h  # audit a week of private default branches (read-only)
```

## Environment Variables

| Variable                         | Purpose                                                                 |
|----------------------------------|-------------------------------------------------------------------------|
| `HARDEN_OWNER`                   | Comma-separated GitHub owners/orgs to audit, in order (default: `rios0rios0`). The workflows set it to a **single** owner per matrix leg, because each owner has its own token. |
| `GH_TOKEN` / `GITHUB_TOKEN`      | Bearer token for `github.com/google/go-github`.                         |
| `TMPDIR`                         | Honored by `os.TempDir()` for `gh_hardening_audit_before.json` output.  |
| `SONAR_TOKEN`                    | SonarQube Cloud **user** token for `--sonar-policy` (not an analysis token). Absent, reads still answer for public projects and every mutation fails with the API's own denial, which differs per endpoint: uncredentialed, `api/settings/set` answers `404 Project doesn't exist` (SonarQube Cloud hides a project from a caller that cannot administer it) while `api/issues/bulk_change` and `api/hotspots/change_status` answer `401 Authentication is required`; an under-permissioned token gets `403 Insufficient privileges`. |
| `SONAR_ORGANIZATION`             | Single SonarQube Cloud organization walked by `--sonar-policy` (default `rios0rios0`). Deliberately not `HARDEN_OWNER`: the other owners have no SonarQube Cloud organization. |
| `SONAR_HOST_URL`                 | SonarQube Cloud base URL (default `https://sonarcloud.io`).             |

Workflow secrets: one `rios0rios0-bot` token per owner shared by the three GitHub workflows — `PERSONAL_ACCESS_TOKEN` (`rios0rios0`, a classic PAT with `repo` and `workflow`, because a fine-grained PAT cannot reach a personal account's repositories as a collaborator), `MEDHUB_ACCESS_TOKEN` (`medhub-life`) and `PREFY_ACCESS_TOKEN` (`prefy`), fine-grained and 366 days or less — the same names `autobump-automation` and `autoupdate-automation` use; one read-only audit token per owner from the owner itself, `AUDIT_PERSONAL_TOKEN`, `AUDIT_MEDHUB_TOKEN` and `AUDIT_PREFY_TOKEN`; the optional `SSH_SIGNING_KEY` (the bot's Ed25519 signing key for the refresh commits); plus `CLAUDE_CODE_OAUTH_TOKEN` (refresh Claude Code CLI, shared) and `SONAR_TOKEN` (SonarQube Cloud user token for the analysis policy; a single organization, so not per-owner). Each workflow names its secrets one by one, with one line per owner in `GH_TOKEN`, and never looks one up by a name computed from the matrix, for which GitHub hands the runner every secret of the repository; a leg without a line gets an empty token and fails.

## Conventions

- **Go style** — `snake_case` file names, one-letter receiver names (`c` for `Command`, `r` for `Repository`), manual constructor injection in each `cmd/<app>/container.go` (no Dig), Logrus for logging, testify for assertions, no framework tags on entities.
- **Tests** — no build tag on unit tests (`go test ./...` runs them all), `_test` package suffix, `t.Parallel()` on every top-level test function, BDD `// given` / `// when` / `// then` blocks. Prefer in-memory doubles over `testify/mock`. Builders live under `test/domain/builders/`.
- **YAML files** — `.yaml` (never `.yml`); single-quote string values except where variable interpolation requires double quotes; never quote booleans or numbers.
- **Commits** — `type(SCOPE): message` in simple past tense, no trailing period. See `.claude/rules/git-flow.md` in the user's global rules.
- **Changelog** — every change writes its own fragment under `.changes/unreleased/` with `chlog new --kind <Kind> --body '...'`, in the same commit; `CHANGELOG.md` is generated from them and is never edited by hand. Keep a Changelog kinds. Proper nouns capitalized (GitHub, Go, Docker), code identifiers in backticks, versions in backticks.
- **Actions pins** — every step-level `actions/*` use is pinned to a full commit SHA with a trailing `# vX.Y.Z` comment, never a bare tag (a security decision from `0.3.8`; do not revert a SHA to `@v6`). Keep every workflow on the same latest major: `actions/checkout` v6, `actions/upload-artifact` v7, `actions/setup-go` v6, `actions/setup-node` v6. When bumping, update the SHA and its comment across all five scheduled workflows (`repo-compliance-audit.yaml`, `config-and-docs-refresh.yaml`, `release-reconcile.yaml`, `sonar-analysis-policy.yaml`, `auto-merge-marker.yaml`) in the same commit. The `@anthropic-ai/claude-code` npm package is the exception — installed from the open npm range `>=2.1.283`, so the `setup-node` major has to keep up with the CLI's `engines` floor (`>=22` as of `2.1.316`); npm only warns (`EBADENGINE`) on an older Node.js.
- **Go toolchain** — every `actions/setup-go` step uses `go-version-file: 'go.mod'`, never a hardcoded `go-version`. `setup-go` exports `GOTOOLCHAIN=local`, so a loose spec like `'1.26'` resolves to whatever patch release the runner cached and then hard-fails every `go run` once `go.mod` requires a newer patch. Bumping `go.mod` is enough; the workflows follow.

## When Editing the Policy

Ruleset and branch-protection changes propagate to every repository of every audited owner (`rios0rios0`, `medhub-life`, `prefy`) on the next audit run. When touching `compliance_policy.go` or `ComputeIssues()`:

1. Update the policy tests under `internal/domain/entities/` and the command tests under `internal/domain/commands/`.
2. Run `HARDEN_OWNER=rios0rios0,medhub-life,prefy go run ./cmd/harden-repos --dry-run` and confirm the non-compliant set matches expectations.
3. Update `AGENTS.md`, `README.md`, and this file together.
4. Record the change in a fragment: `chlog new --kind Changed --body '...'`.

The same applies to `sonar_analysis_policy.go`: a change there rewrites a project setting on every project of the SonarQube Cloud organization on the next daily run, and every rule it lists stops being reported. Preview it with `go run ./cmd/harden-repos --sonar-policy --dry-run` (no credential needed) before merging, and never widen the exclusion from a rule key to a file pattern.

## Related Repositories

- [`rios0rios0/.github`](https://github.com/rios0rios0/.github) — community health fallback files, workflow templates, reusable Claude Code workflows.
- [`rios0rios0/pipelines`](https://github.com/rios0rios0/pipelines) — reusable SDLC workflows consumed via `make lint` / `make test` / `make sast`.
- [`rios0rios0/autobump`](https://github.com/rios0rios0/autobump) — releases `[Unreleased]` entries into versioned sections.
- [`rios0rios0/guide`](https://github.com/rios0rios0/guide/wiki) — canonical development standards.

<!-- chlog:start -->
## Changelog (chlog) — MANDATORY

If the repository you are working in uses chlog (a `.chlog.yaml` or `.chlog.yml`
config file, or a `.changes/` directory, exists at the project root), the
following is binding and ALWAYS applies: whenever you make ANY change, you MUST
create a changelog fragment as part of the same change — automatically, without
being asked, before committing.

- Do NOT edit CHANGELOG.md directly; it is generated from fragments.
- Create the fragment with:
  `chlog new --kind <Kind> --body '<past-tense description>'`
- Write an apostrophe inside the single-quoted body as `'\''`.
- Valid kinds: Added, Changed, Deprecated, Removed, Fixed, Security
- Choose the kind that best matches the change (e.g., new feature → Added,
  bug fix → Fixed, behavior change → Changed, removal → Removed, security fix → Security).
- If the change is backward-INCOMPATIBLE with the public API (a breaking
  change), you MUST add the `--breaking` flag:
  `chlog new --kind <Kind> --breaking --body '<past-tense description>'`.
  This is the ONLY thing that triggers a major version bump — the kind alone
  never does (per SemVer, major = incompatible change). When unsure whether a
  change breaks compatibility, ask the user instead of guessing.
- Fragments are YAML files in `.changes/unreleased/`; stage them with your commit.
- `chlog check` fails the build when a fragment is missing — never skip it.
<!-- chlog:end -->
