package commands_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/commands"
	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/test/domain/builders"
	doubles "github.com/rios0rios0/config-automation/test/domain/doubles/repositories"
)

// auditRecorder collects what the command reported.
type auditRecorder struct {
	violations []entities.DefaultBranchViolation
	skips      map[string]string
	failures   []string
	summary    *commands.AuditDefaultBranchesSummary
	err        error
}

func newAuditRecorder() *auditRecorder {
	return &auditRecorder{skips: make(map[string]string)}
}

func (r *auditRecorder) listeners() commands.AuditDefaultBranchesListeners {
	return commands.AuditDefaultBranchesListeners{
		OnViolation: func(violation entities.DefaultBranchViolation) { r.violations = append(r.violations, violation) },
		OnSkip:      func(repository entities.Repository, reason string) { r.skips[repository.QualifiedName()] = reason },
		OnFailure: func(repository entities.Repository, _ error) {
			r.failures = append(r.failures, repository.QualifiedName())
		},
		OnSuccess: func(summary commands.AuditDefaultBranchesSummary) { r.summary = &summary },
		OnError:   func(err error) { r.err = err },
	}
}

func auditInput() commands.AuditDefaultBranchesInput {
	return commands.AuditDefaultBranchesInput{
		Owner:  "rios0rios0",
		Since:  builders.AuditWindowStart(),
		Policy: entities.DefaultBranchAuditPolicy{ForbiddenMergers: []string{"rios0rios0-bot"}},
	}
}

func TestAuditDefaultBranchesCommand(t *testing.T) {
	t.Parallel()

	t.Run("should call OnError when the repositories cannot be listed", func(t *testing.T) {
		t.Parallel()
		// given
		reposRepo := doubles.NewInMemoryRepositoriesRepository()
		reposRepo.ErrorOnList = errors.New("listing refused")
		activityRepo := doubles.NewInMemoryDefaultBranchActivityRepository()
		command := commands.NewAuditDefaultBranchesCommand(reposRepo, activityRepo)
		recorder := newAuditRecorder()

		// when
		command.Execute(context.Background(), auditInput(), recorder.listeners())

		// then
		require.ErrorContains(t, recorder.err, "listing refused")
		assert.Nil(t, recorder.summary)
		assert.Empty(t, activityRepo.Reads())
	})

	t.Run("should call OnSkip for every repository out of scope and read only the private ones", func(t *testing.T) {
		t.Parallel()
		// given
		reposRepo := doubles.NewInMemoryRepositoriesRepository().WithRepos(
			builders.NewRepositoryBuilder().WithName("public").Build(),
			builders.NewRepositoryBuilder().WithName("fork").AsPrivate().AsFork().Build(),
			builders.NewRepositoryBuilder().WithName("archived").AsPrivate().AsArchived().Build(),
			builders.NewRepositoryBuilder().WithName("private").AsPrivate().Build(),
		)
		activityRepo := doubles.NewInMemoryDefaultBranchActivityRepository()
		command := commands.NewAuditDefaultBranchesCommand(reposRepo, activityRepo)
		recorder := newAuditRecorder()

		// when
		command.Execute(context.Background(), auditInput(), recorder.listeners())

		// then
		require.NoError(t, recorder.err)
		assert.Equal(t, map[string]string{
			"rios0rios0/public":   entities.DefaultBranchAuditSkipPublic,
			"rios0rios0/fork":     entities.DefaultBranchAuditSkipFork,
			"rios0rios0/archived": entities.DefaultBranchAuditSkipArchived,
		}, recorder.skips)
		assert.Equal(t, []doubles.ActivityRead{
			{Repository: "rios0rios0/private", Since: builders.AuditWindowStart()},
		}, activityRepo.Reads())
		assert.Equal(t, commands.AuditDefaultBranchesSummary{Audited: 1, Skipped: 3}, *recorder.summary)
	})

	t.Run("should call OnViolation for every violation of an audited repository", func(t *testing.T) {
		t.Parallel()
		// given
		repository := builders.NewRepositoryBuilder().WithName("private").AsPrivate().Build()
		reposRepo := doubles.NewInMemoryRepositoriesRepository().WithRepos(repository)
		activityRepo := doubles.NewInMemoryDefaultBranchActivityRepository().WithActivity(
			builders.NewDefaultBranchActivityBuilder().WithRepository(repository).
				WithCommit(builders.PushedCommit("abc1234def", "rios0rios0-bot", time.Hour)).
				WithMergedPullRequest(builders.PullRequestMergedBy(3, "rios0rios0-bot", time.Hour)).
				Build(),
		)
		command := commands.NewAuditDefaultBranchesCommand(reposRepo, activityRepo)
		recorder := newAuditRecorder()

		// when
		command.Execute(context.Background(), auditInput(), recorder.listeners())

		// then
		require.Len(t, recorder.violations, 2)
		assert.Equal(t, commands.AuditDefaultBranchesSummary{Audited: 1, Violations: 2}, *recorder.summary)
	})

	t.Run("should call OnFailure and still audit the others when one repository cannot be read", func(t *testing.T) {
		t.Parallel()
		// given
		unreadable := builders.NewRepositoryBuilder().WithName("unreadable").AsPrivate().Build()
		readable := builders.NewRepositoryBuilder().WithName("readable").AsPrivate().Build()
		reposRepo := doubles.NewInMemoryRepositoriesRepository().WithRepos(unreadable, readable)
		activityRepo := doubles.NewInMemoryDefaultBranchActivityRepository().
			WithError(unreadable, errors.New("graphql answered without the repository"))
		command := commands.NewAuditDefaultBranchesCommand(reposRepo, activityRepo)
		recorder := newAuditRecorder()

		// when
		command.Execute(context.Background(), auditInput(), recorder.listeners())

		// then
		assert.Equal(t, []string{"rios0rios0/unreadable"}, recorder.failures)
		assert.Equal(t, commands.AuditDefaultBranchesSummary{Audited: 1, Failed: 1}, *recorder.summary)
	})

	t.Run("should call OnSkip for a repository with no default branch", func(t *testing.T) {
		t.Parallel()
		// given
		repository := builders.NewRepositoryBuilder().WithName("empty").AsPrivate().Build()
		reposRepo := doubles.NewInMemoryRepositoriesRepository().WithRepos(repository)
		activityRepo := doubles.NewInMemoryDefaultBranchActivityRepository().WithActivity(
			builders.NewDefaultBranchActivityBuilder().WithRepository(repository).AsEmpty().Build(),
		)
		command := commands.NewAuditDefaultBranchesCommand(reposRepo, activityRepo)
		recorder := newAuditRecorder()

		// when
		command.Execute(context.Background(), auditInput(), recorder.listeners())

		// then
		assert.Equal(t, entities.DefaultBranchAuditSkipEmpty, recorder.skips["rios0rios0/empty"])
		assert.Equal(t, commands.AuditDefaultBranchesSummary{Skipped: 1}, *recorder.summary)
	})
}
