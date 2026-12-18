package entities

import (
	"slices"
	"strings"
)

// GateChecks keeps the gate checks among check-run names — IsGateCheck,
// the same test the auto-merge marker applies to required checks —
// sorted and without duplicates. Never nil: a read that found no gate is
// empty, which AuditResult tells apart from a read that never happened.
func GateChecks(names []string) []string {
	gates := make([]string, 0)
	for _, name := range names {
		if IsGateCheck(name) {
			gates = append(gates, name)
		}
	}
	slices.Sort(gates)
	return slices.Compact(gates)
}

// MergedPullRequestHead is a pull request merged into the default branch
// and its head commit, the one whose checks let it merge.
type MergedPullRequestHead struct {
	Number  int
	HeadSHA string
}

// MergedPullRequestChecks is the check runs one merged pull request's
// head commit carries: the commit whose checks let it merge.
type MergedPullRequestChecks struct {
	Number    int
	CheckRuns []string
}

// PartialGateCheck is a gate check that only some of the sampled pull
// requests carried, and on how many of them it appeared.
type PartialGateCheck struct {
	Context      string
	PullRequests int
}

// SplitGateChecks reads the gate checks (IsGateCheck) of each sampled
// pull request — each carried at least one (DesiredGateScanSize) — and
// returns those every one of them carried, which the ruleset can require,
// and those only some carried, which it must not: a job that calls the
// shared workflow can carry a job-level `if:` that skips it, gate
// included, on some pull requests, and requiring that gate would hold
// each of those forever. Both sorted by context; never nil, so a read
// that found nothing is empty rather than absent. No pull request at all
// yields two empty lists.
func SplitGateChecks(pullRequests []MergedPullRequestChecks) ([]string, []PartialGateCheck) {
	counts := map[string]int{}
	for _, pullRequest := range pullRequests {
		for _, gate := range GateChecks(pullRequest.CheckRuns) {
			counts[gate]++
		}
	}
	common := make([]string, 0, len(counts))
	partial := make([]PartialGateCheck, 0)
	for context, count := range counts {
		if count == len(pullRequests) {
			common = append(common, context)
			continue
		}
		partial = append(partial, PartialGateCheck{Context: context, PullRequests: count})
	}
	slices.Sort(common)
	slices.SortFunc(partial, func(a, b PartialGateCheck) int {
		return strings.Compare(a.Context, b.Context)
	})
	return common, partial
}

// GateState classifies a repository for the CI gate rule, for the audit
// summary: the rule never reports an issue for a repository that is not
// GateStateDrifted, so the summary is where the rest shows.
type GateState string

const (
	// GateStateNotCovered is a repository the rule does not cover
	// (AuditResult.CoversCIGate) or whose audit failed.
	GateStateNotCovered GateState = "not_covered"
	// GateStateUnreadable is a repository whose checks could not be read.
	GateStateUnreadable GateState = "unreadable"
	// GateStateNone is a repository with no gate check on every one of its
	// recently merged pull requests, and none required: its CI predates the
	// gate, has none, or skips it on some pull requests
	// (AuditResult.PartialGateChecks), or it never merged a pull request.
	GateStateNone GateState = "none"
	// GateStateRequired is a repository whose ruleset requires exactly the
	// gate checks every recently merged pull request carried.
	GateStateRequired GateState = "required"
	// GateStateDrifted is a repository whose ruleset does not require
	// exactly the gate checks every recently merged pull request carried:
	// one to add, or one some of them skipped, to drop.
	GateStateDrifted GateState = "drifted"
)
