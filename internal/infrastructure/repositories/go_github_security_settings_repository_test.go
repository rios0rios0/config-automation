package repositories_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-github/v94/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	infra "github.com/rios0rios0/config-automation/internal/infrastructure/repositories"
	"github.com/rios0rios0/config-automation/test/domain/builders"
)

// healthyImmutableReleases is GitHub's answer for a repository with
// immutable releases on.
const healthyImmutableReleases = `{"enabled":true,"enforced_by_owner":false}`

// securityServerAnswers holds what the test server answers on the two
// endpoints a test varies, the Actions permissions and immutable releases
// ones, and where it records what a test inspects: the body of a PUT to
// the first, and the method of every call to the second.
type securityServerAnswers struct {
	actionsStatus    int
	actionsBody      string
	immutableStatus  int
	immutableBody    string
	captured         *[]byte
	immutableMethods *[]string
}

// newSecurityServer answers every call FindByRepositoryName makes — the
// repo detail, both Dependabot endpoints, the Actions permissions
// endpoint, and the immutable releases endpoint — and records the body of
// any PUT to the Actions one. Everything but the Actions endpoint answers
// with a healthy, compliant shape so a test can vary that response alone.
func newSecurityServer(t *testing.T, actionsStatus int, actionsBody string, captured *[]byte) *github.Client {
	t.Helper()
	return newSecurityServerWith(t, securityServerAnswers{
		actionsStatus:   actionsStatus,
		actionsBody:     actionsBody,
		immutableStatus: http.StatusOK,
		immutableBody:   healthyImmutableReleases,
		captured:        captured,
	})
}

// newImmutableReleasesServer is newSecurityServer with the immutable
// releases endpoint varied instead, and the Actions endpoint healthy.
func newImmutableReleasesServer(t *testing.T, status int, body string, methods *[]string) *github.Client {
	t.Helper()
	var captured []byte
	return newSecurityServerWith(t, securityServerAnswers{
		actionsStatus:    http.StatusOK,
		actionsBody:      `{"enabled":true,"allowed_actions":"all"}`,
		immutableStatus:  status,
		immutableBody:    body,
		captured:         &captured,
		immutableMethods: methods,
	})
}

func newSecurityServerWith(t *testing.T, answers securityServerAnswers) *github.Client {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/actions/permissions"):
			if r.Method == http.MethodPut {
				body, err := io.ReadAll(r.Body)
				assert.NoError(t, err)
				*answers.captured = body
			}
			w.WriteHeader(answers.actionsStatus)
			_, _ = w.Write([]byte(answers.actionsBody))
		case strings.HasSuffix(r.URL.Path, "/immutable-releases"):
			if answers.immutableMethods != nil {
				*answers.immutableMethods = append(*answers.immutableMethods, r.Method)
			}
			w.WriteHeader(answers.immutableStatus)
			_, _ = w.Write([]byte(answers.immutableBody))
		case strings.HasSuffix(r.URL.Path, "/vulnerability-alerts"):
			w.WriteHeader(http.StatusNoContent)
		case strings.HasSuffix(r.URL.Path, "/automated-security-fixes"):
			_, _ = w.Write([]byte(`{"enabled":true,"paused":false}`))
		default:
			_, _ = w.Write([]byte(`{"id":1,"name":"forked","fork":true,` +
				`"security_and_analysis":{"secret_scanning":{"status":"disabled"}}}`))
		}
	}))
	t.Cleanup(server.Close)

	client, err := github.NewClient(
		github.WithTransport(server.Client().Transport),
		github.WithEnterpriseURLs(server.URL, server.URL),
	)
	require.NoError(t, err)
	return client
}

