# Plan: Telemetry Ping

**Change**: 261206-7vn7-telemetry-ping
**Intake**: `intake.md`

> Adopted change — code authored off-pipeline. Apply was skipped; this plan is reverse-engineered from the branch diff to feed hydrate.

## Requirements

### Dependency

`idea` requires the toolkit's shared telemetry sender, `github.com/sahil87/shll/src/telemetry` at `v0.1.0`, as a direct dependency. The module is standard-library-only, so nothing else enters the module graph and the `go 1.22` directive stays as it is. Its `telemetrytest` package is imported from test files only. The justification the constitution's Dependency Discipline clause asks for is in the intake: the rules for when to ping, the opt-out, the notice and the response handling must be identical in all eight toolkit tools and are a privacy promise, so they exist once in a shared library and not as a copy per tool.

### Wiring in `cmd/idea`

`telemetry.go` holds everything `idea` adds. `runWithPing(version, args, command)` starts the day's ping through `telemetry.Start` with the tool name `idea` (the `telemetryTool` constant), runs the command, gives the ping its bounded wait through `Wait`, and returns the command's exit code unchanged. It is the only place the tool touches telemetry.

`main` is one line: it exits with the result of `runWithPing(version, os.Args[1:], execute)`. `execute` holds what `main` used to do (run the cobra tree, print the `ERROR:` line unless the error is silent, map usage errors to exit 2 and other failures to exit 1) and returns the code where `main` used to call `os.Exit`. Since that was the only `os.Exit` in the repository, every path that ends the process now waits for the ping first. No command prints or exits differently.

### What counts as use

The shared library decides almost everything: at most one ping per UTC day, nothing from a development build, nothing when `CI` is set or `DO_NOT_TRACK` is set to anything but `0`, nothing after `shll telemetry disable`, nothing until 24 hours after its one-time notice, and nothing for its own housekeeping list (shell-init, completion, help-dump, help, version, update, and the help and version flags).

`idea` adds one verb of its own to that list, in `plumbingVerbs`: `skill`. `countsAsUse` asks Cobra which command the arguments resolve to, the way `Execute` does, and returns false when that command is a plumbing verb; `runWithPing` then starts no ping at all. Resolving through Cobra means a persistent flag before the verb (`idea --system skill`) does not hide it. `idea skill` is how `shll skill idea` hands the embedded usage bundle to an agent; it is documentation retrieval made by another program, and the toolkit's skill standard requires its stderr to stay empty, which the one-time notice would break.

Everything else counts: adding, listing, showing, completing, reopening, editing, removing, pruning, promoting and formatting ideas, the bare-text shorthand, bare `idea`, and `idea -v`.

One correction is made to what the library is told. The library reads a first argument `version` as a housekeeping verb, but `idea` has no `version` subcommand: `idea version bump` is the bare-text shorthand and adds an idea. `reportedArgs` puts `add` in front of such arguments (the words in `shorthandWords`) before they reach the library, so the invocation counts and a `--help` after it is still honoured.

### Tests

`telemetry_test.go` drives `runWithPing` with a stub command against a local `httptest` server, always under `telemetrytest.Isolate` (temporary home, `CI` and `DO_NOT_TRACK` cleared, endpoint moved to the local server) with the clock set through `telemetrytest.SetNow`. When a ping is expected, the stub command waits until the local collector has seen it, so the 300 ms exit wait cannot make a case fail under load. The collector counts requests and checks the tool name without printing a request body.

The cases: a release version sends once per UTC day and again the next day; a command that returns at once still waits for a collector that answers late, and the day then counts as sent; release versions with and without a leading `v`, the bare-text shorthand, bare text starting with the word `version`, a persistent flag before a counted verb and `DO_NOT_TRACK=0` send; `DO_NOT_TRACK=1`, `CI=true`, an unstamped build, a `git describe` build past a tag, `--version`, `--help` on a subcommand, `shell-init`, a completion request, `help-dump`, `update`, `skill` (also after a persistent flag) and `version --help` send nothing; exit codes 0, 1 and 2 pass through with and without a ping; `countsAsUse` and `reportedArgs` are pinned by tables; every plumbing verb must name a live subcommand; and every shorthand word must be one the library reads as housekeeping and `idea` has no subcommand for. The collector checks the tool name against the literal `idea`.

### README

