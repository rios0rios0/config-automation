# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

This file is not edited by hand. Every change writes its own fragment under
`.changes/unreleased/` with [chlog](https://github.com/luizjhonata/chlog), and a release compiles
the pending fragments into a version section here — so two branches each adding an entry no
longer touch the same lines, and a rebase that used to conflict on this file now conflicts on
nothing.

When a new release is proposed:

1. Create a new branch `bump/x.x.x` (this isn't a long-lived branch!!!);
2. The fragments pending under `.changes/unreleased/` are compiled into a version section by `chlog batch auto && chlog merge` (AutoBump does this for you — it reads the fragments directly);
3. Open a Pull Request with the bump version changes targeting the `main` branch;
4. When the Pull Request is merged, a new Git tag must be created using <LINK TO THE PLATFORM TO OPEN THE PULL REQUEST>.

Releases to productive environments should run from a tagged version.
Exceptions are acceptable depending on the circumstances (critical bug fixes that can be cherry-picked, etc.).

## [Unreleased]

## [0.16.0] - 2026-12-30

### Added

- added an audit-only code scanning check to `harden-repos` for public repositories of our own: a tool whose results a branch rule requires, whichever ruleset holds the rule, and that left none on the default branch is reported as `code_scanning=<tool>:missing`, or as `code_scanning=<tool>:failed` when every recent analysis failed, with the ways to fix it, since GitHub holds every pull request there until the tool has scanned; a scan that cannot be read, as when the audit token lacks `Code scanning alerts: read`, is counted as unreadable in the summary and never fails the audit

### Changed

- changed `AGENTS.md` and `README.md` to say that the audit token can read what the CI gate, `CODEOWNERS` and code scanning checks need, as the audits of 2026-12-23 confirmed, and to check the `Code scanning:` line after replacing the token, since the audit stays green without `Code scanning alerts: read`
- changed `github.com/google/go-github/v93` to `github.com/google/go-github/v94`, adapting to it the client, which now takes the transport and the overall timeout of the shared HTTP client as two options, and the branch protection, repository settings and secret scanning updates, which send GitHub the same requests as before
- changed the Go module `github.com/rios0rios0/gitforge/v4` from `v4.10.0` to `v4.11.0`
- changed the owner `prefy` to `municip`, the new name of the organization, in the matrices of the workflows, the configuration and the documentation; the workflows still accept the secrets with the old names until the new ones are set
- changed the weekly configuration and documentation refresh from Mondays at 07:00 UTC to Wednesdays at 03:00 UTC, right after the weekly usage limit of its Claude account resets: three of its last five runs found that limit used up and refreshed nothing
- moved the weekly configuration and documentation refresh to Claude Opus 5.6: `claude-opus-5-6` is now what `CLAUDE_MODEL` falls back to on GitHub Actions and Azure Pipelines and the default of `refresh-docs run`, Claude Code is installed from `>=2.1.354`, the minimum it documents for that model, and the log names the installed version once per batch and the models the audit really used once per repository, because Claude Code can re-run a request on another model without failing
- stopped the weekly configuration and documentation refresh from recording a changelog entry in the repositories it refreshes: AutoBump releases any repository with a pending entry, so a refresh that changed no code still ended in a release; the refresh now holds no changelog grant and no shell, stages only the files it maintains, and its pull request says that the missing entry is on purpose

### Security

- named every secret that the compliance audit, default-branch audit, release reconcile, auto-merge marker and refresh workflows read, one line per owner in `GH_TOKEN`, instead of looking it up by a name computed from the matrix: GitHub cannot tell which secret such a name needs, so it handed each of those runners every secret of the repository; the tokens are tried in the same order as before, and an owner without a line now gets no token, so its run fails instead of falling back to a weaker one

## [0.15.0] - 2026-12-23

### Added

- added `.github/CODEOWNERS` naming `@rios0rios0` the code owner of every path, so the code-owner review the default branch requires needs the owner's approval
- added an audit-only CODEOWNERS check for public repositories of our own: `GET /repos/{owner}/{repo}/codeowners/errors` answering 404 is reported as `codeowners=missing`, a list of errors as `codeowners=invalid` and a failed read as `codeowners=unknown`, the summary counts each state, and no phase ever writes the file
- added immutable releases to the compliance policy: the audit reports `immutable_releases` on every repository of our own, public or private, and phase 3 turns the setting on with `PUT /repos/{owner}/{repo}/immutable-releases`, so a new repository has it before its first release; forks are not checked, as the release flow of a fork is that of its upstream
- added the `id-token: write` and `attestations: write` grants to the CI/CD workflow, so the shared Go binary pipeline attests the build provenance of each release's archives with GitHub artifact attestations, verifiable with `gh attestation verify <archive> --repo rios0rios0/config-automation --signer-workflow rios0rios0/pipelines/.github/workflows/go-binary.yaml`
- added the auto-merge marker, `.github/workflows/auto-merge-marker.yaml` and the `mark-auto-merge` CLI: every 15 minutes, as `rios0rios0-bot`, it turns GitHub's native auto-merge on (`enablePullRequestAutoMerge`, merge commit) for the open pull requests `rios0rios0-bot` opened in `rios0rios0`'s public, non-fork repositories, never for `rios0rios0`'s own, the account that approves, so each merges by itself once its branch rules are met; it never approves, merges or bypasses a rule, marks a pull request only once (one whose auto-merge was ever toggled is left alone), skips private repositories (GitHub Free has no auto-merge there), and stays a dry run until the `AUTO_MERGE_MARKER_ENABLED` repository variable is `true`
- added the CI gate to the `main-protection` ruleset: the audit looks through the last 20 pull requests merged into each public repository of our own, keeps those whose head commit carries a GitHub Actions `gate` check, and phase 4 holds a `required_status_checks` rule pinned to GitHub Actions to exactly the gates the five most recent of them all carried, so one merge that ran the gate starts the requirement and a pull request the auto-merge marker marks waits for its CI; a gate only some of them carried, which a job-level `if:` can skip, is named in the audit summary and never required, a required one they lack is dropped, and checks that cannot be read, or a repository that never merged a pull request, change nothing
- added the daily default-branch audit (`cmd/audit-default-branches`, `.github/workflows/default-branch-audit.yaml`), which reports a commit that reached the default branch of a private repository without a pull request merged into it (`direct_push`) and a pull request merged there by `rios0rios0-bot` (`merged_by_bot`), over a 26-hour window, failing the run on either or on a repository it cannot read, since GitHub Free gives private repositories no branch protection

### Changed

- changed the `main-protection` ruleset to require a code owner's review (`require_code_owner_review` on its `pull_request` rule) on every repository of our own, so with `* @rios0rios0` in `CODEOWNERS` no collaborator or bot can approve a pull request into merging; the audit reports a ruleset without it as `ruleset_code_owner_review=missing` and phase 4 rewrites it by ID, while a fork keeps the rule off, its `CODEOWNERS` being its upstream's
- changed the auto-merge marker to mark a pull request only when its repository default branch requires the `rios0rios0/pipelines` gate check (a required status check context that is `gate` or ends with ` / gate`, read from the default branch ruleset rules), skipping the rest as `gate_not_required`, so approving a marked pull request can no longer merge it with CI red
- changed the Go module `github.com/go-git/go-git/v5` from `v5.19.4` to `v5.19.5`
- changed the Go module `github.com/rios0rios0/gitforge/v4` from `v4.9.3` to `v4.10.0`

### Fixed

- fixed `harden-repos --dry-run`, which discarded every error, skipped a repository whose audit failed without a word and replaced the phase 1 snapshot: it now logs both, saves its audit to its own file and exits 1 when any repository went unread, and phases 2 to 5 exit 1 on an unread repository too, after finishing the rest
- fixed `harden-repos --phase 5`, which ignored `--repo` and re-audited every repository: it now audits and diffs the named repository alone, and names one the phase 1 snapshot does not hold
- fixed every GitHub and SonarQube Cloud call waiting forever on a stalled connection: every CLI's go-github client and the SonarQube Cloud adapter now share one HTTP client with a 60-second overall timeout per request plus dial, TLS-handshake and response-header timeouts, so a stalled call fails and is reported instead of hanging the run until its job times out
- fixed the default-branch audit, which could read no repository: the owners' read-only audit tokens now hold `Contents` and `Pull requests` read, so it reads with them again rather than with `rios0rios0-bot`'s token, which for `rios0rios0` sees only the private repositories the bot collaborates on

## [0.14.0] - 2026-12-16

### Added

- added `DesiredForkActionsAllowlist()` to `harden-repos`, keyed by `owner/name`: a fork in it keeps GitHub Actions on to run a workflow of its own (`rios0rios0/OmniRoute` publishes its image to GHCR), so the audit does not report `actions_enabled` for it and phase 3 skips it as `fork_actions_allowed`, while every other fork still has Actions disabled
- added signing of the refresh commits: when the `SSH_SIGNING_KEY` secret holds the SSH signing key of `rios0rios0-bot`, the refresh leg loads it into an ssh-agent, deletes its file before the batch so the Claude Code phases never find it on disk, turns on SSH commit signing in the global git configuration, and stops the agent afterwards whatever the outcome; without the secret the commits stay unsigned

### Changed

- changed the `main-protection` ruleset that phase 4 of `harden-repos` writes to require approval of the most recent push by someone other than its pusher (`require_last_push_approval`), so a bot that pushes to a pull request is never the approval that merges it; the audit does not check it, so an existing ruleset picks it up the next time phase 4 rewrites that ruleset
- changed the compliance audit to run on each owner's own read-only token, `AUDIT_PERSONAL_TOKEN`, `AUDIT_MEDHUB_TOKEN` or `AUDIT_PREFY_TOKEN`, because its admin-only reads cannot run as `rios0rios0-bot`, which holds the shared automation tokens; while an audit secret is unset, the shared token stands in as before
- changed the documented token of the `rios0rios0` leg to a classic PAT of `rios0rios0-bot` (`repo`, `workflow`), because a fine-grained PAT cannot reach the repositories of a personal account whose user is only a collaborator there, while each organization keeps a fine-grained bot token of 366 days or less
- changed the Go modules `github.com/rios0rios0/gitforge/v4` from `v4.9.2` to `v4.9.3`, `golang.org/x/mod` from `v0.43.0` to `v0.44.0`, `golang.org/x/net` from `v0.63.0` to `v0.65.0` and `golang.org/x/sys` from `v0.50.0` to `v0.51.0`
- changed the Go version from `1.27.4` to `1.27.5`

### Fixed

- fixed the compliance audit and phase 4 of `harden-repos` protecting a hardcoded `main`: classic branch protection, required signatures and the `main-protection` ruleset now follow each repository's default branch, so a fork that keeps its upstream's `master` or a working branch of its own is audited and protected there instead of failing every run on `404 Branch not found`
- fixed the compliance audit reporting every repository as non-compliant on its merge settings when it runs with a read-only `AUDIT_*` token: `GET /repos/{owner}/{repo}` answers `allow_squash_merge`, `allow_merge_commit`, `allow_rebase_merge`, `allow_auto_merge`, `delete_branch_on_merge` and `allow_update_branch` only to a token that can push, so `harden-repos` now reads the settings it leaves out through GraphQL, which answers them to any token that can read the repository
- fixed the compliance audit, the release reconciliation and the refresh dropping every private repository of a user account whose token belongs to someone else, as `rios0rios0-bot`'s does on `rios0rios0`: the listing now adds the repositories the account shares with the token's user (`/user/repos?affiliation=collaborator`) to its public ones and keeps only repositories the account itself holds, so a repository of another owner it merely collaborates on is no longer audited or refreshed as its own, and a token login that differs from the owner only in case lists as that owner
- fixed the refresh commits being attributed to an unrelated GitHub account: `config-bot@users.noreply.github.com` belongs to someone else, so the refresh now commits as `config-automation[bot]` with the noreply address of `rios0rios0-bot`, the account that pushes them
- fixed the refresh writing its changelog entry into `CHANGELOG.md` in a repository whose AutoBump configuration sets `changelog_path`: the entry, the edit grant and the staged path now follow that file, and a declared path that is absolute, leaves the repository, holds a glob character, is reached through a symlink or is not a regular file records no entry

## [0.13.1] - 2026-12-09

### Changed

- changed the Go module `github.com/rios0rios0/gitforge/v4` from `v4.9.1` to `v4.9.2`
- changed the Go modules `github.com/go-git/go-git/v5` from `v5.19.3` to `v5.19.4` and `github.com/pjbgf/sha1cd` from `v0.7.0` to `v0.8.0`
- corrected the per-owner matrix description, the port and command inventories, and the audited-owner scope in `AGENTS.md`, `.github/copilot-instructions.md`, `.github/skills/code-review/SKILL.md`, `README.md` and `CONTRIBUTING.md`

## [0.13.0] - 2026-12-02

### Added

- added the shared ignore rules of `rios0rios0/pipelines` to the weekly refresh: given `--pipelines-dir`, `refresh-docs run` runs the pipelines `make gitignore` generator on each clone before Claude does, with no token in its environment, so the generator alone decides which language fragments a repository gets; the prompt asks Claude to record the change, a changed `.gitignore` opens the PR on its own, a symlinked `.gitignore` is skipped with a warning, and a generator failure records the repository as `gitignore:`. The GitHub workflow clones `pipelines` for every leg, and the Azure Pipelines template checks out the repository resource its new `pipelinesRepository` parameter names, empty by default, which leaves every `.gitignore` alone

### Changed

- changed the Go module `github.com/rios0rios0/gitforge/v4` from `v4.9.0` to `v4.9.1`
- regenerated the shared ignore rules block of `.gitignore` from `rios0rios0/pipelines`, which adds `.ansible/`, `/go-test-selection.txt`, the golangci-lint binary `make lint` installs into `bin/`, and the `.go/` module cache

## [0.12.4] - 2026-11-25

### Changed

- changed the Go modules `github.com/rios0rios0/gitforge/v4` from `v4.4.0` to `v4.9.0` and `golang.org/x/net` from `v0.62.0` to `v0.63.0`
- changed the imports and the module requirement of `go.yaml.in/yaml/v3` to `go.yaml.in/yaml/v4`

## [0.12.3] - 2026-11-18

### Changed

- changed the Go module `github.com/sergi/go-diff` from `v1.4.0` to `v1.4.5`
- updated gitforge from the unreleased commit the Go refresh was built against to its `v4.4.0` release, which carries the same code

## [0.12.2] - 2026-11-16

### Fixed

- matched the current wording of Claude's cybersecurity safeguard refusal ("has safety measures that flagged this message for a cybersecurity topic", with a `real-time-cyber-safeguards` link), so a refused repository is reported as `safeguard_skipped` instead of failing its leg as `claude:` every week

## [0.12.1] - 2026-11-16

### Fixed

- fixed an Azure Pipelines run of the config-and-docs refresh finishing green when one of its organizations could not be listed: discovery now reports `failed_organizations` there too, and the jobs template's new `verify` job fails the run after the reachable organizations are refreshed
- fixed four smaller gaps in the config-and-docs refresh: a token Azure Pipelines left as the literal `$(NAME)` of an undefined variable now stops the run instead of failing every clone, an agent adapter that panics no longer leaves the GitHub Actions stop-commands block open, a symlinked chlog configuration now selects the chlog convention, and an empty GitHub repository is reported as `no_drift` instead of failing `checkout:` every week
- fixed the config-and-docs refresh offering a root `AGENTS.md` for creation, and an `AGENTS.md` beside every dangling import, while the `agents` setting was off

### Security

- denied both Claude Code phases every read under `/proc`, where the parent processes' environments hold the hosting token, and added the 84-character Azure DevOps token to the shapes the secret-shape guard refuses
- stopped the secret-shape guard from passing a credential added to a file the repository's `.gitattributes` marks as binary or routes through a diff driver, by reading the refresh diff as text with no external driver or text conversion
- withheld every variable a configured provider token reads from Claude Code's environment, not only the run's own token, and let each Azure Pipelines leg run with its organization's `credential` instead of always `AZURE_DEVOPS_PAT`

## [0.12.0] - 2026-11-16

### Added

- added `.config-automation.yaml`, the owners the config-and-docs refresh walks with the variables that hold their tokens, and `scripts/install-refresh-tools.sh`, the one place the Claude Code CLI range and the chlog version and checksum are pinned for both CI systems
- added Azure DevOps support to the config-and-docs refresh: `azuredevops` organizations in the configuration file, discovery and pull requests through gitforge, percent-encoded clone and pull-request URLs, an Azure Pipelines presenter that defuses logging commands in repository-controlled output and ends a safeguard-only batch as `SucceededWithIssues`, and the `azure-devops/jobs/refresh-config-and-docs.yaml` jobs template, which a consumer pins by release tag and commit
- added the `agents`, `claude` and `copilot` instruction-file settings to the config-and-docs refresh, defaulted per provider (Copilot files off on Azure DevOps) and overridable from the configuration or a `refresh-docs run` flag; the layout pass removes the files of a disabled kind before the audit, and the prompt, now a template embedded in the binary, drops their rules

### Changed

- changed the config-and-docs refresh to leave disabled and empty repositories out as well as forks and archived ones, and to refuse a single-repository dispatch of any of them
- moved the whole config-and-docs refresh (discovery, the per-repository batch, the prompt audit and refresh, the changelog and secret-shape guards, and the pull requests) from the workflow's inline bash and `scripts/audit-and-refresh.sh` into the `refresh-docs` Go CLI, as `refresh-docs discover` and `refresh-docs run`, so GitHub Actions and Azure Pipelines run one implementation; the workflow now only installs the tools and calls it

### Fixed

- fixed the config-and-docs refresh failing a chlog repository without a `.changes/unreleased/` directory as `stage:`, and reading a `git diff` that failed as drift instead of as an error
- matched Claude's `hit your 5-hour limit` wording as a usage limit, so reaching that cap skips the rest of the batch instead of failing every remaining repository as `claude:`
- pointed the refresh prompt and the code-review skill at `refresh-docs scope` instead of the Python helper it replaced

### Removed

- removed the refresh's activity gate, together with the `stale_after_days` dispatch input, the `unchanged` summary line and the scope manifest's `has_guidance` field, so every run refreshes the whole fleet

### Security

- scoped the config-and-docs refresh's git credential helper to the provider's host, so a redirect can no longer carry the token to another host, and withheld every hosting token variable, not only `GH_TOKEN`, from Claude Code's environment

## [0.11.2] - 2026-11-16

### Changed

- changed `github.com/google/go-github/v75` to `github.com/google/go-github/v93`, which authenticates with its own token option instead of `golang.org/x/oauth2` (no longer a dependency) and sends the token only to the GitHub API
- changed the Go modules `golang.org/x/oauth2` from `v0.37.0` to `v0.38.0` and `golang.org/x/sys` from `v0.49.0` to `v0.50.0`
- changed the Go version from `1.27.3` to `1.27.4`

## [0.11.1] - 2026-11-04

### Changed

- changed the Go module `go.yaml.in/yaml/v3` from `v3.0.5` to `v3.0.6`
- changed the shell-orchestration suites (`test/scripts/`) into an input of the shared Go pipeline (`extra_test_*`), so they run as `tests > test:scripts` in its tests stage, after the security stage and before delivery, instead of as a job of its own that started at once beside the first stage
- changed the weekly release reconciliation to cover the `medhub-life` owner again, whose leg had been paused on 2026-11-03 until the job refused a version at or below the repository's highest tag
- changed the weekly release reconciliation to skip the `medhub-life` owner: the job pushed a tag for every changelog version that had none, however old, and in that organization each such tag push started a delivery run of a release older than the one already running; the `medhub-life` leg of the owner matrix in `.github/workflows/release-reconcile.yaml` is commented out, with the line to restore, until the job refuses any version lower than the highest tag the repository already has

### Fixed

- fixed the config and docs refresh installing Claude Code on Node.js 20, below the Node.js 22 minimum the CLI declares as of `2.1.316`: npm only warned (`EBADENGINE`) and installed it anyway, and the job now sets up Node.js 22
- fixed the config and docs refresh recording a Claude Code usage limit as an ordinary `claude:` failure for every remaining repository when the limit is the org monthly spend cap: the usage-limit check now also matches `monthly spend limit` and the `usage_limit_reached` error code in the JSON the audit prints, so the batch stops at the first hit and lists the rest as `quota_skipped`
- fixed the release reconciliation discarding git's output, which left a failed tag push such as `medhub-life/backend` `4.4.0` and `4.3.0` on 2026-11-02 without a reason in the log: the output of a failed clone, tag fetch, tag creation or push is now printed under the line it explains
- fixed the weekly release reconciliation pushing a tag for a changelog version at or below the repository's highest SemVer tag: each tag push deploys, so in `medhub-life` it re-pushed bumps a later release had superseded every Monday (frontend `0.4.0` after `0.4.1`, backend `2.1.0` and `2.1.1` after `2.1.2`); `scripts/reconcile-repos.sh` now pushes only a version above that tag, compared in SemVer order rather than as text, logs every other gap as `skipped: <version> is below the highest tag <tag>`, no longer counts such a gap toward `fail_on_gap`, and does not scan a repository whose tags it could not fetch

### Security

- extended the refresh's check for credential-shaped text to fine-grained GitHub and Anthropic token shapes, since the agent necessarily holds the Claude Code token, and to the changelog entry staged with the refreshed files
- kept the owner's token out of the config and docs refresh agent's environment and out of the clone it works in: Claude Code now starts without `GH_TOKEN`, and the clone and the push authenticate through a git credential helper that reads it when git asks, rather than through a token in the clone URL, which the clone stored in its `.git/config`
- kept the owner's token out of the release reconciliation's clone URLs and command lines: git now authenticates through a credential helper that answers from `GH_TOKEN`, as the config and docs refresh does, so none of the git output the job prints can carry it
- made a single-repo dispatch of the config and docs refresh refuse a fork or an archived repository, which the scheduled run already left out, so the refresh no longer works on instruction files a fork carries from its upstream

## [0.11.0] - 2026-10-21

### Added

- added an `AGENTS.md` layout step to the weekly refresh: a repository's `CLAUDE.md` moves into `AGENTS.md` (a rename is committed on its own so history follows the file) and becomes the one-line `@AGENTS.md` import, text a `CLAUDE.md` adds beside an existing `AGENTS.md` is appended for the refresh to integrate, and a symlink between the two becomes the import file
- added the `CLAUDE_EFFORT` repository variable for the effort of both refresh phases, defaulting to `high` because Opus 5.5 otherwise runs at `medium` in Claude Code

### Changed

- changed the Go module `golang.org/x/sys` from `v0.48.0` to `v0.49.0`
- changed the Go version from `1.27.1` to `1.27.3`
- changed the unit tests to carry no build tag, so a plain `go test ./...` runs every suite; their first lint also moved two assertions inside HTTP test handlers from `require` to `assert`, since `require` cannot stop a test from the server's goroutine
- changed the weekly refresh to create root `AGENTS.md` instead of `CLAUDE.md`, to keep every `CLAUDE.md` beside an `AGENTS.md` as an import Claude has no grant to edit, to never skip a quiet repository whose layout it just migrated, and to audit and refine `AGENTS.md` against Claude Code's guidance for instruction files
- moved the agent instructions from `CLAUDE.md` to `AGENTS.md`, keeping a `CLAUDE.md` that only imports it
- replaced Uber Dig with a typed composition root in `cmd/harden-repos/container.go`: the commands and adapters are built by explicit constructor calls the compiler checks, and the `go.uber.org/dig` dependency is gone
- rewrote the refresh's scope discovery and `AGENTS.md` layout helpers, with every test of the refresh, in Go: `refresh-docs scope` and `refresh-docs layout` replace the Python scripts, so the repository no longer needs Python

### Fixed

- fixed releases publishing the `harden-repos` binary under the name `autobump`, left over from the workflow template, and pinned its main package now that `cmd/refresh-docs` is a second one
- fixed the refresh phase lacking `Grep` and `Glob`, which the default Linux tool set omits, by listing its tools explicitly
- fixed the refresh treating Claude's weekly usage limit as an ordinary failure: like the monthly cap, it now skips the rest of the batch instead of running every remaining repository into the same limit

### Security

- stopped the GitHub runner from acting on workflow commands in Claude's output during the refresh: text Claude echoes from a repository, such as a path the layout skipped, can no longer add annotations, mask log text, or fail the batch, because `::stop-commands::` suspends command processing while Claude runs
- stopped the refresh phase from loading the target repository's settings, hooks, and MCP servers, which ran with the workflow's tokens in their environment; it now runs isolated and with `--permission-mode dontAsk`, like the audit

## [0.10.0] - 2026-10-07

### Added

- added a read-only prompt audit before each configuration refresh and verified its findings within the existing edit scope
- expanded scheduled refreshes to existing nested agent instructions, scoped rules, skills and references, agents, custom commands, README, and CONTRIBUTING through a shared file manifest

### Changed

- changed `.gitignore` to carry the block `make gitignore` generates from the shared pipeline, so the reports `make sast` writes under `reports/`, the CodeQL database a failed scan leaves behind and the other files the pipeline writes into the working tree are ignored instead of waiting to be committed
- selected Claude Opus 5.5 for both refresh phases through the `CLAUDE_MODEL` repository variable

## [0.9.3] - 2026-09-14

### Changed

- refreshed `.github/copilot-instructions.md` to document the weekly refresh workflow's `stale_after_days` activity gate, the `unchanged` skip and batch-summary footer, and the added `stale_after_days` `workflow_dispatch` input

## [0.9.2] - 2026-09-09

### Changed

- changed the Go module dependencies to their latest versions

## [0.9.1] - 2026-09-08

### Changed

- re-wrapped the approved secret-hygiene wording of the refresh prompt (and this repository's own `code-review` skill) to the files' ~90-column width without changing a word, told the refresh to re-wrap an older single-line copy only when it edits the file anyway, and taught it that the `chlog ai setup` block in `CLAUDE.md` and `.github/copilot-instructions.md` is generated and must show both `chlog new` examples as `--body '<past-tense description>'` plus the line that writes an apostrophe inside the single-quoted body as `'\''` — past tense because that is the changelog convention, single quotes because a body carries backticks that a double-quoted shell argument would command-substitute — replacing the `<imperative description>` placeholder; every other `chlog new` example in the maintained files uses the same single quotes
- refreshed `.github/skills/code-review/SKILL.md` to say a SHA bump lands across all four scheduled workflows, add the Sonar analysis policy invariant to the review checklist, and quote the `--sonar-policy --dry-run` command

### Fixed

- stopped the weekly refresh from typing changelog fragments by hand: a chlog repository now grants the `claude` invocation `Bash(chlog new:*)` instead of write access to `.changes/unreleased/`, the leg installs a pinned, checksum-verified `chlog` release, the prompt tells Claude to run `chlog new`, and the post-refresh guard rejects a fragment whose nanosecond filename and `time` disagree or whose `time` is in the future — the 2026-09-07 review pass found 47 hand-written fragments on `main` across 35 repositories, with round nanoseconds, future dates and siblings one nanosecond apart, which `chlog batch` would have ordered wrongly

## [0.9.0] - 2026-09-07

### Added

- added a `--sonar-policy` mode and a daily `Sonar Analysis Policy` workflow that apply the fleet SonarQube Cloud analysis policy to every project of the `rios0rios0` organization: they add the `sonar.issue.ignore.multicriteria` pair for `githubactions:S7637` on `**/*.y*ml`, accept the still-open issues of that rule, and mark its `TO_REVIEW` hotspots reviewed/safe — the `uses: rios0rios0/pipelines/...@main` references are first-party and float on `@main` by design, and under SonarQube Cloud automatic analysis the exclusion cannot be committed to the analyzed repository because `.sonarcloud.properties` supports no issue-exclusion key
- added a compliance rule requiring forks to keep GitHub Actions disabled: a fork carries the workflows of its upstream verbatim and nothing in this account needs a fork to run any, so phase 1 now reads the repository-level switch from `GET /repos/{owner}/{repo}/actions/permissions` (covered by the audit PAT via `Administration: read`), reports a fork whose switch is on as `actions_enabled=true(want false)` — or `actions_enabled=unknown` when it could not be read, mirroring `dependabot_alerts` — and phase 3 turns it off on forks only through `SecuritySettingsRepository.DisableActions`, which `--dry-run` shows as `actions_disabled`; repositories of our own are never checked, the audit table gained an `ACTIONS` column, and the phase 5 report diffs `actions_enabled`
- added a secret-shape guard to `config-and-docs-refresh.yaml`: after drift detection it reads the added lines of the drifted in-scope files and skips the repository with `secret-shape:` when one carries a credential shape — the hyphenated Slack bot-token prefix, a PEM private-key banner, a completed GitHub or AWS prefix, or a JWT-shaped string. The prompt rule alone depends on the model complying, and the cost of a lapse is a finding that only a `.gitleaksignore` fingerprint can clear, which this job is granted no tool to write. It reads added lines only, so the fleet's older skills — which still carry the old wording — do not fail runs that never touched them. The guard is wired to fail closed: the diff is captured before it is searched, so one that cannot be read rejects the repository instead of passing it silently, and the match never uses `grep -q`, whose exit on the first hit would hand the check the upstream SIGPIPE status under `pipefail` and skip it without a word

### Fixed

- fixed the weekly configuration and documentation refresh going red when Claude's safeguards refuse a repository: the refusal is deterministic for that one repository and says nothing about the rest of the batch, and the leg has nothing to retry and nothing it can fix, so it is now reported on its own `safeguard_skipped` summary line and as a `::warning::` annotation instead of being counted in `failed` — the 2026-08-31 run failed on `intelligencer-door` for exactly this; every other failure kind still fails the leg
- stopped the weekly config-and-docs refresh from writing a gitleaks finding into every repository it touches. The code-review skill it generates warns against credential-shaped fixtures, and until now nothing told it how to phrase that warning, so it spelled the vendor prefixes out — including the hyphenated Slack bot-token prefix, which the GitLab-customised rule set the shared `sast:gitleaks` stage runs matches on its own with no body check. 39 repositories carry that sentence today and each one fails the stage the moment it adopts a language pipeline, because the scan on `main` walks the whole history reachable from `HEAD`. `scripts/refresh_config_and_docs_prompt.md` now forbids credential-shaped literals in every file the refresh writes, fixes one approved wording for that bullet whose prefixes stop short of what the rules match, and treats an existing shape-quoting bullet as drift to be replaced; this repository's own `.github/skills/code-review/SKILL.md` was aligned to that wording

## [0.8.2] - 2026-09-02

### Changed

- changed the Go version to `1.27.1` and updated all module dependencies
- refreshed `.github/copilot-instructions.md` and `.github/skills/code-review/SKILL.md` to describe the ruleset compliance check as four-part (`Ruleset.IsCompliant`: name match, `non_fast_forward`, `allowed_merge_methods` equal to `DesiredAllowedMergeMethods()`, and `refs/heads/main`) instead of the stale three-part check, and documented the two-layer merge shape and the phase-4 create-vs-update-by-ID rule the `0.8.0` `allowed_merge_methods` policy introduced
- stopped the weekly configuration and documentation refresh from re-examining a repository whose code has not moved. 47 of the fleet's 76 repositories opened a pull request on 2026-08-31 — 62%, one week after the same job had refreshed them — because the prompt's "only if meaningfully drifted" bar is a judgement the model re-makes from scratch every run: `rios0rios0/srt` yielded two entries on 2026-08-31 and none on 2026-09-01 against an unchanged `main`. The refresh now reads, after the clone and before the ~3-minute `claude` call, the date of the last commit that touched anything outside its own output (`CLAUDE.md`, `.github/copilot-instructions.md`, `.github/skills/code-review/SKILL.md`, `.changes/`, `CHANGELOG.md`) and skips the repository when that is older than `stale_after_days`, default 8. The signal is read with `--first-parent`, without which pathspec history simplification reports a long-lived branch's authoring date instead of its merge date and skips that repository on every run thereafter; a repository carrying none of the in-scope files is never skipped, since "quiet" only means "up to date" once the job has produced something there; and `stale_after_days` reaches the step raw and is defaulted in bash, because GitHub's `||` treats the numeric `0` as falsy and would have made the documented `0` escape hatch inoperative — one day past the weekly cadence. Excluding the refresh's own output is the whole design: the default branch's HEAD date is self-defeating, because merging a refresh pull request moves `main` and makes every repository the job touched look busy the following week, which is the loop the gate exists to break. Skipped repositories are reported on an `unchanged` summary line, a single-repo `workflow_dispatch` run is never skipped, and `stale_after_days: 0` restores the old behaviour

### Fixed

- stopped the weekly configuration and documentation refresh from hand-editing a generated `CHANGELOG.md`. Every target repository uses [chlog](https://github.com/luizjhonata/chlog), where `CHANGELOG.md` is compiled from the fragments under `.changes/unreleased/` — so an entry written straight into it is discarded by the next `chlog batch`, and it puts back on that one file exactly the rebase conflicts the fragments exist to prevent. The 2026-08-31 run did that to 46 repositories at once, because the prompt told Claude to edit the changelog and the tool grant let it. The refresh now decides the convention per repository — `chlog`, `changelog`, or `none` — using the same predicate as the `pipelines` basic-checks gate and AutoBump's `DetectChlog` (`.chlog.yaml`, `.chlog.yml`, or a `.changes/unreleased/` directory), appends the matching half of the prompt's new `Recording the change` section to that repository's prompt, and grants only the tool that convention needs: `Edit(/.changes/unreleased/**)`, `Edit(/CHANGELOG.md)`, or nothing. Withholding the grant is what makes the wrong target impossible rather than merely discouraged; a post-refresh guard additionally reverts any `CHANGELOG.md` or existing-fragment change in a chlog repository — recording a `changelog-guard:` failure and skipping the repository when a restore itself fails, rather than letting it open a PR carrying the very edit the guard exists to prevent — and rejects a new fragment missing a `kind:`, `body:`, or `time:` line with a `fragment:` failure. Every grant is now spelled `Edit(...)` as well, because the CLI matches file permissions on `Edit` rules alone — the four `Write(...)` entries the allowlist carried had never granted anything

## [0.8.1] - 2026-08-28

### Changed

- changed the Claude workflows to call the reusable workflows in `rios0rios0/pipelines` instead of `rios0rios0/.github`, which is where every other reusable workflow and composite action already lives, and renamed them to `claude-review.yaml` and `claude-mention.yaml`, matching the `reusable-claude-review.yaml` / `reusable-claude-mention.yaml` definitions they call

### Fixed

- restored the `.changes/unreleased/` directory with a `.gitkeep`, so the release tooling keeps recognising this project as [chlog](https://github.com/luizjhonata/chlog)-based after a release consumes the last fragment. Git tracks files rather than directories, so the bump commit that removed the final fragment removed the directory too, and the next run read the empty `[Unreleased]` section as "nothing to release"
- restored the `id-token: write` permission on both Claude workflow callers. Without it the caller grants less than the reusable workflow declares, which GitHub rejects before the job starts -- runs ended in `startup_failure`. The action needs the scope because `setupGitHubToken()` exchanges a GitHub OIDC token for the GitHub App token it posts with, unless a `github_token` is passed explicitly.

### Removed

- removed the unused `id-token: write` permission from the Claude workflow callers, and changed `claude-review.yaml`'s display name to `Claude Review` so it matches its file name and its `Claude Mention` sibling. `anthropics/claude-code-action` needs `id-token: write` only for workload identity federation or the Bedrock / Vertex / Foundry OIDC paths; these authenticate with `claude_code_oauth_token`, so the scope allowed minting OIDC tokens for any audience without ever being used.

## [0.8.0] - 2026-08-26

### Added

- added `.github/skills/code-review/SKILL.md` to the weekly config-and-docs refresh scope, so the tailored GitHub Copilot code-review skill is reviewed against the code and updated alongside `CLAUDE.md` and `.github/copilot-instructions.md`
- added a tailored `code-review` skill under `.github/skills/` so GitHub Copilot reviews changes against the [rios0rios0/guide](https://github.com/rios0rios0/guide/wiki) standards and this repository's own load-bearing invariants

### Changed

- bumped `github.com/google/go-github` from `v66` to `v75`. The ruleset API was reshaped across those majors: `github.Ruleset` became `github.RepositoryRuleset`, its `Rules` slice became the typed `RepositoryRulesetRules` struct, and `Target`/`Enforcement`/`ActorType`/`BypassMode` became named string types. The bump was required because `PullRequestRuleParameters` only gained `AllowedMergeMethods` after `v66`, and that field is what pins `main` to merge commits.
- changed the changelog to [chlog](https://github.com/luizjhonata/chlog) fragments: a change now writes its own YAML file under `.changes/unreleased/` through `chlog new --kind <Kind> --body "..."`, and `CHANGELOG.md` is GENERATED from them at release time by `chlog batch auto && chlog merge`. That is the one thing a single shared file cannot do — two branches each adding an entry no longer touch the same lines, so a rebase that used to conflict on `CHANGELOG.md` now conflicts on nothing. The `[Unreleased]` section was empty, so nothing had to be carried across. AutoBump already reads the fragments directly, so the release flow is unchanged.
- changed the Go module dependencies to their latest versions
- closed the fast-forward merge path on `main` and made the rebase-update button part of the policy. `allow_rebase_merge` stays on repo-wide because it is the only toggle that surfaces GitHub's "Update with rebase" control — but it also surfaces "Rebase and merge", which lands a pull request without the merge commit. The fast-forward is now blocked one level down: the `main-protection` ruleset carries a `pull_request` rule whose `allowed_merge_methods` is pinned to `merge` alone, so `main` accepts merge commits and nothing else while the update button survives. A ruleset can only narrow what the repository already allows, so the repo settings and the ruleset are two halves of one decision. The policy also now enforces `allow_update_branch` ("Always suggest updating pull request branches"), which was previously unmanaged and off on 58 of 61 repos: without it the "Update branch" control only appears when branch protection requires the branch be up to date before merging, which this policy does not require. The audit reports both as `allow_update_branch=` and `ruleset_allowed_merge_methods=`, and the phase 1 table gained `UPD-BR` and `MERGE-M` columns — the latter sitting next to `NO-FP` precisely because the two are easy to confuse: `non_fast_forward` blocks FORCE PUSHES and says nothing about how pull requests land.

### Fixed

- fixed a repository with an unprotected default branch being dropped from every phase. `go-github` collapses the `404 Branch not protected` response into its `ErrBranchNotProtected` sentinel — a plain `errors.New` that carries neither the status code nor the API's own wording — so `FindProtectionByBranch` matched neither `isStatusCode(err, 404)` nor the literal `"Branch not protected"` string, and the error escaped as a hard `AuditError`. Because phases 2-4 consult the audit rather than the live API, a repo in that state was silently skipped by settings, security, and protection alike: `rios0rios0/ccswitch` sat completely unhardened while the audit reported only `audit_error`. The check now tests the sentinel with `errors.Is` first. This predates the `v75` bump; the sentinel exists in `v66` too.
- fixed phase 4 failing with `422 Name must be unique` on every repo that already had a `main-protection` ruleset. `applyRuleset` only ever POSTed a new ruleset, which was correct while a non-compliant ruleset almost always meant no ruleset existed. Pinning `allowed_merge_methods` changed that: every existing ruleset became non-compliant because it predates the `pull_request` rule, so the common case is now "exists but drifted" and GitHub rejects a POST whose name is taken. `BranchProtectionsRepository` gained `UpdateRuleset`, and `applyRuleset` now rewrites the ruleset by the ID the audit already carries, creating only when there is genuinely nothing there. Applied against the fleet this was the difference between 0 and 70 rulesets updated.
- fixed the `main` pipeline, which every repository's `sast:gitleaks` job had been failing since the code-review skill landed: the skill's own security bullet listed credential prefixes verbatim to warn against writing them, and the scanner's second pass matches those prefixes on their own, so the warning tripped the rule it was describing. The bullet now names the vendors instead, and the commit that carried the original wording is allowlisted by fingerprint in `.gitleaksignore`, because the scan walks the whole history reachable from `HEAD` and no edit at the tip can clear a past commit. No credential was ever committed.

## [0.7.1] - 2026-08-25

### Changed

- changed the compliance policy to turn `allow_squash_merge` off fleet-wide, so `allow_merge_commit` + `allow_rebase_merge` on and squash off now spell a semi-linear history on every audited repository: a pull request is rebased onto its base with *Update with rebase* and then landed with a merge commit, leaving `main` with one merge commit per pull request over an otherwise linear ancestry — GitHub offers no single "semi-linear merge" option the way Azure DevOps does, so the policy removes the buttons that break the shape rather than selecting one

### Fixed

- fixed every scheduled workflow targeting the `medhub-tech` organization, which was renamed to `medhub-life` and now returns `404` on every API call: the daily compliance audit, the weekly config-and-docs refresh and the weekly release reconciliation each had a dead matrix leg, and because the CLI treats a listing failure for any owner as fatal that leg failed on every run while the other owners passed — the `MEDHUB_ACCESS_TOKEN` secret name is unchanged, only the owner it addresses

## [0.7.0] - 2026-08-24

### Added

- added a terminal `verify` job to `config-and-docs-refresh` that fails the run when any owner could not be enumerated, so tolerating a broken owner never passes as a fully green fleet refresh
- added per-owner secrets `MEDHUB_ACCESS_TOKEN` and `PREFY_ACCESS_TOKEN`, documented in `README.md` alongside the 366-day lifetime limit both organizations enforce

### Changed

- changed `config-and-docs-refresh` to enumerate each owner separately and continue past an unreachable one, so the reachable owners are still refreshed, and to batch repositories within an owner so every matrix leg carries exactly one credential
- changed all three scheduled workflows to fan out into one job per owner via `strategy.matrix.owner` with `fail-fast: false`, each job setting `HARDEN_OWNER` to its own owner and authenticating with that owner's own fine-grained PAT
- changed the compliance audit's artifact name to include the owner, since one artifact name per run collided once the job fanned out
- changed the credentials to one PAT per owner shared by all three workflows — `PERSONAL_ACCESS_TOKEN`, `MEDHUB_ACCESS_TOKEN` and `PREFY_ACCESS_TOKEN`, the same names `autobump-automation` and `autoupdate-automation` use — replacing the separate audit and refresh tokens, so each owner needs exactly one token for the whole automation fleet instead of one per privilege tier
- changed the Go module dependencies to their latest versions
- changed the Go version to `1.27.0` and updated all module dependencies

### Fixed

- fixed every scheduled workflow aborting before it reached `prefy`: a fine-grained PAT is bound to a single resource owner, so the shared token was rejected by `medhub-tech` with `403 ... forbids access via a fine-grained personal access tokens if the token's lifetime is greater than 366 days`, and because the CLI treats a listing failure for any owner as fatal, the run died on the second owner and never attempted the third — the daily audit, the weekly config/docs refresh and the weekly release reconciliation all failed this way
- fixed the daily audit reporting an authentication error where it used to report compliance drift, by auditing each owner in its own job so one owner's rejected grant no longer masks the others' results

## [0.6.1] - 2026-08-17

### Changed

- changed the Go module dependencies to their latest versions

## [0.6.0] - 2026-08-15

### Added

- added `Repository.QualifiedName()`, the `owner/name` slug used by the audit table, the non-compliance report, and the phase 5 diff, since repository names are only unique within a single owner
- added multi-owner support to `harden-repos`: `HARDEN_OWNER` is now a comma-separated list that every phase walks in order, with whitespace trimmed, blank entries dropped, and duplicates collapsed
- added the `medhub-tech` and `prefy` organizations to the maintenance scope, so the daily compliance audit, the weekly config-and-docs refresh, and the weekly release reconciliation now cover them alongside `rios0rios0`
- added the `owner` field to every `--list-json` entry, so the refresh matrix and the release-reconcile script clone the right organization instead of assuming one

### Changed

- changed `workflow_dispatch`'s `repo` input on the config-and-docs refresh and release reconciliation workflows to accept `owner/name`; a bare name still resolves against the first configured owner
- changed the Go version to `1.26.6` and updated all module dependencies

### Fixed

- fixed the phase 5 compliance report matching repositories by bare name, which made two owners sharing a repository name diff against each other — reporting drift on a fleet that had not changed, and attributing one owner's changes to the other's repository

## [0.5.1] - 2026-07-22

### Changed

- refreshed `CLAUDE.md` and `.github/copilot-instructions.md` to correct the Actions-pins convention, which still described bare-tag pins (`actions/checkout@v6`) even though the workflows have been pinned to full commit SHAs with `# vX.Y.Z` comments since `0.3.8`

## [0.5.0] - 2026-07-16

### Added

- added a weekly **release reconciliation** workflow (`.github/workflows/release-reconcile.yaml` + `scripts/reconcile-repos.sh`) that diffs every `rios0rios0` repo's released `CHANGELOG.md` versions against its git tags and re-pushes any missing tag at its bump commit, re-triggering the [`pipelines`](https://github.com/rios0rios0/pipelines) tag-push delivery path so a bump whose `main` run failed the quality gate ("bumped but never released") is recovered automatically. Gap detection is delegated to the single-sourced pipelines primitive `global/scripts/shared/reconcile-releases.sh` (cloned at run time rather than vendored); the job enumerates repos via `harden-repos --list-json`, pushes recovery tags with the `CLAUDE_MD_REFRESH_TOKEN` PAT (a `GITHUB_TOKEN`-pushed tag would not re-trigger delivery), and writes a consolidated `$GITHUB_STEP_SUMMARY`. Supports `workflow_dispatch` with `repo`, `dry_run`, and `fail_on_gap` inputs; runs Mondays 08:00 UTC after the compliance audit and config/docs refresh

## [0.4.0] - 2026-07-14

### Added

- added a `claude-safeguard:` failure reason so a repository refused by Claude's safeguards is distinguishable in the batch summary from a quota exhaustion or a transient API error
- added a `processed (n/total)` line to the batch summary, and listed `failed` entries one per line so multiple failures stay readable

### Fixed

- fixed `git checkout -B` aborting the batch on failure instead of being recorded against the offending repository, matching every other `git` and `gh` call in the loop
- fixed the `monthly usage limit` short-circuit and its `quota_skipped` reporting, which were unreachable for the same reason and had therefore never run
- fixed the config-and-docs refresh workflow aborting an entire matrix leg when the Claude Code CLI failed on a single repository: the step runs under `set -euo pipefail`, so with `pipefail` the `claude | tee` pipeline returned `claude`'s exit code and `errexit` killed the leg before the next line could read `PIPESTATUS[0]`. A cybersecurity-safeguard refusal on the 7th of 10 repositories stranded the remaining 3 and skipped the batch summary. The pipeline is now wrapped in `set +e` / `set -e`, so a failure is attributed to the offending repository and the loop continues.

## [0.3.9] - 2026-07-13

### Fixed

- fixed the scheduled audit and refresh workflows failing every run since `0.3.8` with `go.mod requires go >= 1.26.5 (running go 1.26.4; GOTOOLCHAIN=local)`, by deriving the toolchain from `go-version-file: 'go.mod'` instead of the hardcoded `go-version: '1.26'` that resolved to whatever patch release the runner had cached

## [0.3.8] - 2026-07-10

### Changed

- changed the Go version to `1.26.5` and updated all module dependencies

### Security

- pinned all step-level GitHub Actions to full commit SHAs in the automation workflows
- replaced `secrets: inherit` with an explicit `CLAUDE_CODE_OAUTH_TOKEN` secret in the Claude workflow callers, following the least-privilege principle

## [0.3.7] - 2026-06-09

### Changed

- changed the Go module dependencies to their latest versions

## [0.3.6] - 2026-06-03

### Changed

- changed the Go version to `1.26.4` and updated all module dependencies
- refreshed `CLAUDE.md` and `.github/copilot-instructions.md` to attribute `FindRulesetByName` to the `BranchProtectionsRepository` port instead of `Repository`, matching the actual interface

## [0.3.5] - 2026-05-29

### Changed

- changed the `.github/workflows/config-and-docs-refresh.yaml` workflow to invoke the Claude Code CLI with `claude-opus-4-8` instead of `claude-opus-4-6` for the weekly configuration and documentation refresh

## [0.3.4] - 2026-05-25

### Changed

- refreshed `CLAUDE.md` and `.github/copilot-instructions.md` to update the `actions/setup-node` pin from `@v4` to `@v6`, matching the actual workflow

## [0.3.3] - 2026-05-22

### Changed

- changed the Go module dependencies to their latest versions

## [0.3.2] - 2026-05-19

### Changed

- refreshed `.github/copilot-instructions.md` to remove the non-functional `make run ARGS='...'` example (the Makefile's `run` target does not interpolate `$(ARGS)`)
- renamed the git committer identity used by the refresh workflow from `rios0rios0-bot` to `config-bot` so the bot identity reflects this project's scope rather than the org

### Fixed

- fixed the per-repo "PR already exists" check in `.github/workflows/config-and-docs-refresh.yaml` to filter by `--state open`; `gh pr view <branch>` previously matched merged/closed PRs as well, so once a refresh PR was merged the next run logged `prs_updated` and skipped `gh pr create`, leaving the new force-pushed commit stranded on a branch with no open PR (observed on `rios0rios0/guide` where PR #55 was merged and the 2026-05-04 run force-pushed `f3ae5d3` without opening a new PR)
- wrapped the new `gh pr list` call in `.github/workflows/config-and-docs-refresh.yaml` in an `if !` conditional so a transient `gh` failure (auth, network, permissions) is captured as `failed+=("pr-list: ${target_repo}")` and the per-repo cleanup runs, instead of `set -euo pipefail` aborting the whole batch mid-loop on a bare command substitution

## [0.3.1] - 2026-05-08

### Changed

- bumped the Go directive in `go.mod` from `1.26.2` to `1.26.3` and updated the indirect dependency `golang.org/x/sys` from `v0.43.0` to `v0.44.0`

## [0.3.0] - 2026-04-28

### Added

- added `max_turns` `workflow_dispatch` input to `.github/workflows/config-and-docs-refresh.yaml` (default `50`, was hard-coded `30`) so the per-repo `claude --max-turns` cap can be raised at queue time when a legitimately complex repo trips the safety limit; observed in run `25008617829` where `rios0rios0/gitforge` exited with `Error: Reached max turns (30)` after processing the 9 simpler repos in its batch
- added `quota_skipped` tracking and a fail-fast skip path to the per-batch refresh loop: when `claude` fails and its captured output contains `monthly usage limit`, the loop sets a flag that short-circuits every remaining repo (printing them as `(SKIPPED: monthly Claude usage limit hit earlier in batch)` and adding them to a new `quota_skipped` summary line) instead of re-invoking `claude` for ~3 minutes per repo against the same exhausted quota; the first quota-hitting repo is recorded as `claude-quota: <repo>` in `failed` so the overall batch still exits non-zero

### Changed

- raised the default `max_parallel` for the refresh matrix from `1` to `2` so the weekly run finishes in roughly half the wall-clock; the per-batch sequential drip still keeps the steady-state Anthropic request rate well inside the per-minute budget
- refreshed `.github/copilot-instructions.md` to replace the non-existent `ComplianceIssue` entity with the actual types (`SecuritySettings`, `BranchProtection`, `Ruleset`) and added the missing `claude-code-review.yaml` and `claude.yaml` workflows to the tree diagram
- renamed `.github/workflows/ai-docs-refresh.yaml` to `.github/workflows/config-and-docs-refresh.yaml`, `scripts/refresh_ai_docs_prompt.md` to `scripts/refresh_config_and_docs_prompt.md`, the stable PR branch from `chore/ai-docs-refresh` to `chore/config-and-docs-refresh`, and the concurrency group to `config-and-docs-refresh` so the workflow's name reflects its broader scope (configuration + documentation); today the in-scope set is still `CLAUDE.md` and `.github/copilot-instructions.md`, and the rename leaves room for future targets like diagrams or additional config files without renaming again
- updated the per-repo commit message and PR title produced by the refresh workflow from `chore(ai-docs): refreshed AI assistant guidance` to `chore(refresh): refreshed configuration and documentation` to match the broadened scope

### Fixed

- fixed the per-batch refresh loop in `.github/workflows/config-and-docs-refresh.yaml` (formerly `ai-docs-refresh.yaml`) to redirect `</dev/null` into the `claude -p` invocation; without it `claude` inherited the outer `while read` loop's stdin (the `jq` pipe), drained the rest of the batch's repo list after the first iteration, and silently exited with a misleading per-batch summary — observed in run `24982782411` where every batch processed only `[1/N]` repos before reporting success

## [0.2.1] - 2026-04-25

### Changed

- renamed the repository from `fleet-maintenance` to `config-automation` and updated the Go module path from `github.com/rios0rios0/fleet-maintenance` to `github.com/rios0rios0/config-automation`; all internal imports, `README.md`, `CONTRIBUTING.md`, `.github/copilot-instructions.md`, and the `ai-docs-refresh.yaml` workflow were updated in lockstep

## [0.2.0] - 2026-04-24

### Added

- added `.github/workflows/claude-code-review.yaml`, the PR-opened/synchronize/reopen wrapper that calls the reusable `rios0rios0/.github/.github/workflows/claude-code-review.yaml@main` workflow with `secrets: inherit` so every new PR on this repo gets an automated Claude Code review
- added `.github/workflows/claude.yaml`, the issue/PR-comment wrapper that calls the reusable `rios0rios0/.github/.github/workflows/claude.yaml@main` workflow with `secrets: inherit` so `@claude` mentions on issues, PR comments, and PR reviews trigger the Claude Code assistant (gated to `OWNER`/`MEMBER`/`COLLABORATOR` by the reusable workflow)
- added `batch_size` and `max_parallel` `workflow_dispatch` inputs so the matrix shape can be retuned per-run without editing the workflow; defaults preserve the previous serial rate-limit behavior
- added a per-batch summary footer (`no_drift / prs_created / prs_updated / failed`) and a `--max-turns 30` safety cap on each `claude` invocation so a stuck reasoning loop cannot exhaust the job-timeout budget

### Changed

- changed `.github/workflows/ai-docs-refresh.yaml` to a batched-matrix shape: the `discover` job now chunks the sorted `harden-repos --list-json` output into groups of `batch_size` repos (default `10`) and the `refresh` job runs one leg per batch (`max_parallel: 1` by default) that installs `@anthropic-ai/claude-code` via `npm` and loops through its batch sequentially, replacing the former one-job-per-repo matrix that relied on `anthropics/claude-code-action@v1`
- changed the Actions-pins note in `CLAUDE.md` and `.github/copilot-instructions.md` to drop `anthropics/claude-code-action@v1` and add `actions/setup-node@v4` now that the workflow installs the Claude Code CLI directly via `npm`

### Fixed

- changed the drift-detection step in `.github/workflows/ai-docs-refresh.yaml` to build a `drift_paths` list of existing AI-doc files and treat "no AI-doc files present" as no drift, preventing `git diff` from being invoked with a pathspec that doesn't exist in the repo
- changed the per-batch `run` script in `.github/workflows/ai-docs-refresh.yaml` from `set -uo pipefail` to `set -euo pipefail` so a failing `cat`, `jq`, or similar unchecked command aborts the batch instead of emitting misleading per-repo failures
- fixed `GoGithubBranchProtectionsRepository.FindRulesetByName` to translate `403 Upgrade to GitHub Pro` responses into `repositories.ErrRulesetNotFound` so the daily compliance audit no longer errors on every private repo on GitHub Free — mirrors the existing 403/upgrade-required handling in `FindProtectionByBranch` and lets `AuditResult.ComputeIssues` apply its private-repo carve-out
- fixed the `discover` job in `.github/workflows/ai-docs-refresh.yaml` to validate `inputs.batch_size` before passing it to `jq`, falling back to `10` when the value is not a positive integer so a malformed `workflow_dispatch` input can no longer crash the matrix build
- fixed the tool-allowlist description in `CLAUDE.md` to spell out the fully-scoped `Write(/CLAUDE.md),Write(/.github/copilot-instructions.md),Write(/CHANGELOG.md)` entries instead of the `Write(...)` shorthand, matching the actual CLI args passed to `claude -p`

### Removed

- removed the unused `id-token: write` permission from the `refresh` job in `.github/workflows/ai-docs-refresh.yaml` since the workflow authenticates via a PAT and the Claude Code OAuth token rather than OIDC

## [0.1.1] - 2026-04-22

### Changed

- changed the Go version to `1.26.2` and updated all module dependencies
- converted `entities.DesiredRepoSettings` and `entities.DesiredWikiAllowlist` from package-level variables to functions, keeping the compliance policy immutable from call sites
- renamed the `repositories.RepositoriesRepository` port to `repositories.Repository` to remove the package-name stutter flagged by `revive`

### Fixed

- fixed all `golangci-lint` findings surfaced by CI on the `0.1.0` bump PR: `forbidigo` (table output now uses `fmt.Fprintf(os.Stdout, ...)` instead of `fmt.Print*`), `goconst` (extracted `SecurityStateEnabled`/`SecurityStateDisabled`/`SecurityStateUnknown`), `mnd` (named phase constants `phaseAudit`, `phaseApplyRepo`, `phaseApplySecurity`, `phaseApplyProtection`, `phaseReport`, `exitUsageError`, `secretColumnWidth`, `tableWidth`, `githubListPerPage`), `govet` shadow (renamed inner `err` shadows), `nilnil` (replaced `return nil, nil` with a new `repositories.ErrRulesetNotFound` sentinel handled by `AuditRepositoriesCommand`), `gocognit`/`nestif` (extracted per-concern helpers in `ApplyBranchProtectionCommand`, `ApplySecuritySettingsCommand`, `AuditResult.ComputeIssues`, `mapRulesetToEntity`, `printAuditTable`, and `diffAudits`), and `funlen` (split `diffAudits` into `diffRepoSettings`, `diffSecurity`, `diffBranchProtection`, `diffRuleset`)

## [0.1.0] - 2026-04-21

### Added

- added `.github/copilot-instructions.md`, the AI-assistant context file summarizing the project's architecture, Clean Architecture invariants, build/test/lint commands, environment variables, and policy-change workflow so Copilot / Cursor / Claude Code have consistent grounding without reloading the whole codebase
- added `.github/workflows/ai-docs-refresh.yaml`, the weekly matrix workflow that runs `anthropics/claude-code-action@v1` against every non-fork non-archived `rios0rios0` repo to refresh `CLAUDE.md` and `.github/copilot-instructions.md` and opens a drift PR on `chore/ai-docs-refresh` (migrated from `rios0rios0/.github`)
- added `.github/workflows/repo-compliance-audit.yaml`, the daily scheduled workflow that runs the Go `harden-repos` CLI with `--phase 1 --fail-on-noncompliant` and fails CI when any `rios0rios0` repo drifts from the compliance policy (originally migrated from `rios0rios0/.github` as a Python script, then ported to Go)
- added `.golangci.yaml`, `.gitignore`, and `go.mod` (Go 1.26) with the team-standard linter baseline
- added `cmd/harden-repos/`, a Go CLI following Clean Architecture that enforces repo settings, Dependabot, secret scanning, branch protection, and the `main-protection` ruleset across every `rios0rios0` GitHub repository — supports phases 1-5, `--list-json`, `--dry-run`, `--repo` filter, and `--fail-on-noncompliant`
- added `internal/domain/commands/` with one command per phase (`AuditRepositoriesCommand`, `ApplyRepositorySettingsCommand`, `ApplySecuritySettingsCommand`, `ApplyBranchProtectionCommand`, `ListTargetRepositoriesCommand`, `ReportComplianceChangesCommand`) — each command exposes a listeners struct that maps outcomes to the CLI (controller) layer
- added `internal/domain/entities/` covering `Repository`, `SecuritySettings`, `BranchProtection`, `Ruleset`, and `AuditResult`, with `compliance_policy.go` as the single source of truth for every policy constant (`DesiredRepoSettings`, `DesiredWikiAllowlist`, `DesiredReviewCount`, `DesiredRulesetName`, `DesiredDefaultBranch`, `RepositoryAdminActorType`/`ID`)
- added `internal/domain/repositories/` with three small port interfaces (`Repository`, `SecuritySettingsRepository`, `BranchProtectionsRepository`) so the domain layer never imports the `github.com/google/go-github/v66` SDK
- added `internal/infrastructure/repositories/` with three `GoGithub…Repository` adapters wrapping `github.com/google/go-github/v66` + `golang.org/x/oauth2`
- added `Makefile` with `build`, `run`, `test`, `lint`, `sast`, `setup`, and `clean` targets; `sast` delegates to the SAST toolchain in `rios0rios0/pipelines` per `.claude/rules/ci-cd.md`
- added `README.md`, `CLAUDE.md`, `CONTRIBUTING.md`, `LICENSE`, and `.editorconfig` to bootstrap the repository
- added `scripts/refresh_ai_docs_prompt.md`, the prompt consumed by the refresh workflow that instructs Claude Code to cover both AI-assistant guidance files, record any refresh in `CHANGELOG.md`, and make no edits when the existing files are accurate
- added Uber Dig dependency injection across every layer (`internal/domain/commands/container.go`, `internal/domain/entities/container.go` no-op, `internal/infrastructure/repositories/container.go`) orchestrated by `internal/container.go` and invoked from `cmd/harden-repos/dig.go`
- added unit tests for every command under the `//go:build unit` tag using the `_test` external package, `t.Parallel()`, BDD `// given / // when / // then` blocks, and in-memory doubles preferred over mocks per `.claude/rules/testing.md`; `test/domain/builders/` hosts fluent `RepositoryBuilder` and `AuditResultBuilder` factories and `test/domain/doubles/repositories/` hosts the per-port in-memory doubles

### Changed

- changed `ai-docs-refresh.yaml` to self-checkout `rios0rios0/config-automation` and read `scripts/refresh_ai_docs_prompt.md` locally instead of fetching it from `rios0rios0/.github` via `gh api`, removing the last hardcoded cross-repo dependency and one network round-trip per refresh
- expanded the `anthropics/claude-code-action@v1` allowlist in `ai-docs-refresh.yaml` to include `Edit(/CHANGELOG.md)` and `Write(/CHANGELOG.md)` so Claude can record every AI-docs refresh in the target repo's changelog
- switched both workflows from `actions/setup-python@v6` + `python3` to `actions/setup-go@v6` + `go run ./cmd/harden-repos` so the scheduled jobs exercise the same Go binary the team maintains locally
- updated `scripts/refresh_ai_docs_prompt.md` to require Claude to add a short `[Unreleased]` entry to the target repo's `CHANGELOG.md` whenever it edits `CLAUDE.md` or `.github/copilot-instructions.md`, and to skip the entry when the target repo has no changelog
- widened the drift-detection step in `ai-docs-refresh.yaml` to stage `CHANGELOG.md` alongside the AI-docs files while keeping the diff gate scoped to the AI docs, so a stray CHANGELOG-only edit cannot open a spurious PR

### Removed

- removed `scripts/harden_repos.py` (superseded by the Go CLI at `cmd/harden-repos/`). The Go port preserves every carve-out from the Python original: fork exclusion for Dependabot and secret scanning, private-repo skip for `AllowAutoMerge`, `secret_scanning`, branch protection, and the ruleset, `DesiredWikiAllowlist` for legitimate wiki repos, and the tri-state distinction between `dependabot_alerts=unknown` and `dependabot_alerts=off`

