package idea

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// stubUpdateSeams saves the four package-level update test seams and registers
// a t.Cleanup hook to restore them after the test completes.
func stubUpdateSeams(t *testing.T) {
	t.Helper()
	origBrewInstalled := brewInstalled
	origShllInstalled := shllInstalled
	origLookPath := lookPath
	origExecCommandContext := execCommandContext
	t.Cleanup(func() {
		brewInstalled = origBrewInstalled
		shllInstalled = origShllInstalled
		lookPath = origLookPath
		execCommandContext = origExecCommandContext
	})
}

func TestNormalizeVersion(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"v0.0.3", "0.0.3"},
		{"0.0.3", "0.0.3"},
		{"", ""},
		{"v", ""},
		{"vvv1.0.0", "vv1.0.0"}, // only one leading "v" is stripped
	}
	for _, c := range cases {
		if got := normalizeVersion(c.in); got != c.want {
			t.Errorf("normalizeVersion(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestIsShllPath(t *testing.T) {
	customHome := t.TempDir()
	symlinkHome := filepath.Join(t.TempDir(), "shll-link")
	if err := os.Symlink(customHome, symlinkHome); err != nil {
		t.Fatal(err)
	}
	resolvedHome, err := filepath.EvalSymlinks(customHome)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name     string
		path     string
		shllHome string
		want     bool
	}{
		{name: "standard shll bin", path: "/home/u/.local/share/shll/bin/idea", want: true},
		{name: "standard shll libexec", path: "/home/u/.local/share/shll/libexec/idea/0.5.0/idea", want: true},
		{name: "SHLL_HOME bin", path: filepath.Join(customHome, "bin", "idea"), shllHome: customHome, want: true},
		{name: "SHLL_HOME libexec", path: filepath.Join(customHome, "libexec", "idea", "0.5.0", "idea"), shllHome: customHome, want: true},
		{name: "symlinked SHLL_HOME matches resolved target", path: filepath.Join(resolvedHome, "libexec", "idea", "0.5.0", "idea"), shllHome: symlinkHome, want: true},
		{name: "SHLL_HOME sibling dir does not match", path: filepath.Join(customHome, "binary", "idea"), shllHome: customHome, want: false},
		{name: "homebrew cellar", path: "/opt/homebrew/Cellar/idea/0.5.0/bin/idea", want: false},
		{name: "manual local bin", path: "/home/u/.local/bin/idea", want: false},
		{name: "empty path", path: "", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isShllPath(tc.path, tc.shllHome); got != tc.want {
				t.Errorf("isShllPath(%q, %q) = %v, want %v", tc.path, tc.shllHome, got, tc.want)
			}
		})
	}
}

// TestUpdateUnmanagedInstall confirms that when the running binary is neither
// shll-managed nor Homebrew-managed (e.g. a dev build or go test binary),
// Update prints manual-update guidance to out, leaves errOut empty, invokes
// neither shll nor brew, and returns nil — even when shll IS on PATH.
func TestUpdateUnmanagedInstall(t *testing.T) {
	stubUpdateSeams(t)

	var recorded []cmdCall
	brewInstalled = func() bool { return false }
	shllInstalled = func() bool { return false }
	lookPath = func(file string) (string, error) { return "/fake/shll", nil }
	execCommandContext = newCmdRecorder(&recorded, 0)

	var stdout, stderr bytes.Buffer
	if err := Update("v0.0.3", false, &stdout, &stderr); err != nil {
		t.Fatalf("Update on unmanaged install returned err: %v", err)
	}
	out := stdout.String()
	for _, want := range []string{
		"v0.0.3 was not installed via shll or Homebrew",
		"just local-install",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected stdout to contain %q, got:\n%s", want, out)
		}
	}
	if got := stderr.String(); got != "" {
		t.Errorf("expected empty stderr, got: %q", got)
	}
	if len(recorded) != 0 {
		t.Errorf("expected no subprocess invocations, recorded: %v", recorded)
	}
}

