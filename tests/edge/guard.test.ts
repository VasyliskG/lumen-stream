// The protection of the gateway: closed mode, limits for one address, uploads, scanners.
// The counter of traffic is only a file here; limits.test.ts checks the real one.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createServer, request, type IncomingMessage } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, before, beforeEach, test } from 'node:test';
import { setTimeout as sleep } from 'node:timers/promises';
import { docker, link, now, startGateway, uploadLink } from './gateway.ts';

const code = 'only-for-tests';
const seen: string[] = [];
let received = 0;
const home = createServer((incoming, response) => {
  seen.push(`${incoming.method} ${incoming.url?.split('?')[0]}`);
  incoming.on('data', (chunk: Buffer) => (received += chunk.length));
  if (incoming.method === 'PUT') {
    incoming.on('end', () => response.end());
    return;
  }
  const isPage = incoming.headers.accept?.includes('text/html');
  // Home sends a compressed page to everyone who can read one.
  if (isPage) response.setHeader('X-Encoding', incoming.headers['accept-encoding'] ?? 'none');
  response.setHeader('Content-Type', isPage ? 'text/html' : 'video/mp2t');
  setTimeout(() => response.end(isPage ? '<html><body><div></div></body></html>' : 'x'.repeat(2000)), 5);
});

const gate = mkdtempSync(join(tmpdir(), 'lumen-gate-'));
chmodSync(gate, 0o755); // nginx works as another user
const write = (name: string, content: string) => writeFileSync(join(gate, name), content, { mode: 0o644 });
const openSite = () => write('open-until', String(now() + 600));
const closeSite = () => write('open-until', '0');
const openVideos = () => write('video', `open ${now() + 100}`);

let container = '';
let port = 0;

type Answer = { status: number; headers: IncomingMessage['headers']; text: string };
type Options = { from?: string; method?: string; headers?: Record<string, string>; body?: string | Buffer };

/** A request from the given address; all of 127.0.0.0/8 belongs to this computer. Without an answer the status is 0. */
const ask = (path: string, { from = '127.0.0.1', method = 'GET', headers = {}, body }: Options = {}) =>
  new Promise<Answer>((done) => {
    const outgoing = request({
      ...{ host: '127.0.0.1', port, path, method, localAddress: from, agent: false },
      headers: { Host: '127.0.0.1', ...(body && { 'Content-Length': body.length }), ...headers },
    });
    outgoing.on('response', (response) => {
      let text = '';
      response.on('data', (chunk) => (text += chunk));
      response.on('end', () => done({ status: response.statusCode ?? 0, headers: response.headers, text }));
      response.on('error', () => done({ status: 0, headers: {}, text }));
    });
    outgoing.on('error', () => done({ status: 0, headers: {}, text: '' }));
    outgoing.end(body);
  });
const html = { Accept: 'text/html' };
const segment = (name: string) => link(`/media/videos/1/hls/a/720/${name}.ts`);

before(async () => {
  openSite();
  openVideos();
  ({ container, port } = await startGateway(
    home,
    { EDGE_ACCESS_CODE: code, EDGE_CACHE_SIZE: '10m' },
    ['-v', `${gate}:/var/lib/lumen-edge/gate:ro`],
  ));
});

beforeEach(() => {
  openSite();
  openVideos();
  seen.length = 0;
  received = 0;
});

after(() => {
  if (container) docker('rm', '-f', container);
  home.close();
  home.closeAllConnections();
  rmSync(gate, { recursive: true });
});

test('one viewer is an IPv4 address or a /64 of IPv6', async () => {
  const { default: edge } = await import('../../infra/edge/edge.js' as string);
  for (const [address, viewer] of [
    ['10.1.2.3', '10.1.2.3'],
    ['::ffff:10.1.2.3', '10.1.2.3'],
    ['2001:db8:1:2:3:4:5:6', '2001:db8:1:2::/64'],
    ['2001:db8:1:2:ffff::1', '2001:db8:1:2::/64'],
    ['2001:db8::1', '2001:db8:0:0::/64'],
    ['2001:db8::', '2001:db8:0:0::/64'],
    ['::1', '0:0:0:0::/64'],
  ]) {
    assert.equal(edge.network(address), viewer);
  }
});

