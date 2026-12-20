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

## Publishing

A push to main runs [CI](.github/workflows/ci.yml). After lint and tests pass,
semantic-release analyzes the commits since the last release. Use Conventional
Commits for squash titles. A `fix:` or `perf:` triggers a patch, `feat:` a minor
release and `feat!:` a major release. [Renovate](.github/renovate.json) proposes
`fix(deps):` titles for upstream provider updates so reviewed updates ship
automatically after merge. The first release is `v1.0.0`. Only the
release job receives Contents write. It uses the built-in GitHub token to
create the tag and publish the release. Pull requests never publish.

Each release contains five provider ZIPs, one for each supported target
(Linux and macOS on amd64 and arm64, Windows on amd64), and one
`terraform-provider-github_VERSION_SHA256SUMS` file. Each ZIP contains the
license and `terraform-provider-github_vVERSION` with `.exe` on Windows.
Use the version without its `v` prefix in the provider constraint.

For local tests, install Info-ZIP `zip` and `unzip`. The test task packages
a Linux amd64 build. Run `mise exec -- scripts/provider.sh package 1.0.0`
to reproduce all assets at that version from a matching checkout. The build
requires a fresh `work/release` directory and verifies the archives and
checksums before publication.

## License

[MIT](LICENSE). This project is maintained independently of GitHub.

## Changes to existing resources

- `github_repository_vulnerability_alerts` can read disabled alerts after
  archival. A missing alerts endpoint requires a separate repository lookup
  matching the stored numeric ID. Keep Administration access for this lookup.
- `github_repository` reads the merge and sign-off settings GitHub returns on
  archived repositories, keeping prior values when an archived response omits
  those fields.
- `github_actions_repository_permissions` sends an explicit
  `sha_pinning_required = false`. Omitting the field preserves the remote policy.
- `github_actions_repository_access_level` populates the repository name when
  importing private workflow access.

## Additional repository settings

Every resource takes `repository` (name without owner). Import by that same
name. The provider stores the numeric repository ID and checks it before
writing. Removing a binding leaves the remote setting unchanged. Change
the configured value explicitly to change the policy.

| Resource | Required settings | Applies to |
| --- | --- | --- |
| `github_repository_immutable_releases` | `enabled` | Public and private |
| `github_repository_private_vulnerability_reporting` | `enabled` | Active public |
| `github_actions_repository_artifact_and_log_retention` | `days` | Public and private |
| `github_actions_repository_fork_pr_contributor_approval` | `approval_policy` | Public |
| `github_actions_repository_private_fork_workflows` | See below | Private |

Set all four private workflow booleans explicitly. They are
`run_workflows_from_fork_pull_requests`, `send_write_tokens_to_workflows`,
`send_secrets_and_variables` and `require_approval_for_fork_pr_workflows`.
These settings affect untrusted contributions. Review any permission increase
independently.

Adopt an existing 90-day retention policy with the following configuration.

```hcl
resource "github_actions_repository_artifact_and_log_retention" "example" {
  repository = "example"
  days       = 90
}

import {
  to = github_actions_repository_artifact_and_log_retention.example
  id = "example"
}
```

Match the current value during import. GitHub only allows changes to active
repositories. Before archiving or changing visibility, remove bindings for
settings that will become unavailable. An unexpected error reading a setting
stops refresh. For HTTP 422 on a visibility-specific setting, the provider
checks repository identity and eligibility before clearing a stale binding.
