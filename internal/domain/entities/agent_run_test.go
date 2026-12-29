package entities_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
)

func TestAgentTools(t *testing.T) {
	t.Parallel()

	t.Run("should keep the audit read-only", func(t *testing.T) {
		t.Parallel()
		// given / when / then
		assert.Equal(t, "Read,Grep,Glob", entities.AuditTools())
	})

	t.Run("should give the refresh the editing tools and no shell", func(t *testing.T) {
		t.Parallel()
		// given / when / then
		assert.Equal(t, "Read,Grep,Glob,Edit,Write", entities.RefreshTools())
	})

	t.Run("should allow the scope's exact grants and nothing else", func(t *testing.T) {
		t.Parallel()
		// given
		scope := entities.RefreshScope{AllowedTools: []string{"Read", "Grep", "Glob", "Edit(/README.md)"}}

		// when / then
		assert.Equal(t, "Read,Grep,Glob,Edit(/README.md)", entities.RefreshAllowedTools(scope))
	})
}
