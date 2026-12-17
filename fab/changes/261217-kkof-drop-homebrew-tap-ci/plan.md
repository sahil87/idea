# Plan: Drop Homebrew Tap CI

**Change**: 261217-kkof-drop-homebrew-tap-ci
**Intake**: `intake.md`

## Requirements

### Release Pipeline: Retire Homebrew Tap Updates

#### R1: Remove `Update Homebrew tap` step from release workflow
`.github/workflows/release.yml` MUST remove the `Update Homebrew tap` step and MUST NOT reference `HOMEBREW_TAP_TOKEN`, `sahil87/homebrew-tap`, or `.github/formula-template.rb`. All preceding steps (`actions/checkout`, `Create tag (manual dispatch)`, `actions/setup-go`, `Extract version from tag`, `Cross-compile` including `dist/checksums.txt`, `Determine release notes base tag`, and `Create GitHub Release`) MUST remain intact, with `Create GitHub Release` as the final step of the `release` job.

- **GIVEN** `.github/workflows/release.yml` on the change branch
- **WHEN** the workflow steps are inspected and parsed as valid YAML
- **THEN** `Create GitHub Release` is the last step of `jobs.release.steps`
- **AND** no step references `Update Homebrew tap`, `HOMEBREW_TAP_TOKEN`, `homebrew-tap`, or `formula-template.rb`

#### R2: Delete `.github/formula-template.rb`
`.github/formula-template.rb` MUST be deleted from the repository, and no workflow, script, or test in the repository SHALL depend on or reference it.

- **GIVEN** the repository working tree
- **WHEN** checking for `.github/formula-template.rb` and searching `.github/`, `scripts/`, `justfile`, and `src/` for `formula-template`
- **THEN** `.github/formula-template.rb` does not exist
- **AND** zero matches for `formula-template` exist outside `fab/changes/` and historical memory logs

#### R3: Align release helper comments and output
`scripts/release.sh` (header comment and final `echo` message) and `justfile` (`release` recipe comment) MUST no longer claim that CI updates the Homebrew tap; they MUST accurately describe CI as cross-compiling and creating the GitHub Release, without changing tag-calculation or git-push behavior.

- **GIVEN** `scripts/release.sh` and `justfile`
- **WHEN** inspecting their comments and stdout messages
- **THEN** neither file mentions updating the Homebrew tap
- **AND** `scripts/release.sh --help` and shell syntax (`bash -n scripts/release.sh`) remain valid

#### R4: Keep repository build and test suite green without altering `idea update`
The Go source and test suite under `src/` MUST remain unmodified and pass `go vet ./...`, `gofmt -l .`, and `go test ./...`, preserving `idea update`'s `shll` delegation and standalone Homebrew fallback intact.

- **GIVEN** the repository after removing Homebrew tap CI and `.github/formula-template.rb`
- **WHEN** running `cd src && gofmt -l . && go vet ./... && go test ./...`
- **THEN** `gofmt -l .` prints nothing
- **AND** `go vet ./...` and `go test ./...` exit 0

### Non-Goals

- Modifying `idea update` (`src/cmd/idea/update.go`, `src/internal/idea/update.go`), its tests, `README.md`, `docs/site/install.md`, or `docs/site/skill.md` — legacy Homebrew migration and standalone fallback remain supported.
- Deleting the `HOMEBREW_TAP_TOKEN` GitHub repository secret — post-merge maintainer housekeeping per plan § Operator Execution Rules #3 (`gh secret delete HOMEBREW_TAP_TOKEN --repo sahil87/idea`).
- Editing `docs/specs/overview.md` — pre-implementation human-curated spec outside CI retirement scope.

### Design Decisions

#### Retire release-side Homebrew tap pushes
**Decision**: Remove the `Update Homebrew tap` step from `.github/workflows/release.yml` and delete `.github/formula-template.rb`, ending the release workflow at `Create GitHub Release` (platform tarballs + `checksums.txt`).
**Why**: `shll v0.3.10+` installs and upgrades directly from GitHub Releases using `checksums.txt`, `https://shll.ai/versions.json` reads directly from the GitHub Releases API, and `sahil87/homebrew-tap` is frozen at `shll 0.3.12` / `hexokit 3.44.0` as a permanent migration bridge. Dropping tap pushes eliminates external repo-push fragility and the cross-repo `HOMEBREW_TAP_TOKEN` secret across all 8 tool repos.
**Rejected**: Keeping `Update Homebrew tap` behind a toggle or manual dispatch — adds dead maintenance overhead and retains a privileged cross-repo token for a frozen tap.
*Introduced by*: 261217-kkof-drop-homebrew-tap-ci

