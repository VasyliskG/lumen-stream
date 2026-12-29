// The decisions of the gateway: signed links (backend/internal/storage/link.go), the closed
// mode, limits of traffic and blocked addresses. How it all works: docs/edge.md.
import crypto from 'crypto';
import fs from 'fs';
import querystring from 'querystring';

const key = process.env.EDGE_KEY;
const code = process.env.EDGE_ACCESS_CODE || '';
// Only the local stack turns the protection off. A forgotten variable leaves it on.
const isGuarded = process.env.EDGE_GUARD !== 'off';
// The command lumen-edge writes here, the gateway only reads.
const gate = '/var/lib/lumen-edge/gate';

const cookieName = 'edge-access';
const cookieSeconds = 30 * 24 * 3600;
const minCode = 8;
const maxWrongCodes = 10;
// Refused requests in ten minutes that block an address for an hour, see js_shared_dict_zone.
const windowSeconds = 600;
const maxStrikes = 300;
const strikesOfScanner = 30;
// A permission for videos lives for less than a minute. A longer one is a mistake of the clock.
const maxPermission = 120;

const now = () => Math.floor(Date.now() / 1000);

/** The time of the comparison does not tell how many characters are right. */
function isEqual(a, b) {
  if (a.length !== b.length) return false;
  let difference = 0;
  for (let i = 0; i < a.length; i++) difference |= a.charCodeAt(i) ^ b.charCodeAt(i);
  return difference === 0;
}

/** Seconds until the end of the link, 0 for a wrong or an old one. */
function secondsLeft(r) {
  const expires = r.args['edge-expires'];
  const signature = r.args['edge-signature'];
  // A repeated parameter comes as an array.
  if (!key || typeof expires !== 'string' || typeof signature !== 'string') return 0;
  if (!/^[0-9]{1,12}$/.test(expires)) return 0;
  const right = crypto.createHmac('sha256', key).update(`${r.uri}\n${expires}`).digest('base64url');
  if (!isEqual(signature, right)) return 0;
  return Math.max(0, Number(expires) - now());
}

function access(r) {
  return secondsLeft(r) > 0 ? 'yes' : '';
}

/**
 * Only the storage can check the signature of an upload. A request that cannot be right is
 * refused here, before its body goes home.
 */
function upload(r) {
  const args = r.args;
  const names = ['X-Amz-Algorithm', 'X-Amz-Credential', 'X-Amz-SignedHeaders'];
  if (!names.every((name) => typeof args[name] === 'string' && args[name] !== '')) return '';
  if (!/^[0-9a-f]{64}$/.test(args['X-Amz-Signature'])) return '';
  if (!/^[0-9]{1,6}$/.test(args['X-Amz-Expires'])) return '';
  const date = /^(\d{4})(\d\d)(\d\d)T(\d\d)(\d\d)(\d\d)Z$/.exec(args['X-Amz-Date']);
  if (!date || !r.headersIn['Content-Length']) return '';
  const start = Date.UTC(date[1], date[2] - 1, date[3], date[4], date[5], date[6]) / 1000;
  return start + Number(args['X-Amz-Expires']) > now() ? 'yes' : '';
}

/** The headers of a file in the cache are from its first link, so the time is counted again. */
function cacheControl(r) {
  if (r.method === 'PUT' || (r.status !== 200 && r.status !== 206 && r.status !== 304)) return 'no-store';
  const scope = r.uri.endsWith('.jpg') ? 'public' : 'private';
  return `${scope}, max-age=${secondsLeft(r)}, immutable`;
}

/** One viewer for the limits: an IPv4 address or a /64 of IPv6, which one person gets whole. */
function network(address) {
  const mapped = /^::ffff:([0-9.]+)$/i.exec(address);
  if (mapped) return mapped[1];
  if (address.indexOf(':') < 0) return address;
  const halves = address.split('::');
  const left = halves[0] ? halves[0].split(':') : [];
  if (halves.length > 1) {
    const right = halves[1] ? halves[1].split(':') : [];
    while (left.length + right.length < 8) left.push('0');
    right.forEach((part) => left.push(part));
  }
  return `${left.slice(0, 4).map((part) => parseInt(part, 16).toString(16)).join(':')}::/64`;
}

