# tuxpods

Small Go daemon for AirPods on Linux. It talks Apple's AAP protocol over a
direct L2CAP channel and never scans for Bluetooth advertisements.

- Pauses MPRIS players when the pods leave your ears and resumes only what it paused
- Battery for left, right and case
- Noise control: off, anc, transparency, adaptive
- Conversation awareness, one-bud ANC, adaptive volume, volume swipe toggles
- Optional volume ducking while someone speaks to you

## Usage

    tuxpods daemon [-address MAC] [-pause-when both|either] [-duck] [-v]
    tuxpods status [-json]
    tuxpods watch
    tuxpods noise anc
    tuxpods set conversation-awareness on

## Resource use

BlueZ's D-Bus signals report connect and disconnect. The daemon opens the AAP
channel only then, and reads it through the Go netpoller. No timers or polling
run while idle.

## Nix

The repository is a flake with a package and a Home Manager module:

    inputs.tuxpods = {
      url = "github:kevinrudde/tuxpods";
      inputs.nixpkgs.follows = "nixpkgs";
    };

    # in a Home Manager configuration
    imports = [ inputs.tuxpods.homeManagerModules.default ];
    services.tuxpods.enable = true;

The module installs the package and runs `tuxpods daemon` as a systemd user
service. Options: `address`, `pauseWhen`, `duckConversation`, `verbose`,
`package`. Use `?ref=v0.1.0` on the input URL to pin a release.

The package version comes from the top entry of `CHANGELOG.md`. After changing
`go.mod` or `go.sum`, run `mise run nix-hash` to update `vendorHash`; the `nix
build` CI job fails when it is stale.

## Development

Tooling is managed with [mise](https://mise.jdx.dev). `mise install` fetches
Go, golangci-lint, govulncheck and GoReleaser at the pinned versions.

    mise run build      # ./tuxpods
    mise run test       # race detector, shuffled
    mise run lint       # golangci-lint
    mise run fmt        # gofumpt + goimports
    mise run vuln       # govulncheck
    mise run check      # everything CI runs
    mise run snapshot   # local release archives in dist/

## Workflow lockfile

Actions are pinned with GitHub's
[workflow lockfiles](https://github.blog/changelog/2026-10-28-github-actions-workflow-lockfiles-are-generally-available/).
Workflows keep readable tags, and `.github/workflows/actions.lock` records the
exact commit of every action and its transitive dependencies. After changing a
`uses:` line, run `mise run lock` (needs the
[`gh actions-lock`](https://github.com/github/gh-actions-lock) extension) and
commit the result. Dependabot regenerates the lock entry in its own PRs, and the
`Verify lockfile` workflow fails a PR whose lockfile is stale.

## Releases

Commits on `main` follow [Conventional Commits](https://www.conventionalcommits.org).
Merge, squash and rebase all work: [git-cliff](https://git-cliff.org) ignores
merge commits such as `Merge pull request #1 ...` and lists every `feat:` and
`fix:` commit once.

1. Each push to `main` opens or updates a `chore(release): vX.Y.Z` pull request
   that regenerates `CHANGELOG.md` and picks the next version.
2. Merging that PR tags the release. GoReleaser then publishes it with the
   changelog section as release notes and the Linux amd64 and arm64 archives.

- `feat:` bumps the minor version and `fix:` the patch version. `feat!:` or a
  `BREAKING CHANGE:` footer is marked breaking and also bumps the minor version
  while the project is below 1.0.0. Other types (`chore`, `docs`, `ci`, `test`,
  `build`, `style`, `refactor`) stay out of the changelog and trigger no release.
- `mise run changelog` previews the next release locally.
- The release PR is opened with a short-lived token from
  [octo-sts](https://github.com/octo-sts/app), so CI runs on it and no PAT is
  stored. Install the Octo STS GitHub App on the repository and keep the subject in
  `.github/chainguard/release.sts.yaml` in sync with the repository's OIDC
  claims. The policy must be on `main` before
  the first release PR can be created.
- In the repository settings, enable "Allow GitHub Actions to create and
  approve pull requests".
