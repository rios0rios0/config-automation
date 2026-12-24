package repositories

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/google/go-github/v94/github"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

// GoGithubBranchProtectionsRepository implements
// repositories.BranchProtectionsRepository by wrapping go-github.
// Classic branch protection and the policy ruleset both live here
// because phase 4 always operates on them as a pair.
type GoGithubBranchProtectionsRepository struct {
	client *github.Client
}

// NewGoGithubBranchProtectionsRepository is the constructor the composition root calls.
func NewGoGithubBranchProtectionsRepository(client *github.Client) *GoGithubBranchProtectionsRepository {
	return &GoGithubBranchProtectionsRepository{client: client}
}

var _ repositories.BranchProtectionsRepository = (*GoGithubBranchProtectionsRepository)(nil)

// FindProtectionByBranch returns the protection state. Available=false
// signals that the endpoint returned 403 (plan or permission) or 404
// (no branch, no protection) — the command layer uses this to skip the
// repo rather than error out.
func (r GoGithubBranchProtectionsRepository) FindProtectionByBranch(
	ctx context.Context,
	owner, name, branch string,
) (entities.BranchProtection, error) {
	protection, _, err := r.client.Repositories.GetBranchProtection(ctx, owner, name, branch)
	if err != nil {
		if isStatusCode(err, http.StatusForbidden) || isUpgradeRequired(err) {
			return entities.BranchProtection{Available: false}, nil
		}
		// go-github collapses the 404 "Branch not protected" body into the
		// ErrBranchNotProtected sentinel, which is a plain errors.New and
		// NOT an *ErrorResponse — so isStatusCode cannot see the 404, and
		// its text is "branch is not protected", which does not match the
		// API's own "Branch not protected" wording either. Both of the
		// other checks miss it, and the error then propagates as a hard
		// AuditError that makes phases 2-4 skip the repo entirely.
		if errors.Is(err, github.ErrBranchNotProtected) ||
			isStatusCode(err, http.StatusNotFound) ||
			strings.Contains(err.Error(), "Branch not protected") {
			return entities.BranchProtection{Available: true, Enabled: false}, nil
		}
		return entities.BranchProtection{}, err
	}

	state := entities.BranchProtection{
		Available: true,
		Enabled:   true,
	}
	applyProtectionFields(&state, protection)
	state.Signatures = r.findRequiredSignatures(ctx, owner, name, branch)
	return state, nil
}

func applyProtectionFields(state *entities.BranchProtection, protection *github.Protection) {
	if protection == nil {
		return
	}
	if protection.RequiredPullRequestReviews != nil {
		state.ReviewCount = protection.RequiredPullRequestReviews.RequiredApprovingReviewCount
		state.DismissStaleReviews = protection.RequiredPullRequestReviews.DismissStaleReviews
		state.RequireCodeOwners = protection.RequiredPullRequestReviews.RequireCodeOwnerReviews
	}
	if protection.EnforceAdmins != nil {
		state.EnforceAdmins = protection.EnforceAdmins.Enabled
	}
	if protection.RequireLinearHistory != nil {
		state.LinearHistory = protection.RequireLinearHistory.Enabled
	}
	if protection.AllowForcePushes != nil {
		state.AllowForcePushes = protection.AllowForcePushes.Enabled
	}
	if protection.AllowDeletions != nil {
		state.AllowDeletions = protection.AllowDeletions.Enabled
	}
	if protection.RequiredConversationResolution != nil {
		state.ConversationResolution = protection.RequiredConversationResolution.Enabled
	}
}

// SaveProtection PUTs the classic branch protection body.
func (r GoGithubBranchProtectionsRepository) SaveProtection(
	ctx context.Context,
	owner, name, branch string,
	state entities.BranchProtection,
) error {
	request := github.UpdateBranchProtectionRequest{
		RequiredPullRequestReviews: &github.PullRequestReviewsEnforcementRequest{
			DismissStaleReviews:          state.DismissStaleReviews,
			RequireCodeOwnerReviews:      state.RequireCodeOwners,
			RequiredApprovingReviewCount: state.ReviewCount,
		},
		EnforceAdmins:                  state.EnforceAdmins,
		RequiredConversationResolution: &state.ConversationResolution,
		AllowForcePushes:               &state.AllowForcePushes,
		AllowDeletions:                 &state.AllowDeletions,
		RequiredLinearHistory:          &state.LinearHistory,
	}
	_, _, err := r.client.Repositories.UpdateBranchProtection(ctx, owner, name, branch, request)
	return err
}

