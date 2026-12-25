import assert from 'node:assert/strict';
import { once } from 'node:events';
import { readFileSync } from 'node:fs';
import { setImmediate } from 'node:timers/promises';
import { runInNewContext } from 'node:vm';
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

test('all screens use the packaged logo and favicons', async (context) => {
  const server = createFrontendServer().listen(0, '127.0.0.1');
  context.after(() => server.close());
  await once(server, 'listening');
  const address = server.address();
  assert.ok(address && typeof address !== 'string');
  const base = 'http://127.0.0.1:' + address.port;

  for (const path of ['/register', '/login', '/profile', '/tanks', '/tanks/public', '/tanks/new',
    '/tanks/42', '/tanks/42/components/new', '/tanks/42/component-history', '/tanks/42/records/new']) {
    const html = await (await fetch(base + path)).text();
    assert.ok(html.includes('src="/aquagraph.svg"') && html.includes('alt="aquagraph"'), path);
    for (const file of ['favicon.svg', 'favicon.ico', 'brand.css']) {
      assert.ok(html.includes('href="/' + file + '"'), path + ' ' + file);
    }
  }
  for (const [name, type] of [
    ['aquagraph.svg', 'image/svg+xml'], ['favicon.svg', 'image/svg+xml'],
    ['favicon.ico', 'image/x-icon'], ['brand.css', 'text/css; charset=utf-8'],
  ]) {
    const url = base + '/' + name;
    const response = await fetch(url);
    assert.equal(response.status, 200);
    assert.equal(response.headers.get('content-type'), type);
    assert.deepEqual(Buffer.from(await response.arrayBuffer()), readFileSync(new URL(name, import.meta.url)));
    const head = await fetch(url, { method: 'HEAD' });
    assert.equal(head.status, 200);
    assert.equal((await head.arrayBuffer()).byteLength, 0);
    assert.equal((await fetch(url, { method: 'POST' })).status, 405);
  }
  assert.equal((await fetch(base + '/server.ts')).status, 404);
});

function pageScript(file: string) {
  const html = readFileSync(new URL(file, import.meta.url), 'utf8');
  return html.split('<script>')[1].split('</script>')[0];
}

test('growth posting keeps the selected photo for retry and clears it on success', async () => {
  const photo = Object.assign(new EventTarget(), { files: [{ size: 10000001 }], disabled: false });
  const preview = Object.assign(new EventTarget(), {
    src: '', hidden: true, removeAttribute() { this.src = ''; },
  });
  const button = { disabled: false };
  const status = { textContent: '' };
  const form = Object.assign(new EventTarget(), {
    elements: [photo, button],
    querySelector: (selector: string) => selector === 'button' ? button : photo,
    reset() { photo.files = []; },
  });
  const elements = new Map<string, object>([
    ['form', form], ['#preview', preview], ['[role=status]', status],
  ]);
  let attempts = 0;
  const revoked: string[] = [];
  runInNewContext(pageScript('./growth-new.html'), {
    location: { pathname: '/tanks/42/records/new' },
    document: { querySelector: (selector: string) => elements.get(selector) ?? {} },
    URL: { createObjectURL: () => 'blob:photo', revokeObjectURL: (url: string) => revoked.push(url) },
    FormData: class { get() { return photo.files[0]; } },
    fetch: async () => ({ status: ++attempts === 1 ? 503 : 201 }),
  });
  photo.dispatchEvent(new Event('change'));
  form.dispatchEvent(new Event('submit'));
  assert.equal(attempts, 0);
  assert.match(status.textContent, /10 MB/);
  photo.files = [{ size: 10000000 }];
  photo.dispatchEvent(new Event('change'));
  assert.equal(preview.hidden, false);
  form.dispatchEvent(new Event('submit'));
  assert.equal(photo.disabled, true);
  form.dispatchEvent(new Event('submit'));
  await setImmediate();
  assert.equal(attempts, 1);
  assert.equal(button.disabled, false);
  assert.match(status.textContent, /再試行/);
  assert.equal(preview.src, 'blob:photo');
  form.dispatchEvent(new Event('submit'));
  await setImmediate();
  assert.equal(attempts, 2);
  assert.equal(preview.hidden, true);
  assert.deepEqual(revoked, ['blob:photo']);
  assert.match(status.textContent, /投稿しました/);
});

