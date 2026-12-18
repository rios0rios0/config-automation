package entities

import (
	"fmt"
	"slices"
	"strings"
)

// AuditResult is the snapshot of one repository's current state plus the
// compliance issues computed from the policy. Phase 1 emits a slice of
// these; phases 2-4 consume them to decide what to mutate; phase 5
// compares a before/after pair.
type AuditResult struct {
	Repository       Repository
	Security         SecuritySettings
	BranchProtection BranchProtection
	Ruleset          *Ruleset
	// GateChecks are the CI gate checks (IsGateCheck) that GitHub Actions
	// reported on the head commit of every one of the most recent merges
	// into the protected branch that carried a gate check at all
	// (DesiredGateScanSize, DesiredGateSampleSize): exactly what the
	// ruleset must require. Nil when they were not read, because the rule
	// does not cover the repository (CoversCIGate), or could not be
	// (GateChecksError says why); empty when no gate was on all of them, or
	// no recent merge carried one, as none did before the shared pipelines
	// ran a gate.
	GateChecks []string
	// PartialGateChecks are the gate checks only some of those pull
	// requests carried, which the ruleset must not require: the audit
	// summary names them.
	PartialGateChecks []PartialGateCheck
	// GatePullRequests is how many merges that carried a gate GateChecks
	// is the intersection of.
	GatePullRequests int
	// MergedPullRequests is how many recent merges the audit looked
	// through for them; 0 when nothing was ever merged, which says nothing
	// about the gate.
	MergedPullRequests int
	// GateChecksError is why GateChecks could not be read. Not an
	// AuditError: that would make phases 2-4 skip the repository over a
	// read that only refines one rule.
	GateChecksError string
	// Codeowners is the CODEOWNERS file GitHub sees on the default branch.
	// Nil when it was not read (CoversCodeowners) or could not be
	// (CodeownersError says why).
	Codeowners *Codeowners
	// CodeownersError is why Codeowners could not be read; like
	// GateChecksError, never an AuditError.
	CodeownersError string
	AuditError      string
}

// CoversCodeowners reports whether the CODEOWNERS audit covers this
// repository: a public repository of our own whose protection endpoints
// answer, the ones whose ruleset requires a code owner's review
// (DesiredCodeOwnerReview). A fork is left out: its CODEOWNERS, if any, is
// its upstream's and names its upstream's people.
func (a AuditResult) CoversCodeowners() bool {
	return !a.Repository.Private && !a.Repository.Fork && a.BranchProtection.Available
}

// CodeownersState classifies the CODEOWNERS file for the audit summary and
// the before/after report: one of the CodeownersState constants.
func (a AuditResult) CodeownersState() string {
	switch {
	case a.AuditError != "" || !a.CoversCodeowners():
		return CodeownersStateNotCovered
	case a.CodeownersError != "" || a.Codeowners == nil:
		return CodeownersStateUnknown
	case !a.Codeowners.Present:
		return CodeownersStateMissing
	case len(a.Codeowners.Errors) > 0:
		return CodeownersStateInvalid
	default:
		return CodeownersStatePresent
	}
}

// CoversCIGate reports whether the CI gate rule covers this repository:
// a public repository of our own whose protection endpoints answer, the
// ones phase 4 writes the ruleset on. A fork is left out: the policy
// keeps its GitHub Actions off (DesiredForkActionsEnabled), so it has no
// CI of ours to require.
func (a AuditResult) CoversCIGate() bool {
	return !a.Repository.Private && !a.Repository.Fork && a.BranchProtection.Available
}

// DesiredRequiredStatusChecks returns what phase 4 writes into the
// ruleset's `required_status_checks` rule. When the audit read the gate
// checks of at least one merged pull request, that is exactly the gates
// every one of them carried, none included: a required gate missing from
// any recent merge is one some pull requests skip, and keeping it would
// hold each of those forever. When the audit could not tell — the read
// failed, or nothing was ever merged — the ruleset's current list is
// carried forward untouched, because phase 4 rewrites the whole ruleset
// for any drift, and a rewrite must not drop a gate on a read that never
// happened.
func (a AuditResult) DesiredRequiredStatusChecks() []RequiredStatusCheck {
	if a.gateChecksKnown() {
		return DesiredGateStatusChecks(a.GateChecks)
	}
	if a.Ruleset == nil || len(a.Ruleset.RequiredStatusChecks) == 0 {
		return nil
	}
	return slices.Clone(a.Ruleset.RequiredStatusChecks)
}

