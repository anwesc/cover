import test from 'node:test';
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdtemp, writeFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const serverPath = fileURLToPath(new URL('./cover-rules-server.mjs', import.meta.url));

async function startServer(file, extraEnv = {}) {
  const child = spawn(process.execPath, [serverPath, '--file', file, '--port', '0'], {
    env: { ...process.env, COVER_RULES_TOKEN: '', COVER_RULES_FILE: '', COVER_RULES_PORT: '', COVER_RULES_HOST: '', ...extraEnv },
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  let output = '';
  const port = await new Promise((resolvePort, reject) => {
    const timer = setTimeout(() => reject(new Error('server did not start: ' + output)), 5000);
    child.stdout.on('data', (chunk) => {
      output += chunk;
      const match = output.match(/listening on http:\/\/127\.0\.0\.1:(\d+)\/cover-rules\.json/);
      if (match) {
        clearTimeout(timer);
        resolvePort(Number(match[1]));
      }
    });
    child.once('exit', (code) => {
      clearTimeout(timer);
      reject(new Error('server exited early: ' + code + ' ' + output));
    });
  });
  return { child, port };
}

async function stopServer(child) {
  if (child.exitCode === null) {
    child.kill();
    await new Promise((resolve) => child.once('exit', resolve));
  }
}

test('serves rules with ETag revalidation and safe methods', async (t) => {
  const dir = await mkdtemp(join(tmpdir(), 'cover-rules-server-'));
  const file = join(dir, 'rules.json');
  const first = JSON.stringify({ schema: 'cover.rules/v1', revision: 'test-one', rules: [{ value: 'synthetic-value', regex: false, ignoreCase: true }] });
  const second = JSON.stringify({ schema: 'cover.rules/v1', revision: 'test-two', rules: [{ value: 'synthetic-value', regex: false, ignoreCase: true }] });
  await writeFile(file, first);
  const { child, port } = await startServer(file);
  t.after(async () => { await stopServer(child); await rm(dir, { recursive: true, force: true }); });
  const url = 'http://127.0.0.1:' + port + '/cover-rules.json';
  let res = await fetch(url);
  assert.equal(res.status, 200);
  assert.match(res.headers.get('content-type'), /application\/json/);
  assert.equal(await res.text(), first);
  const etag = res.headers.get('etag');
  assert.ok(etag);
  res = await fetch(url, { headers: { 'if-none-match': etag } });
  assert.equal(res.status, 304);
  res = await fetch(url, { method: 'HEAD' });
  assert.equal(res.status, 200);
  assert.equal(await res.text(), '');
  res = await fetch(url, { method: 'POST' });
  assert.equal(res.status, 405);
  res = await fetch('http://127.0.0.1:' + port + '/nope');
  assert.equal(res.status, 404);
  await writeFile(file, second);
  res = await fetch(url, { headers: { 'if-none-match': etag } });
  assert.equal(res.status, 200);
  assert.equal(await res.text(), second);
  assert.notEqual(res.headers.get('etag'), etag);
});

test('optional token protects the rule payload', async (t) => {
  const dir = await mkdtemp(join(tmpdir(), 'cover-rules-server-'));
  const file = join(dir, 'rules.json');
  await writeFile(file, JSON.stringify({ schema: 'cover.rules/v1', rules: [] }));
  const { child, port } = await startServer(file, { COVER_RULES_TOKEN: 'synthetic-token' });
  t.after(async () => { await stopServer(child); await rm(dir, { recursive: true, force: true }); });
  const base = 'http://127.0.0.1:' + port;
  assert.equal((await fetch(base + '/cover-rules.json')).status, 404);
  assert.equal((await fetch(base + '/cover-rules.json?token=wrong')).status, 404);
  assert.equal((await fetch(base + '/cover-rules.json?token=synthetic-token')).status, 200);
  assert.equal((await fetch(base + '/healthz')).status, 200);
});
