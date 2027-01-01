// The command lumen-edge with the real counter, firewall and limit of speed. A container
// plays the VPS: the gateway shares its network, one more container is home.
import assert from 'node:assert/strict';
import { execFileSync, spawn, spawnSync } from 'node:child_process';
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { connect } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, before, beforeEach, test } from 'node:test';
import { setTimeout as sleep } from 'node:timers/promises';
import { docker, folder, image, key, link, mounts } from './gateway.ts';

const name = `lumen-limits-${process.pid}`;
const segmentBytes = 4_000_000;
const files = mkdtempSync(join(tmpdir(), 'lumen-limits-'));
chmodSync(files, 0o755);
const save = (file: string, content: string, mode = 0o644) => {
  writeFileSync(join(files, file), content);
  chmodSync(join(files, file), mode); // the umask of the developer may be stricter
};

const settings = {
  EDGE_HOSTS: 'edge.test',
  HOME_UPSTREAM: 'home:8080',
  EDGE_KEY: key,
  EDGE_ACCESS_CODE: 'only-for-tests',
};
const configure = (more: Record<string, string> = {}) =>
  save('edge.conf', Object.entries({ ...settings, ...more }).map((pair) => pair.join('=')).join('\n'));

let address = '';
const inServer = (...command: string[]) => docker('exec', `${name}-server`, ...command);
/** The command on the server with everything it printed. */
function run(...args: string[]) {
  const { status, stdout, stderr } = spawnSync('docker', ['exec', `${name}-server`, 'lumen-edge', ...args]);
  return { status, text: `${stdout}${stderr}` };
}
function tick(): string {
  const { status, text } = run('tick');
  assert.equal(status, 0, text);
  return text;
}
const usage = () => inServer('cat', '/var/lib/lumen-edge/usage').split(' ');
const dayBytes = () => Number(usage()[5]);
const editUsage = (expression: string) => inServer('sed', '-i', '-E', expression, '/var/lib/lumen-edge/usage');

/** The status, or 0 when nobody answers. */
function get(path: string): { status: number; seconds: number } {
  const { stdout } = spawnSync('curl', [
    ...['-s', '-o', '/dev/null', '-m', '4', '-w', '%{http_code} %{time_total}'],
    ...['--connect-to', `edge.test:80:${address}:80`, `http://edge.test${path}`],
  ]);
  const [status, seconds] = stdout.toString().split(' ').map(Number);
  return { status: status ?? 0, seconds: seconds ?? 0 };
}
const segment = (file: string) => link(`/media/videos/1/hls/a/720/${file}.ts`);
const isReachable = (port: number) =>
  new Promise<boolean>((done) => {
    const socket = connect({ host: address, port, timeout: 1500 });
    const end = (result: boolean) => () => (socket.destroy(), done(result));
    socket.on('connect', end(true)).on('error', end(false)).on('timeout', end(false));
  });

before(async () => {
  save('home.conf', `server { listen 8080; location / { return 200 page; }
    location /media/ { root /usr/share/nginx; try_files /segment =404; } }`);
  save('systemctl', '#!/bin/sh\necho "$@" >>/tmp/systemctl\n', 0o755);
  save('uptime', '5000.00 5000.00\n');
  configure();
  execFileSync('docker', ['build', '-q', '-t', 'lumen-edge-test', '-'], {
    input: `FROM debian:13-slim
      RUN apt-get update -q && apt-get install -yq --no-install-recommends nftables iproute2 curl tzdata netcat-openbsd`,
  });
  docker('network', 'create', name);
  docker(
    ...['run', '-d', '--name', `${name}-home`, '--network', name, '--network-alias', 'home'],
    ...['-v', `${files}/home.conf:/etc/nginx/conf.d/default.conf:ro`, '--user', '0', image, 'sh', '-c'],
    `head -c ${segmentBytes} /dev/urandom >/usr/share/nginx/segment && exec nginx -g 'daemon off;'`,
  );
  docker(
    ...['run', '-d', '--init', '--name', `${name}-server`, '--network', name, '--cap-add', 'NET_ADMIN'],
    ...['-v', `${folder}:/opt/lumen-edge:ro`, '-v', `${files}:/etc/lumen-edge:ro`],
    ...['-v', `${files}/systemctl:/usr/local/bin/systemctl:ro`, '-v', `${files}/uptime:/proc/uptime:ro`],
    ...['-v', `${name}:/var/lib/lumen-edge`, 'lumen-edge-test', 'sh', '-c'],
    'ln -s /opt/lumen-edge/lumen-edge /usr/local/sbin/ && mkdir -p /var/lib/lumen-edge/gate && exec nc -lk 22',
  );
  address = docker('inspect', `${name}-server`, '-f', '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}');
  docker(
    ...['run', '-d', '--name', `${name}-edge`, '--network', `container:${name}-server`, '--cap-drop', 'ALL'],
    ...Object.entries(settings).flatMap((pair) => ['-e', pair.join('=')]),
    ...['-e', 'EDGE_SCHEME=http', '-e', 'EDGE_LISTEN=80', '-e', 'EDGE_LISTEN_IPV6=[::]:80', '-e', 'EDGE_CACHE_SIZE=200m'],
    ...['-e', 'NGINX_ENTRYPOINT_LOCAL_RESOLVERS=1', ...mounts, '-v', `${name}:/var/lib/lumen-edge:ro`, image],
  );
  assert.equal(run('set-usage', '0', '0').status, 0);
  assert.equal(run('open', '+1', 'hour').status, 0);
  tick();
  for (let i = 0; get('/').status !== 200; i++) {
    assert.ok(i < 30, 'the gateway does not start');
    await sleep(200);
  }
});

