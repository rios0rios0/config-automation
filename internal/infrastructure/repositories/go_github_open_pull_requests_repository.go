package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/go-github/v93/github"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

const (
	// openPullRequestsPerPage is the largest page GraphQL's search returns.
	openPullRequestsPerPage = 100
	// searchResultsLimit is how many results GitHub's search returns at most
	// for one query, however it is paged.
	searchResultsLimit = 1000
	// maxSearchPages is how many pages searchResultsLimit fills.
	maxSearchPages = searchResultsLimit / openPullRequestsPerPage

	visibilityPrivate = "private"
	visibilityPublic  = "public"

	// ruleTypeRequiredStatusChecks is the rule type of a ruleset's required
	// status checks.
	ruleTypeRequiredStatusChecks = "REQUIRED_STATUS_CHECKS"
)

// openPullRequestsQuery searches the open, non-draft pull requests one author
// opened in the live repositories of one owner. The search qualifiers narrow
// it, and the domain checks every field again.
//
// The default branch's rules are the active ruleset rules that apply to it,
// which any account that can read the repository sees (`Ref.rules`), so the
// bot reads them; classic branch protection would need an administrator and is
// left out, since harden-repos writes the required gate into the ruleset. A
// branch holds 2 to 9 rules today: a hundred is far beyond it, and a rule left
// unread could only make the marker skip, never mark.
//
// The timeline filter is read through `filteredCount`, never `totalCount`:
// GitHub answers `totalCount` with the number of every timeline item, whatever
// `itemTypes` asks for (6 for rios0rios0/terraform-provider-http#325 on
// 2026-12-17, which never had auto-merge, where `filteredCount` was 0).
const openPullRequestsQuery = `query($search: String!, $first: Int!, $after: String) {
  search(query: $search, type: ISSUE, first: $first, after: $after) {
    issueCount
    pageInfo {
      hasNextPage
      endCursor
    }
    nodes {
      ... on PullRequest {
        id
        number
        url
        isDraft
        baseRefName
        author {
          login
        }
        autoMergeRequest {
          enabledAt
        }
        timelineItems(itemTypes: [AUTO_MERGE_ENABLED_EVENT, AUTO_MERGE_DISABLED_EVENT], first: 1) {
          filteredCount
        }
        repository {
          name
          isFork
          isPrivate
          isArchived
          autoMergeAllowed
          owner {
            login
          }
          defaultBranchRef {
            name
            rules(first: 100) {
              nodes {
                type
                parameters {
                  ... on RequiredStatusChecksParameters {
                    requiredStatusChecks {
                      context
                    }
                  }
                }
              }
            }
          }
        }
      }
    }
  }
}`

// enableAutoMergeMutation turns on auto-merge for one pull request. It is the
// only write this adapter performs: nothing here approves or merges.
const enableAutoMergeMutation = `mutation($pullRequestId: ID!, $mergeMethod: PullRequestMergeMethod!) {
  enablePullRequestAutoMerge(input: {pullRequestId: $pullRequestId, mergeMethod: $mergeMethod}) {
    pullRequest {
      number
    }
  }
}`

// graphQLMergeMethods maps the domain's merge methods to GraphQL's
// PullRequestMergeMethod values.
func graphQLMergeMethods() map[string]string {
	return map[string]string{
		"merge":  "MERGE",
		"squash": "SQUASH",
		"rebase": "REBASE",
	}
}

var (
	// errSearchTooLarge reports a search with more results than GitHub
	// returns, which could only ever be listed in part.
	errSearchTooLarge = errors.New("the search matched more pull requests than GitHub returns")
	// errSearchUnfinished reports a search whose pages did not end.
	errSearchUnfinished = errors.New("the search reported another page it did not deliver")
)

// GoGithubOpenPullRequestsRepository implements
// repositories.OpenPullRequestsRepository over GitHub's GraphQL API, through
// the go-github client: one search per author lists the pull requests, and the
// `enablePullRequestAutoMerge` mutation marks one.
type GoGithubOpenPullRequestsRepository struct {
	client *github.Client
}

// NewGoGithubOpenPullRequestsRepository is the constructor the composition
// root calls.
func NewGoGithubOpenPullRequestsRepository(client *github.Client) *GoGithubOpenPullRequestsRepository {
	return &GoGithubOpenPullRequestsRepository{client: client}
}

