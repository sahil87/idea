// Self-update support for the idea binary.
//
// When shll is on PATH and the binary is shll-managed (under shll/bin or
// shll/libexec, or SHLL_HOME) or Homebrew-installed (/Cellar/), Update
// delegates up to `shll update idea` so standalone upgrades share shll's
// direct download, SHA256 verification, atomic swap, and legacy Homebrew
// cleanup engine (see `shll standards update`). When shll is absent on PATH
// and the binary lives under /Cellar/, Update falls back to Homebrew directly.
//
// This file lives in the existing internal/idea package — idea has only one
// internal domain today, so a separate internal/update package would
// over-fragment the codebase (Constitution Principle IV requires only that
// logic live outside cmd/, not one package per subcommand). Subprocess
// invocations use os/exec directly, matching the existing usage in idea.go;
// no internal/proc wrapper is introduced.
//
// The brew formula is referenced by its fully-qualified name
// (sahil87/tap/idea) to avoid any collision with a same-named core formula.
package idea

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// brewFormula is the fully-qualified tap formula. The fully-qualified form
// disambiguates against any same-named core formula that would otherwise
// shadow it on `brew info idea`.
const brewFormula = "sahil87/tap/idea"

// execCommandContext, brewInstalled, shllInstalled, and lookPath are
// indirection seams for testing. Production code uses os/exec and the real
// install-origin detectors verbatim; tests stub these package-level vars to
// record subprocess invocations and exercise each decision-matrix branch.
// They are NOT a command-runner abstraction — os/exec remains the mechanism.
//
// No-deadline brew-safety contract: every brew call site passes
// context.Background() through this seam — never a deadline-carrying ctx. The
// toolkit update standard forbids sending SIGKILL to a package-manager
// subprocess mid-transaction and forbids a short hard timeout on `brew
// upgrade`: exec.CommandContext's default cancel sends os.Kill on deadline,
// and a SIGKILL landing between brew's unlink and link steps corrupts the keg.
// With context.Background() the cancel path is never armed, so the seam
// behaves identically to exec.Command. Ctrl-C remains the user's escape hatch
// (SIGINT reaches the foreground process group; brew traps it and unwinds
// cleanly). Do NOT reintroduce context.WithTimeout here — the ctx-deadline
// assertion in update_test.go pins this contract.
var (
	execCommandContext = exec.CommandContext
	brewInstalled      = isBrewInstalled
	shllInstalled      = isShllInstalled
	lookPath           = exec.LookPath
)

// Update self-updates the idea binary.
//
// Decision matrix (per `shll standards update`):
//  1. Unmanaged binary (neither shll-managed nor Homebrew /Cellar/): print
//     manual-update guidance to out and return nil (exit 0).
//  2. Managed binary (shll-managed or Homebrew /Cellar/) with `shll` on PATH:
//     delegate up to `shll update idea`, inheriting os.Stdin/Stdout/Stderr and
//     returning shll's error (including *exec.ExitError for exit-code
//     propagation). skipBrewUpdate is a no-op on this path.
//  3. Homebrew /Cellar/ binary without `shll` on PATH: fall back to the
//     standalone Homebrew flow (`brew update --quiet` unless skipBrewUpdate,
//     `brew info`, `brew upgrade`), preserving the no-deadline brew-safety
//     contract.
//  4. Shll-managed binary without `shll` on PATH: write an actionable hint to
//     errOut and return an error wrapping exec.ErrNotFound (mapped to
//     errSilent in cmd/idea).
func Update(currentVersion string, skipBrewUpdate bool, out, errOut io.Writer) error {
	shllManaged := shllInstalled()
	brewManaged := brewInstalled()

	if !shllManaged && !brewManaged {
		fmt.Fprintf(out, "idea %s was not installed via shll or Homebrew.\n", currentVersion)
		fmt.Fprintln(out, "Upgrade it however you installed it (for a manual build, run: just local-install).")
		return nil
	}

	if shllPath, err := lookPath("shll"); err == nil {
		return runShllUpdate(shllPath)
	}

	if brewManaged {
		return runBrewUpdate(currentVersion, skipBrewUpdate, out, errOut)
	}

	fmt.Fprintln(errOut, "idea update: shll not found on PATH. Ensure ~/.local/share/shll/bin is on PATH or reinstall shll from https://shll.ai/install.")
	return fmt.Errorf("shll not found on PATH: %w", exec.ErrNotFound)
}

// DelegatedExitError reports a non-zero exit from a delegated updater
// subprocess (such as `shll update idea`) whose stdio was already streamed
// directly to the user. Callers use it to distinguish delegated exits from
// captured Homebrew fallback errors so brew failures are never silenced.
type DelegatedExitError struct {
	Code int
	Err  error
}

func (e *DelegatedExitError) Error() string { return e.Err.Error() }
func (e *DelegatedExitError) Unwrap() error { return e.Err }

func runShllUpdate(shllPath string) error {
	cmd := execCommandContext(context.Background(), shllPath, "update", "idea")
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code := exitErr.ExitCode()
			if code <= 0 {
				code = 1
			}
			return &DelegatedExitError{Code: code, Err: exitErr}
		}
		return err
	}
	return nil
}

