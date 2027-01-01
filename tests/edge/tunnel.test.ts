// The tunnel between two containers: one plays the VPS, the other the home server with
// exactly the settings that lumen-edge prints. Behind home stands one more computer.
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, before, test } from 'node:test';
import { setTimeout as sleep } from 'node:timers/promises';
import { docker, folder, image, key, mounts } from './gateway.ts';

const name = `lumen-tunnel-${process.pid}`;
const files = mkdtempSync(join(tmpdir(), 'lumen-tunnel-'));
chmodSync(files, 0o755);
const save = (file: string, content: string, mode = 0o644) => {
  writeFileSync(join(files, file), content);
  chmodSync(join(files, file), mode);
};
const at = (place: string, script: string) => docker('exec', `${name}-${place}`, 'bash', '-ec', script);
const addressOf = (place: string, network: string) =>
  docker('inspect', `${name}-${place}`, '-f', `{{(index .NetworkSettings.Networks "${network}").IPAddress}}`);
const isOpen = (address: string, port: number, options = '') =>
  at('server', `curl -s -m 2 ${options} http://${address}:${port}/ || true`) === `port ${port}`;
/** Seconds until the site at home answers through the tunnel. */
async function recovery(limit: number): Promise<number> {
  const start = Date.now();
  while (!isOpen('10.8.0.2', 30080)) {
    assert.ok(Date.now() - start < limit * 1000, `no answer in ${limit} seconds`);
    await sleep(500);
  }
  return (Date.now() - start) / 1000;
}

let homeKey = '';
let printed = '';
let lan = '';

before(() => {
  save('edge.conf', '');
  save('ports.conf', [22, 3300, 6443, 10250, 30080, 30090]
    .map((port) => `server { listen ${port}; location / { return 200 "port ${port}"; } }`).join('\n'));
  save('numbers.conf', 'server { listen 9100; location / { return 200 numbers; } }');
  // There is no systemd in a container.
  save('systemctl', `#!/bin/sh
    case "$*" in "restart wg-quick@"*) name=\${2#*@}; wg-quick down $name; wg-quick up $name ;; esac`, 0o755);
  execFileSync('docker', ['build', '-q', '-t', 'lumen-tunnel-test', '-'], {
    input: `FROM debian:13-slim
      RUN apt-get update -q && apt-get install -yq --no-install-recommends \\
        nftables iproute2 curl tzdata wireguard-tools iputils-ping`,
  });
  docker('network', 'create', name);
  docker('network', 'create', `${name}-lan`);
  const machine = (place: string, ...options: string[]) =>
    docker(
      ...['run', '-d', '--init', '--name', `${name}-${place}`, '--cap-add', 'NET_ADMIN', ...options],
      ...['lumen-tunnel-test', 'bash', '-c', 'mkdir -p /var/lib/lumen-edge/gate; exec sleep infinity'],
    );
  machine('server', '--network', name, '-v', `${folder}/lumen-edge:/usr/local/sbin/lumen-edge:ro`,
    '-v', `${files}/systemctl:/usr/local/bin/systemctl:ro`, '-v', `${name}:/var/lib/lumen-edge`);
  // k3s turns forwarding on, so home would pass packets into its network.
  machine('home', '--network', name, '--sysctl', 'net.ipv4.ip_forward=1');
  docker('network', 'connect', `${name}-lan`, `${name}-home`);
  machine('neighbour', '--network', `${name}-lan`);
  lan = addressOf('neighbour', `${name}-lan`);
  at('neighbour', `ip route add 10.8.0.0/24 via ${addressOf('home', `${name}-lan`)}`);
  for (const place of ['home', 'neighbour']) {
    docker(...['run', '-d', '--name', `${name}-${place}-web`, '--network', `container:${name}-${place}`],
      ...['--user', '0', '-v', `${files}/ports.conf:/etc/nginx/conf.d/default.conf:ro`, image]);
  }
  at('server', `mkdir -p /etc/lumen-edge && printf '%s\\n' EDGE_HOSTS=edge.test HOME_UPSTREAM=10.8.0.2:30080 \
    'EDGE_KEY=${key}' EDGE_ACCESS_CODE=only-for-tests >/etc/lumen-edge/edge.conf && lumen-edge firewall`);
  homeKey = at('home', 'umask 077; wg genkey >/etc/wireguard/lumen-edge.key; wg pubkey </etc/wireguard/lumen-edge.key');
});

after(() => {
  for (const part of ['edge', 'numbers', 'home-web', 'neighbour-web', 'server', 'home', 'neighbour']) {
    spawnSync('docker', ['rm', '-fv', `${name}-${part}`]);
  }
  spawnSync('docker', ['volume', 'rm', name]);
  spawnSync('docker', ['network', 'rm', name, `${name}-lan`]);
  rmSync(files, { recursive: true });
});

test('a wrong key or address changes nothing', () => {
  for (const args of ['', 'key 1.2.3.4', homeKey, `${homeKey} edge.test`, `${homeKey} ::1`]) {
    assert.notEqual(spawnSync('docker', ['exec', `${name}-server`, 'lumen-edge', 'tunnel', ...args.split(' ')]).status, 0);
  }
  assert.equal(at('server', 'ls /etc/wireguard'), '');
});

