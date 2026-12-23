package builders

import "github.com/rios0rios0/config-automation/internal/domain/entities"

// AuditResultBuilder constructs entities.AuditResult values for tests.
// Defaults produce a public repo with every compliance flag satisfied
// (so individual tests only toggle the one field they care about).
type AuditResultBuilder struct {
	audit entities.AuditResult
}

// NewAuditResultBuilder returns a fully compliant public-repo audit.
func NewAuditResultBuilder() *AuditResultBuilder {
	sig := true
	alerts := true
	// A repo of our own runs its workflows, so the compliant default keeps
	// Actions on; the policy only bites on forks (see WithActionsEnabled).
	actions := true
	immutable := entities.DesiredImmutableReleases
	return &AuditResultBuilder{
		audit: entities.AuditResult{
			Repository: NewRepositoryBuilder().WithCompliantSettings().Build(),
			Security: entities.SecuritySettings{
				SecretScanning:    "enabled",
				PushProtection:    "enabled",
				DependabotAlerts:  &alerts,
				DependabotUpdates: true,
				ActionsEnabled:    &actions,
				ImmutableReleases: &immutable,
			},
			BranchProtection: entities.BranchProtection{
				Available:              true,
				Enabled:                true,
				ReviewCount:            entities.DesiredReviewCount,
				DismissStaleReviews:    true,
				ConversationResolution: true,
				Signatures:             &sig,
			},
			Ruleset: &entities.Ruleset{
				ID:                  1,
				Name:                entities.DesiredRulesetName,
				Enforcement:         "active",
				HasNonFastForward:   true,
				AllowedMergeMethods: entities.DesiredAllowedMergeMethods(),
				IncludedRefs:        []string{entities.BranchRef(entities.DesiredDefaultBranch)},
				AdminBypass:         true,
				// The policy's code-owner review, so the default ruleset is compliant.
				RequireCodeOwnerReview: entities.DesiredCodeOwnerReview,
			},
			Codeowners: &entities.Codeowners{Present: true, Errors: []string{}},
			// The rules were read, and none requires code scanning results.
			CodeScans: []entities.RequiredCodeScan{},
		},
	}
}

// WithCodeowners records what GitHub reported about the CODEOWNERS file.
func (b *AuditResultBuilder) WithCodeowners(codeowners entities.Codeowners) *AuditResultBuilder {
	b.audit.Codeowners = &codeowners
	b.audit.CodeownersError = ""
	return b
}

// WithCodeownersError mimics a CODEOWNERS read that failed, which leaves
// Codeowners nil.
func (b *AuditResultBuilder) WithCodeownersError(msg string) *AuditResultBuilder {
	b.audit.Codeowners = nil
	b.audit.CodeownersError = msg
	return b
}

// WithCodeScans records the code scanning tools the rules in force on the
// default branch require, each with what it left there.
func (b *AuditResultBuilder) WithCodeScans(scans ...entities.RequiredCodeScan) *AuditResultBuilder {
	b.audit.CodeScans = append([]entities.RequiredCodeScan{}, scans...)
	b.audit.CodeScansError = ""
	return b
}

// WithCodeScansError mimics a read of those rules that failed, which leaves
// CodeScans nil.
func (b *AuditResultBuilder) WithCodeScansError(msg string) *AuditResultBuilder {
	b.audit.CodeScans = nil
	b.audit.CodeScansError = msg
	return b
}

func (b *AuditResultBuilder) WithRepository(repo entities.Repository) *AuditResultBuilder {
	b.audit.Repository = repo
	return b
}

func (b *AuditResultBuilder) WithSecurity(security entities.SecuritySettings) *AuditResultBuilder {
	b.audit.Security = security
	return b
}

// WithActionsEnabled pins the repository-level GitHub Actions switch to a
// known state. Call it after WithSecurity, which replaces the whole
// security snapshot.
func (b *AuditResultBuilder) WithActionsEnabled(enabled bool) *AuditResultBuilder {
	b.audit.Security.ActionsEnabled = &enabled
	return b
}

