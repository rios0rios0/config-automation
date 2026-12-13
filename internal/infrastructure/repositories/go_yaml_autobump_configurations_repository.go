package repositories

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

// GoYamlAutobumpConfigurationsRepository implements
// repositories.AutobumpConfigurationsRepository with `go.yaml.in/yaml`,
// decoding only the key the refresh reads.
type GoYamlAutobumpConfigurationsRepository struct{}

// NewGoYamlAutobumpConfigurationsRepository returns the YAML adapter.
func NewGoYamlAutobumpConfigurationsRepository() *GoYamlAutobumpConfigurationsRepository {
	return &GoYamlAutobumpConfigurationsRepository{}
}

var _ repositories.AutobumpConfigurationsRepository = (*GoYamlAutobumpConfigurationsRepository)(nil)

// FindChangelogPath implements repositories.AutobumpConfigurationsRepository.
func (GoYamlAutobumpConfigurationsRepository) FindChangelogPath(content []byte) (string, error) {
	var configuration struct {
		ChangelogPath string `yaml:"changelog_path"`
	}
	if err := yaml.Unmarshal(content, &configuration); err != nil {
		return "", fmt.Errorf("parsing the AutoBump configuration: %w", err)
	}
	return strings.TrimSpace(configuration.ChangelogPath), nil
}