// IsRulesetCompliant reports whether phase 4 can leave the ruleset alone:
// it exists, matches the policy (Ruleset.IsCompliant), requires a code
// owner's review where the repository needs one, and requires the gate
// checks the audit found. It is the verdict rulesetIssues reports, so the
// audit never flags a ruleset that phase 4 would then skip.
func (a AuditResult) IsRulesetCompliant() bool {
	return a.Ruleset != nil &&
		a.Ruleset.IsCompliant(a.Repository.ProtectedBranch()) &&
		a.hasCodeOwnerReview() &&
		a.requiresGateChecks()
}

// RequiresCodeOwnerReview reports whether this repository's ruleset must
// require a code owner's review (DesiredCodeOwnerReview): a repository of
// our own does; a fork does not, since its CODEOWNERS, if any, is its
// upstream's. Phase 4 writes it as this says, so a fork's ruleset keeps
// the rule off as before, and the audit does not check a fork's.
func (a AuditResult) RequiresCodeOwnerReview() bool {
	return DesiredCodeOwnerReview && !a.Repository.Fork
}

// hasCodeOwnerReview reports whether the ruleset requires a code owner's
// review wherever the repository needs one.
func (a AuditResult) hasCodeOwnerReview() bool {
	return !a.RequiresCodeOwnerReview() || (a.Ruleset != nil && a.Ruleset.RequireCodeOwnerReview)
}

// GateState classifies the repository for the CI gate rule (GateState).
func (a AuditResult) GateState() GateState {
	switch {
	case a.AuditError != "" || !a.CoversCIGate():
		return GateStateNotCovered
	case a.GateChecksError != "":
		return GateStateUnreadable
	case !a.requiresGateChecks():
		return GateStateDrifted
	case len(a.GateChecks) == 0:
		return GateStateNone
	default:
		return GateStateRequired
	}
}

// gateChecksKnown reports whether the audit read the check runs of at
// least one merged pull request. Only then does the rule hold the ruleset
// to the gates it found, none included: recent merges none of which
// carried a gate mean the repository's CI reports none to require. A
// failed read, a repository the rule does not cover, and one that never
// merged a pull request say nothing.
func (a AuditResult) gateChecksKnown() bool {
	return a.GateChecks != nil && a.MergedPullRequests > 0
}

// requiresGateChecks reports whether the ruleset requires exactly the
// gate checks every recent merge that carried a gate carried, none
// included.
// With nothing known (gateChecksKnown) there is nothing to hold the
// ruleset to, so it passes and DesiredRequiredStatusChecks carries its
// current list forward. A missing ruleset passes only when there is no
// gate to require; it is reported as missing either way.
func (a AuditResult) requiresGateChecks() bool {
	if !a.gateChecksKnown() {
		return true
	}
	if a.Ruleset == nil {
		return len(a.GateChecks) == 0
	}
	return a.Ruleset.RequiresStatusChecks(DesiredGateStatusChecks(a.GateChecks))
}

// HasForcePushRuleset reports whether the `main-protection` ruleset
// currently exists on the repo (regardless of whether its body is
// compliant).
func (a AuditResult) HasForcePushRuleset() bool {
	return a.Ruleset != nil
}

// ComputeIssues returns the list of non-compliance strings for this
// audit. Fork and private carve-outs mirror the Python original:
//
//   - forks skip Dependabot and secret scanning (upstream syncs wipe them)
//     and must instead keep GitHub Actions disabled, unless they are in
//     DesiredForkActionsAllowlist; non-forks are not checked for Actions
//     at all.
//   - immutable releases are required on every non-fork, public or
//     private (DesiredImmutableReleases); forks are not checked.
//   - private repos on GitHub Free skip allow_auto_merge (silent noop),
//     secret scanning, branch protection, and the ruleset.
//   - the wiki setting is skipped for repos in DesiredWikiAllowlist.
//   - a public repository of our own needs a valid CODEOWNERS file
//     (codeowners=missing/invalid/unknown), since its ruleset requires a
//     code owner's review; forks are not checked.
//   - the ruleset must require exactly the CI gate checks every recently
//     merged pull request carried, none included (ruleset_required_checks);
//     a failed read, or no merged pull request at all, is never an issue,
//     since it says nothing.
func (a AuditResult) ComputeIssues() []string {
	if a.AuditError != "" {
		return []string{fmt.Sprintf("audit_error: %s", a.AuditError)}
	}

	issues := a.repoSettingsIssues()

	if a.Repository.Fork {
		issues = append(issues, a.actionsIssues()...)
	} else {
		issues = append(issues, a.dependabotIssues()...)
		issues = append(issues, a.immutableReleasesIssues()...)
	}

	// Public-only enforcement: secret scanning, branch protection, ruleset.
	if a.Repository.Private || !a.BranchProtection.Available {
		return issues
	}

	if !a.Repository.Fork {
		issues = append(issues, a.secretScanningIssues()...)
		issues = append(issues, a.codeownersIssues()...)
	}

	issues = append(issues, a.branchProtectionIssues()...)
	issues = append(issues, a.rulesetIssues()...)
	return issues
}

