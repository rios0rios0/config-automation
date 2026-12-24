package repositories_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-github/v94/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
	infra "github.com/rios0rios0/config-automation/internal/infrastructure/repositories"
	"github.com/rios0rios0/config-automation/test/domain/builders"
)

// listingResponse is what the listing server answers on one route.
type listingResponse struct {
	status int    // 200 when zero
	body   string // the JSON body
	next   string // the route of the next page, sent as a Link header
}

// listingServer answers repository listings by route, which is the API path
// plus the `affiliation` and `page` parameters, and records every route it is
// asked for. A route it does not know answers 404.
type listingServer struct {
	responses map[string]listingResponse
	mutex     sync.Mutex
	asked     []string
}

// routes returns the routes asked for so far, in order.
func (s *listingServer) routes() []string {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return slices.Clone(s.asked)
}

func (s *listingServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route := listingRoute(r)
	s.mutex.Lock()
	s.asked = append(s.asked, route)
	s.mutex.Unlock()

	response, known := s.responses[route]
	if !known {
		http.NotFound(w, r)
		return
	}
	if response.next != "" {
		w.Header().Set("Link", `</api/v3`+response.next+`>; rel="next"`)
	}
	w.Header().Set("Content-Type", "application/json")
	if response.status != 0 {
		w.WriteHeader(response.status)
	}
	_, _ = w.Write([]byte(response.body))
}

// listingRoute keys a request by its path below the API prefix and the two
// parameters a listing varies on.
func listingRoute(r *http.Request) string {
	route := strings.TrimPrefix(r.URL.Path, "/api/v3")
	query := url.Values{}
	for _, name := range []string{"affiliation", "page"} {
		if value := r.URL.Query().Get(name); value != "" {
			query.Set(name, value)
		}
	}
	if len(query) > 0 {
		route += "?" + query.Encode()
	}
	return route
}

// newListingRepository returns the repository under test, pointed at a
// listing server that answers with responses.
func newListingRepository(
	t *testing.T,
	responses map[string]listingResponse,
) (*infra.GoGithubRepositoriesRepository, *listingServer) {
	t.Helper()
	listing := &listingServer{responses: responses}
	server := httptest.NewServer(listing)
	t.Cleanup(server.Close)

	client, err := github.NewClient(
		github.WithTransport(server.Client().Transport),
		github.WithEnterpriseURLs(server.URL, server.URL),
	)
	require.NoError(t, err)
	return infra.NewGoGithubRepositoriesRepository(client), listing
}

// listed renders repositories as the JSON body of a listing.
func listed(t *testing.T, repos ...*github.Repository) string {
	t.Helper()
	if repos == nil {
		repos = []*github.Repository{}
	}
	body, err := json.Marshal(repos)
	require.NoError(t, err)
	return string(body)
}

// listedRepo is one repository as a listing returns it.
func listedRepo(id int64, owner, name string, private bool) *github.Repository {
	visibility := "public"
	if private {
		visibility = "private"
	}
	return &github.Repository{
		ID:            new(id),
		Name:          new(name),
		Owner:         &github.User{Login: new(owner)},
		Private:       new(private),
		Visibility:    new(visibility),
		DefaultBranch: new("main"),
	}
}

// qualifiedNames lists the repositories as `owner/name`, in order.
func qualifiedNames(repos []entities.Repository) []string {
	names := make([]string, 0, len(repos))
	for _, repo := range repos {
		names = append(names, repo.Owner+"/"+repo.Name)
	}
	return names
}

