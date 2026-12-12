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
printf '%s\n' "$version" | grep -qx '3'

compose rm -sf mysql
compose up -d --wait mysql
version=$(compose run --rm -T migrate version 2>&1)
printf '%s\n' "$version" | grep -qx '3'

compose run --rm -T migrate down 1
compose run --rm -T migrate up
version=$(compose run --rm -T migrate version 2>&1)
printf '%s\n' "$version" | grep -qx '3'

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

digest=$(compose run --rm -T --no-deps frontend node --input-type=module -e '
  import { createHash } from "node:crypto";
  const login = (password) => fetch("http://backend:8080/api/sessions", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email: "alice@example.com", password }),
  });
  const rejected = await login("incorrect-password");
  if (rejected.status !== 401 || rejected.headers.has("set-cookie")) throw Error("incorrect credentials accepted");
  const accepted = await login("test-only-password");
  const cookie = accepted.headers.get("set-cookie");
  const token = cookie?.match(/^__Host-aquagraph_session=([^;]+)/)?.[1];
  if (accepted.status !== 204 || !token || !cookie.includes("HttpOnly") || !cookie.includes("Secure")) throw Error("expected a secure session cookie");
  console.log(createHash("sha256").update(token).digest("hex"));
')
stored_digest=$(compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql --batch --skip-column-names --user="$MYSQL_USER" "$MYSQL_DATABASE" --execute="SELECT LOWER(HEX(token_digest)) FROM account_sessions WHERE expires_at > UTC_TIMESTAMP()"')
test "$stored_digest" = "$digest"

compose run --rm -T --no-deps frontend node --input-type=module -e '
  const login = await fetch("http://backend:8080/api/sessions", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email: "alice@example.com", password: "test-only-password" }),
  });
  const cookie = login.headers.get("set-cookie")?.split(";")[0];
  if (login.status !== 204 || !cookie) throw Error("expected a second session");
  for (let attempt = 0; attempt < 2; attempt++) {
    const logout = await fetch("http://backend:8080/api/sessions/current", {
      method: "DELETE",
      headers: { Cookie: cookie },
    });
    if (logout.status !== 204 || !logout.headers.get("set-cookie")?.includes("Max-Age=0")) {
      throw Error("expected session cookie expiration");
    }
  }
'
remaining_digest=$(compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql --batch --skip-column-names --user="$MYSQL_USER" "$MYSQL_DATABASE" --execute="SELECT LOWER(HEX(token_digest)) FROM account_sessions"')
test "$remaining_digest" = "$digest"
