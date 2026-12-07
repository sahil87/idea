# Intake: Telemetry Ping

**Change**: 261206-7vn7-telemetry-ping
**Created**: 2026-12-06

## Origin

Adopted from the branch `261206-7vn7-telemetry-ping` (created as the worktree branch `telemetry-ping` from `origin/main` at `b182415`; no PR yet). The code was authored off-pipeline and is being brought in via `/fab-adopt`: this intake and the plan are reconstructed from the branch diff, and review, hydrate and ship run for real.

The work was requested as one brief, one-shot, by an orchestrating agent acting for the maintainer, who was not available at the confirmation checkpoint; the facts in the brief are treated as confirmed. The brief, in summary:

> Add the shared telemetry ping to the `idea` CLI. Every tool in the HexoKit toolkit reports, at most once per UTC day it is used, that it ran: its name, version, the machine's OS and CPU type, how it was installed, and a random ID shared by the tools on that machine. The rules live in one Go library that each tool imports (`github.com/sahil87/shll/src/telemetry` v0.1.0, standard library only). In `main`, start the ping with tool name exactly `idea` and the ldflags-stamped version, and call `Wait` on every path that ends the process, behind one small function a test can drive. Skip only invocations that are clearly plumbing. Make no other behaviour change. Test through the tool's own wiring function. Add a short Telemetry note to the README. No real ping may ever be sent; no merge, no tag, no release.

Public references read while authoring: the library's README, source and `contract-v1.md` (in the module cache and at <https://github.com/sahil87/shll/tree/main/src/telemetry>), and the toolkit standards `readme-extraction`, `pr-evidence`, `skill`, `version` and `config-home` (`shll standards <name>`, and the copies on `sahil87/shll` `main` where the installed `shll` v0.3.4 predates the telemetry revisions).

## Why

1. **Problem.** The toolkit has no measure of which tools are used, on what platforms, at which versions. Each tool reporting "I ran today" is the smallest signal that answers it, and the public numbers are published at <https://telemetry.hexokit.com>. `idea` is one of the eight tools on the collector's allowlist and did not report.
2. **Consequence of not doing it.** `idea` would be the gap in the toolkit's numbers, and its users would be the only ones the one-time notice (printed by whichever toolkit tool runs first) describes inaccurately: the notice names `idea` as a sender.
3. **Why a shared library, and why the new dependency is justified.** The telemetry rules (when to ping, the opt-out, the notice, the response handling) must be identical in all eight tools and are a privacy promise to users. They therefore live in one shared, dependency-free library rather than in eight copies that could drift apart: one place to audit, one place to fix. `idea` imports that library and adds only two calls and its own short list of plumbing verbs. This is the justification the constitution's Dependency Discipline clause asks for; it is not convenience. The library is standard-library-only (`go 1.21`), so it adds no transitive dependency and does not move `idea`'s `go 1.22` directive.

## What Changes

### 1. `src/go.mod`, `src/go.sum` — the shared sender as a direct dependency

`github.com/sahil87/shll/src/telemetry v0.1.0` joins the direct `require` block (with its two `go.sum` lines). No other requirement changes; the `go 1.22` directive is unchanged. The module's test helper package `telemetrytest` is imported from test files only.

### 2. `src/cmd/idea/telemetry.go` (new) — the wiring function and what counts as use

```go
const telemetryTool = "idea"

var plumbingVerbs = []string{"skill"}
var shorthandWords = []string{"version"}
const shorthandVerb = "add"

func countsAsUse(args []string) bool            // false only when Cobra resolves args to a plumbing command
func reportedArgs(args []string) []string       // args, with "add" put first when args[0] is a shorthand word
func runWithPing(version string, args []string, command func() int) int
```

`runWithPing` is the only place `idea` touches telemetry. It calls `telemetry.Start(telemetryTool, version, reportedArgs(args))` when `countsAsUse(args)`, runs `command`, calls `Wait()` on the returned `*telemetry.Run` (safe on nil; at most 300 ms), and returns the command's exit code unchanged.