func TestInstallDetectorsReturnBool(t *testing.T) {
	// Smoke test: neither detector may panic on whatever os.Executable returns.
	_ = isBrewInstalled()
	_ = isShllInstalled()
}

// TestHelperProcess is the canonical Go stdlib fake-exec target. It is not a
// real test: when invoked normally it returns immediately. The recorder stub
// re-executes the test binary with `-test.run=TestHelperProcess` and
// GO_WANT_HELPER_PROCESS=1 so this body runs as a stand-in for `shll` or `brew`.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	args := os.Args
	for i, a := range args {
		if a == "--" {
			args = args[i+1:]
			break
		}
	}
	if errMsg := os.Getenv("GO_HELPER_STDERR"); errMsg != "" {
		os.Stderr.WriteString(errMsg + "\n")
	}
	if codeStr := os.Getenv("GO_HELPER_EXIT_CODE"); codeStr != "" {
		if code, err := strconv.Atoi(codeStr); err == nil && code != 0 {
			os.Exit(code)
		}
	}
	isInfo := false
	for _, a := range args {
		if a == "info" {
			isInfo = true
			break
		}
	}
	if isInfo {
		// Stable version 9.9.9 differs from the test's "v0.0.1" so the
		// up-to-date short-circuit does NOT fire and the upgrade path runs.
		os.Stdout.WriteString(`{"formulae":[{"versions":{"stable":"9.9.9"}}]}`)
	}
	os.Exit(0)
}

// cmdCall records one subprocess invocation seen by the recorder: the binary
// name, its arguments, and the ctx passed through execCommandContext.
type cmdCall struct {
	name string
	args []string
	ctx  context.Context
}

// newCmdRecorder returns a stub matching exec.CommandContext's signature. It
// records each invocation into *recorded and returns a command that re-runs
// TestHelperProcess with the requested exit code.
func newCmdRecorder(recorded *[]cmdCall, exitCode int) func(context.Context, string, ...string) *exec.Cmd {
	return newCmdRecorderWithStderr(recorded, exitCode, "")
}

func newCmdRecorderWithStderr(recorded *[]cmdCall, exitCode int, stderrMsg string) func(context.Context, string, ...string) *exec.Cmd {
	return func(ctx context.Context, name string, args ...string) *exec.Cmd {
		argsCopy := append([]string(nil), args...)
		*recorded = append(*recorded, cmdCall{name: name, args: argsCopy, ctx: ctx})
		helperArgs := append([]string{"-test.run=TestHelperProcess", "--", name}, args...)
		cmd := exec.Command(os.Args[0], helperArgs...)
		cmd.Env = append(os.Environ(),
			"GO_WANT_HELPER_PROCESS=1",
			"GO_HELPER_EXIT_CODE="+strconv.Itoa(exitCode),
			"GO_HELPER_STDERR="+stderrMsg,
		)
		return cmd
	}
}

