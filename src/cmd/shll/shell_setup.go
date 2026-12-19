package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/shllai/shll-cli/internal/releases"
)

// osGoos is the operating-system identifier used for cross-platform branching
// inside resolveRcFile. Defaults to runtime.GOOS; tests override it via a
// package-level swap (Constitution: Cross-Platform Behavior — the darwin-vs-other
// branch is isolated behind this small abstraction).
var osGoos = runtime.GOOS

// Sentinel and managed-line constants. The exact byte sequences are part of the
// user contract (block location + uninstall removal target both depend on
// matching these literally), so they are extracted as named constants per
// fab/project/code-quality.md (no magic strings).
//
// Shell wiring uses ONE sentinel pair (`# >>> shll >>>` / `# <<< shll <<<`)
// backed by a shll-owned POSIX file at `<shll-home>/env` (plus tool drop-ins
// under `<shll-home>/env.d/`):
//   - Login/env file (~/.zshenv for zsh; ~/.profile / ~/.bash_profile /
//     ~/.bash_login for bash, omitted when identical to the interactive rc
//     file such as macOS ~/.bash_profile): 1 line sourcing `<shll-home>/env`.
//   - Interactive rc file (~/.zshrc / ~/.bashrc / macOS ~/.bash_profile):
//     sources `<shll-home>/env` (covering non-login interactive bash,
//     `exec $SHELL`, `source ~/.bashrc`, and `--rc-file`), then runs
//     `eval "$(shll shell-init <shell>)"`.
//
// The legacy `# >>> shll path >>>` and `# >>> shll shell-init >>>` pairs are
// recognized only for in-place migration and `--uninstall`.
const (
	openSentinel  = "# >>> shll >>>"
	closeSentinel = "# <<< shll <<<"

	pathOpenSentinel  = "# >>> shll path >>>"
	pathCloseSentinel = "# <<< shll path <<<"

	// legacyOpenSentinel / legacyCloseSentinel are the pre-rename sentinels. The
	// install path migrates a legacy block in place (carrying its eval line
	// forward); uninstall removes a legacy block so users who never re-installed
	// can still uninstall.
	legacyOpenSentinel  = "# >>> shll shell-init >>>"
	legacyCloseSentinel = "# <<< shll shell-init <<<"

	// evalLineFmt expands to `eval "$(shll shell-init <shell>)"` when fed a
	// resolved shell name. The %s is the shell.
	evalLineFmt = `eval "$(shll shell-init %s)"`
)

// shellSetupSub is the hidden deprecated top-level spelling of the shell half —
// kept registered (Hidden, silent — no cobra Deprecated field) for one release
// cycle so old binaries' cross-release invocations keep working. Named per
// code-quality.md (no magic strings).
const shellSetupSub = "shell-setup"

// shellSetupCmdSpec carries the per-spelling surface differences between the new
// `shll setup shell` subcommand and the hidden deprecated `shll shell-setup`
// top-level command. Both spellings are built by buildShellSetupCmd from a spec,
// so their flag sets and behavior share construction and cannot drift.
type shellSetupCmdSpec struct {
	use     string
	aliases []string
	short   string
	long    string
	hidden  bool
}

// newShellSetupCmd builds the hidden deprecated `shll shell-setup` top-level
// command (with its `shell-install` alias). Its Short/Long carry only the rename
// pointer — the full help moved to `shll setup shell` (setupShellLong).
func newShellSetupCmd() *cobra.Command {
	return buildShellSetupCmd(shellSetupCmdSpec{
		use:     shellSetupSub + " [shell]",
		aliases: []string{"shell-install"},
		short:   "renamed to `shll setup shell` (hidden; kept for one release cycle)",
		long: "Renamed to `shll setup shell`. This old spelling still works — hidden and\n" +
			"silent — for one release cycle, then it will be removed. See `shll setup shell --help`.",
		hidden: true,
	})
}