`countsAsUse` asks Cobra which command the arguments resolve to (`newRootCmd().Find(args)`, the resolution `Execute` uses), so a persistent flag before the verb (`idea --system skill`, `idea -f notes.md skill`) does not hide a plumbing command.

`reportedArgs` covers the one place the library's first-argument rule misreads `idea`: the library treats a first argument `version` as a housekeeping verb, but `idea` has no `version` subcommand, so `idea version bump` is the bare-text shorthand and adds the idea "version bump". Such an invocation is handed to the library as `add version bump`, so it counts, while `--help` after it is still seen. (Both points came out of the diff-only review.)

Everything else is the library's decision and is not re-implemented: at most one ping per UTC day; nothing from a development build (version not `x.y.z`, a leading `v` accepted, so `git describe` output past a tag such as `v0.1.4-10-gb182415` is a development build); nothing when `CI` is set, when `DO_NOT_TRACK` is set to anything but `0`, or after `shll telemetry disable`; nothing until 24 hours after the one-time notice (printed once to stderr, only when stderr is a terminal); and nothing for the library's housekeeping list (`shell-init`, `completion`, `__complete`, `__completeNoDesc`, `help-dump`, `help`, `version`, `update` as first argument, and `--help`/`-h`/`--version` anywhere before `--`).

**Invocations not counted, beyond the library's list: `skill`.** `shll skill idea` runs `idea skill` and streams the embedded bundle to an agent before it decides whether to use the tool. It is the agent's counterpart of `help` (which the library already skips), it is made by another program on the user's behalf, and the toolkit's `skill` standard requires its stderr to be empty on success, which the one-time notice would break on a terminal. So an invocation that resolves to the `skill` command starts no ping.

