package repositories

import (
	"context"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
)

// CodeScanningRepository is the port for the code scanning results a branch
// rule can require: which tools the rules name, and what each one uploaded.
// Two reads, so the audit asks for analyses only where a rule requires them.
// Read-only by design: the audit reports a tool that left no result, and
// never turns CodeQL on or edits the ruleset that holds the rule.
type CodeScanningRepository interface {
	// FindAllRequiredTools returns the tools whose code scanning results the
	// rules in force on the branch require, whichever ruleset holds the
	// rule: each once, sorted. Empty when no rule requires any; an error
	// when it cannot tell.
	FindAllRequiredTools(ctx context.Context, owner, name, branch string) ([]string, error)

	// FindAllAnalysesByTool returns the most recent analyses the tool
	// uploaded for the branch, latest first, as many as one request answers.
	// Empty when it uploaded none; an error when it cannot tell.
	FindAllAnalysesByTool(
		ctx context.Context,
		owner, name, branch, tool string,
	) ([]entities.CodeScanningAnalysis, error)
}
