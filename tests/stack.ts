import { execFileSync } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { fileURLToPath } from 'node:url';

const script = fileURLToPath(new URL('scripts/stack.sh', import.meta.url));

/** Runs docker compose for the stack of the tests. */
export function compose(...args: string[]): Buffer {
  return execFileSync(script, ['compose', ...args], {
    maxBuffer: 64 * 1024 * 1024,
    stdio: ['ignore', 'pipe', 'pipe'],
  });
}

export function giveRole(email: string, role: 'moderator' | 'admin') {
  compose('exec', '-T', 'api', '/api', 'grant-role', email, role);
}

/** FFmpeg of the worker draws the video, so the tests need no files and no FFmpeg. */
export function makeVideo(seconds: number, size = '640x360'): Buffer {
  return compose(
    'exec',
    '-T',
    'worker',
    'ffmpeg',
    '-v',
    'error',
    '-f',
    'lavfi',
    '-i',
    `testsrc2=size=${size}:rate=25:duration=${seconds}`,
    '-f',
    'mp4',
    '-movflags',
    '+frag_keyframe+empty_moov',
    'pipe:1',
  );
}

/** Every person comes from an own address, as on a real site. */
export function newAddress(): string {
  return `10.${[...randomBytes(3)].join('.')}`;
}

/** A Ukrainian word that no other test and no other run uses. */
export function newWord(): string {
  const letters = 'бгджзклмнптфцчш';
  const vowels = 'аиоу';
  return [...randomBytes(6)]
    .map((n) => letters.charAt(n % letters.length) + vowels.charAt((n >> 4) % vowels.length))
    .join('');
}