// buildShellSetupCmd is the shared parameterized builder for both shell-half
// spellings (new `setup shell` subcommand and hidden `shell-setup` top-level).
func buildShellSetupCmd(spec shellSetupCmdSpec) *cobra.Command {
	var (
		printMode     bool
		uninstallMode bool
		rcFileFlag    string
	)
	cmd := &cobra.Command{
		Use:           spec.use,
		Aliases:       spec.aliases,
		Short:         spec.short,
		Long:          spec.long,
		Hidden:        spec.hidden,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runShellSetup(cmd.Context(), args, rcFileFlag, printMode, uninstallMode, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().BoolVar(&printMode, "print", false, "print the block to stdout, do not modify any file")
	cmd.Flags().BoolVar(&uninstallMode, "uninstall", false, "remove the shll-managed block from the rc file")
	cmd.Flags().StringVar(&rcFileFlag, "rc-file", "", "override the rc file path (escape hatch for non-standard layouts)")
	return cmd
}

// resolveShell determines the shell to install for. A positional argument wins;
// otherwise the shell is inferred from $SHELL (basename). Returns an
// errExitCode{code:2} on unsupported shells, with distinct messages for the
// two failure paths so users get actionable feedback.
//
// env is supplied for testability — production callers pass os.Getenv.
func resolveShell(args []string, env func(string) string) (string, error) {
	if len(args) >= 1 {
		shell := args[0]
		if !isSupportedShell(shell) {
			return "", &errExitCode{code: 2, msg: fmt.Sprintf("shll setup shell: unsupported shell %q. Supported: zsh, bash", shell)}
		}
		return shell, nil
	}
	raw := env("SHELL")
	inferred := filepath.Base(raw)
	if !isSupportedShell(inferred) {
		return "", &errExitCode{code: 2, msg: fmt.Sprintf("shll setup shell: cannot infer shell from $SHELL=%s. Pass shell explicitly: shll setup shell zsh", raw)}
	}
	return inferred, nil
}

// resolveRcFile derives the rc-file path from the resolved shell and the host
// operating system. Spec table:
//
//	zsh  | any         | ${ZDOTDIR:-$HOME}/.zshrc
//	bash | darwin      | $HOME/.bash_profile
//	bash | other       | $HOME/.bashrc
//
// The darwin-vs-other branch is the only platform-specific code path in this
// command (Constitution: Cross-Platform Behavior). osGoos is overridable by
// tests so darwin and linux defaults are both reachable from the same host.
//
// env is supplied for testability — production callers pass os.Getenv.
func resolveRcFile(shell string, env func(string) string) string {
	switch shell {
	case "zsh":
		dir := env("ZDOTDIR")
		if dir == "" {
			dir = env("HOME")
		}
		return filepath.Join(dir, ".zshrc")
	case "bash":
		home := env("HOME")
		if osGoos == "darwin" {
			return filepath.Join(home, ".bash_profile")
		}
		return filepath.Join(home, ".bashrc")
	}
	// Unreachable — resolveShell guarantees the shell is supported before this
	// function is called. Returning empty here would surface as a stat error
	// downstream rather than a misleading derived path.
	return ""
}

// resolvePathFileFromDir derives the login/env PATH file for shell inside dir
// (which is ${ZDOTDIR:-$HOME} for zsh and $HOME for bash):
//
//   - zsh:  <dir>/.zshenv
//   - bash: first existing of <dir>/.bash_profile or <dir>/.bash_login that
//     does NOT source .profile (matching bash's own login-shell lookup order);
//     otherwise <dir>/.profile
//
// Deriving from filepath.Dir(rcPath) keeps call sites (install, update)
// signature-stable and keeps map-backed env tests hermetic inside t.TempDir().
func resolvePathFileFromDir(shell, dir string) string {
	switch shell {
	case "zsh":
		return filepath.Join(dir, ".zshenv")
	case "bash":
		for _, name := range []string{".bash_profile", ".bash_login"} {
			candidate := filepath.Join(dir, name)
			content, err := os.ReadFile(candidate)
			if err != nil {
				continue
			}
			if !sourcesDotProfile(content) {
				return candidate
			}
			return filepath.Join(dir, ".profile")
		}
		return filepath.Join(dir, ".profile")
	}
	return ""
}

// sourcesDotProfile reports whether a bash profile file sources .profile on any
// non-commented line (e.g. `. "$HOME/.profile"`, `source ~/.profile`).
func sourcesDotProfile(content []byte) bool {
	for _, rawLine := range strings.Split(string(content), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if idx := strings.IndexByte(line, '#'); idx >= 0 {
			line = line[:idx]
		}
		if !strings.Contains(line, ".profile") {
			continue
		}
		fields := strings.Fields(line)
		for i, f := range fields {
			if (f == "source" || f == ".") && i+1 < len(fields) {
				target := strings.Trim(fields[i+1], `"'`)
				if strings.HasSuffix(target, "/.profile") || target == ".profile" {
					return true
				}
			}
		}
	}
	return false
}

// bashPathCandidateFiles returns every bash profile file that may hold a
// `# >>> shll path >>>` block so `--uninstall` cleans up cleanly even if
// ~/.bash_profile was added or edited after install.
func bashPathCandidateFiles(dir string) []string {
	return []string{
		filepath.Join(dir, ".profile"),
		filepath.Join(dir, ".bash_profile"),
		filepath.Join(dir, ".bash_login"),
	}
}

// evalLine returns the eval body line for the resolved shell:
// `eval "$(shll shell-init <shell>)"`.
func evalLine(shell string) string {
	return fmt.Sprintf(evalLineFmt, shell)
}

// buildBlockWith wraps an ordered set of managed lines in the given sentinel
// pair, terminated by a single trailing \n.
func buildBlockWith(open, close string, lines []string) []byte {
	out := open + "\n"
	for _, ln := range lines {
		out += ln + "\n"
	}
	out += close + "\n"
	return []byte(out)
}

// buildBlockBody wraps an ordered set of managed lines in the interactive
// `# >>> shll >>>` sentinel pair, terminated by a single trailing \n.
//
// This is the single source of truth for the interactive rc block; install,
// --print, and the migration rewrite all derive from the same constants.
func buildBlockBody(lines []string) []byte {
	return buildBlockWith(openSentinel, closeSentinel, lines)
}

// buildEnvBlock returns the 1-line `# >>> shll >>>` block written to the
// login/env file (~/.zshenv for zsh; ~/.profile / ~/.bash_profile /
// ~/.bash_login for bash when distinct from the interactive rc file).
func buildEnvBlock() []byte {
	return buildBlockBody([]string{shllEnvSourceLine})
}

// buildPathBlock is kept as a legacy alias for buildEnvBlock for callers/tests
// referencing the login/env block.
func buildPathBlock() []byte {
	return buildEnvBlock()
}

// shllEnvPath returns `<shll-home>/env` for env.
func shllEnvPath(env func(string) string) (string, error) {
	home, err := releases.ManagedHomeWithEnv(env)
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "env"), nil
}

// ensureShllEnvFile writes `<shll-home>/env` atomically (mode 0644) when
// absent or stale. Returns (path, changed, err).
func ensureShllEnvFile(env func(string) string, stderr io.Writer) (string, bool, error) {
	envPath, err := shllEnvPath(env)
	if err != nil {
		fmt.Fprintf(stderr, "shll setup shell: resolve shll home: %v\n", err)
		return "", false, errSilent
	}
	want := []byte(shllEnvFileContent)
	if existing, readErr := os.ReadFile(envPath); readErr == nil && bytes.Equal(existing, want) {
		return envPath, false, nil
	}
	dir := filepath.Dir(envPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintf(stderr, "shll setup shell: create %s: %v\n", dir, err)
		return "", false, errSilent
	}
	tmp, err := os.CreateTemp(dir, ".env.tmp.*")
	if err != nil {
		fmt.Fprintf(stderr, "shll setup shell: create temp env in %s: %v\n", dir, err)
		return "", false, errSilent
	}
	tmpName := tmp.Name()
	if _, werr := tmp.Write(want); werr != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		fmt.Fprintf(stderr, "shll setup shell: write %s: %v\n", envPath, werr)
		return "", false, errSilent
	}
	if cerr := tmp.Close(); cerr != nil {
		_ = os.Remove(tmpName)
		fmt.Fprintf(stderr, "shll setup shell: close %s: %v\n", envPath, cerr)
		return "", false, errSilent
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		_ = os.Remove(tmpName)
		fmt.Fprintf(stderr, "shll setup shell: chmod %s: %v\n", envPath, err)
		return "", false, errSilent
	}
	if err := os.Rename(tmpName, envPath); err != nil {
		_ = os.Remove(tmpName)
		fmt.Fprintf(stderr, "shll setup shell: rename %s: %v\n", envPath, err)
		return "", false, errSilent
	}
	return envPath, true, nil
}