func runBrewUpdate(currentVersion string, skipBrewUpdate bool, out, errOut io.Writer) error {
	fmt.Fprintf(out, "Current version: %s\n", currentVersion)
	fmt.Fprintln(out, "Checking for updates...")

	if !skipBrewUpdate {
		updateCmd := execCommandContext(context.Background(), "brew", "update", "--quiet")
		var updateStderr bytes.Buffer
		updateCmd.Stderr = &updateStderr
		err := updateCmd.Run()
		if err != nil {
			if errors.Is(err, exec.ErrNotFound) {
				fmt.Fprintln(errOut, "idea update: brew not found on PATH.")
				return err
			}
			if detail := strings.TrimSpace(updateStderr.String()); detail != "" {
				return fmt.Errorf("brew update failed: %w: %s", err, detail)
			}
			return fmt.Errorf("brew update failed: %w", err)
		}
	}

	latest, err := brewLatestVersion()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			fmt.Fprintln(errOut, "idea update: brew not found on PATH.")
			return err
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			if detail := strings.TrimSpace(string(exitErr.Stderr)); detail != "" {
				return fmt.Errorf("could not determine latest version: %w: %s", err, detail)
			}
		}
		return fmt.Errorf("could not determine latest version: %w", err)
	}

	if normalizeVersion(latest) == normalizeVersion(currentVersion) {
		fmt.Fprintf(out, "Already up to date (%s).\n", currentVersion)
		return nil
	}

	fmt.Fprintf(out, "Updating %s → v%s...\n", currentVersion, normalizeVersion(latest))

	cmd := execCommandContext(context.Background(), "brew", "upgrade", brewFormula)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			fmt.Fprintln(errOut, "idea update: brew not found on PATH.")
			return err
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return fmt.Errorf("brew upgrade exited with code %d", exitErr.ExitCode())
		}
		return fmt.Errorf("brew upgrade failed: %w", err)
	}

	fmt.Fprintf(out, "Updated to v%s.\n", normalizeVersion(latest))
	return nil
}

// brewLatestVersion queries Homebrew for the latest stable version of the
// tap formula. Returns the bare version string (e.g. "0.0.3") with no `v`
// prefix — that's how brew reports it in `versions.stable`.
func brewLatestVersion() (string, error) {
	out, err := execCommandContext(context.Background(), "brew", "info", "--json=v2", brewFormula).Output()
	if err != nil {
		return "", err
	}
	var info struct {
		Formulae []struct {
			Versions struct {
				Stable string `json:"stable"`
			} `json:"versions"`
		} `json:"formulae"`
	}
	if err := json.Unmarshal(out, &info); err != nil {
		return "", err
	}
	if len(info.Formulae) == 0 || info.Formulae[0].Versions.Stable == "" {
		return "", errors.New("no stable version found in brew info output")
	}
	return info.Formulae[0].Versions.Stable, nil
}

// isShllInstalled checks whether the running binary lives under shll's managed
// install layout (`.../shll/bin/` or `.../shll/libexec/`, or `$SHLL_HOME/bin/`
// / `$SHLL_HOME/libexec/`). Both the raw executable path and its
// symlink-resolved target are checked because `bin/idea` symlinks into
// `libexec/idea/<version>/idea`.
func isShllInstalled() bool {
	self, err := os.Executable()
	if err != nil {
		return false
	}
	shllHome := os.Getenv("SHLL_HOME")
	if isShllPath(self, shllHome) {
		return true
	}
	real, err := filepath.EvalSymlinks(self)
	if err != nil {
		return false
	}
	return isShllPath(real, shllHome)
}

func isShllPath(p, shllHome string) bool {
	if p == "" {
		return false
	}
	slash := filepath.ToSlash(filepath.Clean(p))
	if strings.Contains(slash, "/shll/libexec/") || strings.Contains(slash, "/shll/bin/") {
		return true
	}
	if shllHome == "" {
		return false
	}
	return isUnderShllHome(p, shllHome)
}

func isUnderShllHome(p, shllHome string) bool {
	cleaned := filepath.ToSlash(filepath.Clean(p))
	roots := []string{filepath.Clean(shllHome)}
	if resolved, err := filepath.EvalSymlinks(shllHome); err == nil && resolved != roots[0] {
		roots = append(roots, resolved)
	}
	for _, root := range roots {
		base := strings.TrimSuffix(filepath.ToSlash(root), "/")
		if strings.HasPrefix(cleaned, base+"/bin/") || strings.HasPrefix(cleaned, base+"/libexec/") {
			return true
		}
	}
	return false
}

// isBrewInstalled checks whether the running binary lives under a Cellar
// directory, which is the canonical signature of a Homebrew install. The
// symlink at /opt/homebrew/bin/idea (or /usr/local/bin/idea on Intel) resolves
// through to .../Cellar/idea/<version>/bin/idea.
func isBrewInstalled() bool {
	self, err := os.Executable()
	if err != nil {
		return false
	}
	real, err := filepath.EvalSymlinks(self)
	if err != nil {
		return false
	}
	return strings.Contains(real, "/Cellar/")
}

// normalizeVersion strips a single leading "v" so we can compare the binary's
// `git describe`-derived version (e.g. "v0.0.3") against brew's bare report
// ("0.0.3"). It does NOT do semver parsing — string equality after normalize
// is sufficient because both sides come from the same canonical source (the
// release tag).
func normalizeVersion(v string) string {
	return strings.TrimPrefix(v, "v")
}
