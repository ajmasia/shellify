// Package multiplexer provides infrastructure for multiplexer detection and session management.
package multiplexer

import (
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/ajmasia/shellify/internal/domain"
)

// MultiplexerAvailability holds info about available multiplexers.
type MultiplexerAvailability struct {
	TmuxAvailable   bool
	ZellijAvailable bool
	TmuxPath        string
	ZellijPath      string
}

// CheckMultiplexers detects which multiplexers are available on the system.
func CheckMultiplexers() MultiplexerAvailability {
	avail := MultiplexerAvailability{}

	if path, err := exec.LookPath("tmux"); err == nil {
		avail.TmuxAvailable = true
		avail.TmuxPath = path
	}

	if path, err := exec.LookPath("zellij"); err == nil {
		avail.ZellijAvailable = true
		avail.ZellijPath = path
	}

	return avail
}

// HasAnyMultiplexer returns true if at least one multiplexer is available.
func (a MultiplexerAvailability) HasAnyMultiplexer() bool {
	return a.TmuxAvailable || a.ZellijAvailable
}

// HasMultiplexer checks if a specific multiplexer is available.
func (a MultiplexerAvailability) HasMultiplexer(m domain.MultiplexerType) bool {
	switch m {
	case domain.MultiplexerTmux:
		return a.TmuxAvailable
	case domain.MultiplexerZellij:
		return a.ZellijAvailable
	default:
		return false
	}
}

// GetPath returns the path for a specific multiplexer.
func (a MultiplexerAvailability) GetPath(m domain.MultiplexerType) string {
	switch m {
	case domain.MultiplexerTmux:
		return a.TmuxPath
	case domain.MultiplexerZellij:
		return a.ZellijPath
	default:
		return ""
	}
}

// The oldest tmux that takes the variables of a session (new-session -e).
const minTmuxMajor, minTmuxMinor = 3, 2

var tmuxVersion = regexp.MustCompile(`(\d+)\.(\d+)`)

// CheckVersion returns an error when the installed multiplexer is too old to launch sessions.
func CheckVersion(m domain.MultiplexerType) error {
	if m != domain.MultiplexerTmux {
		return nil
	}
	out, err := exec.Command("tmux", "-V").Output()
	if err != nil {
		return fmt.Errorf("reading the tmux version: %w", err)
	}
	return checkTmuxVersion(strings.TrimSpace(string(out)))
}

// checkTmuxVersion takes what tmux -V prints. A build with no number, such as
// "tmux master", is taken as recent.
func checkTmuxVersion(version string) error {
	found := tmuxVersion.FindStringSubmatch(version)
	if found == nil {
		return nil
	}
	major, _ := strconv.Atoi(found[1])
	minor, _ := strconv.Atoi(found[2])
	if major > minTmuxMajor || (major == minTmuxMajor && minor >= minTmuxMinor) {
		return nil
	}
	return fmt.Errorf("%s is too old: shellify needs tmux %d.%d or later", version, minTmuxMajor, minTmuxMinor)
}

// GetInstallInstructions returns installation instructions for a multiplexer.
func GetInstallInstructions(m domain.MultiplexerType) string {
	switch m {
	case domain.MultiplexerTmux:
		return `tmux is not installed. Install it using:
  - Debian/Ubuntu: sudo apt install tmux
  - Fedora/RHEL:   sudo dnf install tmux
  - macOS:         brew install tmux
  - Arch:          sudo pacman -S tmux`
	case domain.MultiplexerZellij:
		return `zellij is not installed. Install it using:
  - Cargo:         cargo install zellij
  - macOS:         brew install zellij
  - Arch:          sudo pacman -S zellij
  - Binary:        https://github.com/zellij-org/zellij/releases`
	default:
		return "Unknown multiplexer"
	}
}
