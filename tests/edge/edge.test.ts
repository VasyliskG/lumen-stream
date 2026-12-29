// The gateway of infra/edge with a small server in place of home, which counts requests.
// Needs only Docker: node --test edge/edge.test.ts
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { createServer, type IncomingMessage } from 'node:http';
import { after, before, test } from 'node:test';
import { setTimeout as sleep } from 'node:timers/promises';
import { docker, link, now, startGateway, uploadLink } from './gateway.ts';

type Seen = { method: string; url: string; headers: IncomingMessage['headers']; body: number };
const seen: Seen[] = [];
const requestsOf = (path: string) => seen.filter((r) => r.url.split('?')[0] === path);

const home = createServer(async (request, response) => {
  let body = 0;
  for await (const chunk of request) body += (chunk as Buffer).length;
  const { method = '', url = '', headers } = request;
  seen.push({ method, url, headers, body });
  if (url.startsWith('/api/v1/stream')) {
    // The web server at home drops X-Accel-Buffering, so the gateway does not see it.
    response.writeHead(200, { 'Content-Type': 'text/event-stream' }).write('data: first\n\n');
    return; // the stream stays open
  }
  if (url.includes('slow')) await sleep(1000);
  const status = Number(/status-(\d+)/.exec(url)?.[1] ?? 200);
  const content = url.includes('large') ? Buffer.alloc(512 * 1024, url) : 'content of a file';
  response.writeHead(status, {
    'Accept-Ranges': 'bytes',
    'Content-Length': content.length,
    'Cache-Control': 'private, immutable',
    Expires: new Date(0).toUTCString(),
    Vary: 'Origin',
    'Access-Control-Allow-Origin': headers.origin ?? '*',
  });
  response.end(content);
});

let container = '';
let edge = '';

const get = async (path: string, headers: Record<string, string> = {}) => {
  const response = await fetch(edge + path, { headers });
  const text = await response.text();
  return { status: response.status, cache: response.headers.get('x-cache'), response, text };
};

before(async () => {
  // As in the local stack: the limits have their own tests in guard.test.ts.
  ({ container, edge } = await startGateway(home, { EDGE_GUARD: 'off', EDGE_CACHE_SIZE: '2m' }));
});

after(() => {
  if (container) docker('rm', '-f', container);
  home.close();
  home.closeAllConnections();
});

test('a file leaves home once, also with a new link', async () => {
  const path = '/media/videos/1/hls/a/720/0001.ts';
  const first = await get(link(path), { Origin: 'http://a.example' });
  const second = await get(link(path, 1800), { Origin: 'http://b.example' });
  assert.deepEqual([first.status, first.cache], [200, 'MISS']);
  assert.deepEqual([second.status, second.cache, second.text], [200, 'HIT', 'content of a file']);
  assert.equal(second.response.headers.get('access-control-allow-origin'), null);
  assert.equal(requestsOf(path).length, 1);

  const part = await get(link(path), { Range: 'bytes=0-6' });
  assert.deepEqual([part.status, part.cache, part.text], [206, 'HIT', 'content']);
});

test('the browser keeps a file no longer than its link works', async () => {
  for (const [path, scope] of [
    ['/media/videos/2/thumbnails/a.jpg', 'public'],
    ['/media/videos/2/hls/a/720/0001.ts', 'private'],
  ] as const) {
    for (const life of [3600, 100]) {
      const { response } = await get(link(path, life));
      const [, name, age, end] =
        /^(\w+), max-age=(\d+), (\w+)$/.exec(response.headers.get('cache-control') ?? '') ?? [];
      assert.deepEqual([name, end], [scope, 'immutable']);
      assert.ok(Number(age) <= life && Number(age) > life - 10, `${age} of ${life} seconds`);
      assert.equal(response.headers.get('expires'), null);
    }
  }
});

test('a wrong link opens nothing, even when the file is in the cache', async () => {
  const path = '/media/videos/3/hls/a/720/0001.ts';
  const right = link(path);
  assert.equal((await get(right)).status, 200);
  const other = link('/media/videos/4/hls/a/720/0001.ts').split('?')[1];
  const wrong = {
    'no parameters': path,
    'no signature': right.replace(/&edge-signature.*/, ''),
    'empty signature': right.replace(/(edge-signature=).*/, '$1'),
    'changed signature': right.slice(0, -2) + (right.at(-2) === 'A' ? 'B' : 'A') + right.at(-1),
    'longer time': right.replace(/edge-expires=\d+/, `edge-expires=${now() + 9999}`),
    'signature of another file': `${path}?${other}`,
    'another key': link(path, 3600, 'another key'),
    'an old link': link(path, -1),
    'two times': `${right}&edge-expires=${now() + 9999}`,
  };
  for (const [name, url] of Object.entries(wrong)) {
    const { status, response } = await get(url);
    assert.equal(status, 403, name);
    assert.equal(response.headers.get('cache-control'), 'no-store', name);
  }
  assert.equal(requestsOf(path).length, 1);
});

