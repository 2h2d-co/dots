# Changelog

All notable changes to `dots` will be documented in this file.

This project follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) style sections and semantic versioning.

## Unreleased

## [0.0.16] - 2027-01-02

### Fixed

- `dots forget` no longer drops the records of other paths that match only as a pattern. Forgetting
  `.config/a_b` also dropped files under `.config/axb`, and forgetting `.config/Foo` also dropped
  files under `.config/foo`. `_`, `%`, and letter case in a path are now matched literally.

## [0.0.15] - 2026-12-29

### Added

- Track symlinks living in `$HOME` as first-class symlink entries while continuing to copy regular
  files. Tracked symlinks are stored as symlinks in the profile repository preserving their exact
  raw target string, cataloged via new repo and state SQLite migrations (`kind` and `link_target`),
  diffed with git mode `120000` (including target changes and regular-file/symlink transitions),
  backed up safely on `--force`, and never dereferenced or walked as directories. Secret scanning
  scans symlink target strings without reading symlink target files. Sockets, devices, and FIFOs
  remain rejected.

## [0.0.14] - 2026-12-27

### Changed

- Scan for secrets with Betterleaks 2.0.3. Its default rules find more kinds of credentials, and files
  with a binary format are scanned too. `dots` never contacts credential providers.

## [0.0.13] - 2026-12-10

### Security

- Built with Go 1.27.5, which fixes CVE-2026-97044, CVE-2026-97047, CVE-2026-97048,
  CVE-2026-97049, CVE-2026-97050, and CVE-2026-97053 in `net/http`, `net/http/httputil`,
  `mime/multipart`, and `encoding/json`. `dots` imports `net/http`, `mime/multipart`, and
  `encoding/json`.

## [0.0.12] - 2026-12-09

### Fixed

- Compare only the executable bit when checking profile repository files against the profile
  database, preventing false `profile file changed` drift after cloning onto hosts with different
  umasks or checking out files recorded with non-default modes such as `0600`. Exact recorded modes
  in the profile database remain authoritative when applying to and checking `$HOME`.

## [0.0.11] - 2026-11-30

### Security

- Built with Go 1.27.4, which fixes CVE-2026-97033 to CVE-2026-97043 and CVE-2026-97054 in the Go
  toolchain and standard library. govulncheck reports GO-2026-6859 (CVE-2026-97054), an HTTP/1
  server crash in `net/http`, as reachable. `dots` runs no HTTP server, so it was not exposed.
- Updated `golang.org/x/crypto` to v0.59.0, which resolves GO-2026-5932 in its unmaintained
  `openpgp` package. `dots` never imported that package.

## [0.0.10] - 2026-11-08

### Security

- Updated `github.com/klauspost/compress` to v1.20.3. Earlier versions panic on zstd frames with
  two blocks (GO-2026-6865, CVE-2026-116591). The secret scan decodes zstd archives in tracked
  files, so a crafted file could make `dots` panic.
- Updated `golang.org/x/net` to v0.62.0 for its HTTP/2 and HTML parser advisories. `dots` does not
  call the affected packages.

## [0.0.9] - 2026-10-26

### Changed

- `dots status`, `dots sync --dry-run`, and `dots apply` now list tracked files edited only in `$HOME`
  since the last apply under `Home changes` as `changed in home since last apply`. They no longer
  appear under `Conflicts` as `destination changed since last apply`. A plain `dots sync` copies
  them, as before, and a plain `dots apply` still refuses to overwrite them; its message now
  suggests `dots sync`.
- The status line reads `Status: changes pending` when a plain apply or sync can resolve the drift.
  `Status: changes require attention` now means profile drift, a conflict, or a tracked root that
  is not a directory needs a decision.

## [0.0.8] - 2026-10-25

### Security

- Updated `github.com/andybalholm/brotli` to v1.2.7. Earlier versions have the Go port of the
  Brotli decoder bug behind CVE-2026-111497. The secret scan can decode a crafted Brotli stream while
  it identifies the compression of a tracked `.tar` file, and that stream could make `dots` panic.

## [0.0.7] - 2026-10-21

### Added

- Added a local signed release command that authorizes the exact reproducible Go release manifest.

### Changed

- Built release binaries with Go 1.27.3. macOS binaries require macOS 13 Ventura or later.

### Fixed

- Preserve npmrc credential scrubbing with Betterleaks' split generic password rule.

### Security

- Updated `golang.org/x/crypto` to v0.56.0 to fix SSH client denial-of-service vulnerabilities
  GO-2026-6354 and GO-2026-6355 reachable when checking the remote for changes to pull.
