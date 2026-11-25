#!/usr/bin/env bash
# Manage the GitHub Release of a tag from distribution/github.
#   release-github.sh draft <tag>     create (or reuse) the draft release, upload the assets
#   release-github.sh publish <tag>   make the release public
#
# Needs the gh CLI with a token that may write releases (GH_TOKEN).
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."

ACTION=${1:?usage: release-github.sh draft|publish <tag>}
TAG=${2:?usage: release-github.sh draft|publish <tag>}
ASSETS=distribution/github
VERSION=${TAG#v}
TITLE="LocalDevTool $VERSION"

case "$ACTION" in
  draft)
    [ -d "$ASSETS" ] || { echo "missing $ASSETS: run scripts/release/assemble.mjs first" >&2; exit 1; }
    if [ -n "${GITHUB_SHA:-}" ] && git rev-parse -q --verify "refs/tags/$TAG" >/dev/null; then
      # A manual run of another commit must not publish under an existing tag.
      [ "$(git rev-list -n 1 "$TAG")" = "$GITHUB_SHA" ] || {
        echo "$TAG points to $(git rev-list -n 1 "$TAG"), but this run built $GITHUB_SHA. Bump the version instead." >&2
        exit 1
      }
    fi
    if gh release view "$TAG" --json isDraft >/dev/null 2>&1; then
      echo "release $TAG already exists"
    else
      NOTES=$(mktemp)
      trap 'rm -f "$NOTES"' EXIT
      node scripts/release/changelog.mjs "$VERSION" > "$NOTES"
      if git rev-parse -q --verify "refs/tags/$TAG" >/dev/null; then
        gh release create "$TAG" --draft --verify-tag --title "$TITLE" --notes-file "$NOTES"
      else
        gh release create "$TAG" --draft --target "${GITHUB_SHA:?tag $TAG is missing and GITHUB_SHA is unset}" \
          --title "$TITLE" --notes-file "$NOTES"
      fi
      echo "created draft release $TAG"
    fi
    if [ "$(gh release view "$TAG" --json isDraft --jq .isDraft)" = true ]; then
      gh release upload "$TAG" "$ASSETS"/* --clobber
    else
      # Already public: add what is missing but never replace a published asset,
      # its checksum may be referenced elsewhere already.
      existing=$(gh release view "$TAG" --json assets --jq '.assets[].name')
      missing=()
      for file in "$ASSETS"/*; do
        grep -qxF "$(basename "$file")" <<< "$existing" || missing+=("$file")
      done
      if [ ${#missing[@]} -gt 0 ]; then gh release upload "$TAG" "${missing[@]}"; fi
    fi
    gh release view "$TAG" --json assets --jq '"uploaded: " + ([.assets[].name] | join(", "))'
    ;;

  publish)
    gh release edit "$TAG" --draft=false --latest
    gh release view "$TAG" --json url --jq '"published: " + .url'
    ;;

  *) echo "usage: release-github.sh draft|publish <tag>" >&2; exit 1 ;;
esac
