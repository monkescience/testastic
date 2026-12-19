//nolint:testpackage // Internal tests for unexported functions.
package testastic

import (
	"os"
	"testing"
)

func clearColorEnv(t *testing.T) {
	t.Helper()

	for _, key := range []string{"NO_COLOR", "FORCE_COLOR", "CI", "TERM"} {
		t.Setenv(key, "")
	}
}

func TestDetectColors(t *testing.T) {
	tests := []struct {
		name     string
		env      map[string]string
		terminal bool
		want     bool
	}{
		{
			name:     "NO_COLOR=1 disables colors",
			env:      map[string]string{"NO_COLOR": "1"},
			terminal: true,
			want:     false,
		},
		{
			name:     "NO_COLOR=0 disables colors per no-color.org",
			env:      map[string]string{"NO_COLOR": "0"},
			terminal: true,
			want:     false,
		},
		{
			name:     "NO_COLOR=false disables colors per no-color.org",
			env:      map[string]string{"NO_COLOR": "false"},
			terminal: true,
			want:     false,
		},
		{
			name:     "NO_COLOR overrides FORCE_COLOR",
			env:      map[string]string{"NO_COLOR": "1", "FORCE_COLOR": "1"},
			terminal: true,
			want:     false,
		},
		{
			name:     "FORCE_COLOR=1 enables colors without TTY",
			env:      map[string]string{"FORCE_COLOR": "1"},
			terminal: false,
			want:     true,
		},
		{
			name:     "FORCE_COLOR=true enables colors without TTY",
			env:      map[string]string{"FORCE_COLOR": "true"},
			terminal: false,
			want:     true,
		},
		{
			name:     "FORCE_COLOR=1 overrides CI and TERM=dumb",
			env:      map[string]string{"FORCE_COLOR": "1", "CI": "true", "TERM": "dumb"},
			terminal: false,
			want:     true,
		},
		{
			name:     "FORCE_COLOR=0 does not force colors on",
			env:      map[string]string{"FORCE_COLOR": "0"},
			terminal: false,
			want:     false,
		},
		{
			name:     "FORCE_COLOR=false does not force colors on",
			env:      map[string]string{"FORCE_COLOR": "false"},
			terminal: false,
			want:     false,
		},
		{
			name:     "FORCE_COLOR=FALSE does not force colors on",
			env:      map[string]string{"FORCE_COLOR": "FALSE"},
			terminal: false,
			want:     false,
		},
		{
			name:     "FORCE_COLOR=0 falls through to CI",
			env:      map[string]string{"FORCE_COLOR": "0", "CI": "true"},
			terminal: true,
			want:     false,
		},
		{
			name:     "FORCE_COLOR=0 falls through to stdout TTY",
			env:      map[string]string{"FORCE_COLOR": "0"},
			terminal: true,
			want:     true,
		},
		{
			name:     "CI=true disables colors even on a TTY",
			env:      map[string]string{"CI": "true"},
			terminal: true,
			want:     false,
		},
		{
			name:     "CI=1 disables colors even on a TTY",
			env:      map[string]string{"CI": "1"},
			terminal: true,
			want:     false,
		},
		{
			name:     "CI=0 does not disable colors on a TTY",
			env:      map[string]string{"CI": "0"},
			terminal: true,
			want:     true,
		},
		{
			name:     "CI=false does not disable colors on a TTY",
			env:      map[string]string{"CI": "false"},
			terminal: true,
			want:     true,
		},
		{
			name:     "CI=FALSE does not disable colors on a TTY",
			env:      map[string]string{"CI": "FALSE"},
			terminal: true,
			want:     true,
		},
		{
			name:     "CI=0 still respects non-TTY stdout",
			env:      map[string]string{"CI": "0"},
			terminal: false,
			want:     false,
		},
		{
			name:     "TERM=dumb disables colors even on a TTY",
			env:      map[string]string{"TERM": "dumb"},
			terminal: true,
			want:     false,
		},
		{
			name:     "TTY fallback enables colors when stdout is a terminal",
			terminal: true,
			want:     true,
		},
		{
			name:     "TTY fallback disables colors when stdout is not a terminal",
			terminal: false,
			want:     false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// given: color environment variables and stdout terminal state are configured
			clearColorEnv(t)

			for key, val := range tc.env {
				t.Setenv(key, val)
			}

			// when: detecting whether colors should be enabled
			got := detectColorsWith(func() bool { return tc.terminal })

			// then: detection matches the expected precedence and falsy handling
			Equal(t, tc.want, got)
		})
	}

	t.Run("TTY fallback checks os.Stdout", func(t *testing.T) {
		// given: color environment variables are cleared and os.Stdout is redirected to a non-TTY pipe
		clearColorEnv(t)

		r, w, err := os.Pipe()
		RequireNoError(t, err)

		t.Cleanup(func() {
			_ = r.Close()
			_ = w.Close()
		})

		origStdout := os.Stdout
		os.Stdout = w

		defer func() {
			os.Stdout = origStdout
		}()

		// when: resolving the stdout descriptor and detecting colors live
		fd, ok := stdoutFD()
		got := detectColors()

		// then: stdoutFD inspects os.Stdout rather than os.Stderr and disables color for the pipe
		RequireTrue(t, ok)
		Equal(t, int(w.Fd()), fd)
		NotEqual(t, int(os.Stderr.Fd()), fd)
		False(t, got)
	})

	t.Run("stdoutFD handles closed stdout descriptor safely", func(t *testing.T) {
		// given: os.Stdout points to a closed file whose Fd returns the invalid sentinel
		clearColorEnv(t)

		r, w, err := os.Pipe()
		RequireNoError(t, err)
		RequireNoError(t, r.Close())
		RequireNoError(t, w.Close())

		origStdout := os.Stdout
		os.Stdout = w

		defer func() {
			os.Stdout = origStdout
		}()

		// when: resolving the stdout descriptor and checking terminal status
		fd, ok := stdoutFD()
		got := detectColors()

		// then: stdoutFD reports invalid and color detection disables colors safely
		False(t, ok)
		Equal(t, 0, fd)
		False(t, got)
	})
}

