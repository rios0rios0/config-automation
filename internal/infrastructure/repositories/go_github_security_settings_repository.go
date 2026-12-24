package repositories

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/go-github/v94/github"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

// GoGithubSecuritySettingsRepository implements
// repositories.SecuritySettingsRepository by wrapping go-github.
//
// A nil DependabotAlerts pointer means "unknown" (API failure or
// permission denial) — the compliance policy distinguishes unknown
// from disabled, so we preserve the tri-state semantics of the
// Python original.
type GoGithubSecuritySettingsRepository struct {
	client *github.Client
}

// NewGoGithubSecuritySettingsRepository is the constructor the composition root calls.
func NewGoGithubSecuritySettingsRepository(client *github.Client) *GoGithubSecuritySettingsRepository {
	return &GoGithubSecuritySettingsRepository{client: client}
}

var _ repositories.SecuritySettingsRepository = (*GoGithubSecuritySettingsRepository)(nil)

// FindByRepositoryName builds the full SecuritySettings for a repo:
// secret scanning + push protection from the detail payload, Dependabot
// alerts and automated security fixes from their endpoints, the
// repository-level GitHub Actions switch from the permissions endpoint,
// and immutable releases from their own endpoint.
func (r GoGithubSecuritySettingsRepository) FindByRepositoryName(
	ctx context.Context,
	repo entities.Repository,
) (entities.SecuritySettings, error) {
	detail, _, err := r.client.Repositories.Get(ctx, repo.Owner, repo.Name)
	if err != nil {
		return entities.SecuritySettings{}, err
	}

	settings := entities.SecuritySettings{}
	if detail != nil && detail.SecurityAndAnalysis != nil {
		if detail.SecurityAndAnalysis.SecretScanning != nil && detail.SecurityAndAnalysis.SecretScanning.Status != nil {
			settings.SecretScanning = *detail.SecurityAndAnalysis.SecretScanning.Status
		}
		if detail.SecurityAndAnalysis.SecretScanningPushProtection != nil &&
			detail.SecurityAndAnalysis.SecretScanningPushProtection.Status != nil {
			settings.PushProtection = *detail.SecurityAndAnalysis.SecretScanningPushProtection.Status
		}
	}

	alerts, alertsErr := r.findVulnerabilityAlerts(ctx, repo.Owner, repo.Name)
	if alertsErr == nil {
		settings.DependabotAlerts = &alerts
	}

	fixes, fixesErr := r.findAutomatedSecurityFixes(ctx, repo.Owner, repo.Name)
	if fixesErr != nil {
		settings.DependabotUpdates = false
	} else {
		settings.DependabotUpdates = fixes
	}

	actions, actionsErr := r.findActionsEnabled(ctx, repo.Owner, repo.Name)
	if actionsErr == nil {
		settings.ActionsEnabled = &actions
	}

	immutable, immutableErr := r.findImmutableReleases(ctx, repo.Owner, repo.Name)
	if immutableErr == nil {
		settings.ImmutableReleases = &immutable
	}

	return settings, nil
}

// EnableVulnerabilityAlerts turns on Dependabot alerts.
func (r GoGithubSecuritySettingsRepository) EnableVulnerabilityAlerts(ctx context.Context, owner, name string) error {
	_, err := r.client.Repositories.EnableVulnerabilityAlerts(ctx, owner, name)
	return err
}

// EnableAutomatedSecurityFixes turns on automated security fixes.
func (r GoGithubSecuritySettingsRepository) EnableAutomatedSecurityFixes(
	ctx context.Context,
	owner, name string,
) error {
	_, err := r.client.Repositories.EnableAutomatedSecurityFixes(ctx, owner, name)
	return err
}

// EnableSecretScanning flips secret_scanning and push_protection on via
// PATCH /repos/{owner}/{name}.
func (r GoGithubSecuritySettingsRepository) EnableSecretScanning(ctx context.Context, owner, name string) error {
	enabled := "enabled"
	patch := github.UpdateRepositoryRequest{
		SecurityAndAnalysis: &github.SecurityAndAnalysis{
			SecretScanning:               &github.SecretScanning{Status: &enabled},
			SecretScanningPushProtection: &github.SecretScanningPushProtection{Status: &enabled},
		},
	}
	_, _, err := r.client.Repositories.Update(ctx, owner, name, patch)
	return err
}