const viewer = (r) => network(r.remoteAddress);

// nginx does not count requests with an empty key, so every kind has its own limit.
const kindOf = (uri) => {
  if (uri.startsWith('/media/')) return uri.endsWith('.jpg') ? 'picture' : 'segment';
  if (uri.startsWith('/api/')) return uri.startsWith('/api/v1/auth/') ? 'login' : 'api';
  return 'page';
};
const keyOf = (r, kind) => (isGuarded && kindOf(r.uri) === kind ? viewer(r) : '');
const keyAll = (r) => (isGuarded ? viewer(r) : '');
const keyPage = (r) => keyOf(r, 'page');
const keyApi = (r) => keyOf(r, 'api');
const keyLogin = (r) => keyOf(r, 'login');
const keyPicture = (r) => keyOf(r, 'picture');
const keySegment = (r) => keyOf(r, 'segment');
/** 16 Mbit/s for a connection: three times more than 1080p needs. */
const segmentRate = () => (isGuarded ? '2m' : '0');

const inWindow = (r) => `${viewer(r)} ${Math.floor(now() / windowSeconds)}`;

function isBlocked(r) {
  return isGuarded && ngx.shared.blocked.has(viewer(r)) ? 'yes' : '';
}

/** nginx asks for it when it writes the log, so the status is already known. */
function strike(r) {
  if (!isGuarded || isBlocked(r)) return '-';
  let count = 0;
  if (r.variables.edge_scanner) count = strikesOfScanner;
  else if (r.status === 429 || (r.status === 403 && r.uri.startsWith('/media/'))) count = 1;
  if (count === 0) return '-';
  const total = ngx.shared.strikes.incr(inWindow(r), count, 0);
  if (total < maxStrikes) return String(total);
  ngx.shared.blocked.set(viewer(r), 1);
  return 'blocked';
}

function read(name) {
  try {
    return fs.readFileSync(`${gate}/${name}`, 'utf8').trim();
  } catch (e) {
    return '';
  }
}

/** What the counter of traffic says about videos: open, or since when they work again. */
function videoState() {
  if (!isGuarded) return { isOpen: true };
  const parts = read('video').split(' ');
  const seconds = Number(parts[1]) - now();
  if (parts[0] === 'open' && seconds > 0 && seconds <= maxPermission) return { isOpen: true };
  if (parts[0] === 'paused' && seconds > 0) return { isOpen: false, seconds, time: parts[2] };
  // The counter does not work, and without it nobody knows how much is spent.
  return { isOpen: false, seconds: 60 };
}

/** Thumbnails are a part of the pages and stay. */
function pause(r) {
  if (r.method !== 'PUT' && kindOf(r.uri) === 'picture') return '';
  return videoState().isOpen ? '' : 'yes';
}

const retryAfter = (r) => (r.status === 503 && pause(r) ? String(videoState().seconds) : '');

function notice() {
  const state = videoState();
  if (state.isOpen) return '';
  const end = /^\d\d:\d\d$/.test(state.time)
    ? `денний ліміт трафіку вичерпано. Вони знову запрацюють о ${state.time} за Києвом.`
    : 'ми вже з’ясовуємо причину. Спробуйте трохи згодом.';
  return `<p class="form-error" role="status">Відео тимчасово недоступні: ${end}</p>`;
}

/** The notice can be put only into a page that is not compressed. */
function acceptEncoding(r) {
  return wantsPage(r) && !videoState().isOpen ? '' : r.headersIn['Accept-Encoding'] || '';
}

// The path of a file starts with "/", so its signature never fits here. With a new code the
// old cookies stop working.
const signCookie = (expires) =>
  crypto.createHmac('sha256', key).update(`access\n${code}\n${expires}`).digest('base64url');

function hasCode(r) {
  const match = new RegExp(`(?:^|;\\s*)${cookieName}=([0-9]{1,12})\\.([\\w-]+)`).exec(r.headersIn.Cookie || '');
  return !!key && !!match && Number(match[1]) > now() && isEqual(match[2], signCookie(match[1]));
}

