package repositories_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-github/v94/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	infra "github.com/rios0rios0/config-automation/internal/infrastructure/repositories"
)

// graphQLRequest is one request the GraphQL server received.
type graphQLRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables"`
}

// graphQLServer answers POST /api/graphql: a search by the cursor in its
// `after` variable (the first page under ""), and the auto-merge mutation with
// mutation. It records every request it receives.
type graphQLServer struct {
	pages    map[string]string
	mutation string
	status   int
	mutex    sync.Mutex
	received []graphQLRequest
}

// requests returns the requests received so far, in order.
func (s *graphQLServer) requests() []graphQLRequest {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return slices.Clone(s.received)
}

func (s *graphQLServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/api/graphql" {
		http.NotFound(w, r)
		return
	}
	var request graphQLRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.mutex.Lock()
	s.received = append(s.received, request)
	s.mutex.Unlock()

	w.Header().Set("Content-Type", "application/json")
	if s.status != 0 {
		w.WriteHeader(s.status)
		_, _ = w.Write([]byte(`{"message":"Server Error"}`))
		return
	}
	if strings.Contains(request.Query, "enablePullRequestAutoMerge") {
		_, _ = w.Write([]byte(s.mutation))
		return
	}
	cursor, _ := request.Variables["after"].(string)
	page, known := s.pages[cursor]
	if !known {
		http.NotFound(w, r)
		return
	}
	_, _ = w.Write([]byte(page))
}

// newOpenPullRequestsRepository returns the repository under test, pointed at
// server.
func newOpenPullRequestsRepository(
	t *testing.T,
	server *graphQLServer,
) *infra.GoGithubOpenPullRequestsRepository {
	t.Helper()
	httpServer := httptest.NewServer(server)
	t.Cleanup(httpServer.Close)

	client, err := github.NewClient(
		github.WithTransport(httpServer.Client().Transport),
		github.WithEnterpriseURLs(httpServer.URL, httpServer.URL),
	)
	require.NoError(t, err)
	return infra.NewGoGithubOpenPullRequestsRepository(client)
}

// pullRequestNode is one search node as GitHub answers it, for the public
// rios0rios0/alpha repository that allows auto-merge.
func pullRequestNode(id string, number int, filteredCount int, autoMergeOn bool) map[string]any {
	node := map[string]any{
		"id":          id,
		"number":      number,
		"url":         "https://github.com/rios0rios0/alpha/pull/" + strings.TrimPrefix(id, "PR_"),
		"isDraft":     false,
		"baseRefName": "main",
		"author":      map[string]any{"login": "rios0rios0-bot"},
		"timelineItems": map[string]any{
			"filteredCount": filteredCount,
		},
		"repository": map[string]any{
			"name":             "alpha",
			"isFork":           false,
			"isPrivate":        false,
			"isArchived":       false,
			"autoMergeAllowed": true,
			"owner":            map[string]any{"login": "rios0rios0"},
			"defaultBranchRef": map[string]any{"name": "main"},
		},
	}
	if autoMergeOn {
		node["autoMergeRequest"] = map[string]any{"enabledAt": "2026-12-17T09:00:00Z"}
	}
	return node
}

// withDefaultBranchRules gives a search node's default branch the ruleset
// rules GitHub would list for it.
func withDefaultBranchRules(node map[string]any, rules ...map[string]any) map[string]any {
	repository, _ := node["repository"].(map[string]any)
	repository["defaultBranchRef"] = map[string]any{
		"name":  "main",
		"rules": map[string]any{"nodes": rules},
	}
	return node
}

// requiredStatusChecksRule is a REQUIRED_STATUS_CHECKS rule requiring contexts.
func requiredStatusChecksRule(contexts ...string) map[string]any {
	checks := make([]map[string]any, 0, len(contexts))
	for _, context := range contexts {
		checks = append(checks, map[string]any{"context": context})
	}
	return map[string]any{
		"type":       "REQUIRED_STATUS_CHECKS",
		"parameters": map[string]any{"requiredStatusChecks": checks},
	}
}

// searchPage renders one page of the search's answer.
func searchPage(t *testing.T, issueCount int, next string, nodes ...map[string]any) string {
	t.Helper()
	if nodes == nil {
		nodes = []map[string]any{}
	}
	pageInfo := map[string]any{"hasNextPage": next != "", "endCursor": nil}
	if next != "" {
		pageInfo["endCursor"] = next
	}
	body, err := json.Marshal(map[string]any{"data": map[string]any{"search": map[string]any{
		"issueCount": issueCount,
		"pageInfo":   pageInfo,
		"nodes":      nodes,
	}}})
	require.NoError(t, err)
	return string(body)
}

