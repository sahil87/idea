# Plan: Delegate `idea update` to `shll` and Upload Release `checksums.txt`

**Change**: 261216-et2p-shll-update-delegate-checksums
**Intake**: `intake.md`

## Requirements

### CLI: `idea update` Delegation & Fallback

#### R1: Install-Origin Detection and `shll update idea` Delegation
`internal/idea` SHALL detect shll-managed binaries (under `/shll/bin/`, `/shll/libexec/`, or `$SHLL_HOME/{bin,libexec}` via `os.Executable()` and `filepath.EvalSymlinks`) alongside existing Homebrew `/Cellar/` detection. When the running binary is either shll-managed or Homebrew-managed and `shll` is found on `PATH`, `Update` SHALL delegate up to `shll update idea` with inherited stdin/stdout/stderr, treat `--skip-brew-update` as a no-op (not forwarded to `shll`), and return `shll`'s exit result.

- **GIVEN** `idea` is installed under `~/.local/share/shll/bin/idea` (or `.../shll/libexec/idea/<ver>/idea`, or `$SHLL_HOME/{bin,libexec}`) and `shll` is on `PATH`
- **WHEN** `idea update` or `idea update --skip-brew-update` runs
- **THEN** `Update` invokes `<shllPath> update idea` with inherited `os.Stdin`/`os.Stdout`/`os.Stderr`
- **AND** `brew` is never invoked and `--skip-brew-update` is not forwarded

- **GIVEN** `idea` is installed under `/Cellar/` (Homebrew) and `shll` is on `PATH`
- **WHEN** `idea update` runs
- **THEN** `Update` delegates to `<shllPath> update idea` so `shll` migrates the binary to direct installs
- **AND** `brew` is never invoked by `idea`

#### R2: Standalone Homebrew Fallback, Missing-`shll` Handling, and Unmanaged Degradation
When `shll` is NOT on `PATH`:
- If the binary is Homebrew-managed (`/Cellar/`), `Update` SHALL fall back to the existing Homebrew flow (`brew update --quiet` unless `skipBrewUpdate`, `brew info --json=v2 sahil87/tap/idea`, `brew upgrade sahil87/tap/idea`) using `context.Background()` at every brew call site (no deadline, non-cancellable).
- If the binary is shll-managed (and not Homebrew-managed), `Update` SHALL write an actionable stderr hint to `errOut` and return an error wrapping `exec.ErrNotFound`.
- Regardless of `shll` on `PATH`, if the binary is neither shll-managed nor Homebrew-managed (dev build or hand-placed binary), `Update` SHALL write manual-update guidance to `out`, leave `errOut` empty, invoke neither `shll` nor `brew`, and return `nil` (exit `0`).

- **GIVEN** `idea` is installed under `/Cellar/` and `shll` is not on `PATH`
- **WHEN** `idea update` runs (with or without `--skip-brew-update`)
- **THEN** `Update` runs the Homebrew fallback (`brew update --quiet` only when `--skip-brew-update` is false, then `brew info` and `brew upgrade` when outdated) with non-cancellable, no-deadline `context.Background()`

- **GIVEN** `idea` is installed under `shll/bin` or `shll/libexec` and `shll` is not on `PATH`
- **WHEN** `idea update` runs
- **THEN** `Update` writes an actionable missing-`shll` hint to `errOut` and returns an error wrapping `exec.ErrNotFound`

- **GIVEN** `idea` is a dev build outside `shll/` and `/Cellar/`
- **WHEN** `idea update` runs (whether `shll` is on `PATH` or not)
- **THEN** `Update` prints manual-update guidance to `out`, leaves `errOut` empty, invokes neither `shll` nor `brew`, and returns `nil`

#### R3: Cobra Command Surface and Exit-Code Propagation
`src/cmd/idea/update.go` SHALL retain the `--skip-brew-update` local boolean flag, update `Short`/`Long`/flag descriptions to document `shll` delegation and the Homebrew fallback, map `exec.ErrNotFound` to `errSilent`, and propagate any `*exec.ExitError` from `shll update idea` through `execute()` in `src/cmd/idea/main.go` with `shll`'s exact exit code and no redundant `ERROR:` stderr line.

