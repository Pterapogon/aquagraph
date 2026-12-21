import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { request } from 'node:https';

const ca = readFileSync('/certs/aquagraph.crt');
const origin = 'https://aquagraph.jp';

async function send(path, status, cookie = '', method = 'GET', body) {
  const headers = { Host: 'aquagraph.jp', Origin: origin };
  if (cookie) headers.Cookie = cookie;
  if (body instanceof FormData) {
    const payload = new Request(origin + path, { method, body });
    headers['Content-Type'] = payload.headers.get('content-type');
    body = Buffer.from(await payload.arrayBuffer());
  } else if (body) {
    headers['Content-Type'] = 'application/json';
    body = JSON.stringify(body);
  }
  const response = await new Promise((resolve, reject) => {
    request({ hostname: 'nginx', servername: 'aquagraph.jp', ca, path, method, headers }, resolve)
      .on('error', reject).end(body);
  });
  const chunks = [];
  for await (const chunk of response) chunks.push(chunk);
  assert.equal(response.statusCode, status, method + ' ' + path + ' returned ' + response.statusCode);
  const bytes = Buffer.concat(chunks);
  return { headers: response.headers, json: () => JSON.parse(bytes.toString()) };
}

async function register(email) {
  const credentials = { email, password: 'test-only-password' };
  await send('/api/accounts', 201, '', 'POST', credentials);
  const login = await send('/api/sessions', 204, '', 'POST', credentials);
  return login.headers['set-cookie'][0].split(';')[0];
}

const owner = await register('owner@example.com');
const viewer = await register('viewer@example.com');
await send('/api/tanks/public', 401);
const created = await send('/api/tanks', 201, owner, 'POST', {
  name: 'Reef', waterType: 'saltwater', startedOn: '2026-01-01',
});
const id = created.json().id;
const tank = '/api/tanks/' + id;
const shared = '/api/public/tanks/' + id;
await send(shared, 404, viewer);

async function post(date) {
  const data = new FormData();
  data.set('photographedOn', date);
  const image = Buffer.from('UklGRh4AAABXRUJQVlA4TBEAAAAvAUAAEAdQlFKUp3+BiOh/AAA=', 'base64');
  data.set('photo', new Blob([image], { type: 'image/webp' }), 'reef.webp');
  return (await send(tank + '/records', 201, owner, 'POST', data)).json().id;
}

const before = await post('2026-01-02');
const after = await post('2026-01-07');
const photo = tank + '/records/' + after + '/photo';
const compare = shared + '/comparison?' + new URLSearchParams({ before, after });
await send(tank + '/visibility', 204, owner, 'PUT', { visibility: 'public' });
await send(compare, 401);
await send(photo, 401);
assert.equal((await send(compare, 200, viewer)).json().days, 5);
assert.equal((await send(photo, 200, viewer)).headers['content-type'], 'image/png');
await send(tank + '/visibility', 204, owner, 'PUT', { visibility: 'private' });
await send(compare, 404, viewer);
await send(photo, 404, viewer);
await send(photo, 200, owner);
await send(tank, 204, owner, 'DELETE');
await send(photo, 404, owner);
console.log('HTTPS user flows passed');