// Ensure the interface is satisfied at compile time.
var _ repositories.OpenPullRequestsRepository = (*GoGithubOpenPullRequestsRepository)(nil)

// githubLogin is a login as GraphQL answers it.
type githubLogin struct {
	Login string `json:"login"`
}

// githubOpenPullRequest is one pull request of openPullRequestsQuery's
// answer. A node that is not a pull request decodes with an empty ID.
type githubOpenPullRequest struct {
	ID               string       `json:"id"`
	Number           int          `json:"number"`
	URL              string       `json:"url"`
	IsDraft          bool         `json:"isDraft"`
	BaseRefName      string       `json:"baseRefName"`
	Author           *githubLogin `json:"author"`
	AutoMergeRequest *struct {
		EnabledAt string `json:"enabledAt"`
	} `json:"autoMergeRequest"`
	TimelineItems struct {
		FilteredCount int `json:"filteredCount"`
	} `json:"timelineItems"`
	Repository struct {
		Name             string      `json:"name"`
		IsFork           bool        `json:"isFork"`
		IsPrivate        bool        `json:"isPrivate"`
		IsArchived       bool        `json:"isArchived"`
		AutoMergeAllowed bool        `json:"autoMergeAllowed"`
		Owner            githubLogin `json:"owner"`
		DefaultBranchRef *struct {
			Name  string `json:"name"`
			Rules struct {
				Nodes []githubBranchRule `json:"nodes"`
			} `json:"rules"`
		} `json:"defaultBranchRef"`
	} `json:"repository"`
}

// githubBranchRule is one ruleset rule of a branch. Its parameters carry the
// required status checks only when it is a REQUIRED_STATUS_CHECKS rule.
type githubBranchRule struct {
	Type       string `json:"type"`
	Parameters *struct {
		RequiredStatusChecks []struct {
			Context string `json:"context"`
		} `json:"requiredStatusChecks"`
	} `json:"parameters"`
}

// githubOpenPullRequestsPage is the data of one page of openPullRequestsQuery.
type githubOpenPullRequestsPage struct {
	Search *struct {
		IssueCount int `json:"issueCount"`
		PageInfo   struct {
			HasNextPage bool   `json:"hasNextPage"`
			EndCursor   string `json:"endCursor"`
		} `json:"pageInfo"`
		Nodes []githubOpenPullRequest `json:"nodes"`
	} `json:"search"`
}

// FindAllByAuthor pages through the search until it ends. A search larger than
// GitHub returns, or one whose pages do not end, is an error rather than a
// shorter list.
func (r GoGithubOpenPullRequestsRepository) FindAllByAuthor(
	ctx context.Context,
	owner, author string,
) ([]entities.OpenPullRequest, error) {
	search := fmt.Sprintf("is:pr is:open draft:false archived:false user:%s author:%s", owner, author)
	var found []entities.OpenPullRequest
	cursor := ""
	for range maxSearchPages {
		variables := graphQLVariables{"search": search, "first": openPullRequestsPerPage}
		if cursor != "" {
			variables["after"] = cursor
		}
		page, err := postGraphQL[githubOpenPullRequestsPage](ctx, r.client, openPullRequestsQuery, variables)
		if err != nil {
			return nil, err
		}
		if page.Search == nil {
			return nil, errors.New("graphql answered without the search")
		}
		if page.Search.IssueCount > searchResultsLimit {
			return nil, fmt.Errorf("%w: %d", errSearchTooLarge, page.Search.IssueCount)
		}
		for _, node := range page.Search.Nodes {
			if node.ID == "" {
				continue
			}
			found = append(found, mapOpenPullRequestToEntity(node))
		}
		if !page.Search.PageInfo.HasNextPage {
			return found, nil
		}
		if page.Search.PageInfo.EndCursor == "" {
			return nil, errSearchUnfinished
		}
		cursor = page.Search.PageInfo.EndCursor
	}
	return nil, errSearchUnfinished
}

// EnableAutoMerge runs enableAutoMergeMutation for the pull request. GitHub's
// refusal, such as a pull request that could already merge or a repository
// that does not allow auto-merge, comes back as the error.
func (r GoGithubOpenPullRequestsRepository) EnableAutoMerge(
	ctx context.Context,
	pullRequest entities.OpenPullRequest,
	method string,
) error {
	mergeMethod, known := graphQLMergeMethods()[method]
	if !known {
		return fmt.Errorf("unknown merge method %q", method)
	}
	variables := graphQLVariables{"pullRequestId": pullRequest.ID, "mergeMethod": mergeMethod}
	result, err := postGraphQL[githubEnableAutoMergeResult](ctx, r.client, enableAutoMergeMutation, variables)
	if err != nil {
		return err
	}
	if result.EnablePullRequestAutoMerge == nil {
		return errors.New("graphql answered without the mutation's result")
	}
	return nil
}

