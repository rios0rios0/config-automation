package repositories

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/go-github/v93/github"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

const (
	// defaultBranchPageSize is the largest page GraphQL returns for a commit
	// history or a pull request listing.
	defaultBranchPageSize = 100
	// variableOwner and the names below are the variables of the
	// default-branch queries.
	variableOwner = "owner"
	variableName  = "name"
	variableSince = "since"
	variableFirst = "first"
	variableAfter = "after"
	variableBase  = "base"
	// maxDefaultBranchPages bounds one read: 5,000 commits or merged pull
	// requests in one window is far beyond any repository here (91 commits in
	// a week on the busiest), so reaching it is an error rather than a cut.
	maxDefaultBranchPages = 50
)

// defaultBranchHistoryQuery reads the commits committed on the default branch
// since a moment, with the pull requests GitHub associates with each. For a
// commit on the default branch, `associatedPullRequests` answers the merged
// pull request that introduced it: the merge commit and every commit the pull
// request carried alike. A commit pushed straight to the branch has none.
const defaultBranchHistoryQuery = `query($owner: String!, $name: String!, $since: GitTimestamp!, $first: Int!, $after: String) {
  repository(owner: $owner, name: $name) {
    defaultBranchRef {
      name
      target {
        ... on Commit {
          history(first: $first, since: $since, after: $after) {
            pageInfo {
              hasNextPage
              endCursor
            }
            nodes {
              oid
              url
              messageHeadline
              committedDate
              author {
                name
                user {
                  login
                }
              }
              committer {
                name
                user {
                  login
                }
              }
              associatedPullRequests(first: 10) {
                nodes {
                  number
                  mergedAt
                  baseRefName
                }
              }
            }
          }
        }
      }
    }
  }
}`

// mergedPullRequestsQuery lists the pull requests merged into one branch,
// most recently updated first. A pull request is updated when it merges, so
// once a page reaches one updated before the window, every later one merged
// before it too.
const mergedPullRequestsQuery = `query($owner: String!, $name: String!, $base: String!, $first: Int!, $after: String) {
  repository(owner: $owner, name: $name) {
    pullRequests(baseRefName: $base, states: [MERGED], first: $first, after: $after, orderBy: {field: UPDATED_AT, direction: DESC}) {
      pageInfo {
        hasNextPage
        endCursor
      }
      nodes {
        number
        url
        mergedAt
        updatedAt
        author {
          login
        }
        mergedBy {
          login
        }
      }
    }
  }
}`

var (
	// errRepositoryUnreadable reports a repository GraphQL answered without,
	// as it does for one the token cannot read.
	errRepositoryUnreadable = errors.New("graphql answered without the repository")
	// errTooMuchActivity reports a window larger than one read takes.
	errTooMuchActivity = errors.New("more activity than one read takes")
	// errHistoryUnfinished reports pages that announced another without its
	// cursor.
	errHistoryUnfinished = errors.New("a page announced another without its cursor")
)

// GoGithubDefaultBranchActivityRepository implements
// repositories.DefaultBranchActivityRepository over GitHub's GraphQL API,
// through the go-github client.
type GoGithubDefaultBranchActivityRepository struct {
	client *github.Client
}

// NewGoGithubDefaultBranchActivityRepository is the constructor the
// composition root calls.
func NewGoGithubDefaultBranchActivityRepository(client *github.Client) *GoGithubDefaultBranchActivityRepository {
	return &GoGithubDefaultBranchActivityRepository{client: client}
}

// Ensure the interface is satisfied at compile time.
var _ repositories.DefaultBranchActivityRepository = (*GoGithubDefaultBranchActivityRepository)(nil)

// githubGitActor is a commit's author or committer as GraphQL answers it.
type githubGitActor struct {
	Name string       `json:"name"`
	User *githubLogin `json:"user"`
}

// githubHistoryCommit is one commit of defaultBranchHistoryQuery's answer.
type githubHistoryCommit struct {
	OID                    string          `json:"oid"`
	URL                    string          `json:"url"`
	MessageHeadline        string          `json:"messageHeadline"`
	CommittedDate          string          `json:"committedDate"`
	Author                 *githubGitActor `json:"author"`
	Committer              *githubGitActor `json:"committer"`
	AssociatedPullRequests struct {
		Nodes []struct {
			Number      int    `json:"number"`
			MergedAt    string `json:"mergedAt"`
			BaseRefName string `json:"baseRefName"`
		} `json:"nodes"`
	} `json:"associatedPullRequests"`
}

// githubPageInfo is GraphQL's paging state.
type githubPageInfo struct {
	HasNextPage bool   `json:"hasNextPage"`
	EndCursor   string `json:"endCursor"`
}

