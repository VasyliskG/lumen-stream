// HTTPS of the gateway with a certificate from Pebble, a small copy of Let's Encrypt. The
// command lumen-edge asks for it as on a VPS; a container with curl is the viewer.
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, before, beforeEach, test } from 'node:test';
import { setTimeout as sleep } from 'node:timers/promises';
import { docker, folder, image, key, link, mounts } from './gateway.ts';

const name = `lumen-https-${process.pid}`;
const pebble =
  'ghcr.io/letsencrypt/pebble@sha256:0c81f05db371f436c97fb894bd6d2ab8fc9c8e2ce40f8bef8a8e15941bcd75ef';
const code = 'only-for-tests';
const protocols = ['--http1.1', '--http2', '--http3-only'];
const files = mkdtempSync(join(tmpdir(), 'lumen-https-'));
chmodSync(files, 0o755);
const save = (file: string, content: string, mode = 0o644) => {
  writeFileSync(join(files, file), content);
  chmodSync(join(files, file), mode); // the umask of the developer may be stricter
};

const inServer = (script: string) => docker('exec', `${name}-server`, 'bash', '-ec', script);
function run(...args: string[]) {
  const { status, stdout, stderr } = spawnSync('docker', ['exec', `${name}-server`, 'lumen-edge', ...args]);
  return { status, text: `${stdout}${stderr}` };
}
/** Every authority has its own name and its own life of a certificate. */
const configure = (authority: string) =>
  inServer(`printf '%s\\n' EDGE_HOSTS=edge.test HOME_UPSTREAM=home:8080 'EDGE_KEY=${key}' EDGE_ACCESS_CODE=${code} \
    EDGE_ACME_URL=https://${authority}:14000/dir >/etc/lumen-edge/edge.conf`);
const serial = () => inServer('openssl x509 -in /etc/lumen-edge/tls/site.pem -noout -serial');

type Answer = { status: number; version: string; seconds: number; text: string };
/**
 * The answer with its headers. Without an answer the status is 0. The HTTP/3 of this curl is the
 * one of OpenSSL: about one request in 250 waits forever after the handshake, while quic-go gets
 * all answers from the same gateway. So a request that ends by time is sent again.
 */
function curl(...args: string[]): Answer {
  const isHttp3 = args.includes('--http3-only');
  for (let attempt = 1; ; attempt++) {
    const { stdout, status: exit } = spawnSync('docker', [
      ...['exec', '-i', `${name}-viewer`, 'curl', '-s', '-i', '-m', isHttp3 ? '5' : '15', '--cacert', '/tmp/roots.pem'],
      ...['-w', '\n%{http_code} %{http_version} %{time_total}', ...args],
    ], { input: 'x'.repeat(50_000) });
    if (isHttp3 && exit === 28 && attempt < 3) continue;
    const text = stdout.toString();
    const [status, version = '', seconds] = text.slice(text.lastIndexOf('\n') + 1).split(' ');
    return { status: Number(status), version, seconds: Number(seconds), text };
  }
}
/** The viewer trusts only the given authority, so every answer also checks the certificate. */
const trust = (authority: string) =>
  docker('exec', `${name}-viewer`, 'sh', '-c', `curl -sfk https://${authority}:15000/roots/0 >/tmp/roots.pem`);
const site = 'https://edge.test';
/** The signal to nginx does not wait for the processes with the new certificate. */
async function isTrusted() {
  for (let i = 0; curl(site).status === 0; i++) {
    assert.ok(i < 50, 'the gateway does not use the new certificate');
    await sleep(100);
  }
}
const segment = (file: string) => link(`/media/videos/1/hls/a/720/${file}.ts`);
let address = '';
/** One more address of the viewer, so that a blocked one does not disturb other tests. */
const from = (last: number) => `${address.replace(/\d+$/, '')}${last}`;