async function submitLogin(loginURL: URL, responseStatus: number) {
  let submit: ((event: { preventDefault(): void }) => Promise<void>) | undefined;
  let destination: string | null = null;
  const form = {
    querySelector: () => ({}),
    addEventListener: (_event: string, handler: typeof submit) => { submit = handler; },
    reset() {},
  };
  runInNewContext(pageScript('./login.html'), {
    URLSearchParams,
    FormData: class { [Symbol.iterator]() { return [][Symbol.iterator](); } },
    document: { querySelector: (selector: string) => selector === 'form' ? form : { addEventListener() {} } },
    location: {
      search: loginURL.search,
      replace: (path: string) => { destination = path; },
    },
    fetch: async () => ({ status: responseStatus }),
  });
  assert.ok(submit);
  await submit({ preventDefault() {} });
  return destination;
}

test('successful login returns only to a local public comparison', async () => {
  const comparison = '/tanks/public/42?before=1&after=2';
  for (const [returnTo, responseStatus, expected] of [
    [comparison, 204, comparison],
    [comparison, 401, null],
    ['https://example.org' + comparison, 204, null],
    ['//example.org' + comparison, 204, null],
    ['/tanks/public/42?before=1&after=2&extra=3', 204, null],
  ] as const) {
    const loginURL = new URL('https://aquagraph.jp/login');
    loginURL.searchParams.set('returnTo', returnTo);
    assert.equal(await submitLogin(loginURL, responseStatus), expected, returnTo);
  }
});

async function openUnavailableComparison(url: URL, status: number) {
  const requests: string[] = [];
  const elements = new Map<string, {
    hidden: boolean;
    href: string;
    textContent: string;
    addEventListener(): void;
  }>();
  function querySelector(selector: string) {
    let element = elements.get(selector);
    if (!element) {
      element = { hidden: true, href: '', textContent: '', addEventListener() {} };
      elements.set(selector, element);
    }
    return element;
  }
  runInNewContext(pageScript('./tank-detail.html'), {
    URLSearchParams,
    location: url,
    document: { querySelector },
    fetch: async (path: string) => {
      requests.push(path);
      return { status };
    },
  });
  await setImmediate();
  return { requests, loginLink: querySelector('#login-link'), feedback: querySelector('[role=status]').textContent };
}

test('a shared comparison checks current access again after login', async () => {
  const shared = new URL('https://aquagraph.jp/tanks/public/42?before=7&after=12');
  const anonymous = await openUnavailableComparison(shared, 401);
  assert.equal(anonymous.loginLink.hidden, false);
  const loginURL = new URL(anonymous.loginLink.href, shared);
  assert.equal(loginURL.pathname, '/login');
  assert.equal(loginURL.searchParams.get('returnTo'), shared.pathname + shared.search);

  const returned = await submitLogin(loginURL, 204);
  assert.equal(returned, shared.pathname + shared.search);
  assert.ok(returned);

  // The owner makes the aquarium private while the visitor is signing in.
  const privateTank = await openUnavailableComparison(new URL(returned, shared), 404);
  assert.deepEqual(privateTank.requests, ['/api/public/tanks/42']);
  assert.equal(privateTank.feedback, '水槽が見つかりません。');
  assert.equal(privateTank.loginLink.hidden, true);
});

