package entities_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
)

func TestClassifyCodeScan(t *testing.T) {
	t.Parallel()

	t.Run("should be missing when the tool uploaded no analysis", func(t *testing.T) {
		t.Parallel()
		// given
		var analyses []entities.CodeScanningAnalysis

		// when
		scan := entities.ClassifyCodeScan("CodeQL", analyses)

		// then
		assert.Equal(t, entities.RequiredCodeScan{Tool: "CodeQL", State: entities.CodeScanStateMissing}, scan)
	})

	t.Run("should be scanned when an analysis gave a result", func(t *testing.T) {
		t.Parallel()
		// given
		analyses := []entities.CodeScanningAnalysis{{Error: ""}}

		// when
		scan := entities.ClassifyCodeScan("CodeQL", analyses)

		// then
		assert.Equal(t, entities.RequiredCodeScan{Tool: "CodeQL", State: entities.CodeScanStateScanned}, scan)
	})

	t.Run("should be scanned when only the latest of several analyses failed", func(t *testing.T) {
		t.Parallel()
		// given — rios0rios0/pipelines on 2026-12-02: of the two languages of
		// one scan, one failed and the other gave a result.
		analyses := []entities.CodeScanningAnalysis{{Error: "Unknown Error"}, {Error: ""}}

		// when
		scan := entities.ClassifyCodeScan("CodeQL", analyses)

		// then
		assert.Equal(t, entities.RequiredCodeScan{Tool: "CodeQL", State: entities.CodeScanStateScanned}, scan)
	})

	t.Run("should be failed with the latest error when every analysis failed", func(t *testing.T) {
		t.Parallel()
		// given
		analyses := []entities.CodeScanningAnalysis{{Error: "Unknown Error"}, {Error: "an older error"}}

		// when
		scan := entities.ClassifyCodeScan("CodeQL", analyses)

		// then
		assert.Equal(t, entities.RequiredCodeScan{
			Tool: "CodeQL", State: entities.CodeScanStateFailed, Reason: "Unknown Error",
		}, scan)
	})
}
