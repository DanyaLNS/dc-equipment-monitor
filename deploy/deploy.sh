#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")"
command=${1:-up}
case $command in
  up) [[ $# -le 1 ]] || exit 2 ;;
  create-user)
    if [[ $# -ne 3 || -z $2 || ( $3 != ADMIN && $3 != OBSERVER ) ]]; then
      echo "Usage: $0 create-user LOGIN ADMIN|OBSERVER" >&2
      exit 2
    fi ;;
  *) echo "Usage: $0 [up | create-user LOGIN ADMIN|OBSERVER]" >&2; exit 2 ;;
esac

if [[ ! -f architecture || ! -s release || ! -f server || ! -d migrations || ! -f frontend/index.html ]]; then
  echo 'Extract the complete deployment ZIP before running this script.' >&2
  exit 1
fi
arch=$(docker info --format '{{.OSType}}/{{.Architecture}}')
case $arch in
  linux/x86_64|linux/amd64) arch=amd64 ;;
  linux/aarch64|linux/arm64) arch=arm64 ;;
  *) printf 'Unsupported Docker host: %s\n' "$arch" >&2; exit 1 ;;
esac
if [[ $(cat architecture) != "$arch" ]]; then
  printf 'This Docker host needs the linux/%s archive.\n' "$arch" >&2
  exit 1
fi
chmod a+x server

state=.deploy.env
if [[ ! -f $state ]]; then
  temporary=$(mktemp .deploy.env.XXXXXX)
  trap 'rm -f -- "$temporary"' EXIT
  password=$(od -An -N32 -tx1 /dev/urandom | tr -d '[:space:]')
  printf 'POSTGRES_PASSWORD=%s\n' "$password" > "$temporary"
  if ! ln -- "$temporary" "$state" 2>/dev/null && [[ ! -f $state ]]; then
    echo 'Could not save the database password.' >&2
    exit 1
  fi
  rm -f -- "$temporary"
  trap - EXIT
fi
unset POSTGRES_PASSWORD
PKIS_RELEASE=$(cat release)
export PKIS_RELEASE
compose=(docker compose --project-name "${COMPOSE_PROJECT_NAME:-pkis}" --env-file "$state" -f compose.yaml)
if [[ $command == create-user ]]; then
  read -r -s -p 'Password: ' password
  printf '\n'
  if [[ -z $password ]]; then
    echo 'Password must not be empty.' >&2
    exit 2
  fi
  "${compose[@]}" exec -T backend /app/server create-user "$2" "$password" "$3"
else
  "${compose[@]}" up --detach --wait --wait-timeout 120
  "${compose[@]}" ps
fi
