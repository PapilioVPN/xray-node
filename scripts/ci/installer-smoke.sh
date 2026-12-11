#!/usr/bin/env bash
set -euo pipefail

installer=$1
archive=$2
fixture=$(mktemp -d)
destination=$fixture/install
hash=$(printf '%s' "$destination" | sha256sum)
project="papiliovpn-xray-node-${hash:0:12}"
socket=$destination/run/node.sock

container_id() {
  docker ps --all --quiet --filter "label=com.docker.compose.project=$project"
}
cleanup() {
  local container
  container=$(container_id)
  if [[ -n $container ]]; then docker rm -f "$container" >/dev/null; fi
  find "$fixture" -depth -delete
}
trap cleanup EXIT

tar -xOzf "$archive" xray-node/install.sh | cmp "$installer" -
bash -n "$installer"
mkdir "$destination"
cat > "$fixture/override.yml" <<'YAML'
services:
  xray-node:
    labels:
      org.papiliovpn.smoke: preserved
YAML
install -m 0444 "$fixture/override.yml" "$destination/compose.override.yml"

args=(--yes --directory "$destination")
run_install() {
  bash "$installer" "${args[@]}" --archive "$1"
}

run_install "$archive"
first=$(container_id)
test -n "$first"
test "$(docker inspect --format '{{.HostConfig.RestartPolicy.Name}}' "$first")" = unless-stopped
test "$(docker inspect --format '{{index .Config.Labels "org.papiliovpn.smoke"}}' "$first")" = preserved
before=$(< "$destination/current")
bash "$installer" "${args[@]}" > "$fixture/fast.log"
grep -F 'No download needed' "$fixture/fast.log"
run_install "$archive"
test "$(container_id)" = "$first"
test "$(< "$destination/current")" = "$before"
test "$(stat -c '%a' "$destination/install.log")" = 600
test "$(stat -c '%a' "$destination/run")" = 700
bash scripts/ci/smoke.sh "$destination/run"
docker restart "$first" >/dev/null
bash scripts/ci/smoke.sh "$destination/run"

name=${archive##*/}
mkdir "$fixture/rejected"
rejected=$fixture/rejected/$name
ln -s "$archive" "$rejected"
printf '%064d  %s\n' 0 "$name" > "$rejected.sha256"
if run_install "$rejected" > "$fixture/rejected.log" 2>&1; then
  printf 'Installer accepted an invalid checksum.\n' >&2
  exit 1
fi
grep -F 'SHA-256 mismatch' "$fixture/rejected.log"
test "$(container_id)" = "$first"

mkdir "$fixture/broken"
tar -xzf "$archive" -C "$fixture/broken" xray-node/{compose.yml,image-name,image.tar}
sed -i '/^    image:/a\    command: ["-invalid-flag"]' "$fixture/broken/xray-node/compose.yml"
(
  cd "$fixture/broken"
  tar -czf "$name" xray-node
  sha256sum "$name" > "$name.sha256"
)
if run_install "$fixture/broken/$name" > "$fixture/broken.log" 2>&1; then
  printf 'Installer accepted a deployment that failed to start.\n' >&2
  exit 1
fi
grep -F 'Restoring the previous container configuration' "$fixture/broken.log"
test "$(< "$destination/current")" = "$before"
cmp "$fixture/override.yml" "$destination/compose.override.yml"
test "$(stat -c '%a' "$destination/compose.override.yml")" = 444
bash scripts/ci/smoke.sh "$destination/run"
printf 'Installer verified a healthy deployment, fast rerun, preserved override, invalid checksum, restart, and rollback.\n'
