package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sahil87/idea/internal/idea"
)

// buildBinary builds the idea binary to a temp location for integration tests.
func buildBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "idea")
	cmd := exec.Command("go", "build", "-o", bin, "./")
	cmd.Dir = filepath.Join(findModuleRoot(t), "cmd", "idea")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}
	return bin
}

func findModuleRoot(t *testing.T) string {
	t.Helper()
	// Walk up from cmd/ to find go.mod
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not find go.mod")
		}
		dir = parent
	}
}

func setupGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run(t, dir, "git", "init")
	run(t, dir, "git", "config", "user.email", "test@test.com")
	run(t, dir, "git", "config", "user.name", "Test")
	backlogDir := filepath.Join(dir, "fab")
	if err := os.MkdirAll(backlogDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backlogDir, "backlog.md"), []byte("# Backlog\n"), 0644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func run(t *testing.T, dir string, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v failed: %v\n%s", name, args, err, out)
	}
	return string(out)
}

func TestBareShorthand_AddsIdea(t *testing.T) {
	bin := buildBinary(t)
	repo := setupGitRepo(t)

	cmd := exec.Command(bin, "refactor auth middleware")
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("bare shorthand failed: %v\n%s", err, out)
	}
	if !strings.HasPrefix(string(out), "Added: [") {
		t.Errorf("expected 'Added: [' prefix, got: %s", out)
	}
	if !strings.Contains(string(out), "refactor auth middleware") {
		t.Errorf("expected idea text in output, got: %s", out)
	}
}

func TestBareShorthand_EmptyTextErrors(t *testing.T) {
	bin := buildBinary(t)
	repo := setupGitRepo(t)

	cmd := exec.Command(bin, "")
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatal("expected error for empty text")
	}
	if !strings.Contains(string(out), "text is required") {
		t.Errorf("expected empty text error, got: %s", out)
	}
}

func TestBareShorthand_MultipleArgsJoined(t *testing.T) {
	bin := buildBinary(t)
	repo := setupGitRepo(t)

	cmd := exec.Command(bin, "refactor", "auth", "middleware")
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("multi-arg shorthand failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "refactor auth middleware") {
		t.Errorf("expected joined text in output, got: %s", out)
	}
}

func TestSubcommand_AddStillWorks(t *testing.T) {
	bin := buildBinary(t)
	repo := setupGitRepo(t)

	cmd := exec.Command(bin, "add", "via add subcommand")
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("add subcommand failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "via add subcommand") {
		t.Errorf("expected idea text in output, got: %s", out)
	}
}

func TestSubcommand_ListStillWorks(t *testing.T) {
	bin := buildBinary(t)
	repo := setupGitRepo(t)

	// Add an idea first
	addCmd := exec.Command(bin, "add", "test idea")
	addCmd.Dir = repo
	if out, err := addCmd.CombinedOutput(); err != nil {
		t.Fatalf("add failed: %v\n%s", err, out)
	}

	cmd := exec.Command(bin, "list")
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("list subcommand failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "test idea") {
		t.Errorf("expected idea in list output, got: %s", out)
	}
}

func TestNoArgs_ShowsHelp(t *testing.T) {
	bin := buildBinary(t)
	repo := setupGitRepo(t)

	cmd := exec.Command(bin)
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("no-args failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "idea [text]") && !strings.Contains(string(out), "Backlog idea management") {
		t.Errorf("expected help output, got: %s", out)
	}
}

// writeRepoBacklog overwrites the repo's fab/backlog.md with the given content.
func writeRepoBacklog(t *testing.T, repo, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, "fab", "backlog.md"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

// runSplit runs the binary capturing stdout and stderr separately. The nil
// environment inherits the process environment.
func runSplit(t *testing.T, bin, repo string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	return runSplitEnv(t, bin, repo, nil, args...)
}

// readRepoBacklog returns the current contents of the repo's fab/backlog.md.
func readRepoBacklog(t *testing.T, repo string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repo, "fab", "backlog.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestRouting_LsAliasAndBareShorthand verifies command routing: "ls" resolves
// to the list subcommand (never the root bare-text add shorthand, which would
// silently append a junk "ls" idea), while bare text starting with a non-alias
// word still routes to add.
func TestRouting_LsAliasAndBareShorthand(t *testing.T) {
	bin := buildBinary(t)

	tests := []struct {
		name       string
		args       []string
		equivalent []string // when non-nil, stdout must match running these args on the same repo state
		wantAdded  string   // when non-empty, the backlog must gain an idea containing this text
	}{
		{
			name:       "ls routes to list",
			args:       []string{"ls"},
			equivalent: []string{"list"},
		},
		{
			name:       "ls --json routes to list --json",
			args:       []string{"ls", "--json"},
			equivalent: []string{"list", "--json"},
		},
		{
			name:      "non-alias bare text routes to add shorthand",
			args:      []string{"lsx", "some", "text"},
			wantAdded: "lsx some text",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := setupGitRepo(t)
			writeRepoBacklog(t, repo, "# Backlog\n\n- [ ] [ab12] 2026-06-01: seeded idea\n")
			before := readRepoBacklog(t, repo)

			stdout, stderr, err := runSplit(t, bin, repo, tt.args...)
			if err != nil {
				t.Fatalf("%v failed: %v\nstdout=%q stderr=%q", tt.args, err, stdout, stderr)
			}

			if tt.equivalent != nil {
				wantOut, wantErr, eqErr := runSplit(t, bin, repo, tt.equivalent...)
				if eqErr != nil {
					t.Fatalf("%v failed: %v\nstdout=%q stderr=%q", tt.equivalent, eqErr, wantOut, wantErr)
				}
				if stdout != wantOut {
					t.Errorf("%v stdout = %q, want %q (output of %v)", tt.args, stdout, wantOut, tt.equivalent)
				}
			}

			after := readRepoBacklog(t, repo)
			if tt.wantAdded != "" {
				if !strings.HasPrefix(stdout, "Added: [") {
					t.Errorf("expected 'Added: [' prefix on stdout, got %q", stdout)
				}
				if !strings.Contains(after, tt.wantAdded) {
					t.Errorf("expected backlog to gain idea %q, got:\n%s", tt.wantAdded, after)
				}
			} else if after != before {
				t.Errorf("backlog changed by %v:\nbefore:\n%s\nafter:\n%s", tt.args, before, after)
			}
		})
	}
}

// TestDone_BackfillNoticeOnStderr verifies the advisory backfill notice goes to
// stderr (with the correct count) while stdout carries only the confirmation.
func TestDone_BackfillNoticeOnStderr(t *testing.T) {
	bin := buildBinary(t)
	repo := setupGitRepo(t)

	// Two dateless ideas; marking one done forces a save that backfills BOTH
	// (normalize-on-write), so the notice should report 2.
	writeRepoBacklog(t, repo, "- [ ] [rk7t] dateless one\n- [ ] [c3d4] dateless two\n")

	stdout, stderr, err := runSplit(t, bin, repo, "done", "rk7t")
	if err != nil {
		t.Fatalf("done failed: %v\nstdout=%q stderr=%q", err, stdout, stderr)
	}
	if !strings.Contains(stderr, "note: stamped today's date on 2 previously-dateless item(s)") {
		t.Errorf("expected backfill notice on stderr, got stderr=%q", stderr)
	}
	if strings.Contains(stdout, "stamped today's date") {
		t.Errorf("backfill notice leaked onto stdout: %q", stdout)
	}
	if !strings.HasPrefix(stdout, "Done: ") {
		t.Errorf("expected confirmation on stdout, got %q", stdout)
	}
}

// TestDone_NoBackfillNoticeWhenDated verifies the notice is suppressed when no
// dateless items are stamped (count == 0).
func TestDone_NoBackfillNoticeWhenDated(t *testing.T) {
	bin := buildBinary(t)
	repo := setupGitRepo(t)

	writeRepoBacklog(t, repo, "- [ ] [rk7t] 2025-06-15: already dated\n")

	stdout, stderr, err := runSplit(t, bin, repo, "done", "rk7t")
	if err != nil {
		t.Fatalf("done failed: %v\nstdout=%q stderr=%q", err, stdout, stderr)
	}
	if strings.Contains(stderr, "stamped today's date") {
		t.Errorf("expected no backfill notice on stderr, got %q", stderr)
	}
	if !strings.HasPrefix(stdout, "Done: ") {
		t.Errorf("expected confirmation on stdout, got %q", stdout)
	}
}

// TestAdd_MultilineTextSingleLine pins the multiline-escape contract end to
// end: adding text with embedded newlines grows the backlog by exactly one
// physical line and the Added: confirmation stays a single escaped line.
func TestAdd_MultilineTextSingleLine(t *testing.T) {
	bin := buildBinary(t)
	repo := setupGitRepo(t)

	text := "first line\n\nsecond paragraph\n- [ ] looks like a task"
	stdout, stderr, err := runSplit(t, bin, repo, "add", "--id", "ab12", text)
	if err != nil {
		t.Fatalf("add failed: %v\nstdout=%q stderr=%q", err, stdout, stderr)
	}
	if got := strings.Count(stdout, "\n"); got != 1 {
		t.Errorf("Added: confirmation spans %d lines, want 1: %q", got, stdout)
	}
	if !strings.HasPrefix(stdout, "Added: [ab12]") {
		t.Errorf("unexpected confirmation prefix: %q", stdout)
	}
	if !strings.Contains(stdout, `first line\n\nsecond paragraph\n- [ ] looks like a task`) {
		t.Errorf("confirmation should carry the escaped text, got %q", stdout)
	}

	data, err := os.ReadFile(filepath.Join(repo, "fab", "backlog.md"))
	if err != nil {
		t.Fatal(err)
	}
	content := strings.TrimSuffix(string(data), "\n")
	if lines := strings.Split(content, "\n"); len(lines) != 2 { // "# Backlog" + 1 idea line
		t.Errorf("backlog has %d physical lines, want 2:\n%q", len(lines), string(data))
	}
}

// TestShow_MultilineRendersRealNewlines verifies plain show unescapes for
// display while --json carries real newlines in the text field.
func TestShow_MultilineRendersRealNewlines(t *testing.T) {
	bin := buildBinary(t)
	repo := setupGitRepo(t)
	writeRepoBacklog(t, repo, "- [ ] [ab12] 2026-06-10: first line\\n\\nsecond paragraph\n")

	stdout, stderr, err := runSplit(t, bin, repo, "show", "ab12")
	if err != nil {
		t.Fatalf("show failed: %v\nstdout=%q stderr=%q", err, stdout, stderr)
	}
	want := "- [ ] [ab12] 2026-06-10: first line\n\nsecond paragraph\n"
	if stdout != want {
		t.Errorf("show output:\ngot:  %q\nwant: %q", stdout, want)
	}

	jsonOut, _, err := runSplit(t, bin, repo, "show", "ab12", "--json")
	if err != nil {
		t.Fatalf("show --json failed: %v", err)
	}
	var decoded struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(jsonOut), &decoded); err != nil {
		t.Fatalf("decode show --json: %v\noutput=%q", err, jsonOut)
	}
	if decoded.Text != "first line\n\nsecond paragraph" {
		t.Errorf("json text = %q, want real newlines", decoded.Text)
	}
}