// wantLines computes the canonical set of managed lines for the interactive rc
// `# >>> shll >>>` block: source `<shll-home>/env` followed immediately by the
// eval line. Sourcing `<shll-home>/env` ahead of eval guarantees non-login
// interactive bash (`exec $SHELL`, `source ~/.bashrc`, desktop terminals),
// fresh `source ~/.zshrc`, and `--rc-file` installs never hit
// `shll: command not found`. Any older lines (inline PATH guards, `_shll_bin` +
// `_rk_shims` PATH surgery, or `export HOMEBREW_REQUIRE_TAP_TRUST=1`) are
// dropped when the block is rewritten in place.
func wantLines(_ blockMatch, shell string) []string {
	return []string{shllEnvSourceLine, evalLine(shell)}
}

// buildBlock returns the canonical managed env+eval block under `# >>> shll >>>`
// for the given shell. Used by --print (--rc-file) and as the fresh-install body.
func buildBlock(shell string) []byte {
	return buildBlockBody(wantLines(blockMatch{}, shell))
}

// blockMatch describes a located shll-managed block: its inclusive byte range
// (content[start:end] covers the open sentinel through the trailing \n after the
// close sentinel) and the managed-line predicates extracted from its body.
type blockMatch struct {
	start, end int
	// hasEval reports whether the existing block carries an eval line.
	hasEval bool
	// exactEval reports whether the existing block's non-empty body matches the
	// canonical 2-line `[shllEnvSourceLine, eval "$(shll shell-init ...)` shape.
	exactEval bool
	// hasPathLine reports whether the existing block's trimmed body matches the
	// canonical 1-line shllEnvSourceLine (used for login/env `# >>> shll >>>` blocks).
	hasPathLine bool
}

