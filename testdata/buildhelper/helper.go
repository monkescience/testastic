package buildhelper

import (
	"testing"

	"github.com/monkescience/testastic"
)

// Build wraps [testastic.BuildBinary] from a separate helper package.
func Build(tb testing.TB, importPath string, opts ...testastic.BuildOption) *testastic.Binary {
	tb.Helper()

	return testastic.BuildBinary(tb, importPath, opts...)
}

// NewBinary wraps [testastic.NewBinary] from a separate helper package.
func NewBinary(binaryPath string) *testastic.Binary {
	return testastic.NewBinary(binaryPath)
}