// TestList_MultilineStaysEscapedSingleLine verifies list keeps the
// line-per-record guarantee: multiline ideas print in escaped form.
func TestList_MultilineStaysEscapedSingleLine(t *testing.T) {
	bin := buildBinary(t)
	repo := setupGitRepo(t)
	writeRepoBacklog(t, repo, "- [ ] [ab12] 2026-06-10: first line\\n\\nsecond paragraph\n")

	stdout, stderr, err := runSplit(t, bin, repo, "list")
	if err != nil {
		t.Fatalf("list failed: %v\nstdout=%q stderr=%q", err, stdout, stderr)
	}
	want := "- [ ] [ab12] 2026-06-10: first line\\n\\nsecond paragraph\n"
	if stdout != want {
		t.Errorf("list output:\ngot:  %q\nwant: %q", stdout, want)
	}
}

// TestPrune_CLIOutputContract verifies the prune wiring end to end: the bare
// dry run lists the removable lines on stdout with the confirm hint on stderr
// and writes nothing; --force rewrites the file and prints a count only; the
// empty case prints the no-op message and leaves the file untouched in both
// modes. exit 0 on every path is implied by err == nil from runSplit.
func TestPrune_CLIOutputContract(t *testing.T) {
	bin := buildBinary(t)

	mixed := "# Backlog\n\n- [ ] [op3n] 2026-06-01: keep me\n- [x] [d0ne] 2026-06-02: prune me\n- [x] [d1ne] 2026-06-03: prune me too\n"
	allOpen := "- [ ] [op3n] 2026-06-01: keep me\n"

	tests := []struct {
		name        string
		backlog     string
		args        []string
		wantStdout  string
		wantStderr  string
		wantBacklog string // "" means unchanged
	}{
		{
			name:       "dry run lists done ideas on stdout, count header + hint on stderr",
			backlog:    mixed,
			args:       []string{"prune"},
			wantStdout: "- [x] [d0ne] 2026-06-02: prune me\n- [x] [d1ne] 2026-06-03: prune me too\n",
			// Non-TTY (piped) path: the leading count header (feature B) plus
			// the classic trailing fallback hint, in that order.
			wantStderr: "2 done idea(s) would be pruned\nRe-run with --yes (or --force) to confirm.\n",
		},
		{
			name:        "force prints count only and removes the done lines",
			backlog:     mixed,
			args:        []string{"prune", "--force"},
			wantStdout:  "Pruned 2 done idea(s).\n",
			wantStderr:  "",
			wantBacklog: "# Backlog\n\n- [ ] [op3n] 2026-06-01: keep me\n",
		},
		{
			name:       "no done ideas dry run",
			backlog:    allOpen,
			args:       []string{"prune"},
			wantStdout: "No done ideas to prune.\n",
			wantStderr: "",
		},
		{
			name:       "no done ideas force",
			backlog:    allOpen,
			args:       []string{"prune", "--force"},
			wantStdout: "No done ideas to prune.\n",
			wantStderr: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := setupGitRepo(t)
			writeRepoBacklog(t, repo, tt.backlog)

			stdout, stderr, err := runSplit(t, bin, repo, tt.args...)
			if err != nil {
				t.Fatalf("%v failed: %v\nstdout=%q stderr=%q", tt.args, err, stdout, stderr)
			}
			if stdout != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", stdout, tt.wantStdout)
			}
			if stderr != tt.wantStderr {
				t.Errorf("stderr = %q, want %q", stderr, tt.wantStderr)
			}

			want := tt.wantBacklog
			if want == "" {
				want = tt.backlog
			}
			if got := readRepoBacklog(t, repo); got != want {
				t.Errorf("backlog:\ngot:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// writeEditorScript writes an executable shell script (a fake $EDITOR or
// $VISUAL) into a temp dir and returns its path. The body runs under sh with
// the editor buffer path as $1.
func writeEditorScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-editor.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	return path
}

// editorEnv returns the inherited environment with any host VISUAL/EDITOR
// scrubbed (so the developer's or CI's editor cannot shadow the per-case
// fakes — resolution order is under test), plus the given overrides.
func editorEnv(overrides ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "VISUAL=") || strings.HasPrefix(kv, "EDITOR=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, overrides...)
}

// runSplitEnv is runSplit with an explicit environment.
func runSplitEnv(t *testing.T, bin, repo string, env []string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = repo
	cmd.Env = env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err = cmd.Run()
	return outBuf.String(), errBuf.String(), err
}

// TestEdit_EditorForm covers the one-arg editor-based form of `idea edit`
// end to end with fake $EDITOR/$VISUAL shell scripts, plus the two-arg
// tripwire regression. The side file (exposed to scripts as $SIDE) doubles
// as the editor-invocation tripwire and the captured-buffer recorder.
func TestEdit_EditorForm(t *testing.T) {
	bin := buildBinary(t)

	const seed = "# Backlog\n\n- [ ] [ab12] 2026-06-10: hello\n"

	tests := []struct {
		name        string
		backlog     string // initial backlog; defaults to seed when ""
		editor      string // $EDITOR fake script body ("" = EDITOR unset)
		visual      string // $VISUAL fake script body ("" = VISUAL unset)
		args        []string
		wantErr     bool
		wantStdout  string   // exact stdout
		wantStderr  []string // required stderr substrings
		noStderr    []string // forbidden stderr substrings
		wantBacklog string   // expected final backlog; "" = byte-identical to initial
		wantSide    string   // required side-file content (checked when non-empty)
		sideAbsent  bool     // assert the side file was never created (tripwire)
	}{
		{
			name:        "editor rewrite persists canonically",
			editor:      `printf 'rewritten by editor\n' > "$1"`,
			args:        []string{"edit", "ab12"},
			wantStdout:  "Updated: - [ ] [ab12] 2026-06-10: rewritten by editor\n",
			wantBacklog: "# Backlog\n\n- [ ] [ab12] 2026-06-10: rewritten by editor\n",
		},
		{
			name:        "multiline round-trip: decoded buffer in, re-escaped line out",
			backlog:     "# Backlog\n\n- [ ] [ab12] 2026-06-10: a\\nb\n",
			editor:      `cat "$1" > "$SIDE"; printf 'x\ny\n' > "$1"`,
			args:        []string{"edit", "ab12"},
			wantStdout:  "Updated: - [ ] [ab12] 2026-06-10: x\\ny\n",
			wantBacklog: "# Backlog\n\n- [ ] [ab12] 2026-06-10: x\\ny\n",
			wantSide:    "a\nb", // the editor saw DECODED text: real newline, no escapes
		},
		{
			name:       "trailing LF appended by editor does not change the idea",
			editor:     `printf '\n' >> "$1"`,
			args:       []string{"edit", "ab12"},
			wantStdout: "",
			wantStderr: []string{"note: text unchanged — nothing to do"},
		},
		{
			name:       "editor non-zero exit aborts without changes",
			editor:     `printf 'discarded edit\n' > "$1"; exit 3`,
			args:       []string{"edit", "ab12"},
			wantErr:    true,
			wantStdout: "",
			wantStderr: []string{"ERROR:", "idea unchanged"},
		},
		{
			name:       "unchanged buffer is a no-op with no normalize side effect",
			backlog:    "# Backlog\n\n- [ ] [ab12] 2026-06-10: hello\n* [ ] [zz99] dateless passenger\n",
			editor:     `exit 0`,
			args:       []string{"edit", "ab12"},
			wantStdout: "",
			wantStderr: []string{"note: text unchanged — nothing to do"},
		},
		{
			// The stored text itself ends in an LF (escaped `\n` on disk).
			// An untouched session must be a byte-identical no-op: the
			// pre-strip buffer equals the text even though the strip-one
			// rule would eat the trailing LF.
			name:       "untouched LF-terminated text is a byte-identical no-op",
			backlog:    "# Backlog\n\n- [ ] [ab12] 2026-06-10: hello\\n\n",
			editor:     `exit 0`,
			args:       []string{"edit", "ab12"},
			wantStdout: "",
			wantStderr: []string{"note: text unchanged — nothing to do"},
		},
		{
			// Metadata-only save on unchanged LF-terminated text: the date
			// changes but the text (including its trailing LF) is preserved
			// verbatim — the forced save must not apply the strip-one rule.
			name:        "--date on unchanged LF-terminated text preserves the text verbatim",
			backlog:     "# Backlog\n\n- [ ] [ab12] 2026-06-10: hello\\n\n",
			editor:      `exit 0`,
			args:        []string{"edit", "ab12", "--date", "2026-01-01"},
			wantStdout:  "Updated: - [ ] [ab12] 2026-01-01: hello\\n\n",
			noStderr:    []string{"unchanged"},
			wantBacklog: "# Backlog\n\n- [ ] [ab12] 2026-01-01: hello\\n\n",
		},
		{
			name:       "emptied buffer is refused",
			editor:     `: > "$1"`,
			args:       []string{"edit", "ab12"},
			wantErr:    true,
			wantStdout: "",
			wantStderr: []string{"ERROR:", "empty"},
		},
		{
			name:        "VISUAL wins over EDITOR",
			editor:      `touch "$SIDE"`, // tripwire: must not run
			visual:      `printf 'via visual\n' > "$1"`,
			args:        []string{"edit", "ab12"},
			wantStdout:  "Updated: - [ ] [ab12] 2026-06-10: via visual\n",
			wantBacklog: "# Backlog\n\n- [ ] [ab12] 2026-06-10: via visual\n",
			sideAbsent:  true,
		},
		{
			name:        "two-arg form never launches the editor",
			editor:      `touch "$SIDE"`, // tripwire: must not run
			args:        []string{"edit", "ab12", "inline replacement"},
			wantStdout:  "Updated: - [ ] [ab12] 2026-06-10: inline replacement\n",
			wantBacklog: "# Backlog\n\n- [ ] [ab12] 2026-06-10: inline replacement\n",
			sideAbsent:  true,
		},
		{
			name:        "--date with unchanged text suppresses the no-op",
			editor:      `exit 0`,
			args:        []string{"edit", "ab12", "--date", "2026-01-01"},
			wantStdout:  "Updated: - [ ] [ab12] 2026-01-01: hello\n",
			noStderr:    []string{"unchanged"},
			wantBacklog: "# Backlog\n\n- [ ] [ab12] 2026-01-01: hello\n",
		},
		{
			name:       "ambiguous query refused before editor launch",
			backlog:    "# Backlog\n\n- [ ] [ab12] 2026-06-10: hello one\n- [ ] [cd34] 2026-06-10: hello two\n",
			editor:     `touch "$SIDE"`, // tripwire: must not run
			args:       []string{"edit", "hello"},
			wantErr:    true,
			wantStdout: "",
			wantStderr: []string{"Multiple matches"},
			sideAbsent: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := setupGitRepo(t)
			initial := tt.backlog
			if initial == "" {
				initial = seed
			}
			writeRepoBacklog(t, repo, initial)

			side := filepath.Join(t.TempDir(), "side")
			env := editorEnv("SIDE=" + side)
			if tt.editor != "" {
				env = append(env, "EDITOR="+writeEditorScript(t, tt.editor))
			}
			if tt.visual != "" {
				env = append(env, "VISUAL="+writeEditorScript(t, tt.visual))
			}

			stdout, stderr, err := runSplitEnv(t, bin, repo, env, tt.args...)
			if tt.wantErr != (err != nil) {
				t.Fatalf("err = %v, wantErr = %v\nstdout=%q stderr=%q", err, tt.wantErr, stdout, stderr)
			}
			if stdout != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", stdout, tt.wantStdout)
			}
			for _, want := range tt.wantStderr {
				if !strings.Contains(stderr, want) {
					t.Errorf("stderr = %q, want substring %q", stderr, want)
				}
			}
			for _, banned := range tt.noStderr {
				if strings.Contains(stderr, banned) {
					t.Errorf("stderr = %q, must not contain %q", stderr, banned)
				}
			}

			wantBacklog := tt.wantBacklog
			if wantBacklog == "" {
				wantBacklog = initial
			}
			if got := readRepoBacklog(t, repo); got != wantBacklog {
				t.Errorf("backlog:\ngot:  %q\nwant: %q", got, wantBacklog)
			}

			if tt.sideAbsent {
				if _, statErr := os.Stat(side); !os.IsNotExist(statErr) {
					t.Errorf("editor tripwire fired: side file exists (stat err = %v)", statErr)
				}
			}
			if tt.wantSide != "" {
				b, readErr := os.ReadFile(side)
				if readErr != nil {
					t.Fatalf("read side file: %v", readErr)
				}
				if string(b) != tt.wantSide {
					t.Errorf("editor buffer = %q, want %q", string(b), tt.wantSide)
				}
			}
		})
	}
}

// TestEdit_MultilineSingleLineConfirmation verifies the Updated: confirmation
// (via FormatLine) stays a single escaped line for multiline replacement text.
func TestEdit_MultilineSingleLineConfirmation(t *testing.T) {
	bin := buildBinary(t)
	repo := setupGitRepo(t)
	writeRepoBacklog(t, repo, "- [ ] [ab12] 2026-06-10: old text\n")

	stdout, stderr, err := runSplit(t, bin, repo, "edit", "ab12", "new first\nnew second")
	if err != nil {
		t.Fatalf("edit failed: %v\nstdout=%q stderr=%q", err, stdout, stderr)
	}
	want := "Updated: - [ ] [ab12] 2026-06-10: new first\\nnew second\n"
	if stdout != want {
		t.Errorf("edit confirmation:\ngot:  %q\nwant: %q", stdout, want)
	}
}

// TestList_IDFilter covers the optional [id...] positional filter: listing only
// the requested IDs, the warn-and-list-the-rest behavior for well-formed-but-
// absent IDs, and the usage error for a malformed ID. The subprocess pipes its
// output, so list emits canonical FormatLine lines (the non-TTY path) — which
// also pins the pipe contract (no ANSI, no truncation).
func TestList_IDFilter(t *testing.T) {
	bin := buildBinary(t)

	const seed = "# Backlog\n\n" +
		"- [ ] [ab12] 2026-06-01: first idea\n" +
		"- [ ] [cd34] 2026-06-02: second idea\n" +
		"- [ ] [ef56] 2026-06-03: third idea\n"

	tests := []struct {
		name       string
		args       []string
		wantStdout string
		wantStderr []string // required stderr substrings
		noStdout   []string // forbidden stdout substrings
		wantErr    bool
	}{
		{
			name:       "filter to a subset by id",
			args:       []string{"ls", "ab12", "ef56", "--sort", "id"},
			wantStdout: "- [ ] [ab12] 2026-06-01: first idea\n- [ ] [ef56] 2026-06-03: third idea\n",
			noStdout:   []string{"cd34"},
		},
		{
			name:       "unknown id warns on stderr and lists the rest",
			args:       []string{"ls", "ab12", "zzzz"},
			wantStdout: "- [ ] [ab12] 2026-06-01: first idea\n",
			wantStderr: []string{`no idea with ID "zzzz"`},
			noStdout:   []string{"zzzz"},
		},
		{
			name:       "all-unknown ids warn and fall through to empty message",
			args:       []string{"ls", "yyyy", "zzzz"},
			wantStdout: "No ideas found.\n",
			wantStderr: []string{`no idea with ID "yyyy"`, `no idea with ID "zzzz"`},
		},
		{
			name:    "malformed id is a usage error",
			args:    []string{"ls", "TOOLONG"},
			wantErr: true,
			wantStderr: []string{
				"invalid ID",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := setupGitRepo(t)
			writeRepoBacklog(t, repo, seed)

			stdout, stderr, err := runSplit(t, bin, repo, tt.args...)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got none\nstdout=%q stderr=%q", stdout, stderr)
				}
			} else if err != nil {
				t.Fatalf("%v failed: %v\nstdout=%q stderr=%q", tt.args, err, stdout, stderr)
			}

			if tt.wantStdout != "" && stdout != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", stdout, tt.wantStdout)
			}
			for _, sub := range tt.wantStderr {
				if !strings.Contains(stderr, sub) {
					t.Errorf("stderr %q missing %q", stderr, sub)
				}
			}
			for _, sub := range tt.noStdout {
				if strings.Contains(stdout, sub) {
					t.Errorf("stdout %q should not contain %q", stdout, sub)
				}
			}
		})
	}
}