test('the closed mode lets nothing through', async () => {
  const cached = segment('closed');
  assert.equal((await ask(cached)).status, 200);
  seen.length = 0;
  closeSite();
  const upload = { method: 'PUT', body: 'x' };
  for (const [path, options] of [
    ['/', {}],
    ['/videos/1', {}],
    ['/assets/index.js', {}],
    ['/api/v1/videos', {}],
    ['/api/v1/auth/login', { method: 'POST', body: '{}' }],
    [link('/media/videos/1/thumbnails/a.jpg'), {}],
    [cached, {}],
    [segment('new'), {}],
    [uploadLink('/media/videos/1/source'), upload],
    ['/edge-closed', {}],
  ] as [string, Options][]) {
    assert.equal((await ask(path, options)).status, 403, path);
  }
  const page = await ask('/videos/1?t=5', { headers: html });
  assert.equal(page.status, 403);
  assert.match(page.text, /Код доступу/);
  assert.match(page.text, /action="\/edge-access\?next=%2Fvideos%2F1%3Ft%3D5"/);
  assert.match((await ask('/robots.txt')).text, /Disallow: \/\n/);
  assert.deepEqual(seen, []);
});

test('the code opens the site for thirty days', async () => {
  closeSite();
  const form = { 'Content-Type': 'application/x-www-form-urlencoded', ...html };
  const enter = (value: string, next = '%2Fvideos%2F1') =>
    ask(`/edge-access?next=${next}`, { from: '127.0.1.1', method: 'POST', headers: form, body: `code=${value}` });

  assert.equal((await enter('wrong')).status, 403);
  const right = await enter(code);
  assert.deepEqual([right.status, right.headers.location], [303, '/videos/1']);
  const [cookie = ''] = right.headers['set-cookie'] ?? [];
  assert.match(cookie, /; Path=\/; Max-Age=2592000; HttpOnly; SameSite=Lax$/);
  const Cookie = `a=b; ${cookie.split(';')[0]}`;
  for (const path of ['/', '/api/v1/videos', segment('with-code')]) {
    assert.equal((await ask(path, { headers: { Cookie } })).status, 200, path);
  }

  const [value = '', signature] = cookie.split(';')[0]?.split('=')[1]?.split('.') ?? [];
  for (const wrong of [`${Number(value) + 1}.${signature}`, `${value}.x`, value, `${now() - 1}.${signature}`]) {
    assert.equal((await ask('/', { headers: { Cookie: `edge-access=${wrong}` } })).status, 403, wrong);
  }
  for (const next of ['https:%2F%2Fevil.example', '%2F%2Fevil.example', '%2F%5Cevil.example', '%2Fa%0D%0AX:1', '']) {
    assert.equal((await enter(code, next)).headers.location, '/', next);
  }
  assert.deepEqual(seen.filter((line) => line.includes('edge-access')), []);
});

test('the code cannot be guessed', async () => {
  closeSite();
  const enter = (value: string, from: string) =>
    ask('/edge-access', { from, method: 'POST', body: `code=${value}` });
  for (let i = 0; i < 10; i++) assert.equal((await enter(`wrong-${i}`, '127.0.1.2')).status, 403);
  assert.equal((await enter('wrong', '127.0.1.2')).status, 429);
  assert.equal((await enter(code, '127.0.1.2')).status, 429, 'the right code must not stand out');
  assert.equal((await enter(code, '127.0.1.3')).status, 303, 'others can enter');
});

test('an opened site closes by itself', async () => {
  write('open-until', String(now() + 2));
  assert.equal((await ask('/')).status, 200);
  await sleep(2100);
  assert.equal((await ask('/')).status, 403);
  for (const broken of ['', 'soon']) {
    write('open-until', broken);
    assert.equal((await ask('/')).status, 403);
  }
});

