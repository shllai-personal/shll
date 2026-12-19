# Intake: Refresh Skills, xk Alias, Uninstall Agent Hint, and Skill Placement Standard

**Change**: 261219-1mxa-refresh-skills-xk-alias-uninstall-hint
**Created**: 2026-12-19

## Origin

> Skill content - definitely improve. Flow and architecture: my only worry is that of a loop forming with gig. its ok to just keep this skill installation manual for now. unconditional teardown and setup - its ok to let this happen on every `shll update`. Regarding updating 4. - do that.
> two checks - item 3: yes, triggers: add all, and yes for xk alias (non legacy)

Conversational audit during `/fab-discuss` of `shll`'s agent-setup skill placement, `shll`'s own skill bundle (`docs/site/skill.md`), `shll uninstall` cleanup hints, and `docs/site/standards/skill.md`. Key decisions converged with the user:
- Refresh both the placed `shll-toolkit` skill (`agent_setup.go` + `tools.go`) and `shll`'s embedded self-bundle (`docs/site/skill.md`).
- Support `xk` as a **non-legacy** alias for `hexokit` (no rename notice, included in `shll-toolkit` trigger vocabulary, and `rk code exec` → `xk code exec`).
- Add compact triggers for all four newer HexoKit user-facing topics (`context`, `cron`, `restore`, `gui`) into `shll-toolkit` while keeping the description ≤ 1024 bytes.
- Add a `shll setup agent --uninstall` pre-removal hint in `shll uninstall` alongside `shll setup shell --uninstall`.
- Update `docs/site/standards/skill.md` § `Placement directories` to document how leaf tools like `hexokit` consult `gig skills dirs` while `shll` keeps its global placement manual/self-contained to avoid a circular dependency with `gig`, and reconcile `.opencode/commands/` vs `.opencode/skills`.
- Explicitly keep `shll setup agent` placement manual (do NOT invoke `gig skills dirs` from `shll`) and keep unconditional `hexokit agent teardown` + `setup` on `shll update`.

## Why