func TestColorize(t *testing.T) {
	t.Run("with colors disabled via NO_COLOR", func(t *testing.T) {
		// given: NO_COLOR disables colors
		clearColorEnv(t)
		t.Setenv("NO_COLOR", "1")

		// when: colorizing text
		result := colorize("hello", colorRed)

		// then: returns plain text without ANSI escapes
		Equal(t, "hello", result)
	})

	t.Run("with colors enabled via FORCE_COLOR", func(t *testing.T) {
		// given: FORCE_COLOR enables colors
		clearColorEnv(t)
		t.Setenv("FORCE_COLOR", "1")

		// when: colorizing text
		result := colorize("hello", colorRed)

		// then: returns text wrapped in ANSI codes
		Equal(t, colorRed+"hello"+colorReset, result)
	})

	t.Run("red helper", func(t *testing.T) {
		// given: FORCE_COLOR enables colors
		clearColorEnv(t)
		t.Setenv("FORCE_COLOR", "1")

		// when: using red helper
		result := red("error")

		// then: wrapped in red ANSI codes
		Equal(t, colorRed+"error"+colorReset, result)
	})

	t.Run("green helper", func(t *testing.T) {
		// given: FORCE_COLOR enables colors
		clearColorEnv(t)
		t.Setenv("FORCE_COLOR", "1")

		// when: using green helper
		result := green("success")

		// then: wrapped in green ANSI codes
		Equal(t, colorGreen+"success"+colorReset, result)
	})

	t.Run("sequential env toggles update colorize output immediately", func(t *testing.T) {
		// given: color detection initially enabled with FORCE_COLOR=1
		clearColorEnv(t)
		t.Setenv("FORCE_COLOR", "1")

		// when: colorizing before toggling NO_COLOR
		first := colorize("hello", colorRed)

		// then: output includes ANSI codes
		Equal(t, colorRed+"hello"+colorReset, first)

		// when: NO_COLOR is set in the same test
		t.Setenv("NO_COLOR", "1")

		second := colorize("hello", colorRed)

		// then: output immediately switches to plain text
		Equal(t, "hello", second)

		// when: NO_COLOR is cleared while FORCE_COLOR remains enabled
		t.Setenv("NO_COLOR", "")

		third := colorize("hello", colorRed)

		// then: output immediately re-enables ANSI codes
		Equal(t, colorRed+"hello"+colorReset, third)
	})
}
