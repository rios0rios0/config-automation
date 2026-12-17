package repositories_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	infra "github.com/rios0rios0/config-automation/internal/infrastructure/repositories"
)

const (
	pullsPath     = "/api/v3/repos/rios0rios0/example/pulls"
	checkRunsPath = "/api/v3/repos/rios0rios0/example/commits/%s/check-runs"
)

// checkRunsServer answers the two endpoints the adapter calls: the closed
// pull requests, one page per entry of pullPages, and the check runs of a
// commit, one page per entry of checkRunPages[sha]. Each request to a path
// gets that path's next page, and a page that is not the last carries a
// `Link: rel="next"` header naming the next page number, the way GitHub
// paginates; go-github reads only that number from the link.
type checkRunsServer struct {
	t             *testing.T
	pullPages     []string
	checkRunPages map[string][]string
	// status fails every request with it; checkRunStatus only the check runs.
	status         int
	checkRunStatus int

	mu       sync.Mutex
	requests []*url.URL
	served   map[string]int
}

func (s *checkRunsServer) client() *github.Client {
	s.t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.requests = append(s.requests, r.URL)
		s.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		status := s.status
		if r.URL.Path != pullsPath && s.checkRunStatus != 0 {
			status = s.checkRunStatus
		}
		if status != 0 {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"message":"Server Error"}`))
			return
		}
		pages := s.checkRunPages[strings.TrimSuffix(strings.TrimPrefix(r.URL.Path,
			"/api/v3/repos/rios0rios0/example/commits/"), "/check-runs")]
		if r.URL.Path == pullsPath {
			pages = s.pullPages
		}
		s.writePage(w, r, s.nextPage(r.URL.Path), pages)
	}))
	s.t.Cleanup(server.Close)

	client, err := github.NewClient(
		github.WithHTTPClient(server.Client()),
		github.WithEnterpriseURLs(server.URL, server.URL),
	)
	require.NoError(s.t, err)
	return client
}

// nextPage returns the index of the page the next request to path gets.
func (s *checkRunsServer) nextPage(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.served == nil {
		s.served = map[string]int{}
	}
	index := s.served[path]
	s.served[path] = index + 1
	return index
}

func (s *checkRunsServer) writePage(w http.ResponseWriter, r *http.Request, index int, pages []string) {
	if index >= len(pages) {
		http.NotFound(w, r)
		return
	}
	if index+1 < len(pages) {
		w.Header().Set("Link", "<https://api.github.test/next?page="+strconv.Itoa(index+2)+`>; rel="next"`)
	}
	_, _ = w.Write([]byte(pages[index]))
}

// requestsTo returns the query of every request made to path, in order.
func (s *checkRunsServer) requestsTo(path string) []url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	queries := make([]url.Values, 0)
	for _, request := range s.requests {
		if request.Path == path {
			queries = append(queries, request.Query())
		}
	}
	return queries
}

// checkRuns renders a check-runs response holding the named runs.
func checkRuns(names ...string) string {
	runs := make([]string, 0, len(names))
	for _, name := range names {
		runs = append(runs, fmt.Sprintf(`{"name":%q,"app":{"id":15368}}`, name))
	}
	return fmt.Sprintf(`{"total_count":%d,"check_runs":[%s]}`, len(names), strings.Join(runs, ","))
}

// findRecentMerges calls the adapter the way the audit does.
func findRecentMerges(server *checkRunsServer, limit int) ([]entities.MergedPullRequestChecks, error) {
	repository := infra.NewGoGithubCheckRunsRepository(server.client())
	return repository.FindAllByRecentMergedPullRequests(
		context.Background(), "rios0rios0", "example", "main", entities.GitHubActionsAppID, limit)
}

func TestGoGithubCheckRunsRepositoryFindAllByRecentMergedPullRequests(t *testing.T) {
	t.Parallel()

	t.Run("should read every recent merge, latest merge first, not latest update first", func(t *testing.T) {
		t.Parallel()
		// given — #10 was closed unmerged, #9 merged long ago but was
		// commented on since, #8 is the latest merge.
		server := &checkRunsServer{
			t: t,
			pullPages: []string{`[
				{"number":10,"merged_at":null,"head":{"sha":"sha10"}},
				{"number":9,"merged_at":"2026-12-01T10:00:00Z","head":{"sha":"sha9"}},
				{"number":8,"merged_at":"2026-12-16T10:00:00Z","head":{"sha":"sha8"}}
			]`},
			checkRunPages: map[string][]string{
				"sha8": {checkRuns("default / go / tests > test:all", "default / gate")},
				"sha9": {checkRuns("default / go / tests > test:all")},
			},
		}

		// when
		pullRequests, err := findRecentMerges(server, entities.DesiredGateSampleSize)

		// then
		require.NoError(t, err)
		assert.Equal(t, []entities.MergedPullRequestChecks{
			{Number: 8, CheckRuns: []string{"default / go / tests > test:all", "default / gate"}},
			{Number: 9, CheckRuns: []string{"default / go / tests > test:all"}},
		}, pullRequests)
		pulls := server.requestsTo(pullsPath)
		require.Len(t, pulls, 1)
		assert.Equal(t, "closed", pulls[0].Get("state"))
		assert.Equal(t, "main", pulls[0].Get("base"))
		assert.Equal(t, "updated", pulls[0].Get("sort"))
		assert.Equal(t, "desc", pulls[0].Get("direction"))
		runs := server.requestsTo(fmt.Sprintf(checkRunsPath, "sha8"))
		require.Len(t, runs, 1)
		assert.Equal(t, "15368", runs[0].Get("app_id"))
		assert.Equal(t, "latest", runs[0].Get("filter"))
		assert.Empty(t, server.requestsTo(fmt.Sprintf(checkRunsPath, "sha10")), "an unmerged pull request is not read")
	})

	t.Run("should keep a merged pull request on which the app reported nothing", func(t *testing.T) {
		t.Parallel()
		// given — #8 merged without CI running on it: it carries no gate,
		// which is what keeps a gate it could not report from being required.
		server := &checkRunsServer{
			t: t,
			pullPages: []string{`[
				{"number":8,"merged_at":"2026-12-16T10:00:00Z","head":{"sha":"sha8"}},
				{"number":7,"merged_at":"2026-12-15T10:00:00Z","head":{"sha":"sha7"}}
			]`},
			checkRunPages: map[string][]string{
				"sha8": {checkRuns()},
				"sha7": {checkRuns("default / gate")},
			},
		}

		// when
		pullRequests, err := findRecentMerges(server, entities.DesiredGateSampleSize)

		// then
		require.NoError(t, err)
		assert.Equal(t, []entities.MergedPullRequestChecks{
			{Number: 8, CheckRuns: []string{}},
			{Number: 7, CheckRuns: []string{"default / gate"}},
		}, pullRequests)
	})

	t.Run("should read no more merges than the limit", func(t *testing.T) {
		t.Parallel()
		// given — three merged pull requests and a limit of two.
		server := &checkRunsServer{
			t: t,
			pullPages: []string{`[
				{"number":3,"merged_at":"2026-12-03T10:00:00Z","head":{"sha":"sha3"}},
				{"number":2,"merged_at":"2026-12-02T10:00:00Z","head":{"sha":"sha2"}},
				{"number":1,"merged_at":"2026-12-01T10:00:00Z","head":{"sha":"sha1"}}
			]`},
			checkRunPages: map[string][]string{
				"sha3": {checkRuns("default / gate")},
				"sha2": {checkRuns("default / gate")},
				"sha1": {checkRuns("default / gate")},
			},
		}

		// when
		pullRequests, err := findRecentMerges(server, 2)

		// then
		require.NoError(t, err)
		require.Len(t, pullRequests, 2)
		assert.Equal(t, 3, pullRequests[0].Number)
		assert.Equal(t, 2, pullRequests[1].Number)
		assert.Empty(t, server.requestsTo(fmt.Sprintf(checkRunsPath, "sha1")))
	})

	t.Run("should page through the check runs of one commit", func(t *testing.T) {
		t.Parallel()
		// given
		server := &checkRunsServer{
			t:         t,
			pullPages: []string{`[{"number":8,"merged_at":"2026-12-16T10:00:00Z","head":{"sha":"sha8"}}]`},
			checkRunPages: map[string][]string{
				"sha8": {checkRuns("default / go / tests > test:all"), checkRuns("default / gate")},
			},
		}

		// when
		pullRequests, err := findRecentMerges(server, entities.DesiredGateSampleSize)

		// then
		require.NoError(t, err)
		require.Len(t, pullRequests, 1)
		assert.Equal(t, []string{"default / go / tests > test:all", "default / gate"}, pullRequests[0].CheckRuns)
		runs := server.requestsTo(fmt.Sprintf(checkRunsPath, "sha8"))
		require.Len(t, runs, 2)
		assert.Equal(t, "2", runs[1].Get("page"), "the second request must ask for the page the link named")
	})

	t.Run("should return an empty list when no pull request was ever merged", func(t *testing.T) {
		t.Parallel()
		// given — one page of closed, unmerged pull requests and no more.
		server := &checkRunsServer{
			t:         t,
			pullPages: []string{`[{"number":3,"merged_at":null,"head":{"sha":"sha3"}}]`},
		}

		// when
		pullRequests, err := findRecentMerges(server, entities.DesiredGateSampleSize)

		// then
		require.NoError(t, err)
		assert.NotNil(t, pullRequests)
		assert.Empty(t, pullRequests)
	})

	t.Run("should report an unknown answer when the pages it reads hold no merged pull request", func(t *testing.T) {
		t.Parallel()
		// given — a bulk close of stale bump pull requests fills every page
		// it reads, and more remain: "none" would be a guess.
		unmerged := `[{"number":3,"merged_at":null,"head":{"sha":"sha3"}}]`
		server := &checkRunsServer{t: t, pullPages: []string{unmerged, unmerged, unmerged, unmerged}}

		// when
		pullRequests, err := findRecentMerges(server, entities.DesiredGateSampleSize)

		// then
		require.Error(t, err)
		assert.Nil(t, pullRequests)
		assert.Len(t, server.requestsTo(pullsPath), 3)
	})

	t.Run("should return the error when the pull requests cannot be listed", func(t *testing.T) {
		t.Parallel()
		// given
		server := &checkRunsServer{t: t, status: http.StatusInternalServerError}

		// when
		pullRequests, err := findRecentMerges(server, entities.DesiredGateSampleSize)

		// then
		require.Error(t, err)
		assert.Nil(t, pullRequests)
	})

	t.Run("should return the error when a merge's check runs cannot be read", func(t *testing.T) {
		t.Parallel()
		// given — a partial sample would make the intersection a guess.
		server := &checkRunsServer{
			t:              t,
			pullPages:      []string{`[{"number":8,"merged_at":"2026-12-16T10:00:00Z","head":{"sha":"sha8"}}]`},
			checkRunStatus: http.StatusBadGateway,
		}

		// when
		pullRequests, err := findRecentMerges(server, entities.DesiredGateSampleSize)

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "#8")
		assert.Nil(t, pullRequests)
	})
}
