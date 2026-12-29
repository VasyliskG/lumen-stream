// One step of edge.ts: viewers watch videos at the usual speed with one segment in reserve.
import http from 'k6/http';
import { sleep } from 'k6';
import { SharedArray } from 'k6/data';
import exec from 'k6/execution';
import { Counter } from 'k6/metrics';

const videos = new SharedArray('videos', () => JSON.parse(open('/data/videos.json')));
const viewers = Number(__ENV.VIEWERS);
const seconds = Number(__ENV.SECONDS);
const segmentSeconds = 4;
const stalled = new Counter('stalled_viewers');
const waited = new Counter('stalled_seconds');
const failed = new Counter('failed_requests');

export const options = {
  scenarios: {
    watch: { executor: 'per-vu-iterations', vus: viewers, iterations: 1, maxDuration: '5m' },
  },
  // Links are signed for the address of the site.
  hosts: { 'localhost:3100': __ENV.TARGET },
  discardResponseBodies: true,
};

const now = () => Date.now() / 1000;

export default function () {
  const segments = videos[(exec.vu.idInTest - 1) % Number(__ENV.VIDEOS)];
  const load = (i) => {
    if (http.get(segments[i % segments.length]).status !== 200) failed.add(1);
  };
  // People do not press the button at the same moment.
  sleep(Math.random() * segmentSeconds);
  const end = now() + seconds;
  load(0);
  let playsUntil = now() + segmentSeconds;
  let lost = 0;
  for (let i = 1; now() < end; i++) {
    load(i);
    const late = now() - playsUntil;
    if (late > 0) {
      lost += late;
      playsUntil += late;
    }
    // The next one is asked for when this one begins to play.
    sleep(Math.max(0, playsUntil - now()));
    playsUntil += segmentSeconds;
  }
  if (lost > 0) stalled.add(1);
  waited.add(lost);
}

export function handleSummary({ metrics }) {
  const total = (name) => metrics[name]?.values.count ?? 0;
  return {
    stdout: JSON.stringify({
      stalledViewers: total('stalled_viewers'),
      stalledSeconds: total('stalled_seconds'),
      failed: total('failed_requests'),
      bytes: total('data_received'),
    }),
  };
}
