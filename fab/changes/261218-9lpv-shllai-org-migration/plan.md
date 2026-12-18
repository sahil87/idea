# Plan: Migrate `idea` References to `shllai/*` Org & `https://shll.ai/install`

**Change**: 261218-9lpv-shllai-org-migration
**Intake**: `intake.md`

## Requirements

### CLI: Update Reinstall Hint

#### R1: Canonical `https://shll.ai/install` URL in Missing-`shll` Hint
When a `shll`-managed `idea` binary runs `idea update` without `shll` on `PATH`, `Update()` in `src/internal/idea/update.go` MUST direct the user to `https://shll.ai/install` (not `https://hexokit.com`). The legacy Homebrew Cellar fallback constant `brewFormula = "sahil87/tap/idea"` MUST remain unchanged. Unit and CLI tests MUST pin the updated stderr URL.

- **GIVEN** a `shll`-managed `idea` binary (not under `/Cellar/`) and `shll` absent from `PATH`
- **WHEN** `idea update` (or `idea.Update`) runs
- **THEN** stderr prints `idea update: shll not found on PATH. Ensure ~/.local/share/shll/bin is on PATH or reinstall shll from https://shll.ai/install.`
- **AND** the command returns an `exec.ErrNotFound`-wrapping error (CLI exits `1` without an `ERROR:` prefix)
- **AND** `brewFormula` in `src/internal/idea/update.go` remains `"sahil87/tap/idea"`

### Docs: Repository & Toolkit Org References

#### R2: `README.md` Org and Repository Migration
`README.md` MUST update all GitHub repository URLs and shields badges from `sahil87/idea` to `shllai/idea` and from `sahil87/shll` to `shllai/shll-cli`, while retaining `https://shll.ai/install` install commands, the canonical `readme-extraction` HexoKit blockquote (`> Part of [HexoKit](https://hexokit.com) — see all projects there.`), `https://shll.ai/idea/commands/`, and `https://telemetry.hexokit.com`.

- **GIVEN** `README.md` at repository root
- **WHEN** inspecting all badges and hyperlinks in `README.md`
- **THEN** every `github.com/sahil87/idea` and `img.shields.io/github/.../sahil87/idea` reference points to `shllai/idea`
- **AND** every `github.com/sahil87/shll` reference points to `shllai/shll-cli`
- **AND** install commands use `https://shll.ai/install` and the H1 → HexoKit blockquote → badges header satisfies `shll standards readme-extraction`

#### R3: `docs/site/` Org and Repository Migration
`docs/site/install.md` and `docs/site/workflows.md` MUST update all `github.com/sahil87/*` links to `github.com/shllai/*` (with `shll` mapped to `shll-cli`) and retain `https://shll.ai/install` for install commands, while leaving `docs/site/skill.md` and `src/cmd/idea/skill/skill.md` unchanged.

- **GIVEN** the `docs/site/` documentation tree
- **WHEN** inspecting `docs/site/install.md` and `docs/site/workflows.md`
- **THEN** `docs/site/install.md` links `shll shell-install` to `https://github.com/shllai/shll-cli#shll-shell-install--wire-the-rc-file-recommended` and uses `https://shll.ai/install`
- **AND** `docs/site/workflows.md` links `backlog-format.md` to `https://github.com/shllai/idea/blob/main/docs/specs/backlog-format.md`
- **AND** `docs/site/skill.md` remains byte-identical to `src/cmd/idea/skill/skill.md`

#### R4: `fab/project/constitution.md` Canonical Standards Pointer
`fab/project/constitution.md` (§ Toolkit Standards) MUST reference `shllai/shll-cli` as the canonical fallback repository for toolkit standards instead of `sahil87/shll`, leaving the Governance version and amendment dates unchanged.

- **GIVEN** `fab/project/constitution.md`
- **WHEN** reading § Toolkit Standards
- **THEN** the fallback repository reference reads `shllai/shll-cli`
- **AND** Governance metadata remains `**Version**: 1.1.0 | **Ratified**: 2026-05-03 | **Last Amended**: 2026-07-18`

### Non-Goals

- **Go module paths & imports** — `src/go.mod`, `src/go.sum`, and `.go` `import` paths (`github.com/sahil87/idea`, `github.com/sahil87/shll/src/telemetry v0.2.1`) stay untouched; migrating them requires a separate coordinated multi-repo phase.
- **Legacy Homebrew tap constant** — `const brewFormula = "sahil87/tap/idea"` in `src/internal/idea/update.go:37` stays untouched because `github.com/shllai/homebrew-tap` does not exist.
- **Historical comments & pre-implementation specs** — `src/cmd/idea/help_dump.go:12` and `docs/specs/overview.md` are outside the I1 Brief and remain untouched.
- **HexoKit product & telemetry URLs** — `README.md:3` (`https://hexokit.com` blockquote) and `https://telemetry.hexokit.com` are product/dashboard URLs, not install/link URLs.

