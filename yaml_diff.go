package testastic

import (
	"fmt"
	"strings"
)

// formatYAMLDiffInline generates a git-style inline diff between expected and actual YAML.
func formatYAMLDiffInline(expected, actual yamlDocuments, opts diffFormatOptions) string {
	expYAML, err := renderYAMLDocuments(expected)
	if err != nil {
		return fmt.Sprintf("error formatting expected: %v", err)
	}

	actYAML, err := renderYAMLDocuments(actual)
	if err != nil {
		return fmt.Sprintf("error formatting actual: %v", err)
	}

	expLines := strings.Split(strings.TrimSuffix(expYAML, "\n"), "\n")
	actLines := strings.Split(strings.TrimSuffix(actYAML, "\n"), "\n")

	return formatDiffLines(expLines, actLines, opts)
}
