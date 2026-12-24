package repositories_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/go-github/v94/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	infra "github.com/rios0rios0/config-automation/internal/infrastructure/repositories"
)

// stallTimeout is the overall timeout the stall tests inject, so that proving
// a stalled call fails takes a fraction of a second rather than a minute.
const stallTimeout = 100 * time.Millisecond

// stallDeadline is how long a stalled call may take before the test fails:
// far above stallTimeout, far below anything that reads as a hang.
const stallDeadline = 10 * time.Second

// newStalledServer starts a server that accepts every request and never
// answers it until the test ends: a connection that stalls.
func newStalledServer(t *testing.T) *httptest.Server {
	t.Helper()
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() {
		close(release)
		server.Close()
	})
	return server
}

func TestNewHTTPClient(t *testing.T) {
	t.Parallel()

	t.Run("should bound every request with the overall timeout and the transport's own timeouts", func(t *testing.T) {
		t.Parallel()
		// given
		// when
		client := infra.NewHTTPClient()

		// then
		assert.Equal(t, infra.HTTPRequestTimeout, client.Timeout)
		transport, ok := client.Transport.(*http.Transport)
		require.True(t, ok, "the transport must be an *http.Transport")
		assert.NotNil(t, transport.DialContext)
		assert.Positive(t, transport.TLSHandshakeTimeout)
		assert.Positive(t, transport.ResponseHeaderTimeout)
		assert.Less(t, transport.ResponseHeaderTimeout, infra.HTTPRequestTimeout)
		assert.NotNil(t, transport.Proxy, "the environment's proxy settings must still apply")
	})

	t.Run("should fail a request to a server that never answers with a timeout error", func(t *testing.T) {
		t.Parallel()
		// given
		server := newStalledServer(t)
		client := infra.NewHTTPClientWithTimeout(stallTimeout)
		request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
		require.NoError(t, err)

		// when
		started := time.Now()
		response, err := client.Do(request)
		if response != nil {
			_ = response.Body.Close()
		}

		// then
		require.Error(t, err)
		var netErr net.Error
		require.ErrorAs(t, err, &netErr)
		assert.True(t, netErr.Timeout(), "the error must report a timeout, got: %v", err)
		assert.Less(t, time.Since(started), stallDeadline)
	})

	t.Run("should answer a request to a server that responds", func(t *testing.T) {
		t.Parallel()
		// given
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("ok"))
		}))
		t.Cleanup(server.Close)
		client := infra.NewHTTPClientWithTimeout(stallDeadline)
		request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
		require.NoError(t, err)

		// when
		response, err := client.Do(request)

		// then
		require.NoError(t, err)
		defer func() { _ = response.Body.Close() }()
		assert.Equal(t, http.StatusOK, response.StatusCode)
	})
}

func TestNewGithubClientWithToken(t *testing.T) {
	t.Parallel()

	t.Run("should build the client on the shared HTTP client, so every call has a timeout", func(t *testing.T) {
		t.Parallel()
		// given
		// when
		client, err := infra.NewGithubClientWithToken("fixture-token-placeholder")

		// then
		require.NoError(t, err)
		assert.Equal(t, infra.HTTPRequestTimeout, client.Client().Timeout)
	})

	t.Run("should keep the shared transport's own timeouts beside the overall one", func(t *testing.T) {
		t.Parallel()
		// given — without a token go-github leaves the transport unwrapped,
		// so the test can read it.
		// when
		client, err := infra.NewGithubClientWithToken("")

		// then
		require.NoError(t, err)
		transport, ok := client.Client().Transport.(*http.Transport)
		require.True(t, ok, "the client must run on the shared transport, got: %T", client.Client().Transport)
		assert.Positive(t, transport.TLSHandshakeTimeout)
		assert.Positive(t, transport.ResponseHeaderTimeout)
	})

	t.Run("should fail a GitHub call to a server that never answers with a timeout error", func(t *testing.T) {
		t.Parallel()
		// given
		server := newStalledServer(t)
		client, err := infra.NewGithubClientWithToken(
			"fixture-token-placeholder",
			github.WithEnterpriseURLs(server.URL, server.URL),
			github.WithTimeout(stallTimeout),
		)
		require.NoError(t, err)

		// when
		started := time.Now()
		_, _, err = client.Users.Get(context.Background(), "")

		// then
		require.Error(t, err)
		var netErr net.Error
		require.ErrorAs(t, err, &netErr)
		assert.True(t, netErr.Timeout(), "the error must report a timeout, got: %v", err)
		assert.Less(t, time.Since(started), stallDeadline)
	})
}
