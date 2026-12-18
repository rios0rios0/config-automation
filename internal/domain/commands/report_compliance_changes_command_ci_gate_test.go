package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/commands"
	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/test/domain/builders"
)

// reportChanges runs phase 5 over one before/after pair.
func reportChanges(before, after entities.AuditResult) ([]commands.ComplianceDiff, int) {
	var diffs []commands.ComplianceDiff
	var reposChanged int
	commands.NewReportComplianceChangesCommand().Execute(commands.ReportComplianceChangesInput{
		Before: []entities.AuditResult{before},
		After:  []entities.AuditResult{after},
	}, commands.ReportComplianceChangesListeners{
		OnSuccess: func(d []commands.ComplianceDiff, r int) { diffs = d; reposChanged = r },
	})
	return diffs, reposChanged
}

func TestReportComplianceChangesCommandCIGate(t *testing.T) {
	t.Parallel()

	t.Run("should emit a ruleset_required_checks diff when phase 4 started requiring the gate", func(t *testing.T) {
		t.Parallel()
		// given
		before := builders.NewAuditResultBuilder().WithGateChecks("default / gate").Build()
		after := builders.NewAuditResultBuilder().
			WithGateChecks("default / gate").
			WithRequiredStatusChecks(gateCheck()).
			Build()

		// when
		diffs, reposChanged := reportChanges(before, after)

		// then
		require.Len(t, diffs, 1)
		assert.Equal(t, "ruleset_required_checks", diffs[0].Field)
		assert.Equal(t, "none", diffs[0].Before)
		assert.Equal(t, "default / gate", diffs[0].After)
		assert.Equal(t, 1, reposChanged)
	})

	t.Run("should report the gate of a ruleset phase 4 created", func(t *testing.T) {
		t.Parallel()
		// given — no ruleset before, so the other ruleset fields are not
		// compared; the gate still must show.
		before := builders.NewAuditResultBuilder().WithoutRuleset().WithGateChecks("default / gate").Build()
		after := builders.NewAuditResultBuilder().
			WithGateChecks("default / gate").
			WithRequiredStatusChecks(gateCheck()).
			Build()

		// when
		diffs, _ := reportChanges(before, after)

		// then
		fields := map[string]commands.ComplianceDiff{}
		for _, diff := range diffs {
			fields[diff.Field] = diff
		}
		require.Contains(t, fields, "ruleset_required_checks")
		assert.Equal(t, "none", fields["ruleset_required_checks"].Before)
		assert.Equal(t, "default / gate", fields["ruleset_required_checks"].After)
		assert.Contains(t, fields, "has_force_push_ruleset")
	})
}
