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
printf '%s\n' "$version" | grep -qx '11'

compose rm -sf mysql
compose up -d --wait mysql
version=$(compose run --rm -T migrate version 2>&1)
printf '%s\n' "$version" | grep -qx '11'

compose run --rm -T migrate down 1
compose run --rm -T migrate up
version=$(compose run --rm -T migrate version 2>&1)
printf '%s\n' "$version" | grep -qx '11'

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
  const profile = (headers = {}, options = {}) => fetch("http://backend:8080/api/profile/display-name", { ...options, headers });
  if ((await profile()).status !== 401) throw Error("anonymous profile read should fail");
  const update = (displayName, headers = {}) => profile({ "Content-Type": "application/json", ...headers }, {
    method: "PUT",
    body: JSON.stringify({ displayName }),
  });
  if ((await update("Anonymous")).status !== 401) throw Error("anonymous update should fail");
  const avatar = (headers, body) => fetch("http://backend:8080/api/profile/avatar", {
    headers, method: body ? "PUT" : "GET", body,
  });
  const owner = { Cookie: cookie };
  const webp = Buffer.from("UklGRh4AAABXRUJQVlA4TBEAAAAvAUAAEAdQlFKUp3+BiOh/AAA=", "base64");
  if ((await avatar()).status !== 401 || (await avatar(owner)).status !== 204) throw Error("optional avatar");
  if ((await avatar({ ...owner, Origin: "https://example.org" }, webp)).status !== 403) throw Error("cross-origin avatar");
  if ((await avatar(owner, webp)).status !== 204) throw Error("avatar upload");
  if ((await avatar(owner, "bad")).status !== 400) throw Error("invalid avatar");
  const image = await avatar(owner);
  if (image.status !== 200 || image.headers.get("content-type") !== "image/png") throw Error("avatar read");
  if ((await avatar(owner, await image.arrayBuffer())).status !== 204) throw Error("avatar replacement");
  const initial = await profile({ Cookie: cookie });
  if (initial.status !== 200 || (await initial.json()).displayName !== "") throw Error("expected an empty initial display name");
  if ((await update(" ", { Cookie: cookie })).status !== 400) throw Error("blank display name should fail");
  if ((await update("Aquarium", { Cookie: cookie, Origin: "https://example.org" })).status !== 403) throw Error("cross-origin update should fail");
  for (let attempt = 0; attempt < 2; attempt++) {
    if ((await update("  アクア  ", { Cookie: cookie })).status !== 204) throw Error("expected an idempotent update");
  }
  const saved = await profile({ Cookie: cookie });
  if (saved.status !== 200 || (await saved.json()).displayName !== "アクア") throw Error("expected the normalized display name");

  for (let attempt = 0; attempt < 2; attempt++) {
    const logout = await fetch("http://backend:8080/api/sessions/current", {
      method: "DELETE",
      headers: { Cookie: cookie },
    });
    if (logout.status !== 204 || !logout.headers.get("set-cookie")?.includes("Max-Age=0")) {
      throw Error("expected session cookie expiration");
    }
  }
  if ((await update("Revoked", { Cookie: cookie })).status !== 401) throw Error("revoked session update should fail");
  if ((await profile({ Cookie: cookie })).status !== 401) throw Error("revoked session read should fail");
'
remaining_digest=$(compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql --batch --skip-column-names --user="$MYSQL_USER" "$MYSQL_DATABASE" --execute="SELECT LOWER(HEX(token_digest)) FROM account_sessions"')
test "$remaining_digest" = "$digest"

compose run --rm -T --no-deps frontend node --input-type=module -e '
  const login = await fetch("http://backend:8080/api/sessions", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email: "alice@example.com", password: "test-only-password" }),
  });
  const cookie = login.headers.get("set-cookie")?.split(";")[0];
  if (login.status !== 204 || !cookie) throw Error("login required for test");
  const draft = { name: "  Reef  ", waterType: "saltwater", startedOn: "2026-01-02" };
  const register = (data, headers = {}) => fetch("http://backend:8080/api/tanks", {
    method: "POST",
    headers: { "Content-Type": "application/json", ...headers },
    body: JSON.stringify(data),
  });
  if ((await register(draft)).status !== 401) throw Error("anonymous registration accepted");
  if ((await register({ ...draft, ownerId: "100" }, { Cookie: cookie })).status !== 400) throw Error("client owner override accepted");
  if ((await register({ ...draft, size: { widthCm: 60 } }, { Cookie: cookie })).status !== 400) throw Error("partial size accepted");
  const reef = await register({ ...draft, size: { widthCm: 60.5, depthCm: 30, heightCm: 36 } }, { Cookie: cookie });
  if (reef.status !== 201 || !(/^\d+$/).test((await reef.json()).id)) throw Error("expected a registered reef");
  if ((await register({ ...draft, name: "Planted", waterType: "freshwater" }, { Cookie: cookie })).status !== 201) throw Error("expected a second tank without dimensions");
