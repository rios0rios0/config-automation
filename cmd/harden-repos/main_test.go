package main

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/test/domain/builders"
)

func TestParseOwners(t *testing.T) {
	t.Parallel()

	t.Run("should return the default owner when the variable is unset", func(t *testing.T) {
		t.Parallel()
		// given
		raw := ""

		// when
		owners := parseOwners(raw)

		// then
		assert.Equal(t, []string{defaultOwner}, owners)
	})

	t.Run("should return the default owner when the variable holds only separators", func(t *testing.T) {
		t.Parallel()
		// given
		raw := " , ,, "

		// when
		owners := parseOwners(raw)

		// then
		assert.Equal(t, []string{defaultOwner}, owners)
	})

	t.Run("should return a single owner when the variable names one", func(t *testing.T) {
		t.Parallel()
		// given
		raw := "rios0rios0"

		// when
		owners := parseOwners(raw)

		// then
		assert.Equal(t, []string{"rios0rios0"}, owners)
	})

	t.Run("should split every owner when the variable names several", func(t *testing.T) {
		t.Parallel()
		// given
		raw := "rios0rios0,medhub-life,municip"

		// when
		owners := parseOwners(raw)

		// then
		assert.Equal(t, []string{"rios0rios0", "medhub-life", "municip"}, owners)
	})

	t.Run("should trim surrounding whitespace when the list is spaced out", func(t *testing.T) {
		t.Parallel()
		// given
		raw := " rios0rios0 , medhub-life ,\tmunicip "

		// when
		owners := parseOwners(raw)

		// then
		assert.Equal(t, []string{"rios0rios0", "medhub-life", "municip"}, owners)
	})

	t.Run("should drop blank entries when the list has empty slots", func(t *testing.T) {
		t.Parallel()
		// given
		raw := "rios0rios0,,municip,"

		// when
		owners := parseOwners(raw)

		// then
		assert.Equal(t, []string{"rios0rios0", "municip"}, owners)
	})

	t.Run("should collapse duplicates when the same owner is listed twice", func(t *testing.T) {
		t.Parallel()
		// given
		raw := "rios0rios0,municip,rios0rios0"

		// when
		owners := parseOwners(raw)

		// then
		assert.Equal(t, []string{"rios0rios0", "municip"}, owners)
	})

	t.Run("should preserve the caller's ordering when the list is not alphabetical", func(t *testing.T) {
		t.Parallel()
		// given
		raw := "municip,rios0rios0,medhub-life"

		// when
		owners := parseOwners(raw)

		// then
		assert.Equal(t, []string{"municip", "rios0rios0", "medhub-life"}, owners)
	})
}

func TestFlattenAudits(t *testing.T) {
	t.Parallel()

	t.Run("should concatenate every group in owner order when several owners were audited", func(t *testing.T) {
		t.Parallel()
		// given
		grouped := []ownerAudits{
			{Owner: "rios0rios0", Audits: []entities.AuditResult{
				auditFor("rios0rios0", "autobump"),
				auditFor("rios0rios0", "guide"),
			}},
			{Owner: "municip", Audits: []entities.AuditResult{
				auditFor("municip", "guide"),
			}},
		}

		// when
		flat := flattenAudits(grouped)

		// then
		assert.Equal(t, []string{
			"rios0rios0/autobump",
			"rios0rios0/guide",
			"municip/guide",
		}, qualifiedNames(flat))
	})

	t.Run("should return an empty slice when no owner produced audits", func(t *testing.T) {
		t.Parallel()
		// given
		grouped := []ownerAudits{
			{Owner: "rios0rios0", Audits: nil},
			{Owner: "municip", Audits: []entities.AuditResult{}},
		}

		// when
		flat := flattenAudits(grouped)

		// then
		assert.Empty(t, flat)
	})
}

func auditFor(owner, name string) entities.AuditResult {
	return builders.NewAuditResultBuilder().
		WithRepository(builders.NewRepositoryBuilder().WithOwner(owner).WithName(name).Build()).
		Build()
}

func qualifiedNames(audits []entities.AuditResult) []string {
	names := make([]string, 0, len(audits))
	for _, audit := range audits {
		names = append(names, audit.Repository.QualifiedName())
	}
	return names
}

