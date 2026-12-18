package entities_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
)

func TestRulesetHasAllowedMergeMethods(t *testing.T) {
	t.Parallel()

	t.Run("should report compliant when the method set matches exactly", func(t *testing.T) {
		t.Parallel()
		// given
		ruleset := entities.Ruleset{AllowedMergeMethods: []string{"merge"}}

		// when
		compliant := ruleset.HasAllowedMergeMethods([]string{"merge"})

		// then
		assert.True(t, compliant)
	})

	t.Run("should report compliant regardless of order", func(t *testing.T) {
		t.Parallel()
		// given
		ruleset := entities.Ruleset{AllowedMergeMethods: []string{"squash", "merge"}}

		// when
		compliant := ruleset.HasAllowedMergeMethods([]string{"merge", "squash"})

		// then
		assert.True(t, compliant)
	})

	t.Run("should reject a superset that still permits rebase", func(t *testing.T) {
		t.Parallel()
		// given — the exact drift the policy exists to catch: `rebase` left
		// in the list is the fast-forward merge path.
		ruleset := entities.Ruleset{AllowedMergeMethods: []string{"merge", "rebase"}}

		// when
		compliant := ruleset.HasAllowedMergeMethods([]string{"merge"})

		// then
		assert.False(t, compliant)
	})

	t.Run("should reject the wrong single method", func(t *testing.T) {
		t.Parallel()
		// given
		ruleset := entities.Ruleset{AllowedMergeMethods: []string{"rebase"}}

		// when
		compliant := ruleset.HasAllowedMergeMethods([]string{"merge"})

		// then
		assert.False(t, compliant)
	})

	t.Run("should reject a nil list, meaning no pull_request rule exists", func(t *testing.T) {
		t.Parallel()
		// given
		ruleset := entities.Ruleset{AllowedMergeMethods: nil}

		// when
		compliant := ruleset.HasAllowedMergeMethods([]string{"merge"})

		// then
		assert.False(t, compliant)
	})
}

func TestRulesetIsCompliant(t *testing.T) {
	t.Parallel()

	compliant := func() entities.Ruleset {
		return entities.Ruleset{
			Name:                entities.DesiredRulesetName,
			Enforcement:         "active",
			HasNonFastForward:   true,
			AllowedMergeMethods: entities.DesiredAllowedMergeMethods(),
			IncludedRefs:        []string{"refs/heads/main"},
			AdminBypass:         true,
			// The policy's code-owner review.
			RequireCodeOwnerReview: entities.DesiredCodeOwnerReview,
		}
	}

	t.Run("should be compliant when every part of the policy is satisfied", func(t *testing.T) {
		t.Parallel()
		// given
		ruleset := compliant()

		// when
		result := ruleset.IsCompliant("main")

		// then
		assert.True(t, result)
	})

	t.Run("should not be compliant when the merge methods still allow rebase", func(t *testing.T) {
		t.Parallel()
		// given — force-push protection is on, so a check that only looked
		// at non_fast_forward would wrongly pass this.
		ruleset := compliant()
		ruleset.AllowedMergeMethods = []string{"merge", "rebase"}

		// when
		result := ruleset.IsCompliant("main")

		// then
		assert.False(t, result)
	})

	t.Run("should not be compliant when the pull_request rule is missing", func(t *testing.T) {
		t.Parallel()
		// given
		ruleset := compliant()
		ruleset.AllowedMergeMethods = nil

		// when
		result := ruleset.IsCompliant("main")

		// then
		assert.False(t, result)
	})

	t.Run("should not be compliant when it targets main but the default branch is another", func(t *testing.T) {
		t.Parallel()
		// given — a fork whose default branch is `master` and has no `main`:
		// a ruleset on refs/heads/main protects nothing there.
		ruleset := compliant()

		// when
		result := ruleset.IsCompliant("master")

		// then
		assert.False(t, result)
	})

	t.Run("should be compliant when it targets a fork's own default branch", func(t *testing.T) {
		t.Parallel()
		// given
		ruleset := compliant()
		ruleset.IncludedRefs = []string{"refs/heads/reworked"}

		// when
		result := ruleset.IsCompliant("reworked")

		// then
		assert.True(t, result)
	})

	t.Run("should not be compliant when non_fast_forward is missing", func(t *testing.T) {
		t.Parallel()
		// given
		ruleset := compliant()
		ruleset.HasNonFastForward = false

		// when
		result := ruleset.IsCompliant("main")

		// then
		assert.False(t, result)
	})

	t.Run("should leave code-owner review to the repository it protects", func(t *testing.T) {
		t.Parallel()
		// given — required on a repository of our own, exempt on a fork: the
		// ruleset alone cannot tell (AuditResult.RequiresCodeOwnerReview).
		ruleset := compliant()
		ruleset.RequireCodeOwnerReview = false

		// when
		result := ruleset.IsCompliant("main")

		// then
		assert.True(t, result)
	})
}

func TestDesiredAllowedMergeMethods(t *testing.T) {
	t.Parallel()

	t.Run("should allow merge commits and nothing else", func(t *testing.T) {
		t.Parallel()
		// given / when
		methods := entities.DesiredAllowedMergeMethods()

		// then — rebase and squash are both fast-forward shapes; either one
		// present here defeats the policy.
		assert.Equal(t, []string{"merge"}, methods)
	})

	t.Run("should return a fresh slice each call so callers cannot mutate the policy", func(t *testing.T) {
		t.Parallel()
		// given
		first := entities.DesiredAllowedMergeMethods()

		// when
		first[0] = "rebase"

		// then
		assert.Equal(t, []string{"merge"}, entities.DesiredAllowedMergeMethods())
	})
}