### Deprecated Requirements

#### Automated Homebrew Tap Formula Push on Release
**Reason**: `shll` direct GitHub Release installs and `shll.ai/versions.json` supersede Homebrew tap distribution; `sahil87/homebrew-tap` is frozen read-only.
**Migration**: Users install and update via `shll` (`curl -fsSL https://shll.ai/install | sh -s -- idea` / `idea update`), which downloads verified tarballs and `checksums.txt` directly from GitHub Releases. Legacy Homebrew users upgrade through the frozen tap bridge (`shll 0.3.12`) onto direct installs.

## Tasks

### Phase 2: Core Implementation

- [x] T001 Remove the `Update Homebrew tap` step from `.github/workflows/release.yml`, leaving `Create GitHub Release` as the final step <!-- R1 -->
- [x] T002 [P] Delete `.github/formula-template.rb` <!-- R2 -->
- [x] T003 [P] Update `scripts/release.sh` (header comment and final `echo`) and `justfile` (`release` recipe comment) to drop references to updating the Homebrew tap <!-- R3 -->

### Phase 3: Integration & Edge Cases

- [x] T004 Verify `.github/workflows/release.yml` YAML validity, confirm no active workflow/script/test references `formula-template.rb` or `HOMEBREW_TAP_TOKEN`, check `bash -n scripts/release.sh`, and run `cd src && gofmt -l . && go vet ./... && go test ./...` <!-- R4 -->

## Acceptance

### Functional Completeness

- [ ] A-001 R1: `.github/workflows/release.yml` has no `Update Homebrew tap` step and ends cleanly after `Create GitHub Release` with all prior steps (checkout, manual tag creation, setup-go, version extraction, cross-compile + `checksums.txt`, release-notes base tag, GitHub Release) preserved
- [ ] A-002 R2: `.github/formula-template.rb` is deleted from the repository
- [ ] A-003 R3: `scripts/release.sh` and `justfile` no longer mention updating the Homebrew tap and accurately state that CI cross-compiles and creates the GitHub Release
- [ ] A-004 R4: `cd src && gofmt -l .`, `go vet ./...`, and `go test ./...` pass with zero Go source modifications

### Behavioral Correctness

- [ ] A-005 R1: `.github/workflows/release.yml` parses as valid YAML and retains `permissions: contents: write`, `workflow_dispatch`, and `dist/checksums.txt` release attachment
- [ ] A-006 R3: `bash -n scripts/release.sh` succeeds and `scripts/release.sh --help` exits 0 with usage output intact

### Removal Verification

- [ ] A-007 R1: No file under `.github/workflows/` references `HOMEBREW_TAP_TOKEN`, `homebrew-tap`, or `Formula/idea.rb`
- [ ] A-008 R2: No file under `.github/`, `scripts/`, `justfile`, or `src/` references `formula-template.rb`

### Scenario Coverage

- [ ] A-009 R4: `idea update` tests in `src/internal/idea/update_test.go` and `src/cmd/idea/main_test.go` continue to pass unchanged

### Code Quality

- [ ] A-010 Pattern consistency: Edited workflow, shell script, and justfile preserve existing formatting, indentation, and comment style
- [ ] A-011 No unnecessary duplication: No redundant steps, comments, or helper artifacts introduced
- [ ] A-012 Readability and maintainability: Comments and status messages accurately match actual CI behavior

### Security

- [ ] A-013 R1: No secret reference (`secrets.HOMEBREW_TAP_TOKEN`) or cross-repo write credential remains in `.github/workflows/release.yml`

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Validate CI changes with YAML parsing, `bash -n`, repo-wide grep, and the existing Go test/vet/gofmt suite without adding new Go tests | No Go code changes in this PR; `idea` has no Go formula tests, and YAML + shell syntax + full Go suite directly verify R1–R4 | S:95 R:95 A:95 D:95 |

1 assumptions (1 certain, 0 confident, 0 tentative).
