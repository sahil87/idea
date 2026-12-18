---
description: "Self-update subcommand (`idea update`): delegation to `shll update idea`, install-origin detection (`shll` + Homebrew `/Cellar/`), standalone Homebrew fallback with no-deadline brew safety, `DelegatedExitError` exit-code propagation, and `--skip-brew-update` compatibility flag"
type: memory
---

# `idea update` Subcommand

`idea update` upgrades the running binary in place. The cobra wrapper lives at `src/cmd/idea/update.go` (with exit-code mapping in `src/cmd/idea/main.go`); the behavior lives at `src/internal/idea/update.go`. The split follows Constitution Principle IV — `cmd/idea` contains only flag wiring, help text, and exit-code/error mapping, while `internal/idea` owns install-origin detection, subprocess invocation, and version comparison.

## Purpose and Decision Matrix

`func Update(currentVersion string, skipBrewUpdate bool, out, errOut io.Writer) error` implements the `shll standards update` invocation contract (261216-et2p):

1. **Unmanaged binary (neither `shll`-managed nor Homebrew `/Cellar/`):** writes manual-update guidance (`idea <ver> was not installed via shll or Homebrew.` + `just local-install` pointer) to `out`, leaves `errOut` empty, invokes neither `shll` nor `brew`, and returns `nil` (exit `0`). This covers dev builds and manual installs regardless of whether `shll` is on `PATH`.
2. **Managed binary (`shll`-managed or Homebrew `/Cellar/`) with `shll` on `PATH`:** delegates up to `shll update idea` (`runShllUpdate`), inheriting `os.Stdin`/`os.Stdout`/`os.Stderr` directly. Delegating Homebrew-installed binaries when `shll` is present lets `shll` migrate legacy tap installs onto direct GitHub Release installs. Non-zero exit codes return `*DelegatedExitError` so `cmd/idea` propagates `shll`'s exit code without duplicate error framing.
3. **Homebrew `/Cellar/` binary with `shll` absent from `PATH`:** runs the standalone Homebrew fallback (`runBrewUpdate`: `brew update --quiet` unless `skipBrewUpdate`, `brew info --json=v2 sahil87/tap/idea`, version compare, and `brew upgrade sahil87/tap/idea`).
4. **`shll`-managed binary (not `/Cellar/`) with `shll` absent from `PATH`:** writes an actionable hint (`idea update: shll not found on PATH. Ensure ~/.local/share/shll/bin is on PATH or reinstall shll from https://shll.ai/install.`) to `errOut` and returns an error wrapping `exec.ErrNotFound` (261218-9lpv).

`idea` reports eligible use, and the shared sender treats `update` as a housekeeping verb so `idea update` sends no ping. See [Usage telemetry](/cli/telemetry.md).

## Install-Origin Detection

Two detectors classify the running binary:

- **`isShllInstalled()`** resolves `os.Executable()` and its `filepath.EvalSymlinks` target, delegating to pure helpers `isShllPath(p, shllHome)` and `isUnderShllHome(p, shllHome)`. A binary is `shll`-managed when either the raw or resolved path contains `/shll/bin/` or `/shll/libexec/`, or resides under `$SHLL_HOME/bin/` or `$SHLL_HOME/libexec/` (also checking `filepath.EvalSymlinks(SHLL_HOME)` for symlinked roots).
- **`isBrewInstalled()`** resolves `os.Executable()` through `filepath.EvalSymlinks` and checks for `/Cellar/` (e.g. `/opt/homebrew/bin/idea` → `.../Cellar/idea/<version>/bin/idea`).

Path-resolution errors return `false` defensively so an unknown binary falls back to manual-update guidance rather than invoking a package manager blindly.

## The `--skip-brew-update` Flag

`update` registers a local boolean flag `--skip-brew-update` (default `false`) in `updateCmd()`. It is a local flag on `update`, not a root persistent flag.

- **Under `shll` delegation:** accepted as a compatibility no-op (not forwarded to `shll`) so older `shll` releases calling `idea update --skip-brew-update` succeed without an unknown-flag error.
- **Under the standalone Homebrew fallback:** skips only the internal `brew update --quiet` tap-metadata refresh; `brew info`, the up-to-date short-circuit, and `brew upgrade` still run.

## Formula Reference and Version Comparison (Homebrew Fallback)

Every `brew` invocation uses the fully-qualified tap constant `brewFormula = "sahil87/tap/idea"` (targeting the frozen `sahil87/homebrew-tap` legacy migration bridge) to prevent collisions with any core formula.

`normalizeVersion(v string) string` strips a single leading `"v"` for byte-equality comparison between the tag-stamped binary version (`vX.Y.Z`) and `brew info --json=v2`'s `formulae[0].versions.stable` (`X.Y.Z`).

## No-Deadline Brew-Safety Contract

