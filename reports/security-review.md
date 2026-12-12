# Security review: bind and cast parity

## Scope

Reviewed repository skill discovery, explicit binding, and installation while
implementing the compound CLI `bind` operation.

## Finding: symlinked hook markers

**Severity:** Medium

Hook discovery, `selectedPaths`, and `validateInstallSource` could follow a
`HOOK.md` symlink, letting a repository present an external regular file as a
hook manifest. This crossed the expected repository boundary.

## Resolution

- Hook markers must be regular, non-symlink files (`resourceMarker` uses
  `os.Lstat` for hooks). Hook path components are validated the same way.
- Repository hook discovery skips an invalid hook marker with a reported
  diagnostic (`skipped hook <path>: ...`). It does not abort the repository
  walk, so good skills and hooks are still discovered. `grimoire bind` prints
  the diagnostics and `BindLibrary` returns them as warnings.
- Regression tests cover a symlinked `HOOK.md` mixed with good skills and
  hooks, and a symlinked hook path.

## Note: symlinked skill manifests (legacy behavior retained)

`SKILL.md` symlinks are **not** rejected. `resourceMarker` follows them with
`os.Stat`, and skills keep the released behavior: a symlinked `SKILL.md` is
discovered, bound, and installed
(`TestSymlinkedSkillManifestRetainsLegacyCompatibility`). Treat the target of a
symlinked skill manifest as repository-controlled content; an earlier version
of this report incorrectly claimed such manifests were rejected.

The source directory itself may still be reached through a repository path as
allowed by the existing contract.

## Residual risks

- **Low–medium: source path TOCTOU.** Repository source directories and parent
  components can still change concurrently between validation and link
  creation. Fully eliminating this would require descriptor-relative traversal
  and platform-specific handling.
- **Low: separate bind and install transactions.** The catalog update commits
  before installation. A crash, blocked destination, or concurrent operation
  can therefore leave a valid binding only partially installed. The CLI reports
  this state and supports an idempotent `grimoire bind` retry.
- **Low: trusted familiar-home parents.** Destination parent components are
  assumed not to be controlled by a hostile actor. Existing destination files,
  directories, and foreign symlinks are still preserved rather than replaced.

No shell-injection path was found: Git commands use argument vectors and skill
selectors are not evaluated by a shell.