**Counted** (a person or an agent using the backlog): `add`, `list`/`ls`, `show`, `done`, `reopen`, `edit`, `rm`, `prune`, `promote`, `fmt`, the bare-text shorthand, and also bare `idea` with no arguments and `idea -v` (neither is made by another program; the brief's rule is "when unsure, count it").

### 3. `src/cmd/idea/main.go` — one exit path

`main()` becomes `os.Exit(runWithPing(version, os.Args[1:], execute))`. The former body of `main` moves into `execute() int`, which runs the cobra tree, prints the `ERROR:` line exactly as before, and returns the exit code (0 success, 1 operational failure, 2 usage error) instead of calling `os.Exit`. That was the only `os.Exit` in the repository, so every path that ends the process now passes through `Wait`. No command's stdout, stderr or exit code changes.

### 4. `src/cmd/idea/telemetry_test.go` (new) — tests through `runWithPing`

All cases run under `telemetrytest.Isolate(t, server.URL)` against a local `httptest` server (temporary `HOME`, `CI` and `DO_NOT_TRACK` cleared, notice recorded as shown), with the clock moved by `telemetrytest.SetNow`. The stub command outlives its ping when one is expected, so the 300 ms wait cannot make a case flaky. The local collector counts requests and checks the `tool` field; it never prints a request body.

- `TestRunWithPing_OncePerDay`: a release version sends once; a second run the same UTC day sends nothing; the first run of the next day sends again.
- `TestRunWithPing_WaitsForTheAnswer`: a command that returns at once, against a collector that answers 25 ms late; `runWithPing` must not return before the answer, and the day must then count as sent. This is the case that fails if `Wait` is not called.
- `TestRunWithPing_WhatCounts` (table): release builds (`1.2.3`, `v1.2.3`), the bare-text shorthand, bare text starting with the word `version`, a persistent flag before a counted verb and `DO_NOT_TRACK=0` send; `DO_NOT_TRACK=1`, `CI=true`, `dev`, `v0.1.4-10-gb182415`, `--version`, `list --help`, `shell-init zsh`, `__complete`, `help-dump`, `update`, `skill`, `--system skill`, `-f notes.md skill` and `version --help` send nothing.
- `TestRunWithPing_ReturnsTheCommandExitCode` (table): exit codes 0, 1 and 2 pass through with and without a ping.
- `TestCountsAsUse` and `TestReportedArgs` (tables), `TestPlumbingVerbsAreSubcommands` (each plumbing verb names a live subcommand) and `TestShorthandWordsAreBareText` (each shorthand word is read as housekeeping by the library and is not an `idea` subcommand, so the entry is removed the day either stops being true).
- The local collector compares the payload's tool name with the literal `idea`, not with the constant under test.

### 5. `README.md` — a Telemetry section

A final `## Telemetry` section: what is sent and what is not, what sends nothing, that `shll telemetry disable` turns it off for the machine and `DO_NOT_TRACK=1` for a command or shell, where the stored opt-out, the ID and the send markers live (including the `$XDG_STATE_HOME` form), and absolute links to <https://telemetry.hexokit.com> and the contract (<https://github.com/sahil87/shll/blob/main/src/telemetry/contract-v1.md>). Checked against the `readme-extraction` standard: it sits above no footer heading (the README has none), uses absolute links only, and names only commands and flags that exist.

### 6. Rules checked, with no constitution or standards edit needed

- **Dependency Discipline** ("Direct dependencies SHOULD be limited to the standard library plus `github.com/spf13/cobra`. New dependencies require justification in the change spec"): the clause is a SHOULD with a justification path, already used once for `golang.org/x/term`. The justification is § Why item 3. The dependency is a justified exception, not a violation, so the constitution is not amended.
- **Build Reproducibility**: unchanged. The build is still plain `go build` with `-ldflags '-X main.version=...'`; the new module is pinned in `go.sum`; no codegen, no timestamps.
- **State outside the backlog**: the sender keeps `~/.config/shll/telemetry.json` (install ID and opt-out) and small send markers under `~/.local/state/shll/telemetry/` (`$XDG_STATE_HOME` honoured). Neither `fab/project/constitution.md`, `code-quality.md` nor `code-review.md` has a rule about state outside the backlog (Principle I concerns the backlog file itself, which this change does not touch). The toolkit's `config-home` standard, which the constitution's Toolkit Standards clause binds, already records this file as conforming (fixed `$HOME/.config/shll/` path, droppable state under `$XDG_STATE_HOME`) and names `DO_NOT_TRACK` and `CI` as its one deliberate departure from the "env is bootstrap only" rule: they can only turn sending off. The `principles` page records the same carve-out for statelessness. Nothing to amend here.
- **Principle IV** (logic in `internal/idea`, not `cmd/`): the wiring is process orchestration and invocation classification, a `cmd/` concern like the existing exit-code policy; `internal/idea` is untouched.

### 7. Not changed

No command, flag, help text, output format or exit code. No `docs/site/**` or `docs/specs/**` page. No release, tag or version bump: telemetry stays off for users until a release is cut, which needs the maintainer's explicit decision.

## Affected Memory

- `cli/telemetry`: (new) the usage ping wiring in `cmd/idea` — `runWithPing`/`execute`, the tool name, what counts as use and the `plumbingVerbs` list with the reason for `skill`, what the shared library decides, the files it keeps, the test seam (`telemetrytest.Isolate`/`SetNow`, the local collector, the outliving stub command), the binary-size cost, and the design decisions.
- `cli/structure`: (modify) layout gains `telemetry.go`/`telemetry_test.go`; `main()` is `os.Exit(runWithPing(version, os.Args[1:], execute))` with `execute() int` holding the exit-code mapping; direct dependencies gain `github.com/sahil87/shll/src/telemetry` with its justification.
- `cli/skill`: (modify) `idea skill` starts no ping, which keeps its stderr-empty contract.
- `cli/update`: (modify) the sentence saying the update command involves "no telemetry" is scoped so it stays true: `update` is a housekeeping verb and sends nothing, while the tool as a whole now reports use.
- `release/pipeline`: (modify) the stamped version decides whether a build reports: only an `x.y.z` release stamp sends, so a `git describe` build past a tag is silent and cutting a release is what turns reporting on.

## Impact

- **Code**: `src/cmd/idea/main.go` (+10/−2), new `src/cmd/idea/telemetry.go` (about 85 lines), new `src/cmd/idea/telemetry_test.go` (about 300 lines), `src/go.mod` (+1), `src/go.sum` (+2). `internal/idea` untouched.
- **Docs**: `README.md` (+6).
- **Binary size**: the linux/amd64 binary built with `CGO_ENABLED=0 go build -ldflags "-X main.version=dev"` grows from 7,764,528 bytes at `b182415` to 13,807,601 bytes with this change (+6,043,073 bytes, about +78%). The sender uses `net/http`, which links the HTTP and TLS stacks `idea` did not carry before.
- **Runtime**: a counted invocation of a release build may wait up to 300 ms at exit, once per UTC day, while its ping finishes; an unanswered request keeps the next attempt away for 15 minutes. `--version` stays purely local (housekeeping), so the `version` standard's 2-second, no-network rule holds.
- **Observable**: on the first counted run of a release build on a machine, with stderr on a terminal, the library prints its one-time notice to stderr and records `notice.json` under `~/.local/state/shll/telemetry/`. This is the only observable difference; the PR carries Before/After evidence for it.
- **Tests**: `just test` (`cd src && go test ./...`), `gofmt -l .` and `go vet ./...` pass locally, including with `CI=true` set as in the CI workflow.

## Open Questions

None blocking. For the maintainer's attention at PR review: whether `idea skill` should count (assumption 4), and the binary-size cost of the shared sender (assumption 8).

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Tool name is exactly `idea`; the version passed is `main.version`; the library is pinned at `v0.1.0` | Stated in the brief; `idea` is on the contract's allowlist; `version` is the only ldflags-stamped variable | S:95 R:90 A:95 D:95 |
| 2 | Certain | Both calls sit in `runWithPing(version, args, command)`, and `execute() int` replaces the `os.Exit` in `main` | The brief asks for one small function a test can drive and `Wait` on every exit path; `main.go` held the only `os.Exit` | S:90 R:90 A:90 D:85 |
| 3 | Certain | No constitution amendment: the dependency is a justified exception under Dependency Discipline | The clause is a SHOULD with a per-change justification path, used before for `golang.org/x/term`; memory already describes it as "per-change justification rather than a hard cap" | S:80 R:85 A:80 D:75 |
| 4 | Confident | `skill` is plumbing and starts no ping | Run by `shll skill idea` on an agent's behalf; documentation retrieval like `help`; the `skill` standard requires empty stderr. A one-line change either way if the maintainer prefers to count it | S:55 R:90 A:65 D:55 |
| 5 | Confident | Bare `idea` (prints help) and `idea -v` are counted | Neither is made by another program; the brief says to count when unsure and to skip only clear plumbing | S:60 R:90 A:65 D:60 |
| 6 | Certain | The sender's files outside the backlog need no rule change in this repo | No repo rule covers them; the binding `config-home` and `principles` standards already record the telemetry file, its droppable state and the `DO_NOT_TRACK`/`CI` departure | S:75 R:85 A:80 D:80 |
| 7 | Confident | PR evidence is a by-hand Before/After transcript, not `No evidence:` | The one-time stderr notice and the `notice.json` file are observable under the `pr-evidence` standard; the repo has no `just demo` recipe yet | S:70 R:90 A:80 D:70 |
| 8 | Confident | The binary-size growth (7.76 MB to 13.81 MB) is accepted as the cost of the shared sender | Inherent to importing a library that uses `net/http`; the alternative (a hand-rolled sender per tool) is what the shared library exists to avoid. Reported in the PR for the maintainer | S:60 R:70 A:60 D:70 |
| 9 | Certain | Tests never reach the real collector: every case runs under `telemetrytest.Isolate` against a local server | Required by the brief; it is the only way to move the endpoint, and CI sets `CI=true` | S:95 R:90 A:95 D:95 |
| 10 | Certain | No release, tag, version bump or merge is part of this change | Stated in the brief; a release is what turns reporting on for users | S:95 R:85 A:95 D:95 |

10 assumptions (6 certain, 4 confident, 0 tentative, 0 unresolved).
