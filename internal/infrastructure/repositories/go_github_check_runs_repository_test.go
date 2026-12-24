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

	"github.com/google/go-github/v94/github"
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
		github.WithTransport(server.Client().Transport),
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

// listMerges lists the merged pull requests the way the audit does.
func listMerges(server *checkRunsServer, limit int) ([]entities.MergedPullRequestHead, error) {
	repository := infra.NewGoGithubCheckRunsRepository(server.client())
	return repository.FindAllMergedPullRequests(context.Background(), "rios0rios0", "example", "main", limit)
}

// headCommit is the merged pull request head the FindAllByCommit tests read.
const headCommit = "sha8"

// readCommit reads the head commit's check runs the way the audit does.
func readCommit(server *checkRunsServer) ([]string, error) {
	repository := infra.NewGoGithubCheckRunsRepository(server.client())
	return repository.FindAllByCommit(
		context.Background(),
		"rios0rios0",
		"example",
		headCommit,
		entities.GitHubActionsAppID,
	)
}

func TestGoGithubCheckRunsRepositoryFindAllMergedPullRequests(t *testing.T) {
	t.Parallel()

	t.Run("should list merges latest merge first, not latest update first", func(t *testing.T) {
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
		}

		// when
		merged, err := listMerges(server, entities.DesiredGateScanSize)

		// then
		require.NoError(t, err)
		assert.Equal(
			t,
			[]entities.MergedPullRequestHead{{Number: 8, HeadSHA: "sha8"}, {Number: 9, HeadSHA: "sha9"}},
			merged,
		)
		pulls := server.requestsTo(pullsPath)
		require.Len(t, pulls, 1)
		assert.Equal(t, "closed", pulls[0].Get("state"))
		assert.Equal(t, "main", pulls[0].Get("base"))
		assert.Equal(t, "updated", pulls[0].Get("sort"))
		assert.Equal(t, "desc", pulls[0].Get("direction"))
	})

	t.Run("should list no more merges than the limit", func(t *testing.T) {
		t.Parallel()
		// given
		server := &checkRunsServer{
			t: t,
			pullPages: []string{`[
				{"number":3,"merged_at":"2026-12-03T10:00:00Z","head":{"sha":"sha3"}},
				{"number":2,"merged_at":"2026-12-02T10:00:00Z","head":{"sha":"sha2"}},
				{"number":1,"merged_at":"2026-12-01T10:00:00Z","head":{"sha":"sha1"}}
			]`},
		}

		// when
		merged, err := listMerges(server, 2)

		// then
		require.NoError(t, err)
		assert.Equal(
			t,
			[]entities.MergedPullRequestHead{{Number: 3, HeadSHA: "sha3"}, {Number: 2, HeadSHA: "sha2"}},
			merged,
		)
	})

	t.Run("should page on while the merges it read are fewer than it collects", func(t *testing.T) {
		t.Parallel()
		// given — one merge on the first page, two on the second, the last.
		server := &checkRunsServer{
			t: t,
			pullPages: []string{
				`[{"number":5,"merged_at":null,"head":{"sha":"sha5"}},
				  {"number":4,"merged_at":"2026-12-04T10:00:00Z","head":{"sha":"sha4"}}]`,
				`[{"number":3,"merged_at":"2026-12-03T10:00:00Z","head":{"sha":"sha3"}},
				  {"number":2,"merged_at":"2026-12-02T10:00:00Z","head":{"sha":"sha2"}}]`,
			},
		}

		// when
		merged, err := listMerges(server, entities.DesiredGateScanSize)

		// then
		require.NoError(t, err)
		assert.Len(t, merged, 3)
		pulls := server.requestsTo(pullsPath)
		require.Len(t, pulls, 2)
		assert.Equal(t, "2", pulls[1].Get("page"), "the second request must ask for the page the link named")
	})

	t.Run("should return an empty list when no pull request was ever merged", func(t *testing.T) {
		t.Parallel()
		// given — one page of closed, unmerged pull requests and no more.
		server := &checkRunsServer{
			t:         t,
			pullPages: []string{`[{"number":3,"merged_at":null,"head":{"sha":"sha3"}}]`},
		}

		// when
		merged, err := listMerges(server, entities.DesiredGateScanSize)

		// then
		require.NoError(t, err)
		assert.NotNil(t, merged)
		assert.Empty(t, merged)
	})

	t.Run("should report an unknown answer when the pages it reads hold no merged pull request", func(t *testing.T) {
		t.Parallel()
		// given — a bulk close of stale bump pull requests fills every page
		// it reads, and more remain: "none" would be a guess.
		unmerged := `[{"number":3,"merged_at":null,"head":{"sha":"sha3"}}]`
		server := &checkRunsServer{t: t, pullPages: []string{unmerged, unmerged, unmerged, unmerged}}

		// when
		merged, err := listMerges(server, entities.DesiredGateScanSize)

		// then
		require.Error(t, err)
		assert.Nil(t, merged)
		assert.Len(t, server.requestsTo(pullsPath), 3)
	})

	t.Run("should return the error when the pull requests cannot be listed", func(t *testing.T) {
		t.Parallel()
		// given
		server := &checkRunsServer{t: t, status: http.StatusInternalServerError}

		// when
		merged, err := listMerges(server, entities.DesiredGateScanSize)

		// then
		require.Error(t, err)
		assert.Nil(t, merged)
	})
}

