package cli

import (
	"io"
	"testing"

	"github.com/AG2904/github-activity-feed/client/internal/notify"
)

// The watch command starts in the bell, not in silence: every shown live event
// rings, and the bell is the one mode that carries no event text at all
// (ADR-0017). The default is not observable from a pipe — the bell is written to
// the console device, never to stdout or stderr — so it is pinned here, at the
// flag the command registers, and the grace of the environment cannot weaken it.
func TestWatchNotifyStartsAsABell(t *testing.T) {
	fs := newFlagSet("watch", io.Discard, "usage")
	value := addNotifyFlag(fs)

	if got := fs.Lookup("notify").DefValue; got != defaultNotify {
		t.Fatalf("--notify default = %q, want %q", got, defaultNotify)
	}
	if err := fs.Parse(nil); err != nil {
		t.Fatalf("parsing no arguments: %v", err)
	}
	mode, ok := notify.Parse(*value)
	if !ok {
		t.Fatalf("the default %q is not a mode the client accepts: %s", *value, notify.Values())
	}
	if mode != notify.Bell {
		t.Errorf("the watch starts in mode %q, want the bell", *value)
	}
}
