# grimoire

![Grimoire logo](assets/logo.png)

Grimoire finds agent skills and hook folders in Git repositories, keeps the
ones you choose in one catalog, and links them into familiar-specific storage
for Claude Code, OpenCode, Codex, or the shared global location.

A skill is any folder that contains a `SKILL.md` (a symlinked `SKILL.md` is
still followed, as in earlier releases). The source folders stay in
their repositories. A hook is a folder below the repository's top-level
`hooks/` directory containing a regular, non-symlink `HOOK.md`; nested groups
below `hooks/` are supported. A hook folder with a symlinked or non-regular
`HOOK.md` is skipped with a diagnostic; other skills and hooks are still found.
Grimoire only manages selections and symlinks.

`HOOK.md` and each familiar's `hooks/` folder are **Grimoire storage
conventions**, not a portable agent hook standard. Beyond requiring a regular
`HOOK.md` marker and checking the optional frontmatter below, Grimoire does not
validate hook contents or compatibility or execute hooks. Only the `claude`
familiar can activate a hook (see the table). If you separately activate a
linked hook through an agent or another tool, that hook can execute arbitrary
code with that tool's permissions. Review hook source before activating it.

### Hook activation by familiar

Checked against the current agent documentation (December 2026). Only Claude
Code reads hooks from a place Grimoire can register. For every other familiar,
`cast hook:NAME` creates a link and nothing more.