func TestGateSummaryLines(t *testing.T) {
	t.Parallel()

	t.Run("should count every CI gate state and name each partial gate and unreadable repository", func(t *testing.T) {
		t.Parallel()
		// given
		gate := entities.RequiredStatusCheck{Context: "default / gate", IntegrationID: entities.GitHubActionsAppID}
		audits := []entities.AuditResult{
			builders.NewAuditResultBuilder().
				WithRepository(builders.NewRepositoryBuilder().WithName("required").Build()).
				WithGateChecks("default / gate").WithRequiredStatusChecks(gate).Build(),
			builders.NewAuditResultBuilder().
				WithRepository(builders.NewRepositoryBuilder().WithName("drifted").Build()).
				WithGateChecks("default / gate").Build(),
			builders.NewAuditResultBuilder().
				WithRepository(builders.NewRepositoryBuilder().WithName("pending").Build()).
				WithGateChecks().Build(),
			builders.NewAuditResultBuilder().
				WithRepository(builders.NewRepositoryBuilder().WithName("unreadable").Build()).
				WithGateChecksError("403 Forbidden").Build(),
			builders.NewAuditResultBuilder().
				WithRepository(builders.NewRepositoryBuilder().WithName("addons").Build()).
				WithGateChecks("checks / gate").WithRequiredStatusChecks(entities.RequiredStatusCheck{
				Context: "checks / gate", IntegrationID: entities.GitHubActionsAppID,
			}).
				WithPartialGateChecks(5, entities.PartialGateCheck{Context: "build / gate", PullRequests: 3}).Build(),
			builders.NewAuditResultBuilder().
				WithRepository(builders.NewRepositoryBuilder().WithName("private").AsPrivate().Build()).Build(),
		}

		// when
		lines := gateSummaryLines(audits)

		// then
		assert.Equal(t, []string{
			"CI gate: 2 required, 1 drifted, 1 without a gate check yet, 1 unreadable",
			"  - rios0rios0/unreadable: could not read its checks: 403 Forbidden",
			"  - rios0rios0/addons: build / gate on 3 of the 5 recent merges that ran a gate, so not required",
		}, lines)
	})
}

func TestCodeownersSummaryLine(t *testing.T) {
	t.Parallel()

	t.Run("should count the CODEOWNERS state of every repository the audit covers", func(t *testing.T) {
		t.Parallel()
		// given
		audits := []entities.AuditResult{
			builders.NewAuditResultBuilder().Build(),
			builders.NewAuditResultBuilder().WithCodeowners(entities.Codeowners{Present: false}).Build(),
			builders.NewAuditResultBuilder().WithCodeowners(entities.Codeowners{Present: false}).Build(),
			builders.NewAuditResultBuilder().
				WithCodeowners(entities.Codeowners{Present: true, Errors: []string{"x"}}).Build(),
			builders.NewAuditResultBuilder().WithCodeownersError("boom").Build(),
			builders.NewAuditResultBuilder().
				WithRepository(builders.NewRepositoryBuilder().AsFork().Build()).Build(),
		}

		// when
		line := codeownersSummaryLine(audits)

		// then
		assert.Equal(t, "CODEOWNERS: 1 present, 2 missing, 1 invalid, 1 unknown", line)
	})
}

func TestCodeScanningSummaryLines(t *testing.T) {
	t.Parallel()

	t.Run("should count every code scanning state and name what could not be read", func(t *testing.T) {
		t.Parallel()
		// given
		auditOf := func(name string) *builders.AuditResultBuilder {
			return builders.NewAuditResultBuilder().
				WithRepository(builders.NewRepositoryBuilder().WithName(name).Build())
		}
		scanned := entities.RequiredCodeScan{Tool: "CodeQL", State: entities.CodeScanStateScanned}
		missing := entities.RequiredCodeScan{Tool: "CodeQL", State: entities.CodeScanStateMissing}
		unreadable := entities.RequiredCodeScan{
			Tool: "Semgrep", State: entities.CodeScanStateUnreadable, Reason: "403 Forbidden",
		}
		audits := []entities.AuditResult{
			auditOf("first").WithCodeScans(scanned).Build(),
			auditOf("second").WithCodeScans(scanned).Build(),
			auditOf("blocked").WithCodeScans(missing, unreadable).Build(),
			auditOf("failing").WithCodeScans(entities.RequiredCodeScan{
				Tool: "CodeQL", State: entities.CodeScanStateFailed, Reason: "Unknown Error",
			}).Build(),
			auditOf("free").WithCodeScans().Build(),
			auditOf("refused").WithCodeScans(unreadable).Build(),
			auditOf("dark").WithCodeScansError("502 Bad Gateway").Build(),
			builders.NewAuditResultBuilder().
				WithRepository(builders.NewRepositoryBuilder().WithName("private").AsPrivate().Build()).Build(),
		}

		// when
		lines := codeScanningSummaryLines(audits)

		// then
		assert.Equal(t, []string{
			"Code scanning: 2 scanned, 1 missing, 1 failed, 1 not required, 2 unreadable",
			"  - rios0rios0/blocked: could not read its Semgrep scans: 403 Forbidden",
			"  - rios0rios0/refused: could not read its Semgrep scans: 403 Forbidden",
			"  - rios0rios0/dark: could not read the rules that require a scan: 502 Bad Gateway",
		}, lines)
	})
}

