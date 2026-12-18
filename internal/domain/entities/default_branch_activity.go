package entities

import (
	"strings"
	"time"
)

// Rules of the default-branch audit. Each is a stable tag in its report.
const (
	// DefaultBranchRuleDirectPush is a commit that reached the default branch
	// without a pull request merged into it.
	DefaultBranchRuleDirectPush = "direct_push"
	// DefaultBranchRuleMergedByBot is a pull request merged into the default
	// branch by an account that must never merge.
	DefaultBranchRuleMergedByBot = "merged_by_bot"
)

// Reasons the default-branch audit leaves a repository out. Each is a stable
// tag in its report.
const (
	DefaultBranchAuditSkipPublic   = "public"
	DefaultBranchAuditSkipFork     = "fork"
	DefaultBranchAuditSkipArchived = "archived"
	DefaultBranchAuditSkipDisabled = "disabled"
	DefaultBranchAuditSkipEmpty    = "empty"
)

// DefaultBranchAuditSkipReason returns why the default-branch audit leaves a
// repository out, or an empty string when it audits it. Only private
// repositories are audited: GitHub Free gives them no branch protection and no
// ruleset, so nothing stops a collaborator with write access from pushing to
// their default branch or merging into it, and detecting it afterwards is all
// there is. A public repository has its ruleset, a fork carries its upstream's
// history, and an archived or disabled one takes no push.
func DefaultBranchAuditSkipReason(repository Repository) string {
	for _, rule := range defaultBranchAuditSkipRules() {
		if rule.applies(repository) {
			return rule.reason
		}
	}
	return ""
}

// defaultBranchAuditSkipRule is one reason to leave a repository out of the
// default-branch audit and the test that finds it.
type defaultBranchAuditSkipRule struct {
	reason  string
	applies func(repository Repository) bool
}

// defaultBranchAuditSkipRules are checked in order, and the first that applies
// names the reason.
func defaultBranchAuditSkipRules() []defaultBranchAuditSkipRule {
	return []defaultBranchAuditSkipRule{
		{DefaultBranchAuditSkipPublic, func(r Repository) bool { return !r.Private }},
		{DefaultBranchAuditSkipFork, func(r Repository) bool { return r.Fork }},
		{DefaultBranchAuditSkipArchived, func(r Repository) bool { return r.Archived }},
		{DefaultBranchAuditSkipDisabled, func(r Repository) bool { return r.Disabled }},
	}
}

// DefaultBranchCommit is one commit on a repository's default branch.
type DefaultBranchCommit struct {
	SHA         string
	URL         string
	Headline    string
	Author      string
	Committer   string
	CommittedAt time.Time
	// PullRequests are the numbers of the pull requests merged into the
	// default branch that introduced the commit. None means the commit
	// reached the branch some other way: a push.
	PullRequests []int
}

// MergedPullRequest is a pull request merged into a repository's default
// branch.
type MergedPullRequest struct {
	Number   int
	URL      string
	Author   string
	MergedBy string
	MergedAt time.Time
}

// DefaultBranchActivity is what reached one repository's default branch since
// a moment: the commits committed there since then, and the pull requests
// merged into it since then.
type DefaultBranchActivity struct {
	Repository Repository
	Branch     string
	Since      time.Time
	// Empty reports a repository without a default branch, which has no
	// commit at all.
	Empty              bool
	Commits            []DefaultBranchCommit
	MergedPullRequests []MergedPullRequest
}

// DefaultBranchAuditPolicy is what the audit holds a default branch to.
type DefaultBranchAuditPolicy struct {
	// ForbiddenMergers are the logins that must never merge a pull request
	// into a default branch.
	ForbiddenMergers []string
}

// DefaultBranchViolation is one finding of the default-branch audit.
type DefaultBranchViolation struct {
	Repository Repository
	Rule       string
	// SHA, Headline, Author and Committer describe a direct push.
	SHA       string
	Headline  string
	Author    string
	Committer string
	// PullRequest and MergedBy describe a merge by a forbidden account.
	PullRequest int
	MergedBy    string
	URL         string
	At          time.Time
}

// Violations holds the activity to the policy. A commit committed since the
// activity's start that no pull request merged into the default branch
// introduced is a direct push, and a pull request merged since then by a
// forbidden account is a merge by the bot. Older commits and merges were the
// previous run's to report.
func (a DefaultBranchActivity) Violations(policy DefaultBranchAuditPolicy) []DefaultBranchViolation {
	var violations []DefaultBranchViolation
	for _, commit := range a.Commits {
		if commit.CommittedAt.Before(a.Since) || len(commit.PullRequests) > 0 {
			continue
		}
		violations = append(violations, DefaultBranchViolation{
			Repository: a.Repository,
			Rule:       DefaultBranchRuleDirectPush,
			SHA:        commit.SHA,
			Headline:   commit.Headline,
			Author:     commit.Author,
			Committer:  commit.Committer,
			URL:        commit.URL,
			At:         commit.CommittedAt,
		})
	}
	for _, pullRequest := range a.MergedPullRequests {
		if pullRequest.MergedAt.Before(a.Since) || !containsLogin(policy.ForbiddenMergers, pullRequest.MergedBy) {
			continue
		}
		violations = append(violations, DefaultBranchViolation{
			Repository:  a.Repository,
			Rule:        DefaultBranchRuleMergedByBot,
			PullRequest: pullRequest.Number,
			Author:      pullRequest.Author,
			MergedBy:    pullRequest.MergedBy,
			URL:         pullRequest.URL,
			At:          pullRequest.MergedAt,
		})
	}
	return violations
}

// containsLogin reports whether logins holds login. GitHub logins are
// case-insensitive.
func containsLogin(logins []string, login string) bool {
	if login == "" {
		return false
	}
	for _, candidate := range logins {
		if strings.EqualFold(candidate, login) {
			return true
		}
	}
	return false
}
