# Install

The fastest way to get `idea` is the [shll installer](https://shll.ai). If you'd rather build from
source, a single `just` recipe handles it. This page covers both, plus shell
completion and upgrades.

## Install via shll (recommended)

```sh
curl -fsSL https://shll.ai/install | sh -s -- idea
```

Installs idea (plus the shll meta-CLI) directly from GitHub Releases with
SHA256 verification. To install the entire [shll toolkit](https://shll.ai) instead:

```sh
curl -fsSL https://shll.ai/install | sh
```

Already have `shll`? `shll install idea` does the same. Upgrades and uninstall
go through `shll`, and `idea update` (see [Upgrading](#upgrading)) delegates
directly to `shll update idea`.

## Manual build from a clean checkout

If you'd rather build it yourself (no Homebrew, or you want to track `main`),
clone the repo and run the install recipe:

```bash
just local-install
```

**Prerequisites**: [Go](https://go.dev/dl/) and [`just`](https://github.com/casey/just).

This builds the binary (stamped with the `git describe` version) and copies it to
`~/.local/bin/idea`. Make sure that directory is on your `$PATH` — for example:

```sh
export PATH="$HOME/.local/bin:$PATH"   # add to ~/.zshrc or ~/.bashrc
```

To build without installing (binary lands at `./bin/idea`), use `just build`.

## Shell completion

`idea shell-init <shell>` emits an eval-safe tab-completion snippet for your
shell. It tab-completes subcommands, flags, and the bare `idea <text>` shorthand.
Supported shells: **zsh, bash, fish, powershell**.

Wire it into your rc file once:

```sh
eval "$(idea shell-init zsh)"   # in ~/.zshrc
eval "$(idea shell-init bash)"  # in ~/.bashrc
```

For fish and powershell, the snippet documents its own install line in a banner
comment at the top of the output:

```sh
idea shell-init fish | source                 # current session
idea shell-init fish > ~/.config/fish/completions/idea.fish   # persistent
```

```powershell
idea shell-init powershell | Out-String | Invoke-Expression   # add to $PROFILE
```

The zsh snippet lazy-loads `compinit` if you haven't initialised the completion
system yet, so it's safe to drop into an rc file unconditionally.

> Have other shll tools? `shll shell-install` wires up the shell integrations
> and autocompletions for **all** of them at once — see
> [shll shell-install](https://github.com/shllai/shll-cli#shll-shell-install--wire-the-rc-file-recommended).

## Upgrading

Upgrade in place with:

```bash
idea update
```

When `shll` is on your `PATH` and `idea` was installed via `shll` or Homebrew,
this delegates to `shll update idea` (downloading the latest SHA256-verified
GitHub Release and migrating legacy Homebrew installs automatically). When
`shll` is absent and `idea` was installed via Homebrew (`/Cellar/`), it falls
back to Homebrew directly (`--skip-brew-update` skips the internal `brew update`
refresh on that fallback path and is accepted as a no-op under `shll`). For a
manual build outside `shll` and Homebrew, the command prints manual-upgrade
guidance and exits `0` — re-run `just local-install` from an updated checkout.

---

Next, see the [workflows](workflows.md) guide for worktree-aware behavior, the
fab-kit loop, and the backlog file format.
