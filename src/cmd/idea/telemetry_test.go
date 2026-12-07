package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sahil87/shll/src/telemetry"
	"github.com/sahil87/shll/src/telemetry/telemetrytest"
)

// wantTool is the name every ping must carry. It is spelled out here, not
// taken from telemetryTool, so changing the constant to another tool's name
// fails the tests.
const wantTool = "idea"

// releaseVersion is a stamped release version, the only kind the library
// records. Every test that uses it runs under telemetrytest.Isolate, so the
// use is written under a temporary HOME and only ever posted to the local
// collector below.
const releaseVersion = "1.2.3"

// pingArrival bounds how long a stub command waits for the local collector to
// see the ping it expects. It only ever elapses when a test is about to fail.
const pingArrival = 5 * time.Second

// answerDelay is how long the slow collector holds a request before answering.
// It is long enough that a wrapper which did not call Wait would return first,
// and far inside the 300 ms Wait gives an upload under telemetrytest.
const answerDelay = 25 * time.Millisecond

// localCollector stands in for the telemetry collector. It counts the pings
// it is sent and checks the tool name; it never prints a request body.
type localCollector struct {
	pings     atomic.Int32
	answered  atomic.Int32
	wrongTool atomic.Bool
	arrived   chan struct{}
	delay     time.Duration // held before each answer; set before the first invoke
}