// githubHistoryPage is the data of one page of defaultBranchHistoryQuery.
type githubHistoryPage struct {
	Repository *struct {
		DefaultBranchRef *struct {
			Name   string `json:"name"`
			Target *struct {
				History *struct {
					PageInfo githubPageInfo        `json:"pageInfo"`
					Nodes    []githubHistoryCommit `json:"nodes"`
				} `json:"history"`
			} `json:"target"`
		} `json:"defaultBranchRef"`
	} `json:"repository"`
}

// githubMergedPullRequest is one pull request of mergedPullRequestsQuery's
// answer.
type githubMergedPullRequest struct {
	Number    int          `json:"number"`
	URL       string       `json:"url"`
	MergedAt  string       `json:"mergedAt"`
	UpdatedAt string       `json:"updatedAt"`
	Author    *githubLogin `json:"author"`
	MergedBy  *githubLogin `json:"mergedBy"`
}

// githubMergedPullRequestsPage is the data of one page of
// mergedPullRequestsQuery.
type githubMergedPullRequestsPage struct {
	Repository *struct {
		PullRequests *struct {
			PageInfo githubPageInfo            `json:"pageInfo"`
			Nodes    []githubMergedPullRequest `json:"nodes"`
		} `json:"pullRequests"`
	} `json:"repository"`
}

// FindActivitySince reads the default branch's history since `since`, then the
// pull requests merged into that branch since then.
func (r GoGithubDefaultBranchActivityRepository) FindActivitySince(
	ctx context.Context,
	repo entities.Repository,
	since time.Time,
) (entities.DefaultBranchActivity, error) {
	activity := entities.DefaultBranchActivity{Repository: repo, Since: since}
	branch, commits, empty, err := r.findHistory(ctx, repo, since)
	if err != nil {
		return entities.DefaultBranchActivity{}, fmt.Errorf("reading the default branch history: %w", err)
	}
	if empty {
		activity.Empty = true
		return activity, nil
	}
	activity.Branch = branch
	activity.Commits = commits
	activity.MergedPullRequests, err = r.findMergedPullRequests(ctx, repo, branch, since)
	if err != nil {
		return entities.DefaultBranchActivity{}, fmt.Errorf("listing the merged pull requests: %w", err)
	}
	return activity, nil
}

// findHistory pages through the default branch's history since `since`. It
// returns the branch's name, its commits, and whether the repository has no
// default branch at all.
func (r GoGithubDefaultBranchActivityRepository) findHistory(
	ctx context.Context,
	repo entities.Repository,
	since time.Time,
) (string, []entities.DefaultBranchCommit, bool, error) {
	var commits []entities.DefaultBranchCommit
	cursor := ""
	for range maxDefaultBranchPages {
		variables := pageVariables(graphQLVariables{
			variableOwner: repo.Owner, variableName: repo.Name,
			variableSince: since.UTC().Format(time.RFC3339), variableFirst: defaultBranchPageSize,
		}, cursor)
		page, err := postGraphQL[githubHistoryPage](ctx, r.client, defaultBranchHistoryQuery, variables)
		if err != nil {
			return "", nil, false, err
		}
		if page.Repository == nil {
			return "", nil, false, errRepositoryUnreadable
		}
		ref := page.Repository.DefaultBranchRef
		if ref == nil {
			return "", nil, true, nil
		}
		if ref.Target == nil || ref.Target.History == nil {
			return "", nil, false, errors.New("graphql answered the default branch without its history")
		}
		pageCommits, err := mapHistoryCommits(ref.Target.History.Nodes, ref.Name)
		if err != nil {
			return "", nil, false, err
		}
		commits = append(commits, pageCommits...)
		next, done, err := nextCursor(ref.Target.History.PageInfo)
		if err != nil || done {
			return ref.Name, commits, false, err
		}
		cursor = next
	}
	return "", nil, false, fmt.Errorf(
		"%w: over %d commits",
		errTooMuchActivity,
		maxDefaultBranchPages*defaultBranchPageSize,
	)
}

// findMergedPullRequests pages through the pull requests merged into branch,
// most recently updated first, until one was updated before `since`.
func (r GoGithubDefaultBranchActivityRepository) findMergedPullRequests(
	ctx context.Context,
	repo entities.Repository,
	branch string,
	since time.Time,
) ([]entities.MergedPullRequest, error) {
	var merged []entities.MergedPullRequest
	cursor := ""
	for range maxDefaultBranchPages {
		variables := pageVariables(graphQLVariables{
			variableOwner: repo.Owner,
			variableName:  repo.Name,
			variableBase:  branch,
			variableFirst: defaultBranchPageSize,
		}, cursor)
		page, err := postGraphQL[githubMergedPullRequestsPage](ctx, r.client, mergedPullRequestsQuery, variables)
		if err != nil {
			return nil, err
		}
		if page.Repository == nil || page.Repository.PullRequests == nil {
			return nil, errRepositoryUnreadable
		}
		pageMerged, reachedOlder, err := mergedSince(page.Repository.PullRequests.Nodes, since)
		if err != nil {
			return nil, err
		}
		merged = append(merged, pageMerged...)
		if reachedOlder {
			return merged, nil
		}
		next, done, err := nextCursor(page.Repository.PullRequests.PageInfo)
		if err != nil || done {
			return merged, err
		}
		cursor = next
	}
	return nil, fmt.Errorf(
		"%w: over %d merged pull requests",
		errTooMuchActivity,
		maxDefaultBranchPages*defaultBranchPageSize,
	)
}