func TestGoGithubOpenPullRequestsRepositoryFindAllByAuthor(t *testing.T) {
	t.Parallel()

	t.Run("should return every page of the author's open pull requests", func(t *testing.T) {
		t.Parallel()
		// given
		server := &graphQLServer{pages: map[string]string{
			"":        searchPage(t, 2, "cursor2", pullRequestNode("PR_1", 1, 0, false)),
			"cursor2": searchPage(t, 2, "", pullRequestNode("PR_2", 2, 1, false)),
		}}
		repository := newOpenPullRequestsRepository(t, server)

		// when
		found, err := repository.FindAllByAuthor(context.Background(), "rios0rios0", "rios0rios0-bot")

		// then
		require.NoError(t, err)
		require.Len(t, found, 2)
		assert.Equal(t, entities.OpenPullRequest{
			ID:         "PR_1",
			Number:     1,
			URL:        "https://github.com/rios0rios0/alpha/pull/1",
			Author:     "rios0rios0-bot",
			BaseBranch: "main",
			Repository: entities.Repository{
				Name:          "alpha",
				Owner:         "rios0rios0",
				Visibility:    "public",
				DefaultBranch: "main",
				Settings:      entities.RepositorySettings{AllowAutoMerge: true},
			},
		}, found[0])
		assert.True(t, found[1].AutoMergeToggled, "a filtered timeline event means auto-merge was toggled")
		assert.False(t, found[1].AutoMergeEnabled)
	})

	t.Run("should search the owner's open non-draft pull requests by the author", func(t *testing.T) {
		t.Parallel()
		// given
		server := &graphQLServer{pages: map[string]string{"": searchPage(t, 0, "")}}
		repository := newOpenPullRequestsRepository(t, server)

		// when
		_, err := repository.FindAllByAuthor(context.Background(), "rios0rios0", "rios0rios0-bot")

		// then
		require.NoError(t, err)
		requests := server.requests()
		require.Len(t, requests, 1)
		assert.Equal(t,
			"is:pr is:open draft:false archived:false user:rios0rios0 author:rios0rios0-bot",
			requests[0].Variables["search"],
		)
		assert.Contains(t, requests[0].Query, "filteredCount",
			"totalCount ignores itemTypes, so only filteredCount tells whether auto-merge was ever toggled")
	})

	t.Run("should read the required status checks of the default branch's rules", func(t *testing.T) {
		t.Parallel()
		// given
		node := withDefaultBranchRules(pullRequestNode("PR_7", 7, 0, false),
			map[string]any{"type": "PULL_REQUEST", "parameters": map[string]any{}},
			requiredStatusChecksRule("checks / gate", "dependency-updates / security > verify:dependency-updates"),
			map[string]any{"type": "NON_FAST_FORWARD", "parameters": nil},
		)
		server := &graphQLServer{pages: map[string]string{"": searchPage(t, 1, "", node)}}
		repository := newOpenPullRequestsRepository(t, server)

		// when
		found, err := repository.FindAllByAuthor(context.Background(), "rios0rios0", "rios0rios0-bot")

		// then
		require.NoError(t, err)
		require.Len(t, found, 1)
		assert.Equal(t,
			[]string{"checks / gate", "dependency-updates / security > verify:dependency-updates"},
			found[0].DefaultBranchRequiredChecks,
		)
		assert.True(t, found[0].DefaultBranchRequiresGate())
		assert.Contains(t, server.requests()[0].Query, "RequiredStatusChecksParameters")
	})

	t.Run("should report no required check when the default branch has no status-check rule", func(t *testing.T) {
		t.Parallel()
		// given
		node := withDefaultBranchRules(pullRequestNode("PR_8", 8, 0, false),
			map[string]any{"type": "PULL_REQUEST", "parameters": map[string]any{}},
		)
		server := &graphQLServer{pages: map[string]string{"": searchPage(t, 1, "", node)}}
		repository := newOpenPullRequestsRepository(t, server)

		// when
		found, err := repository.FindAllByAuthor(context.Background(), "rios0rios0", "rios0rios0-bot")

		// then
		require.NoError(t, err)
		require.Len(t, found, 1)
		assert.Empty(t, found[0].DefaultBranchRequiredChecks)
		assert.Equal(t, entities.AutoMergeSkipGateNotRequired, found[0].AutoMergeSkipReason("rios0rios0"))
	})

	t.Run("should report auto-merge on as both enabled and toggled", func(t *testing.T) {
		t.Parallel()
		// given
		server := &graphQLServer{
			pages: map[string]string{"": searchPage(t, 1, "", pullRequestNode("PR_3", 3, 0, true))},
		}
		repository := newOpenPullRequestsRepository(t, server)

		// when
		found, err := repository.FindAllByAuthor(context.Background(), "rios0rios0", "rios0rios0-bot")

		// then
		require.NoError(t, err)
		require.Len(t, found, 1)
		assert.True(t, found[0].AutoMergeEnabled)
		assert.True(t, found[0].AutoMergeToggled)
	})

	t.Run("should return an error when GraphQL refuses the search", func(t *testing.T) {
		t.Parallel()
		// given
		server := &graphQLServer{pages: map[string]string{
			"": `{"data":null,"errors":[{"message":"Something went wrong while executing your query."}]}`,
		}}
		repository := newOpenPullRequestsRepository(t, server)

		// when
		found, err := repository.FindAllByAuthor(context.Background(), "rios0rios0", "rios0rios0-bot")

		// then
		require.ErrorContains(t, err, "Something went wrong while executing your query.")
		assert.Nil(t, found)
	})

	t.Run("should return an error when the API answers with a server error", func(t *testing.T) {
		t.Parallel()
		// given
		server := &graphQLServer{status: http.StatusBadGateway}
		repository := newOpenPullRequestsRepository(t, server)

		// when
		found, err := repository.FindAllByAuthor(context.Background(), "rios0rios0", "rios0rios0-bot")

		// then
		require.Error(t, err)
		assert.Nil(t, found)
	})

	t.Run("should return an error rather than part of a search larger than GitHub returns", func(t *testing.T) {
		t.Parallel()
		// given
		server := &graphQLServer{pages: map[string]string{
			"": searchPage(t, 1001, "cursor2", pullRequestNode("PR_1", 1, 0, false)),
		}}
		repository := newOpenPullRequestsRepository(t, server)

		// when
		found, err := repository.FindAllByAuthor(context.Background(), "rios0rios0", "rios0rios0-bot")

		// then
		require.Error(t, err)
		assert.Nil(t, found)
	})

	t.Run("should return an error when a page announces another without its cursor", func(t *testing.T) {
		t.Parallel()
		// given
		page := `{"data":{"search":{"issueCount":2,"pageInfo":{"hasNextPage":true,"endCursor":null},"nodes":[]}}}`
		server := &graphQLServer{pages: map[string]string{"": page}}
		repository := newOpenPullRequestsRepository(t, server)

		// when
		found, err := repository.FindAllByAuthor(context.Background(), "rios0rios0", "rios0rios0-bot")

		// then
		require.Error(t, err)
		assert.Nil(t, found)
	})

	t.Run("should skip a search node that is not a pull request", func(t *testing.T) {
		t.Parallel()
		// given
		server := &graphQLServer{pages: map[string]string{
			"": searchPage(t, 2, "", map[string]any{}, pullRequestNode("PR_5", 5, 0, false)),
		}}
		repository := newOpenPullRequestsRepository(t, server)

		// when
		found, err := repository.FindAllByAuthor(context.Background(), "rios0rios0", "rios0rios0-bot")

		// then
		require.NoError(t, err)
		require.Len(t, found, 1)
		assert.Equal(t, "PR_5", found[0].ID)
	})
}

