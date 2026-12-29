// Fills the stack of the tests through the API: an author with ordinary and short videos and
// a viewer.
import { compose } from '../../tests/stack.ts';

const api = `${process.env.SITE ?? 'http://localhost:3100'}/api/v1`;
const password = 'only for the test stack';

async function call<T>(method: string, path: string, body?: unknown, token?: string): Promise<T> {
  const response = await fetch(api + path, {
    method,
    headers: {
      'Content-Type': 'application/json',
      ...(token && { Authorization: `Bearer ${token}` }),
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const text = await response.text();
  if (!response.ok) throw new Error(`${method} ${path}: ${response.status} ${text}`);
  return (text ? JSON.parse(text) : undefined) as T;
}

async function signUp(email: string, displayName: string) {
  await call('POST', '/auth/register', { email, password, displayName });
  const body = { email, password, deviceName: 'seed' };
  return (await call<{ token: string }>('POST', '/auth/token', body)).token;
}

/** FFmpeg of the worker draws the video, so the tests need no files. */
const draw = (source: string, seconds = 60) =>
  compose(
    ...['exec', '-T', 'worker', 'ffmpeg', '-v', 'error', '-f', 'lavfi', '-i', source],
    // The whole file goes through the memory, so it has to stay small.
    ...['-t', String(seconds), '-c:v', 'libx264', '-preset', 'veryfast', '-pix_fmt', 'yuv420p'],
    ...['-b:v', '500k', '-maxrate', '700k', '-bufsize', '1400k'],
    ...['-f', 'mp4', '-movflags', '+frag_keyframe+empty_moov', 'pipe:1'],
  );

async function publish(token: string, title: string, file: Buffer) {
  const { id } = await call<{ id: string }>(
    'POST',
    '/studio/videos',
    { title, description: 'Відео для перевірки застосунку.', categoryId: 1, tags: ['тест'] },
    token,
  );
  const { url } = await call<{ url: string }>(
    'POST',
    `/studio/videos/${id}/upload`,
    { contentType: 'video/mp4', sizeBytes: file.length },
    token,
  );
  const saved = await fetch(url, {
    method: 'PUT',
    headers: { 'Content-Type': 'video/mp4' },
    body: new Uint8Array(file),
  });
  if (!saved.ok) throw new Error(`Upload of ${title}: ${saved.status}`);
  await call('POST', `/studio/videos/${id}/upload/complete`, undefined, token);
  for (let attempt = 0; attempt < 90; attempt++) {
    const { status } = await call<{ status: string }>(
      'GET',
      `/studio/videos/${id}`,
      undefined,
      token,
    );
    if (status === 'published') return;
    if (status === 'failed' || status === 'rejected') throw new Error(`${title}: ${status}`);
    await new Promise((resolve) => setTimeout(resolve, 2000));
  }
  throw new Error(`${title} is not published`);
}

const size = 'size=1280x720:rate=25';
// Before the requests: Node waits for FFmpeg, and meanwhile the server closes connections.
const videos = [
  ['Aurora: північне сяйво', draw(`gradients=${size}:speed=0.02:c0=0x0b3d2e:c1=0x39d98a`)],
  ['Глибина фрактала', draw(`mandelbrot=${size}`)],
  ['Кольорові смуги', draw(`testsrc2=${size}`)],
] as const;
// The viewer goes on through several of them, and the later flows need one more.
const colours = [
  '0xffffff',
  '0x8c2f39',
  '0x1f6f8b',
  '0xf2f2f2',
  '0x3d5a40',
  '0x5c4d7d',
  '0x2b2d42',
  '0xb56576',
];
const shorts = colours.map(
  (colour, index) =>
    [
      `Коротке ${index + 1}: колір`,
      draw(`gradients=size=360x640:rate=25:speed=0.05:c0=${colour}:c1=0xffd97a`, 15),
    ] as const,
);

const author = await signUp('mobile-author@example.com', 'Олена');
await call(
  'POST',
  '/channels',
  { handle: 'mobile-tests', title: 'Небо зблизька', description: '' },
  author,
);
// First, so the newest videos of the catalog are the ordinary ones.
await Promise.all(shorts.map(([title, file]) => publish(author, title, file)));
await Promise.all(videos.map(([title, file]) => publish(author, title, file)));
await signUp('mobile-viewer@example.com', 'Іван');
