// Measures how long content waits for the automatic decision, one at a time on an
// idle stack with the models: node load/moderation.ts ["1 min with speech"]
// With a part of a name it measures only these videos and keeps the other results. The
// storage of the stack is small, so start the stack again before the long ones.
import { readFileSync, writeFileSync } from 'node:fs';
import { setTimeout as sleep } from 'node:timers/promises';
import { compose, makeVideo } from '../stack.ts';
import { percentile, Person, publishedVideos } from './site.ts';

const comments = 100;
const commentsMeanwhile = 30;
/** In the videos with speech somebody talks all the time, the worst case. Their picture
 * is small, so that the storage and the memory of one computer are enough. */
const films = [
  { name: 'video of 1 min', size: '1280x720', seconds: 60, speech: false, times: 20 },
  { name: 'video of 1 min with speech', size: '640x360', seconds: 60, speech: true, times: 10 },
  { name: 'video of 10 min with speech', size: '640x360', seconds: 600, speech: true, times: 3 },
];
const commentsPerPerson = 15; // the limit is 20 in ten minutes
const texts = [
  'Дуже гарне відео, дякую автору',
  'Чекаю на продовження, особливо про другу частину маршруту',
  'Звук трохи тихий, але картинка чудова',
  'Не згоден з автором: наприкінці є помилка в розрахунках',
  'Скільки часу зайняла зйомка і яка у вас камера?',
];

/** The last published video, for comments that come during the next check. */
let published = '';

type Row = { kind: string; stage: string; ms: number };

/** The times come from the database, so polling does not add to them. */
function query(sql: string): string[][] {
  return compose(
    'exec',
    '-T',
    'postgres',
    'psql',
    '-U',
    'lumen',
    '-d',
    'lumen',
    '-AtF',
    ',',
    '-c',
    sql,
  )
    .toString()
    .trim()
    .split('\n')
    .map((line) => line.split(','));
}

// Events wait for the relay, which looks once a second. Content sent right after the
// previous decision would always hit the same moment of that second.
const randomMoment = () => sleep(Math.random() * 1000);

async function until(done: () => Promise<boolean>) {
  while (!(await done())) await sleep(100);
}

async function measureComments(videoId: string, kind: string, times: number): Promise<Row[]> {
  const ids: string[] = [];
  let person = await Person.signUp('Глядач');
  for (let i = 0; i < times; i++) {
    if (i > 0 && i % commentsPerPerson === 0) person = await Person.signUp('Глядач');
    await randomMoment();
    const answer = await person.send('POST', `/videos/${videoId}/comments`, {
      body: texts[i % texts.length],
    });
    const { id } = (await answer.json()) as { id: string };
    ids.push(id);
    await until(async () => {
      const list = await person.get<{ items: { id: string; status: string }[] }>(
        `/videos/${videoId}/comments`,
      );
      return list.items.find((c) => c.id === id)?.status !== 'moderation';
    });
  }
  return query(
    `SELECT extract(epoch FROM k.decided_at - c.created_at) * 1000, k.status
     FROM content_checks k JOIN comments c ON c.id = k.comment_id
     WHERE c.id IN (${ids.map((id) => `'${id}'`).join()}) AND k.decided_at IS NOT NULL`,
  ).map(([ms]) => ({ kind, stage: 'from sending to the decision', ms: Number(ms) }));
}

/** `meanwhile` runs when the last video waits for its check. */
async function measureVideos(
  { name, size, seconds, speech, times }: (typeof films)[number],
  meanwhile?: () => Promise<Row[]>,
) {
  const author = await Person.signUp('Автор');
  await author.send('POST', '/channels', {
    handle: `t-${crypto.randomUUID().slice(0, 8)}`,
    title: 'Вимірювання',
    description: '',
  });
  const file = makeVideo(seconds, size, speech);
  const rows: Row[] = [];
  for (let i = 0; i < times; i++) {
    const created = await author.send('POST', '/studio/videos', {
      title: `Прогулянка лісом, частина ${i + 1}`,
      description: 'Осінній ліс біля річки.',
      categoryId: 1,
      tags: ['ліс'],
    });
    const { id } = (await created.json()) as { id: string };
    const upload = await author.send('POST', `/studio/videos/${id}/upload`, {
      contentType: 'video/mp4',
      sizeBytes: file.length,
    });
    const { url } = (await upload.json()) as { url: string };
    const sent = await fetch(url, {
      method: 'PUT',
      body: new Uint8Array(file),
      headers: { 'Content-Type': 'video/mp4' },
    });
    if (!sent.ok) throw new Error(`upload: ${sent.status}`);
    await randomMoment();
    await author.send('POST', `/studio/videos/${id}/upload/complete`);
    const start = Date.now();
    let others: Promise<Row[]> | undefined;
    await until(async () => {
      const { status } = await author.get<{ status: string }>(`/studio/videos/${id}`);
      if (status === 'failed') throw new Error('the conversion failed');
      if (status === 'moderation' && i === times - 1) others ??= meanwhile?.();
      return !['uploaded', 'processing', 'moderation'].includes(status);
    });
    const total = Date.now() - start;
    if (others) rows.push(...(await others));
    published = id;
    const [check] = query(
      `SELECT extract(epoch FROM decided_at - created_at) * 1000 FROM content_checks
       WHERE video_id = '${id}' AND decided_at IS NOT NULL`,
    );
    rows.push({ kind: name, stage: 'from the uploaded file to the decision', ms: total });
    rows.push({ kind: name, stage: 'only the check', ms: Number(check?.[0]) });
  }
  return rows;
}

const rows: Row[] = [];
const only = process.argv[2];
if (!only) {
  const [video] = await publishedVideos();
  if (!video) throw new Error('no videos');
  rows.push(...(await measureComments(video.id, 'comment', comments)));
}
// The first frames make an empty storage grow, and that can take a minute.
await measureVideos({ name: 'warm-up', size: '640x360', seconds: 2, speech: false, times: 1 });
for (const film of films.filter(({ name }) => !only || name.endsWith(only))) {
  const kind = `comment during the check of a ${film.name}`;
  rows.push(
    ...(await measureVideos(
      film,
      film.seconds > 60 ? () => measureComments(published, kind, commentsMeanwhile) : undefined,
    )),
  );
}
const file = new URL('results/moderation.csv', import.meta.url);
const measured = new Set(rows.map((row) => row.kind));
const old = readFileSync(file, 'utf8').trim().split('\n').slice(1);
const lines = [
  ...old.filter((line) => only && !measured.has(line.split(',')[0] ?? '')),
  ...rows.map(({ kind, stage, ms }) => `${kind},${stage},${ms.toFixed(0)}`),
];
writeFileSync(file, `kind,stage,ms\n${lines.join('\n')}\n`);
for (const [name, group] of Map.groupBy(rows, (r) => `${r.kind}, ${r.stage}`)) {
  const times = group.map((r) => r.ms);
  if (times.some((ms) => !(ms > 0))) throw new Error(`${name}: a decision is missing`);
  console.log(
    `| ${name} | ${times.length} | ${[0.5, 0.95, 1].map((p) => percentile(times, p).toFixed(0)).join(' | ')} |`,
  );
}
