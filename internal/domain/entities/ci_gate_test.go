package entities_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
)

func TestGateChecks(t *testing.T) {
	t.Parallel()

	t.Run("should keep only the gate checks, sorted and without duplicates", func(t *testing.T) {
		t.Parallel()
		// given — a repository whose CI calls two shared workflows.
		names := []string{
			"default / go / tests > test:all",
			"default / gate",
			"checks / gate",
			"default / gate",
			"claude-review / claude-review",
		}

		// when
		gates := entities.GateChecks(names)

		// then
		assert.Equal(t, []string{"checks / gate", "default / gate"}, gates)
	})

	t.Run("should return an empty, non-nil list when no check is a gate", func(t *testing.T) {
		t.Parallel()
		// given — every pull request before the shared pipelines ran a gate.
		names := []string{"default / go / tests > test:all"}

		// when
		gates := entities.GateChecks(names)

		// then
		assert.NotNil(t, gates, "a read that found no gate must not look like a read that never happened")
		assert.Empty(t, gates)
	})
}

func TestDesiredGateStatusChecks(t *testing.T) {
	t.Parallel()

	t.Run("should pin every gate check to GitHub Actions", func(t *testing.T) {
		t.Parallel()
		// given
		contexts := []string{"checks / gate", "default / gate"}

		// when
		checks := entities.DesiredGateStatusChecks(contexts)

		// then
		assert.Equal(t, []entities.RequiredStatusCheck{
			{Context: "checks / gate", IntegrationID: entities.GitHubActionsAppID},
			{Context: "default / gate", IntegrationID: entities.GitHubActionsAppID},
		}, checks)
	})

	t.Run("should return nil when there is no gate check", func(t *testing.T) {
		t.Parallel()
		// given
		var contexts []string

		// when
		checks := entities.DesiredGateStatusChecks(contexts)

		// then
		assert.Nil(t, checks)
	})
}

func TestSplitGateChecks(t *testing.T) {
	t.Parallel()

	t.Run("should require only the gate checks every recent merge carried", func(t *testing.T) {
		t.Parallel()
		// given — the job calling `build` has a job-level `if:` that skipped
		// it, gate included, on #2; #3 reports its gate twice (a re-run).
		pullRequests := []entities.MergedPullRequestChecks{
			{Number: 3, CheckRuns: []string{"checks / gate", "build / gate", "build / gate"}},
			{Number: 2, CheckRuns: []string{"checks / gate", "checks / go / tests > test:all"}},
			{Number: 1, CheckRuns: []string{"build / gate", "checks / gate"}},
		}

		// when
		common, partial := entities.SplitGateChecks(pullRequests)

		// then
		assert.Equal(t, []string{"checks / gate"}, common)
		assert.Equal(t, []entities.PartialGateCheck{{Context: "build / gate", PullRequests: 2}}, partial)
	})

	t.Run("should require nothing when one recent merge carried no gate", func(t *testing.T) {
		t.Parallel()
		// given — #2 merged without CI running on it.
		pullRequests := []entities.MergedPullRequestChecks{
			{Number: 2, CheckRuns: []string{}},
			{Number: 1, CheckRuns: []string{"default / gate"}},
		}

		// when
		common, partial := entities.SplitGateChecks(pullRequests)

		// then
		assert.Empty(t, common)
		assert.Equal(t, []entities.PartialGateCheck{{Context: "default / gate", PullRequests: 1}}, partial)
	})

	t.Run("should require every gate when only one pull request was merged", func(t *testing.T) {
		t.Parallel()
		// given
		pullRequests := []entities.MergedPullRequestChecks{
			{Number: 1, CheckRuns: []string{"default / gate", "checks / gate"}},
		}

		// when
		common, partial := entities.SplitGateChecks(pullRequests)

		// then
		assert.Equal(t, []string{"checks / gate", "default / gate"}, common)
		assert.Empty(t, partial)
	})

	t.Run("should return two empty, non-nil lists when nothing was merged", func(t *testing.T) {
		t.Parallel()
		// given
		var pullRequests []entities.MergedPullRequestChecks

		// when
		common, partial := entities.SplitGateChecks(pullRequests)

		// then
		assert.NotNil(t, common)
		assert.Empty(t, common)
		assert.NotNil(t, partial)
		assert.Empty(t, partial)
	})
}
