package commands

import (
	"strings"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
)

// ReportComplianceChangesCommand runs phase 5: given a "before" audit
// and an "after" audit, it lists the per-field diffs so the operator
// can see what the previous mutation phases actually changed.
type ReportComplianceChangesCommand struct{}

// NewReportComplianceChangesCommand is the constructor the composition root calls.
func NewReportComplianceChangesCommand() *ReportComplianceChangesCommand {
	return &ReportComplianceChangesCommand{}
}

// ReportComplianceChangesInput takes two snapshots of the same repos.
type ReportComplianceChangesInput struct {
	Before []entities.AuditResult
	After  []entities.AuditResult
}

// ComplianceDiff is one changed field on one repo. Repository holds the
// `owner/name` slug, so a diff stays unambiguous when the audit covers
// several owners.
type ComplianceDiff struct {
	Repository string
	Field      string
	Before     string
	After      string
}

// ReportComplianceChangesListeners receives the computed diffs.
type ReportComplianceChangesListeners struct {
	OnSuccess func(diffs []ComplianceDiff, reposChanged int)
}

// Execute computes per-repo field diffs across the tracked attributes.
func (c ReportComplianceChangesCommand) Execute(
	input ReportComplianceChangesInput,
	listeners ReportComplianceChangesListeners,
) {
	// Keyed by the `owner/name` slug rather than the bare name: two owners
	// can host repos with the same name, and matching those against each
	// other would report one org's drift as the other's.
	beforeByQualifiedName := make(map[string]entities.AuditResult, len(input.Before))
	for _, a := range input.Before {
		beforeByQualifiedName[a.Repository.QualifiedName()] = a
	}

	diffs := make([]ComplianceDiff, 0)
	reposChanged := map[string]struct{}{}

	for _, after := range input.After {
		qualifiedName := after.Repository.QualifiedName()
		before, ok := beforeByQualifiedName[qualifiedName]
		if !ok {
			continue
		}
		repoDiffs := diffAudits(before, after)
		if len(repoDiffs) == 0 {
			continue
		}
		reposChanged[qualifiedName] = struct{}{}
		diffs = append(diffs, repoDiffs...)
	}

	listeners.OnSuccess(diffs, len(reposChanged))
}

func diffAudits(before, after entities.AuditResult) []ComplianceDiff {
	diffs := make([]ComplianceDiff, 0)
	diffs = append(diffs, diffRepoSettings(before, after)...)
	diffs = append(diffs, diffSecurity(before, after)...)
	diffs = append(diffs, diffBranchProtection(before, after)...)
	diffs = append(diffs, diffRuleset(before, after)...)
	// No phase writes CODEOWNERS; a change here is a pull request that
	// landed between the two audits.
	diffs = appendStringDiff(diffs, after.Repository.QualifiedName(), "codeowners",
		before.CodeownersState(), after.CodeownersState())
	// No phase scans or edits the rule that requires it either: a change here
	// is a scan that ran, or a rule that came or went, between the two audits.
	diffs = appendStringDiff(diffs, after.Repository.QualifiedName(), "code_scanning",
		string(before.CodeScanState()), string(after.CodeScanState()))
	return diffs
}

func diffRepoSettings(before, after entities.AuditResult) []ComplianceDiff {
	name := after.Repository.QualifiedName()
	diffs := make([]ComplianceDiff, 0)
	diffs = appendBoolDiff(diffs, name, "delete_branch_on_merge",
		before.Repository.Settings.DeleteBranchOnMerge, after.Repository.Settings.DeleteBranchOnMerge)
	diffs = appendBoolDiff(diffs, name, "allow_auto_merge",
		before.Repository.Settings.AllowAutoMerge, after.Repository.Settings.AllowAutoMerge)
	diffs = appendBoolDiff(diffs, name, "allow_update_branch",
		before.Repository.Settings.AllowUpdateBranch, after.Repository.Settings.AllowUpdateBranch)
	diffs = appendBoolDiff(diffs, name, "has_wiki",
		before.Repository.Settings.HasWiki, after.Repository.Settings.HasWiki)
	diffs = appendBoolDiff(diffs, name, "has_projects",
		before.Repository.Settings.HasProjects, after.Repository.Settings.HasProjects)
	return diffs
}

