# Contributing to Castrum

Thanks for helping improve Castrum. Contributions include bug fixes, features, documentation, examples, and useful bug reports. Keep each change focused. For a substantial feature or public API change, discussing the design in an issue before opening a large pull request can save rework.

## Report a bug or suggest a feature

Choose the relevant form in [GitHub issue templates](.github/ISSUE_TEMPLATE).

## Set up the project

Use the Go version specified in [go.mod](go.mod). On Linux, Ebitengine may also need these system libraries:

```sh
sudo apt-get install libx11-dev libxcursor-dev libxrandr-dev libxinerama-dev \
  libxi-dev libxxf86vm-dev libgl1-mesa-dev
```

From the repository root, these commands build and check the main Go module:

```sh
go build ./...
go vet ./...
go test ./...
```

Examples are separate Go modules, so root-level commands do not check them. To run examples against your checkout, create a local Go workspace from the repository root:

```sh
go work init .
go work use -r ./examples
```

If `go.work` already exists, skip `go work init .`. The workspace is ignored by Git; do not commit `go.work` or `go.work.sum`. Run `go test ./...` from an individual example's directory, or `go run .` to try its game. The full example check is `bash ./.github/scripts/check-examples.sh`; it needs Linux windowing dependencies and Xvfb.

CI is the final check. It runs formatting, vetting, tests and coverage checks, builds on supported desktop platforms, and checks the examples, starter, and documentation.

## Make and verify changes

- Add a regression test for a bug fix and tests for new behavior.
- For public APIs, write Go documentation that explains caller-visible behavior and errors.
- Use `errs.Newf` when creating an error, and `errs.Wrap` or `errs.Wrapf` to add context to an error returned by another method in our code. Include the package and operation so the rendered error shows where it traveled, one step per line. Keep sentinel errors generic; add context where they occur so callers can still recognize them with `errors.Is` or `errors.As`.
- Update affected examples and documentation when a change alters a public workflow.
- For rendering, input, or window-related changes, verify the behavior in a running game where practical; headless tests cannot show every platform or device issue.
- Support performance claims with before-and-after results from the
  `benchmark/` module, compared with `benchstat`.

For documentation, read the [documentation contribution guide](docs/CONTRIBUTING.md).
Maintain one living set of guides under `docs/docs`; do not create full-site
snapshots. Keep release notes and migration guides as individual
release-labelled files. Documentation-only changes do not need the full engine
test suite. To check the website, follow the commands in
[docs/README.md](docs/README.md).

Current docs changes can merge and publish at any time. Keep docs for
unreleased features in a separate draft docs pull request until the feature
ships. See [docs/README.md](docs/README.md) for the workflow; no temporary files
or snapshots are needed.

## Open a pull request

Open pull requests against `main` and use the [pull request template](.github/pull_request_template.md) to give reviewers a summary, relevant checks, and any compatibility notes. Keep the change focused. CI validates PR titles using Conventional Commit types, such as `feat:`, `fix:`, or `docs:`. Mark breaking changes with `!` (for example, `feat!:`) and explain the migration needs. Release notes and versioning are derived from conventional commit history.

To label an experimental change in the changelog, start the title's subject
with `? `, for example `feat: ? add spatial audio`. It can be combined with
breaking changes, as in `feat!: ? replace spatial audio`. The marker does not
affect versioning.

### AI-assisted contributions

AI tools may assist with code, tests, research, planning, and prose or documentation. Do not use them to create media submitted as part of Castrum, including images, audio, video, or game assets.

The contributor submitting the work remains its author and is responsible for the whole contribution. Review generated material, understand and verify code and factual claims, check that any third-party material is appropriate to use, and run the relevant checks. Do not submit generated work you cannot explain or validate. Never send secrets, credentials, or non-public information to an AI service.

Disclose AI assistance in the pull request, briefly describing what it helped with and what you reviewed or verified. AI-assisted work is held to the same quality and review standards as any other contribution.

## Releases

Maintainers publish releases with the [Release workflow](.github/workflows/release.yaml) on `main`; contributors do not need to create release tags. Release notes and migration guides live as individual files; the rest of the documentation is maintained as one living set. See the [documentation website guide](docs/README.md) for local development and publishing details.

Keep discussion respectful and focused on the code, behavior, and design.