func TestGoGithubSecuritySettingsRepositoryFindByRepositoryName(t *testing.T) {
	t.Parallel()

	t.Run("should read the Actions switch off the permissions endpoint when it answers", func(t *testing.T) {
		t.Parallel()
		// given — the shape GitHub returns for a repo that still runs
		// workflows; `allowed_actions` rides along and must not matter.
		var captured []byte
		client := newSecurityServer(t, http.StatusOK, `{"enabled":true,"allowed_actions":"all"}`, &captured)
		repository := infra.NewGoGithubSecuritySettingsRepository(client)
		repo := builders.NewRepositoryBuilder().WithName("forked").AsFork().Build()

		// when
		settings, err := repository.FindByRepositoryName(context.Background(), repo)

		// then
		require.NoError(t, err)
		require.NotNil(t, settings.ActionsEnabled)
		assert.True(t, *settings.ActionsEnabled)
		assert.False(t, settings.IsActionsDisabled())
	})

	t.Run("should read a disabled Actions switch when GitHub omits allowed_actions", func(t *testing.T) {
		t.Parallel()
		// given — with Actions off GitHub returns only the switch.
		var captured []byte
		client := newSecurityServer(t, http.StatusOK, `{"enabled":false}`, &captured)
		repository := infra.NewGoGithubSecuritySettingsRepository(client)
		repo := builders.NewRepositoryBuilder().WithName("forked").AsFork().Build()

		// when
		settings, err := repository.FindByRepositoryName(context.Background(), repo)

		// then
		require.NoError(t, err)
		assert.True(t, settings.IsActionsDisabled())
	})

	t.Run("should leave the Actions switch unknown when the payload has no enabled field", func(t *testing.T) {
		t.Parallel()
		// given — a 200 that omits the switch. go-github's own type reads
		// it as false, which would report the fork as compliant on a state
		// nobody saw.
		var captured []byte
		client := newSecurityServer(t, http.StatusOK, `{"allowed_actions":"all"}`, &captured)
		repository := infra.NewGoGithubSecuritySettingsRepository(client)
		repo := builders.NewRepositoryBuilder().WithName("forked").AsFork().Build()

		// when
		settings, err := repository.FindByRepositoryName(context.Background(), repo)

		// then
		require.NoError(t, err)
		assert.Nil(t, settings.ActionsEnabled)
		assert.False(t, settings.IsActionsDisabled())
	})

	t.Run("should leave the Actions switch unknown when the permissions endpoint fails", func(t *testing.T) {
		t.Parallel()
		// given — a token without `Administration: read` gets a 403 here
		// while every other endpoint still answers. The audit must see
		// unknown, not disabled, and the rest of the snapshot must survive.
		var captured []byte
		client := newSecurityServer(
			t, http.StatusForbidden, `{"message":"Resource not accessible by personal access token"}`, &captured)
		repository := infra.NewGoGithubSecuritySettingsRepository(client)
		repo := builders.NewRepositoryBuilder().WithName("forked").AsFork().Build()

		// when
		settings, err := repository.FindByRepositoryName(context.Background(), repo)

		// then
		require.NoError(t, err, "an unreadable Actions switch is drift to report, not an audit failure")
		assert.Nil(t, settings.ActionsEnabled)
		assert.False(t, settings.IsActionsDisabled())
		require.NotNil(t, settings.DependabotAlerts)
		assert.True(t, *settings.DependabotAlerts)
		assert.True(t, settings.DependabotUpdates)
	})

	t.Run("should read immutable releases as on when the endpoint says enabled", func(t *testing.T) {
		t.Parallel()
		// given
		client := newImmutableReleasesServer(t, http.StatusOK, healthyImmutableReleases, nil)
		repository := infra.NewGoGithubSecuritySettingsRepository(client)
		repo := builders.NewRepositoryBuilder().WithName("released").Build()

		// when
		settings, err := repository.FindByRepositoryName(context.Background(), repo)

		// then
		require.NoError(t, err)
		require.NotNil(t, settings.ImmutableReleases)
		assert.True(t, settings.IsImmutableReleasesEnabled())
	})

	t.Run("should read immutable releases as off when the endpoint says disabled", func(t *testing.T) {
		t.Parallel()
		// given — what GitHub actually answers for a repository with the
		// setting off: a 200, not the 404 its documentation describes.
		client := newImmutableReleasesServer(t, http.StatusOK, `{"enabled":false,"enforced_by_owner":false}`, nil)
		repository := infra.NewGoGithubSecuritySettingsRepository(client)
		repo := builders.NewRepositoryBuilder().WithName("released").Build()

		// when
		settings, err := repository.FindByRepositoryName(context.Background(), repo)

		// then
		require.NoError(t, err)
		require.NotNil(t, settings.ImmutableReleases)
		assert.False(t, *settings.ImmutableReleases)
	})

	t.Run("should read immutable releases as off when the endpoint answers 404", func(t *testing.T) {
		t.Parallel()
		// given — the documented answer for "not enabled".
		client := newImmutableReleasesServer(t, http.StatusNotFound, `{"message":"Not Found"}`, nil)
		repository := infra.NewGoGithubSecuritySettingsRepository(client)
		repo := builders.NewRepositoryBuilder().WithName("released").Build()

		// when
		settings, err := repository.FindByRepositoryName(context.Background(), repo)

		// then
		require.NoError(t, err)
		require.NotNil(t, settings.ImmutableReleases)
		assert.False(t, *settings.ImmutableReleases)
	})

	t.Run("should leave immutable releases unknown when the endpoint fails", func(t *testing.T) {
		t.Parallel()
		// given — a token without `Administration: read` gets a 403 here
		// while every other endpoint still answers. The audit must see
		// unknown, not off, and the rest of the snapshot must survive.
		client := newImmutableReleasesServer(
			t, http.StatusForbidden, `{"message":"Resource not accessible by personal access token"}`, nil)
		repository := infra.NewGoGithubSecuritySettingsRepository(client)
		repo := builders.NewRepositoryBuilder().WithName("released").Build()

		// when
		settings, err := repository.FindByRepositoryName(context.Background(), repo)

		// then
		require.NoError(t, err, "an unreadable setting is drift to report, not an audit failure")
		assert.Nil(t, settings.ImmutableReleases)
		require.NotNil(t, settings.ActionsEnabled)
		assert.True(t, *settings.ActionsEnabled)
		require.NotNil(t, settings.DependabotAlerts)
		assert.True(t, *settings.DependabotAlerts)
	})

	t.Run("should leave immutable releases unknown when the payload has no enabled field", func(t *testing.T) {
		t.Parallel()
		// given — a 200 that omits the field must not read as off.
		client := newImmutableReleasesServer(t, http.StatusOK, `{"enforced_by_owner":false}`, nil)
		repository := infra.NewGoGithubSecuritySettingsRepository(client)
		repo := builders.NewRepositoryBuilder().WithName("released").Build()

		// when
		settings, err := repository.FindByRepositoryName(context.Background(), repo)

		// then
		require.NoError(t, err)
		assert.Nil(t, settings.ImmutableReleases)
	})
}

