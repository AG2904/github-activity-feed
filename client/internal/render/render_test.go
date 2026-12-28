package render

// In-package unit tests for the pieces every card goes through: Clean must strip
// every byte a terminal would act on, relative must keep the human boundaries of
// the freshness line, Sentence must be the one plain description of an event, and
// the coloured card with its escapes removed must equal that sentence.

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/AG2904/github-activity-feed/client/internal/activity"
)

// TestHeadlineColoursByState pins the palette by role: each state word has its
// own slot, and a closure never borrows the colour of the event that started its
// work. The words are the signal; the colour only reinforces which state it is.
func TestHeadlineColoursByState(t *testing.T) {
	palette := Palette{Color: true}
	tests := []struct {
		name  string
		event activity.Event
		want  string
	}{
		{
			name:  "a merge stays green",
			event: activity.Event{Type: activity.TypePRMerged, Actor: "maria.perez"},
			want:  "\x1b[36mmaria.perez\x1b[0m \x1b[32mmerged\x1b[0m \x1b[90minto\x1b[0m \x1b[32mmain\x1b[0m",
		},
		{
			name: "an assignment stays yellow",
			event: activity.Event{
				Type:     activity.TypeIssueAssigned,
				Actor:    "lucia.gomez",
				Assignee: ptrTo("tomas.ferreira"),
			},
			want: "\x1b[36mlucia.gomez\x1b[0m \x1b[33massigned\x1b[0m \x1b[90mto\x1b[0m \x1b[36mtomas.ferreira\x1b[0m",
		},
		{
			name:  "a resolved closure is white",
			event: activity.Event{Type: activity.TypeIssueClosed, Actor: "lucia.gomez"},
			want:  "\x1b[36mlucia.gomez\x1b[0m \x1b[37mclosed\x1b[0m",
		},
		{
			name:  "a dismissal is red and names the reason",
			event: activity.Event{Type: activity.TypeIssueDismissed, Actor: "lucia.gomez"},
			want:  "\x1b[36mlucia.gomez\x1b[0m \x1b[31mdismissed\x1b[0m \x1b[90mas not planned\x1b[0m",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := palette.headline(tt.event); got != tt.want {
				t.Fatalf("headline() = %q, want %q", got, tt.want)
			}
		})
	}
}

// ptrTo gives an event the nullable assignee a headline reads.
func ptrTo(value string) *string {
	return &value
}

