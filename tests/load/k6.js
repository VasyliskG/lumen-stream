// One step of capacity.ts: a fixed number of clients repeat one action without pauses.
import http from 'k6/http';
import { check } from 'k6';
import { SharedArray } from 'k6/data';
import exec from 'k6/execution';
import { Rate, Trend } from 'k6/metrics';

const [data] = new SharedArray('data', () => [JSON.parse(open('/data/data.json'))]);
const fans = data.sessions.slice(0, data.fans);
const api = 'http://localhost:3100/api/v1';
const time = new Trend('action', true);
const failed = new Rate('action_failed');

const load = __ENV.RATE
  ? {
      executor: 'constant-arrival-rate',
      rate: Number(__ENV.RATE),
      preAllocatedVUs: 50,
      maxVUs: 200,
    }
  : { executor: 'constant-vus', vus: Number(__ENV.CLIENTS) };

export const options = {
  scenarios: { load: { ...load, duration: __ENV.DURATION } },
  // Links to the storage are signed for the address of the site.
  hosts: { 'localhost:3100': __ENV.TARGET },
  summaryTrendStats: ['med', 'p(95)', 'max'],
};

const any = (list) => list[Math.floor(Math.random() * list.length)];
const part = () => Math.floor(Math.random() * 256);
/** Every request comes from another address, so the limits stay on and do not interfere. */
const guest = () => {
  const address = `10.${part()}.${part()}.${part()}`;
  // Without nginx its entry is missing, so it is written here.
  return { headers: { 'X-Forwarded-For': __ENV.THROUGH_WEB ? address : `${address}, 10.0.0.1` } };
};

function viewer(sessions) {
  const params = guest();
  params.headers.Cookie = any(sessions);
  return params;
}

let events = 0;
const actions = {
  catalog: () => [http.get(`${api}/videos`, guest())],
  search: () => [http.get(`${api}/videos?q=${encodeURIComponent(any(data.words))}`, guest())],
  'feed-guest': () => [http.get(`${api}/feed`, guest())],
  'feed-viewer': () => [http.get(`${api}/feed`, viewer(fans))],
  // What the page asks for before the player starts.
  'video-page': () => {
    const params = viewer(data.sessions);
    const video = `${api}/videos/${any(data.videos)}`;
    return http.batch(
      ['', '/similar', '/comments', '/hls/master.m3u8'].map((path) => [
        'GET',
        video + path,
        null,
        params,
      ]),
    );
  },
  segment: () => [http.get(any(data.segments), { responseType: 'none' })],
  'watch-event': () => {
    const params = viewer(data.sessions);
    params.headers['Content-Type'] = 'application/json';
    // Unique for every event: a repeated one would be ignored.
    const n = (exec.vu.idInTest * 1e7 + events++).toString(16).padStart(12, '0');
    const body = { viewId: `${data.run}-${n}`, kind: 'progress', positionMs: 5000 };
    return [
      http.post(`${api}/videos/${any(data.videos)}/watch-events`, JSON.stringify(body), params),
    ];
  },
};

export default function () {
  const answers = actions[__ENV.ACTION]();
  // Requests of one page go at the same time, so the slowest one counts.
  time.add(Math.max(...answers.map((r) => r.timings.duration)));
  failed.add(!check(answers, { ok: (all) => all.every((r) => r.status >= 200 && r.status < 300) }));
}

export function handleSummary({ metrics }) {
  return {
    stdout: JSON.stringify({
      perSecond: metrics.iterations.values.rate,
      p50: metrics.action.values.med,
      p95: metrics.action.values['p(95)'],
      failed: metrics.action_failed.values.rate,
    }),
  };
}
