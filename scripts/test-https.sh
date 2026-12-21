#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

project="aquagraph-https-test-$$"
export AQUAGRAPH_HTTPS_PORT=0
export MYSQL_DATABASE=aquagraph MYSQL_USER=aquagraph
export MYSQL_PASSWORD="testUser${project##*-}" MYSQL_ROOT_PASSWORD="testRoot${project##*-}"
cert_dir=$(mktemp -d)
compose() {
  docker compose -p "$project" "$@"
}

cleanup() {
  compose --profile database down -v
  rm -rf "$cert_dir"
}
trap cleanup EXIT

compose up -d --wait mysql
compose run --rm -T migrate up
compose up --build -d nginx
for attempt in 1 2 3 4 5; do
  if compose cp nginx:/etc/nginx/certs/aquagraph.crt "$cert_dir/aquagraph.crt" 2>/dev/null; then
    break
  fi
  test "$attempt" -lt 5
  sleep 2
done
chmod 755 "$cert_dir"
chmod 644 "$cert_dir/aquagraph.crt"

result=$(docker run --rm --network "${project}_default" \
  --mount "type=bind,src=$cert_dir,dst=/certs,readonly" \
  curlimages/curl:8.17.0 --noproxy '*' --fail --silent --show-error \
  --retry 5 --retry-connrefused --cacert /certs/aquagraph.crt \
  --connect-to aquagraph.jp:443:nginx:443 https://aquagraph.jp/healthz)
test "$result" = ok

docker run --rm -i --network "${project}_default" \
  --mount "type=bind,src=$cert_dir,dst=/certs,readonly" \
  node:24-alpine node --input-type=module < scripts/https-user-flows.mjs