// TestUpdateDelegatesToShll verifies that both shll-managed and
// Homebrew-managed binaries delegate up to `shll update idea` whenever `shll`
// is on PATH, never invoke brew, treat `--skip-brew-update` as a no-op, and
// propagate non-zero exit codes via *DelegatedExitError.
func TestUpdateDelegatesToShll(t *testing.T) {
	tests := []struct {
		name         string
		shllManaged  bool
		brewManaged  bool
		skipBrew     bool
		helperExit   int
		wantExitCode int
	}{
		{name: "shll-managed delegates", shllManaged: true, brewManaged: false, skipBrew: false, helperExit: 0},
		{name: "shll-managed ignores --skip-brew-update", shllManaged: true, brewManaged: false, skipBrew: true, helperExit: 0},
		{name: "brew-managed migrates via shll", shllManaged: false, brewManaged: true, skipBrew: false, helperExit: 0},
		{name: "propagates shll non-zero exit code", shllManaged: true, brewManaged: false, skipBrew: false, helperExit: 7, wantExitCode: 7},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubUpdateSeams(t)

			var recorded []cmdCall
			shllInstalled = func() bool { return tc.shllManaged }
			brewInstalled = func() bool { return tc.brewManaged }
			lookPath = func(file string) (string, error) {
				if file == "shll" {
					return "/fake/shll/bin/shll", nil
				}
				return "", exec.ErrNotFound
			}
			execCommandContext = newCmdRecorder(&recorded, tc.helperExit)

			var stdout, stderr bytes.Buffer
			err := Update("v0.0.1", tc.skipBrew, &stdout, &stderr)

			if tc.wantExitCode == 0 {
				if err != nil {
					t.Fatalf("Update returned unexpected err: %v", err)
				}
			} else {
				var delegatedErr *DelegatedExitError
				if !errors.As(err, &delegatedErr) {
					t.Fatalf("expected *DelegatedExitError, got %T: %v", err, err)
				}
				if got := delegatedErr.Code; got != tc.wantExitCode {
					t.Errorf("DelegatedExitError.Code = %d, want %d", got, tc.wantExitCode)
				}
				var exitErr *exec.ExitError
				if !errors.As(err, &exitErr) {
					t.Errorf("expected DelegatedExitError to wrap *exec.ExitError, got %T", err)
				}
			}

			if len(recorded) != 1 {
				t.Fatalf("expected exactly 1 subprocess invocation, got %d: %v", len(recorded), recorded)
			}
			call := recorded[0]
			if call.name != "/fake/shll/bin/shll" {
				t.Errorf("invoked binary = %q, want %q", call.name, "/fake/shll/bin/shll")
			}
			if got := strings.Join(call.args, " "); got != "update idea" {
				t.Errorf("invoked args = %q, want %q", got, "update idea")
			}
		})
	}
}

// TestUpdateShllManagedMissingShll verifies that when the binary is
// shll-managed (not brew-managed) and shll is absent from PATH, Update writes
// an actionable hint to errOut and returns an error wrapping exec.ErrNotFound.
func TestUpdateShllManagedMissingShll(t *testing.T) {
	stubUpdateSeams(t)

	var recorded []cmdCall
	shllInstalled = func() bool { return true }
	brewInstalled = func() bool { return false }
	lookPath = func(file string) (string, error) { return "", exec.ErrNotFound }
	execCommandContext = newCmdRecorder(&recorded, 0)

	var stdout, stderr bytes.Buffer
	err := Update("v0.0.1", false, &stdout, &stderr)
	if !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("expected error wrapping exec.ErrNotFound, got: %v", err)
	}
	gotStderr := stderr.String()
	for _, want := range []string{"shll not found on PATH", "https://shll.ai/install"} {
		if !strings.Contains(gotStderr, want) {
			t.Errorf("expected stderr to contain %q, got: %q", want, gotStderr)
		}
	}
	if strings.Contains(gotStderr, "https://hexokit.com") {
		t.Errorf("stderr must not reference https://hexokit.com, got: %q", gotStderr)
	}
	if len(recorded) != 0 {
		t.Errorf("expected no subprocess invocations, recorded: %v", recorded)
	}
}

// TestUpdateBrewFallbackErrorsNotDelegated verifies that captured brew update /
// brew info failures on the standalone Homebrew fallback return descriptive
// errors that are NOT *DelegatedExitError (so cmd/idea does not silence them).
func TestUpdateBrewFallbackErrorsNotDelegated(t *testing.T) {
	tests := []struct {
		name     string
		skipBrew bool
		wantMsg  string
	}{
		{name: "brew update failure", skipBrew: false, wantMsg: "brew update failed"},
		{name: "brew info failure", skipBrew: true, wantMsg: "could not determine latest version"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubUpdateSeams(t)

			var recorded []cmdCall
			shllInstalled = func() bool { return false }
			brewInstalled = func() bool { return true }
			lookPath = func(file string) (string, error) { return "", exec.ErrNotFound }
			execCommandContext = newCmdRecorderWithStderr(&recorded, 1, "simulated brew error")

			var stdout, stderr bytes.Buffer
			err := Update("v0.0.1", tc.skipBrew, &stdout, &stderr)
			if err == nil {
				t.Fatal("expected error from failing brew fallback, got nil")
			}
			var delegatedErr *DelegatedExitError
			if errors.As(err, &delegatedErr) {
				t.Fatalf("brew fallback error must NOT be *DelegatedExitError: %v", err)
			}
			if !strings.Contains(err.Error(), tc.wantMsg) || !strings.Contains(err.Error(), "simulated brew error") {
				t.Errorf("err = %q, want %q and %q", err.Error(), tc.wantMsg, "simulated brew error")
			}
		})
	}
}

