#!/usr/bin/env bash
# make docker-test: build the image and check it (ADR-0020, ADR-0021). Needs Docker; run before every PR.
# Asserts: a non-root user, a static binary, built with go.mod's Go, of the image's architecture and version, the license files, a
# HEALTHCHECK, and that a container on an empty /data becomes healthy, and the Playwright smoke (setup → import → overview, e2e/docker) against it, then a
# backup of it with cassetta backup.
# DOCKER_TEST_IMAGE, a tag or a digest: check that image and build nothing. A release checks the digest it is about to tag,
# and names the version in DOCKER_TEST_VERSION.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

image=${DOCKER_TEST_IMAGE:-cassetta:docker-test}
name=cassetta-docker-test-$$
binary=$name-binary refusal=$name-refusal printed=$name-version
# -v: each container has an anonymous volume, the image's /data. A second Ctrl-C must not stop the
# cleanup halfway: the script ignores it, and docker rm, whose client handles the signals even when they are ignored,
# runs as a job (set -m), in a process group of its own that the terminal doesn't signal.
cleanup() {
  trap '' INT TERM HUP QUIT
  (set -m; docker rm -f -v "$name" "$binary" "$refusal" "$printed" </dev/null >/dev/null 2>&1 & wait) || true
}
trap cleanup EXIT
trap 'trap "" INT TERM HUP QUIT; exit 130' INT
trap 'trap "" INT TERM HUP QUIT; exit 143' TERM
trap 'trap "" INT TERM HUP QUIT; exit 129' HUP
trap 'trap "" INT TERM HUP QUIT; exit 131' QUIT
fail() { echo "docker-test: FAIL: $*" >&2; exit 1; }

if [ -z "${DOCKER_TEST_IMAGE:-}" ]; then
  docker build --quiet --build-arg VERSION=docker-test -t "$image" . >/dev/null
  echo "docker-test: built $image"
else
  [[ "$image" =~ ^[a-zA-Z0-9] ]] || fail "DOCKER_TEST_IMAGE isn't an image: $image"
  # A digest comes from its registry; a tag may be an image built here.
  if [[ "$image" == *@sha256:* ]] || ! docker image inspect "$image" >/dev/null 2>&1; then
    docker pull --quiet "$image" >/dev/null
  fi
  echo "docker-test: checking $image"
fi

user=$(docker image inspect -f '{{.Config.User}}' "$image")
case "${user%%:*}" in
  "" | root | 0) fail "the image runs as root (User=\"$user\")" ;;
esac
echo "docker-test: ok: runs as $user"

healthcheck=$(docker image inspect -f '{{json .Config.Healthcheck}}' "$image")
[[ "$healthcheck" == *healthcheck* ]] || fail "no HEALTHCHECK running cassetta healthcheck (got $healthcheck)"
echo "docker-test: ok: HEALTHCHECK defined"

# ADR-0018: a crafted export can make SQLite sort gigabytes in a temp file, which belongs on the data volume.
sorts=$(docker image inspect -f '{{range .Config.Env}}{{println .}}{{end}}' "$image" | sed -n 's/^SQLITE_TMPDIR=//p')
[ "$sorts" = /data ] || fail "SQLite's temp files don't go to the data volume (SQLITE_TMPDIR=\"$sorts\")"
echo "docker-test: ok: SQLite sorts on the data volume"

docker create --name "$binary" "$image" >/dev/null
mkdir -p bin
docker cp -q "$binary:/cassetta" bin/cassetta-docker-test
# ADR-0031: the image passes on the licenses of what is in it.
for file in LICENSE THIRD_PARTY_NOTICES; do
  docker cp -q "$binary:/licenses/$file" "bin/docker-test-$file" || fail "the image has no /licenses/$file"
  cmp -s "$file" "bin/docker-test-$file" || fail "the image's /licenses/$file isn't the repository's"
