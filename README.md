<h1 align="center">config-automation</h1>
<p align="center">
    <a href="https://github.com/rios0rios0/config-automation/releases/latest">
        <img src="https://img.shields.io/github/release/rios0rios0/config-automation.svg?style=for-the-badge&logo=github" alt="Latest Release"/></a>
    <a href="https://github.com/rios0rios0/config-automation/blob/main/LICENSE">
        <img src="https://img.shields.io/github/license/rios0rios0/config-automation.svg?style=for-the-badge&logo=github" alt="License"/></a>
    <a href="https://github.com/rios0rios0/config-automation/actions/workflows/repo-compliance-audit.yaml">
        <img src="https://img.shields.io/github/actions/workflow/status/rios0rios0/config-automation/repo-compliance-audit.yaml?branch=main&style=for-the-badge&logo=github&label=compliance" alt="Compliance Audit Status"/></a>
</p>

Scheduled GitHub Actions workflows that keep every repository under [`rios0rios0`](https://github.com/rios0rios0), [`medhub-life`](https://github.com/medhub-life), and [`municip`](https://github.com/municip) compliant with shared hardening policy and in sync with the team's configuration and documentation files.

The CLI takes its owners from the `HARDEN_OWNER` environment variable, a comma-separated list. The workflows do **not** pass all owners at once: each workflow fans out into jobs that each carry a single owner and only that owner's own token (one job per owner for the audit and reconciliation, per-owner batches for the refresh), since an organization's fine-grained PAT is bound to that one owner. Adding an organization means adding a matrix entry and its secret — no code change needed. Because repository names are only unique within one owner, reports, snapshots, and diffs key on the `owner/name` slug.

## Features

- **Repo compliance audit** — daily cron that fails CI if any repo in any configured owner drifts from the hardening policy (Dependabot, secret scanning, push protection, immutable releases, branch protection, `main-protection` ruleset with code-owner review and the CI gate as a required check, a valid `CODEOWNERS` file, a scan by every code scanning tool a branch rule requires, merge settings, wiki/projects flags, and GitHub Actions disabled on forks).
- **Config and docs refresh** — weekly matrix job that runs Claude Code prompt-audit and refresh against eligible non-fork, non-archived, non-disabled repos, updates the in-scope configuration and documentation files only when they've drifted, and opens a single PR per repo, with [no changelog entry](#no-changelog-entry). `AGENTS.md` is each repository's instruction file, with a one-line `CLAUDE.md` importing it; the refresh moves legacy `CLAUDE.md` guidance into that layout, then audits and refines `AGENTS.md` alongside existing skills and references, agents, custom commands, README, and CONTRIBUTING. It also keeps the [shared ignore rules](#shared-ignore-rules) of [`pipelines`](https://github.com/rios0rios0/pipelines) in each repository's `.gitignore`. Exact paths are discovered separately for each repository. The whole refresh is the `refresh-docs` Go CLI, so the same code runs on GitHub (this repository's workflow) and on Azure DevOps (a [jobs template](#running-on-azure-devops) another organization pins).
- **Sonar analysis policy** — daily job that applies the fleet's SonarQube Cloud analysis policy to every project of the `rios0rios0` organization: it adds the `sonar.issue.ignore.multicriteria` pairs the fleet needs and triages the findings those rules already raised. Today the policy silences `githubactions:S7637` ("use a full commit SHA") on YAML, because every repository calls the shared CI as `uses: rios0rios0/pipelines/.github/workflows/<name>.yaml@main` and that floating reference is deliberate.
- **Release reconciliation** — weekly job that diffs every repo's released `CHANGELOG.md` versions against its git tags and re-pushes a missing tag at its bump commit, re-triggering the [`pipelines`](https://github.com/rios0rios0/pipelines) tag-push delivery path to recover a "bumped but never released" gap (a bump whose `main` run failed the quality gate). It pushes only a version above the repository's highest SemVer tag, because a tag push deploys: a lower version is a bump a later release superseded, and is skipped and logged. Delegates detection to the single-sourced pipelines primitive and reuses the same per-owner refresh PATs — no new secret required.
- **Auto-merge marker** — job every 15 minutes that turns on GitHub's native auto-merge for the open pull requests `rios0rios0-bot` opened in `rios0rios0`'s public repositories whose default branch requires the pipelines gate check (never `rios0rios0`'s own: that is the account that approves), so each one merges by itself once it is approved and its CI passed. It only marks: it never approves, merges, or bypasses a rule. It is **off until the `AUTO_MERGE_MARKER_ENABLED` variable is `true`**; until then every run is a dry run. See [The auto-merge marker](#the-auto-merge-marker).
- **Default-branch audit** — daily job that reports what reached the default branch of a private repository without a pull request (a direct push) or through a merge by `rios0rios0-bot`. GitHub Free gives private repositories no branch protection, so this detection stands in for it. It reads and never writes. See [The default-branch audit](#the-default-branch-audit).

## Prerequisites

The GitHub workflows act as the machine user [`rios0rios0-bot`](https://github.com/rios0rios0-bot), so
what they change is traceable to the bot, and a person can review and approve its pull requests. Each
owner has its own bot token, shared by the three GitHub workflows, and its own read-only audit token;
the Claude Code token, the SonarQube Cloud token and the commit-signing key are single secrets:

| Secret                    | Owner         | Purpose                                                                                          |
|---------------------------|---------------|--------------------------------------------------------------------------------------------------|
| `PERSONAL_ACCESS_TOKEN`   | `rios0rios0`  | `rios0rios0-bot`'s **classic** PAT: refreshes and reconciles every repository of this owner, and turns auto-merge on. |
| `MEDHUB_ACCESS_TOKEN`     | `medhub-life` | `rios0rios0-bot`'s fine-grained PAT: the same, for `medhub-life`.                                |
| `MUNICIP_ACCESS_TOKEN`    | `municip`     | `rios0rios0-bot`'s fine-grained PAT: the same, for `municip`.                                    |
| `AUDIT_PERSONAL_TOKEN`    | `rios0rios0`  | The owner's own read-only fine-grained PAT: the daily compliance and default-branch audits.      |
| `AUDIT_MEDHUB_TOKEN`      | `medhub-life` | The same, for `medhub-life`, from one of its administrators.                                     |
| `AUDIT_MUNICIP_TOKEN`     | `municip`     | The same, for `municip`, from one of its administrators.                                         |
| `SSH_SIGNING_KEY`         | —             | Optional: `rios0rios0-bot`'s SSH signing key, which signs the refresh commits.                   |
| `CLAUDE_CODE_OAUTH_TOKEN` | —             | Authenticates the Claude Code CLI during the refresh.                                            |
| `SONAR_TOKEN`             | —             | SonarQube Cloud **user** token for the daily analysis policy (see below).                        |

The organization `municip` was called `prefy`. Until `MUNICIP_ACCESS_TOKEN` and `AUDIT_MUNICIP_TOKEN`
exist, the workflows read `PREFY_ACCESS_TOKEN` and `AUDIT_PREFY_TOKEN` in their place. Set the new ones,
delete the old ones, and then take the old names out of the workflows and this paragraph out of here.

The three bot token names are also used by [`autobump-automation`](https://github.com/rios0rios0/autobump-automation)
and [`autoupdate-automation`](https://github.com/rios0rios0/autoupdate-automation), so one bot token
per owner covers the whole automation fleet. Each must write contents and pull requests on every
repository of its owner (`Contents: write` and `Pull requests: write` in a fine-grained PAT) — the
weekly config/docs refresh branch and PRs, and the release-recovery tag pushes. The tag push must come from a PAT: a tag pushed with `GITHUB_TOKEN` does
not start the delivery workflow.

- **`rios0rios0`** takes a **classic** PAT with the `repo` and `workflow` scopes. A fine-grained PAT
  cannot reach a personal account's repositories when its user is only a collaborator there, which
  is what `rios0rios0-bot` is. A classic PAT reaches everything its user can, so what bounds it is
  the bot's own access: keep the bot a Write collaborator, never an admin.
- **Each organization** takes a fine-grained PAT of `rios0rios0-bot` whose resource owner is that
  organization, scoped to all of its repositories. Its lifetime must be **366 days or less**:
  `medhub-life` and `municip` reject longer-lived fine-grained tokens with `403 ... forbids access via
  a fine-grained personal access tokens if the token's lifetime is greater than 366 days`.

The audit reads what only a repository administrator can — branch protection, rulesets,
`security_and_analysis`, immutable releases, webhooks — so it cannot run as the bot. Each owner's audit token is the
owner's own fine-grained PAT (for an organization, one of its administrators'), scoped to all the
owner's repositories, lasting 366 days or less, and read-only:

- `Administration: read`, `Metadata: read`, `Webhooks: read`, `Dependabot alerts: read` and
  `Secret scanning alerts: read`. `Administration: read` also covers the per-repository GitHub
  Actions switch (`GET /repos/{owner}/{repo}/actions/permissions`) that the forks rule audits, and
  the immutable releases setting (`GET /repos/{owner}/{repo}/immutable-releases`); changing either
  is phase 3, which — like every other apply phase — only runs locally and needs
  `Administration: write`.
- `Code scanning alerts: read`, for the code scanning check: a repository's analyses
  (`GET /repos/{owner}/{repo}/code-scanning/analyses`), which GitHub refuses without it even on a
  public repository. Only `rios0rios0`'s token needs it: the check covers public repositories, and
  `medhub-life` and `municip` have none.
- `Contents: read` and `Pull requests: read`, for the default-branch audit: the default branch's
  history, and the pull requests merged into it.

GitHub's REST API shows a repository's merge settings only to a token that can push, so the audit
reads them through GraphQL, which shows them to any token that can read the repository: a read-only
token is enough, and giving it `Contents: write` to read them would undo that.

The CI gate's reads — a repository's closed pull requests and a commit's check runs — and the
CODEOWNERS check (`GET /repos/{owner}/{repo}/codeowners/errors`) answer an anonymous request on a
public repository, the only kind they cover, so they need no permission of their own: the audit of
2026-12-23 showed `0 unreadable` on its `CI gate:` line and `0 unknown` on its `CODEOWNERS:` line.

`rios0rios0`'s token has held `Code scanning alerts: read` since 2026-12-23. A token's permissions
cannot be read from outside, and the audit does not fail without this one: its `Code scanning:`
line counts every required scan as `unreadable` and names the permission. So after replacing the
token, start the audit by hand and check that the line shows `0 unreadable`: a scan counted there
is one the check could not judge.

While an owner's `AUDIT_*` secret is unset, the audit falls back to that owner's bot token, which
then needs these reads too.

Set them with:

```bash
gh secret set PERSONAL_ACCESS_TOKEN -R rios0rios0/config-automation
gh secret set MEDHUB_ACCESS_TOKEN -R rios0rios0/config-automation
gh secret set MUNICIP_ACCESS_TOKEN -R rios0rios0/config-automation
gh secret set AUDIT_PERSONAL_TOKEN -R rios0rios0/config-automation
gh secret set AUDIT_MEDHUB_TOKEN -R rios0rios0/config-automation
gh secret set AUDIT_MUNICIP_TOKEN -R rios0rios0/config-automation
gh secret set CLAUDE_CODE_OAUTH_TOKEN -R rios0rios0/config-automation
gh secret set SONAR_TOKEN -R rios0rios0/config-automation
```

`SSH_SIGNING_KEY` is optional. With it, the refresh signs its commits as `rios0rios0-bot`, and GitHub
shows them as verified; without it, they stay unsigned. It is an Ed25519 key without a passphrase
(GitHub does not verify post-quantum SSH signatures yet), whose public half is registered on the bot
as a **signing** key:

```bash
ssh-keygen -t ed25519 -N '' -C 'rios0rios0-bot commit signing' -f bot-signing
# as rios0rios0-bot, with the admin:ssh_signing_key scope (gh auth refresh -s admin:ssh_signing_key)
gh ssh-key add bot-signing.pub --type signing --title 'config-automation refresh'
gh secret set SSH_SIGNING_KEY -R rios0rios0/config-automation < bot-signing
rm bot-signing bot-signing.pub
```

The refresh loads the key into an ssh-agent and deletes its file before the batch starts, so the
Claude Code phases, which may read any path outside `/proc`, never find it on disk; a final step that
always runs stops the agent. `refresh-docs` commits with the git CLI and sets only the author, so the
global git configuration that step writes signs every refresh commit.

`SONAR_TOKEN` is a SonarQube Cloud **user** token (My Account > Security > Generate Tokens,
type *User Token*), **not** a project analysis token: an analysis token can only submit a report,
while this job administers projects. Its user needs three separate permissions on every project of
the organization — `Administer` to write the issue-exclusion setting, `Administer Issues` to accept
an issue, and `Administer Security Hotspots` to mark a hotspot reviewed. The organization
administrator has all three. Only `rios0rios0` has a SonarQube Cloud organization, so this secret is
not per-owner.

`sonar-analysis-policy.yaml` has no owner matrix: only `rios0rios0` has a SonarQube Cloud
organization.

To cover another owner, create its two secrets, the bot's token and the audit token. Add the owner
to `strategy.matrix.owner` in each per-owner workflow, with a line in that workflow's `GH_TOKEN` that
names its secrets, the audit token first in the two audits. Then add it to `.config-automation.yaml`
(its token variable and `credential`, the secret's name), with a line for that secret in the
`Discover` and `Process batch` steps of `config-and-docs-refresh.yaml`. The secrets are written out
by name because GitHub cannot tell which one a name computed from the matrix needs, and would hand
the runner every secret of the repository. A leg without a line gets an empty token, so it fails
instead of running on a weaker one.

## Prompt audit and model selection

The config/docs job first runs `/checkup prompt-audit .` with read-only tools over
repository instruction files, skills, agents, and custom commands. It logs the
report and proposed diff, then passes them to the refresh phase to verify and fix
findings within the discovered file manifest. README and CONTRIBUTING also receive
a factual review against the source, build files, and workflows. Findings elsewhere and
ambiguous conflicts remain for human review. An unsuccessful or empty audit stops
that repository's refresh and is handled by the existing batch failure logic.

The supported files are:

| Category | Existing paths included |
|---|---|
| Agent instructions | Root and nested `AGENTS.md`, `.claude/CLAUDE.md`, and a `CLAUDE.md` that still holds instructions |
| Scoped rules | `.claude/rules/**/*.md`, `.github/instructions/**/*.instructions.md`, `.github/copilot-instructions.md` |
| Skills and references | Markdown under `.claude/skills/` and `.github/skills/` |
| Agent definitions | Markdown under `.claude/agents/` and `.github/agents/` |
| Custom commands and prompts | `.claude/commands/**/*.md`, `.github/prompts/**/*.prompt.md` |
| Project and contributor documentation | Root `README.md`; `CONTRIBUTING.md` at the root, `.github/`, `.azuredevops/`, or `docs/` |

`refresh-docs scope` (`cmd/refresh-docs`) discovers tracked files before either phase. Its manifest
supplies the edit permissions, prompt inventory, drift detection, and staging, so a
change to any supported file can reach the same PR. Creation remains limited to the
optional `AGENTS.md`, `.github/copilot-instructions.md`, and
`.github/skills/code-review/SKILL.md` targets, as the
[instruction-file settings](#instruction-files) allow.
The job excludes symlinks and dependency/build/generated directories, and reports
filenames containing control characters or permission-pattern delimiters as skipped.
Skill/agent metadata, permissions, model pins, generated content, and deliberate
scope overrides remain intact; ambiguous changes stay in the report.

[Anthropic's command reference](https://code.claude.com/docs/en/commands) documents
`/doctor prompt-audit`, aliased as `/checkup prompt-audit`, from Claude Code v2.1.283;
[the audit covers](https://code.claude.com/docs/en/memory#audit-your-instruction-files)
`CLAUDE.md` and `AGENTS.md` files plus rules, skills, commands, and subagents. These
are session commands, distinct from the terminal's `claude doctor` installation check.
[Print mode supports skill invocations](https://code.claude.com/docs/en/headless).
Both CIs install Claude Code from the `>=2.1.354` npm range, the
[minimum for Opus 5.6](https://code.claude.com/docs/en/model-config#model-aliases), on
Node.js 22 (the CLI declares `>=18`), and each batch logs the version it got.

Both phases use the `CLAUDE_MODEL` variable (a GitHub Actions repository variable here), falling back
to [`claude-opus-5-6`](https://platform.claude.com/docs/en/models/opus-5-6/overview),
and the `CLAUDE_EFFORT` variable (`low`, `medium`, `high`, `xhigh`, or `max`), falling
back to `high`: Opus 5.5 and later otherwise run at
[`medium` effort](https://code.claude.com/docs/en/model-config#adjust-effort-level) in
Claude Code. Set them with:

```bash
gh variable set CLAUDE_MODEL -R rios0rios0/config-automation --body 'claude-opus-5-6'
gh variable set CLAUDE_EFFORT -R rios0rios0/config-automation --body 'high'
```

Claude Code can
[re-run a request on another model](https://code.claude.com/docs/en/model-config#fallback-models)
without failing, when the requested one is unavailable or a safeguard flags the request.
So the log names, for each repository, the models the audit's result reports:

```
--> models the audit used (claude-opus-5-6 requested): ["claude-opus-5-6"]
```

Another name in the list is a fallback or one of the CLI's own calls; a list without the
requested model means another one did the whole audit. A result that names none is logged
as `not reported` and fails nothing. The refresh phase prints text rather than a JSON
result, so its models are not logged.

Neither phase loads the target repository's settings, hooks, or MCP servers, and both
run with `--permission-mode dontAsk`, so anything outside their grants is denied.

Neither phase holds the organization's token either. The clone and the push
authenticate through a git credential helper that answers only for the provider's
host (`github.com`, `dev.azure.com`) from variables set on that one git process, so
the token is not in the clone's remote URL (and therefore not in its `.git/config`),
nor on a command line, nor sent to any other host. Claude Code starts with every
hosting token removed from its environment, including every variable a configured
provider token reads, and may not read under `/proc`, where its parents'
environments hold the token; `CLAUDE_CODE_OAUTH_TOKEN`, which the CLI needs, is the
one secret it keeps. The check that rejects credential-shaped text in
the refresh's diff matches the shapes of both tokens: a GitHub token, classic or
fine-grained, and an Anthropic token.

`max_turns` applies separately to each phase (default 50 each). Every run refreshes
the whole fleet: no repository is skipped for having been quiet since the last run,
so a model or prompt change reaches every repository at the next schedule.

### `AGENTS.md` layout

`AGENTS.md` is the default instruction file, read directly by Codex, Cursor, GitHub
Copilot, and other agents. Every `CLAUDE.md` beside it contains only the line
`@AGENTS.md`, the
[import Claude Code documents](https://code.claude.com/docs/en/memory#share-one-file-with-other-coding-tools)
for sharing one file with other tools. `refresh-docs layout` brings each
repository into that layout before the audit, so both Claude phases work on the
files the PR proposes:

| Found | Result |
|---|---|
| `CLAUDE.md` only | Renamed to `AGENTS.md` in its own commit (history follows the file), banner updated, `CLAUDE.md` recreated as the import |
| `CLAUDE.md` and `AGENTS.md` | `CLAUDE.md` text is appended under `## Migrated from CLAUDE.md` for the refresh to integrate, unless `AGENTS.md` already holds it line for line; `CLAUDE.md` becomes the import |
| `AGENTS.md` only, or a symlink between the two | `CLAUDE.md` written as the import file |
| `CLAUDE.md` importing a missing `AGENTS.md` | Reported; the refresh may create `AGENTS.md` |
| Any other symlink, ignored path, or non-UTF-8 file | Reported; neither file of that pair is changed |

`.claude/CLAUDE.md` and dependency/build directories are left alone. The refresh
owns the one-line `CLAUDE.md` files: they are staged and drift-checked but never
granted to Claude. After the refresh, the same pass adds the import for an
`AGENTS.md` Claude created. A layout change alone opens the PR.

### Instruction files

Which instruction files a repository keeps is a setting, with a default for each
provider:

| Setting | When on | When off | GitHub | Azure DevOps |
|---|---|---|---|---|
| `agents` | Claude may create a root `AGENTS.md` where there is none | None is created; existing `AGENTS.md` files are still refreshed | on | on |
| `claude` | Every `CLAUDE.md` beside an `AGENTS.md` is exactly `@AGENTS.md` | Legacy `CLAUDE.md` text still moves into `AGENTS.md`, then the `CLAUDE.md` files are removed | on | on |
| `copilot` | `.github/copilot-instructions.md` and the `.github/skills/code-review/` skill may be created and are refreshed | Those two are removed; other `.github/` content is untouched | on | off |

A flag on `refresh-docs run` (`--agents`, `--claude`, `--copilot`) beats
`refresh.instruction_files` in the configuration, which beats the provider's
default. A removal is the host's, never Claude's: the layout pass deletes the files
before the audit, the manifest lists them under `removed` (staged and drift-checked,
never granted), the prompt tells Claude not to recreate them, and the deletion
alone opens the PR.

### Shared ignore rules

The pipeline of [`rios0rios0/pipelines`](https://github.com/rios0rios0/pipelines) writes
reports, caches and tool binaries into every repository it builds, and lists them in
`global/gitignore/`, one fragment per language plus `common`. Its `make gitignore` writes
the fragments a repository needs into a delimited block at the top of that repository's
`.gitignore`, between `# >>> pipelines:begin` and `# <<< pipelines:end`, and never touches
a line outside it. Given `--pipelines-dir`, a checkout of that repository, `refresh-docs run`
runs the same generator on every clone before the audit, so each week's PR also brings the
block in step with the pipeline that writes the files:

- Which fragments a repository gets is the generator's decision, from the languages its
  `Makefile` and its CI import from the pipeline, so the refresh and a developer's
  `make gitignore` always write the same block. Nothing of the rules is copied here.
- The host owns `.gitignore`: Claude holds no grant for it, and the prompt only tells it what
  the host changed.
- A changed `.gitignore` is drift on its own, so it opens the PR even when no documentation
  drifted; a block that is already current changes nothing.
- A `.gitignore` that is a symlink or not a regular file is left alone with a warning, since
  the generator writes through the path; a generator failure, such as malformed block
  markers, fails that repository as `gitignore:` before Claude runs.
- The generator starts with only `PATH`, `TMPDIR` and the locale variables, plus
  `SCRIPTS_DIR`, so no token reaches it.

The GitHub workflow clones the default branch of `pipelines` for every leg. The Azure
Pipelines template checks out the repository resource its consumer names in
`pipelinesRepository`, and leaves every `.gitignore` alone when that is empty.

### No changelog entry

The refresh records no changelog entry in the repositories it refreshes, on purpose.
[AutoBump](https://github.com/rios0rios0/autobump) releases any repository with a pending entry,
so an entry for the refresh would release a repository whose code did not change. The PR is the
record, and its description says so. Claude holds no grant for a changelog and no shell, and the
host stages only the supported files and `.gitignore`, so a changelog edit made anyway neither
opens a PR nor reaches one. The changelog check of
[`pipelines`](https://github.com/rios0rios0/pipelines) lets the refresh's PR through without one.

## Usage

Every workflow runs on cron; no manual action is needed in steady state.

Manual trigger — one-off config-and-docs refresh against a single repo. Pass
`owner/name` to reach any configured owner; a bare name uses the first one. A fork,
an archived or a disabled repository is refused with an error, as the scheduled run
leaves them out:

```bash
gh workflow run config-and-docs-refresh.yaml -R rios0rios0/config-automation -f repo=autobump
gh workflow run config-and-docs-refresh.yaml -R rios0rios0/config-automation -f repo=medhub-life/frontend
```

Manual trigger — compliance audit on demand:

```bash
gh workflow run repo-compliance-audit.yaml -R rios0rios0/config-automation
```

Manual trigger — Sonar analysis policy, whole organization or a single project:

```bash
gh workflow run sonar-analysis-policy.yaml -R rios0rios0/config-automation
gh workflow run sonar-analysis-policy.yaml -R rios0rios0/config-automation -f dry_run=true
gh workflow run sonar-analysis-policy.yaml -R rios0rios0/config-automation -f project=autobump
```

### The auto-merge marker

`.github/workflows/auto-merge-marker.yaml` runs `go run ./cmd/mark-auto-merge` every 15 minutes
as `rios0rios0-bot` (`PERSONAL_ACCESS_TOKEN`). It searches the open, non-draft pull requests each
author opened in `rios0rios0`'s repositories and turns GitHub's native auto-merge on for each one
that qualifies, with the merge-commit method, the only one the ruleset accepts. GitHub then merges
the pull request by itself once everything its branch rules require is met.

It is **off until you switch it on**. Until the repository variable `AUTO_MERGE_MARKER_ENABLED` is
`true`, every run is a dry run that only logs what it would mark:

```bash
gh workflow run auto-merge-marker.yaml -R rios0rios0/config-automation -f dry_run=true   # preview
gh variable set AUTO_MERGE_MARKER_ENABLED -R rios0rios0/config-automation --body true    # switch on
gh variable delete AUTO_MERGE_MARKER_ENABLED -R rios0rios0/config-automation             # switch off
```

The author is `rios0rios0-bot` unless the `AUTO_MERGE_AUTHORS` variable names others. The owner, `rios0rios0`, is never one: it is the account that approves pull requests, so the CLI refuses an author list that names it, and a pull request it opened is skipped as `owners_own` whatever the list says.

What the marker does and does not do:

- **It only marks.** It never approves a pull request, never merges one, and never bypasses a rule.
  It runs as the bot, so GitHub records the bot as the account that merged a marked pull request.
- **It marks a pull request once.** A pull request whose auto-merge was ever turned on or off, by
  anyone, is left alone, so turning auto-merge off on one pull request is never undone.
- **Public repositories only.** GitHub Free offers auto-merge on public repositories only, so
  private ones are skipped, and `medhub-life` and `municip`, which hold only private ones, have no leg.
  Forks, archived repositories, drafts, repositories that do not allow auto-merge, and pull requests
  into any branch other than the default one (a chain is merged in order, by hand) are skipped too.
- **Only where CI is required.** Auto-merge waits only for what the branch rules require, so where no
  status check is required, approving a marked pull request would merge it at once, CI or not. A pull
  request is marked only when its repository's default branch requires the pipelines gate check
  (`checks / gate`, `default / go / gate`: a context that is `gate` or ends with ` / gate`), the one
  check that is green only when the whole CI run passed. Until `harden-repos` requires it in a
  repository, that repository's pull requests are skipped as `gate_not_required`.
- **Your own pull requests stay manual.** `rios0rios0` is the account that approves, so its own pull
  requests are never marked; you merge them yourself, as before.

The CLI runs locally as well; it needs a token, since GitHub's GraphQL API refuses anonymous calls:

```bash
GH_TOKEN=<token> go run ./cmd/mark-auto-merge --owner rios0rios0 --authors rios0rios0-bot --dry-run
```

It exits non-zero only when it cannot list the pull requests, in which case it marks nothing; a pull
request GitHub refuses to mark is logged with GitHub's reason and the run goes on.

### The default-branch audit

`.github/workflows/default-branch-audit.yaml` runs `go run ./cmd/audit-default-branches` daily at
05:30 UTC for each owner (`rios0rios0`, `medhub-life`, `municip`), over every private, non-fork,
non-archived repository. GitHub Free gives private repositories no branch protection and no
ruleset, so nothing stops `rios0rios0-bot`, which has write access on all of them, from pushing to a
default branch or merging into one. The audit is the detection that stands in for that protection:
it reads and never writes, and the job fails on anything it finds.

| Rule | Reported when |
|------|---------------|
| `direct_push` | a commit committed in the window that no pull request merged into the default branch introduced |
| `merged_by_bot` | a pull request merged into the default branch in the window by `rios0rios0-bot` (`--forbidden-mergers`) |

- **The window is 26 hours**, so each daily run overlaps the next by two hours. A dispatch can read
  further back: `gh workflow run default-branch-audit.yaml -R rios0rios0/config-automation -f window=168h`.
- **An unread repository is not a clean one.** A repository that cannot be read fails the run like a
  violation does, and a listing failure fails it before anything is read.
- **The token needs `Contents: read` and `Pull requests: read`.** The workflow prefers the owner's
  audit token (`AUDIT_*`) over the shared automation token, so an audit token must hold those two
  reads besides the compliance audit's; without them every repository reports as unreadable.
- **No exemption list.** Over a 7-day calibration (2026-12-17), the only finding across the three
  owners was the owner's own history restart of one repository, so no login is exempt.

The report lands in the run's summary. The CLI runs locally as well:

```bash
GH_TOKEN=<token> go run ./cmd/audit-default-branches --owner medhub-life --window 168h
```

It exits `1` on any violation or unreadable repository, and `2` on bad arguments or a missing token.

### The `refresh-docs` CLI

The refresh reads its organizations from a configuration file, `.config-automation.yaml`
here, in the `providers:` vocabulary the other fleet automations use:

```yaml
providers:
  - type: 'github'                      # or 'azuredevops'; one platform per file
    token: '${PERSONAL_ACCESS_TOKEN}'   # `${VAR}` reads the environment
    organizations: ['rios0rios0']       # an Azure DevOps organization may be its URL
    credential: 'PERSONAL_ACCESS_TOKEN' # opaque label discovery passes to each batch
refresh:
  exclude: ['<owner-or-project>/<name>']
  instruction_files: { copilot: false } # overrides the provider's defaults
  guide_url: 'https://github.com/rios0rios0/guide/wiki' # '' turns the guide rule off
  git: { user_name: 'config-automation[bot]', user_email: '368061565+rios0rios0-bot@users.noreply.github.com' }
  pull_request: { source: 'Automated weekly refresh by ...' }
```

`refresh.git` is the author of the refresh commits, passed to `git commit` with `-c` and written to
no git configuration. GitHub attributes a commit by its e-mail, so the address is the noreply one
of the account that pushes the commits, `rios0rios0-bot`. Signing is left to git's own
configuration, which the workflow sets when `SSH_SIGNING_KEY` is present.

```bash
# Enumerate every configured organization into CI matrix batches; `--repo`
# narrows to one (`owner/name` on GitHub, `project/name` on Azure DevOps)
refresh-docs discover --config .config-automation.yaml [--repo <repo>] [--batch-size 10]

# Refresh one batch (JSON from `discover`, or the REPOS variable) with the token
# in GH_TOKEN (GitHub) or AZURE_DEVOPS_PAT (Azure DevOps), or in --token-env
refresh-docs run --config .config-automation.yaml --batch '<json>' [--copilot=false] \
  [--pipelines-dir <checkout of rios0rios0/pipelines>]

# The layout and manifest steps on their own, for a local clone
refresh-docs layout [--provider github|azuredevops] <repository>
refresh-docs scope [--provider github|azuredevops] <repository>
```

Output follows the CI it runs in (`--ci auto`, the default): GitHub Actions workflow
commands, Azure Pipelines logging commands, or plain text. Repository-controlled text
never reaches either CI as a command: on GitHub Actions it runs between
`::stop-commands::` and a random resume token, and on Azure Pipelines every
`##vso[` in it is defused, whatever its case.

### Running on Azure DevOps

`azure-devops/jobs/refresh-config-and-docs.yaml` runs the same refresh as Azure
Pipelines jobs. Its consumer declares this repository as a resource at a release
tag, pins the tag's commit, and checks that pin in a stage of its own before the
refresh stage starts, since a tag can be moved:

```yaml
resources:
  repositories:
    - repository: 'config_automation'
      type: 'github'
      name: 'rios0rios0/config-automation'
      endpoint: '<github-service-connection>'
      ref: 'refs/tags/<release>'
    - repository: 'pipelines'         # the shared ignore rules
      type: 'github'
      name: 'rios0rios0/pipelines'
      endpoint: '<github-service-connection>'

variables:
  - group: '<variable-group>'   # AZURE_DEVOPS_PAT and CLAUDE_CODE_OAUTH_TOKEN (secrets)
  - name: 'configAutomationSha'
    value: '<full commit SHA of the release tag>'

stages:
  - stage: 'verify_source'
    jobs:
      - job: 'verify'
        steps:
          - checkout: 'none'
          - bash: test "${ACTUAL}" = "${EXPECTED}"
            env:
              ACTUAL: '$(resources.repositories.config_automation.version)'
              EXPECTED: '$(configAutomationSha)'
  - stage: 'refresh'
    dependsOn: 'verify_source'
    jobs:
      - template: 'azure-devops/jobs/refresh-config-and-docs.yaml@config_automation'
        parameters:
          expectedSha: '${{ variables.configAutomationSha }}'
          configFile: '.config-automation.yaml'
          pipelinesRepository: 'pipelines'
          environment:                # the variables its configuration reads
            GIT_USER_NAME: '$(GIT_USER_NAME)'
            GIT_USER_EMAIL: '$(GIT_USER_EMAIL)'
```

The consumer's `.config-automation.yaml` names its organization with
`type: 'azuredevops'` and `token: '${AZURE_DEVOPS_PAT}'`; any other `${VAR}` it reads
must be mapped through `environment`, since a step sees no secret variable unless it
is mapped. The template also takes `repo` (one `project/name`), `batchSize`,
`maxParallel`, `maxTurns`, and `pipelinesRepository`, the alias of the
`rios0rios0/pipelines` resource whose [shared ignore rules](#shared-ignore-rules) each
leg writes into `.gitignore` (empty, the default, leaves `.gitignore` alone),
re-checks the pinned commit after every checkout,
installs Go from this repository's `go.mod`, and reads `CLAUDE_MODEL` and
`CLAUDE_EFFORT` from the consumer's variables when set. Its `verify` job fails the run
when an organization could not be listed, after the reachable ones were refreshed.
With several organizations, give each its own `credential` in the configuration,
naming the variable that holds its token (mapped through `environment`); a leg
without one runs with `AZURE_DEVOPS_PAT`. To upgrade, change the tag and the SHA
together.

### The `harden-repos` CLI

Locally, the CLI supports the full phase model:

```bash
# Audit-only (read-only, writes /tmp/gh_hardening_audit_before.json)
HARDEN_OWNER=rios0rios0,medhub-life,municip go run ./cmd/harden-repos --phase 1

# Apply phases locally (mutates). --repo matches the bare name in every
# configured owner, so narrow HARDEN_OWNER when a name is not unique.
HARDEN_OWNER=rios0rios0,medhub-life,municip go run ./cmd/harden-repos --phase 2 --repo <name>
HARDEN_OWNER=rios0rios0,medhub-life,municip go run ./cmd/harden-repos --phase 3 --repo <name>
HARDEN_OWNER=rios0rios0,medhub-life,municip go run ./cmd/harden-repos --phase 4 --repo <name>

# Preview every phase without mutating anything
HARDEN_OWNER=rios0rios0,medhub-life,municip go run ./cmd/harden-repos --dry-run

# List the non-fork non-archived repos as JSON (the release reconciliation's matrix)
HARDEN_OWNER=rios0rios0,medhub-life,municip go run ./cmd/harden-repos --list-json

# Re-audit and diff against the before snapshot
HARDEN_OWNER=rios0rios0,medhub-life,municip go run ./cmd/harden-repos --phase 5

# Apply the SonarQube Cloud analysis policy (needs SONAR_TOKEN to mutate;
# --dry-run reports what would change and works without a credential)
SONAR_TOKEN=<user-token> go run ./cmd/harden-repos --sonar-policy
go run ./cmd/harden-repos --sonar-policy --dry-run
go run ./cmd/harden-repos --sonar-policy --dry-run --repo autobump
```

## Architecture

```
config-automation/
├── cmd/
│   ├── audit-default-branches/     # the default-branch audit of private repositories: reads, never writes
│   ├── harden-repos/               # CLI entry point + composition root (container.go)
│   ├── mark-auto-merge/            # the auto-merge marker: turns auto-merge on, never approves or merges
│   └── refresh-docs/               # discover, run, layout, scope: the config-and-docs refresh, CI presenters
├── internal/
│   ├── domain/
│   │   ├── commands/               # harden-repos phases; refresh discovery, batch, scope and layout
│   │   ├── entities/               # Repository, AuditResult, RefreshTarget, RefreshScope, the refresh prompt, etc.
│   │   └── repositories/           # ports: repos, security, branch protection, code scanning, Sonar, git, agent, pull requests
│   └── infrastructure/
│       └── repositories/           # go-github, gitforge, SonarQube Cloud, git, and Claude Code adapters
├── test/
│   ├── domain/
│   │   ├── builders/               # RepositoryBuilder, AuditResultBuilder
│   │   ├── doubles/repositories/   # in-memory doubles preferred over mocks per the test rules
│   │   └── fixtures/               # refresh paths shared by the scope and batch tests
│   └── scripts/                    # Go tests that run the release reconciliation's shell
├── .github/workflows/              # five scheduled workflows that run these CLIs
├── azure-devops/                   # jobs template that runs the refresh on Azure Pipelines
├── .config-automation.yaml         # the organizations the GitHub refresh walks
└── scripts/
    ├── install-refresh-tools.sh    # Claude Code CLI (its version range) and refresh-docs, for both CIs
    └── reconcile-repos.sh          # the release reconciliation's per-repository loop
```

The CLI follows the 5-phase compliance model:

- **Phase 1** (`--phase 1`) — read-only audit; writes `${TMPDIR:-/tmp}/gh_hardening_audit_before.json`, the only phase that does; with `--fail-on-noncompliant` exits non-zero when any repo drifts.

  **Every code scan a branch rule requires must have run.** A rule can require code scanning results
  from a tool, in any ruleset, and GitHub then holds every pull request at `Waiting for Code Scanning
  results` until that tool has scanned the default branch too. On 2026-12-23 a ruleset named `main`,
  which this CLI does not manage, required CodeQL where it had never run, and 32 approved, green
  version bumps could not merge. So on each public repository of our own the audit reads which tools
  the rules in force on the default branch require, whichever ruleset holds the rule, and reports
  each one that left no result there:

  - `code_scanning=CodeQL:missing(…)` when it has no analysis of the branch;
  - `code_scanning=CodeQL:failed(…)` when every recent analysis of it failed.

  The message lists the ways to fix it: turn on CodeQL default setup, import a pipeline that has a
  CodeQL job, or drop the rule. The check is audit-only: which of them is right is a person's choice,
  so no phase does any. What cannot be read is never drift: the summary counts it (`Code scanning: N
  scanned, N missing, N failed, N not required, N unreadable`) and names it with the reason. Forks,
  private and archived repositories are not checked.

  The check sees the default branch alone, which leaves two gaps: a tool that scanned it once and was
  turned off since still counts as scanned, and so does a job that runs only on pushes, although
  GitHub needs its result on the pull request too.
- **Phase 2** (`--phase 2`) — applies repo settings (merge flags, `delete_branch_on_merge`, wiki/projects).

  The merge flags encode a **semi-linear history**: `allow_merge_commit` and `allow_rebase_merge` on,
  `allow_squash_merge` off. A pull request is rebased onto its base first — the *Update with rebase*
  option, which GitHub only offers while rebase merging is enabled — and then landed with *Merge pull
  request*, so `main` carries one merge commit per pull request over an otherwise linear ancestry.
  Squashing is disabled because it discards the branch's commits, and GitHub's own *Rebase and merge*
  button is left visible but must not be used: it fast-forwards and drops the merge commit. GitHub has
  no single "semi-linear merge" option the way Azure DevOps does, so the policy removes the buttons
  that break the shape instead of selecting one.
- **Phase 3** (`--phase 3`) — applies security settings (Dependabot, secret scanning, push protection,
  immutable releases) and disables GitHub Actions on forks.

  **Immutable releases** are required on every repository of our own, public or private: once a
  release is published, GitHub refuses to replace or delete its assets and to move or delete its tag.
  GitHub applies the setting only to releases published after it is turned on, so the policy covers
  repositories without releases too — a new repository gets it from phase 3 before its first release.
  The audit reports `immutable_releases=false(want true)` (or `immutable_releases=unknown` when the
  setting could not be read) and phase 3 turns it on with `PUT /repos/{owner}/{repo}/immutable-releases`,
  after the Dependabot steps. A release flow that uploads assets after publishing fails once the setting
  is on, so the shared pipelines publish last: `go-binary.yaml` of `rios0rios0/pipelines` creates the
  release as a draft, attaches and attests every asset, then publishes. Forks are not checked: they
  publish no release of ours, and the release flow a fork carries is its upstream's.

  Forks are exempt from Dependabot and secret scanning — an upstream sync wipes them — and are instead
  required to keep the repository-level **GitHub Actions switch off**: a fork carries the upstream's
  workflows verbatim, and nothing in this account needs a fork to run any. The audit reports a fork
  whose switch is on as `actions_enabled=true(want false)` (or `actions_enabled=unknown` when the
  switch could not be read, which is drift to look at rather than compliance), `--dry-run` shows it as
  `actions_disabled`, and phase 3 turns it off. Repositories of our own are never checked: their
  workflows are ours. The one exception among forks is `DesiredForkActionsAllowlist()`, keyed by
  `owner/name`: a fork that runs a workflow of its own (`rios0rios0/OmniRoute` publishes its image to
  GHCR) keeps the switch on, because turning it off would stop that workflow too. Every workflow it
  inherited from upstream is disabled one by one instead, and a workflow upstream adds later arrives
  enabled, so whoever syncs such a fork disables it again.
- **Phase 4** (`--phase 4`) — applies branch protection and the `main-protection` ruleset to each repository's
  default branch. That is `main` on every repository of our own, but a fork keeps its upstream's `master` or a
  working branch of its own, so the audit and phase 4 never assume `main`: the ruleset names the default branch
  as `refs/heads/<branch>` and is also accepted when it targets `~DEFAULT_BRANCH`.

  **The ruleset requires a code owner's review** (`require_code_owner_review` on its `pull_request` rule):
  an approval counts only from a code owner of the files a pull request changes, so with `* @rios0rios0`
  in `CODEOWNERS` no collaborator or bot can approve a pull request into merging, and the owner's admin
  bypass covers the owner's own pull requests, which nobody else can approve. A ruleset without it is
  reported as `ruleset_code_owner_review=missing` and rewritten by ID. Forks are exempt and keep the rule
  off: a fork's `CODEOWNERS` is its upstream's (20 of the 65 public forks carried one on 2026-12-17), and
  requiring it would make upstream people the only approvers that count. Until a repository has a
  `CODEOWNERS` file the rule requires nothing beyond the approval itself, which is why the audit also
  checks the file on every public repository of our own (forks are skipped: theirs is their upstream's):
  `GET /repos/{owner}/{repo}/codeowners/errors` answering 404 is `codeowners=missing`, a 200 that lists
  errors is `codeowners=invalid`, and a failed read is `codeowners=unknown`; the summary counts them
  (`CODEOWNERS: N present, N missing, N invalid, N unknown`). That check is audit-only: no phase writes
  the file, which each repository gets through a pull request of its own.

  **The ruleset requires the CI gate**: the `gate` job the shared CI workflows of
  [`pipelines`](https://github.com/rios0rios0/pipelines) run after every other CI job, which fails when any of
  them failed or was cancelled. Its check carries the names of the jobs that called the workflow
  (`default / go / gate`), so the audit reads them from each public repository of our own: it looks through
  the last 20 pull requests merged into the default branch, keeps those whose head commit carries at least one
  gate check from GitHub Actions (a context that is `gate` or ends with ` / gate`, the same test the auto-merge
  marker applies), and takes the five most recent of them. A merge without any gate predates the shared
  pipelines' gate (pipelines#873, 2026-12-17) or ran no CI, and is passed over, so one merged pull request that
  ran the gate is enough to start the requirement. The ruleset's `required_status_checks` rule must then list
  exactly the gates **every one** of those merges carried, none when there is no such merge, each pinned to
  GitHub Actions (`integration_id` 15368, so a commit status of the same name never counts) and without
  requiring an up-to-date branch; a difference is reported as `ruleset_required_checks=<current>(want <found>)`
  and phase 4 rewrites the ruleset. A job that calls the shared workflow can carry a job-level `if:` that skips
  it, gate included, on some pull requests, and requiring that gate would hold each of them forever, so a gate
  only some of those merges carried is never required: the summary names it (`build / gate on 3 of the 5
  recent merges that ran a gate, so not required`), and a required one they lack, such as the old name of a
  renamed caller job, is dropped. One case slips through: where a repository's only gate sits behind such an
  `if:`, a merge that skipped it carries no gate at all and is passed over, so the gate can still become
  required, and a pull request that skips it waits for the admin bypass. When the checks cannot be read, or
  the repository never merged a pull request, nothing is reported, and a rewrite for another drift keeps
  whatever the ruleset already requires. The summary counts each state (`CI gate: N required, N drifted, N
  without a gate check yet, N unreadable`). Forks and private repositories are not checked. The admin bypass
  covers this rule too, so the owner can still merge without the gate; every other account, the bot included,
  waits for it, and the auto-merge marker marks a repository's pull requests only once it is required.
- **Phase 5** (`--phase 5`) — re-audits and diffs against the phase-1 snapshot; with `--repo`, that one
  repository alone. A repository the snapshot does not hold is named and not diffed.
- **`--dry-run`** — runs phases 1-4 with no side effects; prints "would apply" for every mutation and
  "dry run complete" with the counts. It saves its audit as `${TMPDIR:-/tmp}/gh_hardening_audit_dry_run.json`,
  never the phase-1 snapshot.
- **A run that could not read everything fails.** Phases 2-5 and `--dry-run` log each repository whose audit
  failed (`could not audit; left unchanged`: a rate limit, a timeout), leave it unchanged, finish the rest
  and exit 1 (`run incomplete`). The dry run also logs every error and skip its phases meet. One full audit
  costs about 1,000 REST calls of the token's 5,000 an hour, and every phase audits again, so check
  `gh api rate_limit` before running several in a row.

Outside the phase model, `--sonar-policy` enforces the SonarQube Cloud half of the fleet policy.
It walks every project of `$SONAR_ORGANIZATION` (default `rios0rios0`) and, per project, adds the
missing `sonar.issue.ignore.multicriteria` pairs, accepts the still-open issues of those rules, and
marks their `TO_REVIEW` hotspots reviewed/safe. `--dry-run` and `--repo` both apply.

Two details are load-bearing:

- **The setting cannot live in the analyzed repository.** Every project runs SonarQube Cloud
  [automatic analysis](https://docs.sonarsource.com/sonarqube-cloud/analyzing-source-code/automatic-analysis),
  which reads only `sonar.sources`, `sonar.exclusions`, `sonar.inclusions`, `sonar.tests`,
  `sonar.test.exclusions`, `sonar.test.inclusions`, `sonar.sourceEncoding`, `sonar.cpd.exclusions`,
  `sonar.python.version` and `sonar.cfamily.reportingCppStandardOverride` from
  `.sonarcloud.properties` — no issue-exclusion key among them. The exclusion is therefore written
  to each project through `POST api/settings/set`, and this job is what keeps that fleet-wide.
- **The exclusion and the triage are two halves of one fix.** The exclusion only takes effect on the
  *next* analysis, which under automatic analysis means the next push, so on its own it leaves every
  quality gate red in the meantime; the triage clears what is already recorded and makes the gate
  recompute now, but says nothing about the next occurrence.

Scoping by rule key is what keeps this narrow: `githubactions:S7634` (only pass required secrets),
`githubactions:S7630` (script injection) and every other rule keep firing on the very same workflow
files, which a `sonar.exclusions` entry would have silenced too. Third-party actions are still
pinned to a full commit SHA — that policy is enforced by the `pipelines` scheduled dependency job,
which fails when any pin goes stale, not by S7637.

See `AGENTS.md` for invariants and conventions.

## Development

```bash
make build           # compile bin/harden-repos
make test            # run unit tests (// given / // when / // then BDD style)
make lint            # golangci-lint
make sast            # full SAST suite via rios0rios0/pipelines
go test -count=1 ./cmd/refresh-docs/...  # the refresh end to end against local repositories and a fake Claude CLI
go test -count=1 ./test/scripts/...      # the release reconciliation's shell against local repositories
make run ARGS='--phase 1 --repo autobump'
```

## Related Repositories

- **[.github](https://github.com/rios0rios0/.github)** — default community health files, workflow templates, and reusable Claude Code workflows for every `rios0rios0` repository.
- **[pipelines](https://github.com/rios0rios0/pipelines)** — production-ready SDLC pipelines referenced by the workflow templates.
- **[autobump](https://github.com/rios0rios0/autobump)** — automated CHANGELOG and release management enforcing Keep a Changelog + SemVer.
- **[guide](https://github.com/rios0rios0/guide/wiki)** — development standards wiki covering Git Flow, architecture, CI/CD, security, testing, and code style.

## Contributing

Contributions are welcome. See `CONTRIBUTING.md` for guidelines.

## License

See [LICENSE](LICENSE) file for details.