'
tanks=$(compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql --batch --skip-column-names --user="$MYSQL_USER" "$MYSQL_DATABASE" --execute="SELECT CONCAT_WS(CHAR(124), email, name, water_type, started_on, visibility, IFNULL(CAST(width_cm AS CHAR), CHAR(45)), IFNULL(CAST(depth_cm AS CHAR), CHAR(45)), IFNULL(CAST(height_cm AS CHAR), CHAR(45))) FROM tanks JOIN accounts ON accounts.id = tanks.owner_id ORDER BY tanks.id"')
printf '%s\n' "$tanks" | grep -Fxq 'alice@example.com|Reef|saltwater|2026-01-02|private|60.50|30.00|36.00'
printf '%s\n' "$tanks" | grep -Fxq 'alice@example.com|Planted|freshwater|2026-01-02|private|-|-|-'

compose run --rm -T --no-deps frontend node --input-type=module -e '
  const base = "http://backend:8080";
  const credentials = (email) => ({
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email, password: "test-only-password" }),
  });
  const login = async (email) => {
    const response = await fetch(base + "/api/sessions", credentials(email));
    const cookie = response.headers.get("set-cookie")?.split(";")[0];
    if (response.status !== 204 || !cookie) throw Error("login required for test");
    return { Cookie: cookie };
  };
  const list = (headers) => fetch(base + "/api/tanks", { headers });
  if ((await list()).status !== 401) throw Error("anonymous list was allowed");
  const aliceHeaders = await login("alice@example.com");
  const alice = await list(aliceHeaders);
  const own = alice.status === 200 ? await alice.json() : [];
  if (own.map((tank) => tank.name).join(",") !== "Planted,Reef" || own.some((tank) => tank.visibility !== "private")) {
    throw Error("expected the owners private tanks, newest first");
  }
  if ((await fetch(base + "/api/accounts", credentials("bob@example.com"))).status !== 201) throw Error("second account required for test");
  const bobHeaders = await login("bob@example.com");
  const bob = await list(bobHeaders);
  if (bob.status !== 200 || JSON.stringify(await bob.json()) !== "[]") throw Error("empty list expected for another account");
  const detail = (id, headers) => fetch(base + "/api/tanks/" + id, { headers });
  const response = await detail(own[1].id, aliceHeaders);
  if (response.status !== 200) throw Error("owner detail expected");
  const reef = await response.json();
  if (reef.name !== "Reef" || reef.startedOn !== "2026-01-02" || reef.size?.widthCm !== 60.5 || !Number.isInteger(reef.elapsedDays)) {
    throw Error("expected saved tank details and elapsed days");
  }
  if ((await detail(own[1].id, bobHeaders)).status !== 404) throw Error("another account must not access detail");
  if ((await detail(own[1].id)).status !== 401) throw Error("anonymous detail was allowed");
  if ((await detail("9223372036854775807", aliceHeaders)).status !== 404) throw Error("missing tank should return 404");
  const update = (input, headers) => fetch(base + "/api/tanks/" + reef.id, {
    method: "PUT",
    headers: { "Content-Type": "application/json", ...headers },
    body: JSON.stringify(input),
  });
  const edited = { name: "Reef revised", description: "Corrected date", waterType: "saltwater", startedOn: "2026-01-03", size: null };
  if ((await update(edited)).status !== 401) throw Error("anonymous tank update accepted");
  if ((await update(edited, bobHeaders)).status !== 404) throw Error("another user edited a tank");
  if ((await update({ ...edited, visibility: "public" }, aliceHeaders)).status !== 400) throw Error("visibility override accepted");
  if ((await update({ ...edited, startedOn: "2026-02-30" }, aliceHeaders)).status !== 400) throw Error("invalid date accepted");
  if ((await update(edited, aliceHeaders)).status !== 204 || (await update(edited, aliceHeaders)).status !== 204) {
    throw Error("owner should be able to replace tank details repeatedly");
  }
  const revised = await (await detail(reef.id, aliceHeaders)).json();
  if (revised.name !== edited.name || revised.startedOn !== edited.startedOn || revised.description !== edited.description ||
      revised.size !== null || revised.visibility !== "private" || !Number.isInteger(revised.elapsedDays)) {
    throw Error("tank edit did not preserve visibility or update basic fields");
  }
  const setVisibility = (visibility, headers) => fetch(base + "/api/tanks/" + reef.id + "/visibility", {
    method: "PUT",
    headers: { "Content-Type": "application/json", ...headers },
    body: JSON.stringify({ visibility }),
  });
  if ((await setVisibility("public")).status !== 401) throw Error("anonymous visibility update accepted");
  if ((await setVisibility("public", bobHeaders)).status !== 404) throw Error("another user changed visibility");
  if ((await setVisibility("listed", aliceHeaders)).status !== 400) throw Error("invalid visibility accepted");
  if ((await setVisibility("public", { ...aliceHeaders, Origin: "https://example.org" })).status !== 403) throw Error("cross-origin visibility update accepted");
  if ((await setVisibility("public", aliceHeaders)).status !== 204 || (await setVisibility("public", aliceHeaders)).status !== 204) {
    throw Error("expected an idempotent visibility update");
  }
  if ((await (await detail(reef.id, aliceHeaders)).json()).visibility !== "public") throw Error("expected public tank");
  if ((await setVisibility("private", aliceHeaders)).status !== 204) throw Error("expected private update");
  if ((await (await detail(reef.id, aliceHeaders)).json()).visibility !== "private") throw Error("expected private tank");
  const remove = (headers) => fetch(base + "/api/tanks/" + reef.id, { method: "DELETE", headers });
  if ((await remove()).status !== 401) throw Error("anonymous tank deletion accepted");
  if ((await remove(bobHeaders)).status !== 404) throw Error("another user deleted a tank");
  if ((await remove({ ...aliceHeaders, Origin: "https://example.org" })).status !== 403) throw Error("cross-origin deletion accepted");
  if ((await remove(aliceHeaders)).status !== 204) throw Error("owner deletion failed");
  if ((await remove(aliceHeaders)).status !== 404 || (await detail(reef.id, aliceHeaders)).status !== 404) {
    throw Error("deleted tank is still accessible");
  }
  if ((await update(edited, aliceHeaders)).status !== 404 || (await setVisibility("public", aliceHeaders)).status !== 404) {
    throw Error("deleted tank is still editable");
  }
  const after = await list(aliceHeaders);
  if (after.status !== 200 || (await after.json()).map((tank) => tank.name).join(",") !== "Planted") {
    throw Error("deleted tank remains in the owner list");
  }
  const add = (tankId, payload, headers) => fetch(base + "/api/tanks/" + tankId + "/components", {
    method: "POST",
    headers: { "Content-Type": "application/json", ...headers },
    body: JSON.stringify(payload),
  });
  const components = (tankId, headers) => fetch(base + "/api/tanks/" + tankId + "/components", { headers });
  if ((await components(own[0].id)).status !== 401) throw Error("anonymous component listing accepted");
  if ((await components(own[0].id, bobHeaders)).status !== 404) throw Error("non-owner listed components");
  if ((await components(reef.id, aliceHeaders)).status !== 404) throw Error("listed components of deleted tank");
  const empty = await components(own[0].id, aliceHeaders);
  if (empty.status !== 200 || JSON.stringify(await empty.json()) !== "[]") throw Error("expected an empty component list");
  const emptyHistory = await fetch(base + "/api/tanks/" + own[0].id + "/component-history", { headers: aliceHeaders });
  if (emptyHistory.status !== 200 || JSON.stringify(await emptyHistory.json()) !== "[]") throw Error("expected an empty component history");

  const item = { category: "plant", name: "  Anubias  ", memo: "  on driftwood  " };
  if ((await add(own[0].id, item)).status !== 401) throw Error("anonymous component addition accepted");
  if ((await add(own[0].id, item, bobHeaders)).status !== 404) throw Error("non-owner added a component");
  if ((await add(reef.id, item, aliceHeaders)).status !== 404) throw Error("added a component to deleted tank");
  if ((await add(own[0].id, { ...item, category: "unknown" }, aliceHeaders)).status !== 400) throw Error("invalid category accepted");
  const created = await add(own[0].id, item, aliceHeaders);
  if (created.status !== 201) throw Error("component was not added");
  const newItem = await created.json();
  const current = await components(own[0].id, aliceHeaders);
  const rows = await current.json();
  if (current.status !== 200 || rows.length !== 1 || rows[0].id !== newItem.id ||
      rows[0].category !== "plant" || rows[0].name !== "Anubias" || rows[0].memo !== "on driftwood") {
    throw Error("expected the current component and memo");
  }
  const editComponent = (data, headers, componentId = newItem.id) => fetch(
    base + "/api/tanks/" + own[0].id + "/components/" + componentId,
    { method: "PUT", headers: { "Content-Type": "application/json", ...headers }, body: JSON.stringify(data) },
  );
  const change = { category: "plant", name: "Anubias nana", memo: "" };
  if ((await editComponent(change)).status !== 401) throw Error("anonymous component edit accepted");
  if ((await editComponent(change, bobHeaders)).status !== 404) throw Error("non-owner edited a component");
  if ((await editComponent(change, aliceHeaders, "9223372036854775807")).status !== 404) throw Error("missing component accepted");
  if ((await editComponent({ ...change, name: " " }, aliceHeaders)).status !== 400) throw Error("blank name accepted");
  if ((await editComponent(change, aliceHeaders)).status !== 204 ||
      (await editComponent(change, aliceHeaders)).status !== 204) throw Error("component edit failed");
  const editedComponents = await (await components(own[0].id, aliceHeaders)).json();
  if (editedComponents[0]?.name !== change.name || editedComponents[0]?.memo !== "") throw Error("component edit not reflected");