func TestGoGithubRepositoriesRepositoryFindAllByOwner(t *testing.T) {
	t.Parallel()

	t.Run("should add the owner's private repositories when the token is another user's", func(t *testing.T) {
		t.Parallel()
		// given — the collaborator listing spans every owner the token's
		// user works with, and repeats a public repository.
		repository, _ := newListingRepository(t, map[string]listingResponse{
			"/users/rios0rios0/repos": {body: listed(t,
				listedRepo(1, "rios0rios0", "zeta", false),
				listedRepo(2, "rios0rios0", "alpha", false),
			)},
			"/user/repos?affiliation=collaborator": {body: listed(t,
				listedRepo(2, "rios0rios0", "alpha", false),
				listedRepo(3, "rios0rios0", "hidden", true),
				listedRepo(4, "someone-else", "elsewhere", true),
			)},
		})

		// when
		repos, err := repository.FindAllByOwner(
			context.Background(),
			"rios0rios0",
			false,
			repositories.OwnerKindUser,
		)

		// then
		require.NoError(t, err)
		assert.Equal(t, []string{"rios0rios0/alpha", "rios0rios0/hidden", "rios0rios0/zeta"}, qualifiedNames(repos))
		assert.True(t, repos[1].Private)
	})

	t.Run("should drop a repository another owner holds from the owner's public listing", func(t *testing.T) {
		t.Parallel()
		// given — /users/{owner}/repos can carry a repository the owner only
		// collaborates on, which is neither theirs to audit nor the token's to push.
		repository, _ := newListingRepository(t, map[string]listingResponse{
			"/users/rios0rios0/repos": {body: listed(t,
				listedRepo(1, "rios0rios0", "alpha", false),
				listedRepo(5, "fnk0c", "database-sync", false),
			)},
			"/user/repos?affiliation=collaborator": {body: listed(t)},
		})

		// when
		repos, err := repository.FindAllByOwner(context.Background(), "rios0rios0", false, repositories.OwnerKindUser)

		// then
		require.NoError(t, err)
		assert.Equal(t, []string{"rios0rios0/alpha"}, qualifiedNames(repos))
	})

	t.Run("should match the owner's login regardless of case", func(t *testing.T) {
		t.Parallel()
		// given
		repository, _ := newListingRepository(t, map[string]listingResponse{
			"/users/RIOS0RIOS0/repos": {body: listed(t, listedRepo(1, "rios0rios0", "alpha", false))},
			"/user/repos?affiliation=collaborator": {body: listed(t,
				listedRepo(3, "rios0rios0", "hidden", true),
			)},
		})

		// when
		repos, err := repository.FindAllByOwner(context.Background(), "RIOS0RIOS0", false, repositories.OwnerKindUser)

		// then
		require.NoError(t, err)
		assert.Equal(t, []string{"rios0rios0/alpha", "rios0rios0/hidden"}, qualifiedNames(repos))
	})

	t.Run("should follow every page of the collaborator listing", func(t *testing.T) {
		t.Parallel()
		// given
		repository, _ := newListingRepository(t, map[string]listingResponse{
			"/users/rios0rios0/repos": {body: listed(t)},
			"/user/repos?affiliation=collaborator": {
				body: listed(t, listedRepo(6, "rios0rios0", "first", true)),
				next: "/user/repos?affiliation=collaborator&page=2",
			},
			"/user/repos?affiliation=collaborator&page=2": {
				body: listed(t, listedRepo(7, "rios0rios0", "second", true)),
			},
		})

		// when
		repos, err := repository.FindAllByOwner(context.Background(), "rios0rios0", false, repositories.OwnerKindUser)

		// then
		require.NoError(t, err)
		assert.Equal(t, []string{"rios0rios0/first", "rios0rios0/second"}, qualifiedNames(repos))
	})

	t.Run("should keep the public listing when the collaborator listing fails", func(t *testing.T) {
		t.Parallel()
		// given — a token that cannot list its own collaborations is no
		// worse off than before the collaborator listing existed.
		repository, _ := newListingRepository(t, map[string]listingResponse{
			"/users/rios0rios0/repos": {body: listed(t, listedRepo(1, "rios0rios0", "alpha", false))},
			"/user/repos?affiliation=collaborator": {
				status: http.StatusForbidden,
				body:   `{"message":"Resource not accessible by personal access token"}`,
			},
		})

		// when
		repos, err := repository.FindAllByOwner(context.Background(), "rios0rios0", false, repositories.OwnerKindUser)

		// then
		require.NoError(t, err)
		assert.Equal(t, []string{"rios0rios0/alpha"}, qualifiedNames(repos))
	})

	t.Run("should fail when the owner's public listing fails", func(t *testing.T) {
		t.Parallel()
		// given
		repository, server := newListingRepository(t, map[string]listingResponse{
			"/users/rios0rios0/repos": {status: http.StatusInternalServerError, body: `{"message":"boom"}`},
		})

		// when
		repos, err := repository.FindAllByOwner(context.Background(), "rios0rios0", false, repositories.OwnerKindUser)

		// then
		require.Error(t, err)
		assert.Nil(t, repos)
		assert.Equal(t, []string{"/users/rios0rios0/repos"}, server.routes())
	})

	t.Run("should list only the token's own repositories when the token belongs to the owner", func(t *testing.T) {
		t.Parallel()
		// given
		repository, server := newListingRepository(t, map[string]listingResponse{
			"/user/repos?affiliation=owner": {body: listed(t,
				listedRepo(3, "rios0rios0", "hidden", true),
				listedRepo(2, "rios0rios0", "alpha", false),
			)},
		})

		// when
		repos, err := repository.FindAllByOwner(context.Background(), "rios0rios0", true, repositories.OwnerKindUser)

		// then
		require.NoError(t, err)
		assert.Equal(t, []string{"rios0rios0/alpha", "rios0rios0/hidden"}, qualifiedNames(repos))
		assert.Equal(t, []string{"/user/repos?affiliation=owner"}, server.routes())
	})

	t.Run("should list an organization through its own listing only", func(t *testing.T) {
		t.Parallel()
		// given
		repository, server := newListingRepository(t, map[string]listingResponse{
			"/orgs/medhub-life/repos": {body: listed(t, listedRepo(8, "medhub-life", "backend", true))},
		})

		// when
		repos, err := repository.FindAllByOwner(
			context.Background(), "medhub-life", false, repositories.OwnerKindOrganization)

		// then
		require.NoError(t, err)
		assert.Equal(t, []string{"medhub-life/backend"}, qualifiedNames(repos))
		assert.Equal(t, []string{"/orgs/medhub-life/repos"}, server.routes())
	})
}