// EnableRequiredSignatures calls the dedicated endpoint.
func (r GoGithubBranchProtectionsRepository) EnableRequiredSignatures(
	ctx context.Context,
	owner, name, branch string,
) error {
	_, _, err := r.client.Repositories.RequireSignaturesOnProtectedBranch(ctx, owner, name, branch)
	return err
}

// FindRulesetByName paginates rulesets for the repo and returns the one
// matching `rulesetName`. When no match exists, or when the rulesets
// endpoint returns an upgrade-required 403 (private repos on GitHub
// Free), the function returns `repositories.ErrRulesetNotFound` so the
// audit command's private-repo carve-out applies instead of failing
// the run. Any other 403 is returned unchanged so auth/scope issues
// are surfaced rather than hidden as a missing ruleset.
func (r GoGithubBranchProtectionsRepository) FindRulesetByName(
	ctx context.Context,
	owner, name, rulesetName string,
) (*entities.Ruleset, error) {
	list, _, err := r.client.Repositories.GetAllRulesets(ctx, owner, name, nil)
	if err != nil {
		if isUpgradeRequired(err) {
			return nil, repositories.ErrRulesetNotFound
		}
		return nil, err
	}

	for _, rs := range list {
		if rs == nil || rs.Name != rulesetName {
			continue
		}
		id := int64(0)
		if rs.ID != nil {
			id = *rs.ID
		}
		detail, _, detailErr := r.client.Repositories.GetRuleset(ctx, owner, name, id, false)
		if detailErr != nil {
			return nil, detailErr
		}
		entity := mapRulesetToEntity(detail)
		return &entity, nil
	}
	return nil, repositories.ErrRulesetNotFound
}

// CreateRuleset posts the canonical policy ruleset.
func (r GoGithubBranchProtectionsRepository) CreateRuleset(
	ctx context.Context,
	owner, name string,
	ruleset entities.Ruleset,
) error {
	_, _, err := r.client.Repositories.CreateRuleset(ctx, owner, name, buildRulesetRequest(ruleset))
	return err
}

// UpdateRuleset PUTs the canonical policy body over an existing ruleset.
// CreateRuleset cannot be reused here: GitHub rejects a POST whose name
// is already taken with `422 Name must be unique`, which is exactly what
// a repo whose ruleset predates a policy change would hit.
func (r GoGithubBranchProtectionsRepository) UpdateRuleset(
	ctx context.Context,
	owner, name string,
	rulesetID int64,
	ruleset entities.Ruleset,
) error {
	_, _, err := r.client.Repositories.UpdateRuleset(ctx, owner, name, rulesetID, buildRulesetRequest(ruleset))
	return err
}

func (r GoGithubBranchProtectionsRepository) findRequiredSignatures(
	ctx context.Context,
	owner, name, branch string,
) *bool {
	sig, _, err := r.client.Repositories.GetSignaturesProtectedBranch(ctx, owner, name, branch)
	if err != nil {
		return nil
	}
	if sig == nil || sig.Enabled == nil {
		return nil
	}
	return sig.Enabled
}

