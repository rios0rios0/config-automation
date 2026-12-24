package repositories

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/google/go-github/v94/github"
	logger "github.com/sirupsen/logrus"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

const (
	// githubListPerPage is the upper bound the GitHub API accepts for
	// paginated list endpoints.
	githubListPerPage = 100

	// affiliationOwner and affiliationCollaborator pick, on /user/repos, the
	// repositories the token's user owns and those it was added to as a
	// collaborator.
	affiliationOwner        = "owner"
	affiliationCollaborator = "collaborator"
)

// mergeSettingsQuery asks GraphQL for the merge settings of one repository.
// GET /repos/{owner}/{repo} leaves them out of its answer to a token that
// cannot push to the repository, such as the read-only one the compliance
// audit runs with, while GraphQL answers them to any token that can read it.
const mergeSettingsQuery = `query($owner: String!, $name: String!) {
  repository(owner: $owner, name: $name) {
    squashMergeAllowed
    mergeCommitAllowed
    rebaseMergeAllowed
    autoMergeAllowed
    deleteBranchOnMerge
    allowUpdateBranch
  }
}`

// GoGithubRepositoriesRepository implements repositories.Repository
// by wrapping the google/go-github client. The mapping from go-github's
// `*github.Repository` into entities.Repository lives inline in this file;
// a separate mapper package would be overkill for one adapter.
type GoGithubRepositoriesRepository struct {
	client *github.Client
}

// NewGoGithubRepositoriesRepository is the constructor the composition root calls.
func NewGoGithubRepositoriesRepository(client *github.Client) *GoGithubRepositoriesRepository {
	return &GoGithubRepositoriesRepository{client: client}
}

// Ensure the interface is satisfied at compile time.
var _ repositories.Repository = (*GoGithubRepositoriesRepository)(nil)

// FindAuthenticatedLogin returns the login for the token the client
// was configured with.
func (r GoGithubRepositoriesRepository) FindAuthenticatedLogin(ctx context.Context) (string, error) {
	user, _, err := r.client.Users.Get(ctx, "")
	if err != nil {
		return "", err
	}
	if user == nil || user.Login == nil {
		return "", errors.New("authenticated user has no login")
	}
	return *user.Login, nil
}

// FindOwnerKind returns whether the owner is a User or Organization.
func (r GoGithubRepositoriesRepository) FindOwnerKind(
	ctx context.Context,
	owner string,
) (repositories.OwnerKind, error) {
	user, _, err := r.client.Users.Get(ctx, owner)
	if err != nil {
		return "", err
	}
	if user == nil || user.Type == nil {
		return "", fmt.Errorf("owner %s has no type", owner)
	}
	return repositories.OwnerKind(*user.Type), nil
}

// FindAllByOwner paginates the appropriate list endpoint based on
// whether the owner equals the authenticated user (so private repos
// stay visible) and whether the owner is a User or Organization. A user
// the token does not belong to is listed publicly plus through the
// repositories it shares with the token's user, so a machine user that is a
// collaborator there keeps the private ones.
func (r GoGithubRepositoriesRepository) FindAllByOwner(
	ctx context.Context,
	owner string,
	authenticated bool,
	kind repositories.OwnerKind,
) ([]entities.Repository, error) {
	var (
		collected []*github.Repository
		err       error
	)
	switch {
	case authenticated:
		// /user/repos retains private repo visibility.
		collected, err = r.listByAuthenticatedUser(ctx, affiliationOwner)
	case kind == repositories.OwnerKindOrganization:
		collected, err = r.listByOrganization(ctx, owner)
	default:
		collected, err = r.listSharedByUser(ctx, owner)
	}
	if err != nil {
		return nil, err
	}

	sort.Slice(collected, func(i, j int) bool {
		return nameOrEmpty(collected[i]) < nameOrEmpty(collected[j])
	})

	result := make([]entities.Repository, 0, len(collected))
	for _, repo := range collected {
		result = append(result, mapRepoListingToEntity(repo))
	}
	return result, nil
}