// TestSentence pins the plain sentence each type produces, derived from the
// event alone: no escape sequence, no terminal, and an unknown type degraded to
// its raw value rather than dropped.
func TestSentence(t *testing.T) {
	tests := []struct {
		name  string
		event activity.Event
		want  string
	}{
		{
			name:  "a merge names its branch",
			event: activity.Event{Type: activity.TypePRMerged, Actor: "maria.perez", Branch: ptrTo("fix/memory-leak")},
			want:  "maria.perez merged fix/memory-leak into main",
		},
		{
			name:  "a merge without a branch still lands in main",
			event: activity.Event{Type: activity.TypePRMerged, Actor: "maria.perez"},
			want:  "maria.perez merged into main",
		},
		{
			name: "an assignment names the assignee",
			event: activity.Event{
				Type:     activity.TypeIssueAssigned,
				Actor:    "lucia.gomez",
				Assignee: ptrTo("tomas.ferreira"),
			},
			want: "lucia.gomez assigned to tomas.ferreira",
		},
		{
			name:  "an assignment with no assignee keeps the verb",
			event: activity.Event{Type: activity.TypeIssueAssigned, Actor: "lucia.gomez"},
			want:  "lucia.gomez assigned",
		},
		{
			name:  "a resolved closure",
			event: activity.Event{Type: activity.TypeIssueClosed, Actor: "lucia.gomez"},
			want:  "lucia.gomez closed",
		},
		{
			name:  "a dismissal names its reason",
			event: activity.Event{Type: activity.TypeIssueDismissed, Actor: "lucia.gomez"},
			want:  "lucia.gomez dismissed as not planned",
		},
		{
			name:  "an unknown type degrades to its raw value",
			event: activity.Event{Type: "release.published", Actor: "maria.perez"},
			want:  "maria.perez release.published",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Sentence(tt.event); got != tt.want {
				t.Fatalf("Sentence() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestColouredCardEqualsThePlainSentence pins the two renderings of one event to
// one source of truth: once the palette's own escapes are removed, the coloured
// headline must be exactly the plain sentence the notifier will carry. The four
// known types and an unknown one cover every branch of the sentence.
func TestColouredCardEqualsThePlainSentence(t *testing.T) {
	palette := Palette{Color: true}
	tests := []struct {
		name  string
		event activity.Event
	}{
		{
			name:  "a merge",
			event: activity.Event{Type: activity.TypePRMerged, Actor: "maria.perez", Branch: ptrTo("fix/memory-leak")},
		},
		{
			name:  "a merge without a branch",
			event: activity.Event{Type: activity.TypePRMerged, Actor: "maria.perez"},
		},
		{
			name: "an assignment",
			event: activity.Event{
				Type:     activity.TypeIssueAssigned,
				Actor:    "lucia.gomez",
				Assignee: ptrTo("tomas.ferreira"),
			},
		},
		{
			name:  "a resolved closure",
			event: activity.Event{Type: activity.TypeIssueClosed, Actor: "lucia.gomez"},
		},
		{
			name:  "a dismissal",
			event: activity.Event{Type: activity.TypeIssueDismissed, Actor: "lucia.gomez"},
		},
		{
			name:  "an unknown type",
			event: activity.Event{Type: "release.published", Actor: "maria.perez"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plain := Sentence(tt.event)
			if got := stripANSI(palette.headline(tt.event)); got != plain {
				t.Fatalf("coloured headline without escapes = %q, want plain sentence %q", got, plain)
			}
		})
	}
}

// stripANSI removes the CSI sequences the palette emits — ESC '[' parameters and
// a final byte — so a coloured form can be compared with its plain source.
func stripANSI(text string) string {
	var plain strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] == 0x1b && i+1 < len(text) && text[i+1] == '[' {
			j := i + 2
			for j < len(text) && (text[j] < 0x40 || text[j] > 0x7e) {
				j++
			}
			i = j
			continue
		}
		plain.WriteByte(text[i])
	}
	return plain.String()
}

func TestClean(t *testing.T) {
	tests := []struct {
		name string
		give string
		want string
	}{
		{
			name: "plain text passes through",
			give: "Fix parser & renderer",
			want: "Fix parser & renderer",
		},
		{
			name: "empty string stays empty",
			give: "",
			want: "",
		},
		{
			name: "esc sequence loses only the esc byte",
			give: "\x1b[2K",
			want: "[2K",
		},
		{
			name: "newline becomes a space",
			give: "two\nlines",
			want: "two lines",
		},
		{
			name: "tab becomes a space",
			give: "two\ttabs",
			want: "two tabs",
		},
		{
			name: "carriage return is dropped, not spaced",
			give: "carriage\rreturn",
			want: "carriagereturn",
		},
		{
			name: "bell is dropped",
			give: "ring\x07",
			want: "ring",
		},
		{
			name: "del is dropped",
			give: "erase\x7f",
			want: "erase",
		},
		{
			// The escapes name the C1 code points directly; a \x85 byte here
			// would be invalid UTF-8, which clean keeps as U+FFFD instead.
			name: "c1 control code points are dropped",
			give: "nel" + string(rune(0x85)) + "csi" + string(rune(0x9b)) + "end",
			want: "nelcsiend",
		},
		{
			name: "printable multibyte text survives",
			give: "señal ñandú",
			want: "señal ñandú",
		},
		{
			// The hostile subject client/test pins: without its esc bytes the
			// OSC 8 sequence can no longer retarget the hyperlink.
			name: "hostile hyperlink loses its esc bytes",
			give: "Tidy \x1b]8;;https://evil.example/\x1b\\ now",
			want: "Tidy ]8;;https://evil.example/\\ now",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Clean(tt.give); got != tt.want {
				t.Fatalf("Clean(%q) = %q, want %q", tt.give, got, tt.want)
			}
		})
	}
}

func TestRelative(t *testing.T) {
	now := time.Date(2026, 10, 12, 14, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		ago  time.Duration
		want string
	}{
		{name: "seconds ago is just now", ago: 30 * time.Second, want: "just now"},
		{name: "exactly one minute starts the minutes", ago: time.Minute, want: "1m ago"},
		{name: "minutes truncate", ago: 5*time.Minute + 30*time.Second, want: "5m ago"},
		{name: "exactly one hour starts the hours", ago: time.Hour, want: "1h ago"},
		{name: "hours truncate", ago: 3*time.Hour + 59*time.Minute, want: "3h ago"},
		{name: "twenty-three hours", ago: 23 * time.Hour, want: "23h ago"},
		{name: "exactly one day is yesterday", ago: 24 * time.Hour, want: "yesterday"},
		{name: "the 24-to-48 hour window is yesterday", ago: 25 * time.Hour, want: "yesterday"},
		{name: "just under two days", ago: 47*time.Hour + 59*time.Minute, want: "yesterday"},
		{name: "exactly two days counts in days", ago: 48 * time.Hour, want: "2d ago"},
		{name: "a week", ago: 7 * 24 * time.Hour, want: "7d ago"},
		{name: "a future event reads as just now", ago: -time.Hour, want: "just now"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			when := now.Add(-tt.ago)
			if got := relative(now, when); got != tt.want {
				t.Fatalf("relative(%v, %v) = %q, want %q", now, when, got, tt.want)
			}
		})
	}
}

// TestColouredCardMatchesTheBaseCommit pins the whole coloured card, byte for
// byte, against what the renderer wrote before the notification feature (base
// commit 74c20f7): the prefactor changed no byte a reader sees, and the
// process-level expectations cannot see this form because colorEnabled only
// turns escapes on when stdout is a terminal. The clock is fixed so the
// freshness line is part of the fixture rather than of the day it runs.
func TestColouredCardMatchesTheBaseCommit(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	when := now.Add(-2*time.Hour - 30*time.Minute)
	repo := "AG2904/github-activity-feed"
	branch := "fix/memory-leak"
	noBranch := ""
	assignee := "tomas.ferreira"

	tests := []struct {
		name  string
		event activity.Event
		want  string
	}{
		{
			name: "a merge with a branch",
			event: activity.Event{
				Type:       activity.TypePRMerged,
				Repository: &repo,
				Branch:     &branch,
				Actor:      "maria.perez",
				Subject:    "Fix memory leak in parser component",
				Labels:     []string{"bug"},
				URL:        "https://github.com/AG2904/github-activity-feed/pull/42",
				When:       when,
			},
			want: "\x1b[36mmaria.perez\x1b[0m \x1b[32mmerged\x1b[0m \x1b[34mfix/memory-leak\x1b[0m \x1b[90minto\x1b[0m \x1b[32mmain\x1b[0m\n  \x1b[35m[bug]\x1b[0m \x1b[1m\x1b]8;;https://github.com/AG2904/github-activity-feed/pull/42\x1b\\Fix memory leak in parser component\x1b]8;;\x1b\\\x1b[0m\n  \x1b[90mAG2904/github-activity-feed\x1b[0m\x1b[90m · \x1b[0m\x1b[90m2h ago\x1b[0m\n",
		},
		{
			name: "a merge without a branch",
			event: activity.Event{
				Type:       activity.TypePRMerged,
				Repository: &repo,
				Branch:     &noBranch,
				Actor:      "maria.perez",
				Subject:    "Prueba de tunel personal",
				URL:        "https://github.com/AG2904/github-activity-feed/pull/999",
				When:       when,
			},
			want: "\x1b[36mmaria.perez\x1b[0m \x1b[32mmerged\x1b[0m \x1b[90minto\x1b[0m \x1b[32mmain\x1b[0m\n  \x1b[1m\x1b]8;;https://github.com/AG2904/github-activity-feed/pull/999\x1b\\Prueba de tunel personal\x1b]8;;\x1b\\\x1b[0m\n  \x1b[90mAG2904/github-activity-feed\x1b[0m\x1b[90m · \x1b[0m\x1b[90m2h ago\x1b[0m\n",
		},
		{
			name: "an assignment",
			event: activity.Event{
				Type:       activity.TypeIssueAssigned,
				Repository: &repo,
				Actor:      "maria.perez",
				Subject:    "Ship the onboarding checklist",
				Assignee:   &assignee,
				Labels:     []string{"bug"},
				URL:        "https://github.com/AG2904/github-activity-feed/issues/7",
				When:       when,
			},
			want: "\x1b[36mmaria.perez\x1b[0m \x1b[33massigned\x1b[0m \x1b[90mto\x1b[0m \x1b[36mtomas.ferreira\x1b[0m\n  \x1b[35m[bug]\x1b[0m \x1b[1m\x1b]8;;https://github.com/AG2904/github-activity-feed/issues/7\x1b\\Ship the onboarding checklist\x1b]8;;\x1b\\\x1b[0m\n  \x1b[90mAG2904/github-activity-feed\x1b[0m\x1b[90m · \x1b[0m\x1b[90m2h ago\x1b[0m\n",
		},
		{
			name: "a resolved closure",
			event: activity.Event{
				Type:       activity.TypeIssueClosed,
				Repository: &repo,
				Actor:      "lucia.gomez",
				Subject:    "Prueba notificación",
				Labels:     []string{"bug", "feedback"},
				URL:        "https://github.com/AG2904/github-activity-feed/issues/9",
				When:       when,
			},
			want: "\x1b[36mlucia.gomez\x1b[0m \x1b[37mclosed\x1b[0m\n  \x1b[35m[bug, feedback]\x1b[0m \x1b[1m\x1b]8;;https://github.com/AG2904/github-activity-feed/issues/9\x1b\\Prueba notificación\x1b]8;;\x1b\\\x1b[0m\n  \x1b[90mAG2904/github-activity-feed\x1b[0m\x1b[90m · \x1b[0m\x1b[90m2h ago\x1b[0m\n",
		},
		{
			name: "a dismissal",
			event: activity.Event{
				Type:       activity.TypeIssueDismissed,
				Repository: &repo,
				Actor:      "lucia.gomez",
				Subject:    "An idea that did not survive",
				URL:        "https://github.com/AG2904/github-activity-feed/issues/11",
				When:       when,
			},
			want: "\x1b[36mlucia.gomez\x1b[0m \x1b[31mdismissed\x1b[0m \x1b[90mas not planned\x1b[0m\n  \x1b[1m\x1b]8;;https://github.com/AG2904/github-activity-feed/issues/11\x1b\\An idea that did not survive\x1b]8;;\x1b\\\x1b[0m\n  \x1b[90mAG2904/github-activity-feed\x1b[0m\x1b[90m · \x1b[0m\x1b[90m2h ago\x1b[0m\n",
		},
		{
			name: "an unknown type",
			event: activity.Event{
				Type:       "something.new",
				Repository: &repo,
				Actor:      "maria.perez",
				Subject:    "A type this build does not know",
				URL:        "https://github.com/AG2904/github-activity-feed/issues/12",
				When:       when,
			},
			want: "\x1b[36mmaria.perez\x1b[0m \x1b[90msomething.new\x1b[0m\n  \x1b[1m\x1b]8;;https://github.com/AG2904/github-activity-feed/issues/12\x1b\\A type this build does not know\x1b]8;;\x1b\\\x1b[0m\n  \x1b[90mAG2904/github-activity-feed\x1b[0m\x1b[90m · \x1b[0m\x1b[90m2h ago\x1b[0m\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := (Palette{Color: true}).Event(&buf, tt.event, now); err != nil {
				t.Fatalf("Event() = %v", err)
			}
			if got := buf.String(); got != tt.want {
				t.Errorf("coloured card = %q, want %q", got, tt.want)
			}
		})
	}
}