test('without a fresh permission of the counter videos are closed, the site works', async () => {
  const path = segment('paused');
  assert.equal((await ask(path)).status, 200);
  const midnight = now() + 5000;
  for (const [state, least, most, text] of [
    [`paused ${midnight} 02:00`, 4990, 5000, /денний ліміт трафіку вичерпано.*02:00/],
    [`open ${now() - 1}`, 60, 60, /тимчасово недоступні/],
    [`open ${now() + 9999}`, 60, 60, /тимчасово недоступні/],
    ['', 60, 60, /тимчасово недоступні/],
  ] as const) {
    write('video', state);
    const answer = await ask(path);
    const wait = Number(answer.headers['retry-after']);
    assert.equal(answer.status, 503, state);
    assert.ok(wait >= least && wait <= most, `${wait} seconds`);
    assert.equal((await ask(uploadLink('/media/videos/1/source'), { method: 'PUT', body: 'x' })).status, 503);
    assert.equal((await ask(link('/media/videos/1/thumbnails/a.jpg'))).status, 200);
    assert.equal((await ask('/api/v1/videos')).status, 200);
    const page = await ask('/', { headers: { ...html, 'Accept-Encoding': 'gzip' } });
    assert.deepEqual([page.status, page.headers['x-encoding']], [200, 'none']);
    assert.match(page.text, text);
  }
  openVideos();
  assert.equal((await ask(path)).status, 200);
  const page = await ask('/', { headers: { ...html, 'Accept-Encoding': 'gzip' } });
  assert.deepEqual([page.text.includes('role="status"'), page.headers['x-encoding']], [false, 'gzip']);
});

test('an upload that cannot be right does not go home', async () => {
  const path = '/media/videos/1/source';
  const body = Buffer.alloc(20_000_000);
  const put = (url: string, from: string, headers = {}) => ask(url, { from, method: 'PUT', body, headers });
  for (const url of [
    path,
    `${path}?X-Amz-Signature=${'a'.repeat(64)}`,
    uploadLink(path).replace(/X-Amz-Signature=a+/, 'X-Amz-Signature=x'),
    uploadLink(path, 3700),
  ]) {
    // The connection may close before the whole body is sent.
    assert.ok([403, 0].includes((await put(url, '127.0.1.4')).status), url);
  }
  assert.deepEqual([seen, received], [[], 0]);
  assert.equal((await put(uploadLink(path), '127.0.1.4')).status, 200);
  assert.equal(received, body.length);

  const statuses = await Promise.all(
    Array.from({ length: 30 }, () => ask(uploadLink(path), { from: '127.0.1.5', method: 'PUT', body: 'x' })),
  );
  assert.ok(statuses.filter((a) => a.status === 200).length <= 11);
  assert.ok(statuses.some((a) => a.status === 429));
  // Only an upload may be large.
  assert.ok([413, 0].includes((await ask('/api/v1/videos', { method: 'POST', body })).status));
});

test('thirty viewers behind one address watch, a program that takes everything does not', async () => {
  const from = '127.0.1.6';
  const failures: string[] = [];
  const viewer = async (id: number) => {
    const get = async (path: string) => {
      const { status } = await ask(path, { from });
      if (status !== 200) failures.push(`${status} ${path}`);
    };
    await get('/');
    await Promise.all([
      ...Array.from({ length: 20 }, (_, i) => get(`/assets/${i}.js`)),
      ...Array.from({ length: 12 }, (_, i) => get(`/api/v1/${i}`)),
      ...Array.from({ length: 12 }, (_, i) => get(link(`/media/videos/${i}/thumbnails/a.jpg`))),
    ]);
    // The player fills its reserve and then takes one segment in four seconds.
    for (let i = 0; i < 8; i++) await get(segment(`viewer-${id % 3}-${i}`));
    for (let i = 8; i < 12; i++) {
      await sleep(4000);
      await get(segment(`viewer-${id % 3}-${i}`));
    }
  };
  const program = async () => {
    const statuses: number[] = [];
    await Promise.all(
      Array.from({ length: 50 }, async () => {
        for (let i = 0; i < 20; i++) statuses.push((await ask(segment(`all-${i}`), { from: '127.0.1.7' })).status);
      }),
    );
    return statuses;
  };
  const [statuses] = await Promise.all([program(), ...Array.from({ length: 30 }, (_, id) => viewer(id))]);
  assert.deepEqual(failures, []);
  const served = statuses.filter((status) => status === 200).length;
  assert.ok(served <= 400, `${served} of ${statuses.length} segments`);
  assert.ok(statuses.includes(429));
  assert.equal((await ask('/', { from: '127.0.1.7' })).status, 0, 'the address is blocked');
});