// TestUpdateBrewFallbackSkipBrewUpdate drives Update down the standalone
// Homebrew fallback (shll absent on PATH, binary under /Cellar/) and asserts
// which brew subcommands are spawned. With skip=false the `brew update`
// refresh runs; with skip=true it is omitted, while `brew info` and
// `brew upgrade` run in both cases.
//
// It also pins the no-kill-path brew-safety contract (toolkit update
// standard): every recorded brew invocation's ctx must be non-nil, report NO
// deadline, and be non-cancellable (Done() == nil), so no code path can ever
// SIGKILL a brew subprocess mid-transaction. Reintroducing a
// context.WithTimeout OR context.WithCancel around any brew call site fails
// this test.
func TestUpdateBrewFallbackSkipBrewUpdate(t *testing.T) {
	tests := []struct {
		name       string
		skip       bool
		wantUpdate bool
	}{
		{name: "flag absent runs brew update", skip: false, wantUpdate: true},
		{name: "flag set skips brew update", skip: true, wantUpdate: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubUpdateSeams(t)

			var recorded []cmdCall
			shllInstalled = func() bool { return false }
			brewInstalled = func() bool { return true }
			lookPath = func(file string) (string, error) { return "", exec.ErrNotFound }
			execCommandContext = newCmdRecorder(&recorded, 0)

			var stdout, stderr bytes.Buffer
			if err := Update("v0.0.1", tc.skip, &stdout, &stderr); err != nil {
				t.Fatalf("Update returned err: %v\nstderr: %s", err, stderr.String())
			}

			hasBrewSub := func(sub string) bool {
				for _, r := range recorded {
					if r.name == "brew" && len(r.args) > 0 && r.args[0] == sub {
						return true
					}
				}
				return false
			}

			// No-kill-path contract: no brew subprocess may run under a
			// deadline-carrying OR cancellable ctx (either arms
			// exec.CommandContext's SIGKILL cancel path, which the toolkit
			// update standard forbids).
			for _, r := range recorded {
				if r.name != "brew" {
					t.Errorf("unexpected non-brew call on fallback path: %v", r)
					continue
				}
				sub := ""
				if len(r.args) > 0 {
					sub = r.args[0]
				}
				if r.ctx == nil {
					t.Errorf("brew %s invoked with a nil ctx; brew subprocesses must run with context.Background()", sub)
					continue
				}
				if deadline, ok := r.ctx.Deadline(); ok {
					t.Errorf("brew %s invoked with a ctx deadline (%v); brew subprocesses must run with no deadline", sub, deadline)
				}
				if r.ctx.Done() != nil {
					t.Errorf("brew %s invoked with a cancellable ctx; brew subprocesses must run with a non-cancellable ctx (no kill path)", sub)
				}
			}

			if !hasBrewSub("info") {
				t.Errorf("expected brew info to be invoked; recorded: %v", recorded)
			}
			if !hasBrewSub("upgrade") {
				t.Errorf("expected brew upgrade to be invoked; recorded: %v", recorded)
			}
			if got := hasBrewSub("update"); got != tc.wantUpdate {
				t.Errorf("brew update invoked = %v, want %v; recorded: %v", got, tc.wantUpdate, recorded)
			}
		})
	}
}