| Familiar | Hook location | Status | Why |
| --- | --- | --- | --- |
| `claude` | `~/.claude/hooks`, registered in `~/.claude/settings.json` | **activated** | `cast` asks first, then writes one `hooks.<Event>[]` group. |
| `global` (default) | `~/.agents/hooks` | **storage only** | No agent reads this folder. Never activated. |
| `opencode` | `~/.config/opencode/hooks` | **storage only** | OpenCode loads JS/TS [plugins](https://opencode.ai/docs/plugins) from `plugins/`, not command hooks from a `hooks/` folder. |
| `codex` | `~/.codex/hooks` | **storage only** | Codex reads [`hooks.json` or `[hooks]` in `config.toml`](https://developers.openai.com/codex/hooks) and requires trust review, not a `hooks/` folder. |

For a storage-only familiar, `grimoire toc`, `grimoire where` and
`grimoire cast` say "storage only", never call the hook installed or active, and
never edit any agent configuration. Move a link into an agent's real hook
configuration yourself if you want it to run.

### HOOK.md frontmatter

`HOOK.md` may begin with a `---` frontmatter block. All keys are optional until
you declare any activation key.

| Key | Meaning |
| --- | --- |
| `name` | Display name; should match the folder name. |
| `description` | One-line summary shown in the catalog and picker. |
| `event` | Agent event that triggers the hook, such as `PreToolUse`. Required once any activation key is set. |
| `matcher` | Optional filter for the event, such as `Bash\|Edit`. Grimoire does not interpret it. |
| `command` | Required with `event`. A path **relative to the hook folder**, optionally followed by arguments, such as `scripts/run.sh --strict`. Absolute paths, `~`, and paths that escape the folder are invalid. |
| `timeout` | Optional positive whole number of seconds. |
| `familiars` | Optional list of `global`, `claude`, `opencode`, `codex` (inline `[claude, codex]` or a block list). Omitted means every familiar. |

```yaml
---
name: guard
description: Block risky shell commands
event: PreToolUse
matcher: Bash
command: scripts/guard.sh
timeout: 30
familiars: [claude]
---
```

- **Command resolution.** The relative `command` is resolved to an absolute
  path under the hook's source folder when a hook is activated. Grimoire stores
  and displays the relative form; it never runs it.
- **Events.** Claude Code event names are checked against the current
  [hooks reference](https://code.claude.com/docs/en/hooks) (for example
  `SessionStart`, `PreToolUse`, `PostToolUse`, `Stop`, `SessionEnd`). An event
  a targeted familiar does not recognise produces a warning when binding, never
  a failure. Familiars without a verified event catalog are not checked.
- **Storage-only hooks.** A `HOOK.md` with no frontmatter, or only `name` and
  `description`, is stored and listed as "storage only".
- **Invalid frontmatter blocks binding.** A missing `event` or `command`, an
  absolute or escaping `command`, a bad `timeout`, an unknown familiar, a
  duplicate key, or an unclosed block makes `grimoire bind` refuse that hook
  with the reason. Fix the file and bind again.
- `grimoire toc` and the bind picker show each hook's event and command, or
  "storage only", or the invalid reason.
- **Claude activation.** With the `claude` familiar, `grimoire cast hook:NAME`
  shows the resolved command and asks for explicit confirmation before adding
  one `hooks.<Event>[]` group (`matcher`, `hooks[]` with `type: command`,
  `command`, `timeout`) to `settings.json` in the Claude home. In boring mode
  pass `--yes`; without it the cast changes nothing. `bind` and `volley` never
  edit `settings.json`. The first write saves `settings.json.grimoire-backup`;
  writes are atomic. Ownership is recorded in `ownership.json`.
  `grimoire banish` removes only a group that is still exactly what Grimoire
  wrote; an edited entry is kept, reported and released. `grimoire hone`
  repoints an owned entry when the hook folder moved. Grimoire never runs hooks.

Binding the first hook is a one-way state-format upgrade: `bindings.json` moves
to the version 2 envelope and remains version 2 even if every hook is later
unbound. Grimoire releases predating hook support, including v0.0.3, cannot read
that hook-bearing/upgraded state. Continue with a hook-aware release after the
upgrade (and back up `bindings.json` before downgrading manually).

```text
⠀⠀⠀⠀⣀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⣠⡾⠛⠛⠛⠛⠛⠛⠛⠛⠛⠻⠿⠿⠷⠶⠶⠶⠶⣶⡀⠀⠀⠀⠀⠀⠀
⢰⡿⠀⠀⠸⣷⠀⠀⠀⡀⠀⠀⠀⠀⠀⠀⠀⠀⢀⡀⠸⣧⠀⠀⠀⠀⠀⠀
⠸⣧⠀⠀⠀⢻⡆⠀⠀⢻⣦⡤⠀⠀⠀⠀⠀⣀⣾⡇⠀⢹⣇⠀⠀⠀⠀⠀
⠀⢿⡄⠀⠀⠈⣿⡀⠀⠀⠙⠿⣶⡤⠀⠀⢠⣾⠟⠁⠀⠀⢻⡆⠀⠀⠀⠀
⠀⠸⡇⠀⠀⠀⢹⣇⠀⠀⡀⠀⠀⠀⠀⠀⠀⠁⢀⠀⠀⡄⠈⢿⡄⠀⠀⠀
⠀⠀⢿⠀⠀⠀⠀⢿⡄⠀⢹⣷⣄⡀⣶⣦⡀⢀⣿⣆⣾⡇⠀⠘⣷⠀⠀⠀
⠀⠀⠘⡇⠀⠀⠀⠸⣷⠀⠀⢻⡿⣿⣿⣿⣿⣿⣿⣿⣿⡇⠀⠀⠸⣆⠀⠀
⠀⠀⠀⣿⡀⠀⠀⠀⢻⡆⠀⠀⠀⠈⢻⣿⠃⠙⢿⡏⠈⠇⠀⠀⠀⢹⡄⠀
⠀⠀⠀⢸⣇⠀⠀⠀⠈⠉⠀⠀⠀⠀⠀⠁⠀⠀⠈⠀⠀⠀⠀⠀⠀⠈⣿⡀
⠀⠀⠀⠀⣿⣀⣴⠾⠛⠛⠛⠛⠛⠛⠛⠛⠛⠛⠛⠿⠿⠿⠷⠶⠶⠶⠾⠷
⠀⠀⠀⠀⢸⡿⠁⣴⣾⣿⣿⣿⣿⣿⣷⣶⣶⣶⣶⣶⣶⣶⣶⣶⣶⠶⠂⠀
⠀⠀⠀⠀⠀⠁⢸⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣧⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠈⠉⠉⠉⠉⠉⠉⠉⠙⠛⠛⠛⠛⠛⠛⠛⠛⠛⠛⠀⠀⠀
```

## Install

```sh
go install github.com/wusher/grimoire@latest
```

Or build from this repository (Go 1.24 or later):

```sh
make build     # writes ./grimoire
make install   # installs into GOBIN
```

## How to use it

```mermaid
flowchart TD
    A["go install github.com/wusher/grimoire@latest"] --> C["cd into a Git repository<br/>with SKILL.md or hooks/**/HOOK.md"]
    C --> D["grimoire bind<br/>pick, bind, and install resources"]
    D --> J
    J --> E["grimoire toc<br/>review the catalog"]
    E --> F{next step}
    F --> G["grimoire cast RESOURCE<br/>link one skill or hook"]
    F --> H["grimoire volley<br/>link every resource"]
    G --> J
    H --> J
    J["resource linked into<br/>the familiar's kind-specific home"]
    J --> K["grimoire banish RESOURCE<br/>remove the links"]
    J --> L["grimoire hone<br/>repair broken links"]
    J --> M["grimoire effigy RESOURCE<br/>pack a zip"]
    E -.-> N["grimoire unbind<br/>pick bound resources to forget"]
    E -.-> O["grimoire index --refresh<br/>safely pull every bound repository"]
```

Quick start:

```sh
cd ~/code/my-repo            # a Git repository with SKILL.md or hooks/**/HOOK.md
grimoire bind                # choose, bind, and install resources
grimoire toc                 # browse the catalog
grimoire cast some-skill     # link one skill into your agent
```

Rich output is the default. To use short, plain output for scripts or quiet
terminals, enable boring mode:

```sh
grimoire config boring true
```

Boring mode has no color, icons, art, animation, decorative pages, or
full-screen views. Commands that usually open a picker require a resource name,
path, or qualified selector. Use `grimoire index --refresh` to refresh without
a question. Run
`grimoire config boring false` to restore rich output.

The selection is stored in `~/.config/grimoire/bindings.json`, so every other
command works from any directory. Run `bind` again in the same repository to add
and install more resources, or name a bound resource to retry its installation.
Run `unbind` from any directory to choose resources to remove. Run `index`
to list every bound repository. In a terminal, it then asks if you want to
refresh them. Use `--refresh` to update them without the question.

## Commands

### `grimoire help`

Shows the help page. `-h` and `--help` are aliases.

```text
$ grimoire --help

╓───────────────────────────────────── ❦ ──────────────────────────────────────┐
║                                                                              │
║                               G R I M O I R E                                │
║                    ✦ keeps agent resources in one book ✦                     │
║                                                                              │
║             ──────────────────────── ✦ ────────────────────────              │
║                                                                              │
║                         ⠀⠀⠀⠀⣀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀                         │
║                         ⠀⣠⡾⠛⠛⠛⠛⠛⠛⠛⠛⠛⠻⠿⠿⠷⠶⠶⠶⠶⣶⡀⠀⠀⠀⠀⠀⠀                         │
║                         ⢰⡿⠀⠀⠸⣷⠀⠀⠀⡀⠀⠀⠀⠀⠀⠀⠀⠀⢀⡀⠸⣧⠀⠀⠀⠀⠀⠀                         │
║                         ⠸⣧⠀⠀⠀⢻⡆⠀⠀⢻⣦⡤⠀⠀⠀⠀⠀⣀⣾⡇⠀⢹⣇⠀⠀⠀⠀⠀                         │
║                         ⠀⢿⡄⠀⠀⠈⣿⡀⠀⠀⠙⠿⣶⡤⠀⠀⢠⣾⠟⠁⠀⠀⢻⡆⠀⠀⠀⠀                         │
║                         ⠀⠸⡇⠀⠀⠀⢹⣇⠀⠀⡀⠀⠀⠀⠀⠀⠀⠁⢀⠀⠀⡄⠈⢿⡄⠀⠀⠀                         │
║                         ⠀⠀⢿⠀⠀⠀⠀⢿⡄⠀⢹⣷⣄⡀⣶⣦⡀⢀⣿⣆⣾⡇⠀⠘⣷⠀⠀⠀                         │
║                         ⠀⠀⠘⡇⠀⠀⠀⠸⣷⠀⠀⢻⡿⣿⣿⣿⣿⣿⣿⣿⣿⡇⠀⠀⠸⣆⠀⠀                         │
║                         ⠀⠀⠀⣿⡀⠀⠀⠀⢻⡆⠀⠀⠀⠈⢻⣿⠃⠙⢿⡏⠈⠇⠀⠀⠀⢹⡄⠀                         │
║                         ⠀⠀⠀⢸⣇⠀⠀⠀⠈⠉⠀⠀⠀⠀⠀⠁⠀⠀⠈⠀⠀⠀⠀⠀⠀⠈⣿⡀                         │
║                         ⠀⠀⠀⠀⣿⣀⣴⠾⠛⠛⠛⠛⠛⠛⠛⠛⠛⠛⠛⠿⠿⠿⠷⠶⠶⠶⠾⠷                         │
║                         ⠀⠀⠀⠀⢸⡿⠁⣴⣾⣿⣿⣿⣿⣿⣷⣶⣶⣶⣶⣶⣶⣶⣶⣶⣶⠶⠂⠀                         │
║                         ⠀⠀⠀⠀⠀⠁⢸⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣧⠀⠀⠀                         │
║                         ⠀⠀⠀⠀⠀⠀⠈⠉⠉⠉⠉⠉⠉⠉⠙⠛⠛⠛⠛⠛⠛⠛⠛⠛⠛⠀⠀⠀                         │
║                                                                              │
║   H O W   T O   S A Y   I T ──────────────────────────────────────────────   │
║                                                                              │
║                        grimoire <command> [arguments]                        │
║                                                                              │
║   T H E   B O O K ────────────────────────────────────────────────────────   │
║                                                                              │
║      toc | list | ls       Opens the searchable catalog.                     │
║                                                                              │
║   T H E   S P E L L S ────────────────────────────────────────────────────   │
║                                                                              │
║      cast [RESOURCE]       Links one bound skill or hook. Without a          │
║                            selector, opens the tree.                         │
║      banish [RESOURCE]     Removes one linked resource. Without a selector,  │
║                            opens the tree.                                   │
║      volley                Links every skill and hook in the book.           │
║      effigy [RESOURCE]     Zips one bound skill or hook. Without a           │
║                            selector, opens a picker.                         │
║                                                                              │
║   T H E   B I N D I N G ──────────────────────────────────────────────────   │
║                                                                              │
║      bind [SELECTOR...]    Adds and installs skills and hooks from this Git  │
║                            repository. Alias: bond.                          │
║      unbind [SELECTOR...]  Forgets bound skills. Hook selectors work too.    │
║                            Without selectors, opens the tree. Alias:         │
║                            unbond.                                           │
║      --replace-legacy-root                                                   │
║          Approves replacement of an old catalog-root link.                   │
║      index                 Lists bound repositories and every familiar       │
║                            home.                                             │
║        --refresh           Refreshes now and repairs managed links.          │
║      where [RESOURCE]      Prints paths for Grimoire, a familiar, or one     │
║                            resource. --source prints only its source.        │
║        --source            Prints only the source folder of RESOURCE.        │
║        familiar NAME       Prints both homes for one familiar.               │
║      familiar [NAME]       Chooses Global, Claude, OpenCode, or Codex.       │
║      config boring [true|false]                                              │
║          Turns minimal, non-interactive output on or off.                    │
║      hone                  Repairs the links you already installed.          │
║        --dry-run           Shows the report. Changes nothing.                │
║      help | -h | --help    Shows this page.                                  │
║                                                                              │
║   W O R T H   K N O W I N G ──────────────────────────────────────────────   │
║                                                                              │
║     ·  Bind finds SKILL.md recursively and HOOK.md only below the            │
║        top-level hooks/ folder.                                              │
║     ·  Use skill:NAME, hook:NAME or acme:NAME (plugin skill) when a bare     │
║        name or path is ambiguous.                                           │
║     ·  The old unbind [SKILL...] form remains valid; hooks use hook:NAME.    │
║     ·  Only Claude hooks can be activated (cast asks first). Global,         │
║        OpenCode and Codex hook links are storage only.                       │
║     ·  Refresh can change code used by separately activated hooks; review    │
║        updates before refreshing.                                            │
║     ·  Full-screen views redraw after a terminal resize.                     │
║     ·  Pass names or paths to skip pickers in scripts.                       │
║     ·  Global uses ~/.agents/skills and ~/.agents/hooks and is the           │
║        default familiar.                                                     │
║     ·  NO_COLOR=1 turns color off. GRIMOIRE_ICONS=0 turns icons off.         │
║                                                                              │
╙─────────────────────── grimoire toc  ·  grimoire cast ───────────────────────┘
```

### `grimoire bind [SELECTOR...]`

Adds and installs skills and hooks found in the current Git repository. Skills are found
recursively anywhere below the Git root; hooks are found recursively only below
its top-level `hooks/` container. Existing bindings remain. The picker includes
a `bind all` choice. Names or repository-relative paths bypass the picker;
explicit selection is idempotent, so naming an already-bound resource retries
installation. `bond` is an alias.

Bare names and paths remain valid when unique. A plugin skill can be selected
as `acme:NAME` or `skill:acme:NAME` (see [Plugins](#plugins)). Use `skill:NAME`, `hook:NAME`,
`skill:path/to/name`, or `hook:hooks/group/name` to resolve ambiguity. A skill
and hook may share a basename because their catalogs and install roots differ;
two selected resources of the same kind may not share a basename.

After it updates the binding, the command lists each catalog link it created,
its target, and the changed binding file. It then uses the same safe installation
behavior as `cast`, linking every selected resource into the current familiar's
kind-specific home. A blocked destination is reported and makes the command
fail; the successful binding remains so installation can be retried.

If an older Grimoire catalog-root symlink exists, the command leaves it unchanged.
Add `--replace-legacy-root` to approve its replacement with managed skill links.

```text
$ grimoire bind test-skill

╓───────────────────────────────────── ❦ ──────────────────────────────────────┐
║                                                                              │
║                                   B I N D                                    │
║                         ✦ the book takes your hand ✦                         │
║                                                                              │
║             ──────────────────────── ✦ ────────────────────────              │
║                                                                              │
║                 ⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢸⡀⠀⠀⠀⠀                  │
║                 ⠀⠀⢸⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢸⡇⠀⠀⠀⠀                  │
║                 ⠀⠀⢸⣄⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣸⣧⠀⠀⠀⠀                  │
║                 ⠀⠀⠘⣿⣦⡀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣠⣴⣾⣿⣿⠀⠀⠀⠀                  │
║                 ⠀⠀⠀⢻⣿⣿⣶⣤⣀⡀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣀⡀⣴⣿⣿⣿⣿⡿⠁⠀⠀⢰⠀                    │
║                 ⠀⠀⠀⠀⠻⣿⣿⣿⣿⣿⣦⣤⣀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣠⣾⣿⣷⣿⣿⣿⣿⣿⠁⠀⠀⠀⢨⣇                    │
║                 ⣰⠀⠀⠀⠀⠉⢿⣿⣿⣿⣿⣾⣿⣿⣷⣦⣄⡀⠀⠀⠀⠀⠀⠀⠀⢀⣴⣾⣿⣿⣿⣿⣿⣿⣿⣿⣇⠀⠀⠀⢀⣼⣿                  │
║                 ⢿⡄⠀⠀⠀⠀⠋⠉⠉⠙⠛⠿⠟⠻⠿⠿⠿⠿⠷⣤⣀⠀⠀⢀⠴⠟⠛⠛⠛⠋⠉⠁⠉⠁⠀⠀⠀⠀⠀⠀⣼⣿⣿                  │
║                 ⠘⣿⣶⣄⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠈⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⡀⢰⣄⣿⣿⣿⡇                  │
║                 ⠀⠹⣿⣿⣧⣀⣀⢀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢰⣶⣿⣿⣸⣿⣿⣿⡷⠀                  │
║                 ⠀⠀⠉⣿⣿⣿⣿⢸⣿⣦⣦⣄⡀⠀⢠⣶⢰⣦⣶⣰⣆⣶⣰⣦⣄⢰⣴⡄⣴⠀⠀⣦⣷⣿⣿⣿⣿⣯⣿⣿⣿⠁⠀                  │
║                 ⠀⠀⠀⠸⢿⣿⣿⣿⣿⣿⣿⣿⣷⠀⣼⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣾⣿⣿⣿⡇⢸⣿⣿⣿⣿⣿⣿⣿⣿⡟⠁⠀⠀                  │
║                 ⠀⠀⠀⠀⠀⠋⣿⣿⣿⣿⣿⣿⣿⡇⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⢸⣿⣿⣿⣿⣿⡿⣿⠿⠀⠀⠀⠀                  │
║                 ⠀⠀⠀⠀⠀⠀⠉⢿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣸⣿⣿⣿⣿⡿⠇⠇⠀⠀⠀⠀⠀                  │
║                 ⠀⠀⠀⠀⠀⠀⠀⠈⢿⢹⠘⣿⣿⣿⣿⣿⣿⣿⡟⣿⣿⣿⣿⣿⣿⡟⢹⣿⣿⣿⣿⣿⣿⠹⠛⠁⠀⠀⠀⠀⠀⠀⠀                  │
║                 ⠀⠀⠀⠀⠀⠀⠀⠀⠀⠈⠀⠀⠈⠟⠏⢿⢿⢿⢧⠘⣿⢿⣿⡟⠿⡇⠸⣿⠿⢻⡟⠛⠈⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀                  │
║                 ⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠈⠀⠀⠘⠀⠀⠈⠈⠁⠀⠃⠀⠀⠀⠀⠃⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀                  │
║                                                                              │
║                the chosen resources now answer from the book                 │
║                    their source stays in this repository                     │
║                    bind again here to add more resources                     │
║                                                                              │
╙────────────────────────── /tmp/opencode/test-repo ───────────────────────────┘

/tmp/opencode/test-repo 1 skill bound
test-skill installed
created link ~/.agents/skills/test-skill -> /tmp/opencode/test-repo/test-skill
1 installed · linked into ~/.agents/skills/
```

### `grimoire unbind [SELECTOR...]`

Removes selected skills or hooks from the catalog. Without arguments, it opens
a picker that contains every bound resource, so the command works from any
directory. Names
or repository-relative paths bypass the picker. Source folders and installed
agent links stay. `unbond` is an alias.

Use `--replace-legacy-root` to approve replacement of an older catalog-root
symlink during unbind.

```text
$ grimoire unbind
unbind which?
> [ ]   test-skill  A sample skill

arrows move  space marks  right opens  left closes  enter confirms  esc quits
```

### `grimoire update [RESOURCE|REPO] [--check]`

Pulls bound repositories the same safe way as `index --refresh` (fast-forward
only, dirty trees left alone, renames and link repairs kept) and reports the
commit range and count plus every changed bound skill and hook with its changed
files. Changed hooks print in red before the summary. With no argument it
updates every bound repository; a resource name or repository name/path updates
only that repository. `--check` fetches only and reports what would change,
leaving worktrees, links and bindings untouched. `index --refresh` remains.

When a pull adds `.claude-plugin/plugin.json` or changes its `name`, `update`
renames the owned installed links and the catalog link of the affected skills to
the new namespaced name (`renamed review to acme-review`) without a new cast.
`--check` shows `would rename review to acme-review`, reading the manifest from
the target revision. Unowned links and name clashes are reported as for `hone`.

After a pull (`update` or `index --refresh`) Grimoire also compares the old and
new trees against each repository's explicit selection. A skill or hook the pull
added that you have not bound prints as `new: NAME` (hooks as `new: hook:NAME`).
A bound one the pull deleted prints as `removed: NAME (still bound)`. Renames
that link repair follows are not reported. Boring mode prints a hint such as
`to bind: cd REPO && grimoire bind NAME` or `to unbind: grimoire unbind NAME`.
In a terminal outside boring mode, Grimoire offers a picker to bind the new
resources and one to unbind the removed ones; each question defaults to no.
Nothing is ever bound or unbound without your choice, and `--check` only
reports.

### `grimoire index [--refresh]`

Lists every bound repository and every familiar's `skills/` and `hooks/` homes.
For each familiar, it shows how many bound skills are installed, reports
blocked destinations, and lists verified skill links. Hooks are listed in two
separate groups: **active hooks** (registered in Claude's `settings.json`, with
event, matcher and command) and **linked hooks** (storage links only; never
called installed). It also reports
missing resources or broken catalog
links. In a terminal, `index` asks if you want to refresh. `--refresh` starts the
refresh without the question.

Refresh also repairs managed catalog and installed links. It follows a
Git-detected skill or hook path rename when its definition is unchanged apart
from its top-level name. Bind and healthy refreshes record the repository
identity. If that repository folder is later renamed in the same parent folder,
refresh updates the binding. The pull remains safe:

**Activated-hook warning:** refresh can fast-forward source code used by hooks
that you separately activated in an agent or another tool. That can change
executable behavior without another Grimoire review or activation step. Review
incoming repository changes before running `index --refresh` when activated
hooks point into that repository.

1. A missing folder, or a folder that is not a Git repository, fails without
   touching anything.
2. A dirty worktree is left completely alone.
3. A branch without an upstream is skipped.
4. The pull uses `--ff-only`, so a diverged branch fails instead of merging or
   rewriting. Local work is never overwritten.

```text
$ grimoire index

╓───────────────────────────────────── ❦ ──────────────────────────────────────┐
║                                                                              │
║                                  I N D E X                                   │
║                     ✦ repositories and familiar homes ✦                      │
║                                                                              │
║             ──────────────────────── ✦ ────────────────────────              │
║                                                                              │
║     I. /tmp/opencode/test-repo  · · · · · · · · · · · · · · · 1 skill bound  │
║                                                                              │
║   F A M I L I A R   H O M E S ────────────────────────────────────────────   │
║                                                                              │
║  Global · · · · · · · · · skills ~/.agents/skills  ·  hooks ~/.agents/hooks  │
║      1 of 1 bound skill installed                                            │
║      test-skill                                                              │
║          ~/.agents/skills/test-skill -> /tmp/opencode/test-repo/test-skill   │
║  Claude Code  · · · · · · skills ~/.claude/skills  ·  hooks ~/.claude/hooks  │
║      0 of 1 bound skill installed                                            │
║  OpenCo skills ~/.config/opencode/skills  ·  hooks ~/.config/opencode/hooks  │
║      0 of 1 bound skill installed                                            │
║  Codex  · · · · · · · · · · skills ~/.codex/skills  ·  hooks ~/.codex/hooks  │
║      0 of 1 bound skill installed                                            │
║                                                                              │
╙─────────────────────── 1 repositories  ·  4 familiars ───────────────────────┘

refresh repositories now? [y/N]

$ grimoire index --refresh
/tmp/opencode/clone already up to date

                  0 pulled  ·  1 current
```

### `grimoire where [RESOURCE]`

Prints locations. It works from any directory and changes nothing. In rich
mode the no-argument page has three sections: **Grimoire** (config, bindings and
catalog paths, plus `GRIMOIRE_HOME` and `GRIMOIRE_OUTPUT` when set), **Familiars** (each familiar's `skills/` and `hooks/` homes, with
any `GRIMOIRE_<FAMILIAR>_HOME` override shown on that familiar's entry) and
**Repositories** (bound repositories, or "none bound"). In boring mode, and for
a resource, it prints plain tab-separated `key=value` lines.

With nothing bound, `grimoire where` still exits 0 and shows an empty
Repositories section (boring mode prints no `repo=` lines).

With no argument it prints the Grimoire config, bindings and catalog skills and
hooks paths, any global `GRIMOIRE_HOME`, `GRIMOIRE_REPO` or `GRIMOIRE_OUTPUT`
overrides that are set (`env=NAME` and `value=` rows), each familiar's
`skills/` and `hooks/` homes with an `active=` marker, and each bound
repository path. A set `GRIMOIRE_<FAMILIAR>_HOME` appears on that familiar's own
line as `env=GRIMOIRE_CLAUDE_HOME=/x`, not as a global row. With a resource it prints the source folder, the
`SKILL.md` or `HOOK.md` path, the catalog link, and each familiar's installed
link or `not installed`. A plugin skill also gets a `namespace=acme` field after
`resource=` (in rich mode and in the toc detail view too); other resources have
no `namespace=` field. `grimoire where acme:review` selects a plugin skill.

```console
$ grimoire where
$ grimoire where alpha
$ grimoire where hook:guard
$ grimoire where --source alpha
$ grimoire where familiar claude
```

`--source` prints only the source folder, for use in scripts such as
`cd "$(grimoire where --source alpha)"`. `familiar NAME` prints both homes of
one familiar, including its `env=` override when set.

### `grimoire toc`

Opens a searchable catalog. Every space-separated search term must match at
least one token from the entry's name, plugin namespace (`acme`, `acme:review`), group, kind (`skill` or `hook`), or
description words, or from its displayed paths: the source folder and, when
installed, each link path. For hooks, the event, matcher and command lines are
searched too. A term matches a token when its letters appear in order within a
compact span (at most twice the term's length), or, for terms of four or more
characters, when it is one edit (a single-character typo) away from the whole
token. Sparse matches spread across a long token are not accepted. The command
prints the
catalog when piped. `list` and `ls` are aliases.

Hooks have their own final chapter. Each hook shows its event, matcher and
command, plus a state: **active** (registered in Claude's `settings.json`),
**linked** (storage link only) or **not cast**. Under `global`, `opencode` or
`codex`, a hook can never be active: the chapter reads "storage only" and each
hook carries an `activation` line (`activation=storage-only` in boring output).
Only skills are called *installed*. Source and link paths are shown as before.

```text
$ grimoire toc

╓───────────────────────────────────── ❦ ──────────────────────────────────────┐
║                                                                              │
║                               G R I M O I R E                                │
║                            ✦ table of contents ✦                             │
║                                                                              │
║             ──────────────────────── ✦ ────────────────────────              │
║                                                                              │
║     I. ❦ loose leaves                                      1 of 1 installed  │
║          ─────────────────────────────────────────────────────────────────   │
║          test-skill     · ✦  · ✦  · ✦  · ✦  · ✦  · ✦  · ✦  · ✦  · installed  │
║            A sample skill for the README screenshot.                         │
║                                                                              │
╙──────────────── 1 of 1 installed  ·  ❦  ·  familiar: global ─────────────────┘
```

### `grimoire familiar [NAME]`

Chooses resource homes: `global`, `claude`, `opencode`, or `codex`. The default
is `global`, which links into `~/.agents/skills` and `~/.agents/hooks`.

```text
$ grimoire familiar claude
the grimoire is bound to Claude Code
/tmp/opencode/claude-home/skills
```

### `grimoire config boring [true|false]`

Shows or changes the persistent output mode. `grimoire config` shows the
current value. `grimoire config boring` enables boring mode. The values
`true` and `false` are case-sensitive.

```text
$ grimoire config
boring=false
$ grimoire config boring true
boring=true
```

### Upstream status in `index` and `toc`

`grimoire index` and `grimoire toc` show each repository's cached upstream
state, for example `3 behind · fetched 2d ago`. The behind count comes from
the last fetch and the age from `FETCH_HEAD`, so neither command touches the
network by default. A repository with no upstream shows nothing; one never
fetched shows `never fetched`.

`grimoire config autofetch true` lets `index` and `toc` fetch a repository
whose last fetch is over a day old (at most once a day, 20 second limit, a
failure is ignored). It is off by default.

### `grimoire cast [RESOURCE]`

Links a bound skill or hook by name, repository path, or qualified selector.
Without one, opens a picker. With the `claude` familiar a hook that declares
`event` and `command` is activated after confirmation. Under `global`,
`opencode` and `codex` a hook link is storage only: cast reports
"linked (storage only; not activated ...)", never "installed", and changes no
agent configuration.

```text
$ grimoire cast test-skill
test-skill installed

                ⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
                ⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢠⡄⠀⠀⠀⣄⣼⣶⠖⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
                ⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠙⠋⣀⠴⠂⠀⠋⠻⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣀⠀
                ⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣦⡄⠀⣠⠖⠉⠀⠀⠀⠀⠀⠀⠀⠀⠀⠸⣇⣀⣀⣀⠀⠀⠻⠇
                ⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠈⠻⠣⠀⠙⢤⣀⡀⢀⣀⣤⠴⠶⠖⠛⠛⠋⠉⠉⠉⣉⣽⠷⠀⠀
                ⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠐⠶⢄⣴⡟⠋⠉⢛⠛⠒⠒⠒⠒⠚⠛⢋⠉⢉⣸⣦⠄⠀
                ⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠈⠳⠦⣤⣀⣸⣥⣤⣶⣖⣒⣋⣽⠿⠀⠀⠛⠉⠀⠀
                ⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠰⢏⣀⣠⢼⠇⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
                ⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣀⣤⡶⠛⠉⠉⠉⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
                ⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢀⣠⡶⠟⠉⠁⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
                ⠀⠀⠀⡠⠒⠒⠂⠤⢤⡀⠀⠀⠀⢀⣠⡴⠞⠋⠁⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
                ⠀⣠⠎⠀⠘⣄⣓⠶⡢⢤⣭⣷⠾⠋⠁⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
                ⠈⠀⠀⠀⠀⠈⣁⣀⣀⣹⠉⠁⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
                ⠀⠀⣀⠤⠖⠻⠿⠋⠀⠉⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀

                      ──────────── ✦ ────────────

                               test-skill
                              1 installed

             linked into /tmp/opencode/claude-home/skills/
```

### `grimoire banish [RESOURCE]`

Removes a resource's familiar links. Without one, opens a picker. Never touches the
source.

```text
$ grimoire banish test-skill
test-skill removed

                     ⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣀⠄⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
                     ⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣠⣾⡏⠀⠀⠀⠀⢀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
                     ⠀⠀⠀⠀⠀⠀⠀⠀⣶⡄⠀⢰⣿⣿⣧⠀⠀⠀⠀⣼⣧⠀⠀⢸⡄⠀⠀⠀⠀⠀
                     ⠀⠀⠀⠀⠀⠀⠀⠀⢸⣿⡄⠈⢿⣿⣿⣿⣶⣶⣿⣿⣿⠀⠀⢸⣿⠀⠀⠀⠀⠀
                     ⠀⠀⢀⠀⠀⣠⠀⠀⣸⣿⡇⠀⠀⢻⣿⣿⣿⣿⣿⣿⠏⠀⠀⣼⣿⡇⠀⣀⠀⠀
                     ⠀⢀⣿⠀⢰⣿⣄⣰⣿⣿⣇⠀⠀⠀⣿⣿⣿⣿⣿⣯⣀⣀⣴⣿⣿⡇⢀⣿⡆⠀
                     ⠀⣸⣿⡀⠸⣿⣿⣿⣿⠿⣿⢿⣿⣿⣿⣿⣿⣿⣿⣿⢿⣿⠿⣿⣿⣇⣼⣿⣧⠀
                     ⠀⣿⣿⣷⣄⢿⣿⣿⣿⠀⣿⠀⠉⠻⢿⣿⣿⠿⠛⠁⢸⣿⠀⣿⣿⣿⣿⣿⣿⠀
                     ⠀⢸⣿⣿⣿⣿⣿⣿⣿⠀⣿⠀⠀⠀⠀⣿⡇⠀⠀⠀⢸⣿⠀⣿⣿⣿⣿⣿⡟⠀
                     ⠀⠈⢿⣿⣿⣿⣿⣿⣿⠀⣿⠀⠀⠀⠀⣿⡇⠀⠀⠀⢸⣿⠀⣿⣿⣿⣿⣿⠇⠀
                     ⠀⠀⠀⠻⣿⣿⣿⣿⣿⠀⣿⠀⠀⠀⠀⣿⡇⠀⠀⠀⢸⣿⠀⣿⣿⣿⣿⠏⠀⠀
                     ⠀⠀⠀⠀⠈⠻⣿⣿⣿⠀⠿⣦⣄⠀⠀⣿⡇⠀⢀⣤⣾⠟⠀⣿⣿⡿⠃⠀⠀⠀
                     ⠀⠀⠀⠀⠀⠀⠈⠻⢿⣷⣦⣄⠙⠻⢶⣿⣧⠾⠛⢉⣠⣴⣾⠿⠋⠀⠀⠀⠀⠀
                     ⠀⠀⠀⠀⠀⠀⠀⠀⠀⠉⠛⠿⣿⣷⣦⣄⣠⣴⣾⡿⠟⠋⠁⠀⠀⠀⠀⠀⠀⠀
                     ⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠉⠙⠛⠛⠉⠁⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀

                      ──────────── ✦ ────────────

                               test-skill
                               1 removed

               cut from /tmp/opencode/claude-home/skills/
```

### `grimoire volley`

Links every bound skill and hook. Safe to run repeatedly. Rich interactive runs show
the fireworks animation even when every resource is already linked. The drawing
scales with the terminal and stays centered when it is resized; press any key to
skip it.

```text
$ grimoire volley
test-skill installed
installed 1, skipped 0, failed 0
```

### `grimoire effigy [RESOURCE]`

Writes `output/NAME.zip` for a skill and `output/hooks/NAME.zip` for a hook in
that resource's repository. The per-kind destinations prevent a same-name
skill and hook from overwriting one another. Hook folders use the same archive
rules as skills.

```text
$ grimoire effigy test-skill
packed test-skill to /tmp/opencode/output/test-skill.zip (401 B)
```

### `grimoire hone [--dry-run]`

Repairs moved or broken links in every known familiar `skills/` and `hooks/` home.

```text
$ grimoire hone
hone
nothing to repair
```

`hone` also moves links that an older Grimoire installed under the bare skill
name to the plugin namespaced name, in every familiar home where Grimoire owns
them, together with the catalog link and the ownership record. The same happens
when a plugin changes `name` in `plugin.json`:

```text
renamed review: to acme-review (~/.claude/skills/review)
```

`--dry-run` prints `would rename review: to acme-review` and changes nothing. A
link Grimoire does not own is left alone and reported as `skipped`; cast the skill
again to get the new name. If the new name is already used by a link Grimoire
does not own, it reports a `clash`, leaves both links alone and still renames
other skills.

## Resource layout

Skills may be nested at any depth below the repository root when you bind them:

```text
my-repo/skills/some-skill/SKILL.md
my-repo/tools/agents/review-code/SKILL.md
my-repo/hooks/preflight/HOOK.md
my-repo/hooks/git/pre-commit/HOOK.md
```

A skill inside a folder that has `.claude-plugin/plugin.json` gets
that plugin's `name` as its namespace (hooks are not namespaced). The search runs from the skill folder up
to the repository root, both included, and the nearest `plugin.json` wins. The
name must be 1 to 64 letters, digits, `-`, `_` or `.`. A plugin is rejected,
and gives no namespace and one warning, when:

- `plugin.json` is a symlink or not a regular file,
- `plugin.json` is bigger than 1 MiB or is not valid JSON,
- `plugin.json` has a missing or unsafe `name`, or
- the `.claude-plugin` folder is a symlink or not a real folder.

The `GRIMOIRE_REPO` catalog override is stricter for skills: it scans the
repository's `skills/` folder (or the repository root when there is none) to
only two levels, `skills/<skill>` or `skills/<group>/<skill>`. A `SKILL.md`
deeper than one group folder is not listed, and Grimoire warns that it "sits too
deep". Hooks under the top-level `hooks/` folder may still be nested at any depth.

The picker groups resources by repository path, but installation is flat within
each kind. A link name may be used only once per kind across all bound
repositories. The link name is the folder basename, except that a skill inside a
plugin (see `.claude-plugin/plugin.json`) is named `<plugin>-<skill>`, so two
plugins that both ship `review` install side by side. Hooks are never prefixed. A directory may contain both markers. `SKILL.md` and `HOOK.md` may start
with frontmatter:

```md
---
name: some-skill
description: Use when a particular job needs doing.
---
```

## Plugins

Skills inside a Claude plugin are shown and selected by a namespaced name,
`acme:review` (plugin `acme`, skill `review`).

- **Detection.** The namespace is the `name` field of the nearest
  `.claude-plugin/plugin.json` at or above the skill folder, up to the
  repository root (see [Resource layout](#resource-layout)).
- **Installed name.** Under every familiar (`claude`, `opencode`, `codex`,
  `global`) and in the catalog, on every OS, the link is named
  `<plugin>-<skill>`, for example `~/.claude/skills/acme-review`. An old
  owned bare-name link is renamed by `grimoire hone` or `grimoire update`;
  see [Installation rules](#installation-rules) for the upgrade note.
- **Selectors** for `cast`, `unbind`, `bind` and `where`: `review` (when only one
  skill has that name), `acme:review`, `skill:acme:review`, and
  `skill:<repo path>` as before. Hooks have no namespace. A plugin named
  `skill` or `hook` can only be selected as `skill:skill:NAME`.
- **Ambiguity.** When `review` exists in plugins `acme` and `beta`, the command
  fails with `review matches more than one resource; use acme:review or
  beta:review`.
- **Display.** `toc`, `index` and `where` show `acme:review`; `where` also prints
  `namespace=acme`. `toc` search finds a plugin skill by `acme`, `acme:review`
  or `acme review`.

## Installation rules

Casting creates one absolute symlink in the chosen familiar's per-kind home.
Catalog links use `$GRIMOIRE_HOME/skills/NAME` and
`$GRIMOIRE_HOME/hooks/NAME`; installed links use:

```text
~/.agents/skills/some-skill        -> /path/to/repository/.../some-skill
~/.claude/skills/some-skill         -> /path/to/repository/.../some-skill
~/.config/opencode/skills/some-skill -> /path/to/repository/.../some-skill
~/.codex/skills/some-skill          -> /path/to/repository/.../some-skill
~/.agents/hooks/some-hook           -> /path/to/repository/hooks/.../some-hook
~/.claude/hooks/some-hook           -> /path/to/repository/hooks/.../some-hook
~/.config/opencode/hooks/some-hook  -> /path/to/repository/hooks/.../some-hook
~/.codex/hooks/some-hook            -> /path/to/repository/hooks/.../some-hook
```

A skill `review` in plugin `acme` links as `acme-review` (for example
`~/.claude/skills/acme-review` and `$GRIMOIRE_HOME/skills/acme-review`) on every
familiar and OS; select it with `acme:review` or `skill:acme:review`. A plugin skill
already installed under its bare name (or an older plugin name) is renamed by
[`grimoire hone`](#grimoire-hone---dry-run) or `grimoire update` when Grimoire
owns the link (`renamed review: to acme-review`); preview with `hone --dry-run`
or `update --check`. Links Grimoire does not own are left alone and reported as
`skipped`: cast the skill again (`grimoire cast acme:review`) to get the new
name. An unowned link already at the new name is reported as a `clash`.

- A non-default familiar choice is stored in `~/.config/grimoire/familiar.json`.
  Changing it affects future commands only; old links stay in place.
- Output options are stored in `~/.config/grimoire/config.json`.
- Missing destination directories are created.
- A real directory, file, or foreign symlink holding a name blocks the cast.
  Nothing is overwritten.
- `banish` and `hone` touch only links that Grimoire owns.
- The links are the install state; there is no state database.

`XDG_CONFIG_HOME` controls the config root. `GRIMOIRE_HOME` overrides the
complete Grimoire config directory.

## Development

```sh
make setup   # download dependencies and install golangci-lint
make lint    # formatting and safe lint fixes
make test    # tests with the race detector
make build   # build ./grimoire
```

Run `make help` to see every target.
