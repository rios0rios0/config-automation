package repositories_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/go-github/v94/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	infra "github.com/rios0rios0/config-automation/internal/infrastructure/repositories"
)

// newCodeScanningRepository returns the repository under test, pointed at a
// server that answers with handler.
func newCodeScanningRepository(t *testing.T, handler http.Handler) *infra.GoGithubCodeScanningRepository {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client, err := github.NewClient(
		github.WithTransport(server.Client().Transport),
		github.WithEnterpriseURLs(server.URL, server.URL),
	)
	require.NoError(t, err)
	return infra.NewGoGithubCodeScanningRepository(client)
}

// findRequiredTools reads the tools the rules of rios0rios0/example's trunk
// require from server.
func findRequiredTools(t *testing.T, server *graphQLServer) ([]string, error) {
	t.Helper()
	repository := newCodeScanningRepository(t, server)
	return repository.FindAllRequiredTools(context.Background(), "rios0rios0", "example", "trunk")
}

func TestGoGithubCodeScanningRepositoryFindAllRequiredTools(t *testing.T) {
	t.Parallel()

	t.Run("should name each required tool once, whichever ruleset holds the rule", func(t *testing.T) {
		t.Parallel()
		// given — the shape GitHub answers for rios0rios0/autobump, with a
		// second ruleset that requires CodeQL and another tool.
		server := &graphQLServer{pages: map[string]string{
			"": `{"data":{"repository":{"ref":{"rules":{"pageInfo":{"hasNextPage":false},"nodes":[
				{"parameters":{}},
				{"parameters":{"codeScanningTools":[{"tool":"Semgrep"},{"tool":"CodeQL"}]}},
				{"parameters":null},
				{"parameters":{"codeScanningTools":[{"tool":"CodeQL"}]}}
			]}}}}}`,
		}}

		// when
		tools, err := findRequiredTools(t, server)

		// then
		require.NoError(t, err)
		assert.Equal(t, []string{"CodeQL", "Semgrep"}, tools)
		requests := server.requests()
		require.Len(t, requests, 1)
		assert.Equal(t, map[string]any{
			"owner": "rios0rios0", "name": "example", "ref": "refs/heads/trunk", "first": float64(100),
		}, requests[0].Variables)
	})

	t.Run("should name no tool when no rule requires code scanning results", func(t *testing.T) {
		t.Parallel()
		// given — the shape GitHub answers for rios0rios0/config-automation: a
		// check, a pull request and a force push rule.
		server := &graphQLServer{pages: map[string]string{
			"": `{"data":{"repository":{"ref":{"rules":{"pageInfo":{"hasNextPage":false},"nodes":[
				{"parameters":{}},
				{"parameters":{}},
				{"parameters":null}
			]}}}}}`,
		}}

		// when
		tools, err := findRequiredTools(t, server)

		// then
		require.NoError(t, err)
		assert.NotNil(t, tools)
		assert.Empty(t, tools)
	})

	t.Run("should name no tool when the repository has no such branch", func(t *testing.T) {
		t.Parallel()
		// given — an empty repository: there is nothing to merge into.
		server := &graphQLServer{pages: map[string]string{"": `{"data":{"repository":{"ref":null}}}`}}

		// when
		tools, err := findRequiredTools(t, server)

		// then
		require.NoError(t, err)
		assert.NotNil(t, tools)
		assert.Empty(t, tools)
	})

	t.Run("should return the error when it cannot tell which tools the rules require", func(t *testing.T) {
		t.Parallel()
		// given — none of these answers says that no rule requires a scan.
		bodies := map[string]string{
			"Resource not accessible by personal access token": `{"data":{"repository":{"ref":{"rules":null}}},` +
				`"errors":[{"type":"FORBIDDEN","message":"Resource not accessible by personal access token"}]}`,
			"without the repository": `{"data":{"repository":null}}`,
			"without its rules":      `{"data":{"repository":{"ref":{"rules":null}}}}`,
			"more rules than one read takes": `{"data":{"repository":{"ref":{"rules":` +
				`{"pageInfo":{"hasNextPage":true},"nodes":[]}}}}}`,
		}

		for want, body := range bodies {
			// when
			tools, err := findRequiredTools(t, &graphQLServer{pages: map[string]string{"": body}})

			// then
			require.ErrorContains(t, err, want)
			assert.Nil(t, tools, want)
		}
	})
}

// analysesServer answers the analyses endpoint of rios0rios0/example with one
// status, headers and body, and records the query it was asked with.
type analysesServer struct {
	t      *testing.T
	status int
	header map[string]string
	body   string
	asked  url.Values
}

func (s *analysesServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	assert.Equal(s.t, http.MethodGet, r.Method)
	assert.Equal(s.t, "/api/v3/repos/rios0rios0/example/code-scanning/analyses", r.URL.Path)
	s.asked = r.URL.Query()
	w.Header().Set("Content-Type", "application/json")
	for name, value := range s.header {
		w.Header().Set(name, value)
	}
	w.WriteHeader(s.status)
	_, _ = w.Write([]byte(s.body))
}

