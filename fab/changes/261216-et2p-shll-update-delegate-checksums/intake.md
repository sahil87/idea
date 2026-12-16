# Intake: Delegate `idea update` to `shll` and Upload Release `checksums.txt`

**Change**: 261216-et2p-shll-update-delegate-checksums
**Created**: 2026-12-16

## Origin

> Execute step U4 (Flip idea update to delegate up to shll update idea + upload checksums.txt in .github/workflows/release.yml) of the plan at /home/sahil/code/sahil87/hexokit/fab/plans/sahil/26-12-16-fast-host-link-and-direct-install.md. Read the whole plan first (Decisions and Rules bind you), then implement only the U4 Brief.

Initiated via `/fab-new` (one-shot, bound by the cross-repo plan `/home/sahil/code/sahil87/hexokit/fab/plans/sahil/26-12-16-fast-host-link-and-direct-install.md` — Decisions Already Taken and Step U4 Brief — and the published `shll standards update` and `shll standards install-composition` contracts).

## Why

1. **Direct GitHub Release installs replaced Homebrew as the primary `shll` backend (Plan `S1` / `RS1`).** Today `idea update` only recognizes Homebrew `/Cellar/` installs and invokes `brew update`/`brew info`/`brew upgrade`. For users installed via `shll`'s direct layout (`~/.local/share/shll/bin/idea` -> `../libexec/idea/current/idea`), `idea update` wrongly reports that `idea` was not installed via Homebrew and refuses to upgrade.
2. **Legacy Homebrew users need seamless migration.** When `shll` is present on `PATH`, even a Homebrew-installed `idea` should delegate up to `shll update idea` so `shll` installs the direct SHA256-verified binary into `shll/bin` and cleans up the legacy `sahil87/tap/idea` formula without duplicating download/verification logic inside `idea`.
3. **Fail-closed checksum verification requires `checksums.txt` on GitHub Releases.** `shll` verifies every release tarball against the GitHub API asset digest first and falls back to a `checksums.txt` release asset whenever the GitHub API is rate-limited (`versions.json` fallback). Missing digests fail closed, and `.github/workflows/release.yml` currently publishes only `dist/*.tar.gz` without `checksums.txt`.
4. **Backward compatibility must stay intact.** Hosts without `shll` that still have a standalone Homebrew `/Cellar/` install must continue working via the existing brew fallback (preserving the no-deadline brew-safety contract), and older `shll` releases passing `--skip-brew-update` to `idea update` must not fail with an unknown-flag error.

## What Changes

### 1. `idea update` Delegation and Install-Origin Detection (`src/internal/idea/update.go`)

Add shll-managed install detection and flip `Update` to delegate up to `shll update idea` when `shll` is on `PATH`:

- **Install-origin detection:**
  - Keep `isBrewInstalled()` checking `filepath.EvalSymlinks(os.Executable())` for `/Cellar/`.
  - Add `isShllInstalled()` (backed by a pure testable helper `isShllPath(path, shllHome string) bool`) checking both `os.Executable()` and its `filepath.EvalSymlinks` target:
    - Returns `true` if `filepath.ToSlash(p)` contains `/shll/libexec/` or `/shll/bin/`.
    - Also returns `true` when `SHLL_HOME` is non-empty and `p` sits inside `<SHLL_HOME>/bin` or `<SHLL_HOME>/libexec` (after cleaning/resolving symlinks on `SHLL_HOME` as well).
- **Testable package seams** (extending the existing `execCommandContext` / `brewInstalled` pattern, no command-runner abstraction):
  ```go
  var (
      execCommandContext = exec.CommandContext
      brewInstalled      = isBrewInstalled
      shllInstalled      = isShllInstalled
      lookPath           = exec.LookPath
  )
  ```
- **Decision matrix in `Update(currentVersion string, skipBrewUpdate bool, out, errOut io.Writer) error`:**
  1. **Neither shll-managed nor brew-managed (dev build / hand-placed binary):**
     - Write manual-update guidance to `out`:
       ```
       idea <currentVersion> was not installed via shll or Homebrew.
       Upgrade it however you installed it (for a manual build, run: just local-install).
       ```
     - Return `nil` (exit `0`), invoking neither `shll` nor `brew`.
  2. **Managed (`shllInstalled() || brewInstalled()`) AND `shll` found via `lookPath("shll")`:**
     - Delegate up to `shll`:
       ```go
       cmd := execCommandContext(context.Background(), shllPath, "update", "idea")
       cmd.Stdin = os.Stdin
       cmd.Stdout = os.Stdout
       cmd.Stderr = os.Stderr
       ```
     - `--skip-brew-update` is accepted as a no-op (not passed to `shll`).
     - Stream stdio directly and return `cmd.Run()`'s error (if any) directly so `cmd/idea` propagates `shll`'s exact exit code.
  3. **Managed AND `shll` NOT found on `PATH`:**
     - **If `brewInstalled()`:** run the existing Homebrew fallback verbatim (`brew update --quiet` unless `skipBrewUpdate`, `brew info --json=v2 sahil87/tap/idea`, version compare, `brew upgrade sahil87/tap/idea`), strictly preserving the no-deadline / non-cancellable `context.Background()` brew-safety contract at every brew call site.
     - **If `shllInstalled()` (and not `brewInstalled()`):** write an actionable hint to `errOut`:
       ```
       idea update: shll not found on PATH. Ensure ~/.local/share/shll/bin is on PATH or reinstall shll from https://hexokit.com.
       ```
       and return `fmt.Errorf("shll not found on PATH: %w", exec.ErrNotFound)` (mapped to `errSilent`, exit `1`, symmetrical with `brew not found on PATH`).