// findBlockWith locates the inclusive byte range of a sentinel block delimited by
// the given open/close sentinels, and parses its managed-line predicates.
//
// Returns ok=false when the open sentinel is absent. Returns partial=true when
// the open sentinel is present but the matching close sentinel is not — an
// unclosed/corrupted block that the caller MUST refuse to auto-repair (guessing
// its bounds risks corrupting the file).
func findBlockWith(content []byte, open, close string) (m blockMatch, ok, partial bool) {
	openBytes := []byte(open)
	closeBytes := []byte(close)
	s := bytes.Index(content, openBytes)
	if s < 0 {
		return blockMatch{}, false, false
	}
	rel := bytes.Index(content[s+len(openBytes):], closeBytes)
	if rel < 0 {
		// Open without close — corrupted/partial. Signal partial so the caller
		// can refuse with a diagnostic rather than guess the bounds.
		return blockMatch{}, false, true
	}
	bodyStart := s + len(openBytes)
	bodyEnd := s + len(openBytes) + rel
	e := bodyEnd + len(closeBytes)
	if e < len(content) && content[e] == '\n' {
		e++
	}
	body := content[bodyStart:bodyEnd]
	m = blockMatch{start: s, end: e}
	var nonEmpty []string
	for _, ln := range bytes.Split(body, []byte("\n")) {
		trimmed := string(bytes.TrimSpace(ln))
		if trimmed == "" {
			continue
		}
		nonEmpty = append(nonEmpty, trimmed)
		if strings.HasPrefix(trimmed, evalLinePrefix) {
			m.hasEval = true
		}
	}
	if len(nonEmpty) == 2 && nonEmpty[0] == shllEnvSourceLine && strings.HasPrefix(nonEmpty[1], evalLinePrefix) {
		m.exactEval = true
	}
	if len(nonEmpty) == 1 && nonEmpty[0] == shllEnvSourceLine {
		m.hasPathLine = true
	}
	return m, true, false
}

// findBareEvalLine locates the first top-level (non-indented, non-commented)
// unmanaged `eval "$(shll shell-init ...)"` line in content. Used to adopt a
// hand-written eval line in place so prepending shll/bin to PATH happens before
// that eval executes (eliminating the chicken-and-egg `shll: command not found`
// failure after migrating off Homebrew). Indented lines (e.g. inside an `if`
// block) and compound lines with chained commands are intentionally left alone.
func findBareEvalLine(content []byte) (start, end int, ok bool) {
	offset := 0
	for offset < len(content) {
		nl := bytes.IndexByte(content[offset:], '\n')
		lineEnd := len(content)
		rawEnd := len(content)
		if nl >= 0 {
			rawEnd = offset + nl
			lineEnd = rawEnd + 1
		}
		line := string(content[offset:rawEnd])
		if isBareEvalLine(line) {
			return offset, lineEnd, true
		}
		offset = lineEnd
	}
	return 0, 0, false
}

// isBareEvalLine reports whether line is a standalone, top-level (no leading
// indentation or comment) `eval "$(shll shell-init <shell>)"` invocation,
// allowing optional trailing whitespace and an optional `# ...` comment.
func isBareEvalLine(line string) bool {
	if !strings.HasPrefix(line, evalLinePrefix) {
		return false
	}
	rest := line[len(evalLinePrefix):]
	closeIdx := strings.Index(rest, `)"`)
	if closeIdx < 0 {
		return false
	}
	trailing := strings.TrimSpace(rest[closeIdx+2:])
	return trailing == "" || strings.HasPrefix(trailing, "#")
}

// evalLinePrefix is the shell-agnostic prefix shared by every eval body line
// (`eval "$(shll shell-init zsh)"`, `... bash)"`). Used to recognize an existing
// eval line during a merge regardless of which shell it was installed for.
const evalLinePrefix = `eval "$(shll shell-init`