done
echo "docker-test: ok: the licenses are in the image"
docker rm -v "$binary" >/dev/null
build=$(go version -m bin/cassetta-docker-test)
grep -qE '^[[:space:]]+build[[:space:]]+CGO_ENABLED=0$' <<<"$build" || fail "the binary is not static"
echo "docker-test: ok: static binary (CGO_ENABLED=0)"
# A base image's digest decides, not the tag next to it: a new tag with an old digest would still build with the old Go.
built_with=$(head -n 1 <<<"$build") built_with=${built_with##* }
toolchain=$(sed -n 's/^toolchain //p' go.mod)
[ "$built_with" = "$toolchain" ] || fail "the binary is built with $built_with, go.mod says $toolchain"
echo "docker-test: ok: built with $built_with"

# ADR-0032: each architecture's image holds that architecture's binary, and says the version it is.
arch=$(docker image inspect -f '{{.Architecture}}' "$image")
machine=$(docker version -f '{{.Server.Arch}}')
[ "$arch" = "$machine" ] || fail "the image is for $arch, this machine is $machine"
grep -qE "^[[:space:]]+build[[:space:]]+GOARCH=$arch\$" <<<"$build" || fail "the image is for $arch, its binary isn't"
version=$(docker image inspect -f '{{index .Config.Labels "org.opencontainers.image.version"}}' "$image")
out=$(docker run --rm --name "$printed" "$image" version)
[ "$out" = "cassetta $version" ] || fail "the label says version $version, the binary \"$out\""
[ "$version" = "${DOCKER_TEST_VERSION:-$version}" ] || fail "the image is version $version, not $DOCKER_TEST_VERSION"
echo "docker-test: ok: version $version, for $arch"

# ADR-0015: without the admin's password hash the server refuses to start and names the variable. The container runs
# detached, with a deadline: on that very regression the server serves forever, which must fail the check, not hang
# it. DOCKER_TEST_REFUSAL_TIMEOUT (seconds) is for the script's own test.
refusal_timeout=${DOCKER_TEST_REFUSAL_TIMEOUT:-30}
docker run -d --name "$refusal" "$image" >/dev/null
running=true
for ((i = 0; i <= refusal_timeout; i++)); do
  running=$(docker inspect -f '{{.State.Running}}' "$refusal")
  [ "$running" = true ] || break
  ((i == refusal_timeout)) || sleep 1
done
[ "$running" != true ] ||
  fail "the server started without CASSETTA_ADMIN_PASSWORD_HASH (still running after ${refusal_timeout} s)"
code=$(docker inspect -f '{{.State.ExitCode}}' "$refusal")
out=$(docker logs "$refusal" 2>&1)
docker rm -f -v "$refusal" >/dev/null
[ "$code" -ne 0 ] || fail "the server started without CASSETTA_ADMIN_PASSWORD_HASH (exit code 0)"
[[ "$out" == *CASSETTA_ADMIN_PASSWORD_HASH* ]] || fail "the refusal doesn't name CASSETTA_ADMIN_PASSWORD_HASH: $out"
echo "docker-test: ok: refuses to start without CASSETTA_ADMIN_PASSWORD_HASH"

# A test-only hash (cheapest accepted argon2id parameters) of "e2e admin password, test only".
hash='$argon2id$v=19$m=19456,t=1,p=1$Y2Fzc2V0dGEtZTJlLXNhbHQ$+/4HKQGVsHjMdC0C36BrUxoVA2gTrgRtblr5boA66yE'
# A fresh anonymous volume at /data: empty, as on a first start. Secure cookies stay on (the default). The port is
# published on the loopback only, at a free port.
docker run -d --name "$name" --mount type=volume,dst=/data -p 127.0.0.1::8080 \
  -e "CASSETTA_ADMIN_PASSWORD_HASH=$hash" "$image" >/dev/null
healthy=false
for _ in $(seq 1 60); do
  status=$(docker inspect -f '{{.State.Health.Status}}' "$name")
  case "$status" in
    healthy) healthy=true; break ;;
    unhealthy) docker logs "$name" >&2; fail "the container is unhealthy" ;;
  esac
  if [ "$(docker inspect -f '{{.State.Running}}' "$name")" != true ]; then
    docker logs "$name" >&2; fail "the container exited"
  fi
  sleep 1
done
if [ "$healthy" != true ]; then
  docker logs "$name" >&2
  fail "not healthy after 60 s (status: $status)"
fi
echo "docker-test: ok: healthy on an empty /data"

port=$(docker port "$name" 8080/tcp | head -n 1)
port=${port##*:}
if ! (cd e2e && CASSETTA_DOCKER_URL="http://127.0.0.1:$port" npx playwright test -c playwright.docker.config.ts); then
  docker logs "$name" >&2
  fail "the Playwright smoke failed"
fi
echo "docker-test: ok: the Playwright smoke (setup → import → overview)"

# ADR-0019: the command docs/deploy.md backs up with, beside the running server. A backup's manifest is its last file, so a
# zip that has it, and whose files are whole, is complete. The smoke imported 3 listens.
backup=bin/docker-test-backup.zip
docker exec "$name" /cassetta backup >"$backup" || fail "cassetta backup failed in the container"
unzip -tqq "$backup" >/dev/null || fail "the backup isn't a whole zip"
unzip -p "$backup" manifest.json | grep -qE '"name":"listens[^}]*"records":3[,}]' || fail "the backup doesn't hold the 3 listens"
if out=$(docker exec -t "$name" /cassetta backup 2>&1); then fail "cassetta backup writes to a terminal"; fi
[[ "$out" == *terminal* ]] || fail "cassetta backup doesn't say why it refuses a terminal: ${out:0:200}"
echo "docker-test: ok: cassetta backup writes a complete backup, and none to a terminal"
