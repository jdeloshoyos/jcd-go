package tui

import (
	"os"
	"testing"
	"time"
)

// TestMain removes the time limit on fast loads, so a slow machine can never
// turn an ordinary load in a test into a visible one. Tests of visible loads
// set Model.loadGrace themselves and hold the load until they release it.
func TestMain(m *testing.M) {
	loadGrace = time.Hour
	os.Exit(m.Run())
}