// runShellSetup is the implementation seam invoked by the cobra factory's
// RunE. Extracted so tests can drive it directly with bytes.Buffer writers and
// controlled environment. Pure file I/O — this file imports no subprocess-
// execution package (Constitution I scope is subprocess execution; shell-setup
// invokes none). The TestNoProcImports guard pins that invariant by scanning the
// source bytes.
func runShellSetup(ctx context.Context, args []string, rcFileFlag string, printMode, uninstallMode bool, stdout, stderr io.Writer) error {
	if ctx == nil {
		ctx = context.Background()
	}
	_ = ctx // retained for signature stability; shell-setup performs no ctx-scoped work.
	if printMode && uninstallMode {
		return &errExitCode{code: 2, msg: "shll setup shell: --print and --uninstall are mutually exclusive"}
	}
	shell, err := resolveShell(args, os.Getenv)
	if err != nil {
		return err
	}
	rcPath := rcFileFlag
	if rcPath == "" {
		rcPath = resolveRcFile(shell, os.Getenv)
	}
	userProvided := rcFileFlag != ""
	switch {
	case printMode:
		return runShellSetupPrint(shell, rcPath, userProvided, stdout, stderr)
	case uninstallMode:
		return runShellSetupUninstall(shell, rcPath, userProvided, stdout, stderr)
	default:
		return runShellSetupDefaultWithEnv(os.Getenv, shell, rcPath, userProvided, stdout, stderr)
	}
}

// locateAllBlocks finds every shll-managed block in content across the active
// `# >>> shll >>>` sentinel and both legacy sentinels (`# >>> shll shell-init >>>`
// and `# >>> shll path >>>`). partial is true when any sentinel is open without
// its matching close.
func locateAllBlocks(content []byte) (newM blockMatch, newOK bool, legacyM blockMatch, legacyOK bool, pathM blockMatch, pathOK bool, partial bool) {
	var np, lp, pp bool
	newM, newOK, np = findBlockWith(content, openSentinel, closeSentinel)
	legacyM, legacyOK, lp = findBlockWith(content, legacyOpenSentinel, legacyCloseSentinel)
	pathM, pathOK, pp = findBlockWith(content, pathOpenSentinel, pathCloseSentinel)
	return newM, newOK, legacyM, legacyOK, pathM, pathOK, np || lp || pp
}

// locateBlock finds the `# >>> shll >>>` and legacy `# >>> shll shell-init >>>`
// blocks in content (kept for existing tests).
func locateBlock(content []byte) (newM blockMatch, newOK bool, legacyM blockMatch, legacyOK bool, partial bool) {
	var np, lp bool
	newM, newOK, np = findBlockWith(content, openSentinel, closeSentinel)
	legacyM, legacyOK, lp = findBlockWith(content, legacyOpenSentinel, legacyCloseSentinel)
	return newM, newOK, legacyM, legacyOK, np || lp
}

// runShellSetupDefault wraps runShellSetupDefaultWithEnv with os.Getenv.
func runShellSetupDefault(shell, rcPath string, userProvidedPath bool, stdout, stderr io.Writer) error {
	return runShellSetupDefaultWithEnv(os.Getenv, shell, rcPath, userProvidedPath, stdout, stderr)
}

func runShellSetupDefaultWithEnv(env func(string) string, shell, rcPath string, userProvidedPath bool, stdout, stderr io.Writer) error {
	if _, err := os.Stat(rcPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if userProvidedPath {
				return &errExitCode{code: 2, msg: fmt.Sprintf("shll setup shell: %s does not exist.", rcPath)}
			}
			return &errExitCode{code: 2, msg: fmt.Sprintf("shll setup shell: %s does not exist. shll won't create rc files. Create it first, or pass --rc-file <path>.", rcPath)}
		}
		fmt.Fprintf(stderr, "shll setup shell: stat %s: %v\n", rcPath, err)
		return errSilent
	}
	content, err := os.ReadFile(rcPath)
	if err != nil {
		fmt.Fprintf(stderr, "shll setup shell: read %s: %v\n", rcPath, err)
		return errSilent
	}

	newM, newOK, legacyM, legacyOK, pathM, pathOK, partial := locateAllBlocks(content)
	if partial {
		return &errExitCode{code: 2, msg: fmt.Sprintf("shll setup shell: %s has an shll block with an opening sentinel but no matching closing sentinel. Refusing to modify a corrupted block — fix or remove it manually, then re-run.", rcPath)}
	}

	// Pre-validate the companion login/env file (when --rc-file was not passed
	// and pathFile is distinct from rcPath) BEFORE modifying any file so a
	// corrupt sentinel fails closed cleanly.
	var pathFile string
	if !userProvidedPath {
		candidate := resolvePathFileFromDir(shell, filepath.Dir(rcPath))
		if filepath.Clean(candidate) != filepath.Clean(rcPath) {
			pathFile = candidate
			if pathContent, readErr := os.ReadFile(pathFile); readErr == nil {
				if _, _, _, _, _, _, pathPartial := locateAllBlocks(pathContent); pathPartial {
					return &errExitCode{code: 2, msg: fmt.Sprintf("shll setup shell: %s has an shll block with an opening sentinel but no matching closing sentinel. Refusing to modify a corrupted block — fix or remove it manually, then re-run.", pathFile)}
				}
			} else if !errors.Is(readErr, os.ErrNotExist) {
				fmt.Fprintf(stderr, "shll setup shell: read %s: %v\n", pathFile, readErr)
				return errSilent
			}
		}
	}

	// Ensure `<shll-home>/env` exists and is current before referencing it from dotfiles.
	_, envChanged, err := ensureShllEnvFile(env, stderr)
	if err != nil {
		return err
	}

	pathChanged := envChanged
	if pathFile != "" {
		changed, err := ensureEnvBlock(pathFile, stderr)
		if err != nil {
			return err
		}
		if changed {
			pathChanged = true
			fmt.Fprintf(stdout, "Installed shll env wiring to %s.\n", pathFile)
		}
	}

	desired := buildBlockBody(wantLines(blockMatch{}, shell))

	if !newOK && !legacyOK && !pathOK {
		if bareStart, bareEnd, hasBare := findBareEvalLine(content); hasBare {
			return replaceBareEvalLine(rcPath, content, desired, bareStart, bareEnd, stdout, stderr)
		}
		return appendBlock(rcPath, content, desired, stdout, stderr)
	}

	var existing []blockMatch
	if newOK {
		existing = append(existing, newM)
	}
	if legacyOK {
		existing = append(existing, legacyM)
	}
	if pathOK {
		existing = append(existing, pathM)
	}
	return rewriteBlockMatches(rcPath, content, desired, existing, pathChanged, stdout, stderr)
}

