package entities_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/test/domain/builders"
)

// actionsGate is the required check phase 4 writes for `default / gate`.
func actionsGate() entities.RequiredStatusCheck {
	return entities.RequiredStatusCheck{Context: "default / gate", IntegrationID: entities.GitHubActionsAppID}
}

func TestAuditResultComputeIssuesForTheCIGate(t *testing.T) {
	t.Parallel()

	t.Run(
		"should flag ruleset_required_checks when every recent merge carried an unrequired gate",
		func(t *testing.T) {
			t.Parallel()
			// given
			audit := builders.NewAuditResultBuilder().WithGateChecks("default / gate").Build()

			// when
			issues := audit.ComputeIssues()

			// then
			assert.Equal(t, []string{"ruleset_required_checks=none(want default / gate)"}, issues)
		},
	)

	t.Run("should return no issues when the ruleset requires the gate the pull request carried", func(t *testing.T) {
		t.Parallel()
		// given
		audit := builders.NewAuditResultBuilder().
			WithGateChecks("default / gate").
			WithRequiredStatusChecks(actionsGate()).
			Build()

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Empty(t, issues)
	})

	t.Run("should flag a required gate that any source can satisfy", func(t *testing.T) {
		t.Parallel()
		// given — required without integration_id, e.g. set by hand.
		audit := builders.NewAuditResultBuilder().
			WithGateChecks("default / gate").
			WithRequiredStatusChecks(entities.RequiredStatusCheck{Context: "default / gate"}).
			Build()

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Equal(t, []string{"ruleset_required_checks=default / gate@any(want default / gate)"}, issues)
	})

	t.Run("should flag a gate left required under a caller job that was renamed", func(t *testing.T) {
		t.Parallel()
		// given
		audit := builders.NewAuditResultBuilder().
			WithGateChecks("ci / gate").
			WithRequiredStatusChecks(actionsGate()).
			Build()

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Equal(t, []string{"ruleset_required_checks=default / gate(want ci / gate)"}, issues)
	})

	t.Run("should return no issues when no recent merge carried a gate and none is required", func(t *testing.T) {
		t.Parallel()
		// given — every repository before the shared pipelines run a gate.
		audit := builders.NewAuditResultBuilder().WithGateChecks().Build()

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Empty(t, issues)
	})

	t.Run("should flag a required gate that one of the recent merges did not carry", func(t *testing.T) {
		t.Parallel()
		// given — the caller job was renamed and one pull request merged by
		// admin bypass under the new name: kept, the old name would hold
		// every pull request forever while the bypass hid it.
		audit := builders.NewAuditResultBuilder().
			WithGateChecks().
			WithPartialGateChecks(5,
				entities.PartialGateCheck{Context: "ci / gate", PullRequests: 1},
				entities.PartialGateCheck{Context: "default / gate", PullRequests: 4},
			).
			WithRequiredStatusChecks(actionsGate()).
			Build()

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Equal(t, []string{"ruleset_required_checks=default / gate(want none)"}, issues)
		assert.Equal(t, entities.GateStateDrifted, audit.GateState())
	})

	t.Run("should return no issues when the repository never merged a pull request", func(t *testing.T) {
		t.Parallel()
		// given — nothing to read the gate from says nothing about it.
		audit := builders.NewAuditResultBuilder().
			WithNoMergedPullRequests().
			WithRequiredStatusChecks(actionsGate()).
			Build()

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Empty(t, issues)
	})

	t.Run("should return no issues for a gate only some recent merges carried", func(t *testing.T) {
		t.Parallel()
		// given — requiring it would hold every pull request that skips it.
		audit := builders.NewAuditResultBuilder().
			WithGateChecks().
			WithPartialGateChecks(5, entities.PartialGateCheck{Context: "build / gate", PullRequests: 3}).
			Build()

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Empty(t, issues)
		assert.Equal(t, entities.GateStateNone, audit.GateState())
		assert.Nil(t, audit.DesiredRequiredStatusChecks())
	})

	t.Run("should return no issues when the gate checks could not be read", func(t *testing.T) {
		t.Parallel()
		// given
		audit := builders.NewAuditResultBuilder().WithGateChecksError("403 Forbidden").Build()

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Empty(t, issues)
	})

	t.Run("should not report the gate on a repository without a ruleset twice", func(t *testing.T) {
		t.Parallel()
		// given — a missing ruleset is one issue; phase 4 creates it with the gate.
		audit := builders.NewAuditResultBuilder().WithoutRuleset().WithGateChecks("default / gate").Build()

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Equal(t, []string{"ruleset_non_fast_forward=missing"}, issues)
	})

	t.Run("should skip the gate on a private repository", func(t *testing.T) {
		t.Parallel()
		// given
		repo := builders.NewRepositoryBuilder().WithCompliantSettings().AsPrivate().Build()
		audit := builders.NewAuditResultBuilder().WithRepository(repo).WithGateChecks("default / gate").Build()

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Empty(t, issues)
	})
}

