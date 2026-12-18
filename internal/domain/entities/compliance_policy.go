package entities

// DesiredRepoSettings is the enforced policy for every `rios0rios0` repo
// (phase 2). Forks and private repos may have per-field carve-outs;
// AuditResult.ComputeIssues() encodes those. Exposed as a function so
// the policy stays immutable from call sites.
//
// The merge toggles encode a semi-linear history: a pull request is
// rebased onto the base branch first ("Update with rebase", which GitHub
// only offers while AllowRebaseMerge is on) and then landed with a merge
// commit, so `main` keeps one merge commit per pull request over an
// otherwise linear ancestry. AllowSquashMerge is off because squashing
// discards the branch's individual commits.
//
// AllowRebaseMerge stays on for one reason only: it is the toggle that
// surfaces "Update with rebase". It also surfaces "Rebase and merge",
// which fast-forwards without the merge commit and breaks the shape —
// GitHub gates both on the same flag, so the repo level cannot separate
// them. The fast-forward path is therefore blocked one level down, by
// DesiredAllowedMergeMethods() on the ruleset's pull_request rule, which
// narrows `main` to merge commits only while the repo-wide toggle stays
// on. Repo settings and the ruleset are two halves of one decision:
// changing either alone re-opens the fast-forward or kills the button.
//
// AllowUpdateBranch is "Always suggest updating pull request branches".
// Without it the "Update branch" control only appears when branch
// protection requires the branch be up to date before merging, which
// this policy does not require — so it is what makes the rebase-update
// button reliably present on every repo.
func DesiredRepoSettings() RepositorySettings {
	return RepositorySettings{
		DeleteBranchOnMerge: true,
		AllowAutoMerge:      true,
		AllowSquashMerge:    false,
		AllowRebaseMerge:    true,
		AllowMergeCommit:    true,
		AllowUpdateBranch:   true,
		HasWiki:             false,
		HasProjects:         false,
	}
}

// DesiredWikiAllowlist lists repos that legitimately use the wiki
// feature and should keep has_wiki=true. Verified with
// `git ls-remote <repo>.wiki.git`: the entries here have actual wiki
// content; every other repo's wiki is empty noise. Returns a fresh map
// each call to keep the allowlist immutable from call sites.
func DesiredWikiAllowlist() map[string]struct{} {
	return map[string]struct{}{
		"guide": {},
	}
}

// DesiredReviewCount is the policy for classic branch protection. The
// ruleset handles force-push protection separately.
const DesiredReviewCount = 1

// DesiredForkActionsEnabled is the policy for the repository-level GitHub
// Actions switch on forks: off. A fork carries the upstream's workflows
// verbatim, so with Actions on, someone else's automation can run under
// this account — on its triggers, with this account's minutes and
// tokens. Nothing here needs a fork to run workflows: the compliance
// audit, the config-and-docs refresh, and the release reconciliation all
// skip forks. Non-forks are not subject to the rule (their workflows are
// our own); AuditResult.ComputeIssues() applies it and phase 3 flips the
// switch.
const DesiredForkActionsEnabled = false

// DesiredForkActionsAllowlist lists the forks, by `owner/name`, that keep
// GitHub Actions on despite DesiredForkActionsEnabled. A fork belongs here
// only when it runs a workflow of our own and every workflow it inherited
// from upstream has been disabled one by one (`disabled_manually`): the
// switch the policy turns off is repository-wide, so it would stop our
// workflow along with upstream's. Keeping the upstream workflows disabled
// is then on whoever syncs the fork, because a workflow file upstream adds
// later arrives enabled. Keyed by the qualified name because bare names
// collide across owners. Returns a fresh map each call to keep the
// allowlist immutable from call sites.
func DesiredForkActionsAllowlist() map[string]struct{} {
	return map[string]struct{}{
		// Publishes the custom image to GHCR from `reworked`
		// (`.github/workflows/publish-ghcr.yml`).
		"rios0rios0/OmniRoute": {},
	}
}

// DesiredImmutableReleases is the policy for GitHub's immutable releases
// setting on every repository of our own, public or private: on. Once a
// release is published, its assets can no longer be replaced or deleted
// and its tag can no longer be moved or deleted, so a release stays what
// was verified when it shipped, and a stolen token cannot swap a binary
// under a version people already pinned. GitHub applies the setting only
// to releases published after it is turned on, which is why the policy
// covers every repository, with or without releases: phase 3 turns it on
// for a new repository before its first release. A release flow that
// uploads assets after publishing fails under it, so the shared pipelines
// publish last: `go-binary.yaml` of rios0rios0/pipelines creates the
// release as a draft, attaches and attests every asset, then publishes.
// Forks are exempt: they publish no release of ours, and the release flow
// a fork carries is its upstream's, which may publish before it uploads.
// AuditResult.ComputeIssues() applies it and phase 3 turns it on.
const DesiredImmutableReleases = true