// spliceBlockMatches splices out every match in existing (which must be
// non-empty and non-overlapping) and inserts replacement at the earliest
// match start.
func spliceBlockMatches(content, replacement []byte, existing []blockMatch) []byte {
	ranges := append([]blockMatch(nil), existing...)
	for i := 1; i < len(ranges); i++ {
		for j := i; j > 0 && ranges[j-1].start > ranges[j].start; j-- {
			ranges[j-1], ranges[j] = ranges[j], ranges[j-1]
		}
	}
	insertAt := ranges[0].start
	work := content
	for i := len(ranges) - 1; i >= 0; i-- {
		r := ranges[i]
		spliced := make([]byte, 0, len(work)-(r.end-r.start))
		spliced = append(spliced, work[:r.start]...)
		spliced = append(spliced, work[r.end:]...)
		work = spliced
	}
	merged := make([]byte, 0, len(work)+len(replacement))
	merged = append(merged, work[:insertAt]...)
	merged = append(merged, replacement...)
	merged = append(merged, work[insertAt:]...)
	return merged
}

// ensureEnvBlock creates or updates the `# >>> shll >>>` env-sourcing block in
// pathFile (e.g. ~/.zshenv or ~/.profile), migrating any legacy
// `# >>> shll path >>>` block in place. Creates pathFile at mode 0644 when
// absent; uses symlink-preserving O_APPEND / EvalSymlinks→O_TRUNC when present.
func ensureEnvBlock(pathFile string, stderr io.Writer) (changed bool, err error) {
	desired := buildEnvBlock()
	content, readErr := os.ReadFile(pathFile)
	if readErr != nil {
		if !errors.Is(readErr, os.ErrNotExist) {
			fmt.Fprintf(stderr, "shll setup shell: read %s: %v\n", pathFile, readErr)
			return false, errSilent
		}
		if err := os.WriteFile(pathFile, desired, 0o644); err != nil {
			fmt.Fprintf(stderr, "shll setup shell: write %s: %v\n", pathFile, err)
			return false, errSilent
		}
		return true, nil
	}

	newM, newOK, legacyM, legacyOK, pathM, pathOK, _ := locateAllBlocks(content)
	var existing []blockMatch
	if newOK {
		existing = append(existing, newM)
	}
	if legacyOK {
		existing = append(existing, legacyM)
	}
	if pathOK {
		existing = append(existing, pathM)
	}
	if len(existing) == 0 {
		block := desired
		if len(content) > 0 && content[len(content)-1] != '\n' {
			block = append([]byte("\n"), block...)
		}
		f, err := os.OpenFile(pathFile, os.O_WRONLY|os.O_APPEND, 0)
		if err != nil {
			fmt.Fprintf(stderr, "shll setup shell: open %s: %v\n", pathFile, err)
			return false, errSilent
		}
		if _, werr := f.Write(block); werr != nil {
			_ = f.Close()
			fmt.Fprintf(stderr, "shll setup shell: write %s: %v\n", pathFile, werr)
			return false, errSilent
		}
		if cerr := f.Close(); cerr != nil {
			fmt.Fprintf(stderr, "shll setup shell: close %s: %v\n", pathFile, cerr)
			return false, errSilent
		}
		return true, nil
	}

	merged := spliceBlockMatches(content, desired, existing)
	if bytes.Equal(merged, content) {
		return false, nil
	}
	if err := writeFilePreservingSymlink(pathFile, merged, stderr); err != nil {
		return false, err
	}
	return true, nil
}

