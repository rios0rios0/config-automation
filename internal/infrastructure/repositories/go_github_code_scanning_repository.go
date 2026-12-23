package repositories

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/google/go-github/v93/github"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

const (
	// branchRulesPerPage is the largest page of rules GraphQL returns. No
	// branch here holds over 10 rules, so one page is all of them, and more
	// than a page is an error rather than a cut.
	branchRulesPerPage = 100
	// variableRef is the variable of requiredCodeScanningQuery that names
	// the branch.
	variableRef = "ref"
	// noAnalysisMessage is what GitHub's 404 says when no tool ever uploaded
	// an analysis to the repository. Its other 404, `Not Found`, says that
	// the token cannot see the repository, and nothing about its analyses.
	noAnalysisMessage = "no analysis found"
)

// requiredCodeScanningQuery reads the rules in force on one branch: those of
// every active ruleset that applies to it, the repository's or its
// organization's, under any name. Any account that can read the repository
// sees them. Only a rule that requires code scanning results has
// CodeScanningParameters, so every other one answers without tools.
//
// GraphQL rather than REST's `rules/branches/{branch}`, because it costs one
// point of a budget of its own instead of one of the 5,000 REST calls an hour
// that everything on the account shares, and that an audit has run out of
// before.
const requiredCodeScanningQuery = `query($owner: String!, $name: String!, $ref: String!, $first: Int!) {
  repository(owner: $owner, name: $name) {
    ref(qualifiedName: $ref) {
      rules(first: $first) {
        pageInfo {
          hasNextPage
        }
        nodes {
          parameters {
            ... on CodeScanningParameters {
              codeScanningTools {
                tool
              }
            }
          }
        }
      }
    }
  }
}`

var (
	// errRulesUnreadable reports a branch GraphQL answered without its rules.
	errRulesUnreadable = errors.New("graphql answered the branch without its rules")
	// errTooManyRules reports a branch with more rules than one page holds.
	errTooManyRules = errors.New("the branch holds more rules than one read takes")
)

// GoGithubCodeScanningRepository implements
// repositories.CodeScanningRepository through the go-github client: GraphQL
// for the rules, REST for the analyses, which GraphQL does not have. Unlike
// the rules, the analyses are refused to an anonymous request even on a public
// repository (401), so a fine-grained token needs a permission for them:
// `Code scanning alerts: read`.
type GoGithubCodeScanningRepository struct {
	client *github.Client
}

// NewGoGithubCodeScanningRepository is the constructor the composition root calls.
func NewGoGithubCodeScanningRepository(client *github.Client) *GoGithubCodeScanningRepository {
	return &GoGithubCodeScanningRepository{client: client}
}

// Ensure the interface is satisfied at compile time.
var _ repositories.CodeScanningRepository = (*GoGithubCodeScanningRepository)(nil)

// githubCodeScanningRule is one rule of a branch. Its parameters carry tools
// only when it requires code scanning results, and are null when it takes none.
type githubCodeScanningRule struct {
	Parameters *struct {
		CodeScanningTools []struct {
			Tool string `json:"tool"`
		} `json:"codeScanningTools"`
	} `json:"parameters"`
}

// githubCodeScanningRules is the data of requiredCodeScanningQuery.
type githubCodeScanningRules struct {
	Repository *struct {
		Ref *struct {
			Rules *struct {
				PageInfo githubPageInfo           `json:"pageInfo"`
				Nodes    []githubCodeScanningRule `json:"nodes"`
			} `json:"rules"`
		} `json:"ref"`
	} `json:"repository"`
}

// FindAllRequiredTools reads the rules in force on the branch and keeps the
// tools of the code scanning ones. A repository without that branch, an empty
// one, has no rule in force.
func (r GoGithubCodeScanningRepository) FindAllRequiredTools(
	ctx context.Context,
	owner, name, branch string,
) ([]string, error) {
	data, err := postGraphQL[githubCodeScanningRules](ctx, r.client, requiredCodeScanningQuery, graphQLVariables{
		variableOwner: owner,
		variableName:  name,
		variableRef:   entities.BranchRef(branch),
		variableFirst: branchRulesPerPage,
	})
	if err != nil {
		return nil, err
	}
	if data.Repository == nil {
		return nil, errRepositoryUnreadable
	}
	if data.Repository.Ref == nil {
		return []string{}, nil
	}
	rules := data.Repository.Ref.Rules
	if rules == nil {
		return nil, errRulesUnreadable
	}
	if rules.PageInfo.HasNextPage {
		return nil, errTooManyRules
	}
	return requiredTools(rules.Nodes), nil
}

// FindAllAnalysesByTool reads one page of
// `GET /repos/{owner}/{repo}/code-scanning/analyses` for the tool and the
// branch, latest first. go-github's own listing cannot filter by tool, and
// without that filter another tool's uploads can fill the page. GitHub
// answers 404 when no tool ever uploaded anything (noAnalysisMessage), and
// 200 with an empty list when only others did, or this one elsewhere.
func (r GoGithubCodeScanningRepository) FindAllAnalysesByTool(
	ctx context.Context,
	owner, name, branch, tool string,
) ([]entities.CodeScanningAnalysis, error) {
	query := url.Values{}
	query.Set("tool_name", tool)
	query.Set("ref", entities.BranchRef(branch))
	query.Set("per_page", strconv.Itoa(githubListPerPage))
	path := fmt.Sprintf("repos/%v/%v/code-scanning/analyses?%s", owner, name, query.Encode())
	req, err := r.client.NewRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	var listed []*github.ScanningAnalysis
	if _, err = r.client.Do(req, &listed); err != nil {
		if isNoAnalysis(err) {
			return []entities.CodeScanningAnalysis{}, nil
		}
		if isStatusCode(err, http.StatusForbidden) {
			return nil, fmt.Errorf("%w (a token needs `Code scanning alerts: read` for it)", err)
		}
		return nil, err
	}
	analyses := make([]entities.CodeScanningAnalysis, 0, len(listed))
	for _, analysis := range listed {
		if analysis != nil {
			analyses = append(analyses, entities.CodeScanningAnalysis{Error: analysis.GetError()})
		}
	}
	return analyses, nil
}

// requiredTools returns the tools the rules name, each once, sorted: two
// rulesets can require the same one.
func requiredTools(rules []githubCodeScanningRule) []string {
	tools := make([]string, 0)
	for _, rule := range rules {
		if rule.Parameters == nil {
			continue
		}
		for _, required := range rule.Parameters.CodeScanningTools {
			tools = append(tools, required.Tool)
		}
	}
	slices.Sort(tools)
	return slices.Compact(tools)
}

// isNoAnalysis reports whether err is GitHub saying that the repository holds
// no analysis. It reads the message, not the status alone: a 404 of another
// kind taken for this one would report every repository a token cannot read as
// one that nothing scans.
func isNoAnalysis(err error) bool {
	var refusal *github.ErrorResponse
	return isStatusCode(err, http.StatusNotFound) && errors.As(err, &refusal) &&
		strings.EqualFold(refusal.Message, noAnalysisMessage)
}
