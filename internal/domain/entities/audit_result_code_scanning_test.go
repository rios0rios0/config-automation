package entities_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/test/domain/builders"
)

// codeScan is a required tool in the given state, without a reason.
func codeScan(tool string, state entities.CodeScanState) entities.RequiredCodeScan {
	return entities.RequiredCodeScan{Tool: tool, State: state}
}

func TestAuditResultComputeIssuesForCodeScanning(t *testing.T) {
	t.Parallel()

	t.Run("should name the tool and the ways to fix it when a rule requires a scan nothing ran", func(t *testing.T) {
		t.Parallel()
		// given — 32 approved, green bump pull requests waited on this on 2026-12-23.
		audit := builders.NewAuditResultBuilder().
			WithCodeScans(codeScan("CodeQL", entities.CodeScanStateMissing)).
			Build()

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Equal(t, []string{
			"code_scanning=CodeQL:missing(a branch rule requires CodeQL results, and main has none: turn on CodeQL " +
				"default setup, import a pipeline that has a CodeQL job, or drop the rule)",
		}, issues)
		assert.False(t, audit.IsCompliant())
	})

	t.Run("should flag a tool whose every recent analysis failed, with the latest error", func(t *testing.T) {
		t.Parallel()
		// given
		audit := builders.NewAuditResultBuilder().WithCodeScans(entities.RequiredCodeScan{
			Tool: "CodeQL", State: entities.CodeScanStateFailed, Reason: "Unknown Error",
		}).Build()

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Equal(t, []string{
			"code_scanning=CodeQL:failed(a branch rule requires CodeQL results, and every recent CodeQL analysis of " +
				`main failed, the latest with "Unknown Error": fix it, turn on CodeQL default setup, import a ` +
				"pipeline that has a CodeQL job, or drop the rule)",
		}, issues)
	})

	t.Run("should keep an analysis error on one line when it holds a line break", func(t *testing.T) {
		t.Parallel()
		// given — the error is not our text, and a CI reads a line that
		// starts with `::` as a command.
		audit := builders.NewAuditResultBuilder().WithCodeScans(entities.RequiredCodeScan{
			Tool: "CodeQL", State: entities.CodeScanStateFailed, Reason: "failed\n::error::forged",
		}).Build()

		// when
		issues := audit.ComputeIssues()

		// then
		require.Len(t, issues, 1)
		assert.NotContains(t, issues[0], "\n")
		assert.Contains(t, issues[0], `"failed\n::error::forged"`)
	})

	t.Run("should name the default branch when it is not main", func(t *testing.T) {
		t.Parallel()
		// given
		repo := builders.NewRepositoryBuilder().WithCompliantSettings().WithDefaultBranch("trunk").Build()
		audit := builders.NewAuditResultBuilder().
			WithRepository(repo).
			WithCodeScans(codeScan("CodeQL", entities.CodeScanStateMissing)).
			Build()
		audit.Ruleset.IncludedRefs = []string{entities.BranchRef("trunk")}

		// when
		issues := audit.ComputeIssues()

		// then
		require.Len(t, issues, 1)
		assert.Contains(t, issues[0], "and trunk has none")
	})

	t.Run("should not suggest a default setup when the tool is not CodeQL", func(t *testing.T) {
		t.Parallel()
		// given — only GitHub's own tool has a default setup to turn on.
		audit := builders.NewAuditResultBuilder().
			WithCodeScans(codeScan("Semgrep", entities.CodeScanStateMissing)).
			Build()

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Equal(t, []string{
			"code_scanning=Semgrep:missing(a branch rule requires Semgrep results, and main has none: import a " +
				"pipeline that has a Semgrep job, or drop the rule)",
		}, issues)
	})

	t.Run("should report each tool without a result when the rules require several", func(t *testing.T) {
		t.Parallel()
		// given
		audit := builders.NewAuditResultBuilder().WithCodeScans(
			codeScan("CodeQL", entities.CodeScanStateScanned),
			codeScan("Semgrep", entities.CodeScanStateMissing),
			codeScan("SonarCloud", entities.CodeScanStateUnreadable),
			codeScan("Trivy", entities.CodeScanStateFailed),
		).Build()

		// when
		issues := audit.ComputeIssues()

		// then
		require.Len(t, issues, 2)
		assert.Contains(t, issues[0], "code_scanning=Semgrep:missing(")
		assert.Contains(t, issues[1], "code_scanning=Trivy:failed(")
	})

	t.Run("should not flag a repository whose required tool scanned the default branch", func(t *testing.T) {
		t.Parallel()
		// given
		audit := builders.NewAuditResultBuilder().
			WithCodeScans(codeScan("CodeQL", entities.CodeScanStateScanned)).
			Build()

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Empty(t, issues)
	})

	t.Run("should not flag a repository without a rule that requires results", func(t *testing.T) {
		t.Parallel()
		// given
		audit := builders.NewAuditResultBuilder().WithCodeScans().Build()

		// when
		issues := audit.ComputeIssues()

		// then
		assert.Empty(t, issues)
	})

	t.Run("should not flag rules or scans that could not be read", func(t *testing.T) {
		t.Parallel()
		// given — an audit token without the permission fails this read on
		// every repository at once, so as an issue it would turn them all red.
		unreadableRules := builders.NewAuditResultBuilder().WithCodeScansError("403 Forbidden").Build()
		unreadableScan := builders.NewAuditResultBuilder().
			WithCodeScans(codeScan("CodeQL", entities.CodeScanStateUnreadable)).
			Build()

		// when
		ruleIssues := unreadableRules.ComputeIssues()
		scanIssues := unreadableScan.ComputeIssues()

		// then
		assert.Empty(t, ruleIssues)
		assert.Empty(t, scanIssues)
	})

	t.Run("should not check a private repository, a fork or an archived one", func(t *testing.T) {
		t.Parallel()
		// given
		missing := codeScan("CodeQL", entities.CodeScanStateMissing)
		repositories := map[string]entities.Repository{
			"private":  builders.NewRepositoryBuilder().WithCompliantSettings().AsPrivate().Build(),
			"fork":     builders.NewRepositoryBuilder().WithCompliantSettings().AsFork().Build(),
			"archived": builders.NewRepositoryBuilder().WithCompliantSettings().AsArchived().Build(),
		}

		for name, repo := range repositories {
			audit := builders.NewAuditResultBuilder().
				WithRepository(repo).
				WithActionsEnabled(!repo.Fork).
				WithCodeScans(missing).
				Build()

			// when
			issues := audit.ComputeIssues()

			// then
			assert.Empty(t, issues, name)
			assert.False(t, audit.CoversCodeScanning(), name)
			assert.Equal(t, entities.CodeScanStateNotCovered, audit.CodeScanState(), name)
		}
	})
}

