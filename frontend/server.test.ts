import assert from 'node:assert/strict';
import { once } from 'node:events';
import { test } from 'node:test';
import { createFrontendServer } from './server.ts';

test('serves the health endpoint and rejects unsupported requests', async (context) => {
  const server = createFrontendServer().listen(0, '127.0.0.1');
  context.after(() => server.close());
  await once(server, 'listening');

  const address = server.address();
  assert.ok(address && typeof address !== 'string');
  const url = new URL(`http://127.0.0.1:${address.port}`);

  const health = await fetch(new URL('/healthz', url));
  assert.equal(health.status, 200);
  assert.equal(await health.text(), 'ok\n');

  const register = await fetch(new URL('/register', url));
  assert.equal(register.status, 200);
  assert.match(await register.text(), /action="\/api\/accounts"/);

  const login = await fetch(new URL('/login', url));
  assert.equal(login.status, 200);
  const loginPage = await login.text();
  assert.ok(loginPage.includes('action="/api/sessions"'));
  assert.ok(loginPage.includes('id="logout"'));
  assert.ok(loginPage.includes('/api/sessions/current'));

  const profile = await fetch(new URL('/profile', url));
  assert.equal(profile.status, 200);
  assert.ok((await profile.text()).includes('name="displayName"'));

  const tankRegistration = await fetch(new URL('/tanks/new', url));
  assert.equal(tankRegistration.status, 200);
  assert.ok((await tankRegistration.text()).includes('/api/tanks'));

  const tanks = await fetch(new URL('/tanks', url));
  assert.equal(tanks.status, 200);
  assert.ok((await tanks.text()).includes('自分の水槽'));

  const tankDetail = await fetch(new URL('/tanks/42', url));
  assert.equal(tankDetail.status, 200);
  const detailPage = await tankDetail.text();
  assert.ok(detailPage.includes('経過日数'));
  assert.ok(detailPage.includes('現在の構成'));
  assert.ok(detailPage.includes('id="growth-timeline"'));
  assert.ok(detailPage.includes('写真を比較する'));
  assert.ok(detailPage.includes('記録を削除する'));
  assert.ok(detailPage.includes('水槽を削除する'));
  assert.ok(detailPage.includes('これまでの写真とコメントも、ログイン済みの利用者に公開されます。'));

  const tankEdit = await fetch(new URL('/tanks/42/edit', url));
  assert.equal(tankEdit.status, 200);
  assert.ok((await tankEdit.text()).includes('水槽の編集'));

  const componentForm = await fetch(new URL('/tanks/42/components/new', url));
  assert.equal(componentForm.status, 200);
  assert.ok((await componentForm.text()).includes('構成項目の追加'));

  const componentEdit = await fetch(new URL('/tanks/42/components/7/edit', url));
  assert.equal(componentEdit.status, 200);
  const componentEditPage = await componentEdit.text();
  assert.ok(componentEditPage.includes('構成項目の編集'));
  assert.ok(componentEditPage.includes('構成項目を削除する'));

  const history = await fetch(new URL('/tanks/42/component-history', url));
  assert.equal(history.status, 200);
  assert.ok((await history.text()).includes('構成変更履歴'));

  const growth = await fetch(new URL('/tanks/42/records/new', url));
  assert.equal(growth.status, 200);
  assert.ok((await growth.text()).includes('name="photographedOn"'));

  const publicTanks = await fetch(new URL('/tanks/public', url));
  assert.equal(publicTanks.status, 200);
  assert.ok((await publicTanks.text()).includes('/api/tanks/public'));

  const publicDetail = await fetch(new URL('/tanks/public/42', url));
  assert.equal(publicDetail.status, 200);
  assert.ok((await publicDetail.text()).includes('公開水槽一覧へ'));

  const sharedComparison = await fetch(new URL('/tanks/public/42?before=1&after=2', url));
  assert.equal(sharedComparison.status, 200);
  assert.ok((await sharedComparison.text()).includes('比較の共有リンク'));

  const missing = await fetch(new URL('/missing', url));
  assert.equal(missing.status, 404);

  const unsupported = await fetch(new URL('/healthz', url), { method: 'POST' });
  assert.equal(unsupported.status, 405);
  assert.equal(unsupported.headers.get('allow'), 'GET');
});

test('successful login returns only to a local public comparison', async () => {
  const { readFileSync } = await import('node:fs');
  const { runInNewContext } = await import('node:vm');
  const html = readFileSync(new URL('./login.html', import.meta.url), 'utf8');
  const script = html.split('<script>')[1].split('</script>')[0];
  const comparison = '/tanks/public/42?before=1&after=2';
  for (const [returnTo, responseStatus, expected] of [
    [comparison, 204, comparison],
    [comparison, 401, null],
    ['https://example.org' + comparison, 204, null],
    ['//example.org' + comparison, 204, null],
    ['/tanks/public/42?before=1&after=2&extra=3', 204, null],
  ] as const) {
    let submit: ((event: { preventDefault(): void }) => Promise<void>) | undefined;
    let destination = null;
    const form = {
      querySelector: () => ({}),
      addEventListener: (_event: string, handler: typeof submit) => { submit = handler; },
      reset() {},
    };
    runInNewContext(script, {
      URLSearchParams,
      FormData: class { [Symbol.iterator]() { return [][Symbol.iterator](); } },
      document: { querySelector: (selector: string) => selector === 'form' ? form : { addEventListener() {} } },
      location: {
        search: '?' + new URLSearchParams({ returnTo }),
        replace: (path: string) => { destination = path; },
      },
      fetch: async () => ({ status: responseStatus }),
    });
    assert.ok(submit);
    await submit({ preventDefault() {} });
    assert.equal(destination, expected, returnTo);
  }
});
