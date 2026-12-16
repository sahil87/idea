package main

import (
	"errors"
	"os/exec"

	"github.com/spf13/cobra"

	"github.com/sahil87/idea/internal/idea"
)

func updateCmd() *cobra.Command {
	var skipBrewUpdate bool

	cmd := &cobra.Command{
		Use:   "update",
		Short: "self-update the idea binary",
		Long: `Self-update the idea binary.

When shll is on PATH and idea was installed via shll or Homebrew, this command
delegates to "shll update idea" so upgrades share shll's direct download,
SHA256 verification, atomic swap, and legacy Homebrew cleanup engine.

When shll is not on PATH and idea was installed via Homebrew (/Cellar/), it
falls back to Homebrew directly ("brew update", "brew info", "brew upgrade").
Pass --skip-brew-update to skip the internal "brew update" tap-metadata refresh
on that fallback path (accepted as a no-op when delegating to shll).

For development or manually built binaries outside shll and Homebrew, the
command explains how to upgrade manually and exits 0.

  idea update
  idea update --skip-brew-update`,
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			err := idea.Update(version, skipBrewUpdate, cmd.OutOrStdout(), cmd.ErrOrStderr())
			// internal/idea writes its own missing-binary hint to stderr
			// before returning an exec.ErrNotFound-wrapping error. Map it
			// to errSilent so main's top-level error handler does not also
			// print a redundant "ERROR: ..." line.
			if errors.Is(err, exec.ErrNotFound) {
				return errSilent
			}
			// Propagate delegated subprocess exit codes (e.g. `shll update idea`)
			// verbatim without duplicating stderr framing. Captured brew fallback
			// errors are NOT DelegatedExitError, so they still print via main.
			var delegatedErr *idea.DelegatedExitError
			if errors.As(err, &delegatedErr) {
				code := delegatedErr.Code
				if code <= 0 {
					code = 1
				}
				return &exitCodeError{code: code, err: errSilent}
			}
			return err
		},
	}
	cmd.Flags().BoolVar(&skipBrewUpdate, "skip-brew-update", false, "Skip the internal `brew update` tap-metadata refresh (Homebrew fallback only; no-op when delegating to shll)")
	return cmd
}