// listSharedByUser lists a user the token does not belong to.
// /users/{user}/repos returns public repositories only, so the private ones
// come from /user/repos with the collaborator affiliation and are merged in
// by ID. Both listings are narrowed to repositories this user owns: the
// collaborator one spans every owner the token's user works with, and the
// public one can carry a repository the user only collaborates on, which is
// neither theirs to audit nor one the token can push to. The second listing
// only adds to the first: when it fails, the failure is logged and the
// public listing stands, as it did before the second listing existed.
func (r GoGithubRepositoriesRepository) listSharedByUser(
	ctx context.Context,
	user string,
) ([]*github.Repository, error) {
	listed, err := r.listByUser(ctx, user)
	if err != nil {
		return nil, err
	}
	public := ownedBy(listed, user)
	shared, err := r.listByAuthenticatedUser(ctx, affiliationCollaborator)
	if err != nil {
		logger.WithError(err).WithField("owner", user).
			Warn("could not list the repositories shared with the token's user; keeping the public listing")
		return public, nil
	}
	return mergeByID(public, ownedBy(shared, user)), nil
}

// listByAuthenticatedUser pages through /user/repos for one affiliation.
func (r GoGithubRepositoriesRepository) listByAuthenticatedUser(
	ctx context.Context,
	affiliation string,
) ([]*github.Repository, error) {
	return paginate(func(page github.ListOptions) ([]*github.Repository, *github.Response, error) {
		return r.client.Repositories.ListByAuthenticatedUser(ctx, &github.RepositoryListByAuthenticatedUserOptions{
			Affiliation: affiliation,
			ListOptions: page,
		})
	})
}

// listByOrganization pages through /orgs/{org}/repos, which shows a member
// the private repositories it can reach.
func (r GoGithubRepositoriesRepository) listByOrganization(
	ctx context.Context,
	organization string,
) ([]*github.Repository, error) {
	return paginate(func(page github.ListOptions) ([]*github.Repository, *github.Response, error) {
		return r.client.Repositories.ListByOrg(ctx, organization, &github.RepositoryListByOrgOptions{
			Type:        "all",
			ListOptions: page,
		})
	})
}

// listByUser pages through /users/{user}/repos.
func (r GoGithubRepositoriesRepository) listByUser(
	ctx context.Context,
	user string,
) ([]*github.Repository, error) {
	return paginate(func(page github.ListOptions) ([]*github.Repository, *github.Response, error) {
		return r.client.Repositories.ListByUser(ctx, user, &github.RepositoryListByUserOptions{
			Type:        "owner",
			ListOptions: page,
		})
	})
}

// paginate follows a listing from its first page until GitHub reports no
// next one.
func paginate(
	fetch func(page github.ListOptions) ([]*github.Repository, *github.Response, error),
) ([]*github.Repository, error) {
	page := github.ListOptions{PerPage: githubListPerPage}
	collected := make([]*github.Repository, 0)
	for {
		batch, resp, err := fetch(page)
		if err != nil {
			return nil, err
		}
		collected = append(collected, batch...)
		if resp == nil || resp.NextPage == 0 {
			return collected, nil
		}
		page.Page = resp.NextPage
	}
}

// ownedBy keeps the repositories whose owner is `owner`. GitHub logins
// are case-insensitive.
func ownedBy(repos []*github.Repository, owner string) []*github.Repository {
	kept := make([]*github.Repository, 0, len(repos))
	for _, repo := range repos {
		if repo != nil && strings.EqualFold(ownerLogin(repo), owner) {
			kept = append(kept, repo)
		}
	}
	return kept
}

