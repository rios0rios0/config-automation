package repositories

import (
	"os"
	"strings"

	"github.com/google/go-github/v94/github"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
)

// NewGithubClient builds the go-github client the GitHub adapters share. It
// reads the token from GH_TOKEN, falling back to GITHUB_TOKEN, the variables
// the gh CLI reads; without either it calls the API anonymously. The options
// are applied after the token, so a caller can point the client somewhere
// else, as a test does with a local server.
func NewGithubClient(options ...github.ClientOptionsFunc) (*github.Client, error) {
	token := os.Getenv("GH_TOKEN")
	if token == "" {
		token = os.Getenv("GITHUB_TOKEN")
	}
	return NewGithubClientWithToken(token, options...)
}

// NewGithubClientWithToken builds a go-github client for one explicit token.
// A fine-grained token reaches one resource owner only, so each owner of a
// multi-owner run gets its own client rather than one read from the
// environment.
func NewGithubClientWithToken(token string, options ...github.ClientOptionsFunc) (*github.Client, error) {
	// Every client takes NewHTTPClient's transport and its overall timeout,
	// so no GitHub call, GraphQL included, can wait forever on a stalled
	// connection. go-github takes the two apart and neither covers the other:
	// the timeout alone would drop the dial, TLS-handshake and response-header
	// limits, and the transport alone the overall one. go-github wraps that
	// transport with the token, and the caller's options come after it, so a
	// test can still point the client at a local server with one of its own.
	base := NewHTTPClient()
	all := []github.ClientOptionsFunc{
		github.WithTransport(base.Transport),
		github.WithTimeout(base.Timeout),
	}
	// go-github refuses an empty token, so the anonymous client is the one
	// built without the option rather than with an empty one.
	if token != "" {
		all = append(all, github.WithAuthToken(token))
	}
	return github.NewClient(append(all, options...)...)
}

// SonarConfig carries the SonarQube Cloud endpoint and credential into
// the adapter, as one named type rather than two loose strings.
type SonarConfig struct {
	Host  string
	Token string
}

// NewSonarConfig reads the SonarQube Cloud endpoint and user token from
// the environment. An absent token is not fatal here: every read
// endpoint the adapter uses answers anonymously for public projects, so
// `--sonar-policy --dry-run` reports what would change without a
// credential, and only the mutations fail — with the API's own denial
// message, which is not the same one everywhere. Uncredentialed,
// api/settings/set answers 404 "Project doesn't exist" (SonarQube Cloud
// hides a project from a caller that cannot administer it) while
// api/issues/bulk_change and api/hotspots/change_status answer 401
// "Authentication is required"; a token whose user lacks the right gets
// 403 "Insufficient privileges" instead.
func NewSonarConfig() SonarConfig {
	host := strings.TrimRight(os.Getenv("SONAR_HOST_URL"), "/")
	if host == "" {
		host = entities.DesiredSonarHost
	}
	return SonarConfig{Host: host, Token: os.Getenv("SONAR_TOKEN")}
}