// replaceBareEvalLine replaces a hand-written top-level `eval "$(shll shell-init ...)"`
// line in place with the canonical sentinel-wrapped PATH + eval block using the
// symlink-preserving EvalSymlinks → O_TRUNC write strategy.
func replaceBareEvalLine(rcPath string, content, block []byte, start, end int, stdout, stderr io.Writer) error {
	merged := make([]byte, 0, len(content)-(end-start)+len(block))
	merged = append(merged, content[:start]...)
	merged = append(merged, block...)
	merged = append(merged, content[end:]...)
	if err := writeFilePreservingSymlink(rcPath, merged, stderr); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Installed shll shell integration to %s. Restart your shell or run: source %s\n", rcPath, rcPath)
	return nil
}

// writeFilePreservingSymlink resolves any symlink chain at rcPath and writes
// data via O_TRUNC to the underlying real file so dotfile-manager symlinks stay
// intact.
func writeFilePreservingSymlink(rcPath string, data []byte, stderr io.Writer) error {
	resolved, err := filepath.EvalSymlinks(rcPath)
	if err != nil {
		fmt.Fprintf(stderr, "shll setup shell: resolve symlink %s: %v\n", rcPath, err)
		return errSilent
	}
	f, err := os.OpenFile(resolved, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		fmt.Fprintf(stderr, "shll setup shell: open %s: %v\n", resolved, err)
		return errSilent
	}
	if _, werr := f.Write(data); werr != nil {
		_ = f.Close()
		fmt.Fprintf(stderr, "shll setup shell: write %s: %v\n", resolved, werr)
		return errSilent
	}
	if cerr := f.Close(); cerr != nil {
		fmt.Fprintf(stderr, "shll setup shell: close %s: %v\n", resolved, cerr)
		return errSilent
	}
	return nil
}

// appendBlock writes a fresh block to the end of the rc file using plain O_APPEND
// (symlink-preserving). The trailing-newline guard prepends \n only when the file
// is non-empty AND does not already end in \n (empty files get no leading blank
// line).
func appendBlock(rcPath string, content, block []byte, stdout, stderr io.Writer) error {
	if len(content) > 0 && content[len(content)-1] != '\n' {
		block = append([]byte("\n"), block...)
	}
	f, err := os.OpenFile(rcPath, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		fmt.Fprintf(stderr, "shll setup shell: open %s: %v\n", rcPath, err)
		return errSilent
	}
	if _, werr := f.Write(block); werr != nil {
		_ = f.Close()
		fmt.Fprintf(stderr, "shll setup shell: write %s: %v\n", rcPath, werr)
		return errSilent
	}
	if cerr := f.Close(); cerr != nil {
		fmt.Fprintf(stderr, "shll setup shell: close %s: %v\n", rcPath, cerr)
		return errSilent
	}
	fmt.Fprintf(stdout, "Installed shll shell integration to %s. Restart your shell or run: source %s\n", rcPath, rcPath)
	return nil
}

// rewriteBlockMatches performs an in-place rewrite: it splices out every
// existing shll block (active and/or legacy) and inserts replacement at the
// earliest removed block's position, preserving symlinks via EvalSymlinks→O_TRUNC.
func rewriteBlockMatches(rcPath string, content, block []byte, existing []blockMatch, pathChanged bool, stdout, stderr io.Writer) error {
	merged := spliceBlockMatches(content, block, existing)
	if bytes.Equal(merged, content) {
		if !pathChanged {
			fmt.Fprintf(stderr, "shll setup shell: already installed in %s (no changes).\n", rcPath)
		} else {
			fmt.Fprintf(stdout, "Installed shll shell integration to %s. Restart your shell or run: source %s\n", rcPath, rcPath)
		}
		return nil
	}

	if err := writeFilePreservingSymlink(rcPath, merged, stderr); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Installed shll shell integration to %s. Restart your shell or run: source %s\n", rcPath, rcPath)
	return nil
}

