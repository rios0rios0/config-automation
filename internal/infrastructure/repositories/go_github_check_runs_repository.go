package repositories

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/go-github/v93/github"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

const (
	// closedPullRequestPages bounds the closed pull requests read to find
	// the merged ones: a bulk close of stale bump pull requests can fill
	// whole pages with closed, unmerged ones.
	closedPullRequestPages = 3
	// mergedPullRequestSample is how many merged pull requests are
	// collected, at least, before the listing stops. The listing is ordered
	// by last update, not by merge, so an old merged pull request that
	// someone commented on lately comes first; collecting more than are
	// read and ordering them by merge time puts the latest merges first.
	mergedPullRequestSample = 10
	// checkRunPages bounds the check runs read for one commit.
	checkRunPages = 10
)

// errNoMergedPullRequest is returned when the closed pull requests read
// held no merged one but more remain: the answer is unknown, not "none".
var errNoMergedPullRequest = errors.New("no merged pull request among the most recently updated closed ones")

// GoGithubCheckRunsRepository implements repositories.CheckRunsRepository
// with go-github's REST client. Both endpoints it calls answer an
// anonymous request on a public repository, the only kind the CI gate rule
// covers, so the audit's read-only token should need no permission for
// them; a refusal shows as an unreadable repository in the audit summary.
type GoGithubCheckRunsRepository struct {
	client *github.Client
}

// NewGoGithubCheckRunsRepository is the constructor the composition root calls.
func NewGoGithubCheckRunsRepository(client *github.Client) *GoGithubCheckRunsRepository {
	return &GoGithubCheckRunsRepository{client: client}
}

var _ repositories.CheckRunsRepository = (*GoGithubCheckRunsRepository)(nil)

// mergedPullRequest is the part of a merged pull request the lookup needs.
type mergedPullRequest struct {
	number   int
	mergedAt time.Time
	headSHA  string
}

// FindAllByRecentMergedPullRequests lists the closed pull requests into
// branch, newest update first (`GET /repos/{owner}/{repo}/pulls`), keeps
// the merged ones ordered by merge time, and returns, for the first
// `limit` of them, the check runs appID reported on the head commit
// (`GET /repos/{owner}/{repo}/commits/{sha}/check-runs`, latest run per
// check).
func (r GoGithubCheckRunsRepository) FindAllByRecentMergedPullRequests(
	ctx context.Context,
	owner, name, branch string,
	appID int64,
	limit int,
) ([]entities.MergedPullRequestChecks, error) {
	merged, err := r.findRecentlyMergedPullRequests(ctx, owner, name, branch, limit)
	if err != nil {
		return nil, err
	}
	if len(merged) > limit {
		merged = merged[:limit]
	}
	pullRequests := make([]entities.MergedPullRequestChecks, 0, len(merged))
	for _, pullRequest := range merged {
		names, findErr := r.findCheckRunNames(ctx, owner, name, pullRequest.headSHA, appID)
		if findErr != nil {
			return nil, fmt.Errorf("reading the check runs of pull request #%d: %w", pullRequest.number, findErr)
		}
		pullRequests = append(pullRequests, entities.MergedPullRequestChecks{
			Number:    pullRequest.number,
			CheckRuns: names,
		})
	}
	return pullRequests, nil
}

// findRecentlyMergedPullRequests returns the merged pull requests among
// the most recently updated closed ones, latest merge first, collecting
// at least `limit` when that many were merged. Empty when every closed
// pull request was read and none merged; errNoMergedPullRequest when the
// pages it reads hold none but more remain.
func (r GoGithubCheckRunsRepository) findRecentlyMergedPullRequests(
	ctx context.Context,
	owner, name, branch string,
	limit int,
) ([]mergedPullRequest, error) {
	sample := max(mergedPullRequestSample, limit)
	options := &github.PullRequestListOptions{
		State:     "closed",
		Base:      branch,
		Sort:      "updated",
		Direction: "desc",
		PerPage:   githubListPerPage,
	}
	merged := make([]mergedPullRequest, 0, sample)
	for range closedPullRequestPages {
		pullRequests, resp, err := r.client.PullRequests.List(ctx, owner, name, options)
		if err != nil {
			return nil, fmt.Errorf("listing the closed pull requests into %s: %w", branch, err)
		}
		merged = appendMerged(merged, pullRequests)
		if resp == nil || resp.NextPage == 0 || len(merged) >= sample {
			return sortByMergeTime(merged), nil
		}
		options.Page = resp.NextPage
	}
	if len(merged) == 0 {
		return nil, errNoMergedPullRequest
	}
	return sortByMergeTime(merged), nil
}

func appendMerged(merged []mergedPullRequest, pullRequests []*github.PullRequest) []mergedPullRequest {
	for _, pullRequest := range pullRequests {
		if pullRequest == nil || pullRequest.MergedAt == nil || pullRequest.GetHead().GetSHA() == "" {
			continue
		}
		merged = append(merged, mergedPullRequest{
			number:   pullRequest.GetNumber(),
			mergedAt: pullRequest.GetMergedAt().Time,
			headSHA:  pullRequest.GetHead().GetSHA(),
		})
	}
	return merged
}

func sortByMergeTime(merged []mergedPullRequest) []mergedPullRequest {
	slices.SortStableFunc(merged, func(a, b mergedPullRequest) int {
		return b.mergedAt.Compare(a.mergedAt)
	})
	return merged
}

// findCheckRunNames returns the names of the check runs appID reported on
// the commit, the latest run of each.
func (r GoGithubCheckRunsRepository) findCheckRunNames(
	ctx context.Context,
	owner, name, sha string,
	appID int64,
) ([]string, error) {
	options := &github.ListCheckRunsOptions{
		AppID:   new(appID),
		Filter:  new("latest"),
		PerPage: githubListPerPage,
	}
	names := make([]string, 0)
	for range checkRunPages {
		result, resp, err := r.client.Checks.ListCheckRunsForRef(ctx, owner, name, sha, options)
		if err != nil {
			return nil, err
		}
		for _, run := range result.CheckRuns {
			if run.GetName() != "" {
				names = append(names, run.GetName())
			}
		}
		if resp == nil || resp.NextPage == 0 {
			return names, nil
		}
		options.Page = resp.NextPage
	}
	return names, nil
}
