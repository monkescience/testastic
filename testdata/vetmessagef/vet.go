package vetmessagef

import "github.com/monkescience/testastic"

// BadMessagef deliberately mismatches format verbs so go vet flags it.
func BadMessagef() testastic.MessageOption {
	return testastic.WithMessagef("expected %d items", "not-an-int")
}
