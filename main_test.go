package testastic_test

import (
	"os"
	"testing"

	"github.com/monkescience/testastic"
)

const testCLIPathEnv = "TESTASTIC_TEST_CLI_PATH"

var testCLI *testastic.Binary

func TestMain(m *testing.M) {
	if path := os.Getenv(testCLIPathEnv); path != "" {
		testCLI = testastic.NewBinary(path)

		os.Exit(m.Run())
	}

	testCLI = testastic.BuildBinaryMain(m, "./testdata/testcli")
	code := m.Run()

	testCLI.Cleanup()
	os.Exit(code)
}
