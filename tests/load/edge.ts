// How many viewers of 720p the connection of the home server holds, without the gateway
// and with it. The way from home is limited to 100 Mbit/s with a delay of 20 ms.
//   EDGE=1 tests/scripts/stack.sh up && cd tests && EDGE=1 node load/edge.ts
import { execFileSync } from 'node:child_process';
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import { compose } from '../stack.ts';
import { Person, site } from './site.ts';

const network = 'lumen-tests_edge';
const videoSeconds = 40;
// Every video is watched for longer than it lasts. A connection that is overloaded by a
// tenth is late by a whole segment after 40 seconds, so a shorter step would miss it.
const seconds = 60;
const steps = [
  { way: 'without the gateway', service: 'web', videos: 20, viewers: [26, 29, 32, 35] },
  { way: 'gateway, one video', service: 'edge', videos: 1, viewers: [300, 1000] },
  { way: 'gateway, 20 videos', service: 'edge', videos: 20, viewers: [300, 1000] },
];

if (!process.env.EDGE) throw new Error('run it with EDGE=1');

const docker = (...args: string[]) =>
  execFileSync('docker', args, { stdio: ['ignore', 'pipe', 'inherit'] }).toString().trim();
const idOf = (service: string) => compose('ps', '-q', service).toString().trim();
const addressOf = (service: string) =>
  docker('inspect', idOf(service), '-f', `{{(index .NetworkSettings.Networks "${network}").IPAddress}}`);

/** A picture with noise needs all the bitrate that the conversion allows. */
function heavyVideo(): Buffer {
  const picture = `testsrc2=size=1280x720:rate=25:duration=${videoSeconds},noise=alls=30:allf=t`;
  const sound = `sine=duration=${videoSeconds}`;
  return compose(
    ...['exec', '-T', 'worker', 'ffmpeg', '-v', 'error', '-f', 'lavfi', '-i', picture],
    ...['-f', 'lavfi', '-i', sound, '-b:v', '4M', '-maxrate', '4M', '-bufsize', '8M'],
    ...['-f', 'mp4', '-movflags', '+frag_keyframe+empty_moov', 'pipe:1'],
  );
}

async function publish(count: number): Promise<string[]> {
  const file = new Uint8Array(heavyVideo());
  const author = await Person.signUp('Автор');
  await author.send('POST', '/channels', {
    handle: `t-${crypto.randomUUID().slice(0, 8)}`,
    title: 'Вимірювання',
    description: '',
  });
  const ids: string[] = [];
  for (let i = 0; i < count; i++) {
    const created = await author.send('POST', '/studio/videos', {
      title: `Річка, частина ${i + 1}`,
      description: '',
      categoryId: 1,
      tags: [],
    });
    const { id } = (await created.json()) as { id: string };
    const target = await author.send('POST', `/studio/videos/${id}/upload`, {
      contentType: 'video/mp4',
      sizeBytes: file.length,
    });
    const { url } = (await target.json()) as { url: string };
    const sent = await fetch(url, {
      method: 'PUT',
      body: file,
      headers: { 'Content-Type': 'video/mp4' },
    });
    if (!sent.ok) throw new Error(`upload: ${sent.status}`);
    await author.send('POST', `/studio/videos/${id}/upload/complete`);
    ids.push(id);
  }
  for (const id of ids) {
    for (;;) {
      const { status } = await author.get<{ status: string }>(`/studio/videos/${id}`);
      if (status === 'published') break;
      if (['failed', 'rejected', 'review'].includes(status)) throw new Error(`video: ${status}`);
      await sleep(500);
    }
  }
  return ids;
}

/** Limits what the web server sends to the gateway and returns the counter of its bytes. */
function limitHome(): () => number {
  const web = idOf('web');
  const address = addressOf('web');
  const device = docker(
    ...['run', '--rm', '--network', `container:${web}`, '--cap-add', 'NET_ADMIN', 'alpine:3.23', 'sh', '-c'],
    `apk add -q iproute2-minimal iproute2-tc >&2 && dev=$(ip -o addr | awk '/${address}\\//{print $2}') &&
     tc qdisc replace dev $dev root netem delay 20ms rate 100mbit limit 2000 && echo $dev`,
  );
  return () => Number(docker('exec', web, 'cat', `/sys/class/net/${device}/statistics/tx_bytes`));
}

/** An empty cache, as for a video that nobody has watched yet. */
async function emptyCache() {
  compose('exec', '-T', 'edge', 'sh', '-c', 'rm -rf /var/cache/nginx/media/*');
  compose('restart', 'edge');
  while (!(await fetch(site).catch(() => undefined))?.ok) await sleep(200);
}

type Result = Record<'stalledViewers' | 'stalledSeconds' | 'failed' | 'bytes', number>;

const folder = mkdtempSync(join(tmpdir(), 'lumen-edge-'));
chmodSync(folder, 0o755); // k6 works as another user
try {
  const guest = new Person();
  const ids = await publish(Math.max(...steps.map((step) => step.videos)));
  const lists = await Promise.all(
    ids.map(async (id) => (await guest.send('GET', `/videos/${id}/hls/720.m3u8`)).text()),
  );
  const links = lists.map((text) => text.split('\n').filter((line) => line.startsWith(site)));
  writeFileSync(join(folder, 'videos.json'), JSON.stringify(links));
  const sizes = await Promise.all(
    (links[0] ?? []).map(async (link) => (await (await fetch(link)).arrayBuffer()).byteLength),
  );
  const bytes = sizes.reduce((sum, size) => sum + size, 0);
  console.log(`720p: ${((bytes * 8) / videoSeconds / 1e6).toFixed(2)} Mbit/s, ${sizes.length} segments`);

  const sentFromHome = limitHome();
  const lines = ['way,videos,viewers,stalled_viewers,stalled_seconds,failed,viewers_mb,home_mb'];
  for (const { way, service, videos, viewers } of steps) {
    for (const count of viewers) {
      await emptyCache();
      const before = sentFromHome();
      const result = JSON.parse(
        docker(
          ...['run', '--rm', '--network', network, '--ulimit', 'nofile=65536:65536'],
          ...['-v', `${import.meta.dirname}/edge.k6.js:/edge.js:ro`, '-v', `${folder}:/data:ro`],
          ...['-e', `TARGET=${addressOf(service)}:8080`, '-e', `VIEWERS=${count}`],
          ...['-e', `VIDEOS=${videos}`, '-e', `SECONDS=${seconds}`],
          ...['grafana/k6:2.4.0', 'run', '--quiet', '--no-usage-report', '/edge.js'],
        ),
      ) as Result;
      const home = (sentFromHome() - before) / 1e6;
      const line = [
        ...[way.replace(',', ''), videos, count, result.stalledViewers, result.stalledSeconds.toFixed(1)],
        ...[result.failed, (result.bytes / 1e6).toFixed(0), home.toFixed(0)],
      ].join();
      console.log(line);
      lines.push(line);
    }
  }
  writeFileSync(new URL('results/edge.csv', import.meta.url), `${lines.join('\n')}\n`);
} finally {
  rmSync(folder, { recursive: true });
}
