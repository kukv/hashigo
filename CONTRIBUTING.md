# Contributing

Thanks for taking the time to improve hashigo.

## How contributions work

This repository does not accept pull requests from outside; opening one is limited to
the maintainer. There is not enough time to review them. Contributions come in through
issues instead:

1. **Open an issue** from the templates: a bug report, an enhancement request or a feature
   request. A security issue does not belong there — see [SECURITY.md](SECURITY.md).
   A useful issue has steps to reproduce, the actual output, and, if you found it, the
   cause traced to the code.
2. **Propose a fix, if you have one.** Describe it in the issue, or link a commit or
   branch in your fork. A linked fork is read as a reference only: it is never merged or
   cherry-picked. The maintainer writes the change.
3. **The maintainer opens the pull request** if the issue is taken up, links it to the
   issue, and credits whoever supplied the analysis or fix that went in — the reporter or
   someone who commented — with a `Co-authored-by:` trailer on the commit, using their
   GitHub noreply address. Proposals that were not adopted are not credited.

Not every issue is taken up, and a fix may go in differently from the one proposed.

## Trying a fix in your fork

hashigo is a single Go binary for Linux, macOS and Windows, used mostly from WSL. You
need:

- the Go version in `go.mod`
- [golangci-lint](https://golangci-lint.run/) v2 (the version CI uses is pinned in
  `.github/workflows/ci.yaml`)
- [gotestsum](https://github.com/gotestyourself/gotestsum) for `make test`
- Docker with Compose for `make e2e`
- [GoReleaser](https://goreleaser.com/) v2 for `make release-check`

```bash
make check          # everything the CI lint and test jobs check: tidy, lint, fmt, test
make test           # tests with the race detector and coverage
make e2e            # Docker E2E: real ssh through bastion -> mid -> ap -> db
make fmt            # format with gofumpt + goimports
make release-check  # goreleaser config and cross-compiling for 3 OSes
make build          # bin/hashigo

go run ./cmd/hashigo validate --config path/to/hashigo.yaml
go run ./cmd/hashigo cmd --config path/to/hashigo.yaml <target>
```

Before you link a fix from an issue, `make check` should pass, and `make e2e` too when
you change `up`, the supervisor, the ssh driver or process handling. Say in the issue
which commands you ran and what they printed.

Keep your own `hashigo.yaml` out of the repository: it holds real host names. The root
`hashigo.yaml` is ignored for that reason; put test configurations under `t.TempDir()`
or `test/e2e/`, with placeholder hosts only.

## Before you change code

Changes to `internal/` and `cmd/` follow a design and an implementation plan:

- Design: `docs/superpowers/specs/`
- Plans: `docs/superpowers/plans/`

Both are written by the maintainer with the
[superpowers](https://github.com/obra/superpowers) plugin for Claude Code. They are plain
Markdown; you do not need the plugin to read them or to propose a design in an issue.

The design splits the work into phases (MVP, stabilization, extensions) and lists what
is still unverified. Read the parts that cover your change first. A change that none of
them covers needs the design agreed in the issue before code.

The package layering (`platform` is a leaf; `config` does not know processes; `driver`
only builds commands; `supervisor` does not know the configuration) is enforced by
`depguard` in `.golangci.yml`. If a rule gets in the way, propose changing the rule
rather than working around it.

## Checking a change on WSL

CI runs the tests on Linux, macOS and Windows and the E2E with Linux `ssh`, but it
cannot run `ssh.exe` through WSL interop. For a change that affects WSL — binary
selection, path conversion, networking mode, stopping `ssh.exe` — run it on WSL and say
in the issue which networking mode (mirrored / NAT) you used and what you saw:

- `hashigo cmd <target>` shows the `ssh.exe` it picked and the `ssh_config` it reads;
- after `hashigo up` and Ctrl-C, no `ssh.exe` is left (`tasklist.exe | grep ssh`).

## Use of AI

AI assistance is fine. Submitting what an AI produced without understanding it is not.

Generating a submission takes seconds; verifying one takes a person's time. Sending
unverified output moves that cost onto the maintainer and takes time away from the work
this project actually needs.

Before you open an issue or propose a fix, you are expected to have read the output,
verified it against this repository, and be able to explain and defend it. You are the
author of what you submit, whatever tool helped you write it.

Issues that appear to be unreviewed AI output — invented options, config keys or files
that do not exist, a proposed fix that does not follow from the description, boilerplate
that does not engage with this project — are **closed without notice and without
individual explanation**. That judgment is the maintainer's, and there is no appeal
process; you are welcome to open a new issue that shows your own reasoning.

Closing one does not mean the underlying point was worthless. If a closed issue contains
something useful, the maintainer may take it up as an issue raised by the maintainer,
without notice and without credit to the original submitter; the credit described in
[How contributions work](#how-contributions-work) applies to issues that are taken up, not
to ones closed under this section. Anything you submit, including a fix you describe or
link to, is licensed under the [MIT License](LICENSE), and opening an issue here means you
accept this handling.

## Maintainer notes

- CI runs on every pull request: `ci.yaml` (tidy, lint, format, the tests on Linux,
  macOS and Windows, and the Docker E2E) and `security.yml` (hidden-content scan,
  gitleaks, dependency scanning, zizmor, actionlint). All of them must pass.
- Pin any GitHub Action to a full commit SHA with a `# vX.Y.Z` comment. The repository
  rejects actions that are not pinned, and Renovate follows the pins.
- Commit messages use a `feat:` / `fix:` / `docs:` / `refactor:` / `test:` / `chore:` /
  `ci:` prefix.
- The labels on the merged pull requests decide the version and the release notes, per
  `.github/release.yaml`. The highest bump since the last release wins;
  `Meta: Release note ignored` keeps a pull request out of the notes.

  | Label                | Bump                                   | Release notes section |
  | -------------------- | -------------------------------------- | --------------------- |
  | `Impact: Breaking`   | major (minor while the version is 0.x) | Breaking Changes      |
  | `Kind: Feature`      | minor                                  | New Features          |
  | `Kind: Enhancement`  | minor                                  | Enhancement Updates   |
  | `Kind: Bug Fix`      | patch                                  | Bug Fix               |
  | `Kind: Dependencies` | patch                                  | dependency updates    |
  | anything else        | patch                                  | Other Changes         |

- To release, tag the head of `main` and push the tag. `release.yaml` runs GoReleaser:
  it builds the binaries for Linux, macOS and Windows (amd64 and arm64), stamps the
  version that `hashigo version` prints, and creates the GitHub Release with those notes.

  ```bash
  git switch main && git pull
  git tag v0.2.0 && git push origin v0.2.0
  ```

  A version with a suffix (`-beta.1`, `-rc.1`) is published as a pre-release, so it does
  not become the latest release. Tags are never moved or reused once pushed: `go install`
  and mise resolve versions from them. Going to v2 or later also means changing the module
  path to `github.com/kukv/hashigo/v2`, as Go modules require.

By contributing you agree that your contributions are licensed under the
[MIT License](LICENSE). Everyone taking part is expected to follow the
[Code of Conduct](CODE_OF_CONDUCT.md).
