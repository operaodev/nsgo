# Changelog fragments

Each pull request with a user-visible change adds a kebab-case file here (such as `keep-caret-after-paste.md`) instead of editing `CHANGELOG.md`, so concurrent branches never conflict. `CHANGELOG.md` has no `## [Unreleased]` section.

```markdown
### Fixed

- Keep the caret after a paste on Linux. (#12 by @alice)
```

## Rules

- Use only Keep a Changelog `###` headings: `Added`, `Changed`, `Deprecated`, `Removed`, `Fixed`, and `Security`. A fragment holds only those headings and single-line `- ` bullets.
- Write one short sentence per bullet (≤120 characters excluding trailing references), starting with a verb, with no semicolons, multiple sentences, or continuation lines. State only the user-visible outcome.
- End each bullet with its issue/PR numbers and contributor handles, such as `(#12 by @alice)` or `(#38, #40 by @bob, @carol)`.
- Prefix breaking changes with `Breaking:` under `### Changed` or `### Removed`, naming at most the replacement (for example, `- Breaking: Remove Chip in favor of Switch. (#34 by @alice)`). Put short migration diffs in `### Migrating from <version>` at release time rather than in fragments.
- Record a `//go:fix inline` rename or move under `### Deprecated` (such as `- Deprecate Bounds in favor of Frame. (#35 by @alice)`), and its removal next minor under `### Removed` with `Breaking:` ([renames and moves](../docs/architecture/api-stability.md#renames-and-moves)).
- Run `go run ./tools/changelog check` (also run by `go tool nsgo test ./tools/changelog`) to validate fragments.

## Releasing

Run `go run ./tools/changelog release X.Y.Z` on a `chore/release-X.Y.Z` branch from an up-to-date `main`. It rewrites `CHANGELOG.md` with `# Changelog` and a flat `## [X.Y.Z] - YYYY-MM-DD` section from the fragments, deletes them, checks `commandReleases`, and rebuilds the Android runtime via `android-runtime.yml` when its Java changed (`-no-runtime` skips the rebuild).

It also prints fix metrics since the previous `vX.Y.Z` tag (`go run ./tools/changelog metrics [BASE [TIP]]` reruns them for any range). Before merging the release PR, add a one-sentence summary, promote 2–4 `### Highlights` bullets (not repeated below), merge related bullets into concise user outcomes, and add `### Migrating from <previous>` for breaking changes.

After merging, run `gh workflow run release.yml -f version=X.Y.Z` to test, tag `vX.Y.Z`, and publish the release. `CHANGELOG.md` keeps the latest release's notes until the next release overwrites it; older release history lives on [Releases](https://github.com/nsgo-dev/nsgo/releases).
