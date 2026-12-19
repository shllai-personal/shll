# Plan: Refresh Skills, xk Alias, Uninstall Agent Hint, and Skill Placement Standard

**Change**: 261219-1mxa-refresh-skills-xk-alias-uninstall-hint
**Intake**: `intake.md`

## Requirements

### CLI: Non-Legacy Alias (`xk`)

#### R1: First-class non-legacy alias `xk` for `hexokit`
`Tool` SHALL declare an `Aliases []string` field distinct from `LegacyNames []string`, populated with `[]string{"xk"}` on `hexokit` and empty on all other roster entries. A shared helper `resolveToolAlias(name string) (canonical string, isLegacy bool, ok bool)` in `src/cmd/shll/tools.go` SHALL resolve non-legacy aliases first (`isLegacy = false`) and `legacyAliases` second (`isLegacy = true`). `resolveTargets`, `writeSkillBundle`, `writeSkillTopic`, and `parseChangelogSpecs` SHALL use `resolveToolAlias` so `shll update xk`, `shll skill xk`, `shll skill xk <topic>`, and `shll changelog xk` resolve cleanly to `hexokit` without emitting any legacy rename notice (`note: … is now hexokit`). `validTargets()` SHALL continue to list canonical names only. Binary PATH probing (`probeToolVersion` in `version.go` and `isDirectToolInstalled` in `direct.go`) SHALL include `Tool.Aliases` alongside `Tool.Name` and `Tool.LegacyNames` via a shared `Tool.probeNames()` helper.

- **GIVEN** `hexokit` declares `Aliases: []string{"xk"}` and `LegacyNames: []string{"rk", "run-kit"}`
- **WHEN** a user runs `shll update xk`, `shll skill xk`, `shll skill xk display`, or `shll changelog xk`
- **THEN** each command resolves `xk` to canonical roster tool `hexokit`
- **AND** `resolveTargets([]string{"xk"})` returns `aliased` empty so no `note: xk is now hexokit` notice is printed
- **AND** `rk` and `run-kit` continue to resolve as legacy aliases (`isLegacy = true`) and print their rename notices on `shll update`

### CLI: Placed `shll-toolkit` Skill & Roster Metadata

#### R2: Refresh `shll-toolkit` skill triggers, body, and stale roster descriptions
`agentSkillDescription()` in `src/cmd/shll/agent_setup.go` SHALL render each tool's `Name`, `Aliases`, and `LegacyNames` joined by `/` (`hexokit/xk/rk/run-kit`). `hexokit`'s `ProactiveHint` in `src/cmd/shll/tools.go` SHALL switch `rk code exec` to `xk code exec`, preserve all existing load-bearing functions (visual display, local HTTP port proxy, push notifications, editor commands, local-browser & hosted-artifact remote-dashboard counter-instructions, tutorial/tour/onboarding routing), and add compact triggers for `gui` (drive/screenshot the host GUI), `context` (saving/handing over context), `cron` (scheduling/reminders), and `restore` (restoring sessions) while keeping the complete rendered `description` single-line, `: `-free, and strictly ≤ `agentSkillDescriptionMaxLen` (1024 bytes). `agentSkillContent` body SHALL use `xk code exec`, mention `shll skill <tool> topics` in step 2, and carry pointers to `shll skill hexokit gui`, `shll skill hexokit context`, `shll skill hexokit cron`, and `shll skill hexokit restore` alongside `code` and `tutorial`. `Roster` `Description` strings in `tools.go` SHALL update `hexokit` (mentioning `xk` and `xk code exec`), `rk-desktop` (macOS and Linux graphical companion app), and `tu` (broadened beyond only Claude Code/Codex/OpenCode).

- **GIVEN** the updated `Roster` and `agentSkillContent`
- **WHEN** `shll setup agent --print` runs
- **THEN** the emitted frontmatter `description` is a single line with no `: `, ≤ 1024 UTF-8 bytes, renders `tmux sessions (hexokit/xk/rk/run-kit)`, includes `xk code exec` and all existing + new (`gui`, `context`, `cron`, `restore`) trigger fragments
- **AND** the skill body teaches `shll skill <tool> topics`, uses `xk code exec`, and points at the `code`, `gui`, `context`, `cron`, `restore`, and `tutorial` topic pages

### CLI: Uninstall Cleanup Guidance

