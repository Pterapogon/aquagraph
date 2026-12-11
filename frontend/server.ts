import { readFileSync } from 'node:fs';
import { createServer } from 'node:http';

const registrationPage = readFileSync(new URL('./register.html', import.meta.url));

export function createFrontendServer() {
  return createServer((request, response) => {
    if (request.url !== '/healthz' && request.url !== '/register') {
      response.writeHead(404).end();
      return;
    }

    if (request.method !== 'GET') {
      response.writeHead(405, { Allow: 'GET' }).end();
      return;
    }

    if (request.url === '/register') {
      response.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' }).end(registrationPage);
      return;
    }

    response.writeHead(200, { 'Content-Type': 'text/plain; charset=utf-8' });
    response.end('ok\n');
  });
}

if (import.meta.main) {
  createFrontendServer().listen(3000, '0.0.0.0');
}
