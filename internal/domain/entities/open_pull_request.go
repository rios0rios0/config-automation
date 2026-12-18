package entities

import (
	"fmt"
	"slices"
	"strings"
)

// AutoMergeMethod is the merge method the auto-merge marker asks GitHub to
// use: a merge commit, the one method DesiredAllowedMergeMethods() lets the
// ruleset accept on the default branch. Any other method would be refused by
// the ruleset at the moment the pull request finally became ready to merge.
const AutoMergeMethod = "merge"

// Reasons the auto-merge marker leaves an open pull request alone. Each one is
// a stable tag in the marker's logs.
const (
	AutoMergeSkipOtherOwner       = "other_owner"
	AutoMergeSkipPrivate          = "private"
	AutoMergeSkipFork             = "fork"
	AutoMergeSkipArchived         = "archived"
	AutoMergeSkipNotAllowed       = "auto_merge_not_allowed"
	AutoMergeSkipGateNotRequired  = "gate_not_required"
	AutoMergeSkipOwnersOwn        = "owners_own"
	AutoMergeSkipNotDefaultBranch = "not_default_branch"
	AutoMergeSkipDraft            = "draft"
	AutoMergeSkipAlreadyEnabled   = "already_enabled"
	AutoMergeSkipToggledBefore    = "toggled_before"
)

// GateCheckName is the display name of the job every base workflow of
// rios0rios0/pipelines ends with: it fails when any CI job of the run failed or
// was cancelled. A consumer sees it as `<calling job> / gate`, or
// `<calling job> / <composed job> / gate` through a composed workflow.
const GateCheckName = "gate"

// IsGateCheck reports whether a required status check context is a pipelines
// gate: exactly `gate`, or a name whose last ` / ` segment is `gate`. A context
// that merely contains the word, such as `security > gate:policy` or
// `checks / gates`, is not one.
func IsGateCheck(context string) bool {
	return context == GateCheckName || strings.HasSuffix(context, " / "+GateCheckName)
}

// OpenPullRequest is an open pull request the auto-merge marker found: the
// repository it targets and the two facts about auto-merge the marker needs.
type OpenPullRequest struct {
	// ID is GitHub's GraphQL node ID, the identifier the auto-merge
	// mutation takes.
	ID         string
	Number     int
	URL        string
	Author     string
	BaseBranch string
	Draft      bool
	// AutoMergeEnabled reports that auto-merge is on right now.
	AutoMergeEnabled bool
	// AutoMergeToggled reports that auto-merge was turned on or off on this
	// pull request at least once, by anyone: its timeline holds an
	// AutoMergeEnabledEvent or an AutoMergeDisabledEvent.
	AutoMergeToggled bool
	// DefaultBranchRequiredChecks are the contexts of the required status
	// checks the repository's rulesets put on its default branch.
	DefaultBranchRequiredChecks []string
	Repository                  Repository
}

// DefaultBranchRequiresGate reports whether the default branch requires a
// pipelines gate check, the one check that is green only when the whole CI run
// passed.
func (p OpenPullRequest) DefaultBranchRequiresGate() bool {
	return slices.ContainsFunc(p.DefaultBranchRequiredChecks, IsGateCheck)
}

// Reference returns `owner/name#number`, the pull request's name in the logs.
func (p OpenPullRequest) Reference() string {
	return fmt.Sprintf("%s#%d", p.Repository.QualifiedName(), p.Number)
}

// autoMergeRule is one reason to leave a pull request alone and the test that
// finds it.
type autoMergeRule struct {
	reason  string
	applies func(pullRequest OpenPullRequest, owner string) bool
}

// autoMergeRules are checked in order, and the first that applies names the
// reason. The repository's own state comes first, then the pull request's.
//
// The search already leaves out drafts and archived repositories, and its
// `user:` qualifier keeps to the owner's repositories, but those are checked
// again here: the policy must hold whatever an adapter returns. GitHub Free
// offers auto-merge on public repositories only, a fork runs none of our CI,
// and an archived repository takes no merge. A pull request into a branch
// other than the default one belongs to a chain that is merged in order, by
// hand, so it is never marked. A repository whose default branch does not
// require the pipelines gate is left alone: auto-merge waits only for what the
// branch rules require, so there approving a marked pull request would merge it
// whether its CI passed or not. A pull request the owner opened is never marked
// either: the owner is the account that approves pull requests, so its own are
// merged by hand, whatever the author list says. A pull request whose auto-merge was ever turned
// on or off is left alone as well: whoever turned it off on that one pull
// request decided, and the marker never undoes that decision.
func autoMergeRules() []autoMergeRule {
	return []autoMergeRule{
		{AutoMergeSkipOtherOwner, func(p OpenPullRequest, owner string) bool {
			return !strings.EqualFold(p.Repository.Owner, owner)
		}},
		{AutoMergeSkipPrivate, func(p OpenPullRequest, _ string) bool { return p.Repository.Private }},
		{AutoMergeSkipFork, func(p OpenPullRequest, _ string) bool { return p.Repository.Fork }},
		{AutoMergeSkipArchived, func(p OpenPullRequest, _ string) bool { return p.Repository.Archived }},
		{AutoMergeSkipNotAllowed, func(p OpenPullRequest, _ string) bool {
			return !p.Repository.Settings.AllowAutoMerge
		}},
		{AutoMergeSkipGateNotRequired, func(p OpenPullRequest, _ string) bool {
			return !p.DefaultBranchRequiresGate()
		}},
		{AutoMergeSkipOwnersOwn, func(p OpenPullRequest, owner string) bool {
			return strings.EqualFold(p.Author, owner)
		}},
		{AutoMergeSkipNotDefaultBranch, func(p OpenPullRequest, _ string) bool {
			return p.BaseBranch != p.Repository.ProtectedBranch()
		}},
		{AutoMergeSkipDraft, func(p OpenPullRequest, _ string) bool { return p.Draft }},
		{AutoMergeSkipAlreadyEnabled, func(p OpenPullRequest, _ string) bool { return p.AutoMergeEnabled }},
		{AutoMergeSkipToggledBefore, func(p OpenPullRequest, _ string) bool { return p.AutoMergeToggled }},
	}
}

// AutoMergeSkipReason returns why the auto-merge marker leaves this pull
// request alone, or an empty string when it should turn auto-merge on. owner
// is the account whose repositories the marker walks.
func (p OpenPullRequest) AutoMergeSkipReason(owner string) string {
	for _, rule := range autoMergeRules() {
		if rule.applies(p, owner) {
			return rule.reason
		}
	}
	return ""
}
