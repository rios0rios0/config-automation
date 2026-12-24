package repositories_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-github/v94/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/commands"
	"github.com/rios0rios0/config-automation/internal/domain/entities"
	infra "github.com/rios0rios0/config-automation/internal/infrastructure/repositories"
)

// newCapturingClient returns a go-github client pointed at a test server
// that records the request body and replies with a minimal ruleset. The
// point of these tests is the exact JSON GitHub receives: go-github's
// RepositoryRulesetRules uses custom marshaling, so a wrong field name or
// a rule silently dropped would compile, pass a dry run, and only fail
// against the live API.
func newCapturingClient(t *testing.T, captured *[]byte, method, path string) *github.Client {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, method, r.Method)
		assert.Equal(t, path, r.URL.Path)

		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		*captured = body

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":1,"name":"main-protection","enforcement":"active"}`))
	}))
	t.Cleanup(server.Close)

	client, err := github.NewClient(
		github.WithTransport(server.Client().Transport),
		github.WithEnterpriseURLs(server.URL, server.URL),
	)
	require.NoError(t, err)
	return client
}

// newRefusingClient returns a go-github client whose every call GitHub
// refuses with a 403.
func newRefusingClient(t *testing.T) *github.Client {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"Resource not accessible by personal access token"}`))
	}))
	t.Cleanup(server.Close)

	client, err := github.NewClient(
		github.WithTransport(server.Client().Transport),
		github.WithEnterpriseURLs(server.URL, server.URL),
	)
	require.NoError(t, err)
	return client
}

// requireForbidden asserts that err is the refusal newRefusingClient answers.
func requireForbidden(t *testing.T, err error) {
	t.Helper()
	var refusal *github.ErrorResponse
	require.ErrorAs(t, err, &refusal)
	assert.Equal(t, http.StatusForbidden, refusal.Response.StatusCode)
}

// enabledMembers names, sorted, every member of a request body that is
// true, the ones of nested objects included.
func enabledMembers(t *testing.T, body []byte) []string {
	t.Helper()
	var members map[string]any
	require.NoError(t, json.Unmarshal(body, &members))

	enabled := []string{}
	var collect func(members map[string]any)
	collect = func(members map[string]any) {
		for name, value := range members {
			if nested, ok := value.(map[string]any); ok {
				collect(nested)
			}
			if value == true {
				enabled = append(enabled, name)
			}
		}
	}
	collect(members)
	slices.Sort(enabled)
	return enabled
}

func TestGoGithubBranchProtectionsRepositorySaveProtection(t *testing.T) {
	t.Parallel()

	const path = "/api/v3/repos/rios0rios0/example/branches/main/protection"

	t.Run("should PUT every setting, the ones that are off included", func(t *testing.T) {
		t.Parallel()
		// given
		var captured []byte
		client := newCapturingClient(t, &captured, http.MethodPut, path)
		repository := infra.NewGoGithubBranchProtectionsRepository(client)

		// when
		err := repository.SaveProtection(
			context.Background(), "rios0rios0", "example", "main", entities.BranchProtection{ReviewCount: 2},
		)

		// then
		require.NoError(t, err)
		assert.JSONEq(t, `{
			"required_status_checks": null,
			"required_pull_request_reviews": {
				"dismiss_stale_reviews": false,
				"require_code_owner_reviews": false,
				"required_approving_review_count": 2
			},
			"enforce_admins": false,
			"restrictions": null,
			"required_linear_history": false,
			"allow_force_pushes": false,
			"allow_deletions": false,
			"required_conversation_resolution": false
		}`, string(captured))
	})

	// One setting on at a time, so none can travel under another one's name.
	tests := []struct {
		member string
		state  entities.BranchProtection
	}{
		{member: "dismiss_stale_reviews", state: entities.BranchProtection{DismissStaleReviews: true}},
		{member: "require_code_owner_reviews", state: entities.BranchProtection{RequireCodeOwners: true}},
		{member: "enforce_admins", state: entities.BranchProtection{EnforceAdmins: true}},
		{member: "required_linear_history", state: entities.BranchProtection{LinearHistory: true}},
		{member: "allow_force_pushes", state: entities.BranchProtection{AllowForcePushes: true}},
		{member: "allow_deletions", state: entities.BranchProtection{AllowDeletions: true}},
		{member: "required_conversation_resolution", state: entities.BranchProtection{ConversationResolution: true}},
	}
	for _, test := range tests {
		t.Run("should turn on only "+test.member+" when it is the one setting on", func(t *testing.T) {
			t.Parallel()
			// given
			var captured []byte
			client := newCapturingClient(t, &captured, http.MethodPut, path)
			repository := infra.NewGoGithubBranchProtectionsRepository(client)

			// when
			err := repository.SaveProtection(context.Background(), "rios0rios0", "example", "main", test.state)

			// then
			require.NoError(t, err)
			assert.Equal(t, []string{test.member}, enabledMembers(t, captured))
		})
	}

	t.Run("should return the API error when GitHub refuses the PUT", func(t *testing.T) {
		t.Parallel()
		// given
		repository := infra.NewGoGithubBranchProtectionsRepository(newRefusingClient(t))

		// when
		err := repository.SaveProtection(
			context.Background(), "rios0rios0", "example", "main", entities.BranchProtection{},
		)

		// then
		requireForbidden(t, err)
	})
}

func TestGoGithubBranchProtectionsRepositoryCreateRuleset(t *testing.T) {
	t.Parallel()

	t.Run("should send a pull_request rule pinned to merge commits", func(t *testing.T) {
		t.Parallel()
		// given
		var captured []byte
		client := newCapturingClient(t, &captured, http.MethodPost, "/api/v3/repos/rios0rios0/example/rulesets")
		repository := infra.NewGoGithubBranchProtectionsRepository(client)

		// when
		err := repository.CreateRuleset(
			context.Background(),
			"rios0rios0",
			"example",
			commands.DesiredRuleset("main", nil, true),
		)

		// then
		require.NoError(t, err)

		var body map[string]any
		require.NoError(t, json.Unmarshal(captured, &body))

		rules, ok := body["rules"].([]any)
		require.True(t, ok, "rules must marshal as a list, got %T", body["rules"])

		pullRequest := findRule(t, rules, "pull_request")
		params, ok := pullRequest["parameters"].(map[string]any)
		require.True(t, ok, "pull_request rule must carry parameters")
		assert.Equal(t, []any{"merge"}, params["allowed_merge_methods"])
	})

	t.Run("should require the last push to be approved by someone other than its pusher", func(t *testing.T) {
		t.Parallel()
		// given — a bot that pushes to a pull request must never be the
		// approval that lets it merge.
		var captured []byte
		client := newCapturingClient(t, &captured, http.MethodPost, "/api/v3/repos/rios0rios0/example/rulesets")
		repository := infra.NewGoGithubBranchProtectionsRepository(client)

		// when
		err := repository.CreateRuleset(
			context.Background(),
			"rios0rios0",
			"example",
			commands.DesiredRuleset("main", nil, true),
		)

		// then
		require.NoError(t, err)

		var body map[string]any
		require.NoError(t, json.Unmarshal(captured, &body))
		rules, ok := body["rules"].([]any)
		require.True(t, ok)

		pullRequest := findRule(t, rules, "pull_request")
		params, ok := pullRequest["parameters"].(map[string]any)
		require.True(t, ok, "pull_request rule must carry parameters")
		assert.Equal(t, true, params["require_last_push_approval"])
		assert.InDelta(t, float64(entities.DesiredReviewCount), params["required_approving_review_count"], 0)
	})

	t.Run("should require a code owner's review", func(t *testing.T) {
		t.Parallel()
		// given — with `* @rios0rios0` in CODEOWNERS, only the owner's
		// approval counts, never a collaborator's or a bot's.
		var captured []byte
		client := newCapturingClient(t, &captured, http.MethodPost, "/api/v3/repos/rios0rios0/example/rulesets")
		repository := infra.NewGoGithubBranchProtectionsRepository(client)

		// when
		err := repository.CreateRuleset(
			context.Background(),
			"rios0rios0",
			"example",
			commands.DesiredRuleset("main", nil, true),
		)

		// then
		require.NoError(t, err)

		var body map[string]any
		require.NoError(t, json.Unmarshal(captured, &body))
		rules, ok := body["rules"].([]any)
		require.True(t, ok)

		pullRequest := findRule(t, rules, "pull_request")
		params, ok := pullRequest["parameters"].(map[string]any)
		require.True(t, ok, "pull_request rule must carry parameters")
		assert.Equal(t, true, params["require_code_owner_review"])
	})

	t.Run("should keep the non_fast_forward rule alongside it", func(t *testing.T) {
		t.Parallel()
		// given — non_fast_forward blocks force pushes and is a separate
		// concern from the merge methods; adding one must not drop the other.
		var captured []byte
		client := newCapturingClient(t, &captured, http.MethodPost, "/api/v3/repos/rios0rios0/example/rulesets")
		repository := infra.NewGoGithubBranchProtectionsRepository(client)

		// when
		err := repository.CreateRuleset(
			context.Background(),
			"rios0rios0",
			"example",
			commands.DesiredRuleset("main", nil, true),
		)

		// then
		require.NoError(t, err)

		var body map[string]any
		require.NoError(t, json.Unmarshal(captured, &body))
		rules, ok := body["rules"].([]any)
		require.True(t, ok)

		findRule(t, rules, "non_fast_forward")
	})

	t.Run("should target refs/heads/main and keep the admin bypass actor", func(t *testing.T) {
		t.Parallel()
		// given
		var captured []byte
		client := newCapturingClient(t, &captured, http.MethodPost, "/api/v3/repos/rios0rios0/example/rulesets")
		repository := infra.NewGoGithubBranchProtectionsRepository(client)

		// when
		err := repository.CreateRuleset(
			context.Background(),
			"rios0rios0",
			"example",
			commands.DesiredRuleset("main", nil, true),
		)

		// then
		require.NoError(t, err)

		var body map[string]any
		require.NoError(t, json.Unmarshal(captured, &body))

		assert.Equal(t, "branch", body["target"])
		assert.Equal(t, "active", body["enforcement"])

		conditions, ok := body["conditions"].(map[string]any)
		require.True(t, ok)
		refName, ok := conditions["ref_name"].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, []any{"refs/heads/main"}, refName["include"])

		actors, ok := body["bypass_actors"].([]any)
		require.True(t, ok)
		require.Len(t, actors, 1)
		actor, ok := actors[0].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, entities.RepositoryAdminActorType, actor["actor_type"])
		assert.InDelta(t, float64(entities.RepositoryAdminActorID), actor["actor_id"], 0)
		assert.Equal(t, "always", actor["bypass_mode"])
	})

	t.Run("should target the ref of the branch it is given when it is not main", func(t *testing.T) {
		t.Parallel()
		// given — a fork whose default branch is `master`.
		var captured []byte
		client := newCapturingClient(t, &captured, http.MethodPost, "/api/v3/repos/rios0rios0/example/rulesets")
		repository := infra.NewGoGithubBranchProtectionsRepository(client)

		// when
		err := repository.CreateRuleset(
			context.Background(),
			"rios0rios0",
			"example",
			commands.DesiredRuleset("master", nil, true),
		)

		// then
		require.NoError(t, err)

		var body map[string]any
		require.NoError(t, json.Unmarshal(captured, &body))
		conditions, ok := body["conditions"].(map[string]any)
		require.True(t, ok)
		refName, ok := conditions["ref_name"].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, []any{"refs/heads/master"}, refName["include"])
	})

	t.Run("should omit the pull_request rule when the policy sets no merge methods", func(t *testing.T) {
		t.Parallel()
		// given — a nil list means "no pull_request rule", which must not
		// marshal as a rule permitting nothing.
		var captured []byte
		client := newCapturingClient(t, &captured, http.MethodPost, "/api/v3/repos/rios0rios0/example/rulesets")
		repository := infra.NewGoGithubBranchProtectionsRepository(client)

		ruleset := commands.DesiredRuleset("main", nil, true)
		ruleset.AllowedMergeMethods = nil

		// when
		err := repository.CreateRuleset(context.Background(), "rios0rios0", "example", ruleset)

		// then
		require.NoError(t, err)

		var body map[string]any
		require.NoError(t, json.Unmarshal(captured, &body))
		rules, ok := body["rules"].([]any)
		require.True(t, ok)

		for _, raw := range rules {
			rule, isMap := raw.(map[string]any)
			require.True(t, isMap)
			assert.NotEqual(t, "pull_request", rule["type"])
		}
	})
}

// realRulesetResponse is the body GitHub actually returned for a ruleset
// created with DesiredRuleset("main") — captured from a live probe against
// rios0rios0/config-automation. Note `require_extra_approval_for_unattributed_changes`,
// which GitHub defaults in without the client sending it: the read path
// must tolerate parameters it never wrote.
const realRulesetResponse = `{
  "id": 21524226,
  "name": "main-protection",
  "target": "branch",
  "source_type": "Repository",
  "source": "rios0rios0/config-automation",
  "enforcement": "active",
  "bypass_actors": [
    {"actor_id": 5, "actor_type": "RepositoryRole", "bypass_mode": "always"}
  ],
  "conditions": {"ref_name": {"exclude": [], "include": ["refs/heads/main"]}},
  "rules": [
    {
      "type": "pull_request",
      "parameters": {
        "allowed_merge_methods": ["merge"],
        "dismiss_stale_reviews_on_push": true,
        "require_code_owner_review": false,
        "require_extra_approval_for_unattributed_changes": true,
        "require_last_push_approval": false,
        "required_approving_review_count": 1,
        "required_review_thread_resolution": true,
        "required_reviewers": []
      }
    },
    {"type": "non_fast_forward"}
  ]
}`

// codeOwnerRulesetResponse is realRulesetResponse once phase 4 rewrote it
// with code-owner review (entities.DesiredCodeOwnerReview), the one field
// the live capture predates.
func codeOwnerRulesetResponse() string {
	return strings.Replace(
		realRulesetResponse,
		`"require_code_owner_review": false`,
		`"require_code_owner_review": true`,
		1,
	)
}

func TestGoGithubBranchProtectionsRepositoryFindRulesetByName(t *testing.T) {
	t.Parallel()

	t.Run("should read allowed_merge_methods back off a real GitHub response", func(t *testing.T) {
		t.Parallel()
		// given
		repository := infra.NewGoGithubBranchProtectionsRepository(newRulesetDetailServer(t, realRulesetResponse))

		// when
		ruleset, err := repository.FindRulesetByName(
			context.Background(), "rios0rios0", "config-automation", entities.DesiredRulesetName)

		// then
		require.NoError(t, err)
		require.NotNil(t, ruleset)
		assert.Equal(t, []string{"merge"}, ruleset.AllowedMergeMethods)
		assert.True(t, ruleset.HasNonFastForward)
		assert.Equal(t, []string{"refs/heads/main"}, ruleset.IncludedRefs)
		assert.True(t, ruleset.AdminBypass)
		assert.False(t, ruleset.RequireCodeOwnerReview, "the capture predates code-owner review")
		assert.True(t, ruleset.IsCompliant("main"), "a ruleset created by DesiredRuleset must audit as compliant")
	})

	t.Run("should read code-owner review back once phase 4 rewrote the ruleset", func(t *testing.T) {
		t.Parallel()
		// given
		repository := infra.NewGoGithubBranchProtectionsRepository(
			newRulesetDetailServer(t, codeOwnerRulesetResponse()))

		// when
		ruleset, err := repository.FindRulesetByName(
			context.Background(), "rios0rios0", "config-automation", entities.DesiredRulesetName)

		// then
		require.NoError(t, err)
		require.NotNil(t, ruleset)
		assert.True(t, ruleset.RequireCodeOwnerReview)
		assert.True(t, ruleset.IsCompliant("main"), "a ruleset written by DesiredRuleset must audit as compliant")
	})

	t.Run("should read the include list verbatim when it uses the default-branch pattern", func(t *testing.T) {
		t.Parallel()
		// given — a ruleset someone set to `~DEFAULT_BRANCH` by hand. The
		// adapter cannot judge the target (it does not know the default
		// branch), so it must hand the list over untouched.
		detail := strings.Replace(
			codeOwnerRulesetResponse(),
			`"include": ["refs/heads/main"]`,
			`"include": ["~DEFAULT_BRANCH"]`,
			1,
		)
		repository := infra.NewGoGithubBranchProtectionsRepository(newRulesetDetailServer(t, detail))

		// when
		ruleset, err := repository.FindRulesetByName(
			context.Background(), "rios0rios0", "config-automation", entities.DesiredRulesetName)

		// then
		require.NoError(t, err)
		require.NotNil(t, ruleset)
		assert.Equal(t, []string{entities.DefaultBranchRefPattern}, ruleset.IncludedRefs)
		assert.True(t, ruleset.IsCompliant("reworked"), "the pattern covers the default branch under any name")
	})

	t.Run("should report nil merge methods when the ruleset has no pull_request rule", func(t *testing.T) {
		t.Parallel()
		// given — the pre-change shape every repo is currently in. Nil, not
		// empty, so the audit can say `rule_missing` rather than `none`.
		legacy := `{
			"id": 15329479,
			"name": "main-protection",
			"target": "branch",
			"enforcement": "active",
			"bypass_actors": [{"actor_id": 5, "actor_type": "RepositoryRole", "bypass_mode": "always"}],
			"conditions": {"ref_name": {"exclude": [], "include": ["refs/heads/main"]}},
			"rules": [{"type": "non_fast_forward"}]
		}`
		repository := infra.NewGoGithubBranchProtectionsRepository(newRulesetDetailServer(t, legacy))

		// when
		ruleset, err := repository.FindRulesetByName(
			context.Background(), "rios0rios0", "config-automation", entities.DesiredRulesetName)

		// then
		require.NoError(t, err)
		require.NotNil(t, ruleset)
		assert.Nil(t, ruleset.AllowedMergeMethods)
		assert.True(t, ruleset.HasNonFastForward, "force-push protection is present and must not mask the gap")
		assert.False(t, ruleset.IsCompliant("main"))
	})
}

func TestGoGithubBranchProtectionsRepositoryUpdateRuleset(t *testing.T) {
	t.Parallel()

	t.Run("should PUT the policy body to the ruleset's own ID", func(t *testing.T) {
		t.Parallel()
		// given — a drifted ruleset must be rewritten by ID, not POSTed to
		// the collection, which GitHub rejects with `422 Name must be unique`.
		var captured []byte
		client := newCapturingClient(t, &captured, http.MethodPut, "/api/v3/repos/rios0rios0/example/rulesets/4242")
		repository := infra.NewGoGithubBranchProtectionsRepository(client)

		// when
		err := repository.UpdateRuleset(
			context.Background(), "rios0rios0", "example", 4242, commands.DesiredRuleset("main", nil, true))

		// then
		require.NoError(t, err)

		var body map[string]any
		require.NoError(t, json.Unmarshal(captured, &body))

		rules, ok := body["rules"].([]any)
		require.True(t, ok)

		pullRequest := findRule(t, rules, "pull_request")
		params, ok := pullRequest["parameters"].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, []any{"merge"}, params["allowed_merge_methods"])
		findRule(t, rules, "non_fast_forward")
	})

	t.Run("should carry last-push approval into the rewritten ruleset", func(t *testing.T) {
		t.Parallel()
		// given — phase 4 rewrites a drifted ruleset by ID, which is how a
		// ruleset written before last-push approval picks it up.
		var captured []byte
		client := newCapturingClient(t, &captured, http.MethodPut, "/api/v3/repos/rios0rios0/example/rulesets/4242")
		repository := infra.NewGoGithubBranchProtectionsRepository(client)

		// when
		err := repository.UpdateRuleset(
			context.Background(), "rios0rios0", "example", 4242, commands.DesiredRuleset("main", nil, true))

		// then
		require.NoError(t, err)

		var body map[string]any
		require.NoError(t, json.Unmarshal(captured, &body))
		rules, ok := body["rules"].([]any)
		require.True(t, ok)

		pullRequest := findRule(t, rules, "pull_request")
		params, ok := pullRequest["parameters"].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, true, params["require_last_push_approval"])
	})
}

func TestGoGithubBranchProtectionsRepositoryFindProtectionByBranch(t *testing.T) {
	t.Parallel()

	newProtectionServer := func(t *testing.T, status int, body string) *github.Client {
		t.Helper()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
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

	t.Run("should treat an unprotected branch as available but disabled", func(t *testing.T) {
		t.Parallel()
		// given — go-github turns this exact 404 body into its
		// ErrBranchNotProtected sentinel, a plain errors.New that carries
		// neither the status code nor the API's wording. Letting it escape
		// sets AuditError, which makes phases 2-4 skip the repo silently.
		client := newProtectionServer(t, http.StatusNotFound, `{"message":"Branch not protected"}`)
		repository := infra.NewGoGithubBranchProtectionsRepository(client)

		// when
		protection, err := repository.FindProtectionByBranch(context.Background(), "rios0rios0", "ccswitch", "main")

		// then
		require.NoError(t, err, "an unprotected branch is a normal state, not an audit failure")
		assert.True(t, protection.Available)
		assert.False(t, protection.Enabled)
	})

	t.Run("should treat a missing branch as available but disabled", func(t *testing.T) {
		t.Parallel()
		// given — a repo with no `main` at all still audits; it just has
		// nothing protected.
		client := newProtectionServer(t, http.StatusNotFound, `{"message":"Branch not found"}`)
		repository := infra.NewGoGithubBranchProtectionsRepository(client)

		// when
		protection, err := repository.FindProtectionByBranch(context.Background(), "rios0rios0", "graphify", "main")

		// then
		require.NoError(t, err)
		assert.True(t, protection.Available)
		assert.False(t, protection.Enabled)
	})

	t.Run("should mark protection unavailable when the plan forbids it", func(t *testing.T) {
		t.Parallel()
		// given
		client := newProtectionServer(t, http.StatusForbidden, `{"message":"Upgrade to GitHub Pro"}`)
		repository := infra.NewGoGithubBranchProtectionsRepository(client)

		// when
		protection, err := repository.FindProtectionByBranch(context.Background(), "rios0rios0", "private", "main")

		// then
		require.NoError(t, err)
		assert.False(t, protection.Available)
	})
}

func findRule(t *testing.T, rules []any, ruleType string) map[string]any {
	t.Helper()

	for _, raw := range rules {
		rule, ok := raw.(map[string]any)
		require.True(t, ok, "each rule must be an object, got %T", raw)
		if rule["type"] == ruleType {
			return rule
		}
	}

	require.Failf(t, "rule not found", "no %q rule in %v", ruleType, rules)
	return nil
}

// capturedRequiredStatusChecksRule is the required_status_checks rule
// GitHub returned for rios0rios0/cliforge's hand-made `main` ruleset on
// 2026-12-17 — the only shape of this rule on the account; no
// `main-protection` ruleset carries one yet.
const capturedRequiredStatusChecksRule = `{"parameters":{"do_not_enforce_on_create":false,` +
	`"required_status_checks":[{"context":"default / go / tests \u003e test:windows","integration_id":15368}],` +
	`"strict_required_status_checks_policy":false},"type":"required_status_checks"}`

func TestGoGithubBranchProtectionsRepositoryRequiredStatusChecks(t *testing.T) {
	t.Parallel()

	gate := entities.RequiredStatusCheck{Context: "default / gate", IntegrationID: entities.GitHubActionsAppID}

	t.Run("should send the gate pinned to GitHub Actions without the strict policy", func(t *testing.T) {
		t.Parallel()
		// given
		var captured []byte
		client := newCapturingClient(t, &captured, http.MethodPut, "/api/v3/repos/rios0rios0/example/rulesets/4242")
		repository := infra.NewGoGithubBranchProtectionsRepository(client)

		// when
		err := repository.UpdateRuleset(context.Background(), "rios0rios0", "example", 4242,
			commands.DesiredRuleset("main", []entities.RequiredStatusCheck{gate}, true))

		// then
		require.NoError(t, err)

		var body map[string]any
		require.NoError(t, json.Unmarshal(captured, &body))
		rules, ok := body["rules"].([]any)
		require.True(t, ok)

		rule := findRule(t, rules, "required_status_checks")
		params, ok := rule["parameters"].(map[string]any)
		require.True(t, ok, "required_status_checks rule must carry parameters")
		assert.Equal(t, []any{map[string]any{"context": "default / gate", "integration_id": float64(15368)}},
			params["required_status_checks"])
		assert.Equal(t, false, params["strict_required_status_checks_policy"])
		assert.Equal(t, false, params["do_not_enforce_on_create"])
		findRule(t, rules, "pull_request")
		findRule(t, rules, "non_fast_forward")
	})

	t.Run("should leave the rule out when there is no check to require", func(t *testing.T) {
		t.Parallel()
		// given — every ruleset before the shared pipelines run a gate keeps
		// the body it has today.
		var captured []byte
		client := newCapturingClient(t, &captured, http.MethodPost, "/api/v3/repos/rios0rios0/example/rulesets")
		repository := infra.NewGoGithubBranchProtectionsRepository(client)

		// when
		err := repository.CreateRuleset(
			context.Background(),
			"rios0rios0",
			"example",
			commands.DesiredRuleset("main", nil, true),
		)

		// then
		require.NoError(t, err)

		var body map[string]any
		require.NoError(t, json.Unmarshal(captured, &body))
		rules, ok := body["rules"].([]any)
		require.True(t, ok)
		assert.Len(t, rules, 2)
		for _, raw := range rules {
			rule, isMap := raw.(map[string]any)
			require.True(t, isMap)
			assert.NotEqual(t, "required_status_checks", rule["type"])
		}
	})

	t.Run("should read the required checks back off a real GitHub rule", func(t *testing.T) {
		t.Parallel()
		// given
		detail := strings.Replace(
			codeOwnerRulesetResponse(),
			`{"type": "non_fast_forward"}`,
			`{"type": "non_fast_forward"}, `+capturedRequiredStatusChecksRule,
			1,
		)
		repository := infra.NewGoGithubBranchProtectionsRepository(newRulesetDetailServer(t, detail))

		// when
		ruleset, err := repository.FindRulesetByName(
			context.Background(), "rios0rios0", "cliforge", entities.DesiredRulesetName)

		// then
		require.NoError(t, err)
		require.NotNil(t, ruleset)
		assert.Equal(t, []entities.RequiredStatusCheck{
			{Context: "default / go / tests > test:windows", IntegrationID: entities.GitHubActionsAppID},
		}, ruleset.RequiredStatusChecks)
		assert.False(t, ruleset.StrictStatusChecks)
		assert.True(t, ruleset.IsCompliant("main"), "the rest of the ruleset is untouched by the rule")
	})

	t.Run("should read a check without an app as any source and the strict policy as set", func(t *testing.T) {
		t.Parallel()
		// given
		rule := `{"type":"required_status_checks","parameters":{"required_status_checks":` +
			`[{"context":"default / gate"}],"strict_required_status_checks_policy":true}}`
		detail := strings.Replace(realRulesetResponse, `{"type": "non_fast_forward"}`,
			`{"type": "non_fast_forward"}, `+rule, 1)
		repository := infra.NewGoGithubBranchProtectionsRepository(newRulesetDetailServer(t, detail))

		// when
		ruleset, err := repository.FindRulesetByName(
			context.Background(), "rios0rios0", "example", entities.DesiredRulesetName)

		// then
		require.NoError(t, err)
		require.NotNil(t, ruleset)
		assert.Equal(t, []entities.RequiredStatusCheck{{Context: "default / gate"}}, ruleset.RequiredStatusChecks)
		assert.True(t, ruleset.StrictStatusChecks)
	})

	t.Run("should report no required checks when the ruleset has no such rule", func(t *testing.T) {
		t.Parallel()
		// given
		repository := infra.NewGoGithubBranchProtectionsRepository(newRulesetDetailServer(t, realRulesetResponse))

		// when
		ruleset, err := repository.FindRulesetByName(
			context.Background(), "rios0rios0", "config-automation", entities.DesiredRulesetName)

		// then
		require.NoError(t, err)
		require.NotNil(t, ruleset)
		assert.Nil(t, ruleset.RequiredStatusChecks)
	})
}

// newRulesetDetailServer answers both calls FindRulesetByName makes: the
// list, then the per-ruleset detail fetch.
func newRulesetDetailServer(t *testing.T, detail string) *github.Client {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/rulesets") {
			_, _ = w.Write([]byte(`[{"id":21524226,"name":"main-protection"}]`))
			return
		}
		_, _ = w.Write([]byte(detail))
	}))
	t.Cleanup(server.Close)

	client, err := github.NewClient(
		github.WithTransport(server.Client().Transport),
		github.WithEnterpriseURLs(server.URL, server.URL),
	)
	require.NoError(t, err)
	return client
}
