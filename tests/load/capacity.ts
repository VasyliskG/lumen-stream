// Finds how many requests the platform serves: more and more clients repeat one
// action until the number of answers stops growing. Also shows whose processor
// time is spent. The servers are measured without nginx, and nginx separately,
// at a steady rate. node load/capacity.ts [action | proxy ...]
import { execFile, execFileSync } from 'node:child_process';
import { appendFileSync, chmodSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { cpus, tmpdir } from 'node:os';
import { join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import { promisify } from 'node:util';
import { compose } from '../stack.ts';
import { inParallel, Person, publishedVideos, site } from './site.ts';

const image = 'grafana/k6:2.4.0';
const steps = [1, 4, 16, 64, 256];
const seconds = 10;
const proxyRates = [400, 550, 1000, 2000, 4000, 6000, 8000];
// A closed connection keeps its port for a minute. The test is long enough to use up
// all ports if every request takes a new one.
const ports = 28_232;
const proxySeconds = (rate: number) => Math.min(90, Math.max(30, Math.ceil((2 * ports) / rate)));
// An own limit of events for every viewer is 60 a minute, and the load needs more.
const viewers = 4000;
// These have votes, so their feed is personal.
const fans = 1000;
const likes = 3;
const all = [
  'catalog',
  'search',
  'feed-guest',
  'feed-viewer',
  'video-page',
  'segment',
  'watch-event',
];

const run = promisify(execFile);
const containers = ['web', 'api', 'postgres', 'redis', 's3'];
const id = new Map(containers.map((name) => [name, compose('ps', '-q', name).toString().trim()]));
const project = 'lumen-tests';

async function prepare(folder: string) {
  const videos = (await publishedVideos()).map((v) => v.id);
  const sessions = await inParallel(viewers, 8, async (n) => {
    const person = await Person.signUp('Глядач');
    for (let i = 0; n < fans && i < likes; i++)
      await person.send('PUT', `/videos/${videos[(n * 7 + i * 5) % videos.length]}/like`);
    return person.cookie;
  });
  const guest = new Person();
  const lists = await inParallel(videos.length, 4, async (i) => {
    const path = `/videos/${videos[i]}/hls`;
    const master = await (await guest.send('GET', `${path}/master.m3u8`)).text();
    const names = master.split('\n').filter((line) => line.endsWith('.m3u8'));
    return Promise.all(
      names.map(async (name) => (await guest.send('GET', `${path}/${name}`)).text()),
    );
  });
  const segments = lists
    .flat()
    .flatMap((text) => text.split('\n').filter((line) => line.startsWith(site)));
  if (!segments.length) throw new Error('no segments');
  const titles = (await publishedVideos()).flatMap((v) =>
    v.title.split(/\P{L}+/u).filter((word) => word.length > 3),
  );
  writeFileSync(
    join(folder, 'data.json'),
    JSON.stringify({
      fans,
      run: crypto.randomUUID().slice(0, 23),
      videos,
      sessions,
      segments,
      words: titles,
    }),
  );
}

/** Processor use of the containers in percent of one core, from docker stats. */
async function usage(): Promise<Map<string, number>> {
  const names = [...id.values(), 'lumen-tests-k6'];
  const { stdout } = await run('docker', [
    'stats',
    '--no-stream',
    '--format',
    '{{.Name}} {{.CPUPerc}}',
    ...names,
  ]);
  return new Map(
    stdout
      .trim()
      .split('\n')
      .map((line) => {
        const [name = '', percent = ''] = line.split(' ');
        return [name.replace(`${project}-`, '').replace(/-1$/, ''), Number.parseFloat(percent)];
      }),
  );
}

type Result = Record<'perSecond' | 'p50' | 'p95' | 'failed', number>;

/** The address of a service in the network of the stack. */
function address(service: string, port: number): string {
  const format = `{{(index .NetworkSettings.Networks "${project}_site").IPAddress}}`;
  const ip = execFileSync('docker', ['inspect', id.get(service) ?? '', '--format', format]);
  return `${ip.toString().trim()}:${port}`;
}

async function k6(folder: string, env: Record<string, string | number>): Promise<Result> {
  const { stdout } = await run('docker', [
    ...['run', '--rm', '--name', 'lumen-tests-k6', '--network', `${project}_site`],
    ...['-v', `${import.meta.dirname}/k6.js:/k6.js:ro`, '-v', `${folder}:/data:ro`],
    ...Object.entries(env).flatMap(([name, value]) => ['-e', `${name}=${value}`]),
    ...[image, 'run', '--quiet', '--no-usage-report', '/k6.js'],
  ]);
  return JSON.parse(stdout) as Result;
}

const numbers = (r: Result) =>
  [r.perSecond.toFixed(1), r.p50.toFixed(1), r.p95.toFixed(1), r.failed.toFixed(4)].join();

/** Writes a line to the file and to the screen. */
function log(file: URL, line: string) {
  appendFileSync(file, `${line}\n`);
  console.log(line);
}

/** What the servers behind nginx can do. */
async function measureServers(folder: string, wanted: string[]) {
  const file = new URL('results/capacity.csv', import.meta.url);
  const order = [...containers, 'k6'];
  const cpu = order.map((name) => `cpu_${name}`).join();
  writeFileSync(file, `action,clients,per_second,p50_ms,p95_ms,failed,${cpu},machine_busy\n`);
  for (const action of wanted) {
    const TARGET = action === 'segment' ? address('s3', 8333) : address('api', 8080);
    for (const clients of steps) {
      const env = { ACTION: action, CLIENTS: clients, DURATION: `${seconds}s`, TARGET };
      const load = k6(folder, env);
      // In the middle of the step, when all clients work.
      await sleep((seconds * 1000) / 2);
      const before = processor();
      const used = await usage();
      const after = processor();
      const machine = (100 * (after.busy - before.busy)) / (after.all - before.all);
      const share = order.map((name) => (used.get(name) ?? NaN).toFixed(0)).join();
      log(file, `${action},${clients},${numbers(await load)},${share},${machine.toFixed(0)}`);
    }
  }
}

/** Connections that nginx has closed keep their ports for a minute. */
async function freePorts() {
  const waiting = () =>
    Number(
      / tw (\d+)/.exec(compose('exec', '-T', 'web', 'cat', '/proc/net/sockstat').toString())?.[1],
    );
  while (waiting() > 100) await sleep(1000);
}

/** What nginx lets through: the same simple request at a steady rate. */
async function measureProxy(folder: string) {
  const file = new URL('results/proxy.csv', import.meta.url);
  writeFileSync(file, 'rate,per_second,p50_ms,p95_ms,failed\n');
  for (const rate of proxyRates) {
    await freePorts();
    const env = { ACTION: 'catalog', RATE: rate, DURATION: `${proxySeconds(rate)}s`, THROUGH_WEB: 1 };
    log(file, `${rate},${numbers(await k6(folder, { ...env, TARGET: address('web', 8080) }))}`);
  }
}

/** Busy and all time of the processor since the start of the machine. */
function processor() {
  const times = cpus().map((core) => core.times);
  const all = times.reduce((sum, t) => sum + t.user + t.nice + t.sys + t.irq + t.idle, 0);
  return { all, busy: all - times.reduce((sum, t) => sum + t.idle, 0) };
}

const wanted = process.argv.slice(2);
const folder = mkdtempSync(join(tmpdir(), 'lumen-load-'));
chmodSync(folder, 0o755); // k6 works as another user
try {
  await prepare(folder);
  const actions = wanted.length ? wanted.filter((name) => name !== 'proxy') : all;
  if (actions.length) await measureServers(folder, actions);
  if (!wanted.length || wanted.includes('proxy')) await measureProxy(folder);
} finally {
  rmSync(folder, { recursive: true });
}
