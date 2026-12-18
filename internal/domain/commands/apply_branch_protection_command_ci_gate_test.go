package commands_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/commands"
	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/test/domain/builders"
	doubles "github.com/rios0rios0/config-automation/test/domain/doubles/repositories"
)

// gateCheck is the required check phase 4 writes for `default / gate`.
func gateCheck() entities.RequiredStatusCheck {
	return entities.RequiredStatusCheck{Context: "default / gate", IntegrationID: entities.GitHubActionsAppID}
}

// applyProtection runs phase 4 over one audit and returns the double.
func applyProtection(t *testing.T, audit entities.AuditResult) *doubles.InMemoryBranchProtectionsRepository {
	t.Helper()

	protectionRepo := doubles.NewInMemoryBranchProtectionsRepository()
	command := commands.NewApplyBranchProtectionCommand(protectionRepo)
	command.Execute(
		context.TODO(),
		commands.ApplyBranchProtectionInput{Owner: "rios0rios0", Audits: []entities.AuditResult{audit}},
		commands.ApplyBranchProtectionListeners{
			OnSuccess: func(_, _ int) {},
			OnError:   func(name string, err error) { t.Fatalf("unexpected error on %s: %v", name, err) },
		},
	)
	return protectionRepo
}

func TestApplyBranchProtectionCommandCIGate(t *testing.T) {
	t.Parallel()

	t.Run("should update the ruleset by ID to require the gate every recent merge carried", func(t *testing.T) {
		t.Parallel()
		// given — every hardened repository once the shared pipelines run a
		// gate: the ruleset exists, so creating it would hit `422 Name must be unique`.
		audit := builders.NewAuditResultBuilder().WithGateChecks("default / gate").Build()

		// when
		protectionRepo := applyProtection(t, audit)

		// then
		assert.Equal(t, []string{audit.Repository.Name}, protectionRepo.RulesetsUpdated)
		assert.Empty(t, protectionRepo.RulesetsCreated)
		assert.Empty(t, protectionRepo.ProtectionSaves, "classic protection was compliant")
		require.Len(t, protectionRepo.SavedRulesets, 1)
		assert.Equal(
			t,
			[]entities.RequiredStatusCheck{gateCheck()},
			protectionRepo.SavedRulesets[0].RequiredStatusChecks,
		)
		assert.Equal(t, []string{"merge"}, protectionRepo.SavedRulesets[0].AllowedMergeMethods)
	})

	t.Run("should create the ruleset with the gate when there is none", func(t *testing.T) {
		t.Parallel()
		// given
		audit := builders.NewAuditResultBuilder().WithoutRuleset().WithGateChecks("default / gate").Build()

		// when
		protectionRepo := applyProtection(t, audit)

		// then
		assert.Equal(t, []string{audit.Repository.Name}, protectionRepo.RulesetsCreated)
		require.Len(t, protectionRepo.SavedRulesets, 1)
		assert.Equal(
			t,
			[]entities.RequiredStatusCheck{gateCheck()},
			protectionRepo.SavedRulesets[0].RequiredStatusChecks,
		)
	})

	t.Run("should leave a ruleset that already requires the gate alone", func(t *testing.T) {
		t.Parallel()
		// given
		audit := builders.NewAuditResultBuilder().
			WithGateChecks("default / gate").
			WithRequiredStatusChecks(gateCheck()).
			Build()

		// when
		protectionRepo := applyProtection(t, audit)

		// then
		assert.Empty(t, protectionRepo.SavedRulesets)
	})

	t.Run("should carry the required gate forward when the checks could not be read", func(t *testing.T) {
		t.Parallel()
		// given — the check runs could not be read, and the ruleset drifted
		// on its merge methods: a rewrite on a read that never happened
		// must keep the gate.
		drifted := &entities.Ruleset{
			ID:                   4242,
			Name:                 entities.DesiredRulesetName,
			Enforcement:          "active",
			HasNonFastForward:    true,
			AllowedMergeMethods:  []string{"merge", "rebase"},
			IncludedRefs:         []string{entities.BranchRef(entities.DesiredDefaultBranch)},
			AdminBypass:          true,
			RequiredStatusChecks: []entities.RequiredStatusCheck{gateCheck()},
		}
		audit := builders.NewAuditResultBuilder().WithRuleset(drifted).WithGateChecksError("502 Bad Gateway").Build()

		// when
		protectionRepo := applyProtection(t, audit)

		// then
		require.Len(t, protectionRepo.SavedRulesets, 1)
		assert.Equal(
			t,
			[]entities.RequiredStatusCheck{gateCheck()},
			protectionRepo.SavedRulesets[0].RequiredStatusChecks,
		)
		assert.Equal(t, []string{"merge"}, protectionRepo.SavedRulesets[0].AllowedMergeMethods)
	})

	t.Run("should drop a required gate that one of the recent merges did not carry", func(t *testing.T) {
		t.Parallel()
		// given — a job-level `if:` skipped the gate on one pull request,
		// which only an admin bypass could merge: every other one would wait.
		audit := builders.NewAuditResultBuilder().
			WithGateChecks().
			WithPartialGateChecks(5, entities.PartialGateCheck{Context: "default / gate", PullRequests: 4}).
			WithRequiredStatusChecks(gateCheck()).
			Build()

		// when
		protectionRepo := applyProtection(t, audit)

		// then
		assert.Equal(t, []string{audit.Repository.Name}, protectionRepo.RulesetsUpdated)
		require.Len(t, protectionRepo.SavedRulesets, 1)
		assert.Nil(t, protectionRepo.SavedRulesets[0].RequiredStatusChecks)
	})

	t.Run("should not rewrite the ruleset only because the gate checks could not be read", func(t *testing.T) {
		t.Parallel()
		// given
		audit := builders.NewAuditResultBuilder().WithGateChecksError("502 Bad Gateway").Build()

		// when
		protectionRepo := applyProtection(t, audit)

		// then
		assert.Empty(t, protectionRepo.SavedRulesets)
	})

	t.Run("should rewrite the ruleset exactly when the audit reports a ruleset issue", func(t *testing.T) {
		t.Parallel()
		// given — the report and phase 4 must never disagree: a ruleset
		// issue phase 4 skips keeps the audit red forever, and a rewrite the
		// audit does not ask for changes a compliant repository.
		cases := map[string]entities.AuditResult{
			"compliant":         builders.NewAuditResultBuilder().Build(),
			"gate not required": builders.NewAuditResultBuilder().WithGateChecks("default / gate").Build(),
			"gate required": builders.NewAuditResultBuilder().
				WithGateChecks("default / gate").WithRequiredStatusChecks(gateCheck()).Build(),
			"renamed caller job": builders.NewAuditResultBuilder().
				WithGateChecks("ci / gate").WithRequiredStatusChecks(gateCheck()).Build(),
			"no gate found, one required": builders.NewAuditResultBuilder().
				WithGateChecks().WithRequiredStatusChecks(gateCheck()).Build(),
			"required gate skipped by one merge": builders.NewAuditResultBuilder().
				WithGateChecks().
				WithPartialGateChecks(5,
					entities.PartialGateCheck{Context: "ci / gate", PullRequests: 1},
					entities.PartialGateCheck{Context: "default / gate", PullRequests: 4},
				).
				WithRequiredStatusChecks(gateCheck()).Build(),
			"nothing merged, one required": builders.NewAuditResultBuilder().
				WithNoMergedPullRequests().WithRequiredStatusChecks(gateCheck()).Build(),
			"gate unreadable": builders.NewAuditResultBuilder().WithGateChecksError("boom").Build(),
			"no ruleset":      builders.NewAuditResultBuilder().WithoutRuleset().WithGateChecks().Build(),
			"code-owner review off": builders.NewAuditResultBuilder().WithRuleset(&entities.Ruleset{
				ID: 1, Name: entities.DesiredRulesetName, HasNonFastForward: true,
				AllowedMergeMethods: entities.DesiredAllowedMergeMethods(),
				IncludedRefs:        []string{entities.BranchRef(entities.DesiredDefaultBranch)}, AdminBypass: true,
			}).Build(),
			"CODEOWNERS missing": builders.NewAuditResultBuilder().
				WithCodeowners(entities.Codeowners{Present: false}).Build(),
			"fork without code-owner review": builders.NewAuditResultBuilder().
				WithRepository(builders.NewRepositoryBuilder().WithCompliantSettings().AsFork().Build()).
				WithActionsEnabled(false).
				WithRuleset(&entities.Ruleset{
					ID: 1, Name: entities.DesiredRulesetName, HasNonFastForward: true,
					AllowedMergeMethods: entities.DesiredAllowedMergeMethods(),
					IncludedRefs:        []string{entities.BranchRef(entities.DesiredDefaultBranch)}, AdminBypass: true,
				}).Build(),
		}

		for name, audit := range cases {
			rulesetIssue := false
			for _, issue := range audit.ComputeIssues() {
				rulesetIssue = rulesetIssue || strings.HasPrefix(issue, "ruleset_")
			}

			// when
			protectionRepo := applyProtection(t, audit)

			// then
			assert.Equal(t, rulesetIssue, len(protectionRepo.SavedRulesets) == 1, name)
		}
	})
}
