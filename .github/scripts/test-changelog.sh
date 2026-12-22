#!/usr/bin/env bash
set -euo pipefail

output="$(git-cliff --offline --unreleased --strip all \
  --with-commit 'feat: ? add experimental fixture' \
  --with-commit 'feat(audio)!: ? replace experimental fixture' \
  --with-commit 'fix!: repair breaking fixture' \
  --with-commit 'feat: ordinary fixture?')"

for expected in \
  '- **experimental:** Add experimental fixture' \
  '- **breaking:** **experimental:** Replace experimental fixture' \
  '- **breaking:** Repair breaking fixture' \
  '- Ordinary fixture?'; do
  if ! grep -Fxq -- "$expected" <<<"$output"; then
    printf 'Missing changelog entry: %s\n' "$expected" >&2
    exit 1
  fi
done
