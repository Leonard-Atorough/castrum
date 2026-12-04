#!/usr/bin/env bash
set -euo pipefail

version="${1:?Expected a documentation version label}"
docs_root="${2:-docs}"

if [[ ! "$version" =~ ^[[:alnum:]][[:alnum:]._-]{0,39}$ ]]; then
  echo "Invalid documentation version label: $version" >&2
  exit 1
fi

versions_file="$docs_root/versions.json"
if [[ ! -f "$versions_file" ]]; then
  echo "Documentation versions file not found: $versions_file" >&2
  exit 1
fi

node - "$version" "$versions_file" <<'NODE'
const fs = require('node:fs');
const [version, versionsPath] = process.argv.slice(2);
const versions = JSON.parse(fs.readFileSync(versionsPath, 'utf8'));
if (!Array.isArray(versions)) {
  throw new Error(`${versionsPath} must contain a JSON array`);
}
if (versions.includes(version)) {
  throw new Error(`Documentation version ${version} already exists; edit its snapshot directly`);
}
NODE

(
  cd "$docs_root"
  npm run docusaurus -- docs:version "$version"
)

snapshot="$docs_root/versioned_docs/version-$version"
sidebar="$docs_root/versioned_sidebars/version-$version-sidebars.json"
if [[ ! -d "$snapshot" || ! -f "$sidebar" ]]; then
  echo "Docusaurus did not create the expected snapshot for $version." >&2
  exit 1
fi
