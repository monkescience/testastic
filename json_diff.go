package testastic

import (
	"fmt"
	"strings"
)

// formatJSONDiffInline generates a git-style inline diff between expected and actual JSON.
func formatJSONDiffInline(diagnostic treeDiagnostic, opts diffFormatOptions) string {
	expJSON, err := marshalJSONPretty(diagnostic.expected)
	if err != nil {
		return fmt.Sprintf("error formatting expected: %v", err)
	}

	actJSON, err := marshalJSONPretty(diagnostic.actual)
	if err != nil {
		return fmt.Sprintf("error formatting actual: %v", err)
	}

	expLines := strings.Split(strings.TrimSuffix(string(expJSON), "\n"), "\n")
	actLines := strings.Split(strings.TrimSuffix(string(actJSON), "\n"), "\n")

	return formatDiffLines(expLines, actLines, opts)
}
