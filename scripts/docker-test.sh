#!/usr/bin/env bash
# make docker-test: build the image and check it (ADR-0020, ADR-0021). Needs Docker; run before every PR that touches
# the image. Asserts: a non-root user, a static binary, a HEALTHCHECK, and that a container on an empty /data becomes
# healthy, and the Playwright smoke (setup → import → overview, e2e/docker) against it.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

image=cassetta:docker-test
name=cassetta-docker-test-$$
fail() { echo "docker-test: FAIL: $*" >&2; exit 1; }

docker build --quiet --build-arg VERSION=docker-test -t "$image" . >/dev/null
echo "docker-test: built $image"

user=$(docker image inspect -f '{{.Config.User}}' "$image")
case "${user%%:*}" in
  "" | root | 0) fail "the image runs as root (User=\"$user\")" ;;
esac
echo "docker-test: ok: runs as $user"

healthcheck=$(docker image inspect -f '{{json .Config.Healthcheck}}' "$image")
[[ "$healthcheck" == *healthcheck* ]] || fail "no HEALTHCHECK running cassetta healthcheck (got $healthcheck)"
echo "docker-test: ok: HEALTHCHECK defined"

cid=$(docker create "$image")
mkdir -p bin
docker cp -q "$cid:/cassetta" bin/cassetta-docker-test
docker rm "$cid" >/dev/null
go version -m bin/cassetta-docker-test | grep -qE '^\s+build\s+CGO_ENABLED=0$' || fail "the binary is not static"
echo "docker-test: ok: static binary (CGO_ENABLED=0)"

cleanup() { docker rm -f -v "$name" >/dev/null 2>&1 || true; }
trap cleanup EXIT

# ADR-0015: without the admin's password hash the server refuses to start and names the variable.
set +e
out=$(docker run --rm "$image" 2>&1)
code=$?
set -e
[ "$code" -ne 0 ] || fail "the server started without CASSETTA_ADMIN_PASSWORD_HASH"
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
