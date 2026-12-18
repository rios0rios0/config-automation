package commands_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/commands"
	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/test/domain/builders"
	doubles "github.com/rios0rios0/config-automation/test/domain/doubles/repositories"
)

// auditOne runs the audit over the given repositories and returns its
// results, failing the test on a listing error.
func auditOne(
	t *testing.T,
	protectionRepo *doubles.InMemoryBranchProtectionsRepository,
	checkRunsRepo *doubles.InMemoryCheckRunsRepository,
	repos ...entities.Repository,
) []entities.AuditResult {
	t.Helper()

	command := commands.NewAuditRepositoriesCommand(
		doubles.NewInMemoryRepositoriesRepository().WithRepos(repos...),
		doubles.NewInMemorySecuritySettingsRepository(),
		protectionRepo,
		checkRunsRepo,
		doubles.NewInMemoryCodeownersRepository(),
	)
	var received []entities.AuditResult
	command.Execute(
		context.TODO(),
		commands.AuditRepositoriesInput{Owner: "rios0rios0"},
		commands.AuditRepositoriesListeners{
			OnSuccess: func(audits []entities.AuditResult) { received = audits },
			OnError:   func(err error) { t.Fatalf("unexpected error: %v", err) },
		},
	)
	return received
}

func TestAuditRepositoriesCommandCIGate(t *testing.T) {
	t.Parallel()

	available := entities.BranchProtection{Available: true, Enabled: true}

	t.Run("should require the gate every recent merge of the default branch carried", func(t *testing.T) {
		t.Parallel()
		// given
		repo := builders.NewRepositoryBuilder().WithName("alpha").WithDefaultBranch("trunk").Build()
		protectionRepo := doubles.NewInMemoryBranchProtectionsRepository().WithProtection("alpha", available)
		checkRunsRepo := doubles.NewInMemoryCheckRunsRepository().
			WithMergedPullRequest("alpha", "default / go / tests > test:all", "default / gate").
			WithMergedPullRequest("alpha", "default / gate", "claude-review / claude-review").
			WithMergedPullRequest("alpha", "default / gate")

		// when
		audits := auditOne(t, protectionRepo, checkRunsRepo, repo)

		// then
		require.Len(t, audits, 1)
		assert.Equal(t, []string{"default / gate"}, audits[0].GateChecks)
		assert.Empty(t, audits[0].PartialGateChecks)
		assert.Equal(t, 3, audits[0].GatePullRequests)
		assert.Empty(t, audits[0].GateChecksError)
		assert.Equal(t, []string{"alpha"}, checkRunsRepo.Lookups)
		assert.Equal(t, []string{"trunk"}, checkRunsRepo.Branches)
		assert.Equal(t, []int64{entities.GitHubActionsAppID}, checkRunsRepo.AppIDs)
		assert.Equal(t, []int{entities.DesiredGateSampleSize}, checkRunsRepo.Limits)
	})

	t.Run("should not require a gate that a recent merge did not carry", func(t *testing.T) {
		t.Parallel()
		// given — the job calling one workflow has a job-level `if:` that
		// skipped it, gate included, on the second pull request.
		repo := builders.NewRepositoryBuilder().WithName("addons").Build()
		protectionRepo := doubles.NewInMemoryBranchProtectionsRepository().WithProtection("addons", available)
		checkRunsRepo := doubles.NewInMemoryCheckRunsRepository().
			WithMergedPullRequest("addons", "checks / gate", "build / gate").
			WithMergedPullRequest("addons", "checks / gate").
			WithMergedPullRequest("addons", "checks / gate", "build / gate")

		// when
		audits := auditOne(t, protectionRepo, checkRunsRepo, repo)

		// then
		require.Len(t, audits, 1)
		assert.Equal(t, []string{"checks / gate"}, audits[0].GateChecks)
		assert.Equal(t, []entities.PartialGateCheck{{Context: "build / gate", PullRequests: 2}},
			audits[0].PartialGateChecks)
		assert.Equal(t, 3, audits[0].GatePullRequests)
	})

	t.Run("should record an empty list when no recent merge carried a gate", func(t *testing.T) {
		t.Parallel()
		// given
		repo := builders.NewRepositoryBuilder().WithName("alpha").Build()
		protectionRepo := doubles.NewInMemoryBranchProtectionsRepository().WithProtection("alpha", available)
		checkRunsRepo := doubles.NewInMemoryCheckRunsRepository().
			WithMergedPullRequest("alpha", "default / go / tests > test:all")

		// when
		audits := auditOne(t, protectionRepo, checkRunsRepo, repo)

		// then
		require.Len(t, audits, 1)
		assert.NotNil(t, audits[0].GateChecks)
		assert.Empty(t, audits[0].GateChecks)
		assert.Equal(t, entities.GateStateNone, audits[0].GateState())
	})

	t.Run("should not read check runs where the CI gate rule does not apply", func(t *testing.T) {
		t.Parallel()
		// given — a private repository, a fork, and one whose protection
		// endpoints do not answer.
		private := builders.NewRepositoryBuilder().WithName("private").AsPrivate().Build()
		fork := builders.NewRepositoryBuilder().WithName("fork").AsFork().Build()
		unprotectable := builders.NewRepositoryBuilder().WithName("unprotectable").Build()
		protectionRepo := doubles.NewInMemoryBranchProtectionsRepository().
			WithProtection("private", available).
			WithProtection("fork", available).
			WithProtection("unprotectable", entities.BranchProtection{Available: false})
		checkRunsRepo := doubles.NewInMemoryCheckRunsRepository()

		// when
		audits := auditOne(t, protectionRepo, checkRunsRepo, private, fork, unprotectable)

		// then
		require.Len(t, audits, 3)
		assert.Empty(t, checkRunsRepo.Lookups)
		for _, audit := range audits {
			assert.Nil(t, audit.GateChecks, audit.Repository.Name)
		}
	})

	t.Run("should record a failed read without failing the repository's audit", func(t *testing.T) {
		t.Parallel()
		// given — an AuditError would make phases 2-4 skip the repository.
		repo := builders.NewRepositoryBuilder().WithName("alpha").Build()
		protectionRepo := doubles.NewInMemoryBranchProtectionsRepository().WithProtection("alpha", available)
		checkRunsRepo := doubles.NewInMemoryCheckRunsRepository()
		checkRunsRepo.ErrorOnFind = errors.New("403 Resource not accessible by personal access token")

		// when
		audits := auditOne(t, protectionRepo, checkRunsRepo, repo)

		// then
		require.Len(t, audits, 1)
		assert.Empty(t, audits[0].AuditError)
		assert.Nil(t, audits[0].GateChecks)
		assert.Contains(t, audits[0].GateChecksError, "Resource not accessible")
		assert.Equal(t, entities.GateStateUnreadable, audits[0].GateState())
	})
}