'

deleted=$(compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql --batch --skip-column-names --user="$MYSQL_USER" "$MYSQL_DATABASE" --execute="SELECT COUNT(*) FROM tanks WHERE deleted_at IS NOT NULL"')
test "$deleted" = 1

component=$(compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql --batch --skip-column-names --user="$MYSQL_USER" "$MYSQL_DATABASE"' <<'SQL'
SELECT COUNT(*)
FROM tank_components AS item
JOIN tank_component_changes AS history ON item.id = history.component_id AND item.tank_id = history.tank_id
WHERE item.category = 'plant' AND item.name = 'Anubias nana' AND item.memo = ''
  AND history.action = 'added' AND history.before_snapshot IS NULL
  AND history.after_snapshot = JSON_OBJECT('category', 'plant', 'name', 'Anubias', 'memo', 'on driftwood');
SQL
)
test "$component" = 1

updated=$(compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql --batch --skip-column-names --user="$MYSQL_USER" "$MYSQL_DATABASE"' <<'SQL'
SELECT COUNT(*)
FROM tank_component_changes
WHERE action = 'updated'
  AND before_snapshot = JSON_OBJECT('category', 'plant', 'name', 'Anubias', 'memo', 'on driftwood')
  AND after_snapshot = JSON_OBJECT('category', 'plant', 'name', 'Anubias nana', 'memo', '');
SQL
)
test "$updated" = 1

compose run --rm -T --no-deps frontend node --input-type=module -e '
  const base = "http://backend:8080";
  const login = async (email) => {
    const response = await fetch(base + "/api/sessions", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email, password: "test-only-password" }),
    });
    const cookie = response.headers.get("set-cookie")?.split(";")[0];
    if (response.status !== 204 || !cookie) throw Error("expected a session");
    return { Cookie: cookie };
  };
  const owner = await login("alice@example.com");
  const other = await login("bob@example.com");
  const [tank] = await (await fetch(base + "/api/tanks", { headers: owner })).json();
  const path = base + "/api/tanks/" + tank.id + "/components";
  const [item] = await (await fetch(path, { headers: owner })).json();
  const remove = (headers) => fetch(path + "/" + item.id, { method: "DELETE", headers });
  if ((await remove()).status !== 401 || (await remove(other)).status !== 404) throw Error("unauthorized component deletion accepted");
  if ((await remove({ ...owner, Origin: "https://example.org" })).status !== 403) throw Error("cross-origin deletion accepted");
  if ((await remove(owner)).status !== 204 || (await remove(owner)).status !== 404) throw Error("component removal failed");
  const current = await fetch(path, { headers: owner });
  if (current.status !== 200 || JSON.stringify(await current.json()) !== "[]") throw Error("component remains in current list");
  const historyPath = base + "/api/tanks/" + tank.id + "/component-history";
  if ((await fetch(historyPath)).status !== 401) throw Error("anonymous user accessed component history");
  const visibility = await fetch(base + "/api/tanks/" + tank.id + "/visibility", {
    method: "PUT", headers: { ...owner, "Content-Type": "application/json" }, body: JSON.stringify({ visibility: "public" }),
  });
  if (visibility.status !== 204 || (await fetch(historyPath, { headers: other })).status !== 404) {
    throw Error("public tank history should stay owner-only");
  }
  const response = await fetch(historyPath, { headers: owner });
  const changes = await response.json();
  if (response.status !== 200 || changes.map((change) => change.action).join(",") !== "removed,updated,added" ||
      changes.some((change) => change.componentId !== item.id || !Number.isFinite(Date.parse(change.changedAt))) ||
      changes[0].before?.name !== "Anubias nana" || changes[0].after !== null ||
      changes[1].before?.name !== "Anubias" || changes[1].after?.name !== "Anubias nana" ||
      changes[2].before !== null || changes[2].after?.memo !== "on driftwood") {
    throw Error("history should retain add, edit and deleted snapshots in newest-first order");
  }

