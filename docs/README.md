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

The website is published to GitHub Pages from `main`. Pull requests build and
type-check the website; publishing requires the repository's Pages source to
be set to GitHub Actions. Its address is
`https://leonard-atorough.github.io/castrum/`.

To create a versioned snapshot, run **Version documentation** from the Actions
tab on `main` and enter a documentation label, such as `v0.4.0` or
`docs-2026-12`. The workflow snapshots the current `docs/` pages from `main`;
it does not read a code tag or require a GitHub release. It builds the site,
then pushes a branch for a pull request. Merge that pull request to publish the
snapshot. The version menu shows the newest snapshot first and also links to
the current development docs.

The label identifies a documentation snapshot, not a Go module release. Choose
content that matches the API version the snapshot is meant to explain. After a
snapshot exists, make corrections to that version under `versioned_docs/` in a
normal pull request.
