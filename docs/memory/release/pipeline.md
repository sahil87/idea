---
description: "Tag-driven releases, GitHub Actions builds and publishing (tarballs + checksums.txt), version stamps and telemetry eligibility, and shll.ai's scheduled help-dump pull"
type: memory
---

# Release Pipeline

`idea` is released independently via a tag-driven pipeline: a local script cuts and pushes a semver tag, and GitHub Actions takes over from the tag push to cross-compile and publish a GitHub Release with platform tarballs and `checksums.txt`.

## Flow

### 1. Local: `scripts/release.sh <patch|minor|major>`

The release script is the only step a maintainer runs by hand. It:

- Validates the working tree is clean (refuses to release with uncommitted changes).
- Validates the current HEAD is on a named branch (refuses detached HEAD).
- Reads the latest tag via `git describe --tags --abbrev=0` (defaulting to `v0.0.0` if none exists).
- Computes the next semver from the bump type argument (`patch`, `minor`, or `major`).
- Creates the new tag locally and pushes it to `origin`.

The script does NOT modify any tracked files — no VERSION file, no commit. The git tag itself is the version source of truth. This is what makes the pipeline tag-driven: pushing the tag is the entire trigger.

`just release [bump]` is the wrapper recipe; it forwards to `scripts/release.sh` with `patch` as the default bump.

### 2. CI: `.github/workflows/release.yml`

Triggered by `tags: ["v*"]`. The workflow uses the `vX.Y.Z` tag as its build stamp and runs the following stages on `ubuntu-latest`:

**Cross-compile matrix.** A single shell loop builds for four targets:

- `darwin/arm64`
- `darwin/amd64`
- `linux/arm64`
- `linux/amd64`

For each target, it runs `CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -ldflags "-X main.version=$tag" -o dist/idea-$os-$arch/idea ./cmd/idea` (working directory: `src/`), then tars the result into `dist/idea-{os}-{arch}.tar.gz`. After building all four targets, it generates `dist/checksums.txt` via `(cd ../dist && LC_ALL=C sha256sum idea-*.tar.gz > checksums.txt)` so `shll`'s direct installer can verify downloads fail-closed across both the GitHub Releases API and the `versions.json` fallback path (261216-et2p). Build path `./cmd/idea` matches the source layout described in `cli/structure.md`. Version stamping flows through `-ldflags` into `main.version` (declared in `cmd/idea/main.go`).

**GitHub Release.** Uses `softprops/action-gh-release` (pinned by SHA) to create the release with all four `dist/*.tar.gz` artifacts plus `dist/checksums.txt` attached and auto-generated release notes. For minor releases (patch component is `0`), a "release notes base tag" detection step finds the earliest tag of the previous minor version (`vMAJOR.MINOR-1.*`) and passes it as `previous_tag` so the auto-generated notes span the whole minor cycle, not just the patch range. This is the final step of the release workflow (261217-kkof).

### shll.ai command reference: pull model (idea no longer pushes)

`idea`'s release **does not publish** its CLI help tree anywhere. The shll.ai landing site renders the command reference by **pulling** `idea`'s help on its own schedule: a scheduled job in `sahil87/shll.ai` `brew install`s `idea`, runs `idea help-dump`, and commits the captured JSON itself (also on-demand via `workflow_dispatch`). The previous release-side push (clone shll.ai, diff `help/idea.json`, open an auto-merged PR via a `sahil87` PAT) was removed once shll.ai's pull workflow went live — it raced/duplicated the pull and kept an unnecessary cross-repo write path and credential alive.

The producer — the hidden `help-dump` subcommand and the frozen JSON contract it emits — is **unchanged** and remains the single contract surface shll.ai pulls. See `../cli/structure.md`.

### shll.ai tool page: README + `docs/site/**` are also pulled and rendered