'
removed=$(compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql --batch --skip-column-names --user="$MYSQL_USER" "$MYSQL_DATABASE"' <<'SQL'
SELECT COUNT(*)
FROM tank_component_changes AS history
LEFT JOIN tank_components AS item ON item.id = history.component_id
WHERE history.action = 'removed' AND item.id IS NULL
  AND history.before_snapshot = JSON_OBJECT('category', 'plant', 'name', 'Anubias nana', 'memo', '')
  AND history.after_snapshot IS NULL;
SQL
)
test "$removed" = 1

compose run --rm -T --no-deps frontend node --input-type=module -e '
  const base = "http://backend:8080";
  const login = async (email) => {
    const response = await fetch(base + "/api/sessions", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email, password: "test-only-password" }),
    });
    const cookie = response.headers.get("set-cookie")?.split(";")[0];
    if (response.status !== 204 || !cookie) throw Error("expected a session");
    return { Cookie: cookie };
  };
  const owner = await login("alice@example.com");
  const other = await login("bob@example.com");
  const [tank] = await (await fetch(base + "/api/tanks", { headers: owner })).json();
  const publicTanks = (headers) => fetch(base + "/api/tanks/public", { headers });
  if ((await publicTanks()).status !== 401) throw Error("anonymous public list accepted");
  const publicResponse = await publicTanks(other);
  const publicRows = await publicResponse.json();
  if (publicResponse.status !== 200 || publicRows.length !== 1 || publicRows[0].id !== tank.id ||
      publicRows[0].visibility !== "public") throw Error("expected only the public tank");
  const publicDetailPath = base + "/api/public/tanks/" + tank.id;
  const publicDetails = (headers) => fetch(publicDetailPath, { headers });
  const publicComponents = (headers) => fetch(publicDetailPath + "/components", { headers });
  if ((await publicDetails()).status !== 401 || (await publicComponents()).status !== 401) {
    throw Error("anonymous public water tank detail accepted");
  }
  const visible = await publicDetails(other);
  if (visible.status !== 200 || (await visible.json()).name !== "Planted") throw Error("public tank detail missing");
  const addPublicComponent = await fetch(base + "/api/tanks/" + tank.id + "/components", {
    method: "POST", headers: { ...owner, "Content-Type": "application/json" },
    body: JSON.stringify({ category: "plant", name: "Java fern", kind: "fern", quantity: "1.5", unit: "kg" }),
  });
  const publicItems = await publicComponents(other);
  const plant = (await publicItems.json())[0];
  if (plant?.kind !== "fern" || plant.quantity !== "1.5" || plant.unit !== "kg") throw Error("missing component fields");
  if (addPublicComponent.status !== 201 || publicItems.status !== 200 || plant?.name !== "Java fern") {
    throw Error("current public components missing");
  }


  const path = base + "/api/tanks/" + tank.id + "/records";
  const timeline = (headers) => fetch(path, { headers });
  const publicTimeline = (headers) => fetch(publicDetailPath + "/records", { headers });
  if ((await publicTimeline()).status !== 401) throw Error("anonymous public timeline accepted");

  const empty = await timeline(owner);
  if (empty.status !== 200 || JSON.stringify(await empty.json()) !== "[]") throw Error("expected an empty timeline");
  if ((await timeline()).status !== 401 || (await timeline(other)).status !== 404) throw Error("unauthorized timeline access allowed");
  const photo = Buffer.from("UklGRh4AAABXRUJQVlA4TBEAAAAvAUAAEAdQlFKUp3+BiOh/AAA=", "base64");
  const post = (headers, date = "2026-01-04", bytes = photo, comment = "  first growth photo  ") => {
    const body = new FormData();
    body.set("photographedOn", date);
    body.set("comment", comment);
    body.set("photo", new Blob([bytes], { type: "image/webp" }), "photo.webp");
    return fetch(path, { method: "POST", headers, body });
  };
  if ((await post()).status !== 401 || (await post(other)).status !== 404) throw Error("unauthorized growth post accepted");
  if ((await post(owner, "2026-02-30")).status !== 400 || (await post(owner, "2026-01-04", Buffer.from("bad"))).status !== 400) {
    throw Error("invalid growth record accepted");
  }
  const initialList = await fetch(base + "/api/tanks", { headers: owner });
  if (initialList.status !== 200) throw Error("tank list unavailable");
  const initialCard = (await initialList.json()).find((entry) => entry.id === tank.id);
  if (!initialCard || initialCard.latestRecordId !== undefined) {
    throw Error("a tank without growth records must omit the cover record ID");
  }
  const created = await post(owner);
  if (created.status !== 201) throw Error("growth record not created");
  const record = await created.json();
  if (!record.id) throw Error("growth record ID missing");
  const older = await post(owner, "2025-12-31", photo, "older photo");
  const sameDay = await post(owner, "2026-01-04", photo, "same-day photo");
  if (older.status !== 201 || sameDay.status !== 201) throw Error("expected additional growth records");
  const result = await timeline(owner);
  const entries = await result.json();
  if (result.status !== 200 || entries.map((entry) => entry.comment).join(",") !== "same-day photo,first growth photo,older photo" ||
      entries[1].id !== record.id || entries[2].photographedOn !== "2025-12-31") {
    throw Error("growth timeline must be sorted by date then newest entry");
  }
  const compare = (before, after, headers, publicView = false) => {
    const root = publicView ? publicDetailPath : base + "/api/tanks/" + tank.id;
    return fetch(root + "/comparison?" + new URLSearchParams({ before, after }), { headers });
  };
  if ((await compare(record.id, entries[0].id)).status !== 401) throw Error("anonymous comparison accepted");
  if ((await compare(record.id, record.id, owner)).status !== 400) throw Error("duplicate comparison photo accepted");
  const sameDayComparison = await compare(record.id, entries[0].id, other, true);
  if (sameDayComparison.status !== 200 || (await sameDayComparison.json()).days !== 0) throw Error("same-day comparison should be zero");
  const difference = await compare(record.id, entries[2].id, owner);
  const compared = await difference.json();
  if (difference.status !== 200 || compared.days !== 4 || compared.before.id !== entries[2].id ||
      compared.after.photographedOn !== "2026-01-04") throw Error("incorrect comparison dates or day count");
  if ((await compare(record.id, "9223372036854775807", owner)).status !== 404) throw Error("unknown photo was compared");
  const publicRecords = await publicTimeline(other);
  if (publicRecords.status !== 200 || (await publicRecords.json()).map((entry) => entry.id).join(",") !== entries.map((entry) => entry.id).join(",")) {
    throw Error("expected the same visible growth records on the public timeline");
  }

  const listedTank = async (response) => {
    if (response.status !== 200) throw Error("tank list unavailable");
    return (await response.json()).find((entry) => entry.id === tank.id);
  };
  const ownList = () => fetch(base + "/api/tanks", { headers: owner });
  const ownCard = await listedTank(await ownList());
  const publicCard = await listedTank(await publicTanks(other));
  if (ownCard?.latestRecordId !== entries[0].id || publicCard?.latestRecordId !== entries[0].id ||
      !Number.isInteger(ownCard.elapsedDays) || publicCard.elapsedDays !== ownCard.elapsedDays) {
    throw Error("tank list must include elapsed days and the latest visible record");
  }

  const photoPath = path + "/" + record.id + "/photo";
  const readPhoto = (headers, method = "GET") => fetch(photoPath, { headers, method });
  if ((await readPhoto()).status !== 401) throw Error("anonymous photo access allowed");
  const sharedPhoto = await readPhoto(other);
  if (sharedPhoto.status !== 200 || sharedPhoto.headers.get("content-type") !== "image/png" ||
      !sharedPhoto.headers.get("cache-control")?.includes("no-store") ||
      Buffer.from(await sharedPhoto.arrayBuffer()).subarray(0, 8).toString("hex") !== "89504e470d0a1a0a") {
    throw Error("expected PNG bytes and correct headers for a public photo");
  }
  const head = await readPhoto(owner, "HEAD");
  if (head.status !== 200 || (await head.arrayBuffer()).byteLength !== 0) throw Error("photo HEAD check failed");
  const visibility = await fetch(base + "/api/tanks/" + tank.id + "/visibility", {
    method: "PUT", headers: { ...owner, "Content-Type": "application/json" }, body: JSON.stringify({ visibility: "private" }),
  });
  if (visibility.status !== 204 || (await readPhoto(other)).status !== 404 || (await readPhoto(owner)).status !== 200) {
    throw Error("non-owners should lose access when the tank is made private");
  }
  const afterPrivate = await publicTanks(other);
  if (afterPrivate.status !== 200 || JSON.stringify(await afterPrivate.json()) !== "[]") {
    throw Error("private or deleted tank remains in the public list");
  }
  if ((await publicDetails(other)).status !== 404 || (await publicComponents(other)).status !== 404 || (await publicTimeline(other)).status !== 404) {
    throw Error("private tank still visible through the public detail routes");
  }

  const mismatched = await fetch(base + "/api/tanks/9223372036854775807/records/" + record.id + "/photo", { headers: owner });
  if (mismatched.status !== 404) throw Error("record under the wrong tank returned photo");
  const removeRecord = (headers) => fetch(path + "/" + record.id, { method: "DELETE", headers });
  if ((await removeRecord()).status !== 401 || (await removeRecord(other)).status !== 404) throw Error("unauthorized record deletion accepted");
  if ((await removeRecord({ ...owner, Origin: "https://example.org" })).status !== 403) throw Error("cross-origin deletion accepted");
  if ((await removeRecord(owner)).status !== 204 || (await removeRecord(owner)).status !== 404) throw Error("record deletion failed");
  if ((await readPhoto(owner)).status !== 404) throw Error("deleted record photo remained visible");
  if ((await compare(record.id, entries[0].id, owner)).status !== 404 ||
      (await compare(entries[0].id, entries[2].id, other, true)).status !== 404) {
    throw Error("deleted record or private tank was available for comparison");
  }

  const after = await timeline(owner);
  if (after.status !== 200 || (await after.json()).map((entry) => entry.comment).join(",") !== "same-day photo,older photo") {
    throw Error("deleted record remains on the timeline");
  }
  const remainingPhoto = path + "/" + entries[0].id + "/photo";
  if ((await fetch(remainingPhoto, { headers: owner })).status !== 200) throw Error("another photo was removed");
  const republished = await fetch(base + "/api/tanks/" + tank.id + "/visibility", {
    method: "PUT", headers: { ...owner, "Content-Type": "application/json" }, body: JSON.stringify({ visibility: "public" }),
  });
  if (republished.status !== 204) throw Error("expected the test tank to be public before deletion");
  const republishedTimeline = await publicTimeline(other);
  if (republishedTimeline.status !== 200 || (await republishedTimeline.json()).map((entry) => entry.comment).join(",") !== "same-day photo,older photo") {
    throw Error("deleted growth record is visible on the public timeline");
  }

  const removeLatest = await fetch(path + "/" + entries[0].id, { method: "DELETE", headers: owner });
  if (removeLatest.status !== 204 ||
      (await listedTank(await publicTanks(other)))?.latestRecordId !== entries[2].id) {
    throw Error("tank card must fall back to the next photograph after deleting the cover record");
  }
  const removedTank = await fetch(base + "/api/tanks/" + tank.id, { method: "DELETE", headers: owner });
  if (removedTank.status !== 204 || (await fetch(path + "/" + entries[2].id + "/photo", { headers: owner })).status !== 404 || (await timeline(owner)).status !== 404) throw Error("photo of deleted tank remained visible");
  const afterDelete = await publicTanks(other);
  if (afterDelete.status !== 200 || JSON.stringify(await afterDelete.json()) !== "[]") throw Error("deleted public tank listed");
  if ((await publicDetails(other)).status !== 404 || (await publicComponents(other)).status !== 404 || (await publicTimeline(other)).status !== 404) {
    throw Error("deleted tank still visible through the public detail routes");
  }