func TestRulesetTargetsBranch(t *testing.T) {
	t.Parallel()

	t.Run("should target the branch when its ref is included", func(t *testing.T) {
		t.Parallel()
		// given
		ruleset := entities.Ruleset{IncludedRefs: []string{"refs/heads/master"}}

		// when
		result := ruleset.TargetsBranch("master")

		// then
		assert.True(t, result)
	})

	t.Run("should target any branch when the default-branch pattern is included", func(t *testing.T) {
		t.Parallel()
		// given — `~DEFAULT_BRANCH` follows the default branch under any name.
		ruleset := entities.Ruleset{IncludedRefs: []string{entities.DefaultBranchRefPattern}}

		// when
		result := ruleset.TargetsBranch("reworked")

		// then
		assert.True(t, result)
	})

	t.Run("should not target the branch when only another ref is included", func(t *testing.T) {
		t.Parallel()
		// given
		ruleset := entities.Ruleset{IncludedRefs: []string{"refs/heads/main"}}

		// when
		result := ruleset.TargetsBranch("master")

		// then
		assert.False(t, result)
	})

	t.Run("should not target the branch when the include list is empty", func(t *testing.T) {
		t.Parallel()
		// given
		ruleset := entities.Ruleset{}

		// when
		result := ruleset.TargetsBranch("main")

		// then
		assert.False(t, result)
	})
}

func TestRulesetRequiresStatusChecks(t *testing.T) {
	t.Parallel()

	gate := entities.RequiredStatusCheck{Context: "default / gate", IntegrationID: entities.GitHubActionsAppID}
	checksGate := entities.RequiredStatusCheck{Context: "checks / gate", IntegrationID: entities.GitHubActionsAppID}

	t.Run("should report compliant when the checks match exactly, in any order", func(t *testing.T) {
		t.Parallel()
		// given
		ruleset := entities.Ruleset{RequiredStatusChecks: []entities.RequiredStatusCheck{gate, checksGate}}

		// when
		compliant := ruleset.RequiresStatusChecks([]entities.RequiredStatusCheck{checksGate, gate})

		// then
		assert.True(t, compliant)
	})

	t.Run("should reject a ruleset with no required_status_checks rule", func(t *testing.T) {
		t.Parallel()
		// given
		ruleset := entities.Ruleset{}

		// when
		compliant := ruleset.RequiresStatusChecks([]entities.RequiredStatusCheck{gate})

		// then
		assert.False(t, compliant)
	})

	t.Run("should reject a superset that still requires a check CI no longer reports", func(t *testing.T) {
		t.Parallel()
		// given — a caller job renamed from `default` to `ci`: the old name
		// would hold every pull request forever.
		renamed := entities.RequiredStatusCheck{Context: "ci / gate", IntegrationID: entities.GitHubActionsAppID}
		ruleset := entities.Ruleset{RequiredStatusChecks: []entities.RequiredStatusCheck{gate, renamed}}

		// when
		compliant := ruleset.RequiresStatusChecks([]entities.RequiredStatusCheck{renamed})

		// then
		assert.False(t, compliant)
	})

	t.Run("should reject a check any source can satisfy", func(t *testing.T) {
		t.Parallel()
		// given — no integration_id: a commit status of the same name, which
		// anyone with write access can post, would satisfy it.
		ruleset := entities.Ruleset{RequiredStatusChecks: []entities.RequiredStatusCheck{{Context: "default / gate"}}}

		// when
		compliant := ruleset.RequiresStatusChecks([]entities.RequiredStatusCheck{gate})

		// then
		assert.False(t, compliant)
	})

	t.Run("should reject the strict up-to-date policy", func(t *testing.T) {
		t.Parallel()
		// given
		ruleset := entities.Ruleset{
			RequiredStatusChecks: []entities.RequiredStatusCheck{gate},
			StrictStatusChecks:   true,
		}

		// when
		compliant := ruleset.RequiresStatusChecks([]entities.RequiredStatusCheck{gate})

		// then
		assert.False(t, compliant)
	})
}

func TestRulesetRequiredStatusChecksLabel(t *testing.T) {
	t.Parallel()

	t.Run("should render none when the ruleset requires no check", func(t *testing.T) {
		t.Parallel()
		// given
		ruleset := entities.Ruleset{}

		// when
		label := ruleset.RequiredStatusChecksLabel()

		// then
		assert.Equal(t, "none", label)
	})

	t.Run("should sort the checks and mark every source that is not GitHub Actions", func(t *testing.T) {
		t.Parallel()
		// given
		ruleset := entities.Ruleset{
			RequiredStatusChecks: []entities.RequiredStatusCheck{
				{Context: "default / gate", IntegrationID: entities.GitHubActionsAppID},
				{Context: "SonarCloud Code Analysis", IntegrationID: 12526},
				{Context: "checks / gate"},
			},
			StrictStatusChecks: true,
		}

		// when
		label := ruleset.RequiredStatusChecksLabel()

		// then
		assert.Equal(t, "SonarCloud Code Analysis@12526+checks / gate@any+default / gate (strict)", label)
	})
}