// detailServer answers the REST detail of rios0rios0/alpha and the GraphQL
// endpoint, and records the body of every GraphQL request it is sent.
type detailServer struct {
	rest    string // the body of GET /repos/rios0rios0/alpha
	graphQL string // the body of POST /graphql
	mutex   sync.Mutex
	queries []string
}

// graphQLQueries returns the GraphQL request bodies sent so far, in order.
func (s *detailServer) graphQLQueries() []string {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return slices.Clone(s.queries)
}

func (s *detailServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/v3/repos/rios0rios0/alpha":
		_, _ = w.Write([]byte(s.rest))
	case r.Method == http.MethodPost && r.URL.Path == "/api/graphql":
		body, _ := io.ReadAll(r.Body)
		s.mutex.Lock()
		s.queries = append(s.queries, string(body))
		s.mutex.Unlock()
		_, _ = w.Write([]byte(s.graphQL))
	default:
		http.NotFound(w, r)
	}
}

// newDetailRepository returns the repository under test, pointed at a
// detail server that answers REST with rest and GraphQL with graphQL.
func newDetailRepository(
	t *testing.T,
	rest, graphQL string,
) (*infra.GoGithubRepositoriesRepository, *detailServer) {
	t.Helper()
	detail := &detailServer{rest: rest, graphQL: graphQL}
	server := httptest.NewServer(detail)
	t.Cleanup(server.Close)

	client, err := github.NewClient(
		github.WithTransport(server.Client().Transport),
		github.WithEnterpriseURLs(server.URL, server.URL),
	)
	require.NoError(t, err)
	return infra.NewGoGithubRepositoriesRepository(client), detail
}

// detailed renders one repository as the JSON body of its REST detail.
func detailed(t *testing.T, repo *github.Repository) string {
	t.Helper()
	body, err := json.Marshal(repo)
	require.NoError(t, err)
	return string(body)
}

// graphQLMergeSettings is GraphQL's answer for rios0rios0/alpha. Squash and
// merge commits are off, where the REST mapping would default them on.
const graphQLMergeSettings = `{"data":{"repository":{"squashMergeAllowed":false,"mergeCommitAllowed":false,` +
	`"rebaseMergeAllowed":true,"autoMergeAllowed":true,"deleteBranchOnMerge":true,"allowUpdateBranch":true}}}`