Beyond the `help-dump` JSON, shll.ai also **pulls and renders this repo's `README.md` and `docs/site/**` tree daily** to build the `idea` tool page under the `https://shll.ai/idea/*` URL scheme (README → `/idea/readme`; the command reference → `/idea/commands/`; `docs/site/<page>.md` → `/idea/<page>`, e.g. `install.md` → `/idea/install`, `workflows.md` → `/idea/workflows`, and the agent usage bundle `skill.md` → `/idea/skill`, added by `260717-3q43-adopt-toolkit-skill-standard` — see `../cli/skill.md`). The older `/tools/idea/*` scheme is a **redirect stub** (returns a tiny `Redirecting to: /idea/…` page, not the rendered content) and MUST NOT be used in links — `260717-9uh7-toolkit-standards-conformance` fixed the README's command-reference link from `https://shll.ai/tools/idea/commands/` to the canonical `https://shll.ai/idea/commands/` after verifying live which form renders (readme-extraction standard). The pull is mechanical and verbatim — nothing is pushed or hand-fixed — so **this repo's file structure is the only thing that controls whether the page renders cleanly**. The README's leading blockquote text is brand-owned by the readme-extraction standard (the HexoKit line — see [structure](/cli/structure.md) § Toolkit-standards conformance); the extractor matches any leading blockquote, so a blockquote text change needs no pipeline-side change (260911-jmkb). Editing-time gotchas a contributor will trip over:

