package test

// The one thing the ordinary starts cannot give a child is a machine with no
// console at all: on Windows a process started from a terminal inherits that
// console, and on Unix it keeps the controlling terminal. AC6 of ticket 01 asks
// what the watch does when there is neither, so these helpers ask the platform
// to detach the child first and then wire it like every other start.

import (
	"context"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// startProcessDetached is startProcess with the platform's detach attribute:
// DETACHED_PROCESS on Windows (no console device), Setsid on Unix (no
// controlling terminal). Everything else about the start is the same.
func startProcessDetached(t *testing.T, binary string, stdout io.Writer, args ...string) *runningFeed {
	t.Helper()

	args = silenceSignal(args)
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = environment(nil)
	cmd.SysProcAttr = noConsoleAttr()
	feed := &runningFeed{cmd: cmd, cancel: cancel, stderr: &syncBuffer{}}
	cmd.Stdout = stdout
	cmd.Stderr = feed.stderr

	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatalf("starting a detached feed %s: %v", strings.Join(args, " "), err)
	}
	t.Cleanup(feed.stop)
	return feed
}

// startFeedDetachedWithPipeStdout mirrors startFeedWithPipeStdout for a child
// that has no console attached.
func startFeedDetachedWithPipeStdout(t *testing.T, args ...string) (*runningFeed, *os.File) {
	t.Helper()

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("creating the stdout pipe: %v", err)
	}
	// Whichever path the start takes, the parent's handles must not outlive
	// the test: closing an end twice is a harmless error here.
	t.Cleanup(func() {
		reader.Close()
		writer.Close()
	})

	feed := startProcessDetached(t, feedBinary, writer, args...)
	// The child carries its own handle; the parent's copy of the write end
	// would only outlive it and hide the moment the last reader is gone.
	writer.Close()
	return feed, reader
}