'
photo_key=$(compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql --batch --skip-column-names --user="$MYSQL_USER" "$MYSQL_DATABASE"' <<'SQL'
SELECT growth_records.photo_key
FROM growth_records JOIN tanks ON tanks.id = growth_records.tank_id
WHERE tanks.name = 'Planted' AND photographed_on = '2026-01-04'
  AND comment = 'first growth photo' AND photo_content_type = 'image/png' AND growth_records.deleted_at IS NOT NULL;
SQL
)
test -n "$photo_key"
docker run --rm --user 65532:65532 --volume "${project}_growth-photos:/photos:ro" alpine:3.23   sh -ec 'test -s "/photos/$1"; test "$(find /photos -type f | wc -l)" -eq 3' -- "$photo_key"

sql() {
  compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql --batch --skip-column-names --user="$MYSQL_USER" "$MYSQL_DATABASE"'
}

sql <<'SQL'
UPDATE tank_component_changes SET changed_at = UTC_TIMESTAMP(6) - INTERVAL 90 DAY WHERE action = 'removed';
UPDATE tank_component_changes SET changed_at = UTC_TIMESTAMP(6) - INTERVAL 89 DAY WHERE action = 'added';
SQL
test "$(echo "SELECT COUNT(*) FROM tank_component_changes WHERE action='removed'" | sql)" -gt 0
compose run --rm -T --no-deps backend maintenance
test "$(echo "SELECT COUNT(*) FROM tank_component_changes WHERE action='removed'" | sql)" = 0
test "$(echo "SELECT COUNT(*) FROM tank_component_changes WHERE action='added'" | sql)" -gt 0