func diffSecurity(before, after entities.AuditResult) []ComplianceDiff {
	name := after.Repository.QualifiedName()
	diffs := make([]ComplianceDiff, 0)
	diffs = appendStringDiff(diffs, name, "secret_scanning",
		before.Security.SecretScanning, after.Security.SecretScanning)
	diffs = appendStringDiff(diffs, name, "push_protection",
		before.Security.PushProtection, after.Security.PushProtection)
	diffs = appendStringDiff(diffs, name, "dependabot_alerts",
		before.Security.DependabotAlertsState(), after.Security.DependabotAlertsState())
	diffs = appendBoolDiff(diffs, name, "dependabot_updates",
		before.Security.DependabotUpdates, after.Security.DependabotUpdates)
	diffs = appendStringDiff(diffs, name, "actions_enabled",
		before.Security.ActionsState(), after.Security.ActionsState())
	diffs = appendStringDiff(diffs, name, "immutable_releases",
		before.Security.ImmutableReleasesState(), after.Security.ImmutableReleasesState())
	return diffs
}

func diffBranchProtection(before, after entities.AuditResult) []ComplianceDiff {
	name := after.Repository.QualifiedName()
	diffs := make([]ComplianceDiff, 0)
	diffs = appendBoolDiff(diffs, name, "protection_enabled",
		before.BranchProtection.Enabled, after.BranchProtection.Enabled)
	diffs = appendBoolDiff(diffs, name, "prot_dismiss_stale",
		before.BranchProtection.DismissStaleReviews, after.BranchProtection.DismissStaleReviews)
	diffs = appendBoolDiff(diffs, name, "prot_conversation_resolution",
		before.BranchProtection.ConversationResolution, after.BranchProtection.ConversationResolution)
	diffs = appendStringDiff(diffs, name, "prot_signatures",
		before.BranchProtection.SignaturesState(), after.BranchProtection.SignaturesState())
	return diffs
}

func diffRuleset(before, after entities.AuditResult) []ComplianceDiff {
	name := after.Repository.QualifiedName()
	diffs := make([]ComplianceDiff, 0)
	diffs = appendBoolDiff(diffs, name, "has_force_push_ruleset",
		before.HasForcePushRuleset(), after.HasForcePushRuleset())
	if before.Ruleset != nil && after.Ruleset != nil {
		diffs = appendBoolDiff(diffs, name, "ruleset_admin_bypass",
			before.Ruleset.AdminBypass, after.Ruleset.AdminBypass)
		diffs = appendStringDiff(diffs, name, "ruleset_allowed_merge_methods",
			mergeMethodsLabel(before.Ruleset), mergeMethodsLabel(after.Ruleset))
		diffs = appendBoolDiff(diffs, name, "ruleset_code_owner_review",
			before.Ruleset.RequireCodeOwnerReview, after.Ruleset.RequireCodeOwnerReview)
	}
	// Compared even when one side has no ruleset, so the run that creates a
	// ruleset with the CI gate reports the gate it now requires.
	diffs = appendStringDiff(diffs, name, "ruleset_required_checks",
		requiredChecksLabel(before.Ruleset), requiredChecksLabel(after.Ruleset))
	return diffs
}

// requiredChecksLabel renders a ruleset's required checks for the
// before/after report; no ruleset requires none.
func requiredChecksLabel(ruleset *entities.Ruleset) string {
	if ruleset == nil {
		return entities.Ruleset{}.RequiredStatusChecksLabel()
	}
	return ruleset.RequiredStatusChecksLabel()
}

// mergeMethodsLabel renders a ruleset's allowed merge methods for the
// before/after report. A nil list (no pull_request rule) must not render
// the same as an empty one, or the run that first adds the rule would
// report no change.
func mergeMethodsLabel(ruleset *entities.Ruleset) string {
	if ruleset == nil || ruleset.AllowedMergeMethods == nil {
		return "rule_missing"
	}
	if len(ruleset.AllowedMergeMethods) == 0 {
		return "none"
	}
	return strings.Join(ruleset.AllowedMergeMethods, "+")
}

func appendBoolDiff(diffs []ComplianceDiff, repo, field string, before, after bool) []ComplianceDiff {
	if before == after {
		return diffs
	}
	return append(diffs, ComplianceDiff{
		Repository: repo, Field: field,
		Before: boolStr(before), After: boolStr(after),
	})
}

func appendStringDiff(diffs []ComplianceDiff, repo, field, before, after string) []ComplianceDiff {
	if before == after {
		return diffs
	}
	return append(diffs, ComplianceDiff{
		Repository: repo, Field: field,
		Before: before, After: after,
	})
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