#### R3: Pre-removal `shll setup agent --uninstall` hint in `shll uninstall`
`src/cmd/shll/uninstall.go` SHALL define named constant `agentUnwireHint = "Before removal, run 'shll setup agent --uninstall' if you want to remove agent skills and hooks."` and print it in `printRemovalPlan` right after `shellUnwireHint` whenever `shll` (`a.isSelf`) or `hexokit` (`a.tool.Name == hexokitToolName`) is in the removal plan.

- **GIVEN** a removal plan containing `shll` and/or `hexokit`
- **WHEN** `printRemovalPlan` renders the uninstall plan
- **THEN** stdout contains `Before removal, run 'shll setup agent --uninstall' if you want to remove agent skills and hooks.`
- **AND** when neither `shll` nor `hexokit` is in the removal plan, the hint is omitted

### Docs & Embedded Bundles: `shll` Self-Bundle & `skill` Standard

#### R4: Refresh `docs/site/skill.md` for Brew-free direct GitHub Release architecture
`docs/site/skill.md` SHALL accurately describe the current Brew-free direct GitHub Release behavior of `shll install`, `shll update`, `shll uninstall`, `shll setup shell` (both `# >>> shll path >>>` and `# >>> shll >>>` blocks), **Composition patterns**, and **Gotchas** (removing obsolete Homebrew ≥ 6.0.4 tap trust guidance, documenting `SHLL_HOME`, SHA256 verification, managed `shllai/tmux`, `--allow-major`, `--setup`, legacy Homebrew cleanup on uninstall, and the `xk` alias for `hexokit`), stay strictly ≤ 200 lines, and be synced byte-identically to `src/cmd/shll/skill/skill.md` via `./scripts/sync-standards.sh`.

- **GIVEN** the updated `docs/site/skill.md` synced to `src/cmd/shll/skill/skill.md`
- **WHEN** `shll skill shll` runs and `go test ./cmd/shll` executes
- **THEN** `TestSkillEmbedMatchesCanonical` and `TestSkillBundle_WithinLineBudget` pass
- **AND** `docs/site/skill.md` contains no stale Homebrew-primary install/trust claims

#### R5: Update `docs/site/standards/skill.md` § Placement directories
`docs/site/standards/skill.md` § `Placement directories` SHALL document that leaf tools placing user-global skills (such as `hexokit agent setup` for `/operator`) consult `gig skills dirs` (`gig skills dirs --json`) to discover any installed CLI whose user skill directories do not already include `~/.agents/skills`, while `shll setup agent` intentionally keeps its two-tier global placement self-contained/manual (`~/.agents/skills` always + `~/.claude/skills` gated on `claude` on `PATH`) to avoid a circular dependency with `gig`, and SHALL clarify that `.opencode/skills/` is OpenCode's skill directory while `.opencode/commands/` is fab-kit's repo-level command-deployment surface. The updated standard SHALL be synced byte-identically to `src/cmd/shll/standards/skill.md` via `./scripts/sync-standards.sh`.

- **GIVEN** the updated `docs/site/standards/skill.md` synced to `src/cmd/shll/standards/skill.md`
- **WHEN** `shll standards skill` runs and `go test ./cmd/shll` executes
- **THEN** `TestStandardsEmbedMatchesCanonical` passes
- **AND** `## Placement directories` accurately documents `gig skills dirs` for leaf tools, `shll`'s self-contained manual two-tier placement, and OpenCode's `.opencode/skills/` vs. `.opencode/commands/` distinction

### Non-Goals

- Changing `shll setup agent` to invoke `gig skills dirs` — intentionally kept manual to avoid a dependency cycle with `gig`.
- Changing `shll update`'s unconditional `hexokit agent teardown` + `setup` delegation — intentionally retained.
- Modifying `operator/SKILL.md` — owned by the external `shllai/hexokit` repository.

### Design Decisions

#### Separate `Tool.Aliases` from `Tool.LegacyNames` via `resolveToolAlias`
**Decision**: Store current, non-deprecated command aliases (`xk` for `hexokit`) in a dedicated `Tool.Aliases []string` field distinct from `Tool.LegacyNames []string` (`rk`, `run-kit`), resolved through one `resolveToolAlias(name) (canonical string, isLegacy bool, ok bool)` helper.
**Why**: `xk` is HexoKit's primary short alias, not a deprecated name — printing `note: xk is now hexokit` on `shll update xk` would contradict HexoKit's own docs. Keeping `Aliases` separate from `LegacyNames` lets target resolution suppress the rename notice for `xk` while preserving `note: rk is now hexokit` / `note: run-kit is now hexokit` and keeping PATH probing and skill-description generation uniform across all names.
**Rejected**: Adding `xk` to `legacyAliases` (falsely prints a deprecation notice); open-coding an `if name == "xk"` check per command (duplication and drift across `tools.go`, `skill.go`, `changelog.go`).
*Introduced by*: 261219-1mxa-refresh-skills-xk-alias-uninstall-hint

