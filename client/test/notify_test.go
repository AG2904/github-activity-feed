package test

import (
	"strings"
	"testing"
	"time"
)

// The accepted set is closed: a typo is a usage error, not a watch that holds
// the terminal while raising nothing. The message names the four values, so the
// refusal teaches the flag it refused (docs/cli-testing.md, paso 2).
func TestWatchRefusesAnUnknownNotifyValue(t *testing.T) {
	got := runFeed(t, nil, "watch", "--notify", "loud")

	if got.code != 2 {
		t.Fatalf("exit code = %d, want 2 (stderr: %q)", got.code, got.stderr)
	}
	if got.stdout != "" {
		t.Errorf("stdout = %q, want empty", got.stdout)
	}
	for _, want := range []string{
		`feed watch: --notify "loud" is not one of off, bell, osc or auto`,
		"usage: feed watch",
		"--notify <off|bell|osc|auto>",
	} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr = %q, want it to mention %q", got.stderr, want)
		}
	}
}

// Every value the flag accepts is a value the usage names, and each one parses
// before anything else can fail. The relay URL is unusable on purpose: a code of
// 1 proves the watch got past the flag and failed on the URL, while a code of 2
// would prove the mode never parsed.
func TestWatchAcceptsEveryNotifyMode(t *testing.T) {
	for _, mode := range []string{"off", "bell", "osc", "auto"} {
		t.Run(mode, func(t *testing.T) {
			got := runFeed(t, nil, "watch", "--notify", mode, "--relay", "://bad")

			if got.code != 1 {
				t.Fatalf("exit code = %d, want 1 (stderr: %q)", got.code, got.stderr)
			}
			if got.stdout != "" {
				t.Errorf("stdout = %q, want empty", got.stdout)
			}
		})
	}
}

func TestWatchUsageNamesEveryNotifyMode(t *testing.T) {
	got := runFeed(t, nil, "watch", "--help")

	if got.code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %q)", got.code, got.stderr)
	}
	if !strings.Contains(got.stderr, "--notify <off|bell|osc|auto>") {
		t.Errorf("stderr = %q, want the usage to name the flag and its values", got.stderr)
	}
	// The watch rings out of the box, so the help says so: a default nobody
	// asked for is only fair when the first line of help mentions it.
	if !strings.Contains(got.stderr, "--notify starts in bell") {
		t.Errorf("stderr = %q, want the usage to name the mode a watch starts in", got.stderr)
	}
}

// The signal is not output: with the same event on the wire, a watch that
// notifies writes the same card as one that does not, on both streams. stdout
// and stderr are compared whole; the only volatile part —the fake relay's port,
// which the banner prints— is normalized away first. The console is where the
// signal goes, which is exactly why its presence cannot be asserted here: the
// by-hand case lives in docs/cli-testing.md, paso 13.
func TestWatchNotificationsLeaveTheStreamsAlone(t *testing.T) {
	plain := watchOneCard(t)
	if plain.stderr == "" {
		t.Fatal("the watch wrote nothing to stderr, so comparing it would prove nothing")
	}
	for _, mode := range []string{"off", "bell", "osc", "auto"} {
		t.Run(mode, func(t *testing.T) {
			assertSameStreams(t, "--notify="+mode, plain, watchOneCard(t, "--notify", mode))
		})
	}

	// --json re-serializes nothing, so the payload has to come out untouched in
	// both modes too: the flag decides a signal, never the shape of an event.
	t.Run("json", func(t *testing.T) {
		jsonOff := watchOneCard(t, "--json", "--notify", "off")
		assertSameStreams(t, "--json --notify=bell", jsonOff, watchOneCard(t, "--json", "--notify", "bell"))
	})
}

// assertSameStreams pins the whole output contract for one pair of runs: the
// same bytes on stdout, the same bytes on stderr, and no control byte anywhere —
// neither the bell nor the frame reaches a stream a pipe would read.
func assertSameStreams(t *testing.T, name string, want, got cardRun) {
	t.Helper()
	if got.stdout != want.stdout {
		t.Errorf("stdout with %s = %q, want it identical to %q", name, got.stdout, want.stdout)
	}
	if got.stderr != want.stderr {
		t.Errorf("stderr with %s = %q, want it identical to %q", name, got.stderr, want.stderr)
	}
	for _, stream := range []string{got.stdout, got.stderr} {
		if strings.ContainsRune(stream, '\a') || hasEscape(stream) {
			t.Errorf("a control byte reached the feed with %s: %q", name, stream)
		}
	}
}

// notifyWhen is the timestamp every run in this file scripts, so two runs produce
// the same bytes: the comparison is about the flag, not about the clock.
var notifyWhen = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// cardRun is one watch's whole visible output: the card on stdout and every
// narration byte stderr received, both ready to compare.
type cardRun struct {
	stdout string
	stderr string
}

// watchOneCard runs one watch to the point where its only card has crossed
// stdout, then ends the session the way this platform supports. The relay's port
// is the one thing two runs cannot share, so it is replaced by a placeholder
// before the streams are handed back.
func watchOneCard(t *testing.T, extra ...string) cardRun {
	t.Helper()

	relay := newFakeRelay(t)
	args := append([]string{"watch", "--relay", relay.URL, "--no-color"}, extra...)
	feed, stdout := startFeedWithPipeStdout(t, args...)
	relay.waitConnected(t)

	relay.send(t, mergedFrame(notifyWhen))
	seen := readUntil(t, stdout, "https://github.com/AG2904/github-activity-feed/pull/42")

	endSession(t, feed, stdout, relay, assignedFrame(notifyWhen.Add(30*time.Minute)))
	return cardRun{stdout: seen, stderr: strings.ReplaceAll(feed.stderr.String(), relay.URL, "RELAY")}
}

// AC6 of ticket 01: a watch started with no console device attached still works
// and the signal is a no-op. Both runs are detached the same way, so the only
// difference between them is the mode: without somewhere to write, a bell that
// cannot be delivered must not move a byte or an exit code.
func TestWatchRingsNowhereWithoutAConsole(t *testing.T) {
	off := detachedCard(t, "--notify", "off")
	bell := detachedCard(t, "--notify", "bell")
	if bell.stdout != off.stdout {
		t.Errorf("stdout without a console = %q, want it identical to %q", bell.stdout, off.stdout)
	}
	if bell.stderr != off.stderr {
		t.Errorf("stderr without a console = %q, want it identical to %q", bell.stderr, off.stderr)
	}
	for _, stream := range []string{off.stdout, off.stderr, bell.stdout, bell.stderr} {
		if strings.ContainsRune(stream, '\a') || hasEscape(stream) {
			t.Errorf("a control byte reached a stream with no console: %q", stream)
		}
	}
}

// detachedCard is watchOneCard for a child started with no console attached.
func detachedCard(t *testing.T, extra ...string) cardRun {
	t.Helper()

	relay := newFakeRelay(t)
	args := append([]string{"watch", "--relay", relay.URL, "--no-color"}, extra...)
	feed, stdout := startFeedDetachedWithPipeStdout(t, args...)
	relay.waitConnected(t)

	relay.send(t, mergedFrame(notifyWhen))
	seen := readUntil(t, stdout, "https://github.com/AG2904/github-activity-feed/pull/42")

	endSession(t, feed, stdout, relay, assignedFrame(notifyWhen.Add(30*time.Minute)))
	return cardRun{stdout: seen, stderr: strings.ReplaceAll(feed.stderr.String(), relay.URL, "RELAY")}
}
