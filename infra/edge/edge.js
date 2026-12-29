// Checks the signature that the platform adds to links (backend/internal/storage/link.go).
import crypto from 'crypto';

const key = process.env.EDGE_KEY;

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
  return Math.max(0, Number(expires) - Math.floor(Date.now() / 1000));
}

/** An upload has only the signature of the storage, which checks it at home. */
function access(r) {
  return r.method === 'PUT' || secondsLeft(r) > 0 ? 'yes' : '';
}

/** The headers of a file in the cache are from its first link, so the time is counted again. */
function cacheControl(r) {
  if (r.method === 'PUT' || (r.status !== 200 && r.status !== 206 && r.status !== 304)) return 'no-store';
  const scope = r.uri.endsWith('.jpg') ? 'public' : 'private';
  return `${scope}, max-age=${secondsLeft(r)}, immutable`;
}

export default { access, cacheControl };
