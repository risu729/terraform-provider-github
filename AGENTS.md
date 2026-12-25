# Contributing

Write code, comments, documentation, commits and pull requests in English.
Keep examples synthetic and free of private infrastructure and credentials.

- Read [the build instructions](README.md). Pin the full commit SHA
  from upstream main. Keep weekly Renovate updates under manual review.
  Review upstream changes and keep each patch focused, with regression tests.
  Keep one [tracking issue](README.md#upstream-tracking) for each local fix or
  resource. Record upstream status, revision checks and retirement criteria in
  that issue. Keep only the index of links in the README.
- Use mise and the shared hk presets for checks and hooks. Choose strict
  linters and formatters for every new language. Fix causes and remove obsolete
  exceptions. Explain any necessary, narrow suppression in the code.
- Run `mise run fix`, `mise run check` and `mise run test` before pushing.
  Commit through the installed hooks. Never bypass checks or use a live
  account in unit tests.
- Keep workflow permissions scoped to individual jobs. Never publish from a PR.
- Send one reviewable concern per pull request. Record validation and its
  limits, obtain an independent review and resolve findings. Then
  squash-merge without asking the owner, once the branch is up to date and its
  checks pass, even if the merge [publishes a release](README.md#publishing).
  The weekly Renovate update of [upstream.lock](upstream.lock) still needs the
  owner's explicit authorization.

## Issue labels

Label each issue when you open it. When you encounter an issue missing its
type or a relevant area, add the missing labels without asking the owner.
Use the issue description and affected code to decide. Preserve existing
labels and use only labels that already exist. Keep labels off pull requests.

Choose one primary type from `type: bug`, `type: feature`, `type: docs`,
`type: task`, `type: refactor` and `type: security`. For security work, add
`type: security` alongside a more specific type when both apply.

Add the relevant area labels. Use `area: upstream` for tracking upstream
support and patch retirement, `area: provider` for resource behavior and
`area: release` for packaging and distribution. Use `area: ci` for workflow
changes and `area: dependencies` for dependency updates.
