// What nginx writes about a viewer: the gateway and the web server at home. The network has
// addresses of the internet, because the ones of an own network are not private.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { after, before, test } from 'node:test';
import { setTimeout as sleep } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';
import { docker, image, key, link, mounts } from './gateway.ts';

const name = `lumen-log-${process.pid}`;
const page = fileURLToPath(new URL('../../frontend/default.conf.template', import.meta.url));
const log = (server: string) => {
  const { stdout, stderr } = spawnSync('docker', ['logs', `${name}-${server}`]);
  return `${stdout}${stderr}`;
};
/** The status, or 000 when nobody answers. */
const get = (url: string, ...options: string[]) =>
  spawnSync('docker', ['exec', `${name}-viewer`, 'curl', '-sg', '-m', '5', '-o', '/dev/null', '-w', '%{http_code}', ...options, url])
    .stdout.toString();

before(async () => {
  docker('network', 'create', '--ipv6', '--subnet', '203.0.113.0/24', '--subnet', '2001:db8:77::/64', name);
  const run = (server: string, address: string, options: string[], ...command: string[]) =>
    docker(...['run', '-d', '--name', `${name}-${server}`, '--network', name, '--ip', `203.0.113.${address}`],
      ...['--ip6', `2001:db8:77::${address}`, ...options, image, ...command]);
  // The gateway looks for home at its start.
  run('web', '11', ['-e', 'API_UPSTREAM=127.0.0.1:1', '-e', 'S3_UPSTREAM=127.0.0.1:1', '-e', 'THUMBNAIL_URL=',
    '-e', 'NGINX_ENTRYPOINT_LOCAL_RESOLVERS=1', '-v', `${page}:/etc/nginx/templates/default.conf.template:ro`]);
  run('edge', '10', ['-e', `EDGE_KEY=${key}`, '-e', 'EDGE_GUARD=off', '-e', 'EDGE_HOSTS=edge.test', '-e', 'EDGE_SCHEME=http',
    '-e', 'EDGE_LISTEN=8080', '-e', 'EDGE_LISTEN_IPV6=[::]:8080', '-e', 'EDGE_CACHE_SIZE=10m',
    '-e', `HOME_UPSTREAM=${name}-web:8080`, '-e', 'NGINX_ENTRYPOINT_LOCAL_RESOLVERS=1', ...mounts]);
  run('viewer', '77', [], 'sleep', 'infinity');
  for (let i = 0; get('http://203.0.113.11:8080/') === '000' || get('http://203.0.113.10:8080/edge-alive', '-H', 'Host: edge.test') !== '200'; i++) {
    assert.ok(i < 50, log('edge') + log('web'));
    await sleep(200);
  }
});

after(() => {
  for (const server of ['edge', 'web', 'viewer']) spawnSync('docker', ['rm', '-fv', `${name}-${server}`]);
  spawnSync('docker', ['network', 'rm', name]);
});

test('the log has only the network of a viewer', () => {
  for (const host of ['203.0.113.10', '[2001:db8:77::10]']) get(`http://${host}:8080/api/v1/one?q=secret`, '-H', 'Host: edge.test');
  get('http://203.0.113.11:8080/api/v1/two?q=secret');
  assert.match(log('edge'), /^203\.0\.113\.0 \[.*GET \/api\/v1\/one /m);
  assert.match(log('edge'), /^2001:db8:: \[.*GET \/api\/v1\/one /m);
  assert.match(log('web'), /^203\.0\.113\.0 \[.*GET \/api\/v1\/two /m);
  // As from the gateway: the viewer has written the first address, and the last one is true.
  get('http://203.0.113.11:8080/api/v1/five', '-H', 'X-Forwarded-For: 192.0.2.1, 198.51.100.77');
  get('http://203.0.113.11:8080/api/v1/six', '-H', 'X-Forwarded-For: 2001:db8:5::77');
  assert.match(log('web'), /^198\.51\.100\.0 \[.*GET \/api\/v1\/five /m);
  assert.match(log('web'), /^2001:db8:: \[.*GET \/api\/v1\/six /m);
  assert.doesNotMatch(log('edge') + log('web'), /203\.0\.113\.77|77::77|secret/);
});

test('errors tell neither the address nor the signature', () => {
  // Nobody answers behind the web server, so both write an error.
  assert.equal(get(`http://203.0.113.10:8080${link('/media/videos/1/a.ts')}`, '-H', 'Host: edge.test'), '502');
  assert.equal(get('http://203.0.113.11:8080/media/videos/2/a.ts?X-Amz-Signature=abc'), '502');
  const lines = log('edge') + log('web');
  assert.match(lines, /GET \/media\/videos\/2\/a\.ts 502/);
  assert.doesNotMatch(lines, /203\.0\.113\.77|Signature|signature/);
});

test('both servers write the same number, and a viewer cannot choose it', () => {
  const own = 'f'.repeat(32);
  get('http://203.0.113.10:8080/api/v1/three', '-H', 'Host: edge.test', '-H', `X-Request-Id: ${own}`);
  const number = (text: string) => /three .*request=([0-9a-f]{32})$/m.exec(text)?.[1];
  assert.ok(number(log('edge')));
  assert.equal(number(log('web')), number(log('edge')));
  assert.notEqual(number(log('edge')), own);
  get('http://203.0.113.11:8080/api/v1/four', '-H', 'X-Request-Id: not a number');
  assert.match(log('web'), /four .*request=[0-9a-f]{32}$/m);
});

test('the numbers of the web server stand on their own port', () => {
  assert.equal(get('http://203.0.113.11:9091/metrics'), '200');
  assert.equal(get('http://203.0.113.11:9091/'), '404');
});
