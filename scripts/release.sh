#!/usr/bin/env bash
# The steps of a release (ADR-0032). .github/workflows/release.yml calls one in each of its jobs; docs/releasing.md says how a
# release is made. Results go to stdout, messages to stderr.
#   release.sh guard TAG    check that TAG may be released; print version, prerelease and image_tags as name=value
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

fail() { echo "release: $*" >&2; exit 1; }
usage() { sed -n 's/^#   release/usage: release/p' scripts/release.sh >&2; exit 2; }

# parse TAG sets major, minor, patch and rc (empty for a release). Nine digits at most, so that bash can compare them.
number='(0|[1-9][0-9]{0,8})'
release_tag="^v$number\\.$number\\.$number(-rc\\.([1-9][0-9]{0,8}))?\$"
parse() {
  [[ "$1" =~ $release_tag ]] || return 1
  major=${BASH_REMATCH[1]} minor=${BASH_REMATCH[2]} patch=${BASH_REMATCH[3]} rc=${BASH_REMATCH[5]}
}

[ $# -ge 2 ] || usage
command=$1 tag=$2
parse "$tag" || fail "not a release tag (vX.Y.Z or vX.Y.Z-rc.N): $(printf '%q' "$tag")"
version=${tag#v}
if [ -n "$rc" ]; then prerelease=true image_tags=$version; else prerelease=false image_tags="$version $major.$minor latest"; fi

case "$command $#" in
  "guard 2") printf 'version=%s\nprerelease=%s\nimage_tags=%s\n' "$version" "$prerelease" "$image_tags" ;;
  *) usage ;;
esac
