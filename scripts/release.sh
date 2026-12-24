#!/usr/bin/env bash
# The steps of a release (ADR-0032). .github/workflows/release.yml calls one in each of its jobs; docs/releasing.md says how a
# release is made. Results go to stdout, messages to stderr.
#   release.sh guard TAG    check that TAG may be released; print version, prerelease and image_tags as name=value
#   release.sh notes TAG    print the release notes: TAG's section of CHANGELOG.md
#   release.sh build TAG    build the image for amd64 and arm64, push it without a tag; print its digest as name=value
#   release.sh tag TAG DIGEST    give the image with DIGEST, pushed and tested, the image tags of TAG
#   release.sh publish TAG    create the GitHub Release
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

repo=tilnp/cassetta
image=${RELEASE_IMAGE:-ghcr.io/$repo} # RELEASE_IMAGE: another registry, to try a release out
# Newer ones: https://github.com/moby/buildkit/releases. Its digest: docker buildx imagetools inspect moby/buildkit:<version>
buildkit=moby/buildkit:v0.35.2@sha256:806a47f64ca083ba5729962932a9a5221cce2caf09948e20e671161835091f0c

fail() { echo "release: $*" >&2; exit 1; }
usage() { sed -n 's/^#   release/usage: release/p' scripts/release.sh >&2; exit 2; }

# parse TAG sets major, minor, patch and rc (empty for a release). Nine digits at most, so that bash can compare them.
number='(0|[1-9][0-9]{0,8})'
release_tag="^v$number\\.$number\\.$number(-rc\\.([1-9][0-9]{0,8}))?\$"
parse() {
  [[ "$1" =~ $release_tag ]] || return 1
  major=${BASH_REMATCH[1]} minor=${BASH_REMATCH[2]} patch=${BASH_REMATCH[3]} rc=${BASH_REMATCH[5]}
}

# check_order fails unless the version is higher than every other tag's. Other tags are no versions. An rc comes before its
# release.
check_order() {
  local new other tags
  new=$(sort_key)
  tags=$(git tag --list 'v*') || fail "can't list the tags"
  while IFS= read -r other; do
    [ "$other" != "$tag" ] && parse "$other" || continue
    [[ "$new" > "$(sort_key)" ]] || fail "$tag isn't higher than $other"
  done <<<"$tags"
  parse "$tag"
}

# sort_key prints the parsed version as digits of a fixed length, whose text order is the version order in every locale. A release
# comes after all of its rcs.
sort_key() { printf '%09d.%09d.%09d.%010d' "$major" "$minor" "$patch" "${rc:-9999999999}"; }

# newer_release IS_OUT [same_minor]: whether a higher release, not an rc, is out, with the same minor version if asked for. The
# guard lets no lower version pass, but a run that failed halfway may be started again after newer tags. A tag alone doesn't
# count, because its run may have failed: IS_OUT is the function that finds out.
newer_release() {
  local is_out=$1 new minor_version=$major.$minor other tags newer=1
  new=$(sort_key)
  tags=$(git tag --list 'v*') || fail "can't list the tags" # set -e doesn't see it when a caller tests this function
  while IFS= read -r other; do
    parse "$other" && [ -z "$rc" ] || continue
    [ $# -eq 1 ] || [ "$major.$minor" = "$minor_version" ] || continue
    if [[ "$(sort_key)" > "$new" ]] && "$is_out" "$other"; then newer=0; fi
  done <<<"$tags"
  parse "$tag"
  return $newer
}

check_commit() {
  local commit status=0
  commit=$(git rev-parse --quiet --verify "refs/tags/$tag^{commit}") || fail "there is no tag $tag"
  [ "$commit" = "$(git rev-parse HEAD)" ] || fail "$tag isn't the commit checked out"
  git merge-base --is-ancestor "$commit" refs/remotes/origin/main || status=$?
  case $status in
    0) ;;
    1) fail "$tag isn't on main" ;;
    *) fail "can't compare $tag with main" ;;
  esac
}

# section NAME prints the text under "## [NAME]" in the changelog, up to the next section or the list of links at the end.
section() {
  awk -v heading="## [$1]" '
    index($0, "## ") == 1 || /^\[[^]]+\]: / { inside = 0 }
    inside { print }
    index($0, heading) == 1 { inside = 1 }' CHANGELOG.md
}

# notes_section sets name, the section with the tag's notes: its version's own with a date, which an rc may not have yet.
notes_section() {
  local escaped="$major\\.$minor\\.$patch"
  name=$major.$minor.$patch
  if [ -z "$rc" ]; then
    grep -qE "^## \\[$escaped\\] - [0-9]{4}-[0-9]{2}-[0-9]{2}\$" CHANGELOG.md ||
      fail "CHANGELOG.md has no section \"## [$name] - YYYY-MM-DD\""
  elif ! grep -qE "^## \\[$escaped\\]" CHANGELOG.md; then
    name=Unreleased
    grep -qE '^## \[Unreleased\]' CHANGELOG.md || fail "CHANGELOG.md has no section \"## [$name]\""
  fi
  section "$name" | grep -vE '^(###.*|[[:space:]]*)$' >/dev/null || fail "the section $name of CHANGELOG.md is empty"
}