func TestAuditResultDesiredRequiredStatusChecks(t *testing.T) {
	t.Parallel()

	t.Run("should require the gate checks the audit found, pinned to GitHub Actions", func(t *testing.T) {
		t.Parallel()
		// given — the ruleset still requires a name CI no longer reports.
		audit := builders.NewAuditResultBuilder().
			WithGateChecks("checks / gate", "default / gate").
			WithRequiredStatusChecks(entities.RequiredStatusCheck{Context: "old / gate"}).
			Build()

		// when
		checks := audit.DesiredRequiredStatusChecks()

		// then
		assert.Equal(t, []entities.RequiredStatusCheck{
			{Context: "checks / gate", IntegrationID: entities.GitHubActionsAppID},
			actionsGate(),
		}, checks)
	})

	t.Run("should require nothing when no gate was on every recent merge", func(t *testing.T) {
		t.Parallel()
		// given — one recent merge skipped the gate the ruleset requires.
		audit := builders.NewAuditResultBuilder().
			WithGateChecks().
			WithPartialGateChecks(5, entities.PartialGateCheck{Context: "default / gate", PullRequests: 4}).
			WithRequiredStatusChecks(actionsGate()).
			Build()

		// when
		checks := audit.DesiredRequiredStatusChecks()

		// then
		assert.Nil(t, checks)
	})

	t.Run("should carry the current checks forward when nothing was ever merged", func(t *testing.T) {
		t.Parallel()
		// given — a rewrite for another drift must not drop what the ruleset
		// requires on a read that had nothing to read.
		sonar := entities.RequiredStatusCheck{Context: "SonarCloud Code Analysis", IntegrationID: 12526}
		audit := builders.NewAuditResultBuilder().
			WithNoMergedPullRequests().
			WithRequiredStatusChecks(actionsGate(), sonar).
			Build()

		// when
		checks := audit.DesiredRequiredStatusChecks()

		// then
		assert.Equal(t, []entities.RequiredStatusCheck{actionsGate(), sonar}, checks)
		checks[0].Context = "mutated"
		assert.Equal(t, "default / gate", audit.Ruleset.RequiredStatusChecks[0].Context,
			"the carried list must be a copy")
	})

	t.Run("should carry the current checks forward when the gate checks could not be read", func(t *testing.T) {
		t.Parallel()
		// given
		audit := builders.NewAuditResultBuilder().
			WithGateChecksError("502 Bad Gateway").
			WithRequiredStatusChecks(actionsGate()).
			Build()

		// when
		checks := audit.DesiredRequiredStatusChecks()

		// then
		assert.Equal(t, []entities.RequiredStatusCheck{actionsGate()}, checks)
	})

	t.Run("should require nothing when there is neither a gate nor a ruleset", func(t *testing.T) {
		t.Parallel()
		// given
		audit := builders.NewAuditResultBuilder().WithoutRuleset().WithGateChecks().Build()

		// when
		checks := audit.DesiredRequiredStatusChecks()

		// then
		assert.Nil(t, checks)
	})
}

