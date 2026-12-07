package main

import (
	"github.com/sahil87/shll/src/telemetry"
)

// telemetryTool is the name idea reports itself under. It is one of the names
// on the collector's allowlist (the toolkit's telemetry contract v1), so it
// must stay exactly this string.
const telemetryTool = "idea"

// plumbingVerbs are the commands, beyond the shared library's own
// telemetry.Housekeeping list (shell-init, completion, help-dump, help,
// version, update and the --help/-h/--version flags), that mean another
// program is reading idea's embedded documentation rather than a person or an
// agent using the backlog:
//
//   - skill: `shll skill idea` runs `idea skill` and streams the bundle to an
//     agent before it decides whether to use the tool. It is the agent's
//     counterpart of `help`, and the toolkit's skill standard requires its
//     stderr to stay empty, which the one-time telemetry notice would break.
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
// hide a plumbing command. The shared library decides the rest: its own
// housekeeping list, the once-a-day limit, development builds, CI,
// DO_NOT_TRACK, the opt-out and the notice.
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

// runWithPing wraps one invocation in the toolkit's usage ping: it starts the
// day's ping (if one is due), runs the command, gives the ping its bounded
// wait (at most 300 ms), and returns the command's exit code unchanged. It is
// the only place idea touches telemetry, and the seam telemetry_test.go drives.
//
// The ping never changes what the command prints or how it exits: the library
// reports no error and prints nothing apart from its one-time notice.
func runWithPing(version string, args []string, command func() int) int {
	var ping *telemetry.Run
	if countsAsUse(args) {
		ping = telemetry.Start(telemetryTool, version, reportedArgs(args))
	}
	code := command()
	ping.Wait() // safe on a nil *Run
	return code
}