# is_published TAG: only GitHub's own 404 says that there is no release.
is_published() {
  local answer
  if answer=$(gh api "repos/$repo/releases/tags/$1" 2>&1 >/dev/null </dev/null); then return 0; fi
  [[ "$answer" == *"(HTTP 404)"* ]] || fail "can't tell whether $1 is published: $answer"
  return 1
}

# notes: without the blank lines around them. A relative link becomes one to the file at the tag: its target has no scheme
# (a colon) and starts with neither "#" nor "/".
notes() {
  notes_section
  section "$name" | awk 'NF { for (; blank > 0; blank--) if (printed) print ""; blank = 0; print; printed = 1; next } { blank++ }' |
    sed -E "s@\\]\\(([^]():#/][^]():]*)\\)@](https://github.com/$repo/blob/$tag/\\1)@g"
}

# build: both architectures on this machine, without emulation (Dockerfile). Pushed by digest only: nobody gets the image before
# it is tested. The index's annotations are what GitHub shows. Provenance is off: it would be one more, unsigned, manifest (#122).
build() {
  local revision created metadata digest status=0
  revision=$(git rev-parse HEAD)
  created=$(git log -1 --format=%cI)
  metadata=$(mktemp "${TMPDIR:-/tmp}/cassetta-release.XXXXXX")
  docker buildx create --name cassetta-release --driver docker-container --driver-opt "image=$buildkit" >&2
  docker buildx build --builder cassetta-release --platform linux/amd64,linux/arm64 \
    --build-arg "VERSION=$version" --build-arg "REVISION=$revision" --build-arg "CREATED=$created" \
    --annotation "index:org.opencontainers.image.source=https://github.com/$repo" \
    --annotation "index:org.opencontainers.image.description=Self-hosted listening statistics for one ListenBrainz user" \
    --annotation "index:org.opencontainers.image.licenses=MIT" \
    --annotation "index:org.opencontainers.image.version=$version" \
    --provenance=false --output "type=image,name=$image,push=true,push-by-digest=true,name-canonical=true" \
    --metadata-file "$metadata" . >&2 || status=$?
  docker buildx rm cassetta-release >&2 || true
  digest=$(sed -nE 's/.*"containerimage\.digest": *"(sha256:[0-9a-f]{64})".*/\1/p' "$metadata")
  rm -f "$metadata"
  [ "$status" = 0 ] || fail "the build failed"
  [ -n "$digest" ] || fail "BuildKit reported no digest"
  printf 'digest=%s\n' "$digest"
}

# read_digest IMAGE_TAG sets found to its digest, or to nothing if the registry says that there is no such tag.
read_digest() {
  if found=$(docker buildx imagetools inspect "$image:$1" --format '{{.Manifest.Digest}}' 2>&1 </dev/null); then
    found=${found##*$'\n'} # a warning may come before it
    return
  fi
  [[ "$found" == *"$image:$1: not found"* ]] || fail "can't read $image:$1: $found"
  found=""
}

# has_image TAG: whether the version's own image tag is there.
has_image() {
  read_digest "${1#v}"
  [ -n "$found" ]
}

# tag_image DIGEST: the exact version first, then 0.1 and latest, unless there is a newer release that they belong to. The exact
# one never moves: it is left as it is if a run that stopped halfway has set it, and another digest is refused. buildx copies
# the image as it is, and each tag is read back to be sure.
tag_image() {
  local t tags=$version
  [[ "$1" =~ ^sha256:[0-9a-f]{64}$ ]] || fail "not a digest: $1"
  if [ -z "$rc" ]; then
    newer_release has_image same_minor || tags="$tags $major.$minor"
    newer_release has_image || tags="$tags latest"
  fi
  for t in $tags; do
    read_digest "$t"
    if [ "$t" = "$version" ] && [ -n "$found" ]; then
      [ "$found" = "$1" ] || fail "$image:$t is there already, with another digest: $found"
      continue
    fi
    docker buildx imagetools create -t "$image:$t" "$image@$1"
    read_digest "$t"
    [ "$found" = "$1" ] || fail "$image:$t has the digest $found, not $1"
  done
}

# publish: the notes first and whole, so that a failure there publishes nothing. gh refuses a release that is there already.
publish() {
  local text flags=(--latest)
  text=$(notes)
  if [ -n "$rc" ]; then
    flags=(--prerelease --latest=false)
  elif newer_release is_published; then
    flags=(--latest=false)
  fi
  printf '%s\n' "$text" |
    gh release create "$tag" --repo "$repo" --verify-tag --title "$tag" --notes-file - "${flags[@]}"
}

[ $# -ge 2 ] || usage
command=$1 tag=$2
parse "$tag" || fail "not a release tag (vX.Y.Z or vX.Y.Z-rc.N): $(printf '%q' "$tag")"
version=${tag#v}
if [ -n "$rc" ]; then prerelease=true image_tags=$version; else prerelease=false image_tags="$version $major.$minor latest"; fi

case "$command $#" in
  "guard 2")
    check_commit
    check_order
    notes_section
    if is_published "$tag"; then fail "$tag is published already"; fi
    printf 'version=%s\nprerelease=%s\nimage_tags=%s\n' "$version" "$prerelease" "$image_tags"
    ;;
  "notes 2") notes ;;
  "build 2") build ;;
  "tag 3") tag_image "$3" ;;
  "publish 2") publish ;;
  *) usage ;;
esac
