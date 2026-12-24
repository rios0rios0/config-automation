package repositories_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-github/v94/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	infra "github.com/rios0rios0/config-automation/internal/infrastructure/repositories"
)

// activityServer answers POST /api/graphql for the default-branch reads: the
// history query and the merged pull requests query, each by the cursor in its
// `after` variable (the first page under ""). It records every request.
type activityServer struct {
	history      map[string]string
	pullRequests map[string]string
	refusal      string
	mutex        sync.Mutex
	received     []graphQLRequest
}

func (s *activityServer) requests() []graphQLRequest {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return slices.Clone(s.received)
}

func (s *activityServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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
	if s.refusal != "" {
		_, _ = w.Write([]byte(`{"data":null,"errors":[{"message":"` + s.refusal + `"}]}`))
		return
	}
	pages := s.history
	if strings.Contains(request.Query, "pullRequests(") {
		pages = s.pullRequests
	}
	cursor, _ := request.Variables["after"].(string)
	page, known := pages[cursor]
	if !known {
		http.NotFound(w, r)
		return
	}
	_, _ = w.Write([]byte(page))
}

func newActivityRepository(t *testing.T, server *activityServer) *infra.GoGithubDefaultBranchActivityRepository {
	t.Helper()
	httpServer := httptest.NewServer(server)
	t.Cleanup(httpServer.Close)
	client, err := github.NewClient(
		github.WithTransport(httpServer.Client().Transport),
		github.WithEnterpriseURLs(httpServer.URL, httpServer.URL),
	)
	require.NoError(t, err)
	return infra.NewGoGithubDefaultBranchActivityRepository(client)
}

// historyCommit is one history node as GitHub answers it; merged maps the
// number of each associated pull request to its base branch, all merged.
func historyCommit(sha, committedDate, login string, merged map[int]string) map[string]any {
	pullRequests := []map[string]any{}
	for number, base := range merged {
		pullRequests = append(pullRequests, map[string]any{
			"number": number, "mergedAt": committedDate, "baseRefName": base,
		})
	}
	return map[string]any{
		"oid":                    sha,
		"url":                    "https://github.com/rios0rios0/secret/commit/" + sha,
		"messageHeadline":        "a commit",
		"committedDate":          committedDate,
		"author":                 map[string]any{"name": "Some One", "user": map[string]any{"login": login}},
		"committer":              map[string]any{"name": "GitHub", "user": nil},
		"associatedPullRequests": map[string]any{"nodes": pullRequests},
	}
}

func historyPage(t *testing.T, next string, commits ...map[string]any) string {
	t.Helper()
	if commits == nil {
		commits = []map[string]any{}
	}
	body, err := json.Marshal(map[string]any{"data": map[string]any{"repository": map[string]any{
		"defaultBranchRef": map[string]any{"name": "main", "target": map[string]any{"history": map[string]any{
			"pageInfo": map[string]any{"hasNextPage": next != "", "endCursor": next},
			"nodes":    commits,
		}}},
	}}})
	require.NoError(t, err)
	return string(body)
}

func mergedPullRequest(number int, mergedAt, updatedAt, merger string) map[string]any {
	return map[string]any{
		"number":    number,
		"url":       fmt.Sprintf("https://github.com/rios0rios0/secret/pull/%d", number),
		"mergedAt":  mergedAt,
		"updatedAt": updatedAt,
		"author":    map[string]any{"login": "rios0rios0-bot"},
		"mergedBy":  map[string]any{"login": merger},
	}
}

func pullRequestsPage(t *testing.T, next string, nodes ...map[string]any) string {
	t.Helper()
	if nodes == nil {
		nodes = []map[string]any{}
	}
	body, err := json.Marshal(map[string]any{"data": map[string]any{"repository": map[string]any{
		"pullRequests": map[string]any{
			"pageInfo": map[string]any{"hasNextPage": next != "", "endCursor": next},
			"nodes":    nodes,
		},
	}}})
	require.NoError(t, err)
	return string(body)
}

func secretRepository() entities.Repository {
	return entities.Repository{Name: "secret", Owner: "rios0rios0", Private: true, DefaultBranch: "main"}
}

// activitySince is the moment the read window starts.
func activitySince() time.Time {
	return time.Date(2026, 12, 17, 6, 0, 0, 0, time.UTC)
}