func TestGoGithubCheckRunsRepositoryFindAllByCommit(t *testing.T) {
	t.Parallel()

	t.Run("should read the latest run of each check GitHub Actions reported on the commit", func(t *testing.T) {
		t.Parallel()
		// given
		server := &checkRunsServer{
			t: t,
			checkRunPages: map[string][]string{
				"sha8": {checkRuns("default / go / tests > test:all", "default / go / gate")},
			},
		}

		// when
		names, err := readCommit(server)

		// then
		require.NoError(t, err)
		assert.Equal(t, []string{"default / go / tests > test:all", "default / go / gate"}, names)
		runs := server.requestsTo(fmt.Sprintf(checkRunsPath, "sha8"))
		require.Len(t, runs, 1)
		assert.Equal(t, "15368", runs[0].Get("app_id"))
		assert.Equal(t, "latest", runs[0].Get("filter"))
	})

	t.Run("should page through the check runs of one commit", func(t *testing.T) {
		t.Parallel()
		// given
		server := &checkRunsServer{
			t: t,
			checkRunPages: map[string][]string{
				"sha8": {checkRuns("default / go / tests > test:all"), checkRuns("default / gate")},
			},
		}

		// when
		names, err := readCommit(server)

		// then
		require.NoError(t, err)
		assert.Equal(t, []string{"default / go / tests > test:all", "default / gate"}, names)
		runs := server.requestsTo(fmt.Sprintf(checkRunsPath, "sha8"))
		require.Len(t, runs, 2)
		assert.Equal(t, "2", runs[1].Get("page"), "the second request must ask for the page the link named")
	})

	t.Run("should return an empty list when the app reported nothing", func(t *testing.T) {
		t.Parallel()
		// given — a pull request merged without CI running on it.
		server := &checkRunsServer{t: t, checkRunPages: map[string][]string{"sha8": {checkRuns()}}}

		// when
		names, err := readCommit(server)

		// then
		require.NoError(t, err)
		assert.NotNil(t, names)
		assert.Empty(t, names)
	})

	t.Run("should return the error when the check runs cannot be read", func(t *testing.T) {
		t.Parallel()
		// given
		server := &checkRunsServer{t: t, checkRunStatus: http.StatusBadGateway}

		// when
		names, err := readCommit(server)

		// then
		require.Error(t, err)
		assert.Nil(t, names)
	})
}