function isClosed(r) {
  if (!isGuarded || r.uri === '/edge-access' || r.uri === '/robots.txt') return '';
  return Number(read('open-until')) > now() || hasCode(r) ? '' : 'yes';
}

const page = (title, content, head) => `<!doctype html>
<html lang="uk">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
${head || ''}<title>lumen-stream</title>
<style>
body { font: 1rem/1.5 system-ui, sans-serif; max-width: 22rem; margin: 15vh auto; padding: 0 1rem }
input, button { font: inherit; width: 100%; box-sizing: border-box; padding: .6rem; margin-top: .5rem }
</style>
</head>
<body>
<h1>${title}</h1>
${content}
</body>
</html>
`;

const codeForm = (action, message) => `<p>Це навчальний проєкт. Щоб увійти, введіть код доступу.</p>
${message ? `<p role="alert"><strong>${message}</strong></p>` : ''}
<form method="post" action="${action}">
<label>Код доступу
<input name="code" type="password" autocomplete="current-password" required autofocus></label>
<button>Увійти</button>
</form>`;

const wantsPage = (r) => (r.headersIn.Accept || '').indexOf('text/html') >= 0;

function send(r, status, next, message) {
  r.headersOut['Content-Type'] = 'text/html; charset=utf-8';
  r.return(status, page('Сайт закрито', codeForm(`/edge-access?next=${encodeURIComponent(next)}`, message)));
}

function closedPage(r) {
  if (!wantsPage(r)) {
    r.headersOut['Content-Type'] = 'application/json';
    r.return(403, '{"error":"the site is closed, open its main page and enter the code"}');
    return;
  }
  send(r, 403, r.method === 'GET' ? r.variables.request_uri : '/', '');
}

/** The home server is off, or the tunnel is broken. The page asks again by itself. */
function homeDownPage(r) {
  if (!wantsPage(r)) {
    r.headersOut['Content-Type'] = 'application/json';
    r.return(503, '{"error":"the home server does not answer, try again later"}');
    return;
  }
  r.headersOut['Content-Type'] = 'text/html; charset=utf-8';
  r.return(503, page(
    'Сервер тимчасово недоступний',
    '<p>Сторінка сама спробує відкритися ще раз за пів хвилини.</p>',
    '<meta http-equiv="refresh" content="30">\n',
  ));
}

/** Only a path of this site: "//host" and "/\host" lead to another one. */
function safePath(value) {
  return typeof value === 'string' && /^\/(?![\/\\])[\x21-\x7e]*$/.test(value) ? value : '/';
}

function enter(r) {
  const next = safePath(r.args.next);
  if (r.method !== 'POST') {
    send(r, 200, next, '');
    return;
  }
  // Counted before the comparison: after too many attempts the right code does not work either,
  // otherwise the answer would still tell which one is right.
  const attempts = ngx.shared.codes.incr(inWindow(r), 1, 0);
  if (attempts > maxWrongCodes) {
    send(r, 429, next, 'Забагато спроб. Спробуйте за 10 хвилин.');
    return;
  }
  const given = querystring.parse(r.requestText || '').code;
  if (!key || code.length < minCode || typeof given !== 'string' || !isEqual(given.trim(), code)) {
    send(r, 403, next, 'Неправильний код.');
    return;
  }
  ngx.shared.codes.incr(inWindow(r), -1, 0);
  const expires = now() + cookieSeconds;
  const secure = r.variables.scheme === 'https' ? '; Secure' : '';
  r.headersOut['Set-Cookie'] = [
    `${cookieName}=${expires}.${signCookie(expires)}; Path=/; Max-Age=${cookieSeconds}; HttpOnly; SameSite=Lax${secure}`,
  ];
  r.return(303, next);
}

export default {
  access,
  acceptEncoding,
  cacheControl,
  closedPage,
  enter,
  homeDownPage,
  isBlocked,
  isClosed,
  keyAll,
  keyApi,
  keyLogin,
  keyPage,
  keyPicture,
  keySegment,
  network,
  notice,
  pause,
  retryAfter,
  segmentRate,
  strike,
  upload,
};
