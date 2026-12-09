// Local-only helper: serves the test client and proxies /v1 to avoid REST CORS.
// Run from any directory: node docs/prompt/social-test-server.mjs
import http from 'node:http';
import https from 'node:https';
import { readFile } from 'node:fs/promises';

const port = Number(process.env.SOCIAL_TEST_PORT || 63341);
const target = new URL(process.env.SOCIAL_API_ORIGIN || 'http://127.0.0.1:8080');
if (!Number.isInteger(port) || port < 1 || port > 65535) throw new Error('SOCIAL_TEST_PORT must be 1..65535');
if (!['http:', 'https:'].includes(target.protocol) || target.username || target.password || target.pathname !== '/' || target.search || target.hash) {
  throw new Error('SOCIAL_API_ORIGIN must be an HTTP(S) origin, e.g. http://127.0.0.1:8080 (no /v1 or credentials)');
}
const page = new URL('./r2-upload.html', import.meta.url);
const transport = target.protocol === 'https:' ? https : http;
const hopHeaders = ['connection', 'keep-alive', 'proxy-authenticate', 'proxy-authorization', 'te', 'trailer', 'transfer-encoding', 'upgrade'];
function cleanHeaders(headers) {
  const result = { ...headers };
  const nominated = String(result.connection || '').split(',').map(value => value.trim().toLowerCase());
  for (const name of [...hopHeaders, ...nominated]) delete result[name];
  return result;
}
function json(response, status, data) {
  if (response.destroyed || response.headersSent) return;
  response.writeHead(status, { 'Content-Type': 'application/json; charset=utf-8', 'Cache-Control': 'no-store' });
  response.end(JSON.stringify(data));
}
const server = http.createServer(async (request, response) => {
  response.setHeader('Cache-Control', 'no-store');
  response.setHeader('Referrer-Policy', 'no-referrer');
  const path = (request.url || '/').split('?')[0];
  if (path === '/favicon.ico') { response.writeHead(204); response.end(); return; }
  if (['/', '/r2-upload.html', '/docs/prompt/r2-upload.html'].includes(path)) {
    if (!['GET', 'HEAD'].includes(request.method)) { json(response, 405, { message: 'Use GET' }); return; }
    try { const html = await readFile(page); response.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' }); response.end(request.method === 'HEAD' ? undefined : html); }
    catch { json(response, 500, { message: 'Cannot read r2-upload.html' }); }
    return;
  }
  if (path !== '/v1' && !path.startsWith('/v1/')) { json(response, 404, { message: 'Only the client page and /v1 API proxy are available' }); return; }
  const headers = cleanHeaders(request.headers);
  headers.host = target.host;
  // Origin/Referer belong to this local page, not the upstream API. Credentials
  // are forwarded only in Authorization, never in URL/query parameters or logs.
  delete headers.origin;
  delete headers.referer;
  delete headers.cookie;
  const upstream = transport.request(new URL(request.url, target), { method: request.method, headers }, incoming => {
    if (response.destroyed) { incoming.destroy(); return; }
    const outgoing = cleanHeaders(incoming.headers);
    delete outgoing['set-cookie'];
    outgoing['cache-control'] = 'no-store';
    outgoing['referrer-policy'] = 'no-referrer';
    response.writeHead(incoming.statusCode || 502, outgoing);
    incoming.on('error', () => response.destroy());
    incoming.pipe(response);
  });
  upstream.setTimeout(25000, () => upstream.destroy(new Error('Upstream timeout')));
  upstream.on('error', () => json(response, 502, { message: 'Cannot reach backend. Check SOCIAL_API_ORIGIN and start the API server.' }));
  request.on('aborted', () => upstream.destroy());
  request.on('error', () => upstream.destroy());
  response.on('close', () => { if (!response.writableEnded) upstream.destroy(); });
  let size = 0;
  request.on('data', chunk => {
    size += chunk.length;
    if (size > 1024 * 1024) { json(response, 413, { message: 'API JSON body exceeds 1 MiB. Upload files directly to R2.' }); upstream.destroy(); }
  });
  request.pipe(upstream);
});
server.on('error', error => {
  console.error(error.code === 'EADDRINUSE' ? `Port ${port} is busy. Set SOCIAL_TEST_PORT to another port and allow that origin in R2 CORS.` : error.message);
  process.exitCode = 1;
});
server.listen(port, '127.0.0.1', () => {
  console.log(`Social test client: http://localhost:${port}`);
  console.log(`API proxy: /v1 -> ${target.origin}/v1`);
  console.log('Token is not stored or logged. Press Ctrl+C to stop.');
});
