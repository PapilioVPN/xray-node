#!/usr/bin/env bash
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"
out=${1:-dist}
mkdir -p "$out"
out=$(cd "$out" && pwd)
work=$(mktemp -d)
image=''
pid=''
cleanup() {
  if [[ -n $pid ]]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi
  if [[ -n $image ]]; then docker image rm "$image" >/dev/null 2>&1 || true; fi
  find "$work" -depth -delete
}
trap cleanup EXIT
export GOWORK=off
[[ $(uname -s)/$(uname -m) == Linux/x86_64 ]]
app="$work/xray-node"
mkdir -p "$app/bin" "$app/share/xray"
bash scripts/ci/xray-fixture.sh "$work/fixture"
install -m 0755 "$work/fixture/xray" "$app/bin/xray"
cp "$work/fixture"/{geoip.dat,geosite.dat} "$app/share/xray/"
cp "$work/fixture/LICENSE" "$app/Xray-LICENSE"
cp LICENSE "$app/"
install -m 0755 deploy/run.sh "$app/run.sh"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$app/bin/xray-node" ./cmd/xray-node
version=$("$app/bin/xray-node" -version)
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]]
base="xray-node-$version-linux-amd64"
published="ghcr.io/papiliovpn/xray-node:$version"
image="papiliovpn/xray-node:$version-${work##*.}"
(
  cd "$app"
  sha256sum bin/{xray-node,xray} share/xray/{geoip.dat,geosite.dat} LICENSE Xray-LICENSE run.sh > MANIFEST.sha256
)
sed "s/^release_version='' .*/release_version='$version'/" install.sh > "$out/$base-install.sh"
chmod 0755 "$out/$base-install.sh"
tar -czf "$out/$base-native.tar.gz" -C "$work" xray-node
(cd "$out" && sha256sum "$base-native.tar.gz" > "$base-native.tar.gz.sha256")
mkdir "$work/native"
tar -xzf "$out/$base-native.tar.gz" -C "$work/native"
(cd "$work/native/xray-node" && sha256sum --check MANIFEST.sha256)
XRAY_NODE_RUN_DIR="$work/native-run" "$work/native/xray-node/run.sh" > "$work/native.log" 2>&1 &
pid=$!
bash scripts/ci/smoke.sh "$work/native-run"
kill "$pid"
wait "$pid"
pid=''

cp deploy/compose.yml "$app/compose.yml"
cp "$out/$base-install.sh" "$app/install.sh"
printf 'XRAY_NODE_IMAGE=%s\n' "$published" > "$app/.env"
# Package the trust store available on the build runner without downloading a runtime base image.
cp /etc/ssl/certs/ca-certificates.crt "$work/"
cat > "$work/.dockerignore" <<'IGNORE'
**
!ca-certificates.crt
!xray-node
!xray-node/bin
!xray-node/bin/*
!xray-node/share
!xray-node/share/xray
!xray-node/share/xray/*
IGNORE
docker build -f deploy/Dockerfile -t "$image" \
  --label "org.opencontainers.image.revision=$(git rev-parse HEAD)" \
  --label "org.opencontainers.image.version=$version" "$work"
docker save -o "$app/image.tar" "$image"
printf '%s\n' "$image" > "$app/image-name"
tar -czf "$out/$base.tar.gz" -C "$work" \
  xray-node/{bin/xray-node,compose.yml,.env,install.sh,image-name,image.tar,LICENSE}
tar -czf "$out/$base-compose.tar.gz" -C "$work" xray-node/compose.yml xray-node/.env xray-node/LICENSE
(
  cd "$out"
  for file in "$base.tar.gz" "$base-compose.tar.gz" "$base-install.sh"; do
    sha256sum "$file" > "$file.sha256"
  done
  sha256sum --check "$base"*.sha256
)
bash scripts/ci/installer-smoke.sh "$out/$base-install.sh" "$out/$base.tar.gz"
if [[ -n ${GITHUB_OUTPUT:-} ]]; then
  printf 'name=%s\n' "$base" >> "$GITHUB_OUTPUT"
fi