#### Keep `shll setup agent` placement manual while documenting `gig skills dirs` for leaf tools
**Decision**: Keep `shll setup agent`'s two-tier placement (`~/.agents/skills` + `claude`-gated `~/.claude/skills`) hardcoded/manual in `shll`, and update `docs/site/standards/skill.md` to record both patterns: leaf tools (`hexokit`) consult `gig skills dirs`, while `shll` stays self-contained.
**Why**: `shll` is the suite manager that installs and updates `gig`; having `shll setup agent` shell out to `gig` introduces a circular runtime dependency between manager and managed tool. Documenting the boundary in the standard keeps the standard truthful without coupling `shll` to `gig`.
**Rejected**: Calling `gig skills dirs --json` from `shll setup agent` (manager↔managed dependency loop).
*Introduced by*: 261219-1mxa-refresh-skills-xk-alias-uninstall-hint

## Tasks

### Phase 1: Core Implementation

- [x] T001 Add `Tool.Aliases` (`[]string{"xk"}` on `hexokit`), `Tool.probeNames()`, and `resolveToolAlias` in `src/cmd/shll/tools.go`; wire into `resolveTargets` (`src/cmd/shll/tools.go`), `writeSkillBundle`/`writeSkillTopic` (`src/cmd/shll/skill.go`), `parseChangelogSpecs` (`src/cmd/shll/changelog.go`), `probeToolVersion` (`src/cmd/shll/version.go`), and `isDirectToolInstalled` (`src/cmd/shll/direct.go`); add/update unit tests in `src/cmd/shll/tools_test.go`, `skill_test.go`, `changelog_test.go`, `version_test.go`, and `update_test.go` <!-- R1 -->
- [x] T002 Refresh `agentSkillDescription()` and `agentSkillContent` in `src/cmd/shll/agent_setup.go` and `Roster` `ProactiveHint`/`Description` in `src/cmd/shll/tools.go` (`hexokit/xk/rk/run-kit`, `xk code exec`, `gui`/`context`/`cron`/`restore` triggers under ≤ 1024 bytes, `shll skill <tool> topics`, updated `rk-desktop`/`tu` descriptions); update tests in `src/cmd/shll/agent_setup_test.go` and `src/cmd/shll/tools_test.go` <!-- R2 -->
- [x] T003 [P] Add `agentUnwireHint` constant and emit it in `printRemovalPlan` in `src/cmd/shll/uninstall.go` when `shll` or `hexokit` is targeted; add unit tests in `src/cmd/shll/uninstall_test.go` <!-- R3 -->
- [x] T004 [P] Refresh `docs/site/skill.md` for the Brew-free direct GitHub Release architecture (≤ 200 lines) and update `docs/site/standards/skill.md` § `Placement directories` (`gig skills dirs` for leaf tools, manual self-contained placement for `shll`, OpenCode `.opencode/skills/` vs. `.opencode/commands/`) <!-- R4, R5 -->

### Phase 2: Sync & Verification

- [x] T005 Run `./scripts/sync-standards.sh` to sync `src/cmd/shll/skill/skill.md` and `src/cmd/shll/standards/skill.md`, then run `go test ./...` under `src/` to verify all drift-guard, budget, alias, skill, and uninstall tests pass <!-- R1, R2, R3, R4, R5 -->

## Acceptance

### Functional Completeness

