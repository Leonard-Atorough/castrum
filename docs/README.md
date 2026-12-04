# Castrum documentation website

From this directory, install dependencies and start the local website:

```sh
npm ci
npm start
```

Add Markdown pages under `docs/`. Folders containing pages appear as groups in
the sidebar. Set `sidebar_position` in a page's front matter to change its
order.

To check the website builds:

```sh
npm run build
```

The live website is published to GitHub Pages from `main`. Pull requests build
and type-check the website; publishing requires the repository's Pages source
to be set to GitHub Actions. Its address is
`https://leonard-atorough.github.io/castrum/`.

The documentation has one living set of guides under `docs/`. Do not create
Docusaurus snapshots. Keep release notes as individual blog posts and migration
guides as individual files under `docs/migrations/`.

For current docs, open a pull request and merge it to `main`; the live site
updates automatically. For docs describing unreleased features, use a separate
draft pull request against `main`, linked to the feature pull request. CI checks
it, but it does not publish. Keep it unmerged until the feature is released,
then mark it ready and merge. Current docs changes can merge while it stays
open. Use `npm start` for a local preview.

The homepage shows the three most recent listed blog posts automatically.
Update its release banner when publishing a new release.