func TestGoGithubSecuritySettingsRepositoryEnableSecretScanning(t *testing.T) {
	t.Parallel()

	t.Run("should PATCH secret scanning and push protection on and nothing else", func(t *testing.T) {
		t.Parallel()
		// given
		var captured []byte
		client := newCapturingClient(t, &captured, http.MethodPatch, "/api/v3/repos/rios0rios0/example")
		repository := infra.NewGoGithubSecuritySettingsRepository(client)

		// when
		err := repository.EnableSecretScanning(context.Background(), "rios0rios0", "example")

		// then
		require.NoError(t, err)
		assert.JSONEq(t, `{
			"security_and_analysis": {
				"secret_scanning": {"status": "enabled"},
				"secret_scanning_push_protection": {"status": "enabled"}
			}
		}`, string(captured))
	})

	t.Run("should return the API error when GitHub refuses the PATCH", func(t *testing.T) {
		t.Parallel()
		// given
		repository := infra.NewGoGithubSecuritySettingsRepository(newRefusingClient(t))

		// when
		err := repository.EnableSecretScanning(context.Background(), "rios0rios0", "example")

		// then
		requireForbidden(t, err)
	})
}

func TestGoGithubSecuritySettingsRepositoryDisableActions(t *testing.T) {
	t.Parallel()

	t.Run("should PUT enabled=false and nothing else to the permissions endpoint", func(t *testing.T) {
		t.Parallel()
		// given — the same endpoint carries the allowed-actions policy;
		// sending it would overwrite whatever the fork had.
		var captured []byte
		client := newSecurityServer(t, http.StatusOK, `{"enabled":false}`, &captured)
		repository := infra.NewGoGithubSecuritySettingsRepository(client)

		// when
		err := repository.DisableActions(context.Background(), "rios0rios0", "forked")

		// then
		require.NoError(t, err)

		var body map[string]any
		require.NoError(t, json.Unmarshal(captured, &body))
		assert.Equal(t, map[string]any{"enabled": false}, body)
	})

	t.Run("should return the API error when the permissions endpoint rejects the PUT", func(t *testing.T) {
		t.Parallel()
		// given
		var captured []byte
		client := newSecurityServer(
			t, http.StatusForbidden, `{"message":"Resource not accessible by personal access token"}`, &captured)
		repository := infra.NewGoGithubSecuritySettingsRepository(client)

		// when
		err := repository.DisableActions(context.Background(), "rios0rios0", "forked")

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "403")
	})
}

func TestGoGithubSecuritySettingsRepositoryEnableImmutableReleases(t *testing.T) {
	t.Parallel()

	t.Run("should PUT to the immutable releases endpoint", func(t *testing.T) {
		t.Parallel()
		// given
		var methods []string
		client := newImmutableReleasesServer(t, http.StatusNoContent, "", &methods)
		repository := infra.NewGoGithubSecuritySettingsRepository(client)

		// when
		err := repository.EnableImmutableReleases(context.Background(), "rios0rios0", "released")

		// then
		require.NoError(t, err)
		assert.Equal(t, []string{http.MethodPut}, methods)
	})

	t.Run("should return the API error when the endpoint rejects the PUT", func(t *testing.T) {
		t.Parallel()
		// given — a token without admin access to the repository.
		client := newImmutableReleasesServer(
			t,
			http.StatusForbidden,
			`{"message":"Must have admin rights to Repository."}`,
			nil,
		)
		repository := infra.NewGoGithubSecuritySettingsRepository(client)

		// when
		err := repository.EnableImmutableReleases(context.Background(), "rios0rios0", "released")

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "403")
	})
}