func mapRulesetToEntity(rs *github.RepositoryRuleset) entities.Ruleset {
	if rs == nil {
		return entities.Ruleset{}
	}
	entity := entities.Ruleset{
		Name:        rs.Name,
		Enforcement: string(rs.Enforcement),
	}
	if rs.ID != nil {
		entity.ID = *rs.ID
	}
	entity.AdminBypass = hasAdminBypass(rs.BypassActors)
	entity.HasNonFastForward = hasNonFastForwardRule(rs.Rules)
	entity.AllowedMergeMethods = allowedMergeMethods(rs.Rules)
	entity.RequireCodeOwnerReview = rs.Rules != nil && rs.Rules.PullRequest != nil &&
		rs.Rules.PullRequest.RequireCodeOwnerReview
	entity.IncludedRefs = includedRefs(rs.Conditions)
	entity.RequiredStatusChecks, entity.StrictStatusChecks = requiredStatusChecks(rs.Rules)
	return entity
}

func hasAdminBypass(actors []*github.BypassActor) bool {
	for _, actor := range actors {
		if actor == nil || actor.ActorType == nil || actor.ActorID == nil {
			continue
		}
		if string(*actor.ActorType) == entities.RepositoryAdminActorType &&
			*actor.ActorID == entities.RepositoryAdminActorID {
			return true
		}
	}
	return false
}

// hasNonFastForwardRule reports the `non_fast_forward` rule, which blocks
// FORCE PUSHES. It is unrelated to how pull requests merge — that is
// allowedMergeMethods below.
func hasNonFastForwardRule(rules *github.RepositoryRulesetRules) bool {
	return rules != nil && rules.NonFastForward != nil
}

// allowedMergeMethods reads the pull_request rule's allowed_merge_methods.
// Returns nil when the ruleset carries no pull_request rule at all, so the
// audit can tell "no rule" apart from "rule allows nothing".
func allowedMergeMethods(rules *github.RepositoryRulesetRules) []string {
	if rules == nil || rules.PullRequest == nil {
		return nil
	}
	methods := make([]string, 0, len(rules.PullRequest.AllowedMergeMethods))
	for _, method := range rules.PullRequest.AllowedMergeMethods {
		methods = append(methods, string(method))
	}
	return methods
}

// requiredStatusChecks reads the required_status_checks rule: its checks
// verbatim, an absent integration_id as 0 (any source), and its strict
// up-to-date policy. Nil checks when the ruleset has no such rule.
func requiredStatusChecks(rules *github.RepositoryRulesetRules) ([]entities.RequiredStatusCheck, bool) {
	if rules == nil || rules.RequiredStatusChecks == nil {
		return nil, false
	}
	checks := make([]entities.RequiredStatusCheck, 0, len(rules.RequiredStatusChecks.RequiredStatusChecks))
	for _, check := range rules.RequiredStatusChecks.RequiredStatusChecks {
		if check == nil {
			continue
		}
		entry := entities.RequiredStatusCheck{Context: check.Context}
		if check.IntegrationID != nil {
			entry.IntegrationID = *check.IntegrationID
		}
		checks = append(checks, entry)
	}
	return checks, rules.RequiredStatusChecks.StrictRequiredStatusChecksPolicy
}

// includedRefs reads the ref-name condition's include list verbatim.
// Whether it covers the right branch is the domain's call
// (entities.Ruleset.TargetsBranch): that depends on the repository's
// default branch, which the ruleset body does not carry.
func includedRefs(conditions *github.RepositoryRulesetConditions) []string {
	if conditions == nil || conditions.RefName == nil {
		return nil
	}
	return slices.Clone(conditions.RefName.Include)
}

func buildRulesetRequest(ruleset entities.Ruleset) github.RepositoryRuleset {
	actorType := github.BypassActorTypeRepositoryRole
	actorID := int64(entities.RepositoryAdminActorID)
	bypassMode := github.BypassModeAlways
	target := github.RulesetTargetBranch

	return github.RepositoryRuleset{
		Name:        ruleset.Name,
		Target:      &target,
		Enforcement: github.RulesetEnforcement(ruleset.Enforcement),
		BypassActors: []*github.BypassActor{
			{
				ActorID:    &actorID,
				ActorType:  &actorType,
				BypassMode: &bypassMode,
			},
		},
		Conditions: &github.RepositoryRulesetConditions{
			RefName: &github.RepositoryRulesetRefConditionParameters{
				Include: includeOrEmpty(ruleset.IncludedRefs),
				Exclude: []string{},
			},
		},
		Rules: buildRulesetRules(ruleset),
	}
}

