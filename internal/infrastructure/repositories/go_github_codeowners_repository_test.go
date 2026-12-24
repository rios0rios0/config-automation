package repositories_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/go-github/v94/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	infra "github.com/rios0rios0/config-automation/internal/infrastructure/repositories"
)

// newCodeownersClient answers the CODEOWNERS errors endpoint with one
// status and body, the shapes GitHub returns (captured on 2026-12-17:
// 404 for rios0rios0/config-automation, 200 with no errors for cli/cli).
func newCodeownersClient(t *testing.T, status int, body string) *github.Client {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v3/repos/rios0rios0/example/codeowners/errors", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	client, err := github.NewClient(
		github.WithTransport(server.Client().Transport),
		github.WithEnterpriseURLs(server.URL, server.URL),
	)
	require.NoError(t, err)
	return client
}

func TestGoGithubCodeownersRepositoryFindByRepository(t *testing.T) {
	t.Parallel()

	t.Run("should report the file as absent when GitHub answers 404", func(t *testing.T) {
		t.Parallel()
		// given
		client := newCodeownersClient(
			t,
			http.StatusNotFound,
			`{"message":"Not Found","documentation_url":"https://docs.github.com/rest/repos/repos#list-codeowners-errors","status":"404"}`,
		)
		repository := infra.NewGoGithubCodeownersRepository(client)

		// when
		codeowners, err := repository.FindByRepository(context.Background(), "rios0rios0", "example")

		// then
		require.NoError(t, err, "a repository without CODEOWNERS is a state, not a failure")
		assert.False(t, codeowners.Present)
	})

	t.Run("should report a valid file when GitHub lists no errors", func(t *testing.T) {
		t.Parallel()
		// given
		client := newCodeownersClient(t, http.StatusOK, `{"errors":[]}`)
		repository := infra.NewGoGithubCodeownersRepository(client)

		// when
		codeowners, err := repository.FindByRepository(context.Background(), "rios0rios0", "example")

		// then
		require.NoError(t, err)
		assert.Equal(t, entities.Codeowners{Present: true, Errors: []string{}}, codeowners)
	})

	t.Run("should list each error GitHub found in the file", func(t *testing.T) {
		t.Parallel()
		// given
		client := newCodeownersClient(t, http.StatusOK, `{"errors":[{"line":1,"column":3,"kind":"Unknown owner",`+
			`"source":"* @nobody","message":"Unknown owner on line 1","path":".github/CODEOWNERS"}]}`)
		repository := infra.NewGoGithubCodeownersRepository(client)

		// when
		codeowners, err := repository.FindByRepository(context.Background(), "rios0rios0", "example")

		// then
		require.NoError(t, err)
		assert.True(t, codeowners.Present)
		assert.Equal(t, []string{".github/CODEOWNERS:1: Unknown owner"}, codeowners.Errors)
	})

	t.Run("should return the error when GitHub fails otherwise", func(t *testing.T) {
		t.Parallel()
		// given
		client := newCodeownersClient(t, http.StatusBadGateway, `{"message":"Bad Gateway"}`)
		repository := infra.NewGoGithubCodeownersRepository(client)

		// when
		_, err := repository.FindByRepository(context.Background(), "rios0rios0", "example")

		// then
		require.Error(t, err)
	})
}
