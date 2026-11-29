#!/usr/bin/env bash
set -euo pipefail
umask 022

if [[ ${1:-} == --help ]]; then
  echo "Usage: $0 [amd64|arm64] [output.zip]"
  exit 0
fi
arch=${1:-amd64}
case $arch in
  amd64|arm64) ;;
  *) echo 'Select amd64 or arm64 for the Linux server.' >&2; exit 2 ;;
esac
output=${2:-pkis-linux-$arch.zip}
if [[ $# -gt 2 || $output != *.zip ]]; then
  echo "Usage: $0 [amd64|arm64] [output.zip]" >&2
  exit 2
fi
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
output_dir=$(cd -- "$(dirname -- "$output")" && pwd)
output="$output_dir/$(basename -- "$output")"
tmp=$(mktemp -d)
pending=
trap 'rm -rf -- "$tmp"; if [[ -n $pending ]]; then rm -rf -- "$pending"; fi' EXIT
bundle="$tmp/pkis-deploy"
mkdir -p "$bundle" "$tmp/frontend"
cp -R "$root/frontend/"{src,demo,index.html,tsconfig.json,vite.config.ts,package.json,package-lock.json} "$tmp/frontend/"
(
  cd "$tmp/frontend"
  npm ci --no-audit --no-fund
  npm run build -- --outDir "$bundle/frontend"
)
(
  cd "$root/backend"
  GOOS=linux GOARCH="$arch" CGO_ENABLED=0 go build -trimpath -o "$bundle/server" ./cmd/server
)
cp -R "$root/backend/migrations" "$bundle/"
cp "$root/deploy/"{compose.yaml,nginx.conf,deploy.sh,README.md} "$bundle/"
printf '%s\n' "$arch" > "$bundle/architecture"
od -An -N16 -tx1 /dev/urandom | tr -d '[:space:]' > "$bundle/release"
chmod -R a+rX "$bundle"
pending=$(mktemp -d "$output_dir/.pkis-package.XXXXXX")
(cd "$tmp" && zip -q -r "$pending/bundle.zip" pkis-deploy)
mv -f -- "$pending/bundle.zip" "$output"
printf 'Archive: %s\n' "$output"