- Split release construction from credentialed GitHub publication and independently revalidate transferred artifacts.
- Restricted release archives to an exact file manifest with normalized metadata, pinned tools, checksums, and GitHub attestations.
- Built with Go 1.27.3 to fix Go standard library vulnerabilities GO-2026-6603, GO-2026-6605,
  GO-2026-6607, GO-2026-6608, GO-2026-6610, GO-2026-6611, GO-2026-6613, GO-2026-6617, and
  GO-2026-6809, which govulncheck reports as reachable. GO-2026-6809 (CVE-2026-111943) makes
  certificate verification reject chains through the compromised eMudhra intermediate CA
  certificates.

## [0.0.6] - 2026-08-01

### Changed

- Replaced the embedded Gitleaks scanner with Betterleaks for home-to-repository secret detection and scrubbing.

## [0.0.5] - 2026-07-08

### Added

- Added optional `PATH` scopes to `dots apply`, `dots sync`, and `dots diff` so individual tracked files and tracked-root subtrees can be handled without unrelated profile drift or conflicts blocking the command.

### Changed

- Changed clean `dots status` output to show checked-area and tracked-count summaries instead of a redundant clean line.
- Clarified repo-drift refusal text to explain that `dots reindex` accepts current profile repo files as tracked state.

## [0.0.4] - 2026-07-06

### Fixed

- Omit git-ignored untracked profile files from `dots status` repo drift reports.

## [0.0.3] - 2026-07-06

### Added

- Added `dots diff` to print git-style unified patches for apply-direction changes, with `--sync` to preview the home-to-repo sync flow.
- Added `dots sync` to copy destination-side changes and new files under tracked roots back into the active profile, with `--dry-run` previews and `--force` repo backups for explicit destination-wins conflicts.
- Added optional `dots diff` pager support through `DOTS_PAGER`, the `pager` config key, and `--no-pager`.

### Changed

- Changed `dots add` to record applied state for added files so immediate status checks stay clean and later home edits are classified accurately.
- Split destination conflict reporting between destination-only changes and true destination/profile divergence.
- Changed force backups to use origin-segmented `YYYYMMDD.IDX/{home,repo}/{ENTRY}/payload` sets so destination and repo backups are distinguishable.

### Security

- Added Gitleaks-based secret scanning before files are copied from `$HOME` into a profile repo.
- Added npm auth token scrubbing so detected tokens are not stored in the repo.

## [0.0.2] - 2026-07-05

### Added

- Added `dots add --dry-run` to preview files and directory roots without copying files or updating the profile database.
- Added tracked directory roots so directory adds report future new destination files in status, including support for nested tracked roots.

### Changed

- Changed config from single `repo`/`profile` keys to `default_profile` plus a `[profiles]` table so one config can manage multiple profile/repo pairs. Migrate from:

  ```toml
  repo = "~/dotfiles"
  profile = "personal"
  ```

  to:

  ```toml
  default_profile = "personal"

  [profiles]
  personal = "~/dotfiles"
  ```

- Changed `dots init` to add a new configured profile to an existing config, while refusing duplicate profile names and pre-existing profile repo/state databases.
- Changed `dots doctor` to check all configured profiles across configured repos unless a profile override is set.
- Changed `dots apply` to leave matching destination files untouched and only refresh applied-state records for those paths.
- Changed repo and state database setup to use embedded `pressly/goose` SQLite migrations and reject databases with mismatched profile metadata.
- Changed the release workflow to attest `checksums.txt` alongside release archives.

### Security

- Refuse `dots add` paths from any configured dots repo, reject nested configured repos, and reject initializing a repo path already tracked as home content by another configured profile.

## [0.0.1] - 2026-06-22

### Added

- Added the initial `dots` CLI with `init`, `add`, `apply`, `status`, `doctor`, `list`, `reindex`, `forget`, completion generation, manpage generation, and version output.
- Added copy-only profile management with top-level profile directories in the configured repo.
- Added per-profile SQLite repo catalogs with tracked paths, file modes, sizes, and SHA-256 sums.
- Added per-profile applied-state databases under `${XDG_STATE_HOME:-$HOME/.local/state}/dots/{profile}.db`.
- Added config loading from `$XDG_CONFIG_HOME/dots/config.toml`, falling back to `~/.config/dots/config.toml`.
- Added `DOTS_CONFIG`/`--config` and `DOTS_PROFILE`/`--profile` overrides.
- Added `.dotsignore` support for `dots add`; the top-level ignore file in an added directory filters nested paths and is itself tracked.
- Added full apply preflight checks, dry-run planning, conflict detection, and `--force` backups before overwrite.
- Added status and doctor reports for repo drift, pending changes, destination conflicts, and stale applied state.
- Added read-only git upstream freshness checks before `dots reindex` rewrites the repo catalog.
- Added generated manpages and shell completion support.

### Security

- Added safety checks for refusing symlinks, unsupported file types, paths outside `$HOME`, and paths inside the configured dots repo.
