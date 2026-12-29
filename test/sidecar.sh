#!/bin/sh
# Runs both images as a sidecar and checks that traffic to the app's port goes through Vache
set -eu

image="${IMAGE:-ghcr.io/mfamador/vache}"
tag="${VERSION:-dev}"
id="vache-sidecar-$$"

cleanup() {
	docker rm -f "$id-vache" "$id-app" "$id-client" >/dev/null 2>&1 || true
	docker network rm "$id" >/dev/null 2>&1 || true
}
trap cleanup EXIT

init() { docker run --rm --network "container:$id-app" --cap-add NET_ADMIN "$@"; }
fetch() { docker exec "$id-client" wget -qSO /dev/null "http://$id-app:3000$1" 2>&1; }
fail() { echo "FAIL: $1" >&2; docker logs "$id-vache" >&2 || true; exit 1; }

docker network create "$id" >/dev/null
docker run -d --name "$id-app" --network "$id" busybox:stable sh -c 'mkdir /www && echo ok >/www/index.html && httpd -f -p 3000 -h /www' >/dev/null
docker run -d --name "$id-client" --network "$id" busybox:stable sleep 300 >/dev/null

# Twice: a restarted init container must not add the rule again
for _ in 1 2; do init -e PROXY_UPSTREAM_PORT=3000 -e SERVER_PORT=9090 "$image-init:$tag"; done
rules="$(init --entrypoint iptables "$image-init:$tag" -t nat -S PREROUTING | grep -c 'dport 3000 -j REDIRECT --to-ports 9090')"
[ "$rules" = 1 ] || fail "$rules redirect rules, want 1"

docker run -d --name "$id-vache" --network "container:$id-app" \
	-e PROXY_UPSTREAM_PORT=3000 -e SERVER_PORT=9090 "$image:$tag" >/dev/null

n=0
until fetch /vache/healthz | grep -q ' 204 '; do
	n=$((n + 1))
	[ "$n" -lt 50 ] || fail "Vache is not reachable through the app's port"
	sleep 0.2
done
fetch / | grep -q 'X-Vache: miss' || fail "first request is not a miss"
sleep 0.5
fetch / | grep -q 'X-Vache: hit' || fail "second request is not a hit"

if docker run --rm -e SERVER_PORT=abc "$image-init:$tag" 2>/dev/null; then fail "invalid port accepted"; fi
if docker run --rm -e SERVER_PORT=8000 "$image-init:$tag" 2>/dev/null; then fail "equal ports accepted"; fi
echo "sidecar OK"