func TestAuditResultIsRulesetCompliant(t *testing.T) {
	t.Parallel()

	t.Run("should agree with the ruleset issues the audit reports", func(t *testing.T) {
		t.Parallel()
		// given — phase 4 decides on IsRulesetCompliant, the report on
		// ComputeIssues: if they disagree, the audit stays red over a
		// ruleset phase 4 never rewrites.
		cases := map[string]entities.AuditResult{
			"compliant": builders.NewAuditResultBuilder().Build(),
			"gate required": builders.NewAuditResultBuilder().
				WithGateChecks("default / gate").WithRequiredStatusChecks(actionsGate()).Build(),
			"gate not required": builders.NewAuditResultBuilder().WithGateChecks("default / gate").Build(),
			"gate from any source": builders.NewAuditResultBuilder().
				WithGateChecks("default / gate").
				WithRequiredStatusChecks(entities.RequiredStatusCheck{Context: "default / gate"}).Build(),
			"no gate found, one required": builders.NewAuditResultBuilder().
				WithGateChecks().WithRequiredStatusChecks(actionsGate()).Build(),
			"required gate skipped by one merge": builders.NewAuditResultBuilder().
				WithGateChecks().
				WithPartialGateChecks(5,
					entities.PartialGateCheck{Context: "ci / gate", PullRequests: 1},
					entities.PartialGateCheck{Context: "default / gate", PullRequests: 4},
				).
				WithRequiredStatusChecks(actionsGate()).Build(),
			"nothing merged, one required": builders.NewAuditResultBuilder().
				WithNoMergedPullRequests().WithRequiredStatusChecks(actionsGate()).Build(),
			"gate unreadable": builders.NewAuditResultBuilder().WithGateChecksError("boom").Build(),
			"merge methods drifted": builders.NewAuditResultBuilder().WithRuleset(&entities.Ruleset{
				ID: 1, Name: entities.DesiredRulesetName, HasNonFastForward: true,
				AllowedMergeMethods: []string{"merge", "rebase"},
				IncludedRefs:        []string{entities.BranchRef(entities.DesiredDefaultBranch)}, AdminBypass: true,
			}).Build(),
			"no ruleset": builders.NewAuditResultBuilder().WithoutRuleset().WithGateChecks("default / gate").Build(),
		}

		for name, audit := range cases {
			// when
			compliant := audit.IsRulesetCompliant()
			rulesetIssues := 0
			for _, issue := range audit.ComputeIssues() {
				if strings.HasPrefix(issue, "ruleset_") {
					rulesetIssues++
				}
			}

			// then
			assert.Equal(t, rulesetIssues == 0, compliant, name)
		}
	})
}

func TestAuditResultCoversCIGate(t *testing.T) {
	t.Parallel()

	t.Run("should cover a public repository of our own whose protection answers", func(t *testing.T) {
		t.Parallel()
		// given
		audit := builders.NewAuditResultBuilder().Build()

		// when
		covered := audit.CoversCIGate()

		// then
		assert.True(t, covered)
	})

	t.Run("should not cover a private repository, a fork, or one without protection", func(t *testing.T) {
		t.Parallel()
		// given
		private := builders.NewAuditResultBuilder().
			WithRepository(builders.NewRepositoryBuilder().AsPrivate().Build()).Build()
		fork := builders.NewAuditResultBuilder().
			WithRepository(builders.NewRepositoryBuilder().AsFork().Build()).Build()
		unavailable := builders.NewAuditResultBuilder().
			WithBranchProtection(entities.BranchProtection{Available: false}).Build()

		// when
		covered := []bool{private.CoversCIGate(), fork.CoversCIGate(), unavailable.CoversCIGate()}

		// then
		assert.Equal(t, []bool{false, false, false}, covered)
	})
}

func TestAuditResultGateState(t *testing.T) {
	t.Parallel()

	t.Run("should classify every state the summary counts", func(t *testing.T) {
		t.Parallel()
		// given
		cases := []struct {
			audit entities.AuditResult
			want  entities.GateState
		}{
			{
				builders.NewAuditResultBuilder().
					WithRepository(builders.NewRepositoryBuilder().AsFork().Build()).Build(),
				entities.GateStateNotCovered,
			},
			{builders.NewAuditResultBuilder().WithAuditError("boom").Build(), entities.GateStateNotCovered},
			{builders.NewAuditResultBuilder().WithGateChecksError("boom").Build(), entities.GateStateUnreadable},
			{builders.NewAuditResultBuilder().WithGateChecks().Build(), entities.GateStateNone},
			{builders.NewAuditResultBuilder().WithNoMergedPullRequests().Build(), entities.GateStateNone},
			{
				builders.NewAuditResultBuilder().WithGateChecks().WithRequiredStatusChecks(actionsGate()).Build(),
				entities.GateStateDrifted,
			},
			{
				builders.NewAuditResultBuilder().
					WithGateChecks("default / gate").WithRequiredStatusChecks(actionsGate()).Build(),
				entities.GateStateRequired,
			},
			{builders.NewAuditResultBuilder().WithGateChecks("default / gate").Build(), entities.GateStateDrifted},
		}

		for index, tc := range cases {
			// when
			state := tc.audit.GateState()

			// then
			require.Equal(t, tc.want, state, "case %d", index)
		}
	})
}
