#!/usr/bin/env node
// Serve one Cover rule subscription JSON over HTTP(S). No dependencies.
// Usage: node scripts/cover-rules-server.mjs --file <rules.json> [--port 8788] [--host 127.0.0.1]
//         [--route /cover-rules.json] [--cert cert.pem --key key.pem]
// Optional: COVER_RULES_TOKEN=... requires ?token=... in the subscription URL.
import { createHash, timingSafeEqual } from 'node:crypto';
import { readFile, stat } from 'node:fs/promises';
import { createServer as createHttpServer } from 'node:http';
import { createServer as createHttpsServer } from 'node:https';
import { resolve } from 'node:path';
import { parseArgs } from 'node:util';

const usage = [
  'usage: node scripts/cover-rules-server.mjs --file <rules.json> [options]',
  '',
  'Serve a Cover rule subscription (cover.rules/v1 JSON) for the local UI.',
  '',
  'Options:',
  '  --file <path>    rules file to serve (reads the file on each request)',
  '  --port <n>       listen port (default: 8788, 0 picks a free port)',
  '  --host <addr>    listen address (default: 127.0.0.1)',
  '  --route <path>   URL path (default: /cover-rules.json)',
  '  --cert <path>    TLS certificate, together with --key',
  '  --key <path>     TLS private key',
  '  -h, --help       show this help',
  '',
  'Environment:',
  '  COVER_RULES_TOKEN  if set, require ?token=<this value> in the URL.',
  '  COVER_RULES_FILE, COVER_RULES_PORT, COVER_RULES_HOST also work as defaults.',
].join('\n');

let opts;
try {
  opts = parseArgs({
    args: process.argv.slice(2),
    options: {
      help: { type: 'boolean', short: 'h' },
      file: { type: 'string' },
      port: { type: 'string' },
      host: { type: 'string' },
      route: { type: 'string' },
      cert: { type: 'string' },
      key: { type: 'string' },
    },
    allowPositionals: false,
  }).values;
} catch (error) {
  console.error(String(error.message || error));
  console.error(usage);
  process.exit(2);
}
if (opts.help) {
  console.log(usage);
  process.exit(0);
}

const file = opts.file || process.env.COVER_RULES_FILE;
if (!file) {
  console.error('Missing --file <rules.json>');
  console.error(usage);
  process.exit(2);
}
const filePath = resolve(file);
try {
  const info = await stat(filePath);
  if (!info.isFile()) throw new Error('not a regular file');
  if (info.size > 2 * 1024 * 1024) throw new Error('file exceeds Cover subscription limit (2 MiB)');
} catch (error) {
  console.error('Rules file unavailable: ' + (error.message || error));
  process.exit(2);
}

const port = Number(opts.port ?? process.env.COVER_RULES_PORT ?? 8788);
if (!Number.isInteger(port) || port < 0 || port > 65535) {
  console.error('Invalid port');
  process.exit(2);
}
const host = opts.host || process.env.COVER_RULES_HOST || '127.0.0.1';
const route = opts.route || '/cover-rules.json';
if (!route.startsWith('/') || route.includes('?') || route.includes('#')) {
  console.error('--route must be a path starting with / and contain no query or fragment');
  process.exit(2);
}
const token = process.env.COVER_RULES_TOKEN || '';
const withTls = Boolean(opts.cert || opts.key);
if (withTls && !(opts.cert && opts.key)) {
  console.error('--cert and --key must be provided together');
  process.exit(2);
}

const MAX_BYTES = 2 * 1024 * 1024;

function digestEtag(data) {
  return '"' + createHash('sha256').update(data).digest('hex').slice(0, 32) + '"';
}

function matchesEtag(header, etag) {
  if (typeof header !== 'string') return false;
  return header.split(',').some((part) => {
    const value = part.trim().replace(/^W\//, '');
    return value === etag || value === '*';
  });
}

function tokenMatches(supplied) {
  if (!token) return true;
  const a = Buffer.from(supplied);
  const b = Buffer.from(token);
  return a.length === b.length && timingSafeEqual(a, b);
}

function reply(res, status, body, headers = {}) {
  res.writeHead(status, { 'X-Content-Type-Options': 'nosniff', ...headers });
  res.end(body);
}

async function handler(req, res) {
  const url = new URL(req.url || '/', 'http://localhost');
  if (url.pathname === '/healthz') {
    reply(res, 200, 'ok', { 'Content-Type': 'text/plain; charset=utf-8' });
    return;
  }
  if (req.method !== 'GET' && req.method !== 'HEAD') {
    reply(res, 405, '', { Allow: 'GET, HEAD' });
    return;
  }
  if (url.pathname !== route) {
    reply(res, 404, 'not found', { 'Content-Type': 'text/plain; charset=utf-8' });
    return;
  }
  if (!tokenMatches(url.searchParams.get('token') || '')) {
    reply(res, 404, 'not found', { 'Content-Type': 'text/plain; charset=utf-8' });
    return;
  }
  let data;
  try {
    data = await readFile(filePath);
    if (data.length > MAX_BYTES) throw new Error('too large');
  } catch {
    reply(res, 503, 'rules unavailable', { 'Content-Type': 'text/plain; charset=utf-8' });
    return;
  }
  const etag = digestEtag(data);
  const cache = { ETag: etag, 'Cache-Control': 'no-cache, max-age=0, must-revalidate' };
  if (matchesEtag(req.headers['if-none-match'], etag)) {
    res.writeHead(304, cache);
    res.end();
    return;
  }
  res.writeHead(200, {
    ...cache,
    'Content-Type': 'application/json; charset=utf-8',
    'Content-Length': String(data.length),
  });
  res.end(req.method === 'HEAD' ? undefined : data);
}

let server;
try {
  if (withTls) {
    server = createHttpsServer({ cert: await readFile(opts.cert), key: await readFile(opts.key) }, handler);
  } else {
    server = createHttpServer(handler);
  }
} catch (error) {
  console.error('Could not create server: ' + (error.message || error));
  process.exit(2);
}

server.on('error', (error) => {
  console.error('Server error: ' + (error.message || error));
  process.exitCode = 1;
});
server.listen(port, host, () => {
  const address = server.address();
  const actualPort = typeof address === 'object' && address ? address.port : port;
  const scheme = withTls ? 'https' : 'http';
  console.log('Cover rule subscription listening on ' + scheme + '://' + host + ':' + actualPort + route + (token ? ' (token required)' : ''));
  console.log('Edit or replace the rules file to publish a new revision; ETag is recomputed on each request.');
});
for (const signal of ['SIGINT', 'SIGTERM']) {
  process.once(signal, () => {
    server.close(() => process.exit(0));
    setTimeout(() => process.exit(0), 2000).unref();
  });
}
