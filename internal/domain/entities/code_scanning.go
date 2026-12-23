package entities

import (
	"fmt"
	"strings"
)

// codeQLTool is GitHub's own code scanning tool, the one a repository can
// run without a workflow for it, through CodeQL default setup.
const codeQLTool = "CodeQL"

// CodeScanningAnalysis is one analysis a code scanning tool uploaded for a
// branch. One scan uploads an analysis per language, so one of them can fail
// while the others give results.
type CodeScanningAnalysis struct {
	// Error is why the analysis failed. Empty for one that gave a result,
	// which an analysis that found nothing did too.
	Error string
}

// CodeScanState classifies what a code scanning tool left on the default
// branch (RequiredCodeScan) and, from it, the repository
// (AuditResult.CodeScanState).
type CodeScanState string

const (
	// CodeScanStateNotCovered is a repository the check does not cover
	// (AuditResult.CoversCodeScanning) or whose audit failed.
	CodeScanStateNotCovered CodeScanState = "not_covered"
	// CodeScanStateNotRequired is a repository with no rule in force on its
	// default branch that requires code scanning results.
	CodeScanStateNotRequired CodeScanState = "not_required"
	// CodeScanStateScanned is a tool with a result on the default branch.
	CodeScanStateScanned CodeScanState = "scanned"
	// CodeScanStateMissing is a tool without any analysis of the default
	// branch.
	CodeScanStateMissing CodeScanState = "missing"
	// CodeScanStateFailed is a tool whose recent analyses of the default
	// branch all failed, which leaves no result either.
	CodeScanStateFailed CodeScanState = "failed"
	// CodeScanStateUnreadable is a tool whose analyses, or a repository
	// whose rules, could not be read, which says nothing about them.
	CodeScanStateUnreadable CodeScanState = "unreadable"
)

// RequiredCodeScan is a code scanning tool whose results the rules in force
// on the default branch require, and what it left on that branch.
type RequiredCodeScan struct {
	Tool  string
	State CodeScanState
	// Reason is the latest analysis's error when they all failed, or why
	// they could not be read. Empty otherwise.
	Reason string
}

// ClassifyCodeScan reads the recent analyses, latest first, that a required
// tool uploaded for the default branch. One without an error is a result, and
// one is enough: a failed one beside it is another language of the same scan,
// or a single run that went wrong.
func ClassifyCodeScan(tool string, analyses []CodeScanningAnalysis) RequiredCodeScan {
	if len(analyses) == 0 {
		return RequiredCodeScan{Tool: tool, State: CodeScanStateMissing}
	}
	for _, analysis := range analyses {
		if analysis.Error == "" {
			return RequiredCodeScan{Tool: tool, State: CodeScanStateScanned}
		}
	}
	return RequiredCodeScan{Tool: tool, State: CodeScanStateFailed, Reason: analyses[0].Error}
}

// issue renders the non-compliance of a required tool that left no result on
// branch: the tool, what is wrong, and how to fix it. Empty for a tool that
// scanned it, and for one that could not be read. The error is quoted because
// it is not our text: a line break in it must not start a log line of its
// own.
func (s RequiredCodeScan) issue(branch string) string {
	if s.State == CodeScanStateMissing {
		return fmt.Sprintf("code_scanning=%s:%s(a branch rule requires %s results, and %s has none: %s)",
			s.Tool, s.State, s.Tool, branch, s.remedies())
	}
	if s.State == CodeScanStateFailed {
		return fmt.Sprintf("code_scanning=%s:%s(a branch rule requires %s results, and every recent %s analysis of %s "+
			"failed, the latest with %q: fix it, %s)",
			s.Tool, s.State, s.Tool, s.Tool, branch, s.Reason, s.remedies())
	}
	return ""
}

// remedies lists what gives the rule the results it requires, or stops
// requiring them. Only CodeQL has a default setup to turn on.
func (s RequiredCodeScan) remedies() string {
	list := fmt.Sprintf("import a pipeline that has a %s job, or drop the rule", s.Tool)
	if strings.EqualFold(s.Tool, codeQLTool) {
		return "turn on CodeQL default setup, " + list
	}
	return list
}
