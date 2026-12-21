# Plugin skill link name per familiar (SG1-1728)

Research/decision only. No code changed. All facts below were checked **in the docs only** (fetched 2026-12-21). Nothing was tested by hand: `claude` 2.1.353 is installed, but a run needs auth and a model call, so the throwaway-config test was not done. OpenCode and Codex are not installed.

## Decision

Link name form for every familiar and every OS: **`<plugin>-<skill>`** (e.g. `acme-review`), so the installed path is `<home>/skills/acme-review`.

- It matches `^[a-z0-9]+(-[a-z0-9]+)*$` (Agent Skills spec), has no `:`, and works on Windows.
- `SKILL.md` `name` (`review`) does **not** need to change and Grimoire keeps the symlink. No familiar is documented to reject a `name` that differs from the folder (see table). A later ticket does not need a copy or wrapper.
- Caveat: the Agent Skills spec says `name` must equal the directory; this was not checked against a strict validator. If a familiar later warns, the fallback is a generated copy with a rewritten `name`.
- Familiars that cannot show a namespace: `opencode`, `codex`, `global`. Claude Code can show one only for plugin-loaded skills, not user skills. All use `<plugin>-<skill>`.
- Use one form on all OSes. No per-OS difference.

## Table

| familiar | link name form | SKILL.md `name` must change? | source |
|---|---|---|---|
| claude | `acme-review` | No. Folder name also invokes the skill; `name` sets the `/` menu name (`review`), so the shown name stays `review` unless `name` is set to `acme-review`. | docs only: https://code.claude.com/docs/en/skills |
| opencode | `acme-review` | No. ID comes from the path; `name` is a display label; match is a recommendation, not enforced. | docs only: https://opencode.ai/docs/skills |
| codex | `acme-review` | No documented requirement; docs defer to the spec. Symlinked skill folders are followed. Same-name skills are not merged. | docs only: https://learn.chatgpt.com/docs/build-skills (was developers.openai.com/codex/skills) |
| global | `acme-review` | Same as the reading agents (`~/.agents/skills`). | docs only: same pages |

## Answers

1. **Claude Code.** Docs say the directory name also invokes the skill and `name` sets the `/` menu command, defaulting to the directory. The directory need not match `name`. Folder `acme-review` with `name: acme:review`: docs do not forbid `:`; the listed forbidden characters are zero-width/control/private-use/bidi characters, odd blanks, `<` and `>`. The plugin loader adds `plugin:` itself (`/plugin:skill`); since v2.1.246 it does not double it if `name` already starts with the prefix. A folder named `acme:review` was not tested; it would not be portable to Windows anyway. (docs only)
2. **OpenCode / Codex.** OpenCode: skill ID is the path; `name` is a label; the pattern, the 1-64 limit and the directory match are recommended, not enforced ("V2 does not enforce"). `:` is therefore likely tolerated but outside the recommended pattern. Codex docs do not state name rules or mismatch behavior (they point to agentskills.io); the Codex source was not read. (docs only)
3. **Windows.** `:` is a reserved character in NTFS names (https://learn.microsoft.com/windows/win32/fileio/naming-a-file, not re-fetched). `<plugin>-<skill>` works on linux, darwin and windows. Do not use `acme:review` as a folder name on any OS. Do not vary by OS.
4. **global** (`~/.agents/skills`). Read by Codex (user scope) and by OpenCode (global compatibility). Claude Code docs list only `~/.claude/skills` for personal skills, so it was not shown to read `~/.agents`. The same `<plugin>-<skill>` rule applies. (docs only)
