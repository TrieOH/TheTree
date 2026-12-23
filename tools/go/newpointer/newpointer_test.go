package newpointer_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"tools/newpointer"
)

func TestAnalyzer(t *testing.T) {
	analysistest.RunWithSuggestedFixes(t, analysistest.TestData(), newpointer.Analyzer, "a")
}
