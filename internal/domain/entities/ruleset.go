package entities

import "slices"

// DefaultBranchRefPattern is GitHub's ruleset ref pattern for "whatever
// the repository's default branch is". A ruleset that includes it covers
// the default branch under any name, so the audit accepts it alongside
// the explicit `refs/heads/<branch>` that phase 4 writes.
const DefaultBranchRefPattern = "~DEFAULT_BRANCH"

// BranchRef returns the fully qualified ref of a branch, the form a
// ruleset's ref-name condition lists.
func BranchRef(branch string) string {
	return "refs/heads/" + branch
}

// Ruleset is the subset of GitHub's ruleset body that the compliance
// policy enforces: the `main-protection` ruleset with the
// `non_fast_forward` rule targeting the repository's default branch
// (Repository.ProtectedBranch), a `pull_request` rule pinning the allowed
// merge methods, and a bypass actor for the repository admin role so the
// owner can still force-push. The name predates forks whose default
// branch is not `main`; it stays, because renaming it would turn every
// existing ruleset into "missing" and every create into a 422.
//
// HasNonFastForward and AllowedMergeMethods sound like the same thing
// and are not. GitHub's `non_fast_forward` rule blocks FORCE PUSHES;
// it says nothing about how pull requests land. Restricting merges to
// merge commits — the actual "no fast-forward merge" policy — is
// AllowedMergeMethods on the pull_request rule. Conflating them leaves
// the fast-forward merge path wide open.
type Ruleset struct {
	ID          int64
	Name        string
	Enforcement string
	// HasNonFastForward reports the `non_fast_forward` rule: blocks force pushes.
	HasNonFastForward bool
	// AllowedMergeMethods is the pull_request rule's allowed_merge_methods,
	// in GitHub's lowercase spelling. Nil means the repo has no
	// pull_request rule at all, which is not the same as an empty list.
	AllowedMergeMethods []string
	// IncludedRefs is the ref-name condition's include list, verbatim:
	// fully qualified refs (`refs/heads/main`) or GitHub's patterns
	// (`~DEFAULT_BRANCH`). Kept raw because whether it is right depends on
	// the repository's default branch, which the ruleset does not carry.
	IncludedRefs []string
	AdminBypass  bool
}

// TargetsBranch reports whether the ruleset applies to the given branch:
// its include list names the branch's ref or the default-branch pattern.
// Only the include list is read; the policy never writes exclusions.
func (r Ruleset) TargetsBranch(branch string) bool {
	return slices.Contains(r.IncludedRefs, DefaultBranchRefPattern) ||
		slices.Contains(r.IncludedRefs, BranchRef(branch))
}

// HasAllowedMergeMethods reports whether this ruleset's pull_request
// rule restricts merges to exactly the policy's method set, order
// independent. A superset is not compliant: leaving `rebase` in the list
// is precisely the fast-forward path the policy exists to close.
func (r Ruleset) HasAllowedMergeMethods(want []string) bool {
	if len(r.AllowedMergeMethods) != len(want) {
		return false
	}
	seen := make(map[string]struct{}, len(r.AllowedMergeMethods))
	for _, method := range r.AllowedMergeMethods {
		seen[method] = struct{}{}
	}
	for _, method := range want {
		if _, ok := seen[method]; !ok {
			return false
		}
	}
	return true
}

// IsCompliant reports whether this ruleset matches the policy fully for a
// repository whose protected branch is `branch`. A name-only match is not
// enough: the rule body and target ref must also be correct, otherwise
// phase 4 would leave the repo in a broken state.
func (r Ruleset) IsCompliant(branch string) bool {
	return r.HasNonFastForward &&
		r.HasAllowedMergeMethods(DesiredAllowedMergeMethods()) &&
		r.TargetsBranch(branch) &&
		r.AdminBypass
}