- [x] A-001 R1: `Tool.Aliases` carries `[]string{"xk"}` on `hexokit`, `resolveToolAlias` resolves `xk` with `isLegacy=false` and `rk`/`run-kit` with `isLegacy=true`, and `resolveTargets`, `skill.go`, `changelog.go`, `version.go`, and `direct.go` all consume the shared helpers
- [x] A-002 R2: `agentSkillDescription()` renders `tmux sessions (hexokit/xk/rk/run-kit)`, uses `xk code exec`, carries all existing + new (`gui`, `context`, `cron`, `restore`) triggers in a single `: `-free line ≤ 1024 UTF-8 bytes, and `agentSkillContent` body teaches `shll skill <tool> topics` and points at the `code`, `gui`, `context`, `cron`, `restore`, and `tutorial` topics
- [x] A-003 R3: `shll uninstall` prints `agentUnwireHint` (`Before removal, run 'shll setup agent --uninstall' if you want to remove agent skills and hooks.`) in `printRemovalPlan` whenever `shll` or `hexokit` is targeted
- [x] A-004 R4: `docs/site/skill.md` accurately documents the Brew-free direct GitHub Release behavior (`install`, `update`, `uninstall`, `setup shell`, Composition patterns, Gotchas), is ≤ 200 lines, and matches `src/cmd/shll/skill/skill.md` byte-for-byte
- [x] A-005 R5: `docs/site/standards/skill.md` § `Placement directories` documents `gig skills dirs` for leaf tools (`hexokit`), manual self-contained placement for `shll`, and OpenCode's `.opencode/skills/` vs. `.opencode/commands/` distinction, and matches `src/cmd/shll/standards/skill.md` byte-for-byte

### Behavioral Correctness

- [x] A-006 R1: `shll update xk`, `shll skill xk`, `shll skill xk <topic>`, and `shll changelog xk` resolve to `hexokit` with zero `note: xk is now hexokit` output, while `rk` and `run-kit` preserve their existing legacy notice behavior
- [x] A-007 R2: `Roster` descriptions for `hexokit`, `rk-desktop`, and `tu` reflect `xk`, macOS + Linux graphical desktop support, and broadened AI coding CLI tracking respectively

### Scenario Coverage

- [x] A-008 R1: Unit tests exercise `xk` resolution across `resolveTargets`, `writeSkillBundle`, `writeSkillTopic`, `parseChangelogSpecs`, and `probeToolVersion`
- [x] A-009 R2: Unit tests in `agent_setup_test.go` pin the ≤ 1024-byte cap, single-line `: `-free invariant, `hexokit/xk/rk/run-kit` clause, `xk code exec`, and all proactive/routing fragments (`gui`, `context`, `cron`, `restore`, `tutorial`, proxy, shadowing, hosted-artifact) plus body pointers
- [x] A-010 R3: Unit tests in `uninstall_test.go` verify `agentUnwireHint` appears when `shll` or `hexokit` is in the removal plan and is omitted when neither is present

### Edge Cases & Error Handling

- [x] A-011 R1: `validTargets()` and unknown-target error diagnostics continue to list canonical tool names only (do not advertise `xk`, `rk`, or `run-kit`), and `shll update xk hexokit` deduplicates cleanly to a single `hexokit` target with no alias notice

### Code Quality

- [x] A-012 Pattern consistency: New helpers and constants (`resolveToolAlias`, `probeNames`, `agentUnwireHint`) follow existing naming, comment, and named-constant conventions (no magic strings)
- [x] A-013 No unnecessary duplication: Alias resolution and binary name listing are centralized on `tools.go` helpers reused by `skill.go`, `changelog.go`, `version.go`, `direct.go`, and `agent_setup.go`
- [x] A-014 Full test suite passes: `cd src && go test ./...` exits 0 with zero failures

## Notes

- Check items as you review: `- [x]`
- All acceptance items must pass before `/fab-continue` (hydrate)
- If an item is not applicable, mark checked and prefix with **N/A**: `- [x] A-NNN **N/A**: {reason}`

## Deletion Candidates

- None — this change adds new functionality without making existing code redundant

## Assumptions

| # | Grade | Decision | Rationale | Scores |
|---|-------|----------|-----------|--------|
| 1 | Certain | Emit `agentUnwireHint` when either `shll` or `hexokit` is in `printRemovalPlan`, right after `shellUnwireHint` | `shll setup agent` places `shll-toolkit` (owned by `shll`) and delegates hooks to `hexokit`, so either target warrants the cleanup hint; mirrors `hexokitDaemonStopHint` / `shellUnwireHint` gating | S:85 R:95 A:95 D:90 |
| 2 | Confident | Include `Tool.Aliases` before `Tool.LegacyNames` in `Tool.probeNames()` and `agentSkillDescription()` | Canonical `Name` first, current short `Aliases` (`xk`) next, then `LegacyNames` (`rk`, `run-kit`) reflects current precedence uniformly | S:80 R:95 A:95 D:90 |

2 assumptions (1 certain, 1 confident, 0 tentative).