test('home connects with the printed settings', async () => {
  printed = at('server', `lumen-edge tunnel ${homeKey} ${addressOf('server', name)} 2>/dev/null`);
  assert.doesNotMatch(printed, /^PrivateKey/m);
  assert.ok(!printed.includes(at('server', 'cat /etc/lumen-edge/wireguard.key')), 'the key of the VPS is not shown');
  assert.equal(at('server', 'stat -c %a /etc/lumen-edge/wireguard.key /etc/wireguard/lumen-home.conf'), '600\n600');
  execFileSync('docker', ['exec', '-i', `${name}-home`, 'sh', '-c', 'umask 077; cat >/etc/wireguard/lumen-edge.conf'], { input: printed });
  at('home', 'wg-quick up lumen-edge');
  await recovery(10);

  // The same key again: the settings do not change.
  assert.equal(at('server', `lumen-edge tunnel ${homeKey} ${addressOf('server', name)} 2>/dev/null`), printed);
  at('home', 'wg-quick down lumen-edge; wg-quick up lumen-edge');
  await recovery(10);
});

test('the VPS reaches only the site and the door for its log, even when somebody has broken into it', () => {
  at('server', `wg set lumen-home peer ${homeKey} allowed-ips 0.0.0.0/0; ip route add ${lan} dev lumen-home`);
  const closed: [string, number][] = [
    ...[22, 3300, 6443, 10250].map((port) => ['10.8.0.2', port] as [string, number]),
    [addressOf('home', `${name}-lan`), 30080],
    ...[22, 30080].map((port) => [lan, port] as [string, number]),
  ];
  at('server', `ip route add ${addressOf('home', `${name}-lan`)} dev lumen-home`);
  assert.ok(isOpen('10.8.0.2', 30080));
  assert.ok(isOpen('10.8.0.2', 30090));
  for (const [address, port] of closed) {
    assert.ok(!isOpen(address, port), `${address}:${port} is open`);
    // Home accepts packets from the port with the numbers of the VPS, but not the first one.
    assert.ok(!isOpen(address, port, '--local-port 9100 --interface 10.8.0.1'), `${address}:${port} is open from 9100`);
  }
  // Without the rules of the printed settings all of them answer, so the checks above mean something.
  at('home', 'nft delete table inet lumen_tunnel');
  for (const [address, port] of closed) assert.ok(isOpen(address, port), `${address}:${port} should answer`);

  at('home', 'wg-quick down lumen-edge || true; wg-quick up lumen-edge');
  // Computers next to home do not get around the gateway either.
  at('neighbour', `ip route replace 10.8.0.2 via ${addressOf('home', `${name}-lan`)}`);
  assert.equal(at('neighbour', 'curl -s -m 2 http://10.8.0.2:30080/ || true'), '');
});

test('home takes the numbers of the VPS, and nobody else does', () => {
  docker(...['run', '-d', '--name', `${name}-numbers`, '--network', `container:${name}-server`, '--user', '0'],
    ...['-v', `${files}/numbers.conf:/etc/nginx/conf.d/default.conf:ro`, image]);
  const get = (place: string, address: string) =>
    at(place, `curl -s -m 2 --retry 5 --retry-connrefused --retry-delay 1 http://${address}:9100/ || true`);
  assert.equal(get('home', '10.8.0.1'), 'numbers');
  assert.equal(get('home', addressOf('server', name)), '');
});

test('packets fit into a connection with PPPoE', () => {
  at('home', 'ip link set eth0 mtu 1492');
  const ping = (bytes: number) => at('home', `ping -c 1 -W 2 -M do -s ${bytes} 10.8.0.1 2>&1 || true`);
  assert.match(ping(1392), /1 received/);
  assert.match(ping(1393), /mtu=1420|too long/i);
  at('home', 'ip link set eth0 mtu 1500');
});

test('the tunnel comes back after a new address of home and after a restart of the VPS', async (context) => {
  const old = addressOf('home', name);
  docker('network', 'disconnect', name, `${name}-home`);
  docker('network', 'connect', '--ip', old.replace(/\d+$/, '77'), name, `${name}-home`);
  context.diagnostic(`a new address: ${await recovery(40)} s`);
  assert.match(at('server', 'wg show lumen-home endpoints'), /\.77:/);

  // The VPS forgets the session and where home is; only home can begin again.
  at('server', 'wg-quick down lumen-home; wg-quick up lumen-home');
  context.diagnostic(`a restart of the VPS: ${await recovery(160)} s`);
});

test('when home is off, the viewer soon gets a clear page', async () => {
  docker(
    ...['run', '-d', '--name', `${name}-edge`, '--network', `container:${name}-server`, '--cap-drop', 'ALL'],
    ...['-e', 'EDGE_HOSTS=edge.test', '-e', 'HOME_UPSTREAM=10.8.0.2:30080', '-e', `EDGE_KEY=${key}`],
    ...['-e', 'EDGE_GUARD=off', '-e', 'EDGE_SCHEME=http', '-e', 'EDGE_LISTEN=80', '-e', 'EDGE_LISTEN_IPV6=[::]:80'],
    ...['-e', 'EDGE_CACHE_SIZE=10m', '-e', 'NGINX_ENTRYPOINT_LOCAL_RESOLVERS=1', ...mounts, image],
  );
  const get = () =>
    at('server', `curl -s -m 20 --connect-to ::127.0.0.1: -H 'Accept: text/html' -w '\\n%{http_code} %{time_total}' http://edge.test/ || true`);
  for (let i = 0; !get().includes('port 30080'); i++) {
    assert.ok(i < 30, get());
    await sleep(200);
  }
  docker('network', 'disconnect', name, `${name}-home`);
  // The first request takes a connection that was open before, the second one opens its own.
  for (const _ of [1, 2]) {
    const text = get();
    assert.match(text, /Сервер тимчасово недоступний/);
    const [status, seconds] = text.slice(text.lastIndexOf('\n') + 1).split(' ').map(Number);
    assert.equal(status, 503);
    assert.ok((seconds ?? 99) < 11, `${seconds} s`);
  }
});
