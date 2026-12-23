package repositories

import (
	"context"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

// AnalysisLookup is one FindAllAnalysesByTool call, as the command made it.
type AnalysisLookup struct {
	Name   string
	Branch string
	Tool   string
}

// InMemoryCodeScanningRepository answers both reads from the tools and the
// analyses seeded per repo name: an unseeded repo requires no tool, and an
// unseeded tool uploaded nothing. It records every call, so a test can tell
// which repositories the audit read the rules of, and where it went on to
// read analyses.
type InMemoryCodeScanningRepository struct {
	ToolsByRepo    map[string][]string
	AnalysesByRepo map[string]map[string][]entities.CodeScanningAnalysis

	// RuleLookups holds the repo name of every rules read, in call order, and
	// RuleBranches the branch each one named.
	RuleLookups  []string
	RuleBranches []string
	// AnalysisLookups holds every analyses read, in call order.
	AnalysisLookups []AnalysisLookup

	ErrorOnFindTools error
	// ErrorsOnFindAnalyses fails the analyses read of the tools it names.
	ErrorsOnFindAnalyses map[string]error
}

// NewInMemoryCodeScanningRepository builds the double.
func NewInMemoryCodeScanningRepository() *InMemoryCodeScanningRepository {
	return &InMemoryCodeScanningRepository{
		ToolsByRepo:          map[string][]string{},
		AnalysesByRepo:       map[string]map[string][]entities.CodeScanningAnalysis{},
		ErrorsOnFindAnalyses: map[string]error{},
	}
}

// WithRequiredTools seeds the tools the rules of one repo's branch require.
func (r *InMemoryCodeScanningRepository) WithRequiredTools(
	name string,
	tools ...string,
) *InMemoryCodeScanningRepository {
	r.ToolsByRepo[name] = tools
	return r
}

// WithAnalyses seeds what one tool uploaded for one repo's branch, latest
// first: one analysis per error given, "" for one that gave a result.
func (r *InMemoryCodeScanningRepository) WithAnalyses(
	name, tool string,
	errorsByAnalysis ...string,
) *InMemoryCodeScanningRepository {
	if r.AnalysesByRepo[name] == nil {
		r.AnalysesByRepo[name] = map[string][]entities.CodeScanningAnalysis{}
	}
	for _, message := range errorsByAnalysis {
		r.AnalysesByRepo[name][tool] = append(
			r.AnalysesByRepo[name][tool],
			entities.CodeScanningAnalysis{Error: message},
		)
	}
	return r
}

func (r *InMemoryCodeScanningRepository) FindAllRequiredTools(
	_ context.Context,
	_, name, branch string,
) ([]string, error) {
	r.RuleLookups = append(r.RuleLookups, name)
	r.RuleBranches = append(r.RuleBranches, branch)
	if r.ErrorOnFindTools != nil {
		return nil, r.ErrorOnFindTools
	}
	return append([]string{}, r.ToolsByRepo[name]...), nil
}

func (r *InMemoryCodeScanningRepository) FindAllAnalysesByTool(
	_ context.Context,
	_, name, branch, tool string,
) ([]entities.CodeScanningAnalysis, error) {
	r.AnalysisLookups = append(r.AnalysisLookups, AnalysisLookup{Name: name, Branch: branch, Tool: tool})
	if err := r.ErrorsOnFindAnalyses[tool]; err != nil {
		return nil, err
	}
	return append([]entities.CodeScanningAnalysis{}, r.AnalysesByRepo[name][tool]...), nil
}

// Ensure interface compliance.
var _ repositories.CodeScanningRepository = (*InMemoryCodeScanningRepository)(nil)