beforeEach(() => {
  configure();
  run('set-usage', '0', '0');
  tick();
});

after(() => {
  for (const part of ['edge', 'server', 'home']) spawnSync('docker', ['rm', '-fv', `${name}-${part}`]);
  spawnSync('docker', ['volume', 'rm', name]);
  spawnSync('docker', ['network', 'rm', name]);
  rmSync(files, { recursive: true });
});

test('both directions are counted, also after a restart of the server', () => {
  const path = segment('counted');
  const spent = () => {
    const start = dayBytes();
    assert.equal(get(path).status, 200);
    tick();
    return (dayBytes() - start) / segmentBytes;
  };
  const [fromHome, fromCache] = [spent(), spent()];
  assert.ok(fromHome > 2 && fromHome < 2.3, `${fromHome} sizes of a new segment`);
  assert.ok(fromCache > 1 && fromCache < 1.2, `${fromCache} sizes of a segment in the cache`);

  const before = dayBytes();
  editUsage('s/ [0-9a-f-]{36} / 00000000-0000-0000-0000-000000000000 /');
  tick();
  const raw = Number(usage()[3]);
  assert.ok(dayBytes() >= before + raw && raw > segmentBytes, 'the new count of the system is added');
});

test('after the limit of a day videos stop, and the next day they are back', async () => {
  const path = segment('day');
  assert.equal(get(path).status, 200);
  run('set-usage', '80', '80');
  assert.match(tick(), /100 % of the limit of the day/);
  assert.equal(get(path).status, 503);
  assert.equal(get(link('/media/videos/1/thumbnails/a.jpg')).status, 200);
  assert.equal(get('/').status, 200);
  assert.equal(await isReachable(22), true);
  assert.match(inServer('tc', 'class', 'show', 'dev', 'eth0'), /1:1 root rate 10Mbit ceil 10Mbit/);
  assert.match(run('usage').text, /Videos: paused until .* \(.* 00:00 UTC\)/);

  editUsage('s/ [0-9]{4}-[0-9]{2}-[0-9]{2} / 2026-01-01 /');
  tick();
  assert.equal(get(path).status, 200);
  assert.match(inServer('tc', 'class', 'show', 'dev', 'eth0'), /1:1 root rate 200Mbit ceil 200Mbit/);
});

test('after the limit of a month only SSH and the tunnel are left', async () => {
  run('set-usage', '1', '2500');
  tick();
  assert.deepEqual([await isReachable(80), await isReachable(22)], [false, true]);
  assert.match(inServer('nft', 'list', 'chain', 'inet', 'lumen_edge', 'input'), /udp dport 51820 accept/);
  editUsage('s/ [0-9]{4}-[0-9]{2} ([0-9]+)$/ 2026-01 \\1/');
  tick();
  assert.equal(get(segment('month')).status, 200);
  assert.ok(Number(usage()[7]) < 1e9);
});

