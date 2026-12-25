import { readFileSync } from 'node:fs';
import { createServer } from 'node:http';

const assets = new Map([
  ['/aquagraph.svg', { type: 'image/svg+xml', data: readFileSync(new URL('./aquagraph.svg', import.meta.url)) }],
  ['/favicon.svg', { type: 'image/svg+xml', data: readFileSync(new URL('./favicon.svg', import.meta.url)) }],
  ['/favicon.ico', { type: 'image/x-icon', data: readFileSync(new URL('./favicon.ico', import.meta.url)) }],
  ['/brand.css', { type: 'text/css; charset=utf-8', data: readFileSync(new URL('./brand.css', import.meta.url)) }],
]);

const tankFormPage = readFileSync(new URL('./tank-new.html', import.meta.url));
const tankListPage = readFileSync(new URL('./tank-list.html', import.meta.url));
const pages = new Map([
  ['/register', readFileSync(new URL('./register.html', import.meta.url))],
  ['/login', readFileSync(new URL('./login.html', import.meta.url))],
  ['/profile', readFileSync(new URL('./profile.html', import.meta.url))],
  ['/tanks', tankListPage],
  ['/tanks/public', tankListPage],
  ['/tanks/new', tankFormPage],
]);

const tankDetailPage = readFileSync(new URL('./tank-detail.html', import.meta.url));

const componentFormPage = readFileSync(new URL('./component-new.html', import.meta.url));

const componentHistoryPage = readFileSync(new URL('./component-history.html', import.meta.url));

const growthFormPage = readFileSync(new URL('./growth-new.html', import.meta.url));

export function createFrontendServer() {
  return createServer((request, response) => {
    const path = (request.url ?? '').split('?', 1)[0];
    const asset = assets.get(path);
    if (asset) {
      if (request.method !== 'GET' && request.method !== 'HEAD') {
        response.writeHead(405, { Allow: 'GET, HEAD' }).end();
        return;
      }
      response.writeHead(200, {
        'Content-Type': asset.type,
        'Content-Length': asset.data.length,
        'X-Content-Type-Options': 'nosniff',
      }).end(asset.data);
      return;
    }
    const page = pages.get(path)
      ?? (/^\/tanks\/(?:public\/)?[1-9][0-9]*$/.test(path) ? tankDetailPage : undefined)
      ?? (/^\/tanks\/[1-9][0-9]*\/edit$/.test(path) ? tankFormPage : undefined)
      ?? (/^\/tanks\/[1-9][0-9]*\/components\/(?:new|[1-9][0-9]*\/edit)$/.test(path) ? componentFormPage : undefined)
      ?? (/^\/tanks\/[1-9][0-9]*\/component-history$/.test(path) ? componentHistoryPage : undefined)
      ?? (/^\/tanks\/[1-9][0-9]*\/records\/new$/.test(path) ? growthFormPage : undefined);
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
