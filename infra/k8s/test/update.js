// A steady load during an update: pages, reading from the database and POST, which
// nginx never sends twice.
import http from 'k6/http';
import { Counter } from 'k6/metrics';

const site = 'http://localhost:30080';
const failed = new Counter('failed_requests');

export const options = {
  scenarios: {
    load: {
      executor: 'constant-arrival-rate',
      rate: 50,
      duration: __ENV.DURATION,
      preAllocatedVUs: 50,
      maxVUs: 200,
    },
  },
  summaryTrendStats: ['med', 'p(95)', 'max'],
};

const part = () => Math.floor(Math.random() * 256);

export default function () {
  // Another address for every request, so the limits do not interfere.
  const params = { headers: { 'X-Forwarded-For': `10.${part()}.${part()}.${part()}` }, timeout: '10s' };
  const kind = Math.random();
  let answer;
  let expected = 200;
  if (kind < 0.3) answer = http.get(`${site}/`, params);
  else if (kind < 0.9) answer = http.get(`${site}/api/v1/videos`, params);
  else {
    params.headers['Content-Type'] = 'application/json';
    expected = 401;
    answer = http.post(
      `${site}/api/v1/auth/login`,
      '{"email":"nobody@example.com","password":"wrong password"}',
      params,
    );
  }
  if (answer.status !== expected) {
    failed.add(1);
    console.error(`${answer.request.method} ${answer.url}: ${answer.status} ${answer.error}`);
  }
}

export function handleSummary({ metrics }) {
  const time = metrics.http_req_duration.values;
  const errors = metrics.failed_requests ? metrics.failed_requests.values.count : 0;
  return {
    stdout:
      `${metrics.http_reqs.values.count} requests, ${errors} failed, ` +
      `median ${time.med.toFixed(0)} ms, 95 % ${time['p(95)'].toFixed(0)} ms, longest ${time.max.toFixed(0)} ms\n`,
  };
}