The README ends with a Telemetry section: what is sent, what never is, which invocations send nothing, how to turn it off (`shll telemetry disable` for the machine, `DO_NOT_TRACK=1` for a command or shell), where the stored opt-out, the ID and the send markers live, and absolute links to the public numbers and to the contract. It follows the readme-extraction standard (absolute links, only real commands and flags, above no footer heading).

### Rules checked

The constitution is not amended. Dependency Discipline is a SHOULD with a per-change justification path and the justification is recorded. Build Reproducibility is unaffected: the build is still plain `go build` with the one `-X main.version` flag, and the new module is pinned in `go.sum`. No rule in the constitution, `code-quality.md` or `code-review.md` covers state outside the backlog; the toolkit's config-home and principles standards, which bind this repo, already record the sender's files and its `DO_NOT_TRACK`/`CI` environment switches as the one carve-out.

### Design Decisions

#### One wiring function, exit code returned

**Decision**: `runWithPing` wraps the whole invocation and `execute` returns the exit code; `main` calls `os.Exit` once.
**Why**: `Wait` must run on every path that ends the process, including the exit 1 and exit 2 paths, and a test must be able to drive the two calls without spawning a process.
**Rejected**: a deferred `Wait` in `main` (skipped by `os.Exit`); calling `Wait` before each `os.Exit` (easy to miss on a future path).
*Introduced by*: 261206-7vn7-telemetry-ping

#### `skill` is plumbing

**Decision**: `idea skill` starts no ping.
**Why**: it is run by `shll skill idea` on an agent's behalf to read documentation, like `help`; and the skill standard's empty-stderr rule would be broken by the one-time notice.
**Rejected**: counting it, which would count agents that read the bundle and never use the backlog, and would let the notice appear on a contract-bound command.
*Introduced by*: 261206-7vn7-telemetry-ping

#### The plumbing check stays in `cmd/`

**Decision**: `countsAsUse` and `plumbingVerbs` live in `cmd/idea/telemetry.go`.
**Why**: classifying an invocation is a CLI-surface concern, like the exit-code policy already in `cmd/`; `internal/idea` stays free of it (Principle IV).
**Rejected**: a helper in `internal/idea`, which knows nothing about subcommand names.
*Introduced by*: 261206-7vn7-telemetry-ping

#### Plumbing is decided by the command Cobra resolves

**Decision**: `countsAsUse` resolves the arguments with `newRootCmd().Find(args)` and compares the resolved command's name with `plumbingVerbs`; `reportedArgs` spells a bare-text idea that starts with a `shorthandWords` entry as the `add` it is.
**Why**: matching the raw first argument misread two invocations: `idea --system skill` (a flag hid the verb) and `idea version bump` (bare text the library took for its `version` verb). Cobra's own resolution knows which flags take a value, so no flag table is duplicated.
**Rejected**: starting the ping from a `PersistentPreRun` hook (the ping would start after flag parsing and outside the one wiring function); passing `nil` to `Start` for bare text (a `--help` after it would then count).
*Introduced by*: 261206-7vn7-telemetry-ping

#### Stub command that outlives its ping

**Decision**: in tests the stub command waits for the local collector to see an expected ping before returning. One case, `TestRunWithPing_WaitsForTheAnswer`, does the opposite on purpose: the command returns at once and the collector answers 25 ms late.
**Why**: `Wait` abandons a ping after 300 ms; a loaded CI runner could otherwise turn a correct wiring into a failed test. The one fast-command case is what proves `Wait` is called at all.
**Rejected**: an immediately returning stub everywhere, which leaves every request inside the 300 ms window.
*Introduced by*: 261206-7vn7-telemetry-ping

## Tasks

- [x] Adopted: implementation authored outside the pipeline (see branch `261206-7vn7-telemetry-ping`).

## Acceptance

- [x] Adopted: code already authored; a diff-only review runs in this pipeline.

## Notes

- Binary size, linux/amd64, `CGO_ENABLED=0 go build -ldflags "-X main.version=dev"`: 7,764,528 bytes before, 13,807,601 bytes after. The sender's `net/http` use links the HTTP and TLS stacks.
- A release is what turns reporting on for users. This change cuts none.

## Deferred Findings

- should-fix — `docs/memory/cli/structure.md:44` — During hydrate, add the shared sender to the direct dependencies and update the exit mapping described at lines 262 and 340. `execute` now returns the code and `main` exits after `runWithPing` waits. Also scope the telemetry statement in `docs/memory/cli/update.md:12` to the `update` command.

## Assumptions

0 assumptions.