func failedAuditFor(owner, name string) entities.AuditResult {
	return builders.NewAuditResultBuilder().
		WithRepository(builders.NewRepositoryBuilder().WithOwner(owner).WithName(name).Build()).
		WithAuditError("403 API rate limit exceeded").
		Build()
}

func TestAuditFailures(t *testing.T) {
	t.Parallel()

	t.Run("should return every audit that failed in owner order when some audits failed", func(t *testing.T) {
		t.Parallel()
		// given
		grouped := []ownerAudits{
			{Owner: "rios0rios0", Audits: []entities.AuditResult{
				auditFor("rios0rios0", "autobump"),
				failedAuditFor("rios0rios0", "guide"),
			}},
			{Owner: "municip", Audits: []entities.AuditResult{
				failedAuditFor("municip", "frontend"),
				auditFor("municip", "backend"),
			}},
		}

		// when
		failed := auditFailures(grouped)

		// then
		assert.Equal(t, []string{"rios0rios0/guide", "municip/frontend"}, qualifiedNames(failed))
	})

	t.Run("should return an empty slice when every audit completed", func(t *testing.T) {
		t.Parallel()
		// given
		grouped := []ownerAudits{
			{Owner: "rios0rios0", Audits: []entities.AuditResult{auditFor("rios0rios0", "autobump")}},
		}

		// when
		failed := auditFailures(grouped)

		// then
		assert.Empty(t, failed)
	})
}

func TestMissingFromSnapshot(t *testing.T) {
	t.Parallel()

	t.Run("should name every repository the snapshot does not hold when phase 1 audited fewer", func(t *testing.T) {
		t.Parallel()
		// given
		before := []entities.AuditResult{auditFor("rios0rios0", "autobump")}
		after := []entities.AuditResult{auditFor("rios0rios0", "autobump"), auditFor("rios0rios0", "guide")}

		// when
		missing := missingFromSnapshot(before, after)

		// then
		assert.Equal(t, []string{"rios0rios0/guide"}, missing)
	})

	t.Run(
		"should treat the same name under another owner as missing when only one owner was snapshotted",
		func(t *testing.T) {
			t.Parallel()
			// given
			before := []entities.AuditResult{auditFor("medhub-life", "frontend")}
			after := []entities.AuditResult{auditFor("municip", "frontend")}

			// when
			missing := missingFromSnapshot(before, after)

			// then
			assert.Equal(t, []string{"municip/frontend"}, missing)
		},
	)

	t.Run("should return an empty slice when the snapshot holds every repository audited now", func(t *testing.T) {
		t.Parallel()
		// given
		before := []entities.AuditResult{auditFor("rios0rios0", "autobump"), auditFor("rios0rios0", "guide")}
		after := []entities.AuditResult{auditFor("rios0rios0", "guide")}

		// when
		missing := missingFromSnapshot(before, after)

		// then
		assert.Empty(t, missing)
	})
}

func TestAuditDryRunPath(t *testing.T) {
	t.Parallel()

	t.Run("should never name the before or after snapshot when the dry run saves its audit", func(t *testing.T) {
		t.Parallel()
		// given
		before, after := auditBeforePath(), auditAfterPath()

		// when
		dryRun := auditDryRunPath()

		// then
		assert.NotEqual(t, before, dryRun)
		assert.NotEqual(t, after, dryRun)
		assert.Equal(t, filepath.Dir(before), filepath.Dir(dryRun))
	})
}
