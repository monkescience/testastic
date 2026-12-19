package testastic

import (
	"os"
	"strings"

	"golang.org/x/term"
)

// ANSI color codes.
const (
	colorRed   = "\033[31m"
	colorGreen = "\033[32m"
	colorReset = "\033[0m"
)

// detectColors reports whether colored output should be used. Precedence:
// NO_COLOR disables, then FORCE_COLOR enables, then CI disables, then
// TERM=dumb disables, otherwise color is enabled only when stdout is a
// terminal (matching where go test writes test output).
func detectColors() bool {
	return detectColorsWith(isStdoutTerminal)
}

func detectColorsWith(isTerminal func() bool) bool {
	// Check NO_COLOR (https://no-color.org/).
	if os.Getenv("NO_COLOR") != "" {
		return false
	}

	if isTruthyEnv(os.Getenv("FORCE_COLOR")) {
		return true
	}

	if isTruthyEnv(os.Getenv("CI")) {
		return false
	}

	if os.Getenv("TERM") == "dumb" {
		return false
	}

	return isTerminal()
}

func isTruthyEnv(val string) bool {
	return val != "" && val != "0" && !strings.EqualFold(val, "false")
}

func isStdoutTerminal() bool {
	fd, ok := stdoutFD()
	if !ok {
		return false
	}

	return term.IsTerminal(fd)
}

func stdoutFD() (int, bool) {
	fd := os.Stdout.Fd()
	if fd > uintptr(^uint(0)>>1) {
		return 0, false
	}

	return int(fd), true
}

func colorize(text, color string) string {
	if !detectColors() {
		return text
	}

	return color + text + colorReset
}

// red returns text colored red (for removed lines).
func red(text string) string {
	return colorize(text, colorRed)
}

// green returns text colored green (for added lines).
func green(text string) string {
	return colorize(text, colorGreen)
}