### 2. Cobra Wrapper & Exit-Code Propagation (`src/cmd/idea/update.go`, `src/cmd/idea/main.go`)

- **Preserve `shll`'s exit code cleanly without duplicate error framing:**
  - Introduce a small cmd-local error type (e.g., `exitCodeError{code int, err error}` with `Unwrap()`) or inspect `*exec.ExitError` in `cmd/idea/update.go` / `execute()` in `src/cmd/idea/main.go`.
  - When `idea.Update(...)` returns an `*exec.ExitError` from `shll update idea`, `updateCmd()` wraps it with `errSilent` and `exitErr.ExitCode()` (since `shll` already streamed its diagnostics to stderr), and `execute()` returns that exact exit code without printing a redundant `ERROR: exit status N` line.
  - Keep `errors.Is(err, exec.ErrNotFound)` -> `errSilent` (exit `1`) for both `brew not found` and `shll not found`.
- **Keep `--skip-brew-update` flag and update help text:**
  - Retain `cmd.Flags().BoolVar(&skipBrewUpdate, "skip-brew-update", false, ...)` so older `shll` releases calling `idea update --skip-brew-update` continue to work without an unknown-flag error.
  - Update `Short`, `Long`, and flag description in `src/cmd/idea/update.go` to accurately describe delegation to `shll update idea`, the standalone Homebrew `/Cellar/` fallback, dev-build degradation, and `--skip-brew-update` as a compatibility flag (no-op under `shll`, skips `brew update` under the Homebrew fallback).

### 3. Release Workflow `checksums.txt` Asset (`.github/workflows/release.yml`)

- Right after cross-compiling and tarring the four `dist/idea-{os}-{arch}.tar.gz` archives in `.github/workflows/release.yml`, generate `dist/checksums.txt` per `shll standards update`:
  ```bash
  (cd ../dist && LC_ALL=C sha256sum idea-*.tar.gz > checksums.txt)
  ```
- Attach `dist/checksums.txt` alongside `dist/*.tar.gz` in the `Create GitHub Release` (`softprops/action-gh-release`) step:
  ```yaml
  files: |
    dist/*.tar.gz
    dist/checksums.txt
  ```
- Keep the `Update Homebrew tap` step unchanged for legacy Homebrew transition compatibility.

### 4. Unit Tests (`src/internal/idea/update_test.go`, `src/cmd/idea/main_test.go`)

- Add table-driven tests in `src/internal/idea/update_test.go` covering:
  - `isShllPath`: standard `.../shll/bin/idea`, `.../shll/libexec/idea/<ver>/idea`, `SHLL_HOME`-rooted `bin` and `libexec`, `/Cellar/` (false), arbitrary `/usr/local/bin/idea` (false).
  - Delegation to `shll update idea` for shll-managed binaries (with `skipBrewUpdate` false and true — asserts `shll update idea` is called, `brew` is not called, `--skip-brew-update` is not forwarded).
  - Delegation to `shll update idea` for Homebrew-managed binaries when `shll` is on `PATH` (migration path — asserts `shll` is called and `brew` is not called).
  - Non-zero exit code propagation from `shll update idea` (helper exits non-zero -> returns `*exec.ExitError` with matching exit code).
  - Standalone Homebrew fallback when `lookPath("shll")` fails (`exec.ErrNotFound`) and `brewInstalled() == true` — verifies `--skip-brew-update` behavior and pins the no-deadline / non-cancellable `ctx` brew-safety contract.
  - Shll-managed binary with `shll` absent from `PATH` — asserts stderr hint and `errors.Is(err, exec.ErrNotFound)`.
  - Unmanaged / dev binary (`shllInstalled == false`, `brewInstalled == false`, even when `shll` IS on `PATH`) — prints manual-update guidance to `out`, empty `errOut`, returns `nil`, invokes neither `shll` nor `brew`.
- Add a cmd-level test verifying `execute()` propagates `exitCodeError` exit codes cleanly without printing `ERROR:`.
- Keep existing `telemetry_test.go` (`update` housekeeping test) and `help_dump_test.go` passing.

