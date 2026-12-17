# Intake: Drop Homebrew Tap CI

**Change**: 261217-kkof-drop-homebrew-tap-ci
**Created**: 2026-12-17

## Origin

> Execute step T4 (Remove Update Homebrew tap from .github/workflows/release.yml and delete .github/formula-template.rb) of the plan at /home/sahil/code/sahil87/hexokit/fab/plans/sahil/26-12-17-shll-ai-plumbing-and-tap-retirement.md. Read the whole plan first (Decisions and Rules bind you), then implement only the T4 Brief for idea.

Initiated as a one-shot operator dispatch implementing Wave 2 step **T4** (`idea`) of the ecosystem plan `26-12-17-shll-ai-plumbing-and-tap-retirement.md`. All design decisions are locked in the plan ("Decisions Already Taken (Do Not Reopen at Intake)").

## Why

1. **Homebrew tap updates are obsolete.** `shll v0.3.10+` installs and upgrades all toolkit binaries (including `idea`) directly from GitHub Releases using the platform tarballs and `checksums.txt` already published by `.github/workflows/release.yml` (added in `261216-et2p`). `sahil87/homebrew-tap` is now frozen at `shll 0.3.12` and `hexokit 3.44.0` as a permanent migration bridge for legacy Homebrew installs, and `https://shll.ai/versions.json` pulls latest versions directly from the GitHub Releases API.
2. **Consequence of keeping the step.** Continuing to run `Update Homebrew tap` on every `idea` release adds unnecessary CI fragility (external repo clone + push on tag release) and requires maintaining the cross-repo write secret `HOMEBREW_TAP_TOKEN` across 8 tool repos for zero user value.
3. **Why this approach.** Removing the `Update Homebrew tap` step and `.github/formula-template.rb` across all 8 tool repos (`shll`, `hexokit`, `fab-kit`, `gig`, `wt`, `idea`, `tu`, `hop`) leaves `Create GitHub Release` (platform `*.tar.gz` + `checksums.txt`) as the clean final release artifact while keeping `sahil87/homebrew-tap` frozen read-only for legacy users and preserving `idea update`'s legacy Homebrew migration/fallback behavior.

## What Changes

### 1. Remove `Update Homebrew tap` from `.github/workflows/release.yml`

Delete the final step (`- name: Update Homebrew tap`, lines 115–145) from `.github/workflows/release.yml`:

```yaml
      - name: Update Homebrew tap
        env:
          TAP_TOKEN: ${{ secrets.HOMEBREW_TAP_TOKEN }}
        run: |
          version="${{ steps.version.outputs.version }}"
          ...
          git push
```

All preceding steps remain unchanged:
- `actions/checkout`
- `Create tag (manual dispatch)` (`workflow_dispatch`)
- `actions/setup-go`
- `Extract version from tag`
- `Cross-compile` (4 platform tarballs + `dist/checksums.txt`)
- `Determine release notes base tag`
- `Create GitHub Release` (`softprops/action-gh-release` attaching `dist/*.tar.gz` and `dist/checksums.txt`) — now the final step of the `release` job.

No workflow in `.github/workflows/` will reference `HOMEBREW_TAP_TOKEN` or `sahil87/homebrew-tap`.

### 2. Delete `.github/formula-template.rb`

Remove `.github/formula-template.rb` from the repository. Unlike `fab-kit`, `gig`, and `tu`, `idea` has no Go formula tests or helper scripts referencing `.github/formula-template.rb` (verified via repo-wide search).

### 3. Update release script and justfile comments/output

Update comments and user-facing stdout in `scripts/release.sh` and `justfile` that still describe CI as updating the Homebrew tap:

- **`scripts/release.sh`**:
  - Header comment (lines 6–7): change
    ```bash
    # CI takes over from the tag push to cross-compile, package, create
    # the GitHub Release, and update the Homebrew tap formula.
    ```
    to:
    ```bash
    # CI takes over from the tag push to cross-compile, package, and create
    # the GitHub Release.
    ```
  - Final `echo` (line 97): change
    ```bash
    echo "Done — $new_tag pushed. CI will cross-compile, create the GitHub Release, and update the Homebrew tap."
    ```
    to:
    ```bash
    echo "Done — $new_tag pushed. CI will cross-compile and create the GitHub Release."
    ```