// findAnalyses reads CodeQL's analyses of rios0rios0/example's trunk from server.
func findAnalyses(t *testing.T, server *analysesServer) ([]entities.CodeScanningAnalysis, error) {
	t.Helper()
	server.t = t
	repository := newCodeScanningRepository(t, server)
	return repository.FindAllAnalysesByTool(context.Background(), "rios0rios0", "example", "trunk", "CodeQL")
}

func TestGoGithubCodeScanningRepositoryFindAllAnalysesByTool(t *testing.T) {
	t.Parallel()

	t.Run("should list the tool's analyses of the branch with the error of each", func(t *testing.T) {
		t.Parallel()
		// given — two languages of one scan of rios0rios0/pipelines on
		// 2026-12-02, one of which failed.
		server := &analysesServer{status: http.StatusOK, body: `[
			{"ref":"refs/heads/trunk","category":"/language:go","error":"","tool":{"name":"CodeQL"}},
			{"ref":"refs/heads/trunk","category":"/language:actions","error":"Unknown Error","tool":{"name":"CodeQL"}}
		]`}

		// when
		analyses, err := findAnalyses(t, server)

		// then
		require.NoError(t, err)
		assert.Equal(t, []entities.CodeScanningAnalysis{{Error: ""}, {Error: "Unknown Error"}}, analyses)
		assert.Equal(t, url.Values{
			"tool_name": {"CodeQL"}, "ref": {"refs/heads/trunk"}, "per_page": {"100"},
		}, server.asked)
	})

	t.Run("should list nothing when no tool ever uploaded an analysis", func(t *testing.T) {
		t.Parallel()
		// given — rios0rios0/runner-hardening on 2026-12-23.
		server := &analysesServer{status: http.StatusNotFound, body: `{"message":"no analysis found",` +
			`"documentation_url":"https://docs.github.com/rest/code-scanning/code-scanning` +
			`#list-code-scanning-analyses-for-a-repository","status":"404"}`}

		// when
		analyses, err := findAnalyses(t, server)

		// then
		require.NoError(t, err, "a repository nothing scans is a state, not a failure")
		assert.NotNil(t, analyses)
		assert.Empty(t, analyses)
	})

	t.Run("should list nothing when only other tools or branches have analyses", func(t *testing.T) {
		t.Parallel()
		// given
		server := &analysesServer{status: http.StatusOK, body: `[]`}

		// when
		analyses, err := findAnalyses(t, server)

		// then
		require.NoError(t, err)
		assert.NotNil(t, analyses)
		assert.Empty(t, analyses)
	})

	t.Run("should return the error when the token cannot see the repository", func(t *testing.T) {
		t.Parallel()
		// given — the other 404, which says nothing about the analyses.
		server := &analysesServer{status: http.StatusNotFound, body: `{"message":"Not Found","status":"404"}`}

		// when
		analyses, err := findAnalyses(t, server)

		// then
		require.ErrorContains(t, err, "404 Not Found")
		assert.Nil(t, analyses)
	})

	t.Run("should name the permission when GitHub refuses the token", func(t *testing.T) {
		t.Parallel()
		// given
		server := &analysesServer{
			status: http.StatusForbidden,
			body:   `{"message":"Resource not accessible by personal access token","status":"403"}`,
		}

		// when
		analyses, err := findAnalyses(t, server)

		// then
		require.ErrorContains(t, err, "403 Resource not accessible by personal access token")
		require.ErrorContains(t, err, "`Code scanning alerts: read`")
		assert.Nil(t, analyses)
	})

	t.Run("should not blame the permission when the hour's calls ran out", func(t *testing.T) {
		t.Parallel()
		// given — GitHub answers 403 to this too.
		server := &analysesServer{
			status: http.StatusForbidden,
			header: map[string]string{"X-RateLimit-Limit": "5000", "X-RateLimit-Remaining": "0"},
			body:   `{"message":"API rate limit exceeded for user ID 1.","status":"403"}`,
		}

		// when
		analyses, err := findAnalyses(t, server)

		// then
		require.ErrorContains(t, err, "API rate limit exceeded")
		assert.NotContains(t, err.Error(), "Code scanning alerts")
		assert.Nil(t, analyses)
	})

	t.Run("should return the error when GitHub fails otherwise", func(t *testing.T) {
		t.Parallel()
		// given
		server := &analysesServer{status: http.StatusBadGateway, body: `{"message":"Bad Gateway"}`}

		// when
		analyses, err := findAnalyses(t, server)

		// then
		require.ErrorContains(t, err, "502 Bad Gateway")
		assert.Nil(t, analyses)
	})
}