func (a AuditResult) repoSettingsIssues() []string {
	settings := a.Repository.Settings
	policy := DesiredRepoSettings()
	issues := []string{}

	issues = append(
		issues,
		checkSetting("delete_branch_on_merge", settings.DeleteBranchOnMerge, policy.DeleteBranchOnMerge, false)...)
	// allow_auto_merge is a Team feature; GitHub Free silently ignores the
	// PATCH on private repos, so only skip that specific unfixable case.
	skipAutoMerge := a.Repository.Private && policy.AllowAutoMerge && !settings.AllowAutoMerge
	if !skipAutoMerge {
		issues = append(
			issues,
			checkSetting("allow_auto_merge", settings.AllowAutoMerge, policy.AllowAutoMerge, false)...)
	}
	issues = append(
		issues,
		checkSetting("allow_squash_merge", settings.AllowSquashMerge, policy.AllowSquashMerge, false)...)
	issues = append(
		issues,
		checkSetting("allow_rebase_merge", settings.AllowRebaseMerge, policy.AllowRebaseMerge, false)...)
	issues = append(
		issues,
		checkSetting("allow_merge_commit", settings.AllowMergeCommit, policy.AllowMergeCommit, false)...)
	issues = append(
		issues,
		checkSetting("allow_update_branch", settings.AllowUpdateBranch, policy.AllowUpdateBranch, false)...)

	if _, wikiAllowed := DesiredWikiAllowlist()[a.Repository.Name]; !wikiAllowed {
		issues = append(issues, checkSetting("has_wiki", settings.HasWiki, policy.HasWiki, false)...)
	}
	issues = append(issues, checkSetting("has_projects", settings.HasProjects, policy.HasProjects, false)...)
	return issues
}

func (a AuditResult) dependabotIssues() []string {
	issues := []string{}
	switch a.Security.DependabotAlertsState() {
	case SecurityStateUnknown:
		issues = append(issues, "dependabot_alerts=unknown")
	case SecurityStateDisabled:
		issues = append(issues, "dependabot_alerts=off")
	}
	if !a.Security.DependabotUpdates {
		issues = append(issues, "dependabot_updates=off")
	}
	return issues
}

// actionsIssues enforces DesiredForkActionsEnabled. Only forks reach
// here, and a fork in DesiredForkActionsAllowlist is not checked at all.
// An unreadable switch is reported as unknown rather than assumed off —
// the same posture as dependabot_alerts, so an API outage or a missing
// permission shows up as drift instead of as compliance.
func (a AuditResult) actionsIssues() []string {
	if a.Repository.IsForkActionsAllowed() {
		return nil
	}
	if a.Security.ActionsEnabled == nil {
		return []string{"actions_enabled=unknown"}
	}
	return checkSetting("actions_enabled", *a.Security.ActionsEnabled, DesiredForkActionsEnabled, false)
}

// immutableReleasesIssues enforces DesiredImmutableReleases. Only
// non-forks reach here, private ones included: the setting is not a
// public-only feature. An unreadable setting is reported as unknown
// rather than assumed on, the same posture as dependabot_alerts.
func (a AuditResult) immutableReleasesIssues() []string {
	if a.Security.ImmutableReleases == nil {
		return []string{"immutable_releases=unknown"}
	}
	return checkSetting("immutable_releases", *a.Security.ImmutableReleases, DesiredImmutableReleases, false)
}

