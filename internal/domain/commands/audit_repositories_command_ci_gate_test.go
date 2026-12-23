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
		doubles.NewInMemoryCodeScanningRepository(),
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

	t.Run("should require the gate every recent gated merge of the default branch carried", func(t *testing.T) {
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
		assert.Equal(t, 3, audits[0].MergedPullRequests)
		assert.Empty(t, audits[0].GateChecksError)
		assert.Equal(t, []string{"alpha"}, checkRunsRepo.Lookups)
		assert.Equal(t, []string{"trunk"}, checkRunsRepo.Branches)
		assert.Equal(t, []int{entities.DesiredGateScanSize}, checkRunsRepo.Limits)
		assert.Equal(t, []int64{
			entities.GitHubActionsAppID, entities.GitHubActionsAppID, entities.GitHubActionsAppID,
		}, checkRunsRepo.AppIDs)
	})

	t.Run("should pass over merges that carried no gate", func(t *testing.T) {
		t.Parallel()
		// given — #99 and #97 merged before the shared pipelines ran a gate,
		// or without CI: they say nothing about which gate to require.
		repo := builders.NewRepositoryBuilder().WithName("alpha").Build()
		protectionRepo := doubles.NewInMemoryBranchProtectionsRepository().WithProtection("alpha", available)
		checkRunsRepo := doubles.NewInMemoryCheckRunsRepository().
			WithMergedPullRequest("alpha", "default / gate").
			WithMergedPullRequest("alpha", "default / go / tests > test:all").
			WithMergedPullRequest("alpha", "default / gate").
			WithMergedPullRequest("alpha")

		// when
		audits := auditOne(t, protectionRepo, checkRunsRepo, repo)

		// then
		require.Len(t, audits, 1)
		assert.Equal(t, []string{"default / gate"}, audits[0].GateChecks)
		assert.Equal(t, 2, audits[0].GatePullRequests)
		assert.Equal(t, 4, audits[0].MergedPullRequests)
	})

	t.Run("should start requiring a gate from the one recent merge that carried it", func(t *testing.T) {
		t.Parallel()
		// given — the first pull request merged after the shared pipelines
		// shipped the gate, and older ones without it.
		repo := builders.NewRepositoryBuilder().WithName("alpha").Build()
		protectionRepo := doubles.NewInMemoryBranchProtectionsRepository().WithProtection("alpha", available)
		checkRunsRepo := doubles.NewInMemoryCheckRunsRepository().
			WithMergedPullRequest("alpha", "default / go / gate").
			WithMergedPullRequest("alpha", "default / go / tests > test:all").
			WithMergedPullRequest("alpha", "default / go / tests > test:all")

		// when
		audits := auditOne(t, protectionRepo, checkRunsRepo, repo)

		// then
		require.Len(t, audits, 1)
		assert.Equal(t, []string{"default / go / gate"}, audits[0].GateChecks)
		assert.Equal(t, 1, audits[0].GatePullRequests)
		assert.Equal(t, entities.GateStateDrifted, audits[0].GateState(), "no ruleset requires it yet")
	})

	t.Run("should intersect only the most recent gated merges and stop reading there", func(t *testing.T) {
		t.Parallel()
		// given — seven gated merges; the two oldest also ran a gate the
		// newest five did not.
		repo := builders.NewRepositoryBuilder().WithName("alpha").Build()
		protectionRepo := doubles.NewInMemoryBranchProtectionsRepository().WithProtection("alpha", available)
		checkRunsRepo := doubles.NewInMemoryCheckRunsRepository()
		for range entities.DesiredGateSampleSize {
			checkRunsRepo.WithMergedPullRequest("alpha", "checks / gate")
		}
		checkRunsRepo.
			WithMergedPullRequest("alpha", "checks / gate", "build / gate").
			WithMergedPullRequest("alpha", "checks / gate", "build / gate")

		// when
		audits := auditOne(t, protectionRepo, checkRunsRepo, repo)

		// then
		require.Len(t, audits, 1)
		assert.Equal(t, []string{"checks / gate"}, audits[0].GateChecks)
		assert.Empty(t, audits[0].PartialGateChecks)
		assert.Len(t, checkRunsRepo.CommitLookups, entities.DesiredGateSampleSize)
	})

	t.Run("should not require a gate that one of the recent gated merges did not carry", func(t *testing.T) {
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

	t.Run("should require nothing when no recent merge carried a gate", func(t *testing.T) {
		t.Parallel()
		// given — every repository before the shared pipelines ran a gate.
		repo := builders.NewRepositoryBuilder().WithName("alpha").Build()
		protectionRepo := doubles.NewInMemoryBranchProtectionsRepository().WithProtection("alpha", available)
		checkRunsRepo := doubles.NewInMemoryCheckRunsRepository().
			WithMergedPullRequest("alpha", "default / go / tests > test:all").
			WithMergedPullRequest("alpha")

		// when
		audits := auditOne(t, protectionRepo, checkRunsRepo, repo)

		// then
		require.Len(t, audits, 1)
		assert.NotNil(t, audits[0].GateChecks)
		assert.Empty(t, audits[0].GateChecks)
		assert.Equal(t, 0, audits[0].GatePullRequests)
		assert.Equal(t, 2, audits[0].MergedPullRequests)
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
		assert.Empty(t, checkRunsRepo.CommitLookups)
		for _, audit := range audits {
			assert.Nil(t, audit.GateChecks, audit.Repository.Name)
		}
	})

	t.Run("should record a failed listing without failing the repository's audit", func(t *testing.T) {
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

	t.Run("should record a failed check-run read as unreadable, naming the pull request", func(t *testing.T) {
		t.Parallel()
		// given — a partial sample would make the intersection a guess.
		repo := builders.NewRepositoryBuilder().WithName("alpha").Build()
		protectionRepo := doubles.NewInMemoryBranchProtectionsRepository().WithProtection("alpha", available)
		checkRunsRepo := doubles.NewInMemoryCheckRunsRepository().WithMergedPullRequest("alpha", "default / gate")
		checkRunsRepo.ErrorOnCommit = errors.New("502 Bad Gateway")

		// when
		audits := auditOne(t, protectionRepo, checkRunsRepo, repo)

		// then
		require.Len(t, audits, 1)
		assert.Nil(t, audits[0].GateChecks)
		assert.Contains(t, audits[0].GateChecksError, "#100")
		assert.Contains(t, audits[0].GateChecksError, "502 Bad Gateway")
	})
}
