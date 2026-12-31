package cli

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestServerRefusesHostsThatAreNotLocal(t *testing.T) {
	t.Setenv("SHELLIFY_CONFIG_DIR", t.TempDir())
	t.Setenv("TMPDIR", t.TempDir())

	// The port is not valid, so a server that took the host would fail to listen instead of staying up.
	for _, args := range [][]string{{"server", "-H", "0.0.0.0", "-p", "-1"}} {
		rootCmd.SetArgs(args)
		assert.ErrorContains(t, rootCmd.Execute(), "localhost, 127.0.0.1 or ::1")
	}
}
