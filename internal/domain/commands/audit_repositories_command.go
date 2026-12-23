package commands

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

// AuditRepositoriesCommand runs phase 1: walks every repo for a given
// owner and produces an AuditResult per repo. Read-only.
type AuditRepositoriesCommand struct {
	reposRepo            repositories.Repository
	securityRepo         repositories.SecuritySettingsRepository
	branchProtectionRepo repositories.BranchProtectionsRepository
	checkRunsRepo        repositories.CheckRunsRepository
	codeownersRepo       repositories.CodeownersRepository
	codeScanningRepo     repositories.CodeScanningRepository
}

// NewAuditRepositoriesCommand is the constructor the composition root calls.
func NewAuditRepositoriesCommand(
	reposRepo repositories.Repository,
	securityRepo repositories.SecuritySettingsRepository,
	branchProtectionRepo repositories.BranchProtectionsRepository,
	checkRunsRepo repositories.CheckRunsRepository,
	codeownersRepo repositories.CodeownersRepository,
	codeScanningRepo repositories.CodeScanningRepository,
) *AuditRepositoriesCommand {
	return &AuditRepositoriesCommand{
		reposRepo:            reposRepo,
		securityRepo:         securityRepo,
		branchProtectionRepo: branchProtectionRepo,
		checkRunsRepo:        checkRunsRepo,
		codeownersRepo:       codeownersRepo,
		codeScanningRepo:     codeScanningRepo,
	}
}

// AuditRepositoriesInput narrows the audit to one repo when RepoFilter
// is set. Owner is required.
type AuditRepositoriesInput struct {
	Owner      string
	RepoFilter string
}

// AuditRepositoriesListeners covers the three outcomes the CLI cares
// about. OnProgress is optional; it fires after every repo so the
// terminal can show "auditing N/M" style progress.
type AuditRepositoriesListeners struct {
	OnProgress func(index, total int, name string)
	OnSuccess  func(audits []entities.AuditResult)
	OnError    func(err error)
}

// Execute performs the audit and calls OnSuccess with every audit
// result (compliant or not). It does not exit on non-compliance; the
// CLI layer decides based on --fail-on-noncompliant.
func (c AuditRepositoriesCommand) Execute(
	ctx context.Context,
	input AuditRepositoriesInput,
	listeners AuditRepositoriesListeners,
) {
	authenticated, err := c.reposRepo.FindAuthenticatedLogin(ctx)
	if err != nil {
		listeners.OnError(fmt.Errorf("finding authenticated login: %w", err))
		return
	}

	kind, err := c.reposRepo.FindOwnerKind(ctx, input.Owner)
	if err != nil {
		listeners.OnError(fmt.Errorf("finding owner kind for %s: %w", input.Owner, err))
		return
	}

	repos, err := c.reposRepo.FindAllByOwner(ctx, input.Owner, isOwnLogin(authenticated, input.Owner), kind)
	if err != nil {
		listeners.OnError(fmt.Errorf("listing repos for %s: %w", input.Owner, err))
		return
	}

	if input.RepoFilter != "" {
		filtered := make([]entities.Repository, 0, 1)
		for _, r := range repos {
			if r.Name == input.RepoFilter {
				filtered = append(filtered, r)
				break
			}
		}
		repos = filtered
	}

	audits := make([]entities.AuditResult, 0, len(repos))
	for index, repo := range repos {
		if listeners.OnProgress != nil {
			listeners.OnProgress(index, len(repos), repo.Name)
		}
		audits = append(audits, c.auditOne(ctx, input.Owner, repo))
	}

	listeners.OnSuccess(audits)
}

func (c AuditRepositoriesCommand) auditOne(
	ctx context.Context,
	owner string,
	repo entities.Repository,
) entities.AuditResult {
	// Always refetch individual details since the list endpoint omits
	// security_and_analysis and secret-scanning fields.
	detailed, err := c.reposRepo.FindByName(ctx, owner, repo.Name)
	if err != nil {
		return entities.AuditResult{Repository: repo, AuditError: err.Error()}
	}

	security, err := c.securityRepo.FindByRepositoryName(ctx, detailed)
	if err != nil {
		return entities.AuditResult{Repository: detailed, AuditError: fmt.Sprintf("security: %s", err.Error())}
	}

	// The default branch, not a literal `main`: a fork without `main`
	// would otherwise read as unprotected forever, and phase 4 would PUT
	// protection on a branch that does not exist.
	protection, err := c.branchProtectionRepo.FindProtectionByBranch(
		ctx,
		owner,
		detailed.Name,
		detailed.ProtectedBranch(),
	)
	if err != nil {
		return entities.AuditResult{
			Repository: detailed,
			Security:   security,
			AuditError: fmt.Sprintf("protection: %s", err.Error()),
		}
	}

	ruleset, err := c.branchProtectionRepo.FindRulesetByName(ctx, owner, detailed.Name, entities.DesiredRulesetName)
	if err != nil && !errors.Is(err, repositories.ErrRulesetNotFound) {
		return entities.AuditResult{
			Repository:       detailed,
			Security:         security,
			BranchProtection: protection,
			AuditError:       fmt.Sprintf("ruleset: %s", err.Error()),
		}
	}

	audit := entities.AuditResult{
		Repository:       detailed,
		Security:         security,
		BranchProtection: protection,
		Ruleset:          ruleset,
	}
	c.findGateChecks(ctx, owner, &audit)
	c.findCodeowners(ctx, owner, &audit)
	c.findCodeScans(ctx, owner, &audit)
	return audit
}