// TestList_PipedOutputIsCanonical pins the pipe contract: piped `ls` and
// `ls --full` emit byte-identical canonical FormatLine output (no ANSI, no
// ellipsis truncation) regardless of --full, since the subprocess is not a TTY.
func TestList_PipedOutputIsCanonical(t *testing.T) {
	bin := buildBinary(t)
	repo := setupGitRepo(t)
	// A long idea that WOULD truncate on a narrow terminal.
	long := strings.Repeat("x", 300)
	writeRepoBacklog(t, repo, "- [ ] [ab12] 2026-06-01: "+long+"\n")

	plain, _, err := runSplit(t, bin, repo, "ls")
	if err != nil {
		t.Fatalf("ls failed: %v", err)
	}
	full, _, err := runSplit(t, bin, repo, "ls", "--full")
	if err != nil {
		t.Fatalf("ls --full failed: %v", err)
	}
	want := "- [ ] [ab12] 2026-06-01: " + long + "\n"
	if plain != want {
		t.Errorf("piped ls stdout:\ngot:  %q\nwant: %q", plain, want)
	}
	if full != want {
		t.Errorf("piped ls --full stdout:\ngot:  %q\nwant: %q", full, want)
	}
	if strings.Contains(plain, "\033[") || strings.Contains(plain, "…") {
		t.Errorf("piped output leaked ANSI/ellipsis: %q", plain)
	}
}

// TestList_Stale covers the --stale filter end to end: strictly-older-than
// filtering against a fixed-date backlog (both "90d" and bare "90"), open-only
// semantics (mutual exclusion with --done/--all exits 2), composition with the
// [id...] positional filter and --sort/--reverse, piped output staying
// canonical FormatLine bytes, and invalid values exiting 2 as usage errors.
func TestList_Stale(t *testing.T) {
	bin := buildBinary(t)

	// All fixture dates are fixed and far from any plausible "today" (far past
	// for stale, far future for fresh) so the seeded backlog never depends on
	// the test process and the binary agreeing on the wall clock — the two call
	// time.Now() independently, and today-relative fixtures would flake across
	// a midnight boundary. The exact same-day boundary semantics are pinned by
	// the internal/idea unit tests, which inject a fixed clock.
	seed := "# Backlog\n\n" +
		"- [ ] [old1] 2020-01-01: ancient one\n" +
		"- [ ] [old2] 2019-06-01: ancient two\n" +
		"- [ ] [new1] 2099-01-01: far-future fresh idea\n" +
		"- [x] [d0ne] 2018-01-01: done ancient\n"

	// Default sort is date ascending, so the stale set is old2 (2019) then
	// old1 (2020).
	const staleDateOrder = "- [ ] [old2] 2019-06-01: ancient two\n" +
		"- [ ] [old1] 2020-01-01: ancient one\n"

	tests := []struct {
		name       string
		backlog    string // overrides seed when non-empty
		args       []string
		wantStdout string
		wantStderr []string // required stderr substrings
		noStdout   []string // forbidden stdout substrings
		noStderr   []string // forbidden stderr substrings
		wantExit   int      // 0 means success
	}{
		{
			name:       "90d filters to strictly-older open ideas",
			args:       []string{"list", "--stale", "90d"},
			wantStdout: staleDateOrder,
			noStdout:   []string{"new1", "d0ne"},
		},
		{
			name:       "bare 90 parses like 90d",
			args:       []string{"ls", "--stale", "90"},
			wantStdout: staleDateOrder,
		},
		{
			name: "--sort id applies to the filtered set",
			args: []string{"list", "--stale", "90d", "--sort", "id"},
			wantStdout: "- [ ] [old1] 2020-01-01: ancient one\n" +
				"- [ ] [old2] 2019-06-01: ancient two\n",
		},
		{
			name: "--reverse applies to the filtered set",
			args: []string{"list", "--stale", "90d", "--reverse"},
			wantStdout: "- [ ] [old1] 2020-01-01: ancient one\n" +
				"- [ ] [old2] 2019-06-01: ancient two\n",
		},
		{
			name:       "id filter intersects; existing-but-fresh id warns nothing",
			args:       []string{"ls", "old1", "new1", "--stale", "30d"},
			wantStdout: "- [ ] [old1] 2020-01-01: ancient one\n",
			noStdout:   []string{"new1"},
			noStderr:   []string{"new1"},
		},
		{
			name:       "absent id still warns under --stale",
			args:       []string{"ls", "old1", "zzzz", "--stale", "30d"},
			wantStdout: "- [ ] [old1] 2020-01-01: ancient one\n",
			wantStderr: []string{`no idea with ID "zzzz"`},
		},
		{
			name:       "piped --stale output is canonical bytes",
			backlog:    "- [ ] [long] 2020-01-01: " + strings.Repeat("x", 300) + "\n",
			args:       []string{"list", "--stale", "90d"},
			wantStdout: "- [ ] [long] 2020-01-01: " + strings.Repeat("x", 300) + "\n",
		},
		{
			name:       "zero threshold keeps everything older than today",
			args:       []string{"list", "--stale", "0"},
			wantStdout: staleDateOrder,
			noStdout:   []string{"new1", "d0ne"},
		},
		{
			name:       "--stale with --done is a usage error",
			args:       []string{"list", "--stale", "90d", "--done"},
			wantStderr: []string{"--stale cannot be combined"},
			wantExit:   2,
		},
		{
			name:       "--stale with --all is a usage error",
			args:       []string{"list", "--stale", "90d", "--all"},
			wantStderr: []string{"--stale cannot be combined"},
			wantExit:   2,
		},
		{
			name:       "garbage value is a usage error",
			args:       []string{"list", "--stale", "abc"},
			wantStderr: []string{"invalid stale duration"},
			wantExit:   2,
		},
		{
			name:       "negative value is a usage error",
			args:       []string{"list", "--stale=-5"},
			wantStderr: []string{"invalid stale duration"},
			wantExit:   2,
		},
		{
			name:       "non-day unit is a usage error",
			args:       []string{"list", "--stale", "90h"},
			wantStderr: []string{"invalid stale duration"},
			wantExit:   2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := setupGitRepo(t)
			content := seed
			if tt.backlog != "" {
				content = tt.backlog
			}
			writeRepoBacklog(t, repo, content)

			stdout, stderr, err := runSplit(t, bin, repo, tt.args...)
			if got := exitCodeOf(t, err); got != tt.wantExit {
				t.Fatalf("exit code = %d, want %d\nstdout=%q stderr=%q", got, tt.wantExit, stdout, stderr)
			}

			if tt.wantStdout != "" && stdout != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", stdout, tt.wantStdout)
			}
			for _, sub := range tt.wantStderr {
				if !strings.Contains(stderr, sub) {
					t.Errorf("stderr %q missing %q", stderr, sub)
				}
			}
			for _, sub := range tt.noStdout {
				if strings.Contains(stdout, sub) {
					t.Errorf("stdout %q should not contain %q", stdout, sub)
				}
			}
			for _, sub := range tt.noStderr {
				if strings.Contains(stderr, sub) {
					t.Errorf("stderr %q should not contain %q", stderr, sub)
				}
			}
			// The subprocess is piped, so output must be canonical: no ANSI,
			// no ellipsis truncation (Constitution VI pipe contract).
			if strings.Contains(stdout, "\033[") || strings.Contains(stdout, "…") {
				t.Errorf("piped output leaked ANSI/ellipsis: %q", stdout)
			}
		})
	}
}