// WithActionsUnknown mimics a permissions read that failed, which the
// audit must report rather than treat as disabled.
func (b *AuditResultBuilder) WithActionsUnknown() *AuditResultBuilder {
	b.audit.Security.ActionsEnabled = nil
	return b
}

// WithImmutableReleases pins the immutable releases setting to a known
// state. Call it after WithSecurity, which replaces the whole security
// snapshot.
func (b *AuditResultBuilder) WithImmutableReleases(enabled bool) *AuditResultBuilder {
	b.audit.Security.ImmutableReleases = &enabled
	return b
}

// WithImmutableReleasesUnknown mimics a read of the setting that failed,
// which the audit must report rather than treat as on or off.
func (b *AuditResultBuilder) WithImmutableReleasesUnknown() *AuditResultBuilder {
	b.audit.Security.ImmutableReleases = nil
	return b
}

func (b *AuditResultBuilder) WithBranchProtection(protection entities.BranchProtection) *AuditResultBuilder {
	b.audit.BranchProtection = protection
	return b
}

func (b *AuditResultBuilder) WithoutRuleset() *AuditResultBuilder {
	b.audit.Ruleset = nil
	return b
}

func (b *AuditResultBuilder) WithRuleset(rs *entities.Ruleset) *AuditResultBuilder {
	b.audit.Ruleset = rs
	return b
}

// WithGateChecks records the CI gate checks every recent merge that
// carried a gate carried, read from DesiredGateSampleSize of them unless
// WithPartialGateChecks says otherwise. With no arguments, recent merges
// were read and no gate was on all of them, or on any.
func (b *AuditResultBuilder) WithGateChecks(contexts ...string) *AuditResultBuilder {
	b.audit.GateChecks = append([]string{}, contexts...)
	if b.audit.GatePullRequests == 0 && len(contexts) > 0 {
		b.audit.GatePullRequests = entities.DesiredGateSampleSize
	}
	if b.audit.MergedPullRequests == 0 {
		b.audit.MergedPullRequests = entities.DesiredGateSampleSize
	}
	return b
}

// WithNoMergedPullRequests mimics a read of a repository that never
// merged a pull request: nothing to read the gate from.
func (b *AuditResultBuilder) WithNoMergedPullRequests() *AuditResultBuilder {
	b.audit.GateChecks = []string{}
	b.audit.PartialGateChecks = []entities.PartialGateCheck{}
	b.audit.GatePullRequests = 0
	b.audit.MergedPullRequests = 0
	return b
}

// WithPartialGateChecks records gate checks only some of the
// `pullRequests` recent merges carried, which the ruleset must not require.
func (b *AuditResultBuilder) WithPartialGateChecks(
	pullRequests int,
	partial ...entities.PartialGateCheck,
) *AuditResultBuilder {
	b.audit.GatePullRequests = pullRequests
	b.audit.MergedPullRequests = max(b.audit.MergedPullRequests, pullRequests)
	b.audit.PartialGateChecks = append([]entities.PartialGateCheck{}, partial...)
	return b
}

// WithGateChecksError mimics a check-run read that failed, which leaves
// GateChecks nil.
func (b *AuditResultBuilder) WithGateChecksError(msg string) *AuditResultBuilder {
	b.audit.GateChecks = nil
	b.audit.GateChecksError = msg
	return b
}

// WithRequiredStatusChecks sets the checks the seeded ruleset requires.
// Call it after WithRuleset, which replaces the whole ruleset.
func (b *AuditResultBuilder) WithRequiredStatusChecks(checks ...entities.RequiredStatusCheck) *AuditResultBuilder {
	b.audit.Ruleset.RequiredStatusChecks = checks
	return b
}

func (b *AuditResultBuilder) WithAuditError(msg string) *AuditResultBuilder {
	b.audit.AuditError = msg
	return b
}

func (b *AuditResultBuilder) Build() entities.AuditResult {
	return b.audit
}