- **GIVEN** `shll update idea` exits with non-zero status code `N`
- **WHEN** `idea update` runs via `execute()`
- **THEN** `execute()` returns exit code `N`
- **AND** `main` does not print an extra `ERROR:` line to stderr (since `shll` already streamed stderr)

- **GIVEN** an older `shll` binary invokes `idea update --skip-brew-update`
- **WHEN** cobra parses the command arguments
- **THEN** `--skip-brew-update` is accepted without error and appears in `idea update --help`

### Release: Checksum Manifest Asset

#### R4: Generate and Upload `checksums.txt` on GitHub Releases
`.github/workflows/release.yml` SHALL generate `dist/checksums.txt` covering all four cross-compiled `idea-{os}-{arch}.tar.gz` tarballs via `LC_ALL=C sha256sum idea-*.tar.gz > checksums.txt` and attach `dist/checksums.txt` alongside `dist/*.tar.gz` in the `Create GitHub Release` (`softprops/action-gh-release`) step, while keeping the `Update Homebrew tap` step intact.

- **GIVEN** `.github/workflows/release.yml` runs the `Cross-compile` step
- **WHEN** all four `dist/idea-{os}-{arch}.tar.gz` archives are produced
- **THEN** `dist/checksums.txt` is generated with `LC_ALL=C sha256sum idea-*.tar.gz > checksums.txt`
- **AND** `softprops/action-gh-release` uploads both `dist/*.tar.gz` and `dist/checksums.txt`

### Docs & Toolkit Standards

#### R5: Align Docs and Embedded Skill Bundle with Toolkit Standards
`README.md`, `docs/site/install.md`, and `docs/site/skill.md` SHALL accurately describe `idea update` delegating to `shll update idea` (with standalone Homebrew fallback) while remaining compliant with `shll standards install-composition` Policy B (no per-formula `brew install` instructions, absolute `https://` external links), and `src/cmd/idea/skill/skill.md` SHALL be synced via `./scripts/sync-skill.sh` so `skill_test.go` passes.

- **GIVEN** `docs/site/skill.md` is updated to describe `idea update` accurately
- **WHEN** `./scripts/sync-skill.sh` runs and `go test ./...` executes
- **THEN** `src/cmd/idea/skill/skill.md` is byte-identical to `docs/site/skill.md`, remains within the 150-line budget, and all `skill_test.go` guards pass

### Design Decisions

#### Propagate `shll` Exit Codes via `exitCodeError` in `cmd/idea`
**Decision**: Introduce a small `cmd/idea`-local `exitCodeError{code int, err error}` (wrapping `errSilent`) in `src/cmd/idea/main.go`, mapped in `src/cmd/idea/update.go` when `errors.As(err, &exitErr)` matches `*exec.ExitError` from `shll`.
**Why**: Keeps exit-code policy strictly inside `cmd/idea` (Constitution Principle IV), propagates `shll`'s exact exit code per `shll standards update`, and avoids printing a redundant `ERROR: exit status N` line after `shll` has already streamed stderr directly to the user.
**Rejected**: Formatting `exit status N` as a regular error in `internal/idea` — would flatten `shll`'s exit code to `1` and print a duplicate `ERROR:` prefix after `shll`'s own stderr output.
*Introduced by*: 261216-et2p-shll-update-delegate-checksums

## Tasks

### Phase 2: Core Implementation

- [x] T001 Implement shll-managed install detection (`isShllPath`/`isShllInstalled`), `shllInstalled`/`lookPath` test seams, `shll update idea` delegation, standalone Homebrew fallback, missing-`shll` error hint, and unmanaged-build message in `src/internal/idea/update.go` <!-- R1 -->
- [x] T002 Wire `exitCodeError` propagation in `src/cmd/idea/main.go` and update `src/cmd/idea/update.go` (help text, retained `--skip-brew-update`, `*exec.ExitError` -> `exitCodeError` with `errSilent`, `exec.ErrNotFound` -> `errSilent`) <!-- R3 -->

### Phase 3: Integration & Edge Cases

- [x] T003 Add comprehensive table-driven unit tests in `src/internal/idea/update_test.go` (for `isShllPath`, shll delegation on shll/brew installs, `--skip-brew-update` no-op vs brew fallback, non-zero exit propagation, no-deadline brew-safety contract, missing-`shll` hint, and unmanaged dev-build degradation) and exit-code propagation test in `src/cmd/idea/main_test.go` <!-- R2 -->
- [x] T004 [P] Generate `dist/checksums.txt` (`LC_ALL=C sha256sum idea-*.tar.gz > checksums.txt`) and attach it alongside `dist/*.tar.gz` in `.github/workflows/release.yml` <!-- R4 -->