// pageVariables adds the cursor of the next page to a query's variables, on
// every page but the first.
func pageVariables(variables graphQLVariables, cursor string) graphQLVariables {
	if cursor != "" {
		variables[variableAfter] = cursor
	}
	return variables
}

// nextCursor reads a page's paging state: the cursor of the next page, or done
// on the last one. A page that announces another without its cursor is an
// error, since reading on would start over.
func nextCursor(pageInfo githubPageInfo) (string, bool, error) {
	if !pageInfo.HasNextPage {
		return "", true, nil
	}
	if pageInfo.EndCursor == "" {
		return "", false, errHistoryUnfinished
	}
	return pageInfo.EndCursor, false, nil
}

// mapHistoryCommits maps one page of history nodes.
func mapHistoryCommits(nodes []githubHistoryCommit, branch string) ([]entities.DefaultBranchCommit, error) {
	commits := make([]entities.DefaultBranchCommit, 0, len(nodes))
	for _, node := range nodes {
		commit, err := mapHistoryCommit(node, branch)
		if err != nil {
			return nil, err
		}
		commits = append(commits, commit)
	}
	return commits, nil
}

// mergedSince keeps the pull requests of one page merged since `since`, and
// reports whether the page reached one updated before it, after which every
// later pull request is older too.
func mergedSince(nodes []githubMergedPullRequest, since time.Time) ([]entities.MergedPullRequest, bool, error) {
	var merged []entities.MergedPullRequest
	for _, node := range nodes {
		pullRequest, updatedAt, err := mapMergedPullRequest(node)
		if err != nil {
			return nil, false, err
		}
		if updatedAt.Before(since) {
			return merged, true, nil
		}
		if !pullRequest.MergedAt.Before(since) {
			merged = append(merged, pullRequest)
		}
	}
	return merged, false, nil
}

// mapHistoryCommit maps one history node to the domain entity, keeping only
// the associated pull requests merged into the default branch.
func mapHistoryCommit(node githubHistoryCommit, branch string) (entities.DefaultBranchCommit, error) {
	committedAt, err := time.Parse(time.RFC3339, node.CommittedDate)
	if err != nil {
		return entities.DefaultBranchCommit{}, fmt.Errorf("commit %s: reading its date: %w", node.OID, err)
	}
	var pullRequests []int
	for _, pullRequest := range node.AssociatedPullRequests.Nodes {
		if pullRequest.MergedAt != "" && pullRequest.BaseRefName == branch {
			pullRequests = append(pullRequests, pullRequest.Number)
		}
	}
	return entities.DefaultBranchCommit{
		SHA:          node.OID,
		URL:          node.URL,
		Headline:     node.MessageHeadline,
		Author:       gitActorName(node.Author),
		Committer:    gitActorName(node.Committer),
		CommittedAt:  committedAt,
		PullRequests: pullRequests,
	}, nil
}

// mapMergedPullRequest maps one listed pull request to the domain entity and
// returns when it was last updated.
func mapMergedPullRequest(node githubMergedPullRequest) (entities.MergedPullRequest, time.Time, error) {
	updatedAt, err := time.Parse(time.RFC3339, node.UpdatedAt)
	if err != nil {
		return entities.MergedPullRequest{}, time.Time{}, fmt.Errorf(
			"pull request #%d: reading its update: %w",
			node.Number,
			err,
		)
	}
	mergedAt, err := time.Parse(time.RFC3339, node.MergedAt)
	if err != nil {
		return entities.MergedPullRequest{}, time.Time{}, fmt.Errorf(
			"pull request #%d: reading its merge: %w",
			node.Number,
			err,
		)
	}
	pullRequest := entities.MergedPullRequest{Number: node.Number, URL: node.URL, MergedAt: mergedAt}
	if node.Author != nil {
		pullRequest.Author = node.Author.Login
	}
	if node.MergedBy != nil {
		pullRequest.MergedBy = node.MergedBy.Login
	}
	return pullRequest, updatedAt, nil
}

// gitActorName is a commit actor's GitHub login, or the name git recorded
// when the e-mail belongs to no account.
func gitActorName(actor *githubGitActor) string {
	if actor == nil {
		return ""
	}
	if actor.User != nil && actor.User.Login != "" {
		return actor.User.Login
	}
	return actor.Name
}
