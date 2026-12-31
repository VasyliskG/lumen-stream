// "lumen-edge install" in a clean Debian: twice, and then back. Docker and systemd are
// replaced by programs that only write down their arguments; SSH, the firewall and the
// units are checked by the real ones.
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { after, before, test } from 'node:test';
import { docker, folder, key } from './gateway.ts';

const name = `lumen-install-${process.pid}`;
const sh = (script: string) => docker('exec', name, 'bash', '-ec', script);
const install = (env: Record<string, string> = {}) =>
  spawnSync('docker', [
    ...['exec', ...Object.entries(env).flatMap((pair) => ['-e', pair.join('=')])],
    ...[name, '/src/lumen-edge', 'install'],
  ]);

before(() => {
  execFileSync('docker', ['build', '-q', '-t', 'lumen-install-test', '-'], {
    input: `FROM debian:13-slim
      RUN apt-get update -q && apt-get install -yq --no-install-recommends \\
        nftables iproute2 curl unattended-upgrades tzdata openssh-server systemd procps
      RUN for name in docker systemctl sysctl certbot; do \\
        printf '#!/bin/sh\\necho "%s $*" >>/var/log/calls\\n' $name >/usr/local/bin/$name; done
      RUN chmod +x /usr/local/bin/* && useradd -m admin && mkdir -p /run/sshd`,
  });
  docker(
    ...['run', '-d', '--init', '--name', name, '--cap-add', 'NET_ADMIN'],
    ...['-v', `${folder}:/src:ro`, 'lumen-install-test', 'sleep', 'infinity'],
  );
});

after(() => {
  docker('rm', '-f', name);
});

test('nothing changes while nobody could sign in with a key', () => {
  const { status, stderr } = install();
  assert.equal(status, 1);
  assert.match(stderr.toString(), /no user has a key for SSH/);
  assert.equal(sh('ls /etc/ssh/sshd_config.d /opt'), '/etc/ssh/sshd_config.d:\n\n/opt:');
  sh('mkdir /home/admin/.ssh && echo key >/home/admin/.ssh/authorized_keys');
});

test('one command installs everything, the second time changes nothing', () => {
  const env = { EDGE_HOSTS: 'site.example www.site.example', HOME_UPSTREAM: '10.8.0.2:30080', EDGE_KEY: key };
  const first = install(env);
  assert.equal(first.status, 0, first.stderr.toString());
  const state = () =>
    sh(`cat /etc/lumen-edge/edge.conf /etc/ssh/sshd_config.d/00-lumen-edge.conf /etc/systemd/system/lumen-edge*
      find /etc/lumen-edge /opt/lumen-edge /usr/local/sbin | sort; stat -c %a /etc/lumen-edge/edge.conf
      cut -d' ' -f5 /var/lib/lumen-edge/usage`);
  const installed = state();
  assert.match(installed, /^EDGE_HOSTS=site\.example www\.site\.example$/m);
  assert.match(installed, /^EDGE_ACCESS_CODE=[a-z2-9]{12}$/m);
  assert.match(installed, /^600$/m);

  // Settings and the counter of the owner stay.
  sh(`lumen-edge set-usage 7 70 && sed -i s/EDGE_DAY_LIMIT_GB=80/EDGE_DAY_LIMIT_GB=60/ /etc/lumen-edge/edge.conf`);
  assert.equal(install().status, 0);
  assert.equal(state(), installed.replace('LIMIT_GB=80', 'LIMIT_GB=60'));
  assert.match(sh('lumen-edge usage'), /7\.\d of 60 GB[^]*70\.\d of/);

  // A lost counter is noticed: a new installation does not begin from zero.
  sh('rm /var/lib/lumen-edge/usage');
  assert.notEqual(install().status, 0);
  sh('lumen-edge set-usage 7 70');
});

test('SSH, the firewall and the units accept their settings', () => {
  const ssh = sh('sshd -T');
  for (const line of ['permitrootlogin no', 'passwordauthentication no', 'kbdinteractiveauthentication no']) {
    assert.ok(ssh.split('\n').includes(line), line);
  }
  assert.equal(sh('systemd-analyze verify /etc/systemd/system/lumen-edge*.service 2>&1 | grep lumen-edge || true'), '');
  assert.match(sh('nft list chain inet lumen_edge input'), /policy drop/);
  const calls = sh('cat /var/log/calls');
  assert.match(calls, /docker run -d --name lumen-edge .*--network host --cap-drop ALL/);
  assert.ok(!calls.includes(key), 'the key is not in the arguments');
  assert.match(calls, /docker run -d .*-e EDGE_SCHEME=https .*-v \/etc\/lumen-edge\/tls:\/etc\/lumen-edge\/tls:ro/);
  assert.match(calls, /certbot certonly .*--webroot .*-d site\.example -d www\.site\.example/);
  assert.match(calls, /systemctl enable .*lumen-edge-certificate\.timer/);
  assert.match(sh('openssl x509 -in /etc/lumen-edge/tls/site.pem -noout -subject'), /lumen-edge/);
});

test('the tunnel starts again after a new installation', () => {
  const home = sh('wg genkey | wg pubkey');
  sh(`lumen-edge tunnel ${home} 192.0.2.1 && : >/var/log/calls`);
  assert.equal(sh('grep -c ^EDGE_HOME_KEY= /etc/lumen-edge/edge.conf'), '1');
  sh('lumen-edge uninstall && ! ls /etc/wireguard/lumen-home.conf');
  assert.equal(install().status, 0);
  assert.match(sh('cat /etc/wireguard/lumen-home.conf'), new RegExp(`PublicKey = ${home.replace(/[+/]/g, '.')}`));
  assert.match(sh('cat /var/log/calls'), /systemctl restart wg-quick@lumen-home/);
});

test('a wrong setting leaves the old gateway alone', () => {
  sh('cp /etc/lumen-edge/edge.conf /tmp/ && sed -i s/^EDGE_KEY=.*/EDGE_KEY=short/ /etc/lumen-edge/edge.conf && : >/var/log/calls');
  assert.notEqual(spawnSync('docker', ['exec', name, 'lumen-edge', 'apply']).status, 0);
  assert.doesNotMatch(sh('cat /var/log/calls'), /docker/);
  sh('cp /tmp/edge.conf /etc/lumen-edge/');
});

test('the way back removes all but the settings and the counter', () => {
  sh('lumen-edge uninstall');
  assert.equal(
    sh('ls /opt /etc/systemd/system/lumen-edge* /etc/ssh/sshd_config.d /etc/systemd/journald.conf.d 2>/dev/null || true'),
    '/etc/ssh/sshd_config.d:\n\n/etc/systemd/journald.conf.d:\n\n/opt:',
  );
  assert.doesNotMatch(sh('nft list tables'), /lumen_edge/);
  assert.match(sh('ls /etc/lumen-edge /var/lib/lumen-edge'), /edge\.conf[^]*usage/);
  assert.equal(install().status, 0);
});

test('Docker comes together with its client', () => {
  sh('rm /usr/local/bin/docker && sed -i s/^EDGE_HOSTS=.*/EDGE_HOSTS=/ /etc/lumen-edge/edge.conf');
  const { status, stderr } = install();
  assert.equal(status, 0, stderr.toString());
  assert.equal(sh('command -v docker'), '/usr/bin/docker');
});