// DisableActions turns the repository-level GitHub Actions switch off.
// Only `enabled` is sent: the same endpoint also carries the
// allowed-actions policy, which a fork keeps untouched.
func (r GoGithubSecuritySettingsRepository) DisableActions(ctx context.Context, owner, name string) error {
	_, _, err := r.client.Repositories.UpdateActionsPermissions(ctx, owner, name, github.ActionsPermissionsRepository{
		Enabled: false,
	})
	return err
}

// EnableImmutableReleases turns immutable releases on.
func (r GoGithubSecuritySettingsRepository) EnableImmutableReleases(ctx context.Context, owner, name string) error {
	_, err := r.client.Repositories.EnableImmutableReleases(ctx, owner, name)
	return err
}

// findVulnerabilityAlerts distinguishes enabled (204) from disabled
// (404). Any other response is surfaced as an error so the caller can
// treat DependabotAlerts as nil (unknown).
func (r GoGithubSecuritySettingsRepository) findVulnerabilityAlerts(
	ctx context.Context,
	owner, name string,
) (bool, error) {
	enabled, resp, err := r.client.Repositories.GetVulnerabilityAlerts(ctx, owner, name)
	if err != nil {
		var ghErr *github.ErrorResponse
		if errors.As(err, &ghErr) && ghErr.Response != nil && ghErr.Response.StatusCode == http.StatusNotFound {
			return false, nil
		}
		return false, err
	}
	if resp != nil && resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	return enabled, nil
}

// findAutomatedSecurityFixes reads the boolean via the dedicated
// endpoint.
func (r GoGithubSecuritySettingsRepository) findAutomatedSecurityFixes(
	ctx context.Context,
	owner, name string,
) (bool, error) {
	fixes, _, err := r.client.Repositories.GetAutomatedSecurityFixes(ctx, owner, name)
	if err != nil {
		return false, err
	}
	if fixes == nil || fixes.Enabled == nil {
		return false, nil
	}
	return *fixes.Enabled, nil
}

// actionsSwitch is the one field of the Actions permissions payload that
// findActionsEnabled reads. go-github types `enabled` as a plain bool, so
// its own GetActionsPermissions reads a payload without the field as
// "disabled"; the pointer here keeps that case apart.
type actionsSwitch struct {
	Enabled *bool `json:"enabled"`
}

// findActionsEnabled reads the repository-level GitHub Actions switch.
// Any failure — including a payload without the field — is surfaced as
// an error so the caller leaves ActionsEnabled nil (unknown) rather than
// recording a state it never saw. It sends the same request as
// GetActionsPermissions, decoded into actionsSwitch instead.
func (r GoGithubSecuritySettingsRepository) findActionsEnabled(
	ctx context.Context,
	owner, name string,
) (bool, error) {
	path := fmt.Sprintf("repos/%v/%v/actions/permissions", owner, name)
	req, err := r.client.NewRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return false, err
	}
	var permissions actionsSwitch
	if _, err = r.client.Do(req, &permissions); err != nil {
		return false, err
	}
	if permissions.Enabled == nil {
		return false, errors.New("actions permissions payload has no enabled field")
	}
	return *permissions.Enabled, nil
}

// findImmutableReleases reads the immutable releases setting. GitHub
// answers 200 with `enabled` either way; the 404 its documentation gives
// for "not enabled" reads as off too. Any other failure — or a 200
// without the field — is surfaced as an error so the caller leaves
// ImmutableReleases nil (unknown) rather than recording a state it never
// saw. The read needs `Administration: read`, which the audit tokens hold.
func (r GoGithubSecuritySettingsRepository) findImmutableReleases(
	ctx context.Context,
	owner, name string,
) (bool, error) {
	status, _, err := r.client.Repositories.AreImmutableReleasesEnabled(ctx, owner, name)
	if err != nil {
		if isStatusCode(err, http.StatusNotFound) {
			return false, nil
		}
		return false, err
	}
	if status == nil || status.Enabled == nil {
		return false, errors.New("immutable releases payload has no enabled field")
	}
	return *status.Enabled, nil
}