- **`justfile`**:
  - Comment above `release` recipe (lines 18–19): change
    ```makefile
    # CI (.github/workflows/release.yml) takes over from there to cross-compile,
    # create the GitHub Release, and update the Homebrew tap. Working tree must be clean.
    ```
    to:
    ```makefile
    # CI (.github/workflows/release.yml) takes over from there to cross-compile
    # and create the GitHub Release. Working tree must be clean.
    ```

### 4. Explicitly out of scope (unchanged)

- **`src/cmd/idea/update.go` and `src/internal/idea/update.go`** (and tests, `README.md`, `docs/site/install.md`, `docs/site/skill.md`): `idea update` retains its delegation to `shll update idea` (which migrates legacy Homebrew installs) and standalone Homebrew fallback when `shll` is absent. `README.md` contains no mention of automatic Homebrew tap pushes.
- **`HOMEBREW_TAP_TOKEN` secret deletion**: Per plan § Operator Execution Rules #3, revoking/deleting `HOMEBREW_TAP_TOKEN` from GitHub repository secrets (`gh secret delete HOMEBREW_TAP_TOKEN --repo sahil87/idea`) is a post-merge maintainer action once Wave 2 completes.
- **`docs/specs/overview.md`**: Pre-implementation human-curated spec; not edited during code/CI changes.

## Affected Memory

- `release/pipeline`: (modify) Remove the `Update Homebrew tap` stage, `.github/formula-template.rb` file-index entry, and `HOMEBREW_TAP_TOKEN` secret documentation; document `Create GitHub Release` (platform tarballs + `checksums.txt`) as the final release stage and record the retirement decision + manual `gh secret delete HOMEBREW_TAP_TOKEN` follow-up in Design Decisions (and refresh `docs/memory/release/index.md` / `docs/memory/index.md` descriptions via `fab docs-index`).
- `cli/structure`: (modify) Remove `.github/formula-template.rb` references from "Why this shape", version-stamp rationale, and the `release/pipeline.md` cross-reference.
- `cli/update`: (modify) Trim "and the Homebrew formula" from the cross-reference to `release/pipeline.md`.
- `ci/pipeline`: (modify) Trim "or update the Homebrew tap" from the opening CI-vs-release contrast sentence.

## Impact

- **CI/Release**: `.github/workflows/release.yml`, `.github/formula-template.rb` (deleted)
- **Developer scripts**: `scripts/release.sh`, `justfile`
- **Go code & tests**: None modified; run `just test` (`cd src && go test ./...`) and `go vet ./...` to confirm everything remains green.
- **Dependencies**: None added or changed.

## Open Questions

None — all decisions are locked in the ecosystem plan (`26-12-17-shll-ai-plumbing-and-tap-retirement.md`).

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Remove `Update Homebrew tap` from `.github/workflows/release.yml` and delete `.github/formula-template.rb` without altering `idea update`'s legacy Homebrew fallback | Locked by plan § Decisions Already Taken and § T1–T6 brief; `idea` has no formula helper scripts or `formula_test.go` | S:95 R:95 A:95 D:95 |
| 2 | Certain | Update `scripts/release.sh` (header comment + final stdout) and `justfile` (`release` recipe comment) to drop "update the Homebrew tap" | Direct consistency with the removed CI step; plan § T1–T6 specifies updating references to automatic tap pushes | S:85 R:95 A:90 D:90 |
| 3 | Certain | Leave `README.md`, `docs/site/install.md`, `docs/site/skill.md`, and `docs/specs/overview.md` untouched | Repo-wide search confirms README and `docs/site/` have no automatic tap-push claims (only `idea update` fallback notes); `docs/specs/` is human-curated pre-implementation intent | S:80 R:95 A:85 D:85 |
| 4 | Certain | Defer deleting `HOMEBREW_TAP_TOKEN` repository secret to post-merge manual housekeeping | Explicitly scoped as post-Wave-2 housekeeping in plan § Operator Execution Rules #3; record as manual follow-up in `docs/memory/release/pipeline.md` | S:95 R:95 A:95 D:95 |

4 assumptions (4 certain, 0 confident, 0 tentative, 0 unresolved).
