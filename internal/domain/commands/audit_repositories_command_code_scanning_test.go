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

// auditCodeScanning runs the audit over the given repositories, whose
// protection endpoints all answer, with the given code scanning double.
func auditCodeScanning(
	t *testing.T,
	codeScanningRepo *doubles.InMemoryCodeScanningRepository,
	repos ...entities.Repository,
) []entities.AuditResult {
	t.Helper()

	protectionRepo := doubles.NewInMemoryBranchProtectionsRepository()
	for _, repo := range repos {
		protectionRepo.WithProtection(repo.Name, entities.BranchProtection{Available: true, Enabled: true})
	}
	command := commands.NewAuditRepositoriesCommand(
		doubles.NewInMemoryRepositoriesRepository().WithRepos(repos...),
		doubles.NewInMemorySecuritySettingsRepository(),
		protectionRepo,
		doubles.NewInMemoryCheckRunsRepository(),
		doubles.NewInMemoryCodeownersRepository(),
		codeScanningRepo,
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

func TestAuditRepositoriesCommandCodeScanning(t *testing.T) {
	t.Parallel()

	t.Run("should report a required tool that never scanned the default branch", func(t *testing.T) {
		t.Parallel()
		// given
		repo := builders.NewRepositoryBuilder().WithName("alpha").WithDefaultBranch("trunk").Build()
		codeScanningRepo := doubles.NewInMemoryCodeScanningRepository().WithRequiredTools("alpha", "CodeQL")

		// when
		audits := auditCodeScanning(t, codeScanningRepo, repo)

		// then
		require.Len(t, audits, 1)
		assert.Equal(t, entities.CodeScanStateMissing, audits[0].CodeScanState())
		assert.Equal(t, []string{"alpha"}, codeScanningRepo.RuleLookups)
		assert.Equal(t, []string{"trunk"}, codeScanningRepo.RuleBranches)
		assert.Equal(t, []doubles.AnalysisLookup{{Name: "alpha", Branch: "trunk", Tool: "CodeQL"}},
			codeScanningRepo.AnalysisLookups)
	})

	t.Run("should accept a required tool that scanned the default branch", func(t *testing.T) {
		t.Parallel()
		// given
		repo := builders.NewRepositoryBuilder().WithName("alpha").Build()
		codeScanningRepo := doubles.NewInMemoryCodeScanningRepository().
			WithRequiredTools("alpha", "CodeQL").
			WithAnalyses("alpha", "CodeQL", "")

		// when
		audits := auditCodeScanning(t, codeScanningRepo, repo)

		// then
		require.Len(t, audits, 1)
		assert.Equal(t, entities.CodeScanStateScanned, audits[0].CodeScanState())
	})

	t.Run("should not take a failed analysis for a result", func(t *testing.T) {
		t.Parallel()
		// given
		repo := builders.NewRepositoryBuilder().WithName("alpha").Build()
		codeScanningRepo := doubles.NewInMemoryCodeScanningRepository().
			WithRequiredTools("alpha", "CodeQL").
			WithAnalyses("alpha", "CodeQL", "Unknown Error", "Unknown Error")

		// when
		audits := auditCodeScanning(t, codeScanningRepo, repo)

		// then
		require.Len(t, audits, 1)
		assert.Equal(t, []entities.RequiredCodeScan{
			{Tool: "CodeQL", State: entities.CodeScanStateFailed, Reason: "Unknown Error"},
		}, audits[0].CodeScans)
	})

	t.Run("should read no analysis when no rule requires one", func(t *testing.T) {
		t.Parallel()
		// given — each read is one of the 5,000 REST calls an hour.
		repo := builders.NewRepositoryBuilder().WithName("alpha").Build()
		codeScanningRepo := doubles.NewInMemoryCodeScanningRepository()

		// when
		audits := auditCodeScanning(t, codeScanningRepo, repo)

		// then
		require.Len(t, audits, 1)
		assert.Equal(t, entities.CodeScanStateNotRequired, audits[0].CodeScanState())
		assert.Equal(t, []string{"alpha"}, codeScanningRepo.RuleLookups)
		assert.Empty(t, codeScanningRepo.AnalysisLookups)
	})

	t.Run("should not read the rules of a private repository, a fork or an archived one", func(t *testing.T) {
		t.Parallel()
		// given
		private := builders.NewRepositoryBuilder().WithName("private").AsPrivate().Build()
		fork := builders.NewRepositoryBuilder().WithName("fork").AsFork().Build()
		archived := builders.NewRepositoryBuilder().WithName("archived").AsArchived().Build()
		codeScanningRepo := doubles.NewInMemoryCodeScanningRepository().
			WithRequiredTools("private", "CodeQL").
			WithRequiredTools("fork", "CodeQL").
			WithRequiredTools("archived", "CodeQL")

		// when
		audits := auditCodeScanning(t, codeScanningRepo, private, fork, archived)

		// then
		require.Len(t, audits, 3)
		assert.Empty(t, codeScanningRepo.RuleLookups)
		assert.Empty(t, codeScanningRepo.AnalysisLookups)
	})

	t.Run("should report nothing but say so when the scans cannot be read", func(t *testing.T) {
		t.Parallel()
		// given — the audit token lacks `Code scanning alerts: read`.
		repo := builders.NewRepositoryBuilder().WithName("alpha").Build()
		codeScanningRepo := doubles.NewInMemoryCodeScanningRepository().WithRequiredTools("alpha", "CodeQL")
		codeScanningRepo.ErrorsOnFindAnalyses["CodeQL"] = errors.New(
			"403 Resource not accessible by personal access token")

		// when
		audits := auditCodeScanning(t, codeScanningRepo, repo)

		// then
		require.Len(t, audits, 1)
		assert.Empty(t, audits[0].AuditError)
		assert.Equal(t, entities.CodeScanStateUnreadable, audits[0].CodeScanState())
		assert.Contains(t, audits[0].CodeScans[0].Reason, "Resource not accessible")
		for _, issue := range audits[0].ComputeIssues() {
			assert.NotContains(t, issue, "code_scanning")
		}
	})

	t.Run("should report nothing but say so when the rules cannot be read", func(t *testing.T) {
		t.Parallel()
		// given
		repo := builders.NewRepositoryBuilder().WithName("alpha").Build()
		codeScanningRepo := doubles.NewInMemoryCodeScanningRepository().WithRequiredTools("alpha", "CodeQL")
		codeScanningRepo.ErrorOnFindTools = errors.New("502 Bad Gateway")

		// when
		audits := auditCodeScanning(t, codeScanningRepo, repo)

		// then
		require.Len(t, audits, 1)
		assert.Empty(t, audits[0].AuditError)
		assert.Nil(t, audits[0].CodeScans)
		assert.Contains(t, audits[0].CodeScansError, "502")
		assert.Equal(t, entities.CodeScanStateUnreadable, audits[0].CodeScanState())
		assert.Empty(t, codeScanningRepo.AnalysisLookups)
	})

	t.Run("should judge every tool on its own when the rules require several", func(t *testing.T) {
		t.Parallel()
		// given — the first tool cannot be read, which must not hide the
		// one after it that never ran.
		repo := builders.NewRepositoryBuilder().WithName("alpha").Build()
		codeScanningRepo := doubles.NewInMemoryCodeScanningRepository().
			WithRequiredTools("alpha", "CodeQL", "Semgrep", "SonarCloud").
			WithAnalyses("alpha", "SonarCloud", "")
		codeScanningRepo.ErrorsOnFindAnalyses["CodeQL"] = errors.New("502 Bad Gateway")

		// when
		audits := auditCodeScanning(t, codeScanningRepo, repo)

		// then
		require.Len(t, audits, 1)
		assert.Equal(t, []entities.RequiredCodeScan{
			{Tool: "CodeQL", State: entities.CodeScanStateUnreadable, Reason: "502 Bad Gateway"},
			{Tool: "Semgrep", State: entities.CodeScanStateMissing},
			{Tool: "SonarCloud", State: entities.CodeScanStateScanned},
		}, audits[0].CodeScans)
		assert.Equal(t, entities.CodeScanStateMissing, audits[0].CodeScanState())
	})
}

func TestApplyPhasesCodeScanning(t *testing.T) {
	t.Parallel()

	t.Run("should change nothing in any phase over a missing scan", func(t *testing.T) {
		t.Parallel()
		// given — the audit reports it, but whether to scan the repository or
		// to drop the rule is a person's choice.
		audit := builders.NewAuditResultBuilder().WithCodeScans(
			entities.RequiredCodeScan{Tool: "CodeQL", State: entities.CodeScanStateMissing},
		).Build()
		require.Len(t, audit.ComputeIssues(), 1)
		reposRepo := doubles.NewInMemoryRepositoriesRepository().WithRepos(audit.Repository)
		var changes []string

		// when
		commands.NewApplyRepositorySettingsCommand(reposRepo).Execute(
			context.TODO(),
			commands.ApplyRepositorySettingsInput{Owner: "rios0rios0", Audits: []entities.AuditResult{audit}},
			commands.ApplyRepositorySettingsListeners{
				OnChange:  func(_ commands.ApplyRepositorySettingsChange) { changes = append(changes, "phase 2") },
				OnSuccess: func(_, _ int) {},
				OnError:   func(name string, err error) { t.Fatalf("unexpected error on %s: %v", name, err) },
			},
		)
		commands.NewApplySecuritySettingsCommand(doubles.NewInMemorySecuritySettingsRepository()).Execute(
			context.TODO(),
			commands.ApplySecuritySettingsInput{Owner: "rios0rios0", Audits: []entities.AuditResult{audit}},
			commands.ApplySecuritySettingsListeners{
				OnChange:  func(change commands.ApplySecuritySettingsChange) { changes = append(changes, change.Action) },
				OnSuccess: func(_, _, _, _ int) {},
				OnError:   func(name string, err error) { t.Fatalf("unexpected error on %s: %v", name, err) },
			},
		)
		protectionRepo := applyProtection(t, audit)

		// then
		assert.Empty(t, changes)
		assert.Empty(t, reposRepo.Saves)
		assert.Empty(t, protectionRepo.ProtectionSaves)
		assert.Empty(t, protectionRepo.SignaturesEnabled)
		assert.Empty(t, protectionRepo.SavedRulesets)
	})
}

func TestReportComplianceChangesCommandCodeScanning(t *testing.T) {
	t.Parallel()

	t.Run("should report a scan that ran between the two audits", func(t *testing.T) {
		t.Parallel()
		// given
		before := builders.NewAuditResultBuilder().WithCodeScans(
			entities.RequiredCodeScan{Tool: "CodeQL", State: entities.CodeScanStateMissing},
		).Build()
		after := builders.NewAuditResultBuilder().WithCodeScans(
			entities.RequiredCodeScan{Tool: "CodeQL", State: entities.CodeScanStateScanned},
		).Build()

		// when
		diffs, reposChanged := reportChanges(before, after)

		// then
		assert.Equal(t, []commands.ComplianceDiff{{
			Repository: "rios0rios0/example", Field: "code_scanning", Before: "missing", After: "scanned",
		}}, diffs)
		assert.Equal(t, 1, reposChanged)
	})
}
