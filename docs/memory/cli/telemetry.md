---
type: memory
description: "Usage pings in cmd/idea, including invocation classification, the shared sender, local state, release eligibility, and isolated wiring tests"
---

# Usage Telemetry

**Domain**: cli

## Overview

`idea` reports eligible use at most once per UTC day through `github.com/sahil87/shll/src/telemetry` v0.1.0. A ping carries the tool name and version, OS and CPU architecture, install channel, and a random installation ID shared by the toolkit. Command arguments, paths, and backlog contents stay local. [Public usage counts](https://telemetry.hexokit.com)

## Requirements

### Requirement: Give the usage ping time to finish before exit

`main` calls `os.Exit(runWithPing(version, os.Args[1:], execute))`. In `cmd/idea/telemetry.go`, `runWithPing` MUST call `telemetry.Start(telemetryTool, version, reportedArgs(args))` when `countsAsUse(args)` is true. `telemetryTool` is the collector's allowlisted name `idea`, and `version` is the build stamp. The sender runs alongside `execute() int`, which runs Cobra, prints `ERROR:` unless the error is marked `errSilent`, and returns 0 for success, 1 for an operational failure, or 2 for a usage error. The wrapper calls `Wait` before returning that code to `main`. `Wait` returns immediately for a nil run and gives an active ping at most 300 ms to finish.

### Requirement: Classify backlog use and documentation retrieval

`countsAsUse` uses `newRootCmd().Find(args)` and compares the resolved command's name against `plumbingVerbs`, which contains only `skill`. This covers both `idea --system skill` and `idea -f notes.md skill`. If resolution fails, the sender still evaluates eligibility. The backlog verbs (`add`, `list`/`ls`, `show`, `done`, `reopen`, `edit`, `rm`, `prune`, `promote`, and `fmt`), bare-text shorthand, bare `idea`, and `idea -v` are eligible under this check and subject to the shared sender's rules.

`reportedArgs` passes the invocation arguments through except when the first argument is in `shorthandWords`, which contains only `version`. `idea version bump` adds the idea `version bump` through the root's bare-text shorthand. The wrapper passes `add version bump` to the sender's classifier so the leading word `version` does not trigger its housekeeping filter. The arguments still include any subsequent `--help` flag, and Cobra executes the original invocation.

#### Scenario: An agent retrieves the usage bundle

- **GIVEN** a release build on a terminal where the telemetry notice is due
- **WHEN** `shll skill idea` runs `idea skill`
- **THEN** the wrapper skips `telemetry.Start` and the command writes only the bundle to stdout, with empty stderr. [Skill subcommand](/cli/skill.md)

### Requirement: Apply the toolkit's sender rules

The shared module owns housekeeping, release eligibility, environment and stored opt-outs, the notice, daily deduplication, payload construction, and collector response handling. Its housekeeping filter recognizes `shell-init`, `completion`, `__complete`, `__completeNoDesc`, `help-dump`, `help`, `version`, and `update` in the first argument, plus `--help`, `-h`, and `--version` before `--`. It suppresses pings for development builds, a nonempty `CI`, a nonempty `DO_NOT_TRACK` value other than `0`, and the opt-out stored by `shll telemetry disable`.

On an eligible run, the sender shows its one-time notice on terminal stderr. Sending starts at least 24 hours after the notice is recorded. An unanswered request defers the next attempt for 15 minutes. Acknowledgements and permanent payload rejections count toward the daily limit. A retirement response disables sending for that version and older versions. [Shared sender](https://github.com/sahil87/shll/tree/main/src/telemetry), [telemetry contract](https://github.com/sahil87/shll/blob/main/src/telemetry/contract-v1.md)

The fixed path `~/.config/shll/telemetry.json` stores the shared `install_id` and `disabled` setting. The state directory holds `notice.json` and `idea.json`, which tracks the last UTC day sent, pending attempts, and collector retirement. State lives in `~/.local/state/shll/telemetry/` by default or `$XDG_STATE_HOME/shll/telemetry/` when `XDG_STATE_HOME` is absolute. The sender uses companion lock files and can place a `telemetry.json.disabled` marker beside the config if disabling cannot obtain the config lock.

## Wiring tests

`cmd/idea/telemetry_test.go` drives `runWithPing` with a stub command. `telemetrytest.SetNow` sets the sender clock before `telemetrytest.Isolate(t, server.URL)` points the sender at a local `httptest` collector, isolates the home and state, clears `CI` and `DO_NOT_TRACK`, and records the notice as already shown. The collector counts requests and checks the decoded `tool` against the literal `idea` without printing request bodies.

For expected pings, the stub waits for the collector to signal that it has handled the request. In `TestRunWithPing_WaitsForTheAnswer`, the stub returns immediately and the collector waits 25 ms to answer. The test checks that the answer is in by the time the wrapper returns. It then moves the clock ahead an hour, past the retry delay but within the same UTC day, and checks that another invocation sends nothing. The suite also covers the next UTC day, release and development stamps, opt-out and housekeeping, exit-code passthrough, and how the live command tree classifies plumbing and shorthand.

## Release eligibility and binary size

Reporting requires an `x.y.z` version stamp, with an optional leading `v`. The telemetry integration carries no release tag of its own. A tagged release distributes reporting-capable binaries to installed users. [Release pipeline](/release/pipeline.md)

The recorded Linux/amd64 `CGO_ENABLED=0` build stamped `dev` measures 13,807,601 bytes against a 7,764,528-byte baseline. The sender adds 6,043,073 bytes (about 78%) by linking the standard library HTTP and TLS stacks (7vn7).

## Design Decisions

### One wrapper around command execution

**Decision**: `runWithPing` wraps the invocation, `execute` returns its code, and `main` calls `os.Exit` once.
**Why**: Success, operational failure, and usage error all pass through the bounded wait. Tests can drive the wrapper in process.
**Rejected**: Deferring `Wait` in `main` because `os.Exit` skips defers. Waiting at each exit call makes a new exit path easy to miss.
*Introduced by*: 261206-7vn7-telemetry-ping

### Treat `skill` as plumbing for telemetry

**Decision**: `idea skill` skips the shared sender.
**Why**: `shll skill idea` retrieves documentation on an agent's behalf, and the skill standard requires empty stderr on success.
**Rejected**: Counting retrieval would include agents that only read the bundle and could print the notice on stderr.
*Introduced by*: 261206-7vn7-telemetry-ping

### Classify invocations in `cmd/idea`

**Decision**: `countsAsUse` and `plumbingVerbs` live in `cmd/idea/telemetry.go`.
**Why**: Invocation classification and exit-code policy belong to the CLI layer under Constitution Principle IV.
**Rejected**: Putting the check in `internal/idea` would make the backlog package depend on CLI subcommand names.
*Introduced by*: 261206-7vn7-telemetry-ping

### Use Cobra resolution and pass shorthand as `add`

**Decision**: `countsAsUse` uses Cobra's `Find` for plumbing, and `reportedArgs` prefixes `add` for bare text beginning with a word in `shorthandWords`.
**Why**: Cobra handles persistent flags and their values. The prefix gives the shared classifier the effective verb while retaining flags such as `--help`.
**Rejected**: A `PersistentPreRun` hook would start the ping after parsing and move it out of the wrapper. Passing nil arguments for bare text would hide `--help` from the sender.
*Introduced by*: 261206-7vn7-telemetry-ping

### Let test commands outlive expected pings

**Decision**: Expected-ping stubs usually wait for the local collector. One immediate-return test uses a delayed answer.
**Why**: The usual cases exercise classification and daily state without depending on the 300 ms exit window under load. The immediate-return case verifies that the wrapper waits.
**Rejected**: Returning immediately in every stub would put every expected request inside that exit window.
*Introduced by*: 261206-7vn7-telemetry-ping

### Share sender policy across the toolkit

**Decision**: The telemetry sender is a pinned, standard-library-only Go module shared by the toolkit.
**Why**: Eligibility, opt-out, notices, and response handling are a privacy promise that must be identical across the toolkit. The module adds no transitive dependencies and supports the repo's Go 1.22 directive.
**Rejected**: Per-tool senders could diverge on the privacy rules.
*Introduced by*: 261206-7vn7-telemetry-ping
