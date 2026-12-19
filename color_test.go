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
			if got != tc.want {
				t.Errorf("got detectColorsWith=%v, want %v", got, tc.want)
			}
		})
	}

	t.Run("TTY fallback checks os.Stdout", func(t *testing.T) {
		// given: color environment variables are cleared and os.Stdout is redirected to a non-TTY pipe
		clearColorEnv(t)

		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("failed to create pipe: %v", err)
		}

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
		if !ok {
			t.Fatal("expected stdoutFD to report valid fd")
		}

		if fd != int(w.Fd()) {
			t.Errorf("got fd %d, want %d", fd, int(w.Fd()))
		}

		if fd == int(os.Stderr.Fd()) {
			t.Errorf("expected stdout fd %d to differ from stderr fd %d", fd, int(os.Stderr.Fd()))
		}

		if got {
			t.Error("expected detectColors to be false for pipe stdout")
		}
	})

	t.Run("stdoutFD handles closed stdout descriptor safely", func(t *testing.T) {
		// given: os.Stdout points to a closed file whose Fd returns the invalid sentinel
		clearColorEnv(t)

		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("failed to create pipe: %v", err)
		}

		err = r.Close()
		if err != nil {
			t.Fatalf("failed to close read pipe: %v", err)
		}

		err = w.Close()
		if err != nil {
			t.Fatalf("failed to close write pipe: %v", err)
		}

		origStdout := os.Stdout
		os.Stdout = w

		defer func() {
			os.Stdout = origStdout
		}()

		// when: resolving the stdout descriptor and checking terminal status
		fd, ok := stdoutFD()
		got := detectColors()

		// then: stdoutFD reports invalid and color detection disables colors safely
		if ok {
			t.Error("expected stdoutFD to report invalid fd")
		}

		if fd != 0 {
			t.Errorf("got fd %d, want 0", fd)
		}

		if got {
			t.Error("expected detectColors to be false for closed stdout")
		}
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
		if result != "hello" {
			t.Errorf("got %q, want %q", result, "hello")
		}
	})

	t.Run("with colors enabled via FORCE_COLOR", func(t *testing.T) {
		// given: FORCE_COLOR enables colors
		clearColorEnv(t)
		t.Setenv("FORCE_COLOR", "1")

		// when: colorizing text
		result := colorize("hello", colorRed)

		// then: returns text wrapped in ANSI codes
		want := colorRed + "hello" + colorReset
		if result != want {
			t.Errorf("got %q, want %q", result, want)
		}
	})

	t.Run("red helper", func(t *testing.T) {
		// given: FORCE_COLOR enables colors
		clearColorEnv(t)
		t.Setenv("FORCE_COLOR", "1")

		// when: using red helper
		result := red("error")

		// then: wrapped in red ANSI codes
		want := colorRed + "error" + colorReset
		if result != want {
			t.Errorf("got %q, want %q", result, want)
		}
	})

	t.Run("green helper", func(t *testing.T) {
		// given: FORCE_COLOR enables colors
		clearColorEnv(t)
		t.Setenv("FORCE_COLOR", "1")

		// when: using green helper
		result := green("success")

		// then: wrapped in green ANSI codes
		want := colorGreen + "success" + colorReset
		if result != want {
			t.Errorf("got %q, want %q", result, want)
		}
	})

	t.Run("sequential env toggles update colorize output immediately", func(t *testing.T) {
		// given: color detection initially enabled with FORCE_COLOR=1
		clearColorEnv(t)
		t.Setenv("FORCE_COLOR", "1")

		// when: colorizing before toggling NO_COLOR
		first := colorize("hello", colorRed)

		// then: output includes ANSI codes
		wantColored := colorRed + "hello" + colorReset
		if first != wantColored {
			t.Errorf("got %q, want %q", first, wantColored)
		}

		// when: NO_COLOR is set in the same test
		t.Setenv("NO_COLOR", "1")

		second := colorize("hello", colorRed)

		// then: output immediately switches to plain text
		if second != "hello" {
			t.Errorf("got %q, want %q", second, "hello")
		}

		// when: NO_COLOR is cleared while FORCE_COLOR remains enabled
		t.Setenv("NO_COLOR", "")

		third := colorize("hello", colorRed)

		// then: output immediately re-enables ANSI codes
		if third != wantColored {
			t.Errorf("got %q, want %q", third, wantColored)
		}
	})
}
