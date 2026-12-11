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
printf '%s\n' "$version" | grep -qx '2'

compose rm -sf mysql
compose up -d --wait mysql
version=$(compose run --rm -T migrate version 2>&1)
printf '%s\n' "$version" | grep -qx '2'

compose run --rm -T migrate down 1
compose run --rm -T migrate up
version=$(compose run --rm -T migrate version 2>&1)
printf '%s\n' "$version" | grep -qx '2'

compose up --build -d backend
compose run --build --rm -T --no-deps frontend node -e '
  const expected = [201, 409];
  for (const email of ["alice@example.com", "ALICE@example.com"]) {
    const response = await fetch("http://backend:8080/api/accounts", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email, password: "test-only-password" }),
    });
    if (response.status !== expected.shift()) throw Error("unexpected status: " + response.status);
  }'
stored=$(compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql --batch --skip-column-names --user="$MYSQL_USER" "$MYSQL_DATABASE" --execute="SELECT email, password_hash FROM accounts"')
printf '%s\n' "$stored" | grep -Eq '^alice@example[.]com[[:space:]]pbkdf2-sha256\$600000\$[A-Za-z0-9+/]+\$[A-Za-z0-9+/]+$'