// mergeByID appends to listed each repository of extra whose ID it does not
// hold yet, so a public repository the token's user also collaborates on is
// listed once.
func mergeByID(listed, extra []*github.Repository) []*github.Repository {
	seen := make(map[int64]bool, len(listed)+len(extra))
	for _, repo := range listed {
		seen[repo.GetID()] = true
	}
	merged := slices.Clone(listed)
	for _, repo := range extra {
		id := repo.GetID()
		if id != 0 && seen[id] {
			continue
		}
		seen[id] = true
		merged = append(merged, repo)
	}
	return merged
}

// FindByName fetches full detail for one repository. This endpoint
// returns security_and_analysis, which the list endpoints omit. The merge
// settings it leaves out for a token that cannot push are read through
// GraphQL instead, so a read-only token audits them as they are rather than
// as the defaults the mapping falls back to.
func (r GoGithubRepositoriesRepository) FindByName(
	ctx context.Context,
	owner, name string,
) (entities.Repository, error) {
	repo, _, err := r.client.Repositories.Get(ctx, owner, name)
	if err != nil {
		return entities.Repository{}, err
	}
	if repo == nil {
		return entities.Repository{}, fmt.Errorf("repo %s/%s not found", owner, name)
	}
	if lacksMergeSettings(repo) {
		if err = r.fillMergeSettings(ctx, owner, name, repo); err != nil {
			return entities.Repository{}, fmt.Errorf("merge settings of %s/%s: %w", owner, name, err)
		}
	}
	return mapRepoDetailToEntity(repo), nil
}

// mergeSettings is the repository of mergeSettingsQuery's answer.
type mergeSettings struct {
	SquashMergeAllowed  bool `json:"squashMergeAllowed"`
	MergeCommitAllowed  bool `json:"mergeCommitAllowed"`
	RebaseMergeAllowed  bool `json:"rebaseMergeAllowed"`
	AutoMergeAllowed    bool `json:"autoMergeAllowed"`
	DeleteBranchOnMerge bool `json:"deleteBranchOnMerge"`
	AllowUpdateBranch   bool `json:"allowUpdateBranch"`
}