func TestGoGithubOpenPullRequestsRepositoryEnableAutoMerge(t *testing.T) {
	t.Parallel()

	pullRequest := entities.OpenPullRequest{ID: "PR_7", Number: 7}

	t.Run("should send the auto-merge mutation with GraphQL's merge method", func(t *testing.T) {
		t.Parallel()
		// given
		server := &graphQLServer{mutation: `{"data":{"enablePullRequestAutoMerge":{"pullRequest":{"number":7}}}}`}
		repository := newOpenPullRequestsRepository(t, server)

		// when
		err := repository.EnableAutoMerge(context.Background(), pullRequest, entities.AutoMergeMethod)

		// then
		require.NoError(t, err)
		requests := server.requests()
		require.Len(t, requests, 1)
		assert.Contains(t, requests[0].Query, "enablePullRequestAutoMerge")
		assert.Equal(t, map[string]any{"pullRequestId": "PR_7", "mergeMethod": "MERGE"}, requests[0].Variables)
	})

	t.Run("should never approve or merge a pull request", func(t *testing.T) {
		t.Parallel()
		// given
		server := &graphQLServer{mutation: `{"data":{"enablePullRequestAutoMerge":{"pullRequest":{"number":7}}}}`}
		repository := newOpenPullRequestsRepository(t, server)

		// when
		err := repository.EnableAutoMerge(context.Background(), pullRequest, entities.AutoMergeMethod)

		// then
		require.NoError(t, err)
		for _, request := range server.requests() {
			assert.NotContains(t, request.Query, "mergePullRequest")
			assert.NotContains(t, request.Query, "addPullRequestReview")
			assert.NotContains(t, request.Query, "submitPullRequestReview")
		}
	})

	t.Run("should return GitHub's reason when it refuses to enable auto-merge", func(t *testing.T) {
		t.Parallel()
		// given
		server := &graphQLServer{
			mutation: `{"data":{"enablePullRequestAutoMerge":null},` +
				`"errors":[{"message":"Pull request Pull request is in clean status"}]}`,
		}
		repository := newOpenPullRequestsRepository(t, server)

		// when
		err := repository.EnableAutoMerge(context.Background(), pullRequest, entities.AutoMergeMethod)

		// then
		require.ErrorContains(t, err, "Pull request is in clean status")
	})

	t.Run("should return an error without calling GitHub for an unknown merge method", func(t *testing.T) {
		t.Parallel()
		// given
		server := &graphQLServer{}
		repository := newOpenPullRequestsRepository(t, server)

		// when
		err := repository.EnableAutoMerge(context.Background(), pullRequest, "octopus")

		// then
		require.Error(t, err)
		assert.Empty(t, server.requests())
	})
}