func (a AuditResult) secretScanningIssues() []string {
	issues := []string{}
	if !a.Security.IsSecretScanningEnabled() {
		issues = append(issues, fmt.Sprintf("secret_scanning=%s", stateOrEmpty(a.Security.SecretScanning)))
	}
	if !a.Security.IsPushProtectionEnabled() {
		issues = append(issues, fmt.Sprintf("push_protection=%s", stateOrEmpty(a.Security.PushProtection)))
	}
	return issues
}

// codeownersIssues reports a CODEOWNERS file that is missing, broken, or
// could not be read (`codeowners=unknown`, the same posture as
// dependabot_alerts): without a valid file the ruleset's code-owner review
// requires nothing beyond the approval itself. Audit only: no phase
// writes the file.
func (a AuditResult) codeownersIssues() []string {
	switch state := a.CodeownersState(); state {
	case CodeownersStateUnknown, CodeownersStateMissing, CodeownersStateInvalid:
		return []string{"codeowners=" + state}
	default:
		return nil
	}
}

func (a AuditResult) branchProtectionIssues() []string {
	if !a.BranchProtection.Enabled {
		return []string{"branch_protection=off"}
	}
	issues := []string{}
	if a.BranchProtection.ReviewCount != DesiredReviewCount {
		issues = append(issues, fmt.Sprintf("prot_review_count=%d", a.BranchProtection.ReviewCount))
	}
	if !a.BranchProtection.DismissStaleReviews {
		issues = append(issues, "prot_dismiss_stale=off")
	}
	if !a.BranchProtection.ConversationResolution {
		issues = append(issues, "prot_conversation_resolution=off")
	}
	if a.BranchProtection.Signatures == nil || !*a.BranchProtection.Signatures {
		issues = append(issues, "prot_signatures=off")
	}
	return issues
}

func (a AuditResult) rulesetIssues() []string {
	if a.Ruleset == nil {
		return []string{"ruleset_non_fast_forward=missing"}
	}
	issues := []string{}
	if !a.Ruleset.HasNonFastForward {
		issues = append(issues, "ruleset_non_fast_forward=rule_missing")
	}
	if !a.Ruleset.HasAllowedMergeMethods(DesiredAllowedMergeMethods()) {
		issues = append(issues, fmt.Sprintf(
			"ruleset_allowed_merge_methods=%s(want %s)",
			mergeMethodsOrMissing(a.Ruleset.AllowedMergeMethods),
			strings.Join(DesiredAllowedMergeMethods(), "+"),
		))
	}
	if branch := a.Repository.ProtectedBranch(); !a.Ruleset.TargetsBranch(branch) {
		issues = append(issues, fmt.Sprintf(
			"ruleset_target=%s(want %s)",
			refsOrNone(a.Ruleset.IncludedRefs),
			BranchRef(branch),
		))
	}
	if !a.Ruleset.AdminBypass {
		issues = append(issues, "ruleset_admin_bypass=missing")
	}
	if !a.hasCodeOwnerReview() {
		issues = append(issues, "ruleset_code_owner_review=missing")
	}
	if !a.requiresGateChecks() {
		issues = append(issues, fmt.Sprintf(
			"ruleset_required_checks=%s(want %s)",
			a.Ruleset.RequiredStatusChecksLabel(),
			Ruleset{RequiredStatusChecks: DesiredGateStatusChecks(a.GateChecks)}.RequiredStatusChecksLabel(),
		))
	}
	return issues
}

// mergeMethodsOrMissing renders the current merge-method list for an
// issue string. A nil list means the ruleset has no pull_request rule at
// all, which reads differently from a rule that lists nothing.
func mergeMethodsOrMissing(methods []string) string {
	if methods == nil {
		return "rule_missing"
	}
	if len(methods) == 0 {
		return noneLabel
	}
	return strings.Join(methods, "+")
}

// refsOrNone renders a ruleset's include list for an issue string.
func refsOrNone(refs []string) string {
	if len(refs) == 0 {
		return noneLabel
	}
	return strings.Join(refs, "+")
}

// IsCompliant reports whether this audit has zero issues.
func (a AuditResult) IsCompliant() bool {
	return len(a.ComputeIssues()) == 0
}

func checkSetting(field string, current, want, _ bool) []string {
	if current == want {
		return nil
	}
	return []string{fmt.Sprintf("%s=%t(want %t)", field, current, want)}
}

func stateOrEmpty(s string) string {
	if s == "" {
		return "N/A"
	}
	return s
}
