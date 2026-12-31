#!/usr/bin/env bash
# Prints the description of a release: its section in CHANGELOG.md, then the commits since the previous release (if any).
# Usage: release-notes.sh <tag, for example v0.1.0-RELEASE> [previous tag]   (the released commit has to be checked out, with its history)
set -euo pipefail

VERSION=${1#v}
VERSION=${VERSION%%-*} # SNAPSHOT and RELEASE share the same section
PREVIOUS=${2:-}

SECTION=$(awk -v version="$VERSION" '/^## / { found = ($2 == version); next } found' CHANGELOG.md)
if [ -z "${SECTION//[[:space:]]/}" ]; then
	echo "No content found for version $VERSION in CHANGELOG.md (expected under '## $VERSION')" >&2
	exit 1
fi
printf '%s\n' "$SECTION"

if [ -n "$PREVIOUS" ]; then
	COMMITS=$(git log --no-merges --format='- %s (%h)' "$PREVIOUS..HEAD")
	cat <<NOTES

<details>
<summary>All commits since $PREVIOUS</summary>

$COMMITS

</details>
NOTES
fi
