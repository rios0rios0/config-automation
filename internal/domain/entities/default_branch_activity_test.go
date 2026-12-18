package entities_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/test/domain/builders"
)

func TestDefaultBranchActivityViolations(t *testing.T) {
	t.Parallel()

	policy := entities.DefaultBranchAuditPolicy{ForbiddenMergers: []string{"rios0rios0-bot"}}

	t.Run("should report a commit no merged pull request introduced as a direct push", func(t *testing.T) {
		t.Parallel()
		// given
		activity := builders.NewDefaultBranchActivityBuilder().
			WithCommit(builders.PushedCommit("abc1234def", "rios0rios0-bot", time.Hour)).
			Build()

		// when
		violations := activity.Violations(policy)

		// then
		require.Len(t, violations, 1)
		assert.Equal(t, entities.DefaultBranchRuleDirectPush, violations[0].Rule)
		assert.Equal(t, "abc1234def", violations[0].SHA)
		assert.Equal(t, "rios0rios0-bot", violations[0].Author)
		assert.Equal(t, "rios0rios0/example", violations[0].Repository.QualifiedName())
	})

	t.Run("should accept a commit a pull request merged into the default branch introduced", func(t *testing.T) {
		t.Parallel()
		// given
		activity := builders.NewDefaultBranchActivityBuilder().
			WithCommit(builders.MergedCommit("abc1234def", 12, time.Hour)).
			Build()

		// when
		violations := activity.Violations(policy)

		// then
		assert.Empty(t, violations)
	})

	t.Run("should leave a commit committed before the window to the previous run", func(t *testing.T) {
		t.Parallel()
		// given
		activity := builders.NewDefaultBranchActivityBuilder().
			WithCommit(builders.PushedCommit("abc1234def", "rios0rios0-bot", -time.Minute)).
			Build()

		// when
		violations := activity.Violations(policy)

		// then
		assert.Empty(t, violations)
	})

	t.Run("should report a pull request a forbidden account merged", func(t *testing.T) {
		t.Parallel()
		// given
		activity := builders.NewDefaultBranchActivityBuilder().
			WithMergedPullRequest(builders.PullRequestMergedBy(7, "rios0rios0-bot", time.Hour)).
			Build()

		// when
		violations := activity.Violations(policy)

		// then
		require.Len(t, violations, 1)
		assert.Equal(t, entities.DefaultBranchRuleMergedByBot, violations[0].Rule)
		assert.Equal(t, 7, violations[0].PullRequest)
		assert.Equal(t, "rios0rios0-bot", violations[0].MergedBy)
	})

	t.Run("should match a forbidden merger whatever its case", func(t *testing.T) {
		t.Parallel()
		// given
		activity := builders.NewDefaultBranchActivityBuilder().
			WithMergedPullRequest(builders.PullRequestMergedBy(7, "Rios0rios0-Bot", time.Hour)).
			Build()

		// when
		violations := activity.Violations(policy)

		// then
		require.Len(t, violations, 1)
	})

	t.Run("should accept a pull request the owner merged", func(t *testing.T) {
		t.Parallel()
		// given
		activity := builders.NewDefaultBranchActivityBuilder().
			WithMergedPullRequest(builders.PullRequestMergedBy(7, "rios0rios0", time.Hour)).
			Build()

		// when
		violations := activity.Violations(policy)

		// then
		assert.Empty(t, violations)
	})

	t.Run("should leave a merge before the window to the previous run", func(t *testing.T) {
		t.Parallel()
		// given
		activity := builders.NewDefaultBranchActivityBuilder().
			WithMergedPullRequest(builders.PullRequestMergedBy(7, "rios0rios0-bot", -time.Minute)).
			Build()

		// when
		violations := activity.Violations(policy)

		// then
		assert.Empty(t, violations)
	})

	t.Run("should report every violation of both rules", func(t *testing.T) {
		t.Parallel()
		// given
		activity := builders.NewDefaultBranchActivityBuilder().
			WithCommit(builders.PushedCommit("abc1234def", "someone", time.Hour)).
			WithCommit(builders.MergedCommit("def5678abc", 8, 2*time.Hour)).
			WithMergedPullRequest(builders.PullRequestMergedBy(8, "rios0rios0-bot", 2*time.Hour)).
			Build()

		// when
		violations := activity.Violations(policy)

		// then
		require.Len(t, violations, 2)
		assert.Equal(t, entities.DefaultBranchRuleDirectPush, violations[0].Rule)
		assert.Equal(t, entities.DefaultBranchRuleMergedByBot, violations[1].Rule)
	})
}

func TestDefaultBranchAuditSkipReason(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		repository entities.Repository
		want       string
	}{
		{"should audit a private repository", builders.NewRepositoryBuilder().AsPrivate().Build(), ""},
		{
			"should leave out a public repository",
			builders.NewRepositoryBuilder().Build(),
			entities.DefaultBranchAuditSkipPublic,
		},
		{
			"should leave out a private fork",
			builders.NewRepositoryBuilder().AsPrivate().AsFork().Build(),
			entities.DefaultBranchAuditSkipFork,
		},
		{
			"should leave out an archived private repository",
			builders.NewRepositoryBuilder().AsPrivate().AsArchived().Build(),
			entities.DefaultBranchAuditSkipArchived,
		},
		{
			"should leave out a disabled private repository",
			func() entities.Repository {
				repository := builders.NewRepositoryBuilder().AsPrivate().Build()
				repository.Disabled = true
				return repository
			}(),
			entities.DefaultBranchAuditSkipDisabled,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// given
			repository := tc.repository

			// when
			reason := entities.DefaultBranchAuditSkipReason(repository)

			// then
			assert.Equal(t, tc.want, reason)
		})
	}
}
