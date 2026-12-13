import { readFileSync } from 'node:fs';
import { createServer } from 'node:http';

const pages = new Map([
  ['/register', readFileSync(new URL('./register.html', import.meta.url))],
  ['/login', readFileSync(new URL('./login.html', import.meta.url))],
  ['/profile', readFileSync(new URL('./profile.html', import.meta.url))],
  ['/tanks', readFileSync(new URL('./tank-list.html', import.meta.url))],
  ['/tanks/new', readFileSync(new URL('./tank-new.html', import.meta.url))],
]);

const tankDetailPage = readFileSync(new URL('./tank-detail.html', import.meta.url));

export function createFrontendServer() {
  return createServer((request, response) => {
    const path = request.url ?? '';
    const page = /^\/tanks\/[1-9][0-9]*$/.test(path) ? tankDetailPage : pages.get(path);
    if (request.url !== '/healthz' && !page) {
      response.writeHead(404).end();
      return;
    }

    if (request.method !== 'GET') {
      response.writeHead(405, { Allow: 'GET' }).end();
      return;
    }

    if (page) {
      response.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' }).end(page);
      return;
    }

    response.writeHead(200, { 'Content-Type': 'text/plain; charset=utf-8' });
    response.end('ok\n');
  });
}

if (import.meta.main) {
  createFrontendServer().listen(3000, '0.0.0.0');
}