// includeOrEmpty copies the include list for a request body. A nil list
// marshals as `null`, which the API rejects, so it becomes empty.
func includeOrEmpty(refs []string) []string {
	if refs == nil {
		return []string{}
	}
	return slices.Clone(refs)
}

// buildRulesetRules assembles the rules the policy carries:
// `non_fast_forward` (blocks force pushes), `pull_request` (pins the
// merge methods) and, only when there are checks to require,
// `required_status_checks` (the CI gate, buildRequiredStatusChecksRule).
// The pull_request rule's review settings mirror DesiredBranchProtection
// so the ruleset and classic branch protection state the same review
// policy instead of stacking two different ones — GitHub applies the
// strictest of the two, so a mismatch here would silently tighten the
// effective policy. Two deliberate tightenings stand beyond it. Last-push
// approval: the most recent push must be approved by someone other than
// its pusher, so a bot that pushes to a pull request (a refresh, a version
// bump) can never be the approval that lets it merge; the audit does not
// check it (Ruleset.IsCompliant), so a ruleset written before it picks it
// up only when phase 4 next rewrites that ruleset. Code-owner review
// (entities.DesiredCodeOwnerReview): an approval counts only from a code
// owner, which the audit does check.
func buildRulesetRules(ruleset entities.Ruleset) *github.RepositoryRulesetRules {
	rules := &github.RepositoryRulesetRules{}
	if ruleset.HasNonFastForward {
		rules.NonFastForward = &github.EmptyRuleParameters{}
	}
	if ruleset.AllowedMergeMethods != nil {
		methods := make([]github.PullRequestMergeMethod, 0, len(ruleset.AllowedMergeMethods))
		for _, method := range ruleset.AllowedMergeMethods {
			methods = append(methods, github.PullRequestMergeMethod(method))
		}
		rules.PullRequest = &github.PullRequestRuleParameters{
			AllowedMergeMethods:            methods,
			DismissStaleReviewsOnPush:      true,
			RequireCodeOwnerReview:         ruleset.RequireCodeOwnerReview,
			RequireLastPushApproval:        true,
			RequiredApprovingReviewCount:   entities.DesiredReviewCount,
			RequiredReviewThreadResolution: true,
		}
	}
	rules.RequiredStatusChecks = buildRequiredStatusChecksRule(ruleset)
	return rules
}

// buildRequiredStatusChecksRule returns the required_status_checks rule
// for the ruleset's checks, or nil for none, which leaves the rule out:
// a ruleset with no gate to require keeps the exact body it had before
// the rule existed. Each check names its integration_id, so only that
// app's check run satisfies it, and the rule is enforced when a branch is
// created too (`do_not_enforce_on_create` false), which on the default
// branch never comes up.
func buildRequiredStatusChecksRule(ruleset entities.Ruleset) *github.RequiredStatusChecksRuleParameters {
	if len(ruleset.RequiredStatusChecks) == 0 {
		return nil
	}
	checks := make([]*github.RuleStatusCheck, 0, len(ruleset.RequiredStatusChecks))
	for _, check := range ruleset.RequiredStatusChecks {
		entry := &github.RuleStatusCheck{Context: check.Context}
		if check.IntegrationID != 0 {
			entry.IntegrationID = new(check.IntegrationID)
		}
		checks = append(checks, entry)
	}
	return &github.RequiredStatusChecksRuleParameters{
		DoNotEnforceOnCreate:             new(false),
		RequiredStatusChecks:             checks,
		StrictRequiredStatusChecksPolicy: ruleset.StrictStatusChecks,
	}
}

func isStatusCode(err error, status int) bool {
	var ghErr *github.ErrorResponse
	if !errors.As(err, &ghErr) {
		return false
	}
	return ghErr.Response != nil && ghErr.Response.StatusCode == status
}

func isUpgradeRequired(err error) bool {
	return strings.Contains(err.Error(), "Upgrade to GitHub Pro")
}