// mergeSettingsAnswer is GraphQL's answer to mergeSettingsQuery. A query
// GraphQL refuses still answers 200, with the reasons in Errors.
type mergeSettingsAnswer struct {
	Data struct {
		Repository *mergeSettings `json:"repository"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// lacksMergeSettings reports whether GitHub left any merge setting out of
// a repository's detail, which it does for a token that cannot push to it.
func lacksMergeSettings(repo *github.Repository) bool {
	return repo.AllowSquashMerge == nil || repo.AllowMergeCommit == nil || repo.AllowRebaseMerge == nil ||
		repo.AllowAutoMerge == nil || repo.DeleteBranchOnMerge == nil || repo.AllowUpdateBranch == nil
}

// fillMergeSettings reads the merge settings through GraphQL and sets each
// one the REST answer left out, keeping those it held.
func (r GoGithubRepositoriesRepository) fillMergeSettings(
	ctx context.Context,
	owner, name string,
	repo *github.Repository,
) error {
	query := map[string]any{
		"query":     mergeSettingsQuery,
		"variables": map[string]string{"owner": owner, "name": name},
	}
	req, err := r.client.NewRequest(ctx, http.MethodPost, graphQLURL(r.client), query)
	if err != nil {
		return err
	}
	var answer mergeSettingsAnswer
	if _, err = r.client.Do(req, &answer); err != nil {
		return err
	}
	if len(answer.Errors) > 0 {
		messages := make([]string, 0, len(answer.Errors))
		for _, refusal := range answer.Errors {
			messages = append(messages, refusal.Message)
		}
		return fmt.Errorf("graphql refused the query: %s", strings.Join(messages, "; "))
	}
	settings := answer.Data.Repository
	if settings == nil {
		return errors.New("graphql answered without the repository")
	}
	fillWhenMissing(&repo.AllowSquashMerge, settings.SquashMergeAllowed)
	fillWhenMissing(&repo.AllowMergeCommit, settings.MergeCommitAllowed)
	fillWhenMissing(&repo.AllowRebaseMerge, settings.RebaseMergeAllowed)
	fillWhenMissing(&repo.AllowAutoMerge, settings.AutoMergeAllowed)
	fillWhenMissing(&repo.DeleteBranchOnMerge, settings.DeleteBranchOnMerge)
	fillWhenMissing(&repo.AllowUpdateBranch, settings.AllowUpdateBranch)
	return nil
}

// graphQLURL is the GraphQL endpoint beside the client's REST base URL:
// https://api.github.com/graphql, and /api/graphql on GitHub Enterprise
// Server, whose REST base URL ends in /api/v3/. It is absolute because
// go-github refuses a relative path that climbs out of the base URL.
func graphQLURL(client *github.Client) string {
	return strings.TrimSuffix(client.BaseURL(), "v3/") + "graphql"
}

// fillWhenMissing sets a setting the REST answer left out.
func fillWhenMissing(setting **bool, value bool) {
	if *setting == nil {
		*setting = new(value)
	}
}

// Save PATCHes the policy-covered settings. Fields outside the
// policy are not touched.
func (r GoGithubRepositoriesRepository) Save(ctx context.Context, repo entities.Repository) error {
	patch := github.UpdateRepositoryRequest{
		DeleteBranchOnMerge: new(repo.Settings.DeleteBranchOnMerge),
		AllowAutoMerge:      new(repo.Settings.AllowAutoMerge),
		AllowSquashMerge:    new(repo.Settings.AllowSquashMerge),
		AllowRebaseMerge:    new(repo.Settings.AllowRebaseMerge),
		AllowMergeCommit:    new(repo.Settings.AllowMergeCommit),
		AllowUpdateBranch:   new(repo.Settings.AllowUpdateBranch),
		HasWiki:             new(repo.Settings.HasWiki),
		HasProjects:         new(repo.Settings.HasProjects),
	}
	_, _, err := r.client.Repositories.Update(ctx, repo.Owner, repo.Name, patch)
	return err
}

func mapRepoListingToEntity(repo *github.Repository) entities.Repository {
	return entities.Repository{
		Name:          stringOrEmpty(repo.Name),
		Owner:         ownerLogin(repo),
		Visibility:    stringOrEmpty(repo.Visibility),
		Private:       boolOrFalse(repo.Private),
		Fork:          boolOrFalse(repo.Fork),
		Archived:      boolOrFalse(repo.Archived),
		Disabled:      boolOrFalse(repo.Disabled),
		DefaultBranch: stringOrEmpty(repo.DefaultBranch),
	}
}

func mapRepoDetailToEntity(repo *github.Repository) entities.Repository {
	entity := mapRepoListingToEntity(repo)
	entity.Settings = entities.RepositorySettings{
		DeleteBranchOnMerge: boolOrFalse(repo.DeleteBranchOnMerge),
		AllowAutoMerge:      boolOrFalse(repo.AllowAutoMerge),
		AllowSquashMerge:    boolOrDefault(repo.AllowSquashMerge, true),
		AllowRebaseMerge:    boolOrDefault(repo.AllowRebaseMerge, true),
		AllowMergeCommit:    boolOrDefault(repo.AllowMergeCommit, true),
		AllowUpdateBranch:   boolOrFalse(repo.AllowUpdateBranch),
		HasWiki:             boolOrFalse(repo.HasWiki),
		HasProjects:         boolOrFalse(repo.HasProjects),
	}
	return entity
}

func ownerLogin(repo *github.Repository) string {
	if repo.Owner == nil || repo.Owner.Login == nil {
		return ""
	}
	return *repo.Owner.Login
}

func stringOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func boolOrFalse(b *bool) bool {
	if b == nil {
		return false
	}
	return *b
}

func boolOrDefault(b *bool, d bool) bool {
	if b == nil {
		return d
	}
	return *b
}

func nameOrEmpty(repo *github.Repository) string {
	if repo == nil || repo.Name == nil {
		return ""
	}
	return *repo.Name
}