- **External links in `README.md` and `docs/site/**` MUST be absolute `https://…`** targeting `https://github.com/shllai/idea` and `https://github.com/shllai/shll-cli` for toolkit repositories (261218-9lpv). Relative links that leave the rendered set (e.g. to `docs/specs/`) are not rewritten and render as live 404s. Intra-`docs/site/` links use natural relative syntax (`[x](workflows.md)`) with no `..` escapes.
- **Reserved page slugs MUST NOT be used as `docs/site/` filenames**: `overview`, `readme`, `commands` (the `idea` row of the contract's per-tool table). `install`/`workflows` are allowed.
- **No mermaid fences and no `#gh-*-mode-only` theme fragments** in the rendered set (render as broken); any image must be an absolute `https://…` URL.

The authoritative rules live in shll.ai's README-extraction contract — do not duplicate them here, follow the source: <https://github.com/sahil87/shll.ai/blob/main/docs/specs/readme-extraction-contract.md> (per-tool table + §Producer conformance directive). Established by change `260608-3ra7`.

## Permissions

The release workflow declares `permissions: contents: write` for the in-repo GitHub Release creation step and requires no cross-repo push secrets.

## Local install path (no release needed)

`./scripts/install.sh` builds the binary via `./scripts/build.sh` and copies it to `~/.local/bin/idea`. The justfile exposes this as `just local-install`.

### Version stamp and telemetry

The telemetry library treats only `x.y.z` stamps, with an optional leading `v`, as releases. `scripts/build.sh` stamps `git describe --tags --always`. On a release tag the local binary is eligible to record its use under the same rules as a published release. Past a tag, a stamp such as `v0.1.4-10-gb182415` identifies a development build and records nothing. A checkout with no reachable tag yields a commit hash and also records nothing. The tag-driven release pipeline distributes reporting-capable binaries to users. [Usage telemetry](/cli/telemetry.md)

## File index

- `scripts/release.sh` — tag cutter (local).
- `scripts/build.sh` — local cross-compile-free build with `git describe`-derived version stamp.
- `scripts/install.sh` — `build.sh` + copy to `~/.local/bin/idea`.
- `.github/workflows/release.yml` — CI release pipeline (cross-compile and GitHub Release with `checksums.txt`).
- `justfile` — wrapper recipes (`build`, `local-install`, `test`, `release`).

## Design Decisions

### Release Pipeline Ends at GitHub Release (No Homebrew Tap Push)
**Decision**: End `.github/workflows/release.yml` at `Create GitHub Release` (platform tarballs + `checksums.txt`) with no `.github/formula-template.rb` or external tap-push step.
**Why**: `shll` installs and upgrades binaries directly from GitHub Releases using `checksums.txt`, `https://shll.ai/versions.json` reads directly from the GitHub Releases API, and `sahil87/homebrew-tap` is frozen as a legacy migration bridge. Omitting tap pushes eliminates cross-repo push fragility and external write secrets from release CI.
**Rejected**: Keeping a gated or manual Homebrew tap-update step — retains dead maintenance overhead and a cross-repo write secret for a frozen tap.
*Introduced by*: 261217-kkof-drop-homebrew-tap-ci

- **260603-wtjc — retired the release-side help-dump push to shll.ai.** The release workflow used to walk the Cobra tree, write `help/idea.json`, and open an auto-merged PR into `sahil87/shll.ai` via a `sahil87` PAT (`SHLLAI_TOKEN`). That step was removed once shll.ai went to a pull model: shll.ai now `brew install`s `idea`, runs `idea help-dump`, and commits the JSON on its own schedule, so the push raced/duplicated the pull and kept an unnecessary cross-repo write path and credential alive. *Transport only* — the `help-dump` command and its JSON contract are unchanged (`schema_version` still `1`). **Follow-up (manual, not done by the PR):** delete the now-unused repo secret — `gh secret delete SHLLAI_TOKEN --repo sahil87/idea` — no workflow references it.
- **260608-3ra7 — conformed the repo to shll.ai's README-extraction contract.** Absolutized the README's external `docs/specs/` links (relative links 404 on the rendered page) and added a `docs/site/**` tree (`install.md`, `workflows.md`) that shll.ai pulls and renders at `/idea/install` and `/idea/workflows` (the current `/idea/*` scheme; the `/tools/idea/*` form these were originally documented under is now a redirect stub — see below). *Repo structure only* — no Go code, tests, CLI behavior, or CI changed. The durable editing constraints this imposes (absolute external links, no reserved page slugs, no mermaid/theme-fragments) are captured above under "shll.ai tool page: README + `docs/site/**` are also pulled and rendered"; the authoritative rules stay in the shll.ai contract, not duplicated here.
- **260717-9uh7 — toolkit-standards conformance touch on the URL scheme.** As part of the full toolkit-standards audit, corrected the README's command-reference link to the canonical `https://shll.ai/idea/commands/` (the `/tools/idea/commands/` form is a live redirect stub). Verified live with `curl`: the standard's form is the ~134 KB rendered page (`<title>Commands | shll</title>`); the old form is a 345-byte redirect stub. The broader audit (help-dump `captured_at` removal, `--yes`/`-y` + `rm --dry-run`) is documented in `../cli/structure.md` § Toolkit-standards conformance.
- **260720-zsar — install-composition standard (Policy B) conformance on the install page.** The rendered `/idea/install` page (`docs/site/install.md`) now points at the shll.ai bootstrap as the recommended path — `curl -fsSL https://shll.ai/install | sh -s -- idea` (subset form) and the full-toolkit form, with `shll install idea` as the equivalent — and its former per-formula "Homebrew tap (recommended)" section carrying `brew install sahil87/tap/idea` is gone. Policy B of the toolkit's install-composition standard bans documenting `brew install sahil87/tap/<tool>` per-repo (individual formula installs stay *supported*; only *documenting* them per-repo is not) and centralizes the install story on https://shll.ai, so per-repo copies no longer drift as the bootstrap evolves. Homebrew remains the managed lifecycle underneath (upgrades/pinning/uninstall via `brew`, `idea update` self-upgrade) — the page keeps that note; only the per-formula install *instruction* was removed. README already conformed (its curl bootstrap *is* the pointer, fixed under `260717-9uh7`); `docs/site/skill.md`'s incidental "self-update via Homebrew" mention was kept (Policy B bans install instructions, not mechanism mentions). *Docs-only* — no Go code, tests, CLI behavior, CI, or release-pipeline contract changed.

## Cross-references

- Pre-merge CI (the other GitHub Actions workflow — `ci.yml` runs gofmt/vet/test on PRs and push-to-`main`, distinct from this tag-driven release pipeline): `../ci/pipeline.md`.
- Source layout assumed by the build path (`./cmd/idea`) and version-stamp wiring (`-X main.version=...`): see `../cli/structure.md`.
- The hidden `help-dump` subcommand that shll.ai pulls, and the frozen JSON contract it emits: `../cli/structure.md`.
- shll.ai's README-extraction contract (the source of truth for how `README.md` + `docs/site/**` must be structured to render cleanly): <https://github.com/sahil87/shll.ai/blob/main/docs/specs/readme-extraction-contract.md>.