func TestGoGithubRepositoriesRepositoryFindByName(t *testing.T) {
	t.Parallel()

	t.Run("should keep the REST merge settings when the token can push", func(t *testing.T) {
		t.Parallel()
		// given — GitHub answers the merge settings over REST to a token
		// that can push.
		repo := listedRepo(1, "rios0rios0", "alpha", false)
		repo.AllowSquashMerge = new(false)
		repo.AllowMergeCommit = new(true)
		repo.AllowRebaseMerge = new(true)
		repo.AllowAutoMerge = new(true)
		repo.DeleteBranchOnMerge = new(true)
		repo.AllowUpdateBranch = new(true)
		repository, detail := newDetailRepository(t, detailed(t, repo), graphQLMergeSettings)

		// when
		found, err := repository.FindByName(context.Background(), "rios0rios0", "alpha")

		// then
		require.NoError(t, err)
		assert.Equal(t, entities.RepositorySettings{
			DeleteBranchOnMerge: true,
			AllowAutoMerge:      true,
			AllowSquashMerge:    false,
			AllowRebaseMerge:    true,
			AllowMergeCommit:    true,
			AllowUpdateBranch:   true,
		}, found.Settings)
		assert.Empty(t, detail.graphQLQueries())
	})

	t.Run("should read the merge settings through GraphQL when the REST answer leaves them out", func(t *testing.T) {
		t.Parallel()
		// given — GitHub leaves the merge settings out of its REST answer to
		// a token that cannot push, as with the audit's read-only one.
		repository, detail := newDetailRepository(t,
			detailed(t, listedRepo(1, "rios0rios0", "alpha", false)),
			graphQLMergeSettings,
		)

		// when
		found, err := repository.FindByName(context.Background(), "rios0rios0", "alpha")

		// then
		require.NoError(t, err)
		assert.Equal(t, entities.RepositorySettings{
			DeleteBranchOnMerge: true,
			AllowAutoMerge:      true,
			AllowSquashMerge:    false,
			AllowRebaseMerge:    true,
			AllowMergeCommit:    false,
			AllowUpdateBranch:   true,
		}, found.Settings)
		queries := detail.graphQLQueries()
		require.Len(t, queries, 1)
		var sent struct {
			Variables map[string]string `json:"variables"`
		}
		require.NoError(t, json.Unmarshal([]byte(queries[0]), &sent))
		assert.Equal(t, map[string]string{"owner": "rios0rios0", "name": "alpha"}, sent.Variables)
	})

	t.Run("should fail when GraphQL refuses the merge settings query", func(t *testing.T) {
		t.Parallel()
		// given
		repository, _ := newDetailRepository(t,
			detailed(t, listedRepo(1, "rios0rios0", "alpha", false)),
			`{"errors":[{"message":"Resource not accessible by personal access token"}]}`,
		)

		// when
		_, err := repository.FindByName(context.Background(), "rios0rios0", "alpha")

		// then
		require.ErrorContains(t, err, "Resource not accessible by personal access token")
	})

	t.Run("should fail when GraphQL answers without the repository", func(t *testing.T) {
		t.Parallel()
		// given
		repository, _ := newDetailRepository(t,
			detailed(t, listedRepo(1, "rios0rios0", "alpha", false)),
			`{"data":{"repository":null}}`,
		)

		// when
		_, err := repository.FindByName(context.Background(), "rios0rios0", "alpha")

		// then
		require.ErrorContains(t, err, "without the repository")
	})
}

func TestGoGithubRepositoriesRepositorySave(t *testing.T) {
	t.Parallel()

	const path = "/api/v3/repos/rios0rios0/example"

	t.Run("should PATCH every setting, the ones that are off included, and nothing else", func(t *testing.T) {
		t.Parallel()
		// given
		var captured []byte
		client := newCapturingClient(t, &captured, http.MethodPatch, path)
		repository := infra.NewGoGithubRepositoriesRepository(client)
		repo := builders.NewRepositoryBuilder().WithSettings(entities.RepositorySettings{}).Build()

		// when
		err := repository.Save(context.Background(), repo)

		// then
		require.NoError(t, err)
		assert.JSONEq(t, `{
			"delete_branch_on_merge": false,
			"allow_auto_merge": false,
			"allow_squash_merge": false,
			"allow_rebase_merge": false,
			"allow_merge_commit": false,
			"allow_update_branch": false,
			"has_wiki": false,
			"has_projects": false
		}`, string(captured))
	})

	// One setting on at a time, so none can travel under another one's name.
	tests := []struct {
		member   string
		settings entities.RepositorySettings
	}{
		{member: "delete_branch_on_merge", settings: entities.RepositorySettings{DeleteBranchOnMerge: true}},
		{member: "allow_auto_merge", settings: entities.RepositorySettings{AllowAutoMerge: true}},
		{member: "allow_squash_merge", settings: entities.RepositorySettings{AllowSquashMerge: true}},
		{member: "allow_rebase_merge", settings: entities.RepositorySettings{AllowRebaseMerge: true}},
		{member: "allow_merge_commit", settings: entities.RepositorySettings{AllowMergeCommit: true}},
		{member: "allow_update_branch", settings: entities.RepositorySettings{AllowUpdateBranch: true}},
		{member: "has_wiki", settings: entities.RepositorySettings{HasWiki: true}},
		{member: "has_projects", settings: entities.RepositorySettings{HasProjects: true}},
	}
	for _, test := range tests {
		t.Run("should turn on only "+test.member+" when it is the one setting on", func(t *testing.T) {
			t.Parallel()
			// given
			var captured []byte
			client := newCapturingClient(t, &captured, http.MethodPatch, path)
			repository := infra.NewGoGithubRepositoriesRepository(client)
			repo := builders.NewRepositoryBuilder().WithSettings(test.settings).Build()

			// when
			err := repository.Save(context.Background(), repo)

			// then
			require.NoError(t, err)
			assert.Equal(t, []string{test.member}, enabledMembers(t, captured))
		})
	}

	t.Run("should return the API error when GitHub refuses the PATCH", func(t *testing.T) {
		t.Parallel()
		// given
		repository := infra.NewGoGithubRepositoriesRepository(newRefusingClient(t))

		// when
		err := repository.Save(context.Background(), builders.NewRepositoryBuilder().Build())

		// then
		requireForbidden(t, err)
	})
}
