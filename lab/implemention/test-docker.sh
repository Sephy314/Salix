#!/bin/sh
set -eu

cd "$(dirname "$0")"
if ! command -v docker >/dev/null 2>&1; then
  echo "docker CLI is required" >&2
  exit 127
fi
if ! docker compose version >/dev/null 2>&1; then
  echo "Docker Compose v2 plugin is required (docker compose)" >&2
  exit 127
fi
if ! docker info >/dev/null 2>&1; then
  echo "Docker daemon is not accessible; start Docker Engine and grant this user access to its socket/context" >&2
  exit 1
fi

cleanup() {
  docker compose -f compose.yaml -f compose.e2e.yaml down -v --remove-orphans >/dev/null 2>&1 || true
}
trap cleanup EXIT HUP INT TERM

docker compose -f compose.yaml -f compose.e2e.yaml down -v --remove-orphans
docker compose -f compose.yaml -f compose.e2e.yaml up --build --abort-on-container-exit --exit-code-from e2e-test e2e-test