## Tasks

### Phase 1: Core Implementation

- [x] T001 Update `src/internal/idea/update.go` line 97 missing-`shll` hint URL from `https://hexokit.com` to `https://shll.ai/install` (preserving `brewFormula = "sahil87/tap/idea"`), and update `TestUpdateShllManagedMissingShll` in `src/internal/idea/update_test.go` and `TestUpdate_ShllDelegationCLI` in `src/cmd/idea/main_test.go` to assert `https://shll.ai/install` in stderr <!-- R1 -->
- [x] T002 [P] Update badges and GitHub links (`sahil87/idea` → `shllai/idea`, `sahil87/shll` → `shllai/shll-cli`) in `README.md`, preserving line 3 HexoKit blockquote, `https://shll.ai/install`, `https://shll.ai/idea/commands/`, and `https://telemetry.hexokit.com` <!-- R2 -->
- [x] T003 [P] Update `docs/site/install.md` (`github.com/sahil87/shll` → `github.com/shllai/shll-cli`) and `docs/site/workflows.md` (`github.com/sahil87/idea` → `github.com/shllai/idea`), verifying `https://shll.ai/install` and `docs/site/skill.md` remain intact <!-- R3 -->
- [x] T004 [P] Update `fab/project/constitution.md` line 47 (`sahil87/shll` → `shllai/shll-cli`), leaving Governance version and dates unchanged <!-- R4 -->

## Acceptance

### Functional Completeness

- [ ] A-001 R1: `src/internal/idea/update.go:97` prints `https://shll.ai/install` in the missing-`shll` stderr hint while `const brewFormula = "sahil87/tap/idea"` on line 37 is preserved
- [ ] A-002 R2: `README.md` badges and all GitHub repo links point to `shllai/idea` or `shllai/shll-cli`, install commands use `https://shll.ai/install`, and the HexoKit blockquote and `telemetry.hexokit.com` link remain intact
- [ ] A-003 R3: `docs/site/install.md` links `shll shell-install` to `shllai/shll-cli`, `docs/site/workflows.md` links `backlog-format.md` to `shllai/idea`, and `docs/site/skill.md` remains byte-identical to `src/cmd/idea/skill/skill.md`
- [ ] A-004 R4: `fab/project/constitution.md` § Toolkit Standards references `shllai/shll-cli` with Governance metadata unchanged

### Behavioral Correctness

- [ ] A-005 R1: `just test` (`go test ./...` in `src/`) passes, including `TestUpdateShllManagedMissingShll` and `TestUpdate_ShllDelegationCLI` asserting `https://shll.ai/install` in stderr

### Scenario Coverage

- [ ] A-006 R1: Both unit-level (`TestUpdateShllManagedMissingShll`) and CLI-level (`TestUpdate_ShllDelegationCLI`) tests cover the missing-`shll` hint and verify `https://shll.ai/install` (and absence of `https://hexokit.com`)

### Edge Cases & Error Handling

- [ ] A-007 R1: Non-goal guardrails hold — `src/go.mod`, `src/go.sum`, Go `import` paths, and `brewFormula = "sahil87/tap/idea"` are untouched; zero stale `sahil87/` repo URLs remain in `README.md`, `docs/site/`, or `fab/project/constitution.md`

### Code Quality

- [ ] A-008 Pattern consistency: Test assertions follow existing table-driven and substring-check conventions in `update_test.go` and `main_test.go`
- [ ] A-009 No unnecessary duplication: Existing test fixtures and helpers (`stubUpdateSeams`, `runSplitEnv`) are reused without introducing redundant test scaffolding

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Assert both presence of `https://shll.ai/install` and absence of `https://hexokit.com` in `TestUpdateShllManagedMissingShll`, and assert `https://shll.ai/install` in `TestUpdate_ShllDelegationCLI` | Pins the updated URL at both unit and compiled-CLI layers without altering existing test harnesses | S:90 R:95 A:95 D:95 |
| 2 | Certain | Organize all 4 independent file-group updates into a single Phase 1 with `[P]` markers on T002–T004 | No cross-task dependencies; 4 tasks places the run cleanly in the light lane (≤ 5 tasks) | S:95 R:95 A:95 D:95 |

2 assumptions (2 certain, 0 confident, 0 tentative).