test('tank detail switches views and comparison photos and updates the cover after deleting the latest record', async () => {
  class Element {
    hidden = true;
    textContent = '';
    src = '';
    alt = '';
    children: Element[] = [];
    attributes = new Map<string, string>();
    listeners = new Map<string, () => void | Promise<void>>();
    setAttribute(name: string, value: string) { this.attributes.set(name, value); }
    removeAttribute(name: string) { if (name === 'src') this.src = ''; }
    addEventListener(name: string, listener: () => void | Promise<void>) { this.listeners.set(name, listener); }
    append(...children: Element[]) { this.children.push(...children); }
    get firstElementChild() { return this.children[0]; }
  }
  for (const isPublic of [false, true]) {
    const elements = new Map<string, Element>();
    const querySelector = (selector: string) => {
      if (!elements.has(selector)) elements.set(selector, new Element());
      return elements.get(selector)!;
    };
    let downloads = 0;
    let caption = '';
    Object.assign(querySelector('#save-comparison'), { click() { downloads++; } });
    const timeline = querySelector('#growth-entries');
    const selectors = ['12', '7'].map(value => ({
      value, add() {}, options: [], querySelector: () => ({ remove() {} }),
    }));
    const form = Object.assign(querySelector('#comparison-form'), {
      querySelectorAll: () => selectors,
      querySelector: () => querySelector('#submit-comparison'),
    });
    const url = new URL('https://aquagraph.jp/tanks/' + (isPublic ? 'public/' : '') + '42');
    const grow = [
      { id: '12', photographedOn: '2026-01-02' },
      { id: '7', photographedOn: '2026-01-01' },
    ];
    const document = {
      querySelector(selector: string) {
        if (selector === '#growth-entries img') return timeline.firstElementChild?.children[1];
        return querySelector(selector);
      },
      getElementById: (id: string) => querySelector('#' + id),
      createElement(tag: string) {
        const node = new Element();
        if (tag === 'li') {
          return Object.assign(node, { remove() { timeline.children = timeline.children.filter((item) => item !== node); } });
        }
        return node;
      },
    };
    Object.assign(querySelector('#comparison-photos'), { replaceChildren() {} });
    runInNewContext(pageScript('./tank-detail.html'), {
      navigator: { clipboard: { writeText(text: string) { caption = text; } } },
      URL, URLSearchParams, location: url, document, Option: class {}, confirm: () => true,
      matchMedia: () => ({ matches: false }),
      fetch: async (path: string, options?: { method: string }) => {
        if (options?.method === 'DELETE') return { status: 204 };
        if (path.includes('/comparison?')) {
          return { ok: true, json: async () => ({ before: grow[1], after: grow[0], days: 1 }) };
        }
        const data = path.endsWith('/records') ? grow : path.endsWith('/components') ? [] :
          { name: '水草水槽', waterType: 'freshwater', visibility: 'public', elapsedDays: 2 };
        return { ok: true, json: async () => data };
      },
    });
    await setImmediate();

    assert.equal(querySelector('.views').hidden, false);
    assert.equal(querySelector('#growth-timeline').hidden, false);
    assert.equal(querySelector('#components').hidden, true);
    assert.equal(querySelector('#add-growth-record').hidden, isPublic);
    assert.equal(querySelector('#cover-photo').src, '/api/tanks/42/records/12/photo');

    await querySelector('#show-components').listeners.get('click')!();
    assert.equal(querySelector('#components').hidden, false);
    assert.equal(querySelector('#growth-timeline').hidden, true);
    assert.equal(querySelector('#show-components').attributes.get('aria-pressed'), 'true');
    await querySelector('#show-growth').listeners.get('click')!();
    assert.equal(querySelector('#growth-timeline').hidden, false);
    assert.equal(querySelector('#components').hidden, true);

    const submit = form.listeners.get('submit') as (event: Event) => Promise<void>;
    await submit(new Event('submit'));
    const social = querySelector('#social-share');
    assert.equal(social.hidden, isPublic);
    const instagram = querySelector('#share-instagram').listeners.get('click')!;
    await instagram();
    await querySelector('#copy-caption').listeners.get('click')!();
    assert.equal(downloads, isPublic ? 0 : 1);
    assert.equal(caption, isPublic ? '' : '水槽の変化（1日間）\n2026-01-01 → 2026-01-02\n#aquagraph #アクアリウム');
    if (!isPublic) {
      const intent = new URL((querySelector('#share-x') as Element & { href: string }).href);
      assert.equal(intent.origin + intent.pathname, 'https://twitter.com/intent/tweet');
      assert.equal(intent.searchParams.get('text'), '水槽の変化（1日間）\n2026-01-01 → 2026-01-02\n#aquagraph #アクアリウム');
    }
    const photos = querySelector('#comparison-photos');
    const after = querySelector('#show-after');
    assert.equal(querySelector('#comparison-switch').hidden, false);
    assert.equal(photos.attributes.get('data-side'), 'before');
    assert.equal(querySelector('#show-before').textContent, 'Before · 2026-01-01');
    assert.equal(after.textContent, 'After · 2026-01-02');
    assert.match(querySelector('#comparison-status').textContent, /1日/);
    await after.listeners.get('click')!();
    assert.equal(photos.attributes.get('data-side'), 'after');
    assert.equal(after.attributes.get('aria-pressed'), 'true');
    await querySelector('#show-before').listeners.get('click')!();
    assert.equal(photos.attributes.get('data-side'), 'before');
    await form.listeners.get('change')!();
    assert.equal(querySelector('#comparison-switch').hidden, true);
    assert.equal(photos.hidden, true);
    assert.equal(social.hidden, true);
    await instagram();
    assert.equal(downloads, isPublic ? 0 : 1);

    if (!isPublic) {
      await timeline.firstElementChild.children.at(-1)!.listeners.get('click')!();
      assert.equal(querySelector('#cover-photo').src, '/api/tanks/42/records/7/photo');
      assert.equal(form.hidden, true);
      await timeline.firstElementChild.children.at(-1)!.listeners.get('click')!();
      assert.equal(querySelector('#cover-photo').src, '');
      assert.equal(querySelector('#cover-fallback').textContent, '写真なし');
    }
  }
});
