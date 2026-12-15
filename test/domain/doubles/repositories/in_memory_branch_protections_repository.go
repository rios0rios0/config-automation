package repositories

import (
	"context"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

// InMemoryBranchProtectionsRepository records protection and ruleset
// mutations so tests can assert the command invoked the right
// endpoints. FindProtectionByBranch and FindRulesetByName return
// seeded snapshots keyed by repo name.
type InMemoryBranchProtectionsRepository struct {
	ProtectionByName map[string]entities.BranchProtection
	RulesetsByName   map[string]*entities.Ruleset

	ProtectionSaves   []entities.Repository
	SignaturesEnabled []string
	RulesetsCreated   []string
	RulesetsUpdated   []string

	// The branch each call named, in call order, so a test can tell the
	// default branch from a hardcoded `main`.
	ProtectionLookups []string
	ProtectedBranches []string
	SignedBranches    []string
	// SavedRulesets holds every body passed to CreateRuleset or
	// UpdateRuleset, in call order.
	SavedRulesets []entities.Ruleset

	ErrorOnFindProtection error
	ErrorOnSaveProtection error
	ErrorOnSignatures     error
	ErrorOnFindRuleset    error
	ErrorOnCreateRuleset  error
	ErrorOnUpdateRuleset  error
}

// NewInMemoryBranchProtectionsRepository builds the double.
func NewInMemoryBranchProtectionsRepository() *InMemoryBranchProtectionsRepository {
	return &InMemoryBranchProtectionsRepository{
		ProtectionByName: map[string]entities.BranchProtection{},
		RulesetsByName:   map[string]*entities.Ruleset{},
	}
}

// WithProtection seeds the classic branch-protection state for one repo.
func (r *InMemoryBranchProtectionsRepository) WithProtection(
	name string,
	protection entities.BranchProtection,
) *InMemoryBranchProtectionsRepository {
	r.ProtectionByName[name] = protection
	return r
}

// WithRuleset seeds the ruleset snapshot for one repo.
func (r *InMemoryBranchProtectionsRepository) WithRuleset(
	name string,
	ruleset *entities.Ruleset,
) *InMemoryBranchProtectionsRepository {
	r.RulesetsByName[name] = ruleset
	return r
}

func (r *InMemoryBranchProtectionsRepository) FindProtectionByBranch(
	_ context.Context,
	_, name, branch string,
) (entities.BranchProtection, error) {
	r.ProtectionLookups = append(r.ProtectionLookups, branch)
	if r.ErrorOnFindProtection != nil {
		return entities.BranchProtection{}, r.ErrorOnFindProtection
	}
	return r.ProtectionByName[name], nil
}

func (r *InMemoryBranchProtectionsRepository) SaveProtection(
	_ context.Context,
	_, name, branch string,
	_ entities.BranchProtection,
) error {
	if r.ErrorOnSaveProtection != nil {
		return r.ErrorOnSaveProtection
	}
	r.ProtectionSaves = append(r.ProtectionSaves, entities.Repository{Name: name})
	r.ProtectedBranches = append(r.ProtectedBranches, branch)
	return nil
}

func (r *InMemoryBranchProtectionsRepository) EnableRequiredSignatures(
	_ context.Context,
	_, name, branch string,
) error {
	if r.ErrorOnSignatures != nil {
		return r.ErrorOnSignatures
	}
	r.SignaturesEnabled = append(r.SignaturesEnabled, name)
	r.SignedBranches = append(r.SignedBranches, branch)
	return nil
}

func (r *InMemoryBranchProtectionsRepository) FindRulesetByName(
	_ context.Context,
	_, name, _ string,
) (*entities.Ruleset, error) {
	if r.ErrorOnFindRuleset != nil {
		return nil, r.ErrorOnFindRuleset
	}
	return r.RulesetsByName[name], nil
}

func (r *InMemoryBranchProtectionsRepository) CreateRuleset(
	_ context.Context,
	_, name string,
	ruleset entities.Ruleset,
) error {
	if r.ErrorOnCreateRuleset != nil {
		return r.ErrorOnCreateRuleset
	}
	r.RulesetsCreated = append(r.RulesetsCreated, name)
	r.SavedRulesets = append(r.SavedRulesets, ruleset)
	return nil
}

func (r *InMemoryBranchProtectionsRepository) UpdateRuleset(
	_ context.Context,
	_, name string,
	_ int64,
	ruleset entities.Ruleset,
) error {
	if r.ErrorOnUpdateRuleset != nil {
		return r.ErrorOnUpdateRuleset
	}
	r.RulesetsUpdated = append(r.RulesetsUpdated, name)
	r.SavedRulesets = append(r.SavedRulesets, ruleset)
	return nil
}

// Ensure interface compliance.
var _ repositories.BranchProtectionsRepository = (*InMemoryBranchProtectionsRepository)(nil)
