# Intake: Migrate `idea` References to `shllai/*` Org & `https://shll.ai/install`

**Change**: 261218-9lpv-shllai-org-migration
**Created**: 2026-12-18

## Origin

> Execute step I1 (Update update.go (shll.ai/install), README.md, docs/site/, and fab/project/ references to shllai/*) of the plan at /home/sahil/code/shllai/hexokit/fab/plans/sahil/26-12-18-shllai-org-migration.md. Read the whole plan first (Decisions and Rules bind you), then implement only the I1 Brief.

Initiated as a one-shot step execution (`I1`) from the cross-repo migration plan `/home/sahil/code/shllai/hexokit/fab/plans/sahil/26-12-18-shllai-org-migration.md` (authored 2026-12-18 from a `/fab-discuss` audit in `hexokit`). All architectural decisions and cross-repo guardrails were pre-decided in the plan's *Decisions Already Taken* and *Rules for the Operator* sections and bind this change verbatim.

## Why

All toolkit repositories were transferred from `github.com/sahil87/*` to `github.com/shllai/*`, with `sahil87/shll` renamed to `shllai/shll-cli` and `sahil87/homebrew-tap` deprecated/frozen under `sahil87`.

In `idea`, several user-facing surfaces still point to the pre-migration org, old repo name, or non-canonical install URL:

1. **Non-canonical reinstall hint in `idea update`**: `src/internal/idea/update.go:97` prints `reinstall shll from https://hexokit.com.` when a `shll`-managed binary runs without `shll` on `PATH`. Across the toolkit, `https://shll.ai/install` is the canonical install URL (never `hexokit.com/install` or bare `https://hexokit.com`).
2. **Stale `github.com/sahil87/*` links and badges in docs & constitution**: `README.md`, `docs/site/install.md`, `docs/site/workflows.md`, and `fab/project/constitution.md` still reference `sahil87/idea` and `sahil87/shll`, relying on fragile GitHub `301` transfer/rename redirects and pointing readers (and the downstream `hexokit-website` README puller) at the wrong org and repository name (`shll` instead of `shll-cli`).
3. **Why targeted migration without touching Go module paths or legacy Homebrew fallback**: Go module paths (`github.com/sahil87/idea` and `github.com/sahil87/shll/src/telemetry v0.2.1`) build cleanly via `proxy.golang.org` and require a separate lockstep release across 8 repos. Likewise, `github.com/shllai/homebrew-tap` does not exist (404), so legacy Homebrew Cellar fallback code MUST retain `brewFormula = "sahil87/tap/idea"` to continue upgrading pre-migration Homebrew installs when `shll` is absent.

## What Changes

### 1. `src/internal/idea/update.go` + Tests (`update_test.go`, `main_test.go`)

- **Update missing-`shll` hint (`src/internal/idea/update.go:97`)**:
  - Before:
    ```go
    fmt.Fprintln(errOut, "idea update: shll not found on PATH. Ensure ~/.local/share/shll/bin is on PATH or reinstall shll from https://hexokit.com.")
    ```
  - After:
    ```go
    fmt.Fprintln(errOut, "idea update: shll not found on PATH. Ensure ~/.local/share/shll/bin is on PATH or reinstall shll from https://shll.ai/install.")
    ```
- **Preserve legacy Homebrew fallback**: Do **NOT** modify `const brewFormula = "sahil87/tap/idea"` (`src/internal/idea/update.go:37`) or its package doc comment (`src/internal/idea/update.go:18`).
- **Update tests**:
  - In `src/internal/idea/update_test.go` (`TestUpdateShllManagedMissingShll`, lines 265–283), assert that `stderr.String()` contains `"https://shll.ai/install"` (in addition to `"shll not found on PATH"`) and does not contain `"https://hexokit.com"`.
  - In `src/cmd/idea/main_test.go` (`TestUpdate_ShllDelegationCLI`, `"shll missing on PATH prints hint and exits 1 without ERROR prefix"` case around line 2218–2224), verify the hint includes `"https://shll.ai/install"` (or add a check alongside `"shll not found on PATH"`).

### 2. `README.md`

Update all `sahil87/idea` → `shllai/idea` and `sahil87/shll` → `shllai/shll-cli` references, while keeping canonical `https://shll.ai/install` install commands and the HexoKit toolkit blockquote intact:

- **Line 5 (badges)**:
  ```markdown
  [![Latest release](https://img.shields.io/github/v/release/shllai/idea)](https://github.com/shllai/idea/releases) [![Downloads](https://img.shields.io/github/downloads/shllai/idea/total)](https://github.com/shllai/idea/releases) [![Stars](https://img.shields.io/github/stars/shllai/idea?style=social)](https://github.com/shllai/idea/stargazers)
  ```
- **Lines 12, 18 (install commands)**: Already use `https://shll.ai/install` — keep unchanged.
- **Line 54 (`shll shell-install` link)**:
  - `https://github.com/sahil87/shll#shll-shell-install--wire-the-rc-file-recommended` → `https://github.com/shllai/shll-cli#shll-shell-install--wire-the-rc-file-recommended`
- **Line 100 (spec links)**:
  - `https://github.com/sahil87/idea/blob/main/docs/specs/overview.md` → `https://github.com/shllai/idea/blob/main/docs/specs/overview.md`
  - `https://github.com/sahil87/idea/blob/main/docs/specs/backlog-format.md` → `https://github.com/shllai/idea/blob/main/docs/specs/backlog-format.md`
- **Line 129 (spec link)**:
  - `https://github.com/sahil87/idea/blob/main/docs/specs/backlog-format.md` → `https://github.com/shllai/idea/blob/main/docs/specs/backlog-format.md`
- **Line 137 (spec link)**:
  - `https://github.com/sahil87/idea/blob/main/docs/specs/backlog-format.md` → `https://github.com/shllai/idea/blob/main/docs/specs/backlog-format.md`
- **Line 145 (telemetry contract link)**:
  - `https://github.com/sahil87/shll/blob/main/src/telemetry/contract-v1.md` → `https://github.com/shllai/shll-cli/blob/main/src/telemetry/contract-v1.md`
- **Preserve unchanged**: Line 3 (`> Part of [HexoKit](https://hexokit.com) — see all projects there.` — governed by `readme-extraction` standard), `https://shll.ai/idea/commands/` (line 100), and `[telemetry.hexokit.com](https://telemetry.hexokit.com)` (line 145).

### 3. `docs/site/` (`install.md` and `workflows.md`)

- **`docs/site/install.md`**:
  - Lines 10, 17: Already use `https://shll.ai/install` — verify and keep unchanged.
  - Line 74: `https://github.com/sahil87/shll#shll-shell-install--wire-the-rc-file-recommended` → `https://github.com/shllai/shll-cli#shll-shell-install--wire-the-rc-file-recommended`
- **`docs/site/workflows.md`**:
  - Line 105: `https://github.com/sahil87/idea/blob/main/docs/specs/backlog-format.md` → `https://github.com/shllai/idea/blob/main/docs/specs/backlog-format.md`
- **`docs/site/skill.md`**: Contains zero `sahil87` or `hexokit.com` references — no changes needed (`src/cmd/idea/skill/skill.md` remains byte-identical and passes the drift guard).

### 4. `fab/project/constitution.md`

- **Line 47 (§ Toolkit Standards)**:
  - Before: `If shll is unavailable, the canonical sources are the sahil87/shll repository's docs/site/standards/ tree (rendered on https://shll.ai).`
  - After: `If shll is unavailable, the canonical sources are the shllai/shll-cli repository's docs/site/standards/ tree (rendered on https://shll.ai).`
- Keep Governance metadata (`**Version**: 1.1.0 | **Ratified**: 2026-05-03 | **Last Amended**: 2026-07-18`) unchanged, matching prior factual wording conformance (`c5aa9ce`, `260718-92gj-shll-toolkit-rename-conformance`).

### 5. Explicitly Out of Scope (Binding Plan Guardrails)

- **Go module paths & imports**: Do **NOT** touch `src/go.mod` (`module github.com/sahil87/idea`, `github.com/sahil87/shll/src/telemetry v0.2.1`), `src/go.sum`, or any `.go` `import` statement.
- **Legacy Homebrew tap constant**: Do **NOT** touch `const brewFormula = "sahil87/tap/idea"` in `src/internal/idea/update.go:37`.
- **Historical comments & pre-implementation specs**: Do **NOT** modify `src/cmd/idea/help_dump.go:12` (historical comment referencing `sahil87/shll.ai help/wt.json`) or `docs/specs/overview.md` (human-curated pre-implementation spec, outside the I1 Brief).
- **Toolkit product / telemetry URLs**: Keep `https://hexokit.com` in the README toolkit blockquote (`README.md:3`) and `https://telemetry.hexokit.com` (`README.md:145`).

### 6. Verification

- Run `just test` (and confirm `go test ./...` passes cleanly across `src/`).
- Check conformance with `shll standards readme-extraction` and `shll standards update` (per Constitution § Toolkit Standards).
- Confirm via `rg` that no stale `sahil87/` or `https://hexokit.com` install/repo references remain in `src/internal/idea/update.go` (outside `brewFormula`), `README.md` (outside the HexoKit blockquote and `telemetry.hexokit.com`), `docs/site/`, or `fab/project/constitution.md`.

## Affected Memory

- `cli/update`: (modify) Record that the missing-`shll` stderr hint directs users to `https://shll.ai/install` while `brewFormula = "sahil87/tap/idea"` stays pinned for legacy Homebrew Cellar fallback.
- `cli/structure`: (modify) Update § Toolkit Standards / conformance notes referencing `sahil87/shll` and `github.com/sahil87/…` doc links to `shllai/shll-cli` and `github.com/shllai/…` (keeping Go module path and `sahil87/tap` notes accurate).
- `cli/telemetry`: (modify) Update the shared-library and telemetry-contract GitHub links from `github.com/sahil87/shll/...` to `github.com/shllai/shll-cli/...` while keeping the `github.com/sahil87/shll/src/telemetry` Go import path unchanged.
- `release/pipeline`: (modify) Note that pulled `README.md` and `docs/site/**` links now target `github.com/shllai/idea` and `github.com/shllai/shll-cli`.

## Impact

- `src/internal/idea/update.go` (1-line stderr hint string change; no API or exit-code change)
- `src/internal/idea/update_test.go` and `src/cmd/idea/main_test.go` (strengthen missing-`shll` stderr assertions to pin `https://shll.ai/install`)
- `README.md` (badges + 6 GitHub repo URLs)
- `docs/site/install.md` (1 GitHub repo URL) and `docs/site/workflows.md` (1 GitHub repo URL)
- `fab/project/constitution.md` (1 repository pointer in § Toolkit Standards)
- No dependency, build, CLI flag, JSON schema, or CI workflow changes.

## Open Questions

None — all scope items, URLs, repo renames, and exclusions are explicitly specified by the binding plan and verified against the current repository state.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Use `https://shll.ai/install` in `src/internal/idea/update.go:97` (`reinstall shll from https://shll.ai/install.`) | Explicitly mandated by plan Decisions Already Taken, Rules #7, and I1 Brief item 1 | S:95 R:95 A:95 D:95 |
| 2 | Certain | Map `sahil87/idea` → `shllai/idea` and `sahil87/shll` → `shllai/shll-cli` across `README.md`, `docs/site/{install,workflows}.md`, and `fab/project/constitution.md:47` | Explicitly specified in I1 Brief items 2–4 and plan Problem/Decisions | S:95 R:95 A:95 D:95 |
| 3 | Certain | Keep `src/go.mod`, `src/go.sum`, Go `import` paths, and `const brewFormula = "sahil87/tap/idea"` in `src/internal/idea/update.go:37` untouched | Explicitly bound by plan Decisions Already Taken, Rules #7, and I1 Brief item 5 | S:95 R:95 A:95 D:95 |
| 4 | Certain | Keep `README.md:3` (`> Part of [HexoKit](https://hexokit.com) — see all projects there.`) and `https://telemetry.hexokit.com` (`README.md:145`) unchanged | Plan restricts `shll.ai/{install,link}` rule to install/update/link URLs; blockquote is brand-owned by `readme-extraction` standard and `telemetry.hexokit.com` is the live telemetry dashboard | S:90 R:95 A:95 D:95 |
| 5 | Certain | Strengthen `TestUpdateShllManagedMissingShll` (and `TestUpdate_ShllDelegationCLI`) to assert `https://shll.ai/install` appears in stderr | I1 Brief item 1 specifies "(update matching tests)"; existing tests only asserted `"shll not found on PATH"`, so pinning the URL prevents regressions | S:85 R:95 A:95 D:90 |
| 6 | Certain | Leave `fab/project/constitution.md` Governance version (`1.1.0`) and `Last Amended` (`2026-07-18`) unchanged | Follows exact repo precedent in commit `c5aa9ce` (`260718-92gj`), which updated a wording reference in § Toolkit Standards without bumping Governance | S:70 R:95 A:85 D:85 |
| 7 | Certain | Leave `src/cmd/idea/help_dump.go:12` historical comment (`sahil87/shll.ai help/wt.json`) and `docs/specs/overview.md:12` pre-implementation spec untouched | Neither file is listed in the I1 Brief, and `docs/specs/` is human-curated pre-implementation intent | S:75 R:95 A:85 D:85 |

7 assumptions (7 certain, 0 confident, 0 tentative, 0 unresolved).
