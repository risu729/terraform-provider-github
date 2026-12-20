# GitHub provider for OpenTofu

This independent distribution builds a single `risu729/github` provider from
[the upstream GitHub provider](https://github.com/integrations/terraform-provider-github).
It includes upstream resources and applies a small, ordered patch series.
The source address identifies this distribution. Use a verified local mirror
for installation.

## Development

Install [mise](https://mise.jdx.dev/), review the configuration and run
`mise trust`, `mise install`, `mise run fix`, `mise run check` and `mise run test`.
The check includes golangci-lint with gofumpt and goimports on the difference
from the exact upstream commit. The test builds the binary and runs the upstream
unit suite and regression tests. The upstream acceptance suite creates real
resources and needs a dedicated environment.

[upstream.lock](upstream.lock) pins a release tag and the commit it resolves to.
[The build script](scripts/provider.sh) fetches and verifies the commit, applies
[patches](patches/) in filename order and adds new Go files from `overlay/github`
when present. It leaves the upstream module graph intact. Only the Git object
cache persists between runs.

When updating upstream, review the intervening changes and check each patch
against the new release. Drop fixes covered upstream and rerun the regression
tests. Keep additive Go files separate from edits to upstream files. Generate
patches with `git -c diff.suppressBlankEmpty=true diff` against the tree after
all earlier patches. Each patch must apply with its index checked.

## License

[MIT](LICENSE). This project is maintained independently of GitHub.
