package entities_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/test/domain/builders"
)

func TestAuditResultComputeIssuesForCodeOwners(t *testing.T) {
	t.Parallel()

	t.Run("should flag codeowners=missing when GitHub found no CODEOWNERS file", func(t *testing.T) {
		t.Parallel()
		// given — every public repository of our own on 2026-12-17.
		audit := builders.NewAuditResultBuilder().WithCodeowners(entities.Codeowners{Present: false}).Build()

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Equal(t, []string{"codeowners=missing"}, issues)
	})

	t.Run("should flag codeowners=invalid when GitHub found errors in the file", func(t *testing.T) {
		t.Parallel()
		// given
		audit := builders.NewAuditResultBuilder().WithCodeowners(entities.Codeowners{
			Present: true,
			Errors:  []string{".github/CODEOWNERS:1: Unknown owner"},
		}).Build()

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Equal(t, []string{"codeowners=invalid"}, issues)
	})

	t.Run("should flag codeowners=unknown when the file could not be read", func(t *testing.T) {
		t.Parallel()
		// given — the same posture as dependabot_alerts: an unreadable state
		// shows up as drift, never as compliance.
		audit := builders.NewAuditResultBuilder().WithCodeownersError("502 Bad Gateway").Build()

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Equal(t, []string{"codeowners=unknown"}, issues)
		assert.Empty(t, audit.AuditError)
	})

	t.Run("should not check CODEOWNERS on a fork or a private repository", func(t *testing.T) {
		t.Parallel()
		// given — a fork's CODEOWNERS is its upstream's; private repositories
		// skip the protection rules altogether.
		fork := builders.NewAuditResultBuilder().
			WithRepository(builders.NewRepositoryBuilder().WithCompliantSettings().AsFork().Build()).
			WithActionsEnabled(false).
			WithCodeowners(entities.Codeowners{Present: false}).
			Build()
		private := builders.NewAuditResultBuilder().
			WithRepository(builders.NewRepositoryBuilder().WithCompliantSettings().AsPrivate().Build()).
			WithCodeowners(entities.Codeowners{Present: false}).
			Build()

		// when
		forkIssues := fork.ComputeIssues()
		privateIssues := private.ComputeIssues()

		// then
		assert.NotContains(t, forkIssues, "codeowners=missing")
		assert.NotContains(t, privateIssues, "codeowners=missing")
		assert.Equal(t, entities.CodeownersStateNotCovered, fork.CodeownersState())
		assert.Equal(t, entities.CodeownersStateNotCovered, private.CodeownersState())
	})

	t.Run("should flag ruleset_code_owner_review=missing when any approval counts", func(t *testing.T) {
		t.Parallel()
		// given — every ruleset phase 4 wrote before the policy required it.
		audit := builders.NewAuditResultBuilder().Build()
		audit.Ruleset.RequireCodeOwnerReview = false

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Equal(t, []string{"ruleset_code_owner_review=missing"}, issues)
		assert.False(t, audit.IsRulesetCompliant(), "phase 4 must rewrite what the audit flags")
	})
}

func TestAuditResultRequiresCodeOwnerReview(t *testing.T) {
	t.Parallel()

	t.Run("should require code-owner review on a repository of our own", func(t *testing.T) {
		t.Parallel()
		// given
		audit := builders.NewAuditResultBuilder().Build()

		// when
		required := audit.RequiresCodeOwnerReview()

		// then
		assert.True(t, required)
	})

	t.Run("should neither require nor flag code-owner review on a fork", func(t *testing.T) {
		t.Parallel()
		// given — a fork's CODEOWNERS is its upstream's, so requiring it
		// would make upstream people the only approvers that count.
		audit := builders.NewAuditResultBuilder().
			WithRepository(builders.NewRepositoryBuilder().WithCompliantSettings().AsFork().Build()).
			WithActionsEnabled(false).
			Build()
		audit.Ruleset.RequireCodeOwnerReview = false

		// when
		required := audit.RequiresCodeOwnerReview()
		issues := audit.ComputeIssues()

		// then
		assert.False(t, required)
		assert.Empty(t, issues)
		assert.True(t, audit.IsRulesetCompliant())
	})
}

func TestAuditResultCodeownersState(t *testing.T) {
	t.Parallel()

	t.Run("should classify every state the summary counts", func(t *testing.T) {
		t.Parallel()
		// given
		cases := map[string]entities.AuditResult{
			entities.CodeownersStatePresent: builders.NewAuditResultBuilder().Build(),
			entities.CodeownersStateMissing: builders.NewAuditResultBuilder().
				WithCodeowners(entities.Codeowners{Present: false}).Build(),
			entities.CodeownersStateInvalid: builders.NewAuditResultBuilder().
				WithCodeowners(entities.Codeowners{Present: true, Errors: []string{"x"}}).Build(),
			entities.CodeownersStateUnknown: builders.NewAuditResultBuilder().WithCodeownersError("boom").Build(),
			entities.CodeownersStateNotCovered: builders.NewAuditResultBuilder().
				WithBranchProtection(entities.BranchProtection{Available: false}).Build(),
		}

		for want, audit := range cases {
			// when
			state := audit.CodeownersState()

			// then
			assert.Equal(t, want, state)
		}
	})
}
