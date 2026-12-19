package testastic

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestResolveBinaryPath(t *testing.T) {
	t.Parallel()

	t.Run("retains original relative path when abs returns an error", func(t *testing.T) {
		t.Parallel()

		// given: a relative path with a separator and an abs function that returns an error
		absCalled := false
		failingAbs := func(string) (string, error) {
			absCalled = true

			return "", errors.New("getwd failed")
		}

		// when: resolving the binary path
		got := resolveBinaryPath("./bin/app", failingAbs)

		// then: abs is invoked and the original relative path is preserved
		if !absCalled {
			t.Error("expected abs function to be called")
		}

		if got != "./bin/app" {
			t.Errorf("got %q, want %q", got, "./bin/app")
		}
	})

	t.Run("skips abs for empty, bare, and already-absolute paths", func(t *testing.T) {
		t.Parallel()

		absPath := filepath.Join(t.TempDir(), "app")

		tests := []struct {
			name string
			path string
		}{
			{
				name: "empty path",
				path: "",
			},
			{
				name: "bare executable name",
				path: "jq",
			},
			{
				name: "already absolute path",
				path: absPath,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: a path that should not be resolved via filepath.Abs
				absCalled := false
				spyAbs := func(string) (string, error) {
					absCalled = true

					return "/unexpected/path", nil
				}

				// when: resolving the binary path
				got := resolveBinaryPath(tc.path, spyAbs)

				// then: abs is not called and the original path is returned unchanged
				if absCalled {
					t.Error("expected abs function not to be called")
				}

				if got != tc.path {
					t.Errorf("got %q, want %q", got, tc.path)
				}
			})
		}
	})
}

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
			if cmd.WaitDelay != tc.expected {
				t.Errorf("got WaitDelay %v, want %v", cmd.WaitDelay, tc.expected)
			}
		})
	}
}

func TestValidateBuildConfigError(t *testing.T) {
	t.Parallel()

	t.Run("accepts valid import path and build args", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name string
			args []string
		}{
			{
				name: "no build args",
			},
			{
				name: "common build and coverage flags",
				args: []string{
					"-tags", "integration",
					"-ldflags", "-X main.foo=bar",
					"-coverpkg=./...",
					"-covermode=atomic",
					"-race",
					"-trimpath",
				},
			},
			{
				name: "explicit true cover flags",
				args: []string{"-cover", "--cover", "-cover=true", "--cover=true", "-cover=1", "-cover=t", "-cover=TRUE"},
			},
			{
				name: "separate covermode and coverpkg flags",
				args: []string{"-covermode", "atomic", "-coverpkg", "./..."},
			},
			{
				name: "value after value-taking flag looks like -o",
				args: []string{"-ldflags", "-o"},
			},
			{
				name: "value after double-dash value-taking flag looks like -o",
				args: []string{"--ldflags", "-o"},
			},
			{
				name: "value after value-taking flag looks like -cover=false",
				args: []string{"-ldflags", "-cover=false"},
			},
			{
				name: "inline value-taking flag contains -o",
				args: []string{"-ldflags=-o"},
			},
			{
				name: "dangling value-taking flag at end",
				args: []string{"-tags"},
			},
			{
				name: "flags after double-dash terminator are ignored",
				args: []string{"--", "-o", "/tmp/out", "-cover=false"},
			},
			{
				name: "triple-dash token is not treated as managed flag",
				args: []string{"---o"},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: a build config with a valid import path and allowed build args
				cfg := &buildConfig{
					importPath: "./testdata/testcli",
					buildArgs:  tc.args,
				}

				// when: validating the build configuration
				err := validateBuildConfigError(cfg)
				// then: validation succeeds without error
				if err != nil {
					t.Errorf("unexpected validation error: %v", err)
				}
			})
		}
	})

	t.Run("rejects empty and leading-dash import paths", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name       string
			importPath string
			wantErr    error
		}{
			{
				name:       "empty import path",
				importPath: "",
				wantErr:    errBuildBinaryRequiresImportPath,
			},
			{
				name:       "single dash import path",
				importPath: "-",
				wantErr:    errBuildBinaryFlagImportPath,
			},
			{
				name:       "short flag import path",
				importPath: "-o",
				wantErr:    errBuildBinaryFlagImportPath,
			},
			{
				name:       "long flag import path",
				importPath: "--cover=false",
				wantErr:    errBuildBinaryFlagImportPath,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: a build config with an invalid import path
				cfg := &buildConfig{importPath: tc.importPath}

				// when: validating the build configuration
				err := validateBuildConfigError(cfg)

				// then: validation fails with the expected sentinel error
				if !errors.Is(err, tc.wantErr) {
					t.Errorf("got error %v, want %v", err, tc.wantErr)
				}
			})
		}
	})

	t.Run("rejects conflicting build args", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name string
			args []string
		}{
			{
				name: "separate -o",
				args: []string{"-o", "/tmp/out"},
			},
			{
				name: "separate --o",
				args: []string{"--o", "/tmp/out"},
			},
			{
				name: "inline -o=",
				args: []string{"-o=/tmp/out"},
			},
			{
				name: "inline --o=",
				args: []string{"--o=/tmp/out"},
			},
			{
				name: "empty inline -o=",
				args: []string{"-o="},
			},
			{
				name: "single-dash -cover=false",
				args: []string{"-cover=false"},
			},
			{
				name: "double-dash --cover=false",
				args: []string{"--cover=false"},
			},
			{
				name: "numeric false -cover=0",
				args: []string{"-cover=0"},
			},
			{
				name: "short false -cover=f",
				args: []string{"-cover=f"},
			},
			{
				name: "uppercase false -cover=FALSE",
				args: []string{"-cover=FALSE"},
			},
			{
				name: "unparseable -cover=invalid",
				args: []string{"-cover=invalid"},
			},
			{
				name: "empty value -cover=",
				args: []string{"-cover="},
			},
			{
				name: "disallowed flag after boolean -cover",
				args: []string{"-cover", "-o", "/tmp/out"},
			},
			{
				name: "disallowed flag after inline value-taking flag",
				args: []string{"-tags=integration", "-o", "/tmp/out"},
			},
			{
				name: "disallowed flag after separate value-taking flag",
				args: []string{"-tags", "integration", "-cover=false"},
			},
			{
				name: "disallowed flag after ldflags value starting with dash",
				args: []string{"-ldflags", "-X main.foo=bar", "--o=/tmp/out"},
			},
			{
				name: "double-dash consumed as flag value does not terminate parsing",
				args: []string{"-tags", "--", "-o", "/tmp/out"},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				// given: a build config with disallowed build args
				cfg := &buildConfig{
					importPath: "./testdata/testcli",
					buildArgs:  tc.args,
				}

				// when: validating the build configuration
				err := validateBuildConfigError(cfg)

				// then: validation fails with the conflicting build arg sentinel error
				if !errors.Is(err, errBuildBinaryConflictingArg) {
					t.Errorf("got error %v, want %v", err, errBuildBinaryConflictingArg)
				}
			})
		}
	})
}