test('without home the viewer gets a page, a program JSON', async () => {
  // It takes the connection and says nothing, as after a break of the network.
  const silent = createServer(() => {});
  const started = await startGateway(silent, { EDGE_GUARD: 'off', EDGE_CACHE_SIZE: '10m' });
  try {
    const start = Date.now();
    const page = await fetch(started.edge, { headers: html });
    assert.deepEqual([page.status, page.headers.get('retry-after')], [503, '30']);
    assert.match(await page.text(), /Сервер тимчасово недоступний/);
    assert.ok(Date.now() - start < 11_000);
    silent.close();
    silent.closeAllConnections();
    const answer = await fetch(`${started.edge}/api/v1/videos`, { method: 'POST', body: '{}' });
    assert.equal(answer.status, 503);
    assert.match(((await answer.json()) as { error: string }).error, /home server/);
  } finally {
    docker('rm', '-f', started.container);
    silent.close();
    silent.closeAllConnections();
  }
});

test('one connection is limited, but faster than 1080p', async () => {
  const large = createServer((_, response) => response.end(Buffer.alloc(6_000_000)));
  const started = await startGateway(large, { EDGE_ACCESS_CODE: code, EDGE_CACHE_SIZE: '20m' }, [
    ...['-v', `${gate}:/var/lib/lumen-edge/gate:ro`],
  ]);
  try {
    const start = Date.now();
    const answer = await fetch(started.edge + segment('large'));
    const { byteLength } = await answer.arrayBuffer();
    const rate = (byteLength * 8) / (Date.now() - start) / 1000;
    assert.equal(byteLength, 6_000_000);
    assert.ok(rate > 10 && rate < 30, `${rate} Mbit/s`);
  } finally {
    docker('rm', '-f', started.container);
    large.close();
    large.closeAllConnections();
  }
});

test('foreign names and scanners get no answer and do not reach home', async () => {
  for (const Host of ['evil.example', '10.0.0.1', 'localhost']) {
    assert.equal((await ask('/', { headers: { Host } })).status, 0, Host);
  }
  const scanner = '127.0.1.8';
  const paths = ['/wp-login.php', '/.env', '/.git/config', '/phpmyadmin/', '/a/b.php', '/backup.sql', '/cgi-bin/x'];
  for (const path of paths) assert.equal((await ask(path, { from: scanner })).status, 0, path);
  assert.deepEqual(seen, []);
  assert.equal((await ask('/', { from: scanner })).status, 200);
  for (const path of paths) await ask(path, { from: scanner });
  assert.equal((await ask('/', { from: scanner })).status, 0, 'a stubborn one is blocked');
  // Ordinary addresses of the platform look like nothing of this.
  for (const path of ['/admin/users', '/videos/1', '/api/v1/x.php', '/theme.js', '/moderation/rules']) {
    assert.equal((await ask(path)).status, 200, path);
  }
});

test('search engines are told to stay away', async () => {
  for (const path of ['/', '/api/v1/videos', segment('robots'), '/robots.txt']) {
    assert.match(String((await ask(path)).headers['x-robots-tag']), /noindex/, path);
  }
});

test('the log has neither the code nor the cookie', () => {
  const log = execFileSync('sh', ['-c', `docker logs ${container} 2>&1`]).toString();
  assert.match(log, /strikes=blocked/);
  assert.ok(!log.includes(code) && !log.includes('edge-signature'));
});
