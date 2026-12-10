#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

project="aquagraph-mysql-test-$$"
export MYSQL_DATABASE=aquagraph MYSQL_USER=aquagraph
export MYSQL_PASSWORD="testUser${project##*-}" MYSQL_ROOT_PASSWORD="testRoot${project##*-}"

compose() {
  docker compose -p "$project" "$@"
}

cleanup() {
  compose --profile database down -v
}
trap cleanup EXIT

compose up -d --wait mysql
compose run --rm -T migrate up
version=$(compose run --rm -T migrate version 2>&1)
printf '%s\n' "$version" | grep -qx '1'

compose rm -sf mysql
compose up -d --wait mysql
version=$(compose run --rm -T migrate version 2>&1)
printf '%s\n' "$version" | grep -qx '1'

compose run --rm -T migrate down 1
compose run --rm -T migrate up
version=$(compose run --rm -T migrate version 2>&1)
printf '%s\n' "$version" | grep -qx '1'
