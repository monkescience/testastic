package testastic

import (
	"testing"
	"time"
)

func TestNewRunCommand_WaitDelay(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		opts     []RunOption
		expected time.Duration
	}{
		{
			name:     "caps default timeout at max wait delay",
			expected: 5 * time.Second,
		},
		{
			name:     "caps long custom timeout at max wait delay",
			opts:     []RunOption{WithRunTimeout(2 * time.Minute)},
			expected: 5 * time.Second,
		},
		{
			name:     "caps zero timeout fallback at max wait delay",
			opts:     []RunOption{WithRunTimeout(0)},
			expected: 5 * time.Second,
		},
		{
			name:     "preserves timeout equal to max wait delay",
			opts:     []RunOption{WithRunTimeout(5 * time.Second)},
			expected: 5 * time.Second,
		},
		{
			name:     "preserves short timeout below max wait delay",
			opts:     []RunOption{WithRunTimeout(200 * time.Millisecond)},
			expected: 200 * time.Millisecond,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// given: a binary and run configuration with the target timeout options
			binary := NewBinary("test-binary")
			cfg := newRunConfig(binary, tc.opts)

			// when: building the exec command for Binary.RunWithOptions
			cmd := newRunCommand(t.Context(), binary.path, []string{"arg"}, cfg, &capturedOutput{}, &capturedOutput{}, "")

			// then: cmd.WaitDelay is bounded by the short post-cancel grace window
			Equal(t, tc.expected, cmd.WaitDelay)
		})
	}
}
