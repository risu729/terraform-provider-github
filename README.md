# GitHub provider for OpenTofu

This independent distribution builds a single `risu729/github` provider from
[the upstream GitHub provider](https://github.com/integrations/terraform-provider-github).
It includes upstream resources and applies a small, ordered patch series.
Use the source address `risu729/github` with an OpenTofu
[network mirror](https://opentofu.org/docs/internals/provider-network-mirror-protocol/)
at `https://tofu.takuk.me/`. Include only `risu729/github` in the mirror and
exclude it from direct installation. Commit the verified provider lock file.

## Development

The optional `Audit mise tools` job runs on PRs that change mise TOML
files, `mise.lock` or the audit workflow, on every push to `main`, daily
and on manual dispatch. It checks supported project tools against
OSV. Review warnings and code scanning alerts when adding or updating
tools. Findings do not block merging. An incomplete audit fails the job.

Install [mise](https://mise.jdx.dev/), review the configuration and run
`mise trust`, `mise install`, `mise run fix`, `mise run check` and
`mise run test`. [hk](hk.pkl) uses its built-in golangci-lint formatter on the
tracked Go overlay and [repo-checks](https://github.com/risu729/repo-checks) to
validate the [configuration](.golangci.yml). The built-in lint command runs in
the reconstructed module with findings limited to the diff from the exact
upstream commit. Fix patch findings in the patch itself. The formatter never
rewrites the temporary module. The test builds the binary and runs the upstream
unit suite and regression tests. The upstream acceptance suite creates real
resources and needs a dedicated environment.

[upstream.lock](upstream.lock) pins a full commit SHA from upstream `main`.
[Renovate](.github/renovate.json) checks for a newer commit on Mondays (UTC). It
opens or updates a PR for review. Automatic merging is disabled for this pin.
For an urgent fix, update the SHA in a separate PR or adjust the pending update.
Builds use the pinned commit even if upstream moves.
[The build script](scripts/provider.sh) fetches and verifies the commit, applies
[patches](patches/) in filename order and adds new Go files from
`overlay/github` when present. It leaves the upstream module graph intact. Only
the Git object cache persists between runs.

When updating upstream, review the intervening changes and check each patch
against the candidate commit. Drop fixes covered upstream and rerun the
regression tests. Keep additive Go files separate from edits to upstream files.
Generate patches with `git -c diff.suppressBlankEmpty=true diff` against the
tree after all earlier patches. Each patch must apply with its index checked.

## Publishing

A push to main runs [CI](.github/workflows/ci.yml). After lint and tests pass,
semantic-release analyzes the commits since the last release. Use Conventional
Commits for squash titles. A `fix:` or `perf:` triggers a patch, `feat:` a minor
release and `feat!:` a major release. [Renovate](.github/renovate.json) proposes
`fix(deps):` titles for upstream provider updates so reviewed updates ship
automatically after merge. The first release is `v1.0.0`. Only the
release job receives Contents write. It uses the built-in GitHub token to
create the tag and publish the release. Pull requests never publish.

Each release contains five provider ZIPs, one for each supported target (Linux
and macOS on amd64 and arm64, Windows on amd64), a
`terraform-provider-github_VERSION_SHA256SUMS` file and `index.json`. The index
lists the stable releases for OpenTofu network mirrors. Reserve stable version
tags for published builds. Each ZIP contains the license and
`terraform-provider-github_vVERSION` with `.exe` on Windows. Use the version
without its `v` prefix in the provider constraint.

For local tests, install Info-ZIP `zip` and `unzip`. The test task packages
a Linux amd64 build. Run `mise exec -- scripts/provider.sh package 1.0.0`
to reproduce all assets at that version from a matching checkout. The build
requires a fresh `dist/release` directory and verifies the archives and
checksums before publication.

## Upstream tracking

### Changes to existing resources

- [Archived vulnerability alerts](https://github.com/risu729/terraform-provider-github/issues/5)
- [Archived repository settings](https://github.com/risu729/terraform-provider-github/issues/6)
- [Explicit and omitted SHA pinning](https://github.com/risu729/terraform-provider-github/issues/7)
- [Private workflow access imports](https://github.com/risu729/terraform-provider-github/issues/8)
- [Repository pull request settings](https://github.com/risu729/terraform-provider-github/issues/24)
- [Repository OIDC subjects](https://github.com/risu729/terraform-provider-github/issues/29)
- [Repository renames](https://github.com/risu729/terraform-provider-github/issues/58)

### Additional repository settings

- [Actions artifact and log retention](https://github.com/risu729/terraform-provider-github/issues/9)
- [Approval policies for public forks](https://github.com/risu729/terraform-provider-github/issues/10)
- [Pull request workflows for private forks](https://github.com/risu729/terraform-provider-github/issues/11)
- [Immutable releases](https://github.com/risu729/terraform-provider-github/issues/12)
- [Private vulnerability reporting](https://github.com/risu729/terraform-provider-github/issues/13)

## License

[MIT](LICENSE). This project is maintained independently of GitHub.