func TestGoGithubDefaultBranchActivityRepositoryFindActivitySince(t *testing.T) {
	t.Parallel()

	t.Run(
		"should read the history across pages and keep only pull requests merged into the default branch",
		func(t *testing.T) {
			t.Parallel()
			// given
			server := &activityServer{
				history: map[string]string{
					"": historyPage(t, "cursor2",
						historyCommit("aaa111", "2026-12-17T07:00:00Z", "rios0rios0", map[int]string{4: "main"})),
					"cursor2": historyPage(
						t,
						"",
						historyCommit(
							"bbb222",
							"2026-12-17T08:00:00Z",
							"rios0rios0-bot",
							map[int]string{5: "feat/other"},
						),
						historyCommit("ccc333", "2026-12-17T09:00:00Z", "rios0rios0-bot", nil),
					),
				},
				pullRequests: map[string]string{"": pullRequestsPage(t, "")},
			}
			repository := newActivityRepository(t, server)

			// when
			activity, err := repository.FindActivitySince(context.Background(), secretRepository(), activitySince())

			// then
			require.NoError(t, err)
			require.Len(t, activity.Commits, 3)
			assert.Equal(t, []int{4}, activity.Commits[0].PullRequests)
			assert.Empty(
				t,
				activity.Commits[1].PullRequests,
				"a pull request merged into another branch does not count",
			)
			assert.Empty(t, activity.Commits[2].PullRequests)
			assert.Equal(t, "rios0rios0-bot", activity.Commits[2].Author)
			assert.Equal(t, "GitHub", activity.Commits[2].Committer, "a committer with no account keeps its git name")
			assert.Equal(t, time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC), activity.Commits[2].CommittedAt)
			assert.Equal(t, "main", activity.Branch)
			assert.Equal(t, "2026-12-17T06:00:00Z", server.requests()[0].Variables["since"])
		},
	)

	t.Run("should report an empty repository when it has no default branch", func(t *testing.T) {
		t.Parallel()
		// given
		server := &activityServer{history: map[string]string{
			"": `{"data":{"repository":{"defaultBranchRef":null}}}`,
		}}
		repository := newActivityRepository(t, server)

		// when
		activity, err := repository.FindActivitySince(context.Background(), secretRepository(), activitySince())

		// then
		require.NoError(t, err)
		assert.True(t, activity.Empty)
		assert.Len(t, server.requests(), 1, "an empty repository has no merged pull request to list")
	})

	t.Run("should list merged pull requests until one was updated before the window", func(t *testing.T) {
		t.Parallel()
		// given
		server := &activityServer{
			history: map[string]string{"": historyPage(t, "")},
			pullRequests: map[string]string{
				"": pullRequestsPage(t, "cursor2",
					mergedPullRequest(9, "2026-12-17T10:00:00Z", "2026-12-17T10:00:00Z", "rios0rios0-bot"),
					mergedPullRequest(8, "2026-12-01T10:00:00Z", "2026-12-17T09:00:00Z", "rios0rios0")),
				"cursor2": pullRequestsPage(t, "cursor3",
					mergedPullRequest(7, "2026-12-17T07:00:00Z", "2026-12-17T07:00:00Z", "rios0rios0"),
					mergedPullRequest(6, "2026-12-16T07:00:00Z", "2026-12-16T07:00:00Z", "rios0rios0-bot")),
			},
		}
		repository := newActivityRepository(t, server)

		// when
		activity, err := repository.FindActivitySince(context.Background(), secretRepository(), activitySince())

		// then
		require.NoError(t, err)
		numbers := make([]int, 0, len(activity.MergedPullRequests))
		for _, pullRequest := range activity.MergedPullRequests {
			numbers = append(numbers, pullRequest.Number)
		}
		assert.Equal(t, []int{9, 7}, numbers, "#8 merged before the window, and #6 was updated before it")
		assert.Equal(t, "rios0rios0-bot", activity.MergedPullRequests[0].MergedBy)
		assert.Len(t, server.requests(), 3, "the page holding #6 is the last one read")
	})

	t.Run("should return an error when the repository cannot be read", func(t *testing.T) {
		t.Parallel()
		// given
		server := &activityServer{history: map[string]string{"": `{"data":{"repository":null}}`}}
		repository := newActivityRepository(t, server)

		// when
		_, err := repository.FindActivitySince(context.Background(), secretRepository(), activitySince())

		// then
		require.ErrorContains(t, err, "without the repository")
	})

	t.Run("should return an error when GraphQL refuses the read", func(t *testing.T) {
		t.Parallel()
		// given
		server := &activityServer{refusal: "Resource not accessible by personal access token"}
		repository := newActivityRepository(t, server)

		// when
		_, err := repository.FindActivitySince(context.Background(), secretRepository(), activitySince())

		// then
		require.ErrorContains(t, err, "Resource not accessible by personal access token")
	})

	t.Run("should return an error rather than part of the history when a page has no cursor", func(t *testing.T) {
		t.Parallel()
		// given
		page := strings.Replace(historyPage(t, "cursor2"), `"endCursor":"cursor2"`, `"endCursor":""`, 1)
		server := &activityServer{history: map[string]string{"": page}}
		repository := newActivityRepository(t, server)

		// when
		_, err := repository.FindActivitySince(context.Background(), secretRepository(), activitySince())

		// then
		require.ErrorContains(t, err, "without its cursor")
	})
}
