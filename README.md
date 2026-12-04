# castrum

Castrum is a game engine designed to provide a flexible and efficient framework for developing games. It focuses on a clear separation between configuration, simulation, and rendering, allowing developers to fine-tune their game's behavior and performance.

Castrum uses [Ebitengine](https://ebitengine.org) as its underlying rendering and window management library, leveraging its capabilities to handle graphics, input, and other low-level tasks efficiently. To facilitate this, castrum wraps Ebitengine functionality within its own abstractions, providing a more structured and game-focused interface for developers.

## Documentation

- [Documentation](https://leonard-atorough.github.io/castrum/docs/introduction) - guides for the latest release.
- [Starter project](templates/starter/README.md) - copyable, asset-free project with a runnable Castrum game.
- [Migration notes](https://leonard-atorough.github.io/castrum/docs/migrations) - upgrade guidance between releases.
- [Examples](examples/README.md) - standalone projects pinned to the v0.3.0 release.
- [API reference](https://pkg.go.dev/github.com/Leonard-Atorough/castrum) - browse exported types and methods for this release.

## Status

Castrum is pre-1.0 and should be treated as unstable. Migration notes will be provided between versions to assist in seamless upgrades and the goal will be to minimise breaking changes as much as possible.

## The name

A _castrum_ (Latin) was a Roman fortified camp: a garrison built to a standard layout from local materials, quickly, wherever the legions needed to hold ground. The name fits an engine that aims to be the standard-built base your game stands on - small, planned, and hard to knock over.

## How this is made
Castrum is developed in Go with an AI-assisted workflow. The scope of AI assistance is limited to implementation and planning support and actively being phase out of documentation and whole-feature implmentation. AI is a hot topic and as a developer I'm acutely aware of it. It's encouraged to always disclose AI use when contributing. The contribution policy in [CONTRIBUTING.md](CONTRIBUTING.md) covers this.

## Contributing

See the [CONTRIBUTING.md](CONTRIBUTING.md) file for guidelines on how to contribute to Castrum, including reporting issues, suggesting features, and submitting pull requests.

We welcome contributions from the community, whether it's fixing bugs, adding new features, improving documentation, or providing examples. Please follow the contribution guidelines to ensure a smooth and productive collaboration.

If you are new to Castrum or open-source contributions in general, consider starting with issues labeled as "good first issue" or "help wanted" to get familiar with the codebase and contribution process.

Thank you for considering contributing to Castrum! Your efforts help make the engine better for everyone in the community.