// TestList_StaleJSON verifies --stale composes with --json: same
// {id,date,status,text} schema, only the stale rows.
func TestList_StaleJSON(t *testing.T) {
	bin := buildBinary(t)
	repo := setupGitRepo(t)
	// Fixed far-past/far-future dates keep the fixture independent of the wall
	// clock (see TestList_Stale's seed comment).
	writeRepoBacklog(t, repo, "# Backlog\n\n"+
		"- [ ] [old1] 2020-01-01: ancient idea\n"+
		"- [ ] [new1] 2099-01-01: far-future fresh idea\n"+
		"- [x] [d0ne] 2018-01-01: done ancient\n")

	stdout, _, err := runSplit(t, bin, repo, "list", "--stale", "90d", "--json")
	if err != nil {
		t.Fatalf("list --stale --json failed: %v", err)
	}

	var records []struct {
		ID     string `json:"id"`
		Date   string `json:"date"`
		Status string `json:"status"`
		Text   string `json:"text"`
	}
	if err := json.Unmarshal([]byte(stdout), &records); err != nil {
		t.Fatalf("decode --json output: %v\noutput=%q", err, stdout)
	}
	if len(records) != 1 || records[0].ID != "old1" {
		t.Errorf("--stale --json records = %+v, want exactly [old1]", records)
	}
	if records[0].Status != "open" {
		t.Errorf("status = %q, want %q", records[0].Status, "open")
	}
	// Schema field order is part of the public contract (Constitution VI).
	idIdx := strings.Index(stdout, `"id"`)
	dateIdx := strings.Index(stdout, `"date"`)
	statusIdx := strings.Index(stdout, `"status"`)
	textIdx := strings.Index(stdout, `"text"`)
	if !(0 < idIdx && idIdx < dateIdx && dateIdx < statusIdx && statusIdx < textIdx) {
		t.Errorf("json field order broken in %q (want id,date,status,text)", stdout)
	}
}

