package main

import (
	"github.com/sahil87/shll/src/telemetry"
)

// telemetryTool is the name idea reports itself under. It is one of the names
// on the collector's allowlist (the toolkit's telemetry contract v1), so it
// must stay exactly this string.
const telemetryTool = "idea"

// plumbingVerbs are the commands that mean another program is reading idea's
// embedded documentation rather than a person or an agent using the backlog:
//
//   - skill: `shll skill idea` runs `idea skill` and streams the bundle to an
//     agent before it decides whether to use the tool. It is the agent's
//     counterpart of `help`, and the toolkit's skill standard requires its
//     stderr to stay empty, which the one-time telemetry notice would break.
//
// The shared library's telemetry.Housekeeping skips `skill` too, but only as
// the first argument. idea's persistent flags may come before the verb
// (`idea --system skill`, `idea -f notes.md skill`), and the library does not
// know which flags take a value, so countsAsUse keeps the list for that form.
//
// Everything else (add, list, show, done, reopen, edit, rm, prune, promote,
// fmt, the bare-text shorthand) counts as use.
var plumbingVerbs = []string{"skill"}

// shorthandWords are words the shared library reads as housekeeping verbs when
// they come first, but which idea has no subcommand for. `idea version bump`
// is the bare-text shorthand: it adds the idea "version bump", so it is use.
var shorthandWords = []string{"version"}

// shorthandVerb is the subcommand the bare-text shorthand delegates to.
const shorthandVerb = "add"

// countsAsUse reports whether args (os.Args[1:]) is an invocation idea may
// report. It asks Cobra which command the arguments resolve to, as Execute
// will, so a persistent flag before the verb (`idea --system skill`) does not
// hide a plumbing command. That flag-first form is the one case the shared
// library does not cover; the library decides the rest: its own housekeeping
// list (which has `skill` and `-v` as a first argument), the once-a-day
// limit, development builds, CI, DO_NOT_TRACK, the opt-out and the notice.
func countsAsUse(args []string) bool {
	cmd, _, err := newRootCmd().Find(args)
	if err != nil {
		return true // unresolvable: leave the decision to the shared library
	}
	for _, verb := range plumbingVerbs {
		if cmd.Name() == verb {
			return false
		}
	}
	return true
}

// reportedArgs returns the arguments the shared library classifies. They are
// args unchanged, except that a bare-text idea starting with one of
// shorthandWords is spelled as the `add` it is, so the library does not take
// its first word for a housekeeping verb. Flags such as --help still apply.
func reportedArgs(args []string) []string {
	if len(args) == 0 {
		return args
	}
	for _, word := range shorthandWords {
		if args[0] == word {
			return append([]string{shorthandVerb}, args...)
		}
	}
	return args
}

// runWithPing wraps one invocation in the toolkit's usage record: it records
// the day's use (if one is due), runs the command, and returns the command's
// exit code unchanged. It is the only place idea touches telemetry, and the
// seam telemetry_test.go drives.
//
// idea makes no network request. telemetry.Start writes the use to a local
// file and starts `shll telemetry flush` as a detached background process,
// which sends the ping; without shll on PATH (or a running HexoKit daemon)
// the use is recorded and never sent. Wait has nothing to wait for outside
// tests: under telemetrytest the upload runs in the test's own process and
// Wait gives it up to 300 ms.
//
// The record never changes what the command prints or how it exits: the
// library reports no error and prints nothing apart from its one-time notice.
func runWithPing(version string, args []string, command func() int) int {
	var ping *telemetry.Run
	if countsAsUse(args) {
		ping = telemetry.Start(telemetryTool, version, reportedArgs(args))
	}
	code := command()
	ping.Wait() // safe on a nil *Run; returns at once outside tests
	return code
}