test('a hidden video is closed after the end of its link', async () => {
  const path = '/media/videos/5/hls/a/720/0001.ts';
  const short = link(path, 2);
  assert.equal((await get(short)).status, 200);
  await sleep(3000);
  assert.equal((await get(short)).status, 403);
  assert.equal((await get(link(path))).cache, 'HIT', 'the file is still in the cache');
});

test('a hundred viewers of a new segment make one request home', async () => {
  const path = '/media/videos/6/hls/a/720/slow.ts';
  const answers = await Promise.all(Array.from({ length: 100 }, () => get(link(path))));
  assert.ok(answers.every((a) => a.status === 200 && a.text === 'content of a file'));
  assert.equal(requestsOf(path).length, 1);
});

test('errors are not kept', async () => {
  for (const status of [403, 404, 500, 503]) {
    const path = `/media/videos/7/hls/a/720/status-${status}.ts`;
    for (const _ of [1, 2]) {
      const answer = await get(link(path));
      assert.equal(answer.status, status);
      assert.equal(answer.response.headers.get('cache-control'), 'no-store');
    }
    assert.equal(requestsOf(path).length, 2, String(status));
  }
});

test('an upload goes home as it is', async () => {
  const path = '/media/videos/8/source';
  const target = uploadLink(path);
  for (const _ of [1, 2]) {
    const response = await fetch(edge + target, {
      method: 'PUT',
      body: new Uint8Array(3_000_000),
      headers: { 'Content-Type': 'video/mp4' },
    });
    assert.equal(response.status, 200);
  }
  const uploads = requestsOf(path);
  assert.equal(uploads.length, 2);
  assert.deepEqual(
    [uploads[0]?.method, uploads[0]?.url, uploads[0]?.body, uploads[0]?.headers['content-type']],
    ['PUT', target, 3_000_000, 'video/mp4'],
  );
  assert.equal((await fetch(edge + link(path), { method: 'DELETE' })).status, 403);
});

test('home gets the host and the address of the viewer, the storage no secrets', async () => {
  const secrets = { Authorization: 'Bearer secret', Cookie: 'session=secret' };
  await get('/api/v1/me', { ...secrets, 'X-Forwarded-For': '9.9.9.9' });
  const [request] = requestsOf('/api/v1/me');
  assert.match(String(request?.headers['x-forwarded-for']), /^9\.9\.9\.9, \d+\.\d+\.\d+\.\d+$/);
  assert.equal(request?.headers.host, new URL(edge).host);
  assert.equal(request?.headers.authorization, 'Bearer secret');

  const path = '/media/videos/9/thumbnails/a.jpg';
  await get(link(path), secrets);
  const [file] = requestsOf(path);
  assert.equal(file?.headers.host, new URL(edge).host);
  assert.deepEqual([file?.headers.authorization, file?.headers.cookie], [undefined, undefined]);
});

test('answers of the API are not kept, events come at once', async () => {
  for (const _ of [1, 2]) await get('/api/v1/videos');
  assert.equal(requestsOf('/api/v1/videos').length, 2);
  const stream = await fetch(`${edge}/api/v1/stream`, { signal: AbortSignal.timeout(5000) });
  const reader = stream.body?.getReader();
  const event = await reader?.read();
  assert.equal(new TextDecoder().decode(event?.value as Uint8Array), 'data: first\n\n');
  await reader?.cancel();
});

test('the cache does not outgrow its limit', async () => {
  for (let i = 0; i < 20; i++) await get(link(`/media/videos/10/large-${i}.ts`));
  const size = () => Number(docker('exec', container, 'du', '-sk', '/var/cache/nginx').split('\t')[0]);
  for (let i = 0; size() > 2500; i++) {
    assert.ok(i < 30, `${size()} KB are left`);
    await sleep(1000);
  }
});

// The last one: it stops home.
test('the log has no signatures, also after errors', async () => {
  home.close();
  home.closeAllConnections();
  assert.equal((await get(link('/media/videos/11/thumbnails/a.jpg'))).status, 502);
  const log = execFileSync('sh', ['-c', `docker logs ${container} 2>&1`]).toString();
  assert.match(log, /GET \/media\/videos\/11\/thumbnails\/a\.jpg 502/);
  assert.doesNotMatch(log, /edge-signature|X-Amz-Signature/);
});