// newLocalCollector starts a collector on a local port and points the sender
// at it for the rest of the test, with a temporary HOME and with CI and
// DO_NOT_TRACK cleared (CI sets CI=true, which would otherwise silence every
// case). at is the sender's clock when the test begins.
//
// A release binary posts nothing itself: it records the use and starts
// `shll telemetry flush` in the background. Under telemetrytest.Isolate that
// upload runs inside the test's own process instead, so the collector sees
// the ping for a recorded use without a shll binary on PATH.
func newLocalCollector(t *testing.T, at time.Time) *localCollector {
	t.Helper()
	c := &localCollector{arrived: make(chan struct{}, 8)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Tool string `json:"tool"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Tool != wantTool {
			c.wrongTool.Store(true)
		}
		c.pings.Add(1)
		time.Sleep(c.delay)
		c.answered.Add(1)
		w.WriteHeader(http.StatusNoContent)
		c.arrived <- struct{}{}
	}))
	t.Cleanup(server.Close)
	// The clock moves before Isolate: Isolate records the notice as shown two
	// days before "now", and a ping is only due once that is in the past.
	telemetrytest.SetNow(t, func() time.Time { return at })
	telemetrytest.Isolate(t, server.URL)
	return c
}

// invoke drives one idea invocation through runWithPing, the function main
// calls. The command itself is a stub that returns exitCode; when a ping is
// expected the stub stays "running" until the collector has seen it, as a real
// command that outlives its ping would.
func (c *localCollector) invoke(t *testing.T, version string, args []string, exitCode int, expectPing bool) int {
	t.Helper()
	return runWithPing(version, args, func() int {
		if expectPing {
			select {
			case <-c.arrived:
			case <-time.After(pingArrival):
			}
		}
		return exitCode
	})
}

func TestRunWithPing_OncePerDay(t *testing.T) {
	day1 := time.Date(2026, time.March, 10, 9, 0, 0, 0, time.UTC)
	c := newLocalCollector(t, day1)

	steps := []struct {
		name      string
		at        time.Time
		wantTotal int32
	}{
		{"first run of the day sends", day1, 1},
		{"second run the same day sends nothing", day1.Add(14 * time.Hour), 1},
		{"first run of the next day sends again", day1.Add(16 * time.Hour), 2},
		{"second run of the next day sends nothing", day1.Add(30 * time.Hour), 2},
	}
	for _, step := range steps {
		at := step.at
		telemetrytest.SetNow(t, func() time.Time { return at })
		expectPing := step.wantTotal > c.pings.Load()
		c.invoke(t, releaseVersion, []string{"list"}, 0, expectPing)
		if got := c.pings.Load(); got != step.wantTotal {
			t.Fatalf("%s: %d pings so far, want %d", step.name, got, step.wantTotal)
		}
	}
	if c.wrongTool.Load() {
		t.Errorf("a ping did not carry the tool name %q", wantTool)
	}
}

// runWithPing must call Wait on the way out. Outside tests Wait returns at
// once, because the upload runs in another process. Under telemetrytest the
// upload runs in this process and Wait holds for it, which is what makes the
// call observable: the stub here returns at once and the collector answers
// late, so a wrapper that did not call Wait would return with the request
// unanswered and the day unsent.
func TestRunWithPing_WaitsForTheAnswer(t *testing.T) {
	c := newLocalCollector(t, time.Date(2026, time.March, 10, 9, 0, 0, 0, time.UTC))
	c.delay = answerDelay

	if code := c.invoke(t, releaseVersion, []string{"list"}, 0, false); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if got := c.answered.Load(); got != 1 {
		t.Fatalf("runWithPing returned with %d pings answered, want 1: it did not call Wait", got)
	}

	// The answer was recorded, so the day counts as sent. The clock moves an
	// hour on (same UTC day) first: an attempt that was never answered would
	// also hold the next one off, but only for 15 minutes.
	telemetrytest.SetNow(t, func() time.Time { return time.Date(2026, time.March, 10, 10, 0, 0, 0, time.UTC) })
	c.invoke(t, releaseVersion, []string{"list"}, 0, false)
	if got := c.pings.Load(); got != 1 {
		t.Errorf("%d pings on one day, want 1", got)
	}
}

func TestRunWithPing_WhatCounts(t *testing.T) {
	tests := []struct {
		name      string
		version   string
		args      []string
		env       map[string]string
		wantPings int32
	}{
		// Use: a person or an agent working with the backlog.
		{name: "release build listing ideas", version: releaseVersion, args: []string{"list"}, wantPings: 1},
		{name: "release build with a leading v", version: "v" + releaseVersion, args: []string{"add", "an idea"}, wantPings: 1},
		{name: "bare-text shorthand", version: releaseVersion, args: []string{"refactor auth middleware"}, wantPings: 1},
		{name: "bare text starting with the word version", version: releaseVersion, args: []string{"version", "bump"}, wantPings: 1},
		{name: "a persistent flag before a counted verb", version: releaseVersion, args: []string{"--system", "list"}, wantPings: 1},
		{name: "DO_NOT_TRACK=0 does not opt out", version: releaseVersion, args: []string{"list"}, env: map[string]string{"DO_NOT_TRACK": "0"}, wantPings: 1},

		// Off: the opt-out and development builds.
		{name: "DO_NOT_TRACK=1", version: releaseVersion, args: []string{"list"}, env: map[string]string{"DO_NOT_TRACK": "1"}},
		{name: "CI is set", version: releaseVersion, args: []string{"list"}, env: map[string]string{"CI": "true"}},
		{name: "development build (unstamped)", version: "dev", args: []string{"list"}},
		{name: "development build (git describe past a tag)", version: "v0.1.4-10-gb182415", args: []string{"list"}},

		// Housekeeping: another program asking the tool about itself.
		{name: "--version", version: releaseVersion, args: []string{"--version"}},
		{name: "--help on a subcommand", version: releaseVersion, args: []string{"list", "--help"}},
		{name: "shell-init", version: releaseVersion, args: []string{"shell-init", "zsh"}},
		{name: "completion request", version: releaseVersion, args: []string{"__complete", "li"}},
		{name: "help-dump", version: releaseVersion, args: []string{"help-dump"}},
		{name: "update", version: releaseVersion, args: []string{"update"}},
		{name: "-v", version: releaseVersion, args: []string{"-v"}},
		{name: "skill", version: releaseVersion, args: []string{"skill"}},
		{name: "skill after a persistent flag", version: releaseVersion, args: []string{"--system", "skill"}},
		{name: "skill after a persistent flag with a value", version: releaseVersion, args: []string{"-f", "notes.md", "skill"}},
		{name: "--help after bare text starting with the word version", version: releaseVersion, args: []string{"version", "--help"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newLocalCollector(t, time.Date(2026, time.March, 10, 9, 0, 0, 0, time.UTC))
			for key, value := range tt.env {
				t.Setenv(key, value)
			}
			c.invoke(t, tt.version, tt.args, 0, tt.wantPings > 0)
			if got := c.pings.Load(); got != tt.wantPings {
				t.Errorf("%d pings, want %d", got, tt.wantPings)
			}
			if c.wrongTool.Load() {
				t.Errorf("a ping did not carry the tool name %q", wantTool)
			}
		})
	}
}

// The ping must never change how the command exits: runWithPing returns the
// command's own exit code whether or not a ping went out.
func TestRunWithPing_ReturnsTheCommandExitCode(t *testing.T) {
	tests := []struct {
		name     string
		version  string
		args     []string
		exitCode int
		sends    bool
	}{
		{"success, ping sent", releaseVersion, []string{"list"}, 0, true},
		{"operational failure, ping sent", releaseVersion, []string{"show", "nope"}, 1, true},
		{"usage error, ping sent", releaseVersion, []string{"list", "--bogus"}, 2, true},
		{"success, development build", "dev", []string{"list"}, 0, false},
		{"usage error, housekeeping", releaseVersion, []string{"shell-init"}, 2, false},
		{"usage error, plumbing verb", releaseVersion, []string{"skill", "extra"}, 2, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newLocalCollector(t, time.Date(2026, time.March, 10, 9, 0, 0, 0, time.UTC))
			if got := c.invoke(t, tt.version, tt.args, tt.exitCode, tt.sends); got != tt.exitCode {
				t.Errorf("exit code = %d, want %d", got, tt.exitCode)
			}
			var want int32
			if tt.sends {
				want = 1
			}
			if got := c.pings.Load(); got != want {
				t.Errorf("%d pings, want %d", got, want)
			}
		})
	}
}

func TestCountsAsUse(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want bool
	}{
		{"no arguments", nil, true},
		{"add", []string{"add", "an idea"}, true},
		{"list", []string{"list", "--json"}, true},
		{"edit", []string{"edit", "qu1d", "new text"}, true},
		{"bare text that mentions a plumbing verb", []string{"skill issue in the parser"}, true},
		{"a plumbing verb as a later argument", []string{"add", "skill"}, true},
		{"skill", []string{"skill"}, false},
		{"skill with extra arguments", []string{"skill", "topics"}, false},
		{"skill after a boolean persistent flag", []string{"--main", "skill"}, false},
		{"skill after a persistent flag with a value", []string{"--file", "notes.md", "skill"}, false},
		{"skill as the value of a persistent flag", []string{"--file", "skill", "list"}, true},
		{"skill after the end-of-flags marker", []string{"--", "skill"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := countsAsUse(tt.args); got != tt.want {
				t.Errorf("countsAsUse(%q) = %v, want %v", tt.args, got, tt.want)
			}
		})
	}
}

func TestReportedArgs(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"no arguments", nil, nil},
		{"a subcommand", []string{"list", "--json"}, []string{"list", "--json"}},
		{"bare text", []string{"refactor auth"}, []string{"refactor auth"}},
		{"bare text starting with the word version", []string{"version", "bump"}, []string{"add", "version", "bump"}},
		{"the word version later in the text", []string{"bump", "version"}, []string{"bump", "version"}},
		{"the version flag", []string{"--version"}, []string{"--version"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := reportedArgs(tt.args)
			if len(got) != len(tt.want) {
				t.Fatalf("reportedArgs(%q) = %q, want %q", tt.args, got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("reportedArgs(%q) = %q, want %q", tt.args, got, tt.want)
				}
			}
		})
	}
}

// A plumbing verb that no longer names a subcommand would never match, so pin
// each one to the live command tree.
func TestPlumbingVerbsAreSubcommands(t *testing.T) {
	root := newRootCmd()
	for _, verb := range plumbingVerbs {
		cmd, _, err := root.Find([]string{verb})
		if err != nil || cmd == root || cmd.Name() != verb {
			t.Errorf("plumbing verb %q is not a subcommand of idea", verb)
		}
	}
}

// The Cobra resolution in countsAsUse earns its place only while the shared
// library misses a plumbing verb that follows a persistent flag. The library
// skips `skill` as the first argument on its own; if it ever learns the
// flag-first forms too, countsAsUse and plumbingVerbs cover nothing and must
// go.
func TestCountsAsUseCoversWhatTheLibraryDoesNot(t *testing.T) {
	for _, verb := range plumbingVerbs {
		if !telemetry.Housekeeping([]string{verb}) {
			t.Errorf("the shared library does not read %q as housekeeping when it comes first", verb)
		}
		flagFirst := [][]string{
			{"--system", verb},
			{"--file", "notes.md", verb},
		}
		for _, args := range flagFirst {
			if countsAsUse(args) {
				t.Errorf("countsAsUse(%q) = true, want false", args)
			}
			if telemetry.Housekeeping(args) {
				t.Errorf("the shared library reads %q as housekeeping; countsAsUse no longer covers it", args)
			}
		}
	}
}

// idea makes no network request: the shared library records the use and
// another program sends it. So the binary must not link an HTTP client or a
// TLS stack, which once added about 6 MB to it. Only the non-test
// dependencies are listed; the tests themselves use net/http for the local
// collector.
func TestBinaryLinksNoNetworkCode(t *testing.T) {
	cmd := exec.Command("go", "list", "-deps", "./cmd/idea")
	cmd.Dir = "../.." // the module root; tests run in src/cmd/idea
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -deps ./cmd/idea: %v", err)
	}
	deps := strings.Fields(string(out))
	if len(deps) == 0 {
		t.Fatal("go list -deps ./cmd/idea printed no packages")
	}
	for _, pkg := range deps {
		switch pkg {
		case "net/http", "crypto/tls":
			t.Errorf("the idea binary links %s", pkg)
		}
	}
}

// A shorthand word earns its entry only while the shared library reads it as
// housekeeping and idea has no subcommand of that name. If either stops being
// true (idea grows a `version` subcommand, say), the entry must go.
func TestShorthandWordsAreBareText(t *testing.T) {
	root := newRootCmd()
	for _, word := range shorthandWords {
		if !telemetry.Housekeeping([]string{word, "more text"}) {
			t.Errorf("the shared library does not read %q as housekeeping; drop it from shorthandWords", word)
		}
		if cmd, _, err := root.Find([]string{word, "more text"}); err != nil || cmd != root {
			t.Errorf("%q names a subcommand of idea, so it is not bare text; drop it from shorthandWords", word)
		}
	}
	if cmd, _, err := root.Find([]string{shorthandVerb, "text"}); err != nil || cmd == root || cmd.Name() != shorthandVerb {
		t.Errorf("shorthand verb %q is not a subcommand of idea", shorthandVerb)
	}
}
