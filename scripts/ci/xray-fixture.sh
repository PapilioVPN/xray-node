#!/usr/bin/env bash
set -euo pipefail

out=${1:?usage: xray-fixture.sh OUTPUT_DIRECTORY}
mkdir -p "$out"
out=$(cd "$out" && pwd)
asset=Xray-linux-64.zip
version=26.10.21
sha256=0eec3ed4163c273d8c8bf821f7d219e257921cf584aa3fb970715e458e631978
if [[ -n ${XRAY_FIXTURE_ZIP:-} ]]; then
  cp -- "$XRAY_FIXTURE_ZIP" "$out/$asset"
else
  curl -fsSL --retry 2 --max-time 60 -o "$out/$asset" \
    "https://github.com/XTLS/Xray-core/releases/download/v$version/$asset"
fi
printf '%s  %s\n' "$sha256" "$out/$asset" | sha256sum --check
unzip -o -q "$out/$asset" xray geoip.dat geosite.dat LICENSE -d "$out"
chmod 0755 "$out/xray"
"$out/xray" version | awk -v version="$version" 'NR == 1 { ok = ($2 == version) } END { exit !ok }'