before(async () => {
  for (const [authority, validityPeriod] of [['short', 40], ['long', 90 * 86400]] as const) {
    save(`${authority}.json`, JSON.stringify({
      pebble: {
        listenAddress: '0.0.0.0:14000',
        managementListenAddress: '0.0.0.0:15000',
        certificate: 'test/certs/localhost/cert.pem',
        privateKey: 'test/certs/localhost/key.pem',
        httpPort: 80,
        tlsPort: 443,
        retryAfter: { authz: 1, order: 1 },
        keyAlgorithm: 'ecdsa',
        profiles: { default: { description: 'for tests', validityPeriod } },
      },
    }));
  }
  save('home.conf', `
    log_format body '$request_method $uri $request_length';
    access_log /tmp/requests body;
    server { listen 8080; client_max_body_size 0;
      location / { add_header Strict-Transport-Security max-age=31536000; return 200 "$http_host $http_x_forwarded_proto\\n"; }
      location /media/ { root /usr/share/nginx; try_files /segment =404; } }`);
  // The gateway shares processes with the server, so the signal of "docker kill" is real.
  save('docker', '#!/bin/sh\necho "$@" >>/tmp/docker\n[ "$1" != kill ] || pkill -HUP -f "nginx: master"\n', 0o755);
  // Pebble has a certificate of its own authority for its own address.
  save('certbot', '#!/bin/sh\nPYTHONWARNINGS=ignore exec /usr/bin/certbot --no-verify-ssl "$@"\n', 0o755);
  execFileSync('docker', ['build', '-q', '-t', 'lumen-https-test', '-'], {
    input: `FROM debian:13-slim
      RUN apt-get update -q && apt-get install -yq --no-install-recommends \\
        nftables iproute2 curl tzdata openssl certbot procps`,
  });
  docker('network', 'create', name);
  for (const authority of ['short', 'long']) {
    docker(
      ...['run', '-d', '--name', `${name}-${authority}`, '--network', name, '--network-alias', authority],
      ...['-e', 'PEBBLE_VA_NOSLEEP=1', '-e', 'PEBBLE_WFE_NONCEREJECT=0'],
      ...['-v', `${files}/${authority}.json:/pebble.json:ro`, pebble, '-config', '/pebble.json'],
    );
  }
  docker(
    ...['run', '-d', '--name', `${name}-home`, '--network', name, '--network-alias', 'home', '--user', '0'],
    ...['-v', `${files}/home.conf:/etc/nginx/conf.d/default.conf:ro`, image, 'sh', '-c'],
    `head -c 3000000 /dev/urandom >/usr/share/nginx/segment && exec nginx -g 'daemon off;'`,
  );
  docker(
    ...['run', '-d', '--init', '--name', `${name}-server`, '--network', name, '--network-alias', 'edge.test'],
    ...['--cap-add', 'NET_ADMIN', '-v', `${folder}:/opt/lumen-edge:ro`],
    ...['-v', `${files}/docker:/usr/local/bin/docker:ro`, '-v', `${files}/certbot:/usr/local/bin/certbot:ro`],
    ...['-v', `${name}-data:/var/lib/lumen-edge`, '-v', `${name}-settings:/etc/lumen-edge`],
    ...['lumen-https-test', 'bash', '-c'],
    'ln -s /opt/lumen-edge/lumen-edge /usr/local/sbin/ && mkdir -p /var/lib/lumen-edge/gate && exec sleep infinity',
  );
  address = docker('inspect', `${name}-server`, '-f', '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}');
  docker(
    ...['run', '-d', '--name', `${name}-viewer`, '--network', name, '--cap-add', 'NET_ADMIN', '--user', '0'],
    ...[image, 'sh', '-c', `for i in 201 202 203; do ip address add ${from(0).slice(0, -1)}$i/32 dev eth0; done; exec sleep 9999`],
  );
  configure('short');
  assert.equal(run('set-usage', '0', '0').status, 0);
  docker('exec', '-d', `${name}-server`, 'lumen-edge', 'watch');
  const temporary = run('prepare-certificate');
  assert.equal(temporary.status, 0, temporary.text);
  docker(
    ...['run', '-d', '--name', `${name}-edge`, '--cap-drop', 'ALL'],
    ...['--network', `container:${name}-server`, '--pid', `container:${name}-server`],
    ...['-e', 'EDGE_HOSTS=edge.test', '-e', 'HOME_UPSTREAM=home:8080', '-e', `EDGE_KEY=${key}`],
    ...['-e', `EDGE_ACCESS_CODE=${code}`, '-e', 'EDGE_SCHEME=https', '-e', 'EDGE_CACHE_SIZE=200m'],
    ...['-e', 'EDGE_LISTEN=80', '-e', 'EDGE_LISTEN_IPV6=[::]:80'],
    ...['-e', 'EDGE_LISTEN_TLS=443', '-e', 'EDGE_LISTEN_TLS_IPV6=[::]:443'],
    ...['-e', 'NGINX_ENTRYPOINT_LOCAL_RESOLVERS=1', ...mounts],
    ...['-v', `${name}-data:/var/lib/lumen-edge:ro`, '-v', `${name}-settings:/etc/lumen-edge:ro`, image],
  );
  for (let i = 0; curl('http://edge.test/').status !== 301; i++) {
    assert.ok(i < 30, execFileSync('sh', ['-c', `docker logs ${name}-edge 2>&1`]).toString());
    await sleep(200);
  }
});