// DesiredAllowedMergeMethods is the policy for the ruleset's
// pull_request rule: `main` accepts merge commits and nothing else.
// This is where "no fast-forward merges" is actually enforced —
// DesiredRepoSettings() deliberately leaves allow_rebase_merge on so the
// "Update with rebase" button survives, and a ruleset can only narrow
// what the repo already allows, so the two must be read together.
// Returns a fresh slice each call to keep the policy immutable at call
// sites. Values are GitHub's lowercase spelling (`merge`, `squash`,
// `rebase`) used by the pull_request rule — the merge_queue rule uses
// the uppercase spelling for the same concept, so do not share them.
func DesiredAllowedMergeMethods() []string {
	return []string{"merge"}
}

// DesiredCodeOwnerReview is the policy for the ruleset's pull_request
// rule: an approval counts only from a code owner of the files the pull
// request changes. With the `* @rios0rios0` CODEOWNERS file every public
// repository of our own carries (AuditResult.Codeowners), that is the
// owner's approval and nobody else's, so a collaborator or a bot can never
// approve a pull request into merging. Without a CODEOWNERS file the rule
// requires nothing more than the approval itself, which is why the audit
// reports a missing or broken file (`codeowners=missing`/`invalid`). The
// owner's admin bypass exempts the owner's own pull requests, which no one
// else can approve. Phase 4 writes it into the ruleset; it never writes
// the CODEOWNERS file, which each repository gets through a pull request.
// Forks are exempt (AuditResult.RequiresCodeOwnerReview): a fork's
// CODEOWNERS is its upstream's and names upstream people, whose review
// would then be the only one that counts.
const DesiredCodeOwnerReview = true

// DesiredRulesetName is the stable name the compliance ruleset must use.
// Phase 4 creates or updates a ruleset with this exact name so repeated
// runs are idempotent.
const DesiredRulesetName = "main-protection"

// DesiredDefaultBranch is the default branch of every repository of our
// own, and the branch protected when GitHub reports no default branch at
// all. Branch protection and the ruleset otherwise follow the repository's
// actual default branch (Repository.ProtectedBranch): a fork keeps its
// upstream's `master` or a working branch of its own and has no `main`.
const DesiredDefaultBranch = "main"

// RepositoryAdminActorType / RepositoryAdminActorID identify the
// Repository Admin role for ruleset bypass. Keeping the owner in the
// bypass list means they can still force-push when needed.
const (
	RepositoryAdminActorType = "RepositoryRole"
	RepositoryAdminActorID   = 5
)

// DesiredGateScanSize is how many of the pull requests most recently
// merged into the default branch the audit looks through for the CI gate.
// Only those that carried at least one gate check count: every pull
// request merged before the shared pipelines ran a gate (pipelines#873,
// 2026-12-17) carries none, and counting them would keep the requirement
// empty for weeks, so one merged pull request that ran the gate is enough
// to start it.
const DesiredGateScanSize = 20

// DesiredGateSampleSize is how many of those merges, the most recent that
// carried a gate check, the ruleset's requirement is the intersection of
// (SplitGateChecks): a gate is required only when every one of them
// carried it. Fewer when fewer carried a gate.
const DesiredGateSampleSize = 5

// GitHubActionsAppID is the GitHub App ID of GitHub Actions. The audit
// reads gate checks from this app alone, and the ruleset pins each one to
// it (`integration_id`), so a commit status of the same name, which anyone
// with write access can post, never satisfies the rule.
const GitHubActionsAppID int64 = 15368

// DesiredGateStatusChecks returns the `required_status_checks` entries
// the policy wants for the given gate checks: each pinned to GitHub
// Actions. The rule is written without the strict up-to-date policy, for
// the reason DesiredRepoSettings gives for AllowUpdateBranch: the policy
// never requires a branch to be up to date before it merges. Returns nil
// for no checks, which phase 4 writes as no rule at all.
func DesiredGateStatusChecks(contexts []string) []RequiredStatusCheck {
	if len(contexts) == 0 {
		return nil
	}
	checks := make([]RequiredStatusCheck, 0, len(contexts))
	for _, context := range contexts {
		checks = append(checks, RequiredStatusCheck{Context: context, IntegrationID: GitHubActionsAppID})
	}
	return checks
}