1. **Stale `shll` self-bundle (`docs/site/skill.md`)**: After the Brew-free direct GitHub Release migration (`261216-tc6j`), `shll skill shll` still tells agents that `shll install`, `shll update`, and `shll uninstall` are Homebrew-based (`brew install`, `brew trust`, Homebrew ≥ 6.0.4 gotcha) and omits managed `shllai/tmux`, `SHLL_HOME`, `--allow-major`, `--setup`, and the `# >>> shll path >>>` login-PATH block. Agents consulting `shll skill shll` get actively wrong operational guidance.
2. **Stale `shll-toolkit` triggers & missing `xk` alias**: HexoKit's primary short alias is now `xk` (`xk` is already symlinked by `shll`), yet `shll skill xk` / `shll update xk` / `shll changelog xk` reject `xk` as an unknown target and `shll-toolkit`'s frontmatter description omits `xk` (`hexokit/rk/run-kit`) and still cites `rk code exec`. In addition, the description sits at 1010/1024 bytes (14 bytes headroom) and lacks trigger vocabulary for newer HexoKit user-facing topics (`context`, `cron`, `restore`, `gui`) whose prompts rarely mention "hexokit" or "tmux". Minor descriptions in `tools.go` (`rk-desktop` macOS-only phrasing, `tu` CLI list) also drifted.
3. **Uninstall symmetry gap**: `shll uninstall` reminds users to run `hexokit daemon stop` and `shll setup shell --uninstall`, but never mentions `shll setup agent --uninstall`, leaving placed `shll-toolkit` skills and HexoKit agent hooks orphaned after full suite removal.
4. **Standards drift (`docs/site/standards/skill.md`)**: `## Placement directories` currently implies every tool hardcodes `.agents/skills` / `.claude/skills` / `.opencode/commands`, whereas leaf tools like `hexokit` now consult `gig skills dirs` (and OpenCode skills live under `.opencode/skills`, with `.opencode/commands` being fab-kit's command surface) while `shll` stays self-contained to avoid a dependency loop with `gig`.

## What Changes

### 1. First-class non-legacy alias `xk` for `hexokit` (`src/cmd/shll/tools.go`, `skill.go`, `changelog.go`, `version.go`, `direct.go`)

- Add `Aliases []string` on `Tool` (populated with `[]string{"xk"}` on `hexokit`; empty for all other roster entries), distinct from `LegacyNames` (`[]string{"rk", "run-kit"}`).
- Add a shared alias lookup helper `resolveToolAlias(name string) (canonical string, isLegacy bool, ok bool)` in `src/cmd/shll/tools.go`:
  - Checks non-legacy `Tool.Aliases` first → returns `(tool.Name, false, true)` so callers resolve silently with **no** `note: <alias> is now <canonical>` rename notice.
  - Falls back to `legacyAliases` → returns `(canonical, true, true)` preserving existing `note: rk is now hexokit` / `note: run-kit is now hexokit` notices.
- Update `resolveTargets` (`tools.go`), `writeSkillBundle` and `writeSkillTopic` (`skill.go`), and `parseChangelogSpecs` (`changelog.go`) to use `resolveToolAlias`.
  - `shll update xk`, `shll skill xk`, `shll skill xk <topic>`, and `shll changelog xk` all target `hexokit` cleanly with no legacy rename notice.
  - `validTargets()` continues to list canonical names only (aliases accepted, not advertised in error diagnostics).
- Include `Tool.Aliases` alongside `Tool.Name` and `Tool.LegacyNames` in binary PATH probing (`probeToolVersion` in `version.go` and `isDirectToolInstalled` in `direct.go`) via a shared `Tool.allNames()` (or `probeNames()`) helper so a host with only `xk` on PATH also resolves.

### 2. Refresh `shll-toolkit` placed skill and `Roster` descriptions (`src/cmd/shll/agent_setup.go`, `src/cmd/shll/tools.go`)

- In `agentSkillDescription()` (`agent_setup.go`), render `Tool.Name`, `Tool.Aliases`, and `Tool.LegacyNames` joined by `/` so HexoKit renders as `tmux sessions (hexokit/xk/rk/run-kit)`.
- Update `hexokit`'s `ProactiveHint` in `tools.go` to:
  ```
  Also use proactively to display visuals in a browser, to proxy a local http port, to push a notification, to run VS Code commands with `xk code exec`, or to drive/screenshot the host GUI (`gui`). The user may view this session remotely via HexoKit's web dashboard — before opening any file or local port in a browser, read `shll skill hexokit`; same before publishing an artifact or hosted page. For a HexoKit tutorial, tour, or onboarding, read `shll skill hexokit tutorial`; for saving/handing over context, scheduling/reminders, or restoring sessions, read `shll skill hexokit` + `context`/`cron`/`restore`.
  ```
  This keeps the full rendered `agentSkillDescription()` at ~991 bytes (strictly ≤ 1024 bytes, single-line, `: `-free) while preserving all existing load-bearing functions and adding compact triggers for `gui`, `context`, `cron`, and `restore`, and updating `rk code exec` → `xk code exec`.
- Update `agentSkillContent` body (`agent_setup.go`) to:
  - Mention `shll skill <tool> topics` alongside `shll skill <tool> <topic>` in step 2.
  - Update `rk code exec` → `xk code exec`.
  - Document the operational pointers for the new topics (`shll skill hexokit gui`, `shll skill hexokit context`, `shll skill hexokit cron`, `shll skill hexokit restore`) alongside `code` and `tutorial`.
- Refresh stale `Roster` `Description` strings in `tools.go`:
  - `hexokit`: mention `xk code exec` and that `xk` is the short alias (`rk` stays as an alias).
  - `rk-desktop`: describe as desktop companion app (macOS and Linux with a graphical display) instead of macOS-only.
  - `tu`: broaden CLI summary beyond just `(Claude Code, Codex, OpenCode)` (e.g., `AI coding CLIs`).
- Update unit tests in `src/cmd/shll/agent_setup_test.go`, `tools_test.go`, `skill_test.go`, `changelog_test.go`, and `update_test.go` to pin `xk` non-legacy alias behavior and the refreshed `ProactiveHint` / body fragments.

### 3. Refresh `shll` self-bundle (`docs/site/skill.md` → `src/cmd/shll/skill/skill.md`)

- Rewrite `docs/site/skill.md` (staying strictly ≤ 200 lines) so every command, composition pattern, and gotcha reflects the current Brew-free direct GitHub Release implementation:
  - `shll install`: parallel GitHub Release downloads, fail-closed SHA256 verification into `${XDG_DATA_HOME:-$HOME/.local/share}/shll/` (`SHLL_HOME`), unconditional custom `shllai/tmux`, delegated `rk-desktop` (skipped on unsupported/headless hosts), post-install shell + agent setup (`--no-shell-setup`, `--no-agent-setup`, `--dry-run`; `--no-trust` compatibility no-op).
  - `shll update [tool...]`: parallel GitHub Release resolution (`/releases/latest` redirects), SHA256 verification, atomic swap, managed `shllai/tmux`, `--allow-major`, `--setup`, self-reexec, and end-of-run `shll setup agent --yes` refresh when skills are placed.
  - `shll uninstall`: removes direct-installed tools, managed `tmux`, `shll` itself, plus any remaining legacy `sahil87/tap/*` Homebrew formulas when `brew` is present; `--yes`/`--dry-run`; desktop app removal guidance.
  - `shll setup shell [shell]`: manages both `# >>> shll path >>>` (in `.zshenv`/`.profile`/`.bash_profile`) and `# >>> shll >>>` (in `.zshrc`/`.bashrc`/`.bash_profile`).
  - **Composition patterns**: direct GitHub Releases for install/update/uninstall (with legacy Homebrew cleanup only when still tapped), subprocess delegation for `<tool> shell-init`, `<tool> skill`, `rk desktop`, and `hexokit agent teardown`/`setup`.
  - **Gotchas**: replace the obsolete `Homebrew ≥ 6.0.4 with tap trust` bullet with accurate direct-installer / `SHLL_HOME` / `shllai/tmux` guidance; note `xk` works as an alias for `hexokit`.
- Run `./scripts/sync-standards.sh` so `src/cmd/shll/skill/skill.md` matches `docs/site/skill.md` byte-for-byte.

### 4. Add `shll setup agent --uninstall` hint in `shll uninstall` (`src/cmd/shll/uninstall.go`)

- Add named constant `agentUnwireHint = "Before removal, run 'shll setup agent --uninstall' if you want to remove agent skills and hooks."` in `src/cmd/shll/uninstall.go` (matching `shellUnwireHint` and `hexokitDaemonStopHint` style).
- In `printRemovalPlan`, print `agentUnwireHint` whenever `shll` or `hexokit` is in the removal plan (`showAgentHint := a.isSelf || a.tool.Name == hexokitToolName`), placed right after `shellUnwireHint`.
- Add test coverage in `src/cmd/shll/uninstall_test.go` verifying the hint appears in the removal plan when `shll` or `hexokit` is being uninstalled (and is omitted when neither is in the plan).

### 5. Update `docs/site/standards/skill.md` (`docs/site/standards/skill.md` → `src/cmd/shll/standards/skill.md`)

- Update `## Placement directories` in `docs/site/standards/skill.md` to document:
  - Leaf tools placing user-global skills (such as `hexokit agent setup` for `/operator`) consult `gig skills dirs` (`gig skills dirs --json`) to discover any installed CLI whose user skill directories do not already include `~/.agents/skills`, placing `~/.agents/skills` always plus one copy per uncovered brand directory.
  - `shll setup agent` intentionally keeps its two-tier global placement manual/self-contained (`~/.agents/skills` unconditional + `~/.claude/skills` gated on `claude` on `PATH`) rather than calling `gig`, avoiding a circular dependency between the suite manager (`shll`) and a managed tool (`gig`).
  - Clarify the OpenCode distinction: `.opencode/skills/` is OpenCode's skills directory (and OpenCode also compat-reads `.agents/skills/` and `.claude/skills/`), while `.opencode/commands/` is fab-kit's repo-level command-deployment surface.
- Run `./scripts/sync-standards.sh` so `src/cmd/shll/standards/skill.md` matches `docs/site/standards/skill.md` byte-for-byte.

### Explicitly Out of Scope (Kept Unchanged)

- `shll setup agent` does NOT invoke `gig skills dirs` (manual two-tier placement preserved).
- `shll update` continues running unconditional `hexokit agent teardown` + `setup` via `shll setup agent --yes`.
- `operator/SKILL.md` lives in the `shllai/hexokit` repo and is not modified here.

## Affected Memory

- `cli/commands`: (modify) Document `Tool.Aliases`, `resolveToolAlias` (`xk` non-legacy alias for `hexokit`, distinct from `legacyAliases`), and refreshed roster descriptions.
- `cli/setup`: (modify) Update `agentSkillDescription` (includes `Aliases`, updated `xk code exec` and `gui`/`context`/`cron`/`restore` proactive/routing triggers under the 1024-byte cap) and `agentSkillContent` body (`shll skill <tool> topics` + topic pointers).
- `cli/skill`: (modify) Note `xk` non-legacy alias resolution via `resolveToolAlias` and refreshed Brew-free `docs/site/skill.md` bundle summary.
- `cli/uninstall`: (modify) Document `agentUnwireHint` (`shll setup agent --uninstall`) in `printRemovalPlan`.
- `cli/standards-content`: (modify) Reflect updated `## Placement directories` section in `docs/site/standards/skill.md` (`gig skills dirs` for leaf tools vs. self-contained manual placement in `shll`, plus OpenCode skills vs. commands distinction).

## Impact

- `src/cmd/shll/tools.go`, `tools_test.go`
- `src/cmd/shll/agent_setup.go`, `agent_setup_test.go`
- `src/cmd/shll/skill.go`, `skill_test.go`, `src/cmd/shll/skill/skill.md`, `docs/site/skill.md`
- `src/cmd/shll/changelog.go`, `changelog_test.go`
- `src/cmd/shll/version.go`, `version_test.go`, `src/cmd/shll/direct.go`
- `src/cmd/shll/uninstall.go`, `uninstall_test.go`
- `docs/site/standards/skill.md`, `src/cmd/shll/standards/skill.md`, `src/cmd/shll/standards_test.go`
- `docs/demos/` (refresh/verify PR evidence via `just demo`)

## Open Questions

None — all scope and design decisions were explicitly confirmed during discussion.

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Keep `shll setup agent` skill placement manual (no `gig skills dirs` call) and keep unconditional `hexokit agent teardown` + `setup` on `shll update` | Discussed — user explicitly chose manual placement to avoid a circular dependency with `gig`, and confirmed unconditional teardown+setup on update is acceptable | S:95 R:90 A:95 D:95 |
| 2 | Certain | Support `xk` as a non-legacy alias for `hexokit` via `Tool.Aliases` + `resolveToolAlias` (no `note: xk is now hexokit` notice) | Discussed — user explicitly confirmed `yes for xk alias (non legacy)` | S:95 R:90 A:95 D:95 |
| 3 | Certain | Add `gui`, `context`, `cron`, and `restore` triggers to `shll-toolkit` description while staying ≤ 1024 bytes, and switch `rk code exec` → `xk code exec` | Discussed — user explicitly confirmed `triggers: add all` and `xk` adoption; tested rendering fits at 991/1024 bytes | S:90 R:90 A:90 D:90 |
| 4 | Certain | Add `shll setup agent --uninstall` hint to `shll uninstall` removal plan when `shll` or `hexokit` is targeted | Discussed — user explicitly confirmed `item 3: yes`; mirrors existing `shellUnwireHint` / `hexokitDaemonStopHint` pattern in `uninstall.go` | S:95 R:95 A:95 D:95 |
| 5 | Certain | Update `docs/site/standards/skill.md` § `Placement directories` to document `gig skills dirs` for leaf tools (`hexokit`), manual placement for `shll` (loop avoidance), and OpenCode skills vs. commands | Discussed — user explicitly confirmed `Regarding updating 4. - do that` while keeping `shll` manual | S:85 R:90 A:90 D:85 |
| 6 | Confident | Update `docs/site/skill.md` to match the Brew-free direct GitHub Release implementation and stay ≤ 200 lines | Directly derived from current `install.go`, `update.go`, `uninstall.go`, and `shell_setup.go` code and `TestSkillBundle_WithinLineBudget` | S:85 R:95 A:95 D:90 |
| 7 | Confident | Keep `run-kit` in `hexokit`'s rendered `hexokit/xk/rk/run-kit` clause since the full description fits at 991/1024 bytes with 33 bytes of headroom | Preserves backward-compatible trigger matching for `run-kit` without special-casing `agentSkillDescription` or breaking `TestRosterSkillHints` | S:70 R:95 A:90 D:85 |

7 assumptions (5 certain, 2 confident, 0 tentative, 0 unresolved).