// TestPrune_CountHeaderAndDecisionMatrix covers feature B (the leading stderr
// count header) and the non-TTY rows of the feature E decision matrix. The
// subprocess pipes stdout (never a TTY), so: no-force prints the header + the
// removable lines on stdout + the trailing fallback hint and never prompts;
// --force deletes immediately. The interactive TTY prompt is verified at the
// seam level (internal/idea term tests) since it requires a real terminal.
func TestPrune_CountHeaderAndDecisionMatrix(t *testing.T) {
	bin := buildBinary(t)

	mixed := "# Backlog\n\n" +
		"- [ ] [op3n] 2026-06-01: keep me\n" +
		"- [x] [d0ne] 2026-06-02: prune me\n" +
		"- [x] [d1ne] 2026-06-03: prune me too\n"

	tests := []struct {
		name        string
		args        []string
		wantStdout  string
		wantStderr  []string // required stderr substrings (in addition to header)
		noStderr    []string // forbidden stderr substrings
		wantBacklog string   // "" means unchanged
	}{
		{
			name:       "non-tty no-force: header + lines on stdout + fallback hint, no prompt",
			args:       []string{"prune"},
			wantStdout: "- [x] [d0ne] 2026-06-02: prune me\n- [x] [d1ne] 2026-06-03: prune me too\n",
			wantStderr: []string{"2 done idea(s) would be pruned", "Re-run with --yes (or --force) to confirm."},
			noStderr:   []string{"[y/N]"},
		},
		{
			name:        "non-tty force: deletes immediately, count only",
			args:        []string{"prune", "--force"},
			wantStdout:  "Pruned 2 done idea(s).\n",
			noStderr:    []string{"would be pruned", "[y/N]"},
			wantBacklog: "# Backlog\n\n- [ ] [op3n] 2026-06-01: keep me\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := setupGitRepo(t)
			writeRepoBacklog(t, repo, mixed)

			stdout, stderr, err := runSplit(t, bin, repo, tt.args...)
			if err != nil {
				t.Fatalf("%v failed: %v\nstdout=%q stderr=%q", tt.args, err, stdout, stderr)
			}
			if stdout != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", stdout, tt.wantStdout)
			}
			for _, sub := range tt.wantStderr {
				if !strings.Contains(stderr, sub) {
					t.Errorf("stderr %q missing %q", stderr, sub)
				}
			}
			for _, sub := range tt.noStderr {
				if strings.Contains(stderr, sub) {
					t.Errorf("stderr %q should not contain %q", stderr, sub)
				}
			}

			want := tt.wantBacklog
			if want == "" {
				want = mixed
			}
			if got := readRepoBacklog(t, repo); got != want {
				t.Errorf("backlog:\ngot:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// TestConfirmPrune covers the [y/N] confirm logic in-process (feature E). It
// reads cmd.InOrStdin(), so it is unit-testable without a PTY by feeding a
// buffer: only "y"/"yes" (case-insensitive, trimmed) confirm; everything else —
// including bare Enter and EOF (no input) — aborts. The TTY gating that decides
// whether confirmPrune is even reached is exercised by the seam tests; here we
// pin the decision itself.
func TestConfirmPrune(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{name: "y confirms", input: "y\n", want: true},
		{name: "yes confirms", input: "yes\n", want: true},
		{name: "uppercase Y confirms", input: "Y\n", want: true},
		{name: "YES confirms", input: "YES\n", want: true},
		{name: "y with surrounding spaces confirms", input: "  y  \n", want: true},
		{name: "n aborts", input: "n\n", want: false},
		{name: "no aborts", input: "no\n", want: false},
		{name: "bare enter aborts", input: "\n", want: false},
		{name: "EOF (no input) aborts", input: "", want: false},
		{name: "garbage aborts", input: "yep\n", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := newRootCmd()
			cmd.SetIn(strings.NewReader(tt.input))
			cmd.SetErr(&bytes.Buffer{}) // swallow the prompt
			if got := confirmPrune(cmd, 2); got != tt.want {
				t.Errorf("confirmPrune(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

// TestPrune_ConfirmedDeleteAndAbort proves the two file-state outcomes of the
// interactive confirm (closing acceptance A-008's TTY rows and A-011 with real
// tests rather than code inspection): a "y"/"yes" answer deletes exactly like
// --force, while any abort answer leaves the backlog byte-identical. It mirrors
// the prune RunE guard — idea.Prune(path, true) runs only when confirmPrune
// returns true — using the real internal/idea seam, so the confirm logic and
// the resulting write (or no-write) are tested together without a PTY.
func TestPrune_ConfirmedDeleteAndAbort(t *testing.T) {
	const mixed = "# Backlog\n\n" +
		"- [ ] [op3n] 2026-06-01: keep me\n" +
		"- [x] [d0ne] 2026-06-02: prune me\n" +
		"- [x] [d1ne] 2026-06-03: prune me too\n"
	const pruned = "# Backlog\n\n- [ ] [op3n] 2026-06-01: keep me\n"

	tests := []struct {
		name        string
		input       string
		wantConfirm bool
		wantBacklog string
	}{
		{name: "y deletes the done ideas", input: "y\n", wantConfirm: true, wantBacklog: pruned},
		{name: "yes deletes the done ideas", input: "yes\n", wantConfirm: true, wantBacklog: pruned},
		{name: "n leaves the backlog byte-identical", input: "n\n", wantConfirm: false, wantBacklog: mixed},
		{name: "EOF leaves the backlog byte-identical", input: "", wantConfirm: false, wantBacklog: mixed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "backlog.md")
			if err := os.WriteFile(path, []byte(mixed), 0644); err != nil {
				t.Fatal(err)
			}

			cmd := newRootCmd()
			cmd.SetIn(strings.NewReader(tt.input))
			cmd.SetErr(&bytes.Buffer{})

			// Mirror the prune RunE guard exactly: dry run first (never writes),
			// then delete only on a confirmed answer.
			if _, _, err := idea.Prune(path, false); err != nil {
				t.Fatalf("dry-run prune: %v", err)
			}
			confirmed := confirmPrune(cmd, 2)
			if confirmed != tt.wantConfirm {
				t.Fatalf("confirmPrune = %v, want %v", confirmed, tt.wantConfirm)
			}
			if confirmed {
				if _, _, err := idea.Prune(path, true); err != nil {
					t.Fatalf("confirmed prune: %v", err)
				}
			}

			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.wantBacklog {
				t.Errorf("backlog:\ngot:\n%s\nwant:\n%s", got, tt.wantBacklog)
			}
		})
	}
}

// --- System Backlog & Out-of-Git Operation ---

// systemEnv builds a minimal environment that isolates HOME at a temp dir while
// preserving PATH (git lookups inside the binary need it). The system backlog
// is the constant ~/.config/idea/backlog.md, so it resolves under the temp HOME
// regardless of XDG_CONFIG_HOME (which the binary ignores). Returns the env
// slice, the idea config dir (~/.config/idea), and the system backlog path.
func systemEnv(t *testing.T) (env []string, configDir, backlogPath string) {
	t.Helper()
	home := t.TempDir()
	env = []string{
		"HOME=" + home,
		"PATH=" + os.Getenv("PATH"),
	}
	configDir = filepath.Join(home, ".config", "idea")
	backlogPath = filepath.Join(configDir, "backlog.md")
	return env, configDir, backlogPath
}

// TestSystem_OutOfGitFallback verifies that, outside any git repo, add/list
// gracefully fall back to the system backlog instead of failing with
// "not in a git repository".
func TestSystem_OutOfGitFallback(t *testing.T) {
	bin := buildBinary(t)
	nonGit := t.TempDir() // not a git repo
	env, _, backlogPath := systemEnv(t)

	stdout, stderr, err := runSplitEnv(t, bin, nonGit, env, "add", "buy milk")
	if err != nil {
		t.Fatalf("add outside git failed: %v\nstdout=%q stderr=%q", err, stdout, stderr)
	}
	if !strings.Contains(stdout, "buy milk") {
		t.Errorf("expected idea text in output, got: %q", stdout)
	}
	b, readErr := os.ReadFile(backlogPath)
	if readErr != nil {
		t.Fatalf("system backlog not written at %s: %v", backlogPath, readErr)
	}
	if !strings.Contains(string(b), "buy milk") {
		t.Errorf("system backlog missing idea, got: %q", b)
	}

	// list outside git reads back the same system backlog.
	stdout, stderr, err = runSplitEnv(t, bin, nonGit, env, "list")
	if err != nil {
		t.Fatalf("list outside git failed: %v\nstdout=%q stderr=%q", err, stdout, stderr)
	}
	if !strings.Contains(stdout, "buy milk") {
		t.Errorf("list outside git missing idea, got: %q", stdout)
	}
}

// TestSystem_FlagInsideRepo verifies that --system targets the system backlog
// even when run inside a git repo, leaving the repo backlog untouched.
func TestSystem_FlagInsideRepo(t *testing.T) {
	bin := buildBinary(t)
	repo := setupGitRepo(t)
	env, _, backlogPath := systemEnv(t)

	stdout, stderr, err := runSplitEnv(t, bin, repo, env, "--system", "global todo")
	if err != nil {
		t.Fatalf("--system add in repo failed: %v\nstdout=%q stderr=%q", err, stdout, stderr)
	}

	// The system backlog gets the idea...
	b, readErr := os.ReadFile(backlogPath)
	if readErr != nil {
		t.Fatalf("system backlog not written at %s: %v", backlogPath, readErr)
	}
	if !strings.Contains(string(b), "global todo") {
		t.Errorf("system backlog missing idea, got: %q", b)
	}
	// ...and the repo backlog stays empty of it (only the seed header).
	if repoContent := readRepoBacklog(t, repo); strings.Contains(repoContent, "global todo") {
		t.Errorf("repo backlog should not contain the --system idea, got: %q", repoContent)
	}
}

// TestSystem_ConflictWithMain verifies --system + --main is a user error.
func TestSystem_ConflictWithMain(t *testing.T) {
	bin := buildBinary(t)
	repo := setupGitRepo(t)
	env, _, _ := systemEnv(t)

	stdout, stderr, err := runSplitEnv(t, bin, repo, env, "--system", "--main", "x")
	if err == nil {
		t.Fatalf("expected non-zero exit for --system --main, got success\nstdout=%q", stdout)
	}
	if !strings.Contains(stderr, "mutually exclusive") {
		t.Errorf("expected conflict message on stderr, got: %q", stderr)
	}
}

// TestSystem_OnDemandDirCreation verifies the config dir is created on the
// first mutating write when it does not yet exist.
func TestSystem_OnDemandDirCreation(t *testing.T) {
	bin := buildBinary(t)
	nonGit := t.TempDir()
	env, configDir, backlogPath := systemEnv(t)

	// Precondition: the idea config dir does not exist yet.
	if _, err := os.Stat(configDir); !os.IsNotExist(err) {
		t.Fatalf("precondition: %s should not exist, stat err=%v", configDir, err)
	}

	if _, stderr, err := runSplitEnv(t, bin, nonGit, env, "add", "first idea"); err != nil {
		t.Fatalf("first add failed: %v\nstderr=%q", err, stderr)
	}
	if _, err := os.Stat(backlogPath); err != nil {
		t.Fatalf("system backlog not created on first write: %v", err)
	}
}

// --- Target flag shorthands (-m/-s/-f) ---

// TestTargetFlagShorthands verifies each single-letter shorthand is equivalent
// to its long form: -m ≡ --main, -s ≡ --system, -f ≡ --file. For each pair the
// short and long forms run against independent, isolated setups (fresh repo /
// fresh HOME) with a fixed --id and --date so output and the resulting backlog
// are deterministic (the fixed --date also avoids a midnight-boundary flake in
// the byte-identical comparisons), then both the stdout confirmation and the
// targeted backlog file are asserted byte-identical. Table-driven, real temp
// dirs / real git repos (Constitution V); reuses the existing subprocess seam.
//
// Each case is set up so the flag's target diverges from the run directory's
// default backlog, so a mis-wired shorthand that silently fell through to the
// default path would be detectable (not masked by the two paths coinciding):
//   - --main runs from a *linked worktree* (git worktree add), where the main
//     worktree's backlog differs from the linked worktree's own default (R1's
//     GIVEN). A mis-wired -m would write the linked worktree's backlog.
//   - --system runs *inside a git repo* (mirroring TestSystem_FlagInsideRepo),
//     where the system backlog differs from the repo's default backlog. A
//     mis-wired -s would write the repo backlog.
//   - --file names a custom path distinct from the repo default.
func TestTargetFlagShorthands(t *testing.T) {
	bin := buildBinary(t)

	tests := []struct {
		name  string
		short string // shorthand flag, e.g. "-m"
		long  string // long flag, e.g. "--main"
	}{
		{name: "-m equals --main", short: "-m", long: "--main"},
		{name: "-s equals --system", short: "-s", long: "--system"},
		{name: "-f equals --file", short: "-f", long: "--file"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// addWith performs one add against an isolated setup using the given
			// target flag form, returning the stdout confirmation and the
			// resulting backlog file content. Each case's run directory differs
			// from the flag's target so the flag genuinely diverges from the
			// default path (see the function doc).
			addWith := func(flagForm string) (stdout, backlog string) {
				t.Helper()
				var (
					runDir  string // directory the command runs from
					env     []string
					target  string
					argFile string // extra positional for --file/-f
				)
				switch tt.long {
				case "--main":
					// Run from a linked worktree so --main (the main worktree's
					// backlog) diverges from the linked worktree's own default.
					mainRepo := setupGitRepo(t)
					runDir = filepath.Join(t.TempDir(), "linked")
					run(t, mainRepo, "git", "commit", "--allow-empty", "-m", "seed")
					run(t, mainRepo, "git", "worktree", "add", runDir)
					target = filepath.Join(mainRepo, "fab", "backlog.md")
				case "--system":
					// Run inside a repo so --system (the system backlog)
					// diverges from the repo's own default backlog.
					runDir = setupGitRepo(t)
					var backlogPath string
					env, _, backlogPath = systemEnv(t)
					target = backlogPath
				case "--file":
					runDir = setupGitRepo(t)
					argFile = filepath.Join(runDir, "custom.md")
					target = argFile
				}

				args := []string{flagForm}
				if argFile != "" {
					args = append(args, argFile)
				}
				// Fix both --id and --date so stdout and the backlog line are
				// fully deterministic: the add command stamps today's date via
				// time.Now() by default, which would make the byte-identical
				// comparisons below flaky if the short and long runs straddled a
				// midnight boundary.
				args = append(args, "add", "--id", "ab12", "--date", "2026-01-01", "shared idea")

				out, stderr, err := runSplitEnv(t, bin, runDir, env, args...)
				if err != nil {
					t.Fatalf("%s add failed: %v\nstdout=%q stderr=%q", flagForm, err, out, stderr)
				}
				b, readErr := os.ReadFile(target)
				if readErr != nil {
					t.Fatalf("%s: backlog not written at %s: %v", flagForm, target, readErr)
				}
				return out, string(b)
			}

			shortOut, shortBacklog := addWith(tt.short)
			longOut, longBacklog := addWith(tt.long)

			if shortOut != longOut {
				t.Errorf("stdout mismatch:\n%s: %q\n%s: %q", tt.short, shortOut, tt.long, longOut)
			}
			if shortBacklog != longBacklog {
				t.Errorf("backlog mismatch:\n%s:\n%s\n%s:\n%s", tt.short, shortBacklog, tt.long, longBacklog)
			}
			if !strings.Contains(shortBacklog, "shared idea") {
				t.Errorf("%s backlog missing idea, got: %q", tt.short, shortBacklog)
			}
		})
	}
}

// TestTargetFlagShorthands_ConflictWithShortForms verifies the --system/--main
// conflict holds regardless of which long/short mix selects the two roots
// (R4's WHEN: "-s -m ... or any long/short mix") — each exits non-zero with the
// mutually-exclusive message. Enforcement stays in ResolveBacklogPath; no cobra
// MarkFlagsMutuallyExclusive was added. Mirrors TestSystem_ConflictWithMain
// using the short and mixed forms.
func TestTargetFlagShorthands_ConflictWithShortForms(t *testing.T) {
	bin := buildBinary(t)

	tests := []struct {
		name string
		args []string
	}{
		{name: "both short", args: []string{"-s", "-m", "x"}},
		{name: "short system, long main", args: []string{"-s", "--main", "x"}},
		{name: "long system, short main", args: []string{"--system", "-m", "x"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := setupGitRepo(t)
			env, _, _ := systemEnv(t)

			stdout, stderr, err := runSplitEnv(t, bin, repo, env, tt.args...)
			if err == nil {
				t.Fatalf("expected non-zero exit for %v, got success\nstdout=%q", tt.args, stdout)
			}
			if !strings.Contains(stderr, "mutually exclusive") {
				t.Errorf("expected conflict message on stderr, got: %q", stderr)
			}
		})
	}
}

// TestRmPruneConsent_CLI covers the additive consent flags (--yes/-y as an alias
// of --force) on rm and prune, and rm --dry-run's non-destructive preview.
// Subprocess table against a real git repo (Constitution V), reusing the shared
// buildBinary/setupGitRepo/writeRepoBacklog/readRepoBacklog/runSplit helpers.
func TestRmPruneConsent_CLI(t *testing.T) {
	bin := buildBinary(t)

	const seed = `# Backlog

- [ ] [aaaa] 2026-01-01: first open idea
- [x] [bbbb] 2026-01-02: a done idea
- [ ] [cccc] 2026-01-03: second open idea
- [x] [dddd] 2026-01-04: another done idea
`

	tests := []struct {
		name string
		args []string
		// gone: IDs that must be absent from the backlog after the run.
		gone []string
		// kept: IDs that must still be present after the run.
		kept []string
		// unchanged: when true, the backlog must be byte-identical to the seed.
		unchanged bool
		// stdoutHas: substrings required on stdout.
		stdoutHas []string
	}{
		{
			name:      "rm --yes deletes like --force",
			args:      []string{"rm", "aaaa", "--yes"},
			gone:      []string{"aaaa"},
			kept:      []string{"bbbb", "cccc", "dddd"},
			stdoutHas: []string{"Removed:", "aaaa"},
		},
		{
			name:      "rm -y deletes like --force",
			args:      []string{"rm", "cccc", "-y"},
			gone:      []string{"cccc"},
			kept:      []string{"aaaa", "bbbb", "dddd"},
			stdoutHas: []string{"Removed:", "cccc"},
		},
		{
			name:      "rm --force still deletes (retained alias)",
			args:      []string{"rm", "aaaa", "--force"},
			gone:      []string{"aaaa"},
			kept:      []string{"bbbb", "cccc", "dddd"},
			stdoutHas: []string{"Removed:", "aaaa"},
		},
		{
			name:      "rm --dry-run previews and writes nothing",
			args:      []string{"rm", "aaaa", "--dry-run"},
			unchanged: true,
			stdoutHas: []string{"aaaa", "first open idea"},
		},
		{
			name:      "rm --dry-run wins over --yes (no delete)",
			args:      []string{"rm", "aaaa", "--dry-run", "--yes"},
			unchanged: true,
			stdoutHas: []string{"aaaa"},
		},
		{
			name:      "prune --yes prunes like --force",
			args:      []string{"prune", "--yes"},
			gone:      []string{"bbbb", "dddd"},
			kept:      []string{"aaaa", "cccc"},
			stdoutHas: []string{"Pruned 2 done idea(s)."},
		},
		{
			name:      "prune -y prunes like --force",
			args:      []string{"prune", "-y"},
			gone:      []string{"bbbb", "dddd"},
			kept:      []string{"aaaa", "cccc"},
			stdoutHas: []string{"Pruned 2 done idea(s)."},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := setupGitRepo(t)
			writeRepoBacklog(t, repo, seed)

			stdout, stderr, err := runSplit(t, bin, repo, tt.args...)
			if err != nil {
				t.Fatalf("%v failed: %v\nstdout=%q stderr=%q", tt.args, err, stdout, stderr)
			}

			for _, want := range tt.stdoutHas {
				if !strings.Contains(stdout, want) {
					t.Errorf("stdout missing %q; got:\n%s", want, stdout)
				}
			}

			got := readRepoBacklog(t, repo)
			if tt.unchanged {
				if got != seed {
					t.Errorf("backlog must be byte-identical after %v; got:\n%s", tt.args, got)
				}
			}
			for _, id := range tt.gone {
				if strings.Contains(got, id) {
					t.Errorf("idea %q should be gone after %v; backlog:\n%s", id, tt.args, got)
				}
			}
			for _, id := range tt.kept {
				if !strings.Contains(got, id) {
					t.Errorf("idea %q should be kept after %v; backlog:\n%s", id, tt.args, got)
				}
			}
		})
	}
}

// TestVersionFlag_ShapeConformance pins the toolkit version-standard contract
// for `idea --version`: the exit-0 path (nil error from Execute), output on
// stdout with stderr empty, and the version line FIRST — nothing (no banner)
// precedes it — matching the `<word> version <rest>` prefix shape that shll's
// first-line-only parse expects. Dev builds emit "idea version dev"; release
// builds emit "idea version vX.Y.Z" — both satisfy `^idea version \S+$`.
// Executed in-process via newRootCmd() (cobra prints the version template to
// OutOrStdout before any RunE), following the TestConfirmPrune pattern.
func TestVersionFlag_ShapeConformance(t *testing.T) {
	cmd := newRootCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"--version"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("--version returned err: %v\nstdout=%q stderr=%q", err, stdout.String(), stderr.String())
	}
	if got := stderr.String(); got != "" {
		t.Errorf("--version wrote to stderr: %q", got)
	}

	out := stdout.String()
	if out == "" {
		t.Fatal("--version produced no stdout output")
	}
	// Line 1 must BE the version line — asserting the first line (not merely
	// the first non-empty line) also pins that no banner precedes it.
	firstLine := strings.SplitN(out, "\n", 2)[0]
	versionRE := regexp.MustCompile(`^idea version \S+$`)
	if !versionRE.MatchString(firstLine) {
		t.Errorf("--version line 1 = %q, want match for %q (full stdout: %q)", firstLine, versionRE.String(), out)
	}
}

// --- Promote (linked worktree → main worktree) ---

// setupLinkedWorktree creates a real git repo with one committed seed and a
// linked worktree checked out beside it, returning (main, linked) roots. The
// linked worktree starts without a fab/ directory (the seed backlog is
// uncommitted), so tests write the source backlog explicitly.
func setupLinkedWorktree(t *testing.T) (mainRepo, linked string) {
	t.Helper()
	mainRepo = setupGitRepo(t)
	run(t, mainRepo, "git", "commit", "--allow-empty", "-m", "seed")
	linked = filepath.Join(t.TempDir(), "linked")
	run(t, mainRepo, "git", "worktree", "add", linked)
	return mainRepo, linked
}

// TestPromote_LinkedWorktreeCLI covers the promote contract end to end
// against a real git repo + linked worktree (Constitution V): the happy-path
// move, done-status preservation, the destination collision refusal, and the
// flag-conflict usage errors. Exit codes are asserted via exitCodeOf so the
// 0/1/2 classification is pinned, not just success/failure.
func TestPromote_LinkedWorktreeCLI(t *testing.T) {
	bin := buildBinary(t)

	const mainSeed = "# Backlog\n\n- [ ] [m4in] 2026-06-01: main resident\n"
	const worktreeSeed = "# Backlog\n\n- [ ] [a7k2] 2026-06-02: captured in the worktree\n- [ ] [b8k3] 2026-06-03: stays local\n"

	tests := []struct {
		name string
		// worktreeBacklog overrides worktreeSeed when non-empty.
		worktreeBacklog string
		args            []string
		wantExit        int
		// wantStdout is the exact expected stdout on the success path.
		wantStdout string
		// wantStderr lists required stderr substrings.
		wantStderr []string
		// wantMain / wantWorktree are the expected backlog contents after the
		// run; "" means byte-identical to the seed.
		wantMain     string
		wantWorktree string
	}{
		{
			name:         "happy path moves the idea to the main backlog",
			args:         []string{"promote", "a7k2"},
			wantExit:     0,
			wantStdout:   "Promoted: - [ ] [a7k2] 2026-06-02: captured in the worktree\n",
			wantMain:     "# Backlog\n\n- [ ] [m4in] 2026-06-01: main resident\n- [ ] [a7k2] 2026-06-02: captured in the worktree\n",
			wantWorktree: "# Backlog\n\n- [ ] [b8k3] 2026-06-03: stays local\n",
		},
		{
			name:            "done idea arrives done in the main backlog",
			worktreeBacklog: "- [x] [d0ne] 2026-06-02: finished in the worktree\n",
			args:            []string{"promote", "d0ne"},
			wantExit:        0,
			wantStdout:      "Promoted: - [x] [d0ne] 2026-06-02: finished in the worktree\n",
			wantMain:        "# Backlog\n\n- [ ] [m4in] 2026-06-01: main resident\n- [x] [d0ne] 2026-06-02: finished in the worktree\n",
			wantWorktree:    "\n",
		},
		{
			name:         "substring query resolves and moves",
			args:         []string{"promote", "captured"},
			wantExit:     0,
			wantStdout:   "Promoted: - [ ] [a7k2] 2026-06-02: captured in the worktree\n",
			wantMain:     "# Backlog\n\n- [ ] [m4in] 2026-06-01: main resident\n- [ ] [a7k2] 2026-06-02: captured in the worktree\n",
			wantWorktree: "# Backlog\n\n- [ ] [b8k3] 2026-06-03: stays local\n",
		},
		{
			name:         "no match is an operational error, nothing written",
			args:         []string{"promote", "zzzz"},
			wantExit:     1,
			wantStderr:   []string{"No idea matching 'zzzz'"},
			wantMain:     "",
			wantWorktree: "",
		},
		{
			name:       "--main is a usage error",
			args:       []string{"promote", "a7k2", "--main"},
			wantExit:   2,
			wantStderr: []string{"--main"},
		},
		{
			name:       "--system is a usage error",
			args:       []string{"promote", "a7k2", "--system"},
			wantExit:   2,
			wantStderr: []string{"--system"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mainRepo, linked := setupLinkedWorktree(t)
			writeRepoBacklog(t, mainRepo, mainSeed)
			worktreeBacklog := tt.worktreeBacklog
			if worktreeBacklog == "" {
				worktreeBacklog = worktreeSeed
			}
			if err := os.MkdirAll(filepath.Join(linked, "fab"), 0755); err != nil {
				t.Fatal(err)
			}
			writeRepoBacklog(t, linked, worktreeBacklog)

			stdout, stderr, err := runSplit(t, bin, linked, tt.args...)
			if got := exitCodeOf(t, err); got != tt.wantExit {
				t.Fatalf("exit code = %d, want %d\nstdout=%q stderr=%q", got, tt.wantExit, stdout, stderr)
			}
			if tt.wantStdout != "" && stdout != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", stdout, tt.wantStdout)
			}
			for _, sub := range tt.wantStderr {
				if !strings.Contains(stderr, sub) {
					t.Errorf("stderr = %q, want substring %q", stderr, sub)
				}
			}

			wantMain := tt.wantMain
			if wantMain == "" {
				wantMain = mainSeed
			}
			if got := readRepoBacklog(t, mainRepo); got != wantMain {
				t.Errorf("main backlog:\ngot:\n%s\nwant:\n%s", got, wantMain)
			}
			wantWorktree := tt.wantWorktree
			if wantWorktree == "" {
				wantWorktree = worktreeBacklog
			}
			if got := readRepoBacklog(t, linked); got != wantWorktree {
				t.Errorf("worktree backlog:\ngot:\n%s\nwant:\n%s", got, wantWorktree)
			}
		})
	}
}

// TestPromote_DestinationCollisionCLI pins the collision refusal end to end:
// exit 1, an error naming the ID, and both backlogs byte-identical.
func TestPromote_DestinationCollisionCLI(t *testing.T) {
	bin := buildBinary(t)
	mainRepo, linked := setupLinkedWorktree(t)

	const mainSeed = "# Backlog\n\n- [ ] [a7k2] 2026-06-01: already in main\n"
	const worktreeSeed = "# Backlog\n\n- [ ] [a7k2] 2026-06-02: worktree copy\n"
	writeRepoBacklog(t, mainRepo, mainSeed)
	if err := os.MkdirAll(filepath.Join(linked, "fab"), 0755); err != nil {
		t.Fatal(err)
	}
	writeRepoBacklog(t, linked, worktreeSeed)

	_, stderr, err := runSplit(t, bin, linked, "promote", "a7k2")
	if got := exitCodeOf(t, err); got != 1 {
		t.Fatalf("exit code = %d, want 1\nstderr=%q", got, stderr)
	}
	if !strings.Contains(stderr, "a7k2") || !strings.Contains(stderr, "already exists") {
		t.Errorf("stderr should name the colliding ID, got: %q", stderr)
	}
	if got := readRepoBacklog(t, mainRepo); got != mainSeed {
		t.Errorf("main backlog modified on refusal:\n%s", got)
	}
	if got := readRepoBacklog(t, linked); got != worktreeSeed {
		t.Errorf("worktree backlog modified on refusal:\n%s", got)
	}
}

// TestPromote_AlreadyInMainNoOp pins the same-path no-op: run from the main
// worktree, promote exits 0 with a stderr note and touches nothing.
func TestPromote_AlreadyInMainNoOp(t *testing.T) {
	bin := buildBinary(t)
	repo := setupGitRepo(t)
	const seed = "# Backlog\n\n- [ ] [ab12] 2026-06-01: seeded idea\n"
	writeRepoBacklog(t, repo, seed)

	stdout, stderr, err := runSplit(t, bin, repo, "promote", "ab12")
	if err != nil {
		t.Fatalf("promote in main worktree failed: %v\nstdout=%q stderr=%q", err, stdout, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty on no-op", stdout)
	}
	if !strings.Contains(stderr, "note:") {
		t.Errorf("expected a note: advisory on stderr, got %q", stderr)
	}
	if got := readRepoBacklog(t, repo); got != seed {
		t.Errorf("backlog modified by the no-op:\n%s", got)
	}
}

// TestPromote_OutsideGitFails pins the operational refusal outside any git
// repository: the main-worktree resolution is git-only, so promote exits 1
// with the git-resolution error instead of falling back to the system backlog.
func TestPromote_OutsideGitFails(t *testing.T) {
	bin := buildBinary(t)
	nonGit := t.TempDir()
	env, _, _ := systemEnv(t)

	_, stderr, err := runSplitEnv(t, bin, nonGit, env, "promote", "a7k2")
	if got := exitCodeOf(t, err); got != 1 {
		t.Fatalf("exit code = %d, want 1\nstderr=%q", got, stderr)
	}
	if !strings.Contains(stderr, "not in a git repository") {
		t.Errorf("expected the git-resolution error, got: %q", stderr)
	}
}

// TestPromote_FileFlagAppliesWithinEachRoot pins that --file composes with
// promote's fixed roots: the same relative override resolves under the current
// worktree (source) and the main worktree (destination).
func TestPromote_FileFlagAppliesWithinEachRoot(t *testing.T) {
	bin := buildBinary(t)
	mainRepo, linked := setupLinkedWorktree(t)

	const src = "- [ ] [a7k2] 2026-06-02: captured in the worktree\n"
	srcPath := filepath.Join(linked, "custom.md")
	if err := os.WriteFile(srcPath, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, err := runSplit(t, bin, linked, "promote", "--file", "custom.md", "a7k2")
	if err != nil {
		t.Fatalf("promote --file failed: %v\nstdout=%q stderr=%q", err, stdout, stderr)
	}
	want := "Promoted: - [ ] [a7k2] 2026-06-02: captured in the worktree\n"
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if got := readFileAt(t, filepath.Join(mainRepo, "custom.md")); got != src {
		t.Errorf("main custom.md:\ngot:\n%s\nwant:\n%s", got, src)
	}
	if got := readFileAt(t, srcPath); got != "\n" {
		t.Errorf("worktree custom.md:\ngot: %q\nwant empty canonical file", got)
	}
}

// readFileAt reads a file or fails the test (the cmd-package counterpart of
// the promote_test.go helper).
func readFileAt(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// exitCodeOf extracts the process exit code from an error returned by
// runSplit/runSplitEnv (cmd.Run). It returns 0 for a nil error (success) and
// fails the test if the error is not an *exec.ExitError (e.g. the binary could
// not be launched), since only a genuine non-zero exit is a meaningful code.
func exitCodeOf(t *testing.T, err error) int {
	t.Helper()
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected *exec.ExitError, got %T: %v", err, err)
	}
	return ee.ExitCode()
}

// TestExitCodes_UsageVsOperationalVsSuccess is the exit-code matrix for the
// toolkit convention (0 success / 1 operational failure / 2 usage error). It
// asserts that every usage-error class exits 2 (root/subcommand unknown flag,
// arg-count violations, the --system/--main target conflict), operational
// failures exit 1 (no-match query, declined consent, non-canonical fmt --check),
// and a representative happy path exits 0. The seeded backlog carries one dated
// idea so it is already canonical (fmt --check clean) for the cases that need it.
func TestExitCodes_UsageVsOperationalVsSuccess(t *testing.T) {
	bin := buildBinary(t)

	const seed = "# Backlog\n\n- [ ] [ab12] 2026-06-01: seeded idea\n"

	tests := []struct {
		name     string
		backlog  string // overrides seed when non-empty
		args     []string
		linked   bool // run from a linked worktree (seeded with backlog/seed) instead of the main repo
		nonGit   bool // run outside any git repository
		wantExit int
	}{
		// Usage -> 2
		{name: "root unknown flag", args: []string{"--nope"}, wantExit: 2},
		{name: "subcommand unknown flag", args: []string{"list", "--bogus"}, wantExit: 2},
		{name: "add missing arg", args: []string{"add"}, wantExit: 2},
		{name: "fmt extra arg", args: []string{"fmt", "extra"}, wantExit: 2},
		{name: "skill extra arg", args: []string{"skill", "extra"}, wantExit: 2},
		{name: "edit missing arg", args: []string{"edit"}, wantExit: 2},
		{name: "system+main conflict", args: []string{"-s", "-m", "list"}, wantExit: 2},
		{name: "promote missing arg", args: []string{"promote"}, wantExit: 2},
		{name: "promote with --main", args: []string{"promote", "ab12", "--main"}, wantExit: 2},
		{name: "promote with --system", args: []string{"promote", "ab12", "--system"}, wantExit: 2},
		// Operational -> 1
		{name: "no-match query", args: []string{"done", "zzzz"}, wantExit: 1},
		{name: "rm without consent", args: []string{"rm", "ab12"}, wantExit: 1},
		{name: "promote no match", args: []string{"promote", "zzzz"}, linked: true, wantExit: 1},
		{name: "promote destination collision", args: []string{"promote", "ab12"}, linked: true, wantExit: 1},
		{name: "promote outside git", args: []string{"promote", "ab12"}, nonGit: true, wantExit: 1},
		{
			name:     "fmt --check non-canonical",
			backlog:  "- [ ] [cd34] dateless (non-canonical) idea\n",
			args:     []string{"fmt", "--check"},
			wantExit: 1,
		},
		// Success -> 0
		{name: "list happy path", args: []string{"list"}, wantExit: 0},
		{name: "promote in main worktree is a no-op", args: []string{"promote", "ab12"}, wantExit: 0},
		{name: "promote happy path", args: []string{"promote", "cd34"}, linked: true, wantExit: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := setupGitRepo(t)
			content := seed
			if tt.backlog != "" {
				content = tt.backlog
			}
			writeRepoBacklog(t, repo, content)

			runDir := repo
			switch {
			case tt.nonGit:
				runDir = t.TempDir()
			case tt.linked:
				// Run from a linked worktree whose backlog holds the seed
				// content plus one extra idea (so the happy path has something
				// to move and the seed ID collides with the main backlog).
				run(t, repo, "git", "commit", "--allow-empty", "-m", "seed")
				runDir = filepath.Join(t.TempDir(), "linked")
				run(t, repo, "git", "worktree", "add", runDir)
				if err := os.MkdirAll(filepath.Join(runDir, "fab"), 0755); err != nil {
					t.Fatal(err)
				}
				writeRepoBacklog(t, runDir, content+"- [ ] [cd34] 2026-06-02: worktree-only idea\n")
			}

			_, _, err := runSplit(t, bin, runDir, tt.args...)
			if got := exitCodeOf(t, err); got != tt.wantExit {
				t.Errorf("exit code = %d, want %d", got, tt.wantExit)
			}
		})
	}
}

// TestBatchDoneRm_CLI pins the batch-query CLI contract for `done` and `rm`:
// per-item stdout lines in argument order, dedupe advisory on stderr with
// stdout kept clean, batch --dry-run previewing all matches while writing
// nothing (and winning over --yes), batch consent refusal exiting 1, zero-arg
// invocations exiting 2, and a single backfill advisory per batch save.
func TestBatchDoneRm_CLI(t *testing.T) {
	bin := buildBinary(t)

	const seed = "# Backlog\n\n" +
		"- [ ] [a7k2] 2026-01-01: Add dark mode\n" +
		"- [ ] [x9m1] 2026-01-02: Fix auth-cleanup redirect\n" +
		"- [ ] [c3d4] 2026-01-03: Third idea\n"

	tests := []struct {
		name string
		args []string
		// wantExit is the expected process exit code.
		wantExit int
		// stdoutLines: the exact full stdout, split into lines, when non-nil.
		stdoutLines []string
		// stdoutHas / stderrHas: required substrings.
		stdoutHas []string
		stderrHas []string
		// stdoutLacks / stderrLacks: forbidden substrings.
		stdoutLacks []string
		stderrLacks []string
		// gone / kept: ID assertions against the saved backlog.
		gone []string
		kept []string
		// unchanged: the backlog must be byte-identical to the seed.
		unchanged bool
	}{
		{
			name: "done batch prints per-item lines in argument order",
			args: []string{"done", "x9m1", "a7k2"},
			stdoutLines: []string{
				"Done: - [x] [x9m1] 2026-01-02: Fix auth-cleanup redirect",
				"Done: - [x] [a7k2] 2026-01-01: Add dark mode",
			},
			kept: []string{"c3d4"},
		},
		{
			name:        "done batch dedupe advises on stderr only",
			args:        []string{"done", "a7k2", "dark"},
			wantExit:    0,
			stdoutHas:   []string{"Done: - [x] [a7k2]"},
			stderrHas:   []string{"note: 1 duplicate query(ies) matched an already-selected idea; acted once"},
			stdoutLacks: []string{"note:"},
		},
		{
			name:      "done batch with ambiguous query aborts untouched",
			args:      []string{"done", "a7k2", "i"},
			wantExit:  1,
			stderrHas: []string{"Multiple matches:"},
			unchanged: true,
		},
		{
			name:      "done batch with no-match query aborts untouched",
			args:      []string{"done", "a7k2", "zzzz"},
			wantExit:  1,
			stderrHas: []string{"No idea matching 'zzzz'"},
			unchanged: true,
		},
		{
			name: "rm batch removes all with one consent flag",
			args: []string{"rm", "x9m1", "a7k2", "--yes"},
			stdoutLines: []string{
				"Removed: - [ ] [x9m1] 2026-01-02: Fix auth-cleanup redirect",
				"Removed: - [ ] [a7k2] 2026-01-01: Add dark mode",
			},
			gone: []string{"a7k2", "x9m1"},
			kept: []string{"c3d4"},
		},
		{
			name:      "rm batch without consent refuses and removes nothing",
			args:      []string{"rm", "a7k2", "x9m1"},
			wantExit:  1,
			stderrHas: []string{"Use --yes (or --force) to confirm deletion"},
			unchanged: true,
		},
		{
			name: "rm batch --dry-run previews all and writes nothing",
			args: []string{"rm", "a7k2", "x9m1", "--dry-run"},
			stdoutLines: []string{
				"- [ ] [a7k2] 2026-01-01: Add dark mode",
				"- [ ] [x9m1] 2026-01-02: Fix auth-cleanup redirect",
			},
			unchanged: true,
		},
		{
			name:      "rm batch --dry-run wins over --yes",
			args:      []string{"rm", "a7k2", "x9m1", "--dry-run", "--yes"},
			stdoutHas: []string{"a7k2", "x9m1"},
			unchanged: true,
		},
		{
			name:        "rm batch --dry-run with no-match aborts with no preview lines",
			args:        []string{"rm", "a7k2", "zzzz", "--dry-run"},
			wantExit:    1,
			stderrHas:   []string{"No idea matching 'zzzz'"},
			stdoutLacks: []string{"a7k2"},
			unchanged:   true,
		},
		{
			name:     "done with zero args exits 2",
			args:     []string{"done"},
			wantExit: 2,
		},
		{
			name:     "rm with zero args exits 2",
			args:     []string{"rm"},
			wantExit: 2,
		},
		{
			name:     "single-arg done stays byte-identical",
			args:     []string{"done", "a7k2"},
			wantExit: 0,
			stdoutLines: []string{
				"Done: - [x] [a7k2] 2026-01-01: Add dark mode",
			},
			stderrLacks: []string{"note:"},
			kept:        []string{"x9m1", "c3d4"},
		},
		{
			name:      "single-arg rm refusal wording unchanged",
			args:      []string{"rm", "a7k2"},
			wantExit:  1,
			stderrHas: []string{"Use --yes (or --force) to confirm deletion"},
			unchanged: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := setupGitRepo(t)
			writeRepoBacklog(t, repo, seed)

			stdout, stderr, err := runSplit(t, bin, repo, tt.args...)
			if got := exitCodeOf(t, err); got != tt.wantExit {
				t.Errorf("exit code = %d, want %d\nstdout=%q stderr=%q", got, tt.wantExit, stdout, stderr)
			}

			if tt.stdoutLines != nil {
				want := strings.Join(tt.stdoutLines, "\n") + "\n"
				if stdout != want {
					t.Errorf("stdout:\ngot:  %q\nwant: %q", stdout, want)
				}
			}
			for _, want := range tt.stdoutHas {
				if !strings.Contains(stdout, want) {
					t.Errorf("stdout missing %q; got:\n%s", want, stdout)
				}
			}
			for _, want := range tt.stderrHas {
				if !strings.Contains(stderr, want) {
					t.Errorf("stderr missing %q; got:\n%s", want, stderr)
				}
			}
			for _, bad := range tt.stdoutLacks {
				if strings.Contains(stdout, bad) {
					t.Errorf("stdout must not contain %q; got:\n%s", bad, stdout)
				}
			}
			for _, bad := range tt.stderrLacks {
				if strings.Contains(stderr, bad) {
					t.Errorf("stderr must not contain %q; got:\n%s", bad, stderr)
				}
			}

			got := readRepoBacklog(t, repo)
			if tt.unchanged && got != seed {
				t.Errorf("backlog must be byte-identical after %v; got:\n%s", tt.args, got)
			}
			for _, id := range tt.gone {
				if strings.Contains(got, "["+id+"]") {
					t.Errorf("idea %q should be gone after %v; backlog:\n%s", id, tt.args, got)
				}
			}
			for _, id := range tt.kept {
				if !strings.Contains(got, "["+id+"]") {
					t.Errorf("idea %q should be kept after %v; backlog:\n%s", id, tt.args, got)
				}
			}
		})
	}
}

// TestDone_BatchSingleBackfillNotice: one batch save produces exactly one
// backfill advisory on stderr (single canonical write), with the count
// covering every dateless idea normalized by that save.
func TestDone_BatchSingleBackfillNotice(t *testing.T) {
	bin := buildBinary(t)
	repo := setupGitRepo(t)

	writeRepoBacklog(t, repo, "- [ ] [rk7t] dateless one\n- [ ] [c3d4] dateless two\n")

	stdout, stderr, err := runSplit(t, bin, repo, "done", "rk7t", "c3d4")
	if err != nil {
		t.Fatalf("done failed: %v\nstdout=%q stderr=%q", err, stdout, stderr)
	}
	if got := strings.Count(stderr, "note: stamped today's date on 2 previously-dateless item(s)"); got != 1 {
		t.Errorf("backfill notice count = %d, want exactly 1; stderr=%q", got, stderr)
	}
	if got := strings.Count(stdout, "Done: "); got != 2 {
		t.Errorf("stdout should carry 2 Done: lines, got %d; stdout=%q", got, stdout)
	}
}

// TestUpdate_ShllDelegationCLI verifies end-to-end `idea update` delegation
// when the compiled binary sits in a real shll/bin layout: delegates to
// `shll update idea` (including with --skip-brew-update as a no-op), propagates
// shll's non-zero exit code verbatim without a duplicate `ERROR:` prefix, and
// exits 1 with an actionable stderr hint (no `ERROR:` prefix) when shll is
// missing from PATH.
func TestUpdate_ShllDelegationCLI(t *testing.T) {
	srcBin := buildBinary(t)
	binBytes, err := os.ReadFile(srcBin)
	if err != nil {
		t.Fatal(err)
	}

	shllBinDir := filepath.Join(t.TempDir(), "shll", "bin")
	if err := os.MkdirAll(shllBinDir, 0755); err != nil {
		t.Fatal(err)
	}
	ideaBin := filepath.Join(shllBinDir, "idea")
	if err := os.WriteFile(ideaBin, binBytes, 0755); err != nil {
		t.Fatal(err)
	}

	fakeShll := filepath.Join(shllBinDir, "shll")
	script := "#!/bin/sh\n" +
		"echo \"fake-shll args: $*\"\n" +
		"if [ -n \"$FAKE_SHLL_STDERR\" ]; then echo \"$FAKE_SHLL_STDERR\" >&2; fi\n" +
		"exit \"${FAKE_SHLL_EXIT:-0}\"\n"
	if err := os.WriteFile(fakeShll, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}

	workDir := t.TempDir()
	emptyPathDir := t.TempDir()

	tests := []struct {
		name        string
		args        []string
		env         []string
		wantExit    int
		wantStdout  string
		wantStderr  string
		stderrLacks string
	}{
		{
			name:       "delegates to shll update idea",
			args:       []string{"update"},
			env:        []string{"PATH=" + shllBinDir + ":/usr/bin:/bin", "HOME=" + workDir},
			wantExit:   0,
			wantStdout: "fake-shll args: update idea",
		},
		{
			name:       "accepts --skip-brew-update as no-op",
			args:       []string{"update", "--skip-brew-update"},
			env:        []string{"PATH=" + shllBinDir + ":/usr/bin:/bin", "HOME=" + workDir},
			wantExit:   0,
			wantStdout: "fake-shll args: update idea",
		},
		{
			name:        "propagates shll exit code without ERROR prefix",
			args:        []string{"update"},
			env:         []string{"PATH=" + shllBinDir + ":/usr/bin:/bin", "HOME=" + workDir, "FAKE_SHLL_EXIT=42", "FAKE_SHLL_STDERR=shll failed"},
			wantExit:    42,
			wantStderr:  "shll failed",
			stderrLacks: "ERROR:",
		},
		{
			name:        "shll missing on PATH prints hint and exits 1 without ERROR prefix",
			args:        []string{"update"},
			env:         []string{"PATH=" + emptyPathDir, "HOME=" + workDir},
			wantExit:    1,
			wantStderr:  "shll not found on PATH. Ensure ~/.local/share/shll/bin is on PATH or reinstall shll from https://shll.ai/install.",
			stderrLacks: "ERROR:",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, err := runSplitEnv(t, ideaBin, workDir, tt.env, tt.args...)
			if got := exitCodeOf(t, err); got != tt.wantExit {
				t.Errorf("exit code = %d, want %d\nstdout=%q\nstderr=%q", got, tt.wantExit, stdout, stderr)
			}
			if tt.wantStdout != "" && !strings.Contains(stdout, tt.wantStdout) {
				t.Errorf("stdout = %q, want substring %q", stdout, tt.wantStdout)
			}
			if tt.wantStderr != "" && !strings.Contains(stderr, tt.wantStderr) {
				t.Errorf("stderr = %q, want substring %q", stderr, tt.wantStderr)
			}
			if tt.stderrLacks != "" && strings.Contains(stderr, tt.stderrLacks) {
				t.Errorf("stderr must not contain %q, got: %q", tt.stderrLacks, stderr)
			}
		})
	}

	// Verify standalone Homebrew fallback (binary under /Cellar/, shll absent)
	// still prints captured brew update/info failure diagnostics to stderr
	// rather than silencing them via errSilent.
	cellarBinDir := filepath.Join(t.TempDir(), "Cellar", "idea", "0.0.1", "bin")
	if err := os.MkdirAll(cellarBinDir, 0755); err != nil {
		t.Fatal(err)
	}
	cellarIdea := filepath.Join(cellarBinDir, "idea")
	if err := os.WriteFile(cellarIdea, binBytes, 0755); err != nil {
		t.Fatal(err)
	}
	brewBinDir := t.TempDir()
	fakeBrew := filepath.Join(brewBinDir, "brew")
	brewScript := "#!/bin/sh\necho 'tap refresh failed' >&2\nexit 1\n"
	if err := os.WriteFile(fakeBrew, []byte(brewScript), 0755); err != nil {
		t.Fatal(err)
	}

	brewTests := []struct {
		name       string
		args       []string
		wantStderr string
	}{
		{name: "brew update failure prints ERROR diagnostic", args: []string{"update"}, wantStderr: "ERROR: brew update failed:"},
		{name: "brew info failure prints ERROR diagnostic", args: []string{"update", "--skip-brew-update"}, wantStderr: "ERROR: could not determine latest version:"},
	}
	for _, tt := range brewTests {
		t.Run(tt.name, func(t *testing.T) {
			env := []string{"PATH=" + brewBinDir + ":/usr/bin:/bin", "HOME=" + workDir}
			_, stderr, err := runSplitEnv(t, cellarIdea, workDir, env, tt.args...)
			if got := exitCodeOf(t, err); got != 1 {
				t.Errorf("exit code = %d, want 1; stderr=%q", got, stderr)
			}
			if !strings.Contains(stderr, tt.wantStderr) || !strings.Contains(stderr, "tap refresh failed") {
				t.Errorf("stderr = %q, want %q and %q", stderr, tt.wantStderr, "tap refresh failed")
			}
		})
	}
}
