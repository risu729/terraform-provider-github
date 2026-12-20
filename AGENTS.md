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
  limits, obtain an independent review and resolve findings. Squash only
  up-to-date branches with passing checks and explicit merge authorization.
