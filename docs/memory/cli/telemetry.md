---
type: memory
description: "Usage telemetry in cmd/idea: invocation classification, the shared library's local record and background `shll telemetry flush`, state files, release eligibility, the no-network-code guard, and isolated wiring tests"
---

# Usage Telemetry

**Domain**: cli

## Overview

`idea` records eligible use at most once per UTC day through `github.com/sahil87/shll/src/telemetry` v0.2.0. `idea` makes no network request: the library writes the use to a local file and starts `shll telemetry flush` in the background, which sends the ping. A ping carries the tool name and version, OS and CPU architecture, install channel, and a random installation ID shared by the toolkit. Command arguments, paths, and backlog contents stay local. [Public usage counts](https://telemetry.hexokit.com)

## Requirements

### Requirement: Record the use and call `Wait` on every exit path

`main` calls `os.Exit(runWithPing(version, os.Args[1:], execute))`. In `cmd/idea/telemetry.go`, `runWithPing` MUST call `telemetry.Start(telemetryTool, version, reportedArgs(args))` when `countsAsUse(args)` is true. `telemetryTool` is the collector's allowlisted name `idea`, and `version` is the build stamp. `Start` returns at once. The wrapper then runs `execute() int`, which runs Cobra, prints `ERROR:` unless the error is marked `errSilent`, and returns 0 for success, 1 for an operational failure, or 2 for a usage error. The wrapper calls `Wait` before returning that code to `main`. `Wait` returns immediately for a nil run and, outside tests, for every run, because the upload happens in another process. Under `telemetrytest` the upload runs in the test's own process and `Wait` gives it at most 300 ms.

### Requirement: Send nothing from the `idea` process

`idea` MUST NOT make a network request for telemetry. On an eligible run, `telemetry.Start` writes the use (UTC day, version, install channel) as `pending` in `idea.json` and starts `shll telemetry flush` as a detached background process, which sends the ping. The library finds `shll` with `exec.LookPath`, starts it in its own session with stdin, stdout and stderr on the null device, and prints nothing whether or not it starts. The uploader is started at most once per day, and again only after 15 minutes while the use is unsent. A running HexoKit daemon sends recorded uses too.

Without `shll` on `PATH` and without a running HexoKit daemon, or with an `shll` too old to know `telemetry flush`, the use is recorded and never sent. A use that is not sent on its own UTC day is dropped.

The `idea` binary MUST NOT link `net/http` or `crypto/tls`. `TestBinaryLinksNoNetworkCode` runs `go list -deps ./cmd/idea` and fails if either package appears. Test binaries do link them: the tests run a local `httptest` collector, and `telemetrytest` imports the library's `upload` package.

#### Scenario: A use on a machine without shll

- **GIVEN** a release build, a notice shown more than 24 hours ago, no `shll` on `PATH` and no HexoKit daemon
- **WHEN** `idea list` runs
- **THEN** `idea.json` holds a `pending` use for the day, no process is started and no request is made, and the command prints and exits as it would without telemetry.

### Requirement: Classify backlog use and documentation retrieval

`countsAsUse` uses `newRootCmd().Find(args)` and compares the resolved command's name against `plumbingVerbs`, which contains only `skill`. The shared library's `Housekeeping` skips `skill` only as the first argument. The Cobra resolution covers the form the library does not: a persistent flag before the verb, as in `idea --system skill` and `idea -f notes.md skill`. `TestCountsAsUseCoversWhatTheLibraryDoesNot` pins that division and fails when the library reads those forms as housekeeping too, at which point `countsAsUse` and `plumbingVerbs` cover nothing. If resolution fails, the library still evaluates eligibility. The backlog verbs (`add`, `list`/`ls`, `show`, `done`, `reopen`, `edit`, `rm`, `prune`, `promote`, and `fmt`), bare-text shorthand, and bare `idea` are eligible under this check and subject to the shared library's rules. `idea -v` is not counted: the library reads a leading `-v` as housekeeping.

`reportedArgs` passes the invocation arguments through except when the first argument is in `shorthandWords`, which contains only `version`. `idea version bump` adds the idea `version bump` through the root's bare-text shorthand. The wrapper passes `add version bump` to the library's classifier so the leading word `version` does not trigger its housekeeping filter. The arguments still include any subsequent `--help` flag, and Cobra executes the original invocation.

#### Scenario: An agent retrieves the usage bundle

- **GIVEN** a release build on a terminal where the telemetry notice is due
- **WHEN** `shll skill idea` runs `idea skill`
- **THEN** the wrapper skips `telemetry.Start` and the command writes only the bundle to stdout, with empty stderr. [Skill subcommand](/cli/skill.md)

### Requirement: Apply the toolkit's telemetry rules

The shared module owns housekeeping, release eligibility, environment and stored opt-outs, the notice, daily deduplication, the local record, and starting the uploader. Payload construction and collector response handling run in the uploader, through the library's `upload` package, which `idea` does not import. The housekeeping filter recognizes `shell-init`, `completion`, `__complete`, `__completeNoDesc`, `help-dump`, `help`, `version`, `update`, and `skill` in the first argument, a leading `-v`, plus `--help`, `-h`, and `--version` before `--`. The library records nothing for development builds, a nonempty `CI`, a nonempty `DO_NOT_TRACK` value other than `0`, and the opt-out stored by `shll telemetry disable`. Each of these applies when the tool records and again when the uploader sends.

On an eligible run, the library shows its one-time notice on terminal stderr. Recording starts at least 24 hours after the notice is recorded. In the uploader, an unanswered request defers the next attempt for 15 minutes, acknowledgements and permanent payload rejections count toward the daily limit, and a retirement response disables sending for that version and older versions. [Shared library](https://github.com/shllai/shll-cli/tree/main/src/telemetry), [telemetry contract](https://github.com/shllai/shll-cli/blob/main/src/telemetry/contract-v1.md)

The fixed path `~/.config/shll/telemetry.json` stores the shared `install_id` and `disabled` setting. The state directory holds `notice.json` and `idea.json`. `idea.json` tracks the last UTC day sent, the pending use (its UTC day, version, install channel, and when the uploader was last started for it), an unanswered attempt, and collector retirement. State lives in `~/.local/state/shll/telemetry/` by default or `$XDG_STATE_HOME/shll/telemetry/` when `XDG_STATE_HOME` is absolute. The library uses companion lock files and can place a `telemetry.json.disabled` marker beside the config if disabling cannot obtain the config lock.

## Wiring tests

`cmd/idea/telemetry_test.go` drives `runWithPing` with a stub command. `telemetrytest.SetNow` sets the library clock before `telemetrytest.Isolate(t, server.URL)` points the upload at a local `httptest` collector, isolates the home and state, clears `CI` and `DO_NOT_TRACK`, and records the notice as already shown. Under `Isolate` the upload runs inside the test's own process in place of the background `shll telemetry flush`, so the collector sees the ping for a recorded use without a `shll` binary on `PATH`. The collector counts requests and checks the decoded `tool` against the literal `idea` without printing request bodies.

For expected pings, the stub waits for the collector to signal that it has handled the request. In `TestRunWithPing_WaitsForTheAnswer`, the stub returns immediately and the collector waits 25 ms to answer. The test checks that the answer is in by the time the wrapper returns, which holds only when the wrapper calls `Wait`. It then moves the clock ahead an hour, past the retry delay but within the same UTC day, and checks that another invocation sends nothing. The suite also covers the next UTC day, release and development stamps, opt-out and housekeeping (including `-v`), exit-code passthrough, how the live command tree classifies plumbing and shorthand, which forms the Cobra resolution covers beyond the library, and the binary's dependency list.

## Release eligibility and binary size

Reporting requires an `x.y.z` version stamp, with an optional leading `v`. The telemetry integration carries no release tag of its own. A tagged release distributes reporting-capable binaries to installed users. [Release pipeline](/release/pipeline.md)

The Linux/amd64 `CGO_ENABLED=0` build stamped `dev` measures about 7.9 MB (7,911,322 bytes on Go 1.27.4). The tool-side telemetry package links no network code, so the binary carries no HTTP or TLS stack.

## Design Decisions

### One wrapper around command execution

**Decision**: `runWithPing` wraps the invocation, `execute` returns its code, and `main` calls `os.Exit` once.
**Why**: Success, operational failure, and usage error all pass through the same `Start` and `Wait` pair. Tests can drive the wrapper in process.
**Rejected**: Deferring `Wait` in `main` because `os.Exit` skips defers. Waiting at each exit call makes a new exit path easy to miss.
*Introduced by*: 261206-7vn7-telemetry-ping

### Treat `skill` as plumbing for telemetry

**Decision**: `idea skill` records no use.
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
**Why**: Cobra handles persistent flags and their values, which the library's first-argument rule cannot: it does not know which of `idea`'s flags take a value. The prefix gives the shared classifier the effective verb while retaining flags such as `--help`.
**Rejected**: Relying on the library's own `skill` rule would count `idea --system skill` and could print the notice on a command whose stderr must stay empty. A `PersistentPreRun` hook would record the use after parsing and move it out of the wrapper. Passing nil arguments for bare text would hide `--help` from the library.
*Introduced by*: 261206-7vn7-telemetry-ping

### Let test commands outlive expected pings

**Decision**: Expected-ping stubs usually wait for the local collector. One immediate-return test uses a delayed answer.
**Why**: The usual cases exercise classification and daily state without depending on the 300 ms that `Wait` gives an in-process upload under load. The immediate-return case verifies that the wrapper calls `Wait`.
**Rejected**: Returning immediately in every stub would put every expected request inside that 300 ms window.
*Introduced by*: 261206-7vn7-telemetry-ping

### Share telemetry policy across the toolkit

**Decision**: The telemetry library is a pinned, standard-library-only Go module shared by the toolkit.
**Why**: Eligibility, opt-out, notices, and response handling are a privacy promise that must be identical across the toolkit. The module adds no transitive dependencies and supports the repo's Go 1.22 directive.
**Rejected**: Per-tool implementations could diverge on the privacy rules.
*Introduced by*: 261206-7vn7-telemetry-ping

### Keep network code out of the binary

**Decision**: `idea` records its use locally and leaves sending to `shll telemetry flush` or the HexoKit daemon. A test fails if the binary links `net/http` or `crypto/tls`.
**Why**: The HTTP and TLS stacks add about 6 MB to a binary of under 8 MB, and a request made by the tool needs a wait at exit. A local record costs neither, and `shll` and the HexoKit daemon already carry a network stack.
**Rejected**: Sending from the `idea` process counts a machine that has neither `shll` nor the daemon, at the cost of the larger binary and the exit wait for every user.
*Introduced by*: the move to telemetry library v0.2.0 (direct change, no fab change folder)
