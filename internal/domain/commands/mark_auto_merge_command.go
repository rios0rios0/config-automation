package commands

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

// errNothingToMark reports an input naming no owner or no author.
var errNothingToMark = errors.New("an owner and at least one author are required")

// MarkAutoMergeCommand turns on GitHub's native auto-merge for the open pull
// requests a list of authors opened in one owner's repositories, so each one
// merges by itself once its required reviews and checks pass.
//
// It marks and does nothing else. It never approves a pull request, never
// merges one, and never bypasses a rule: GitHub merges a marked pull request
// only when everything its branch rules require is met, so a pull request
// that needs an approval still waits for one.
type MarkAutoMergeCommand struct {
	pullRequestsRepo repositories.OpenPullRequestsRepository
}

// NewMarkAutoMergeCommand is the constructor the composition root calls.
func NewMarkAutoMergeCommand(pullRequestsRepo repositories.OpenPullRequestsRepository) *MarkAutoMergeCommand {
	return &MarkAutoMergeCommand{pullRequestsRepo: pullRequestsRepo}
}

// MarkAutoMergeInput names the owner whose repositories are walked and the
// authors whose pull requests are marked. DryRun reports every pull request
// that would be marked without marking it.
type MarkAutoMergeInput struct {
	Owner   string
	Authors []string
	DryRun  bool
}

// MarkAutoMergeSummary counts the pull requests by outcome. Marked counts the
// pull requests marked, or that would be in a dry run; Already those whose
// auto-merge was on before the run; Skipped those left alone for any other
// reason; Failed those GitHub refused to mark.
type MarkAutoMergeSummary struct {
	Marked  int
	Already int
	Skipped int
	Failed  int
}

// MarkAutoMergeListeners maps every outcome to the caller. OnMark reports a
// marked pull request, with applied false in a dry run; OnSkip one left
// alone, with its reason; OnFailure one GitHub refused to mark; OnSuccess the
// summary of a completed run; OnError a run that could not list the pull
// requests, which marks nothing.
type MarkAutoMergeListeners struct {
	OnMark    func(pullRequest entities.OpenPullRequest, applied bool)
	OnSkip    func(pullRequest entities.OpenPullRequest, reason string)
	OnFailure func(pullRequest entities.OpenPullRequest, err error)
	OnSuccess func(summary MarkAutoMergeSummary)
	OnError   func(err error)
}

// Execute lists every author's open pull requests first and marks them after.
// A listing failure is terminal and marks nothing, so a run never acts on a
// partial view of the owner's pull requests; the next scheduled run starts
// over. A pull request GitHub refuses to mark is reported and the run goes on.
func (c MarkAutoMergeCommand) Execute(
	ctx context.Context,
	input MarkAutoMergeInput,
	listeners MarkAutoMergeListeners,
) {
	pullRequests, err := c.findAll(ctx, input)
	if err != nil {
		listeners.OnError(err)
		return
	}

	summary := MarkAutoMergeSummary{}
	for _, pullRequest := range pullRequests {
		c.mark(ctx, input, pullRequest, &summary, listeners)
	}
	listeners.OnSuccess(summary)
}

// findAll lists the open pull requests of every author, each one once, in a
// stable order: by repository, then by number.
func (c MarkAutoMergeCommand) findAll(
	ctx context.Context,
	input MarkAutoMergeInput,
) ([]entities.OpenPullRequest, error) {
	if input.Owner == "" || len(input.Authors) == 0 {
		return nil, errNothingToMark
	}

	seen := make(map[string]struct{})
	var all []entities.OpenPullRequest
	for _, author := range input.Authors {
		found, err := c.pullRequestsRepo.FindAllByAuthor(ctx, input.Owner, author)
		if err != nil {
			return nil, fmt.Errorf("listing the open pull requests of %s in %s: %w", author, input.Owner, err)
		}
		for _, pullRequest := range found {
			if _, duplicate := seen[pullRequest.ID]; duplicate {
				continue
			}
			seen[pullRequest.ID] = struct{}{}
			all = append(all, pullRequest)
		}
	}

	slices.SortFunc(all, func(a, b entities.OpenPullRequest) int {
		return cmp.Or(
			cmp.Compare(a.Repository.QualifiedName(), b.Repository.QualifiedName()),
			cmp.Compare(a.Number, b.Number),
		)
	})
	return all, nil
}

// mark decides one pull request's outcome and counts it.
func (c MarkAutoMergeCommand) mark(
	ctx context.Context,
	input MarkAutoMergeInput,
	pullRequest entities.OpenPullRequest,
	summary *MarkAutoMergeSummary,
	listeners MarkAutoMergeListeners,
) {
	if reason := pullRequest.AutoMergeSkipReason(input.Owner); reason != "" {
		if reason == entities.AutoMergeSkipAlreadyEnabled {
			summary.Already++
		} else {
			summary.Skipped++
		}
		notifySkip(listeners.OnSkip, pullRequest, reason)
		return
	}

	if input.DryRun {
		summary.Marked++
		notifyMark(listeners.OnMark, pullRequest, false)
		return
	}

	if err := c.pullRequestsRepo.EnableAutoMerge(ctx, pullRequest, entities.AutoMergeMethod); err != nil {
		summary.Failed++
		if listeners.OnFailure != nil {
			listeners.OnFailure(pullRequest, err)
		}
		return
	}
	summary.Marked++
	notifyMark(listeners.OnMark, pullRequest, true)
}

// notifySkip calls OnSkip when the caller listens for it.
func notifySkip(onSkip func(entities.OpenPullRequest, string), pullRequest entities.OpenPullRequest, reason string) {
	if onSkip != nil {
		onSkip(pullRequest, reason)
	}
}

// notifyMark calls OnMark when the caller listens for it.
func notifyMark(onMark func(entities.OpenPullRequest, bool), pullRequest entities.OpenPullRequest, applied bool) {
	if onMark != nil {
		onMark(pullRequest, applied)
	}
}