beforeEach(() => {
  assert.equal(run('open', '+1', 'hour').status, 0);
});

after(() => {
  for (const part of ['edge', 'server', 'viewer', 'home', 'short', 'long']) {
    spawnSync('docker', ['rm', '-fv', `${name}-${part}`]);
  }
  spawnSync('docker', ['volume', 'rm', `${name}-data`, `${name}-settings`]);
  spawnSync('docker', ['network', 'rm', name]);
  rmSync(files, { recursive: true });
});

test('a certificate comes in the closed mode, a short one gives one warning', async () => {
  run('close');
  trust('short');
  assert.equal(curl(site).status, 0, 'nobody trusts the temporary certificate');
  const first = run('certificate');
  assert.equal(first.status, 0, first.text);
  assert.match(first.text, /certificate .* 0 days/);
  await isTrusted();
  const page = curl('-H', 'Accept: text/html', site);
  assert.equal(page.status, 403);
  assert.match(page.text, /Код доступу/);
  assert.equal(inServer('stat -c "%u %a" /etc/lumen-edge/tls/site.pem'), '101 400');

  assert.equal(run('certificate').text, '', 'one warning is enough');
});

test('a new certificate comes by itself and does not break downloads', async () => {
  const path = segment('long');
  assert.equal(curl('-o', '/dev/null', site + path).status, 200);
  const before = serial();
  // Slower than the change of the certificate.
  docker('exec', '-d', `${name}-viewer`, 'sh', '-c',
    `curl -sk --limit-rate 500k -o /tmp/slow -w '%{http_code} %{size_download}' '${site}${path}' >/tmp/slow.txt`);
  await sleep(500);
  const { status, text } = run('certificate');
  assert.equal(status, 0, text);
  assert.notEqual(serial(), before);
  for (let i = 0; i < 10; i++) assert.equal(curl(site).status, 200);
  for (let i = 0; docker('exec', `${name}-viewer`, 'cat', '/tmp/slow.txt') === ''; i++) {
    assert.ok(i < 100, 'the download does not end');
    await sleep(100);
  }
  assert.equal(docker('exec', `${name}-viewer`, 'cat', '/tmp/slow.txt'), '200 3000000');
});

test('a failed attempt leaves the certificate, another authority gives its own', async () => {
  const before = serial();
  configure('nowhere');
  assert.notEqual(run('certificate').status, 0);
  assert.equal(serial(), before);

  configure('long');
  const { status, text } = run('certificate');
  assert.equal(status, 0, text);
  assert.match(text, /the certificate of the site is new again, 89 days/);
  assert.equal(run('certificate').text, '', 'and one message that it is over');
  trust('long');
  await isTrusted();
  assert.match(run('usage').text, /Certificate: 89 days/);

  const fresh = serial();
  assert.equal(run('certificate').status, 0);
  assert.equal(serial(), fresh, 'it is too early for the next one');
});

test('HTTP only leads to HTTPS', () => {
  const answer = curl('http://edge.test/videos/1?t=5');
  assert.equal(answer.status, 301);
  assert.match(answer.text, /^Location: https:\/\/edge\.test\/videos\/1\?t=5\r$/m);
  inServer('install -D -m 644 /dev/stdin /var/lib/lumen-edge/acme/.well-known/acme-challenge/x <<<proof');
  run('close');
  assert.match(curl('http://edge.test/.well-known/acme-challenge/x').text, /proof/);
  assert.equal(curl('http://edge.test/.well-known/acme-challenge/y').status, 404);
});