# Within the grace period, all three photographs must still exist.
test "$(echo 'SELECT COUNT(*) FROM growth_records' | sql)" = 3
sql <<'SQL'
UPDATE growth_records SET deleted_at = UTC_TIMESTAMP(6) - INTERVAL 30 DAY WHERE comment = 'first growth photo';
UPDATE tanks SET deleted_at = UTC_TIMESTAMP(6) - INTERVAL 29 DAY WHERE name = 'Planted';
SQL
compose run --rm -T --no-deps backend maintenance
test "$(echo 'SELECT COUNT(*) FROM growth_records' | sql)" = 2
docker run --rm --volume "${project}_growth-photos:/photos:ro" alpine:3.23 sh -ec 'test ! -e "/photos/$1"' -- "$photo_key"
sql <<'SQL'
UPDATE tanks SET deleted_at = UTC_TIMESTAMP(6) - INTERVAL 30 DAY WHERE name = 'Planted';
SQL
compose run --rm -T --no-deps backend maintenance
compose run --rm -T --no-deps backend maintenance
test "$(echo "SELECT COUNT(*) FROM tanks WHERE name='Planted'" | sql)" = 0
test "$(echo 'SELECT COUNT(*) FROM growth_records' | sql)" = 0
docker run --rm --volume "${project}_growth-photos:/photos:ro" alpine:3.23 sh -ec 'test -z "$(find /photos -type f)"'