// githubEnableAutoMergeResult is the data of enableAutoMergeMutation's answer.
type githubEnableAutoMergeResult struct {
	EnablePullRequestAutoMerge *struct {
		PullRequest *struct {
			Number int `json:"number"`
		} `json:"pullRequest"`
	} `json:"enablePullRequestAutoMerge"`
}

// mapOpenPullRequestToEntity maps one search node to the domain entity. The
// repository's merge settings carry only `autoMergeAllowed`, the one the
// marker reads.
func mapOpenPullRequestToEntity(node githubOpenPullRequest) entities.OpenPullRequest {
	visibility := visibilityPublic
	if node.Repository.IsPrivate {
		visibility = visibilityPrivate
	}
	defaultBranch := ""
	var requiredChecks []string
	if node.Repository.DefaultBranchRef != nil {
		defaultBranch = node.Repository.DefaultBranchRef.Name
		requiredChecks = requiredCheckContexts(node.Repository.DefaultBranchRef.Rules.Nodes)
	}
	author := ""
	if node.Author != nil {
		author = node.Author.Login
	}
	return entities.OpenPullRequest{
		ID:                          node.ID,
		Number:                      node.Number,
		URL:                         node.URL,
		Author:                      author,
		BaseBranch:                  node.BaseRefName,
		Draft:                       node.IsDraft,
		AutoMergeEnabled:            node.AutoMergeRequest != nil,
		AutoMergeToggled:            node.TimelineItems.FilteredCount > 0 || node.AutoMergeRequest != nil,
		DefaultBranchRequiredChecks: requiredChecks,
		Repository: entities.Repository{
			Name:          node.Repository.Name,
			Owner:         node.Repository.Owner.Login,
			Visibility:    visibility,
			Private:       node.Repository.IsPrivate,
			Fork:          node.Repository.IsFork,
			Archived:      node.Repository.IsArchived,
			DefaultBranch: defaultBranch,
			Settings:      entities.RepositorySettings{AllowAutoMerge: node.Repository.AutoMergeAllowed},
		},
	}
}

// requiredCheckContexts returns the contexts every REQUIRED_STATUS_CHECKS rule
// of a branch requires, in the order GitHub lists them.
func requiredCheckContexts(rules []githubBranchRule) []string {
	var contexts []string
	for _, rule := range rules {
		if rule.Type != ruleTypeRequiredStatusChecks || rule.Parameters == nil {
			continue
		}
		for _, check := range rule.Parameters.RequiredStatusChecks {
			contexts = append(contexts, check.Context)
		}
	}
	return contexts
}

// graphQLRefusal is one reason GraphQL gives for refusing a request.
type graphQLRefusal struct {
	Message string `json:"message"`
}

// graphQLVariables are the variables of one GraphQL request.
type graphQLVariables map[string]any

// postGraphQL sends one GraphQL request through the go-github client and
// decodes its data as T. GraphQL answers a refused request with 200 and the
// reasons in `errors`, so those are an error here too.
func postGraphQL[T any](
	ctx context.Context,
	client *github.Client,
	query string,
	variables graphQLVariables,
) (T, error) {
	var data T
	body := map[string]any{"query": query, "variables": variables}
	req, err := client.NewRequest(ctx, http.MethodPost, graphQLURL(client), body)
	if err != nil {
		return data, err
	}
	var answer struct {
		Data   json.RawMessage  `json:"data"`
		Errors []graphQLRefusal `json:"errors"`
	}
	if _, err = client.Do(req, &answer); err != nil {
		return data, err
	}
	if len(answer.Errors) > 0 {
		messages := make([]string, 0, len(answer.Errors))
		for _, refusal := range answer.Errors {
			messages = append(messages, refusal.Message)
		}
		return data, fmt.Errorf("graphql refused the request: %s", strings.Join(messages, "; "))
	}
	if len(answer.Data) == 0 || string(answer.Data) == "null" {
		return data, errors.New("graphql answered without data")
	}
	err = json.Unmarshal(answer.Data, &data)
	return data, err
}