test('foreign names and the address get no answer and no certificate', () => {
  for (const protocol of protocols) {
    assert.equal(curl(protocol, '-k', `https://${address}/`).status, 0, `${protocol} by the address`);
    const foreign = curl(protocol, '-k', '--connect-to', `evil.test:443:${address}:443`, 'https://evil.test/');
    assert.equal(foreign.status, 0, `${protocol} with a foreign name`);
    assert.equal(curl(protocol, '-H', 'Host: evil.test', site).status, 0, `${protocol} with a foreign host`);
  }
  assert.equal(curl(`http://${address}/`).status, 0);
  const verbose = spawnSync('docker', ['exec', `${name}-viewer`, 'curl', '-skv', `https://${address}/`]);
  assert.doesNotMatch(verbose.stderr.toString(), /edge\.test/);
});

test('only TLS 1.2 and 1.3', () => {
  const old = ['--tls-max', '1.1', '--tlsv1.0', '--ciphers', 'DEFAULT@SECLEVEL=0'];
  assert.equal(curl(...old, site).status, 0);
  assert.equal(curl('--tls-max', '1.2', site).status, 200);
  assert.equal(curl('--tlsv1.3', site).status, 200);
});

for (const [index, protocol] of protocols.entries()) {
  test(`${protocol}: the same rules`, () => {
    const page = curl(protocol, site);
    assert.deepEqual([page.status, page.version], [200, ['1.1', '2', '3'][index]]);
    assert.match(page.text, /^edge\.test https$/m, 'home knows the name and the protocol');
    assert.equal(page.text.match(/^strict-transport-security: max-age=31536000\r$/gim)?.length, 1);
    assert.match(page.text, /^alt-svc: h3=":443"/im);

    const path = segment(`same-${index}`);
    curl(protocol, '-o', '/dev/null', site + path);
    const cached = curl(protocol, '-r', '0-9', site + path);
    assert.equal(cached.status, 206);
    assert.match(cached.text, /^x-cache: HIT\r$/im);
    assert.match(cached.text, /^strict-transport-security:/im);
    assert.equal(curl(protocol, site + path.replace(/.$/, '!')).status, 403);

    // The browser may send every cookie in its own header.
    run('close');
    assert.equal(curl(protocol, '-H', 'Cookie: a=b', site).status, 403);
    const entered = curl(protocol, '-d', `code=${code}`, `${site}/edge-access?next=%2F`);
    assert.equal(entered.status, 303);
    const [, cookie = ''] = /^set-cookie: (.*)\r$/im.exec(entered.text) ?? [];
    assert.match(cookie, /; HttpOnly; SameSite=Lax; Secure$/);
    const value = cookie.split(';')[0];
    assert.equal(curl(protocol, '-H', 'Cookie: a=b', '-H', `Cookie: ${value}`, site).status, 200);
  });

  test(`${protocol}: a request for a file has no body`, () => {
    const path = segment(`body-${index}`);
    // The first one is without its length: HTTP/2 and HTTP/3 have no header that would tell about it.
    // The connection may close before the whole body is sent.
    for (const body of [['-T', '-'], ['--data-binary', '@-']]) {
      const { status } = curl(protocol, '-o', '/dev/null', '-X', 'GET', ...body, site + path);
      assert.ok([400, 413, 0].includes(status), `${body[0]}: ${status}`);
    }
    assert.doesNotMatch(docker('exec', `${name}-home`, 'cat', '/tmp/requests'), new RegExp(`body-${index}`));
  });

  test(`${protocol}: a program that takes everything is stopped`, () => {
    const viewer = ['--interface', from(201 + index)];
    // Many short connections: the HTTP/3 of this curl sometimes gets no second answer from a
    // connection that has rested, also from a server without any settings. Others do.
    const { stdout } = spawnSync('docker', ['exec', `${name}-viewer`, 'sh', '-c',
      `seq 35 | xargs -P 10 -I{} curl -sk -m 5 ${protocol} ${viewer.join(' ')} -Z --parallel-immediate --parallel-max 20 \
        -r 0-9 -o /dev/null -w '%{http_code}\\n' '${site}${segment('many')}&n={}-[1-20]'`]);
    const statuses = stdout.toString().trim().split('\n');
    const served = statuses.filter((status) => status === '206').length;
    assert.ok(served >= 100 && served <= 400, `${served} of ${statuses.length} segments`);
    assert.ok(statuses.includes('429'));
    assert.equal(curl(protocol, ...viewer, site).status, 0, 'the address is blocked');
    assert.equal(curl(protocol, site).status, 200);
  });
}