test('at the last limit the server turns itself off, but not right after a start', () => {
  const calls = () => inServer('sh', '-c', 'cat /tmp/systemctl 2>/dev/null; rm -f /tmp/systemctl');
  run('set-usage', '1', '2799');
  tick();
  assert.equal(calls(), '');
  run('set-usage', '1', '2800');
  save('uptime', '60.00 60.00\n');
  tick();
  assert.equal(calls(), '', 'there is time to change the limit');
  save('uptime', '5000.00 5000.00\n');
  tick();
  assert.equal(calls(), 'poweroff');
});

test('without the counter the permission for videos is not renewed', () => {
  const permission = () => inServer('cat', '/var/lib/lumen-edge/gate/video');
  const old = permission();
  for (const [reason, spoil] of [
    ['no file', () => inServer('rm', '/var/lib/lumen-edge/usage')],
    ['an empty file', () => inServer('truncate', '-s', '0', '/var/lib/lumen-edge/usage')],
    ['half of a file', () => editUsage('s/ [^ ]+$//')],
    ['a wrong number', () => editUsage('s/ [0-9]+$/ -5/')],
    ['a wrong setting', () => configure({ EDGE_DAY_LIMIT_GB: 'many' })],
    ['no interface', () => configure({ EDGE_INTERFACE: 'none0' })],
  ] as const) {
    run('set-usage', '0', '0');
    spoil();
    assert.notEqual(run('tick').status, 0, reason);
    assert.equal(permission(), old, reason);
    configure();
  }
  // The ports close as well when nobody repairs it for an hour.
  assert.match(inServer('nft', 'list', 'set', 'inet', 'lumen_edge', 'web'), /80 timeout 1h expires (59m|1h)/);
});

test('connections of HTTP/3 are counted like the ones of TCP', () => {
  assert.match(inServer('nft', 'list', 'chain', 'inet', 'lumen_edge', 'input'), /meta l4proto \{ (tcp, udp|6, 17) \} th dport \{ 80, 443 \} ct state new add @conn4/);
});

test('a warning comes once, the first month is shorter', () => {
  run('set-usage', '41', '41');
  assert.match(tick(), /50 % of the limit of the day/);
  assert.equal(tick(), '');
  run('set-usage', '64', '64');
  assert.match(tick(), /80 % of the limit of the day/);

  const now = new Date();
  const days = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + 1, 0)).getUTCDate();
  configure({ EDGE_SERVER_SINCE: `${now.toISOString().slice(0, 8)}${days}` });
  assert.match(run('usage').text, new RegExp(`of ${Math.floor(25000 / days) / 10} GB`));
});

test('home that is silent gives one warning, and one more when it is back', () => {
  const look = (more: Record<string, string>) => {
    configure({ EDGE_HOME_KEY: `${'A'.repeat(43)}=`, ...more });
    const { status, text } = run('look');
    assert.equal(status, 0, text);
    return text;
  };
  const silent = { HOME_UPSTREAM: 'home:1' };
  assert.equal(look({}), '');
  assert.equal(look(silent), '', 'a short break is not a failure');
  inServer('sh', '-c', 'echo "$(($(date +%s) - 300)) no" >/var/lib/lumen-edge/home-silent');
  assert.match(look(silent), /home does not answer: its computer is off or the tunnel is broken/);
  assert.equal(look(silent), '');
  assert.match(look({}), /home answers again after 5 min/);
  assert.equal(look({}), '');
});

test('everything together stays below 200 Mbit/s, and SSH answers', async () => {
  const path = segment('speed');
  assert.equal(get(path).status, 200);
  const viewers = Array.from({ length: 25 }, () => fetchThrough(path));
  await sleep(1000);
  const start = Date.now();
  assert.equal(await isReachable(22), true);
  const waited = Date.now() - start;
  const first = Math.min(...(await Promise.all(viewers)).map((v) => v.start));
  const seconds = (Date.now() - first) / 1000;
  const rate = (25 * segmentBytes * 8) / seconds / 1e6;
  assert.ok(rate > 120 && rate < 205, `${rate} Mbit/s`);
  assert.ok(waited < 300, `SSH has answered in ${waited} ms`);
});

async function fetchThrough(path: string) {
  const start = Date.now();
  const status = await new Promise((done) =>
    spawn('curl', [
      ...['-sf', '-o', '/dev/null', '--connect-to', `edge.test:80:${address}:80`],
      `http://edge.test${path}`,
    ]).on('close', done),
  );
  assert.equal(status, 0);
  return { start };
}
