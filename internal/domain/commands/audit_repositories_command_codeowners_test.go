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

// auditCodeowners runs the audit with the given CODEOWNERS double.
func auditCodeowners(
	t *testing.T,
	protectionRepo *doubles.InMemoryBranchProtectionsRepository,
	codeownersRepo *doubles.InMemoryCodeownersRepository,
	repos ...entities.Repository,
) []entities.AuditResult {
	t.Helper()

	command := commands.NewAuditRepositoriesCommand(
		doubles.NewInMemoryRepositoriesRepository().WithRepos(repos...),
		doubles.NewInMemorySecuritySettingsRepository(),
		protectionRepo,
		doubles.NewInMemoryCheckRunsRepository(),
		codeownersRepo,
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

func TestAuditRepositoriesCommandCodeowners(t *testing.T) {
	t.Parallel()

	available := entities.BranchProtection{Available: true, Enabled: true}

	t.Run("should read the CODEOWNERS file of a public repository of our own", func(t *testing.T) {
		t.Parallel()
		// given
		repo := builders.NewRepositoryBuilder().WithName("alpha").Build()
		protectionRepo := doubles.NewInMemoryBranchProtectionsRepository().WithProtection("alpha", available)
		codeownersRepo := doubles.NewInMemoryCodeownersRepository().
			WithCodeowners("alpha", entities.Codeowners{Present: false})

		// when
		audits := auditCodeowners(t, protectionRepo, codeownersRepo, repo)

		// then
		require.Len(t, audits, 1)
		assert.Equal(t, []string{"alpha"}, codeownersRepo.Lookups)
		require.NotNil(t, audits[0].Codeowners)
		assert.Equal(t, entities.CodeownersStateMissing, audits[0].CodeownersState())
	})

	t.Run("should not read CODEOWNERS where the audit does not cover it", func(t *testing.T) {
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
		codeownersRepo := doubles.NewInMemoryCodeownersRepository()

		// when
		audits := auditCodeowners(t, protectionRepo, codeownersRepo, private, fork, unprotectable)

		// then
		require.Len(t, audits, 3)
		assert.Empty(t, codeownersRepo.Lookups)
	})

	t.Run("should record a failed read as unknown without failing the repository's audit", func(t *testing.T) {
		t.Parallel()
		// given
		repo := builders.NewRepositoryBuilder().WithName("alpha").Build()
		protectionRepo := doubles.NewInMemoryBranchProtectionsRepository().WithProtection("alpha", available)
		codeownersRepo := doubles.NewInMemoryCodeownersRepository()
		codeownersRepo.ErrorOnFind = errors.New("502 Bad Gateway")

		// when
		audits := auditCodeowners(t, protectionRepo, codeownersRepo, repo)

		// then
		require.Len(t, audits, 1)
		assert.Empty(t, audits[0].AuditError)
		assert.Nil(t, audits[0].Codeowners)
		assert.Contains(t, audits[0].CodeownersError, "502")
		assert.Equal(t, entities.CodeownersStateUnknown, audits[0].CodeownersState())
	})
}

func TestApplyBranchProtectionCommandCodeOwners(t *testing.T) {
	t.Parallel()

	t.Run("should update the ruleset by ID to require a code owner's review", func(t *testing.T) {
		t.Parallel()
		// given — the shape every hardened repository is in when this policy
		// lands: the ruleset exists, so creating it would hit `422 Name must be unique`.
		audit := builders.NewAuditResultBuilder().Build()
		audit.Ruleset.RequireCodeOwnerReview = false

		// when
		protectionRepo := applyProtection(t, audit)

		// then
		assert.Equal(t, []string{audit.Repository.Name}, protectionRepo.RulesetsUpdated)
		assert.Empty(t, protectionRepo.RulesetsCreated)
		require.Len(t, protectionRepo.SavedRulesets, 1)
		assert.True(t, protectionRepo.SavedRulesets[0].RequireCodeOwnerReview)
	})

	t.Run("should write a fork's ruleset without code-owner review", func(t *testing.T) {
		t.Parallel()
		// given — a fork whose ruleset drifted on its merge methods: the
		// rewrite keeps code-owner review off, since its CODEOWNERS is upstream's.
		fork := builders.NewRepositoryBuilder().WithCompliantSettings().AsFork().Build()
		audit := builders.NewAuditResultBuilder().WithRepository(fork).WithActionsEnabled(false).Build()
		audit.Ruleset.AllowedMergeMethods = []string{"merge", "rebase"}

		// when
		protectionRepo := applyProtection(t, audit)

		// then
		require.Len(t, protectionRepo.SavedRulesets, 1)
		assert.False(t, protectionRepo.SavedRulesets[0].RequireCodeOwnerReview)
		assert.Equal(t, []string{"merge"}, protectionRepo.SavedRulesets[0].AllowedMergeMethods)
	})

	t.Run("should change nothing over a missing CODEOWNERS file", func(t *testing.T) {
		t.Parallel()
		// given — the audit reports it, but the file is each repository's own
		// pull request to make: phase 4 never writes it.
		audit := builders.NewAuditResultBuilder().WithCodeowners(entities.Codeowners{Present: false}).Build()

		// when
		protectionRepo := applyProtection(t, audit)

		// then
		assert.Empty(t, protectionRepo.ProtectionSaves)
		assert.Empty(t, protectionRepo.SignaturesEnabled)
		assert.Empty(t, protectionRepo.SavedRulesets)
	})
}

func TestReportComplianceChangesCommandCodeOwners(t *testing.T) {
	t.Parallel()

	t.Run(
		"should report the code-owner review phase 4 turned on and a CODEOWNERS file that landed",
		func(t *testing.T) {
			t.Parallel()
			// given
			before := builders.NewAuditResultBuilder().WithCodeowners(entities.Codeowners{Present: false}).Build()
			before.Ruleset.RequireCodeOwnerReview = false
			after := builders.NewAuditResultBuilder().Build()

			// when
			diffs, reposChanged := reportChanges(before, after)

			// then
			fields := map[string]commands.ComplianceDiff{}
			for _, diff := range diffs {
				fields[diff.Field] = diff
			}
			require.Len(t, fields, 2)
			assert.Equal(t, "false", fields["ruleset_code_owner_review"].Before)
			assert.Equal(t, "true", fields["ruleset_code_owner_review"].After)
			assert.Equal(t, entities.CodeownersStateMissing, fields["codeowners"].Before)
			assert.Equal(t, entities.CodeownersStatePresent, fields["codeowners"].After)
			assert.Equal(t, 1, reposChanged)
		},
	)
}
