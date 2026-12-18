package commands

import (
	"context"
	"time"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

// AuditDefaultBranchesCommand reports what reached the default branches of an
// owner's private repositories without the path the policy expects: a commit
// no merged pull request introduced, or a merge by an account that must never
// merge. GitHub Free gives private repositories no branch protection, so a
// collaborator with write access can do either; this audit is the detection
// that stands in for the protection.
type AuditDefaultBranchesCommand struct {
	reposRepo    repositories.Repository
	activityRepo repositories.DefaultBranchActivityRepository
}

// NewAuditDefaultBranchesCommand is the constructor the composition root
// calls.
func NewAuditDefaultBranchesCommand(
	reposRepo repositories.Repository,
	activityRepo repositories.DefaultBranchActivityRepository,
) *AuditDefaultBranchesCommand {
	return &AuditDefaultBranchesCommand{reposRepo: reposRepo, activityRepo: activityRepo}
}

// AuditDefaultBranchesInput names the owner, the moment the audit window
// starts, and the policy the default branches are held to.
type AuditDefaultBranchesInput struct {
	Owner  string
	Since  time.Time
	Policy entities.DefaultBranchAuditPolicy
}

// AuditDefaultBranchesSummary counts a run: Audited repositories read in
// full, Skipped ones out of scope, Failed ones that could not be read, and
// Violations found.
type AuditDefaultBranchesSummary struct {
	Audited    int
	Skipped    int
	Failed     int
	Violations int
}

// AuditDefaultBranchesListeners maps every outcome. OnViolation reports one
// finding, OnSkip a repository out of scope with its reason, OnFailure a
// repository that could not be read, OnSuccess the run's summary, and OnError
// a listing failure, which ends the run before any repository is read.
type AuditDefaultBranchesListeners struct {
	OnViolation func(violation entities.DefaultBranchViolation)
	OnSkip      func(repository entities.Repository, reason string)
	OnFailure   func(repository entities.Repository, err error)
	OnSuccess   func(summary AuditDefaultBranchesSummary)
	OnError     func(err error)
}

// Execute lists the owner's repositories, reads the default branch of every
// private one since input.Since, and reports each violation. A repository
// that cannot be read is counted as failed and the others are still read, so
// one refusal never hides the rest; the caller must treat a failure as a
// result that is not clean.
func (c AuditDefaultBranchesCommand) Execute(
	ctx context.Context,
	input AuditDefaultBranchesInput,
	listeners AuditDefaultBranchesListeners,
) {
	all, err := FindOwnedRepositories(ctx, c.reposRepo, input.Owner)
	if err != nil {
		listeners.OnError(err)
		return
	}

	var summary AuditDefaultBranchesSummary
	for _, repository := range all {
		if reason := entities.DefaultBranchAuditSkipReason(repository); reason != "" {
			summary.Skipped++
			notifyDefaultBranchSkip(listeners.OnSkip, repository, reason)
			continue
		}
		activity, findErr := c.activityRepo.FindActivitySince(ctx, repository, input.Since)
		if findErr != nil {
			summary.Failed++
			if listeners.OnFailure != nil {
				listeners.OnFailure(repository, findErr)
			}
			continue
		}
		if activity.Empty {
			summary.Skipped++
			notifyDefaultBranchSkip(listeners.OnSkip, repository, entities.DefaultBranchAuditSkipEmpty)
			continue
		}
		summary.Audited++
		for _, violation := range activity.Violations(input.Policy) {
			summary.Violations++
			if listeners.OnViolation != nil {
				listeners.OnViolation(violation)
			}
		}
	}
	listeners.OnSuccess(summary)
}

// notifyDefaultBranchSkip calls OnSkip when the caller listens for it.
func notifyDefaultBranchSkip(
	onSkip func(entities.Repository, string),
	repository entities.Repository,
	reason string,
) {
	if onSkip != nil {
		onSkip(repository, reason)
	}
}