// findCodeowners reads the CODEOWNERS file GitHub sees, only where the
// audit covers it (AuditResult.CoversCodeowners). A failed read is
// recorded in CodeownersError, which the audit reports as
// `codeowners=unknown`, never as an AuditError that would make phases 2-4
// skip the repository.
func (c AuditRepositoriesCommand) findCodeowners(ctx context.Context, owner string, audit *entities.AuditResult) {
	if !audit.CoversCodeowners() {
		return
	}
	codeowners, err := c.codeownersRepo.FindByRepository(ctx, owner, audit.Repository.Name)
	if err != nil {
		audit.CodeownersError = err.Error()
		return
	}
	audit.Codeowners = &codeowners
}

// findCodeScans reads which code scanning tools the rules in force on the
// default branch require, only where the audit covers it
// (AuditResult.CoversCodeScanning), and then what each of them left there, so
// a repository without such a rule costs no analysis read. A failed read is
// recorded, in CodeScansError for the rules and as a
// CodeScanStateUnreadable tool for its analyses, never as an AuditError: a
// token without the permission fails it on every repository, and phases 2-4
// would then skip them all. One tool that cannot be read does not keep the
// others from being read.
func (c AuditRepositoriesCommand) findCodeScans(ctx context.Context, owner string, audit *entities.AuditResult) {
	if !audit.CoversCodeScanning() {
		return
	}
	name, branch := audit.Repository.Name, audit.Repository.ProtectedBranch()
	tools, err := c.codeScanningRepo.FindAllRequiredTools(ctx, owner, name, branch)
	if err != nil {
		audit.CodeScansError = err.Error()
		return
	}
	audit.CodeScans = make([]entities.RequiredCodeScan, 0, len(tools))
	for _, tool := range tools {
		analyses, findErr := c.codeScanningRepo.FindAllAnalysesByTool(ctx, owner, name, branch, tool)
		if findErr != nil {
			audit.CodeScans = append(audit.CodeScans, entities.RequiredCodeScan{
				Tool: tool, State: entities.CodeScanStateUnreadable, Reason: findErr.Error(),
			})
			continue
		}
		audit.CodeScans = append(audit.CodeScans, entities.ClassifyCodeScan(tool, analyses))
	}
}

// findGateChecks reads the CI gate checks the ruleset must require, only
// where the rule covers the repository (AuditResult.CoversCIGate). It
// looks through the last DesiredGateScanSize merges into the protected
// branch, latest first, keeps those whose head commit carries at least one
// gate check from GitHub Actions — a merge without any predates the
// shared pipelines' gate or ran no CI, and says nothing about which gate
// to require — and intersects the gates of the first
// DesiredGateSampleSize of them (SplitGateChecks). It stops reading once
// it has them. A failed read is recorded in GateChecksError, never as an
// AuditError: that would make phases 2-4 skip the repository over a read
// that only refines one rule, and phase 4 then carries the ruleset's
// current checks forward instead.
func (c AuditRepositoriesCommand) findGateChecks(ctx context.Context, owner string, audit *entities.AuditResult) {
	if !audit.CoversCIGate() {
		return
	}
	name := audit.Repository.Name
	merged, err := c.checkRunsRepo.FindAllMergedPullRequests(
		ctx, owner, name, audit.Repository.ProtectedBranch(), entities.DesiredGateScanSize)
	if err != nil {
		audit.GateChecksError = err.Error()
		return
	}
	gated := make([]entities.MergedPullRequestChecks, 0, entities.DesiredGateSampleSize)
	read := 0
	for _, pullRequest := range merged {
		if len(gated) == entities.DesiredGateSampleSize {
			break
		}
		read++
		names, findErr := c.checkRunsRepo.FindAllByCommit(
			ctx,
			owner,
			name,
			pullRequest.HeadSHA,
			entities.GitHubActionsAppID,
		)
		if findErr != nil {
			audit.GateChecksError = fmt.Sprintf("reading the check runs of pull request #%d: %s",
				pullRequest.Number, findErr.Error())
			return
		}
		if !slices.ContainsFunc(names, entities.IsGateCheck) {
			continue
		}
		gated = append(gated, entities.MergedPullRequestChecks{Number: pullRequest.Number, CheckRuns: names})
	}
	audit.GateChecks, audit.PartialGateChecks = entities.SplitGateChecks(gated)
	audit.GatePullRequests = len(gated)
	audit.MergedPullRequests = read
}