### Phase 4: Polish

- [x] T005 [P] Update `idea update` documentation in `README.md`, `docs/site/install.md`, and `docs/site/skill.md`, then run `./scripts/sync-skill.sh` to update `src/cmd/idea/skill/skill.md` and run `cd src && go test ./...` <!-- R5 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `isShllInstalled` / `isShllPath` detects binaries under `/shll/bin/`, `/shll/libexec/`, and `$SHLL_HOME/{bin,libexec}`, and `Update` delegates shll-managed and brew-managed binaries to `shll update idea` when `shll` is on `PATH`
- [x] A-002 R2: `Update` preserves the standalone `/Cellar/` Homebrew fallback when `shll` is absent from `PATH`, writes an actionable stderr hint + `exec.ErrNotFound` when shll-managed with `shll` absent, and exits 0 with manual guidance on unmanaged/dev binaries
- [x] A-003 R3: `idea update` retains `--skip-brew-update`, has updated help text, maps `exec.ErrNotFound` to `errSilent`, and propagates `shll`'s exit code via `execute()` without printing a duplicate `ERROR:` line
- [x] A-004 R4: `.github/workflows/release.yml` generates `dist/checksums.txt` using `LC_ALL=C sha256sum idea-*.tar.gz > checksums.txt` and attaches `dist/checksums.txt` alongside `dist/*.tar.gz` in `softprops/action-gh-release` while keeping the Homebrew tap update step intact
- [x] A-005 R5: `README.md`, `docs/site/install.md`, `docs/site/skill.md`, and synced `src/cmd/idea/skill/skill.md` accurately document `idea update`, conform to `install-composition` Policy B, and pass `skill_test.go`

### Behavioral Correctness

- [x] A-006 R1: When delegating to `shll update idea`, `brew` is never invoked and `--skip-brew-update` is treated as a no-op (not forwarded to `shll`)
- [x] A-007 R2: All Homebrew fallback invocations pass non-cancellable, no-deadline `context.Background()` through `execCommandContext` (brew-safety contract pinned by test)

### Scenario Coverage

- [x] A-008 R2: Table-driven unit tests in `src/internal/idea/update_test.go` and `src/cmd/idea/main_test.go` exercise all decision-matrix branches, exit-code propagation, and `isShllPath` cases, and `cd src && go test ./...` passes cleanly

### Edge Cases & Error Handling

- [x] A-009 R2: Unmanaged dev builds return `nil` with empty stderr even when `shll` is on `PATH` (ensuring `telemetry_test.go`'s `update` case and developer builds degrade cleanly)
- [x] A-010 R3: Non-zero exit codes from `shll update idea` propagate verbatim through `execute()` without emitting a redundant `ERROR:` prefix

### Code Quality

- [x] A-011 Pattern consistency: New code follows existing `internal/idea` and `cmd/idea` naming, seam conventions, Constitution Principle IV (`cmd/` thin, logic in `internal/idea`), and Constitution Principle V (table-driven tests, no filesystem mocks)
- [x] A-012 No unnecessary duplication: Existing helpers and test harness (`TestHelperProcess`, `execCommandContext`, `brewInstalled`) are extended cleanly without introducing a command-runner abstraction or god functions

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

None — this change adds new functionality without making existing code redundant.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Use `exitCodeError` wrapping `errSilent` in `cmd/idea` to propagate `shll`'s exit code without duplicate `ERROR:` printing | Matches existing `usageError` + `errSilent` pattern in `src/cmd/idea/main.go` and keeps exit-code policy out of `internal/idea` (Constitution Principle IV) | S:90 R:95 A:95 D:90 |
| 2 | Certain | Keep `Update` signature (`Update(currentVersion string, skipBrewUpdate bool, out, errOut io.Writer) error`) unchanged | Single caller (`src/cmd/idea/update.go`), avoids unnecessary churn while supporting all delegation and fallback paths | S:90 R:95 A:95 D:95 |

2 assumptions (2 certain, 0 confident, 0 tentative).
