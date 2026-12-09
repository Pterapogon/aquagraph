import { createServer } from 'node:http';

export function createFrontendServer() {
  return createServer((request, response) => {
    if (request.url !== '/healthz') {
      response.writeHead(404).end();
      return;
    }

    if (request.method !== 'GET') {
      response.writeHead(405, { Allow: 'GET' }).end();
      return;
    }

    response.writeHead(200, { 'Content-Type': 'text/plain; charset=utf-8' });
    response.end('ok\n');
  });
}

if (import.meta.main) {
  createFrontendServer().listen(3000, '0.0.0.0');
}
