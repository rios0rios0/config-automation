package repositories

import (
	"context"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

// InMemoryCodeownersRepository answers FindByRepository with a CODEOWNERS
// state seeded per repo name (absent when unseeded) and records each
// lookup, so a test can tell which repositories the audit read.
type InMemoryCodeownersRepository struct {
	CodeownersByRepo map[string]entities.Codeowners
	Lookups          []string
	ErrorOnFind      error
}

// NewInMemoryCodeownersRepository builds the double.
func NewInMemoryCodeownersRepository() *InMemoryCodeownersRepository {
	return &InMemoryCodeownersRepository{CodeownersByRepo: map[string]entities.Codeowners{}}
}

// WithCodeowners seeds what GitHub reports about one repo's CODEOWNERS.
func (r *InMemoryCodeownersRepository) WithCodeowners(
	name string,
	codeowners entities.Codeowners,
) *InMemoryCodeownersRepository {
	r.CodeownersByRepo[name] = codeowners
	return r
}

func (r *InMemoryCodeownersRepository) FindByRepository(
	_ context.Context,
	_, name string,
) (entities.Codeowners, error) {
	r.Lookups = append(r.Lookups, name)
	if r.ErrorOnFind != nil {
		return entities.Codeowners{}, r.ErrorOnFind
	}
	return r.CodeownersByRepo[name], nil
}

// Ensure interface compliance.
var _ repositories.CodeownersRepository = (*InMemoryCodeownersRepository)(nil)
