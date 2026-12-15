# castrum

Castrum is an ECS framework for building 2D games in Go. Its built on Ebitengine which provides rendering, input, audio and window management. 

## Documentation

- [Documentation](https://leonard-atorough.github.io/castrum/docs/introduction) - guides for the latest release.
- [Command-line tool](cmd/castrum) - scaffold, build and publish games: `go install github.com/Leonard-Atorough/castrum/cmd/castrum@latest` then `castrum new mygame`. See below for the PATH step.
- [Migration notes](https://leonard-atorough.github.io/castrum/docs/migrations) - upgrade guidance between releases.
- [Examples](examples/README.md) - standalone example projects for reference.
- [API reference](https://pkg.go.dev/github.com/Leonard-Atorough/castrum) - browse exported types and methods for this release.

`go install` places the `castrum` binary in Go's bin directory; add it to your `PATH` to run it from anywhere:

- Unix/macOS: `export PATH="$PATH:$(go env GOPATH)/bin"`
- Windows (PowerShell): `$env:PATH += ";$env:USERPROFILE\go\bin"`

## Status

Castrum is pre-1.0 and should be treated as unstable. Migration notes will be provided between versions to assist in seamless upgrades and the goal will be to minimise breaking changes as much as possible.

## The name

A _castrum_ (Latin) was a Roman fortified camp: a garrison built to a standard layout from local materials, quickly, wherever the legions needed to hold ground. The name fits an engine that aims to be the standard-built base your game stands on - small, planned, and hard to knock over.

## How this is made

Castrum is developed in Go with an AI-assisted workflow. In my own development, I use AI mainly for implementation and planning, and am reducing its use for documentation and whole-feature implementation. Contributors may use AI more broadly, including for prose and documentation, provided they follow the disclosure and review expectations in [CONTRIBUTING.md](CONTRIBUTING.md).

## Contributing

See the [CONTRIBUTING.md](CONTRIBUTING.md) file for guidelines on how to contribute to Castrum, including reporting issues, suggesting features, and submitting pull requests.

We welcome contributions from the community, whether it's fixing bugs, adding new features, improving documentation, or providing examples. Please follow the contribution guidelines to ensure a smooth and productive collaboration.

If you are new to Castrum or open-source contributions in general, consider starting with issues labeled as "good first issue" or "help wanted" to get familiar with the codebase and contribution process.

Thank you for considering contributing to Castrum! Your efforts help make the engine better for everyone in the community.