### 5. User-Facing Docs & Skill Sync (`README.md`, `docs/site/install.md`, `docs/site/skill.md`, `src/cmd/idea/skill/skill.md`)

- Update `idea update` descriptions in `README.md`, `docs/site/install.md`, and `docs/site/skill.md` so they no longer claim `idea update` is Homebrew-only (reflecting `shll update idea` delegation + Homebrew fallback, compliant with `install-composition` Policy B — no per-formula `brew install` instructions, absolute `https://` external links).
- Run `./scripts/sync-skill.sh` to keep embedded `src/cmd/idea/skill/skill.md` byte-identical to `docs/site/skill.md` (passing `skill_test.go` drift and 150-line budget guards).

## Affected Memory

- `cli/update`: (modify) Document flipped delegation to `shll update idea`, `isShllInstalled()` detection, `SHLL_HOME` support, exit-code propagation, standalone Homebrew `/Cellar/` fallback, updated `--skip-brew-update` compatibility semantics, and expanded test seams
- `release/pipeline`: (modify) Document `dist/checksums.txt` generation (`LC_ALL=C sha256sum idea-*.tar.gz > checksums.txt`) and attachment to GitHub Releases in `.github/workflows/release.yml`

## Impact

- **Go source:** `src/internal/idea/update.go`, `src/internal/idea/update_test.go`, `src/cmd/idea/update.go`, `src/cmd/idea/main.go`, `src/cmd/idea/main_test.go`
- **CI/Release:** `.github/workflows/release.yml`
- **Docs & embedded skill:** `README.md`, `docs/site/install.md`, `docs/site/skill.md`, `src/cmd/idea/skill/skill.md`
- **Dependencies:** None (standard library + existing cobra only; Constitution Dependency Discipline preserved)
- **Telemetry:** `update` remains a housekeeping verb sending no ping (`src/cmd/idea/telemetry_test.go`)

## Open Questions

None — all behavioral contracts are explicitly specified by the cross-repo plan (Decisions Already Taken + U4 Brief) and `shll standards update` / `install-composition`.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Delegate to `shll update idea` when `shll` is on `PATH` and binary is shll-managed (`shll/libexec` or `shll/bin`) or Homebrew-installed (`/Cellar/`), streaming stdio and returning `shll`'s exit code | Explicitly mandated by plan U4 Brief and `shll standards update` § Invocation contract | S:95 R:90 A:95 D:95 |
| 2 | Certain | Retain `--skip-brew-update` as a local flag on `idea update` (no-op when delegating to `shll`, skips `brew update --quiet` on the standalone Homebrew fallback) | Explicitly mandated by plan U4 Brief and `shll standards update` § Compatibility flag `--skip-brew-update` | S:95 R:95 A:95 D:95 |
| 3 | Certain | Generate `dist/checksums.txt` with `LC_ALL=C sha256sum idea-*.tar.gz > checksums.txt` and attach it alongside `dist/*.tar.gz` in `.github/workflows/release.yml` | Explicitly mandated by plan U4 Brief and `shll standards update` § Release artifacts & `checksums.txt` | S:95 R:95 A:95 D:95 |
| 4 | Certain | Preserve the existing no-deadline / non-cancellable `context.Background()` brew-safety contract on the standalone `/Cellar/` fallback path | Mandated by `shll standards update` § Brew-handling safety and pinned by `docs/memory/cli/update.md` and `update_test.go` | S:90 R:90 A:95 D:95 |
| 5 | Certain | Also recognize `SHLL_HOME` (`$SHLL_HOME/bin`, `$SHLL_HOME/libexec`) in `isShllInstalled()` in addition to `/shll/bin/` and `/shll/libexec/` path segments | `shll standards install-composition` specifies `SHLL_HOME` overrides the root layout; supporting both prevents false dev-build fallbacks under custom `SHLL_HOME` | S:75 R:90 A:90 D:85 |
| 6 | Certain | When binary is shll-managed (`isShllInstalled()`) and `shll` is missing from `PATH`, print an actionable hint to stderr and exit 1 via `errSilent` (wrapping `exec.ErrNotFound`) | Symmetrical with the existing `brew not found on PATH` handling for brew-managed binaries; distinguishes broken managed installs from unmanaged dev builds (which exit 0) | S:70 R:85 A:85 D:75 |
| 7 | Certain | Update `README.md`, `docs/site/install.md`, `docs/site/skill.md`, and sync `src/cmd/idea/skill/skill.md` alongside `cmd/idea/update.go` help text | Constitution § Toolkit Standards requires checking CLI help, README, and `docs/site/` against `shll standards`; keeping docs aligned prevents drift and satisfies `skill_test.go` | S:75 R:90 A:85 D:80 |

7 assumptions (7 certain, 0 confident, 0 tentative, 0 unresolved).