func TestAuditResultCodeScanState(t *testing.T) {
	t.Parallel()

	t.Run("should classify every state the summary counts", func(t *testing.T) {
		t.Parallel()
		// given
		scanned := codeScan("CodeQL", entities.CodeScanStateScanned)
		cases := map[entities.CodeScanState]entities.AuditResult{
			entities.CodeScanStateScanned:     builders.NewAuditResultBuilder().WithCodeScans(scanned).Build(),
			entities.CodeScanStateNotRequired: builders.NewAuditResultBuilder().WithCodeScans().Build(),
			entities.CodeScanStateMissing: builders.NewAuditResultBuilder().
				WithCodeScans(codeScan("CodeQL", entities.CodeScanStateMissing)).Build(),
			entities.CodeScanStateFailed: builders.NewAuditResultBuilder().
				WithCodeScans(codeScan("CodeQL", entities.CodeScanStateFailed)).Build(),
			entities.CodeScanStateUnreadable: builders.NewAuditResultBuilder().WithCodeScansError("boom").Build(),
			entities.CodeScanStateNotCovered: builders.NewAuditResultBuilder().
				WithCodeScans(scanned).
				WithBranchProtection(entities.BranchProtection{Available: false}).Build(),
		}

		for want, audit := range cases {
			// when
			state := audit.CodeScanState()

			// then
			assert.Equal(t, want, state)
		}
	})

	t.Run("should take the worst state when the rules require several tools", func(t *testing.T) {
		t.Parallel()
		// given
		scanned := codeScan("CodeQL", entities.CodeScanStateScanned)
		unreadable := codeScan("SonarCloud", entities.CodeScanStateUnreadable)
		failed := codeScan("Trivy", entities.CodeScanStateFailed)
		missing := codeScan("Semgrep", entities.CodeScanStateMissing)
		cases := []struct {
			scans []entities.RequiredCodeScan
			worst entities.CodeScanState
		}{
			{[]entities.RequiredCodeScan{scanned, unreadable}, entities.CodeScanStateUnreadable},
			{[]entities.RequiredCodeScan{scanned, unreadable, failed}, entities.CodeScanStateFailed},
			{[]entities.RequiredCodeScan{scanned, unreadable, failed, missing}, entities.CodeScanStateMissing},
		}

		for _, each := range cases {
			// when
			state := builders.NewAuditResultBuilder().WithCodeScans(each.scans...).Build().CodeScanState()

			// then
			assert.Equal(t, each.worst, state)
		}
	})

	t.Run("should not classify a repository whose audit failed", func(t *testing.T) {
		t.Parallel()
		// given
		audit := builders.NewAuditResultBuilder().WithAuditError("403 API rate limit exceeded").Build()

		// when
		state := audit.CodeScanState()

		// then
		assert.Equal(t, entities.CodeScanStateNotCovered, state)
	})

	t.Run("should read as unreadable when the snapshot predates the check", func(t *testing.T) {
		t.Parallel()
		// given — phase 5 loads a snapshot an older phase 1 saved, without
		// the field: it says nothing about the scans.
		audit := builders.NewAuditResultBuilder().Build()
		audit.CodeScans = nil

		// when
		state := audit.CodeScanState()

		// then
		assert.Equal(t, entities.CodeScanStateUnreadable, state)
	})
}