// runShellSetupPrint implements --print mode. Without --rc-file, prints the
// login/env block (when distinct from rcPath) followed by the interactive block.
// With --rc-file (or when pathFile == rcPath, e.g. macOS ~/.bash_profile),
// prints only the interactive `# >>> shll >>>` block.
func runShellSetupPrint(shell, rcPath string, userProvidedPath bool, stdout, stderr io.Writer) error {
	if _, err := os.Stat(rcPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &errExitCode{code: 2, msg: fmt.Sprintf("shll setup shell: %s does not exist.", rcPath)}
		}
		fmt.Fprintf(stderr, "shll setup shell: stat %s: %v\n", rcPath, err)
		return errSilent
	}
	if !userProvidedPath {
		pathFile := resolvePathFileFromDir(shell, filepath.Dir(rcPath))
		if filepath.Clean(pathFile) != filepath.Clean(rcPath) {
			if _, err := stdout.Write(buildEnvBlock()); err != nil {
				fmt.Fprintf(stderr, "shll setup shell: write stdout: %v\n", err)
				return errSilent
			}
		}
	}
	if _, err := stdout.Write(buildBlock(shell)); err != nil {
		fmt.Fprintf(stderr, "shll setup shell: write stdout: %v\n", err)
		return errSilent
	}
	return nil
}

// runShellSetupUninstall implements --uninstall mode. Removes every shll-managed
// block (`# >>> shll >>>`, legacy `# >>> shll shell-init >>>`, and
// `# >>> shll path >>>`). Without --rc-file, cleans both the interactive rc
// file and the login PATH file(s) (~/.zshenv for zsh; ~/.profile and
// ~/.bash_profile for bash). With --rc-file, touches only the named file.
//
// Missing files or absent blocks are benign no-ops (exit 0). Symlinks are
// preserved via EvalSymlinks → O_TRUNC.
func runShellSetupUninstall(shell, rcPath string, userProvidedPath bool, stdout, stderr io.Writer) error {
	targets := []string{rcPath}
	if !userProvidedPath {
		dir := filepath.Dir(rcPath)
		var extra []string
		switch shell {
		case "zsh":
			extra = []string{filepath.Join(dir, ".zshenv")}
		case "bash":
			extra = bashPathCandidateFiles(dir)
		}
		for _, p := range extra {
			if filepath.Clean(p) != filepath.Clean(rcPath) {
				targets = append(targets, p)
			}
		}
	}

	anyRemoved := false
	anyExisted := false
	for _, target := range targets {
		existed, removed, err := uninstallBlocksFromFile(target, stdout, stderr)
		if err != nil {
			return err
		}
		if existed {
			anyExisted = true
		}
		if removed {
			anyRemoved = true
		}
	}

	if !anyRemoved {
		if !anyExisted {
			fmt.Fprintf(stderr, "shll setup shell: %s does not exist (nothing to uninstall).\n", rcPath)
		} else {
			fmt.Fprintf(stderr, "shll setup shell: not installed in %s (nothing to uninstall).\n", rcPath)
		}
	}
	return nil
}

// uninstallBlocksFromFile removes any `# >>> shll >>>`, legacy
// `# >>> shll shell-init >>>`, and `# >>> shll path >>>` blocks from target.
func uninstallBlocksFromFile(target string, stdout, stderr io.Writer) (existed, removed bool, err error) {
	if _, statErr := os.Stat(target); statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return false, false, nil
		}
		fmt.Fprintf(stderr, "shll setup shell: stat %s: %v\n", target, statErr)
		return false, false, errSilent
	}
	content, readErr := os.ReadFile(target)
	if readErr != nil {
		fmt.Fprintf(stderr, "shll setup shell: read %s: %v\n", target, readErr)
		return true, false, errSilent
	}

	type rng struct{ start, end int }
	var ranges []rng
	if m, ok, _ := findBlockWith(content, openSentinel, closeSentinel); ok {
		ranges = append(ranges, rng{m.start, m.end})
	}
	if m, ok, _ := findBlockWith(content, legacyOpenSentinel, legacyCloseSentinel); ok {
		ranges = append(ranges, rng{m.start, m.end})
	}
	if m, ok, _ := findBlockWith(content, pathOpenSentinel, pathCloseSentinel); ok {
		ranges = append(ranges, rng{m.start, m.end})
	}
	if len(ranges) == 0 {
		return true, false, nil
	}

	// Sort ascending by start so reverse-order splicing keeps earlier indices valid.
	for i := 1; i < len(ranges); i++ {
		for j := i; j > 0 && ranges[j-1].start > ranges[j].start; j-- {
			ranges[j-1], ranges[j] = ranges[j], ranges[j-1]
		}
	}
	modified := content
	for i := len(ranges) - 1; i >= 0; i-- {
		r := ranges[i]
		spliced := make([]byte, 0, len(modified)-(r.end-r.start))
		spliced = append(spliced, modified[:r.start]...)
		spliced = append(spliced, modified[r.end:]...)
		modified = spliced
	}
	if writeErr := writeFilePreservingSymlink(target, modified, stderr); writeErr != nil {
		return true, false, writeErr
	}
	fmt.Fprintf(stdout, "Removed shll shell integration from %s.\n", target)
	return true, true, nil
}