All three Homebrew fallback subprocesses (`brew update --quiet`, `brew info --json=v2 sahil87/tap/idea`, `brew upgrade sahil87/tap/idea`) run under `context.Background()` via `execCommandContext` — never a deadline-carrying or cancellable context. Per `shll standards update`, no code path may send `SIGKILL` to `brew` mid-transaction (`unlink`/`link` interruption corrupts the keg). Ctrl-C (`SIGINT`) remains the user's escape hatch.

## I/O Routing and Error / Exit-Code Mapping

- **Wrapper messages** (manual-update hint, Homebrew progress lines) write to `out`; missing-tool hints (`shll not found on PATH`, `brew not found on PATH`) write to `errOut`.
- **`shll update idea` and `brew upgrade`** inherit `os.Stdin`/`os.Stdout`/`os.Stderr` directly so tty-aware progress renders cleanly.
- **`brew update` and `brew info`** capture output/stderr so `runBrewUpdate` can parse JSON and include diagnostic detail in returned errors.
- **Silent errors and exit codes (`cmd/idea`):**
  - Missing `shll` or `brew` returns an `exec.ErrNotFound`-wrapping error after writing its hint to `errOut`; `cmd/idea/update.go` maps `errors.Is(err, exec.ErrNotFound)` to `errSilent` (exit `1`, no extra `ERROR:` line).
  - Non-zero exits from `shll update idea` return `*idea.DelegatedExitError{Code, Err}` (with non-positive signal codes clamped to `1`). `cmd/idea/update.go` maps `*idea.DelegatedExitError` to `&exitCodeError{code, err: errSilent}`, which `execute()` in `src/cmd/idea/main.go` returns verbatim without printing a redundant `ERROR:` prefix.
  - Captured `brew update` and `brew info` errors are **not** `*idea.DelegatedExitError`, so `execute()` prints their `ERROR: ...` diagnostics to stderr as usual.

## Test Seams and Coverage

Four package-level indirection vars sit in `src/internal/idea/update.go` (`execCommandContext`, `brewInstalled`, `shllInstalled`, `lookPath`), restored via `stubUpdateSeams(t)` in `src/internal/idea/update_test.go`. Table-driven unit tests cover `isShllPath` (including symlinked `SHLL_HOME`), `shll` delegation for both `shll`-managed and brew-managed installs, `--skip-brew-update` no-op vs. Homebrew fallback, `*DelegatedExitError` propagation, brew fallback error preservation, missing-`shll` handling, unmanaged dev-build degradation, and the non-cancellable / no-deadline brew `ctx` contract. `TestUpdate_ShllDelegationCLI` in `src/cmd/idea/main_test.go` exercises the compiled binary end-to-end inside real `shll/bin/` and `Cellar/` temp directories.

## Design Decisions

### Remove Deadlines on Brew Subprocesses Rather Than Adding SIGTERM+Grace Bounds
**Decision**: Pass `context.Background()` to every brew subprocess rather than a timeout with SIGTERM + grace.
**Why**: `shll standards update` requires that no code path send `SIGKILL` to `brew`; Go's `cmd.Cancel` + `WaitDelay` still escalates to `SIGKILL` after grace expires. Treating all three brew calls uniformly keeps the contract simple and verifiable.
**Rejected**: `SIGTERM` + `WaitDelay` grace bound (still escalates to `SIGKILL`); `HOMEBREW_NO_GITHUB_API=1` (unnecessary without a timeout).
*Introduced by*: 260719-6gjq-update-version-standards-conformance

### Isolate Delegated `shll` Exit Codes with `DelegatedExitError` and `exitCodeError`
**Decision**: Return `*idea.DelegatedExitError` from `runShllUpdate` (clamping non-positive codes to `1`) and map only that type in `cmd/idea/update.go` to `cmd/idea`-local `exitCodeError{code, err: errSilent}`, handled by `execute()` in `src/cmd/idea/main.go`.
**Why**: Keeps exit-code policy in `cmd/idea` (Constitution Principle IV), propagates `shll`'s exit code verbatim without duplicate `ERROR:` lines, and prevents `errors.As(..., &exec.ExitError)` from accidentally silencing captured `brew update` / `brew info` errors on the standalone Homebrew fallback.
**Rejected**: Matching raw `*exec.ExitError` in `cmd/idea/update.go` (silences `%w`-wrapped brew fallback failures); formatting `shll` exit errors as plain strings in `internal/idea` (flattens exit codes to `1` and double-prints `ERROR:`).
*Introduced by*: 261216-et2p-shll-update-delegate-checksums

## Cross-references

- Release pipeline that publishes platform tarballs and `checksums.txt`: [pipeline](/release/pipeline.md).
- Source-tree placement (`cmd/idea/update.go`, `internal/idea/update.go`, `internal/idea/update_test.go`): [structure](/cli/structure.md).
- Constitution Principles IV, V, and Toolkit Standards in `fab/project/constitution.md`.
