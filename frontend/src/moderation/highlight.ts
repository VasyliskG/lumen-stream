import type { QueueItem } from '../api/client.ts';

/** A part of a text; a marked one is what a rule has found. */
export type Piece = { text: string; isMarked: boolean };

type Range = [start: number, end: number];
type Finding = QueueItem['findings'][number];

/** The same letters as in moderation/internal/policy/match.go: the service compares
 * Latin letters as the Cyrillic ones that they imitate. */
const lookalikes: Record<string, string> = {
  a: '\u0430',
  b: '\u0432',
  c: '\u0441',
  e: '\u0435',
  h: '\u043d',
  i: '\u0456',
  k: '\u043a',
  m: '\u043c',
  o: '\u043e',
  p: '\u0440',
  t: '\u0442',
  x: '\u0445',
  y: '\u0443',
  ï: '\u0457',
  ë: '\u0451',
};
const ownMarks = '\u0439\u0457\u0451';
const apostrophes = "'’‘ʼ`´′";

const linkPattern =
  /(?:[a-z][a-z0-9+.-]*:\/\/|www\.)[^\s,;<>"'()|]+|[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,}\/[^\s,;<>"'()|]+|[\p{L}\p{N}-]+(?:\.[\p{L}\p{N}-]+)*\.(?:(?:com|net|org|info|biz|ua|ru|io|me|tv|gg|cc|xyz|shop|site|online|top)\b|\u0443\u043a\u0440(?!\p{L}))/giu;

/** Letters that stand in a row are one run, because authors repeat them on purpose. */
type Run = { letter: string; count: number };
type Word = { runs: Run[]; start: number; end: number };

function plainLetters(cluster: string): string {
  const text = cluster
    .replace(/\p{Cf}/gu, '')
    .normalize('NFKC')
    .toLowerCase();
  return [...text]
    .map((letter) => {
      if (Object.hasOwn(lookalikes, letter)) return lookalikes[letter];
      if (ownMarks.includes(letter)) return letter;
      return [...letter.normalize('NFD')]
        .filter((part) => !/\p{M}/u.test(part))
        .map((part) => lookalikes[part] ?? part)
        .join('');
    })
    .join('');
}

/** Words as the service compares them, with their places in the text. */
function wordsOf(text: string): Word[] {
  const words: Word[] = [];
  let current: Word | undefined;
  // A letter goes together with its accents and with invisible characters.
  for (const { 0: cluster, index } of text.matchAll(/[^\p{M}][\p{M}\p{Cf}]*|\p{M}+/gu)) {
    for (const letter of plainLetters(cluster)) {
      if (apostrophes.includes(letter)) continue;
      if (!/[\p{L}\p{Nd}]/u.test(letter)) {
        current = undefined;
        continue;
      }
      if (!current) {
        current = { runs: [], start: index, end: index };
        words.push(current);
      }
      current.end = index + cluster.length;
      const last = current.runs.at(-1);
      if (last?.letter === letter) last.count += 1;
      else current.runs.push({ letter, count: 1 });
    }
  }
  return words;
}

const imitates = (word: Word | undefined, stop: Word) =>
  word?.runs.length === stop.runs.length &&
  stop.runs.every(({ letter, count }, i) => {
    const run = word.runs[i];
    return (
      run?.letter === letter && (/\p{Nd}/u.test(letter) ? run.count === count : run.count >= count)
    );
  });

function findPhrase(text: string, phrase: string): Range[] {
  const stop = wordsOf(phrase);
  const last = stop.length - 1;
  if (last < 0) return [];
  const words = wordsOf(text);
  return words.flatMap((word, i): Range[] =>
    stop.every((part, n) => imitates(words[i + n], part))
      ? [[word.start, words[i + last]?.end ?? word.end]]
      : [],
  );
}

/** The word of a finding of the rule for stop words. */
export const foundStopWord = (explanation: string) =>
  /^contains the stop word "(.*)"$/.exec(explanation)?.[1];

/** The stop word that a recognized word is one letter away from. */
export const foundSimilarWord = (explanation: string) =>
  /^sounds like the stop word "(.*)"$/.exec(explanation)?.[1];

/** The numbers of a finding of the rules for links and length. */
export function foundLimit(explanation: string) {
  const match = /^(\d+) (links|characters), the limit is (\d+)$/.exec(explanation);
  return match && { found: Number(match[1]), what: match[2], max: Number(match[3]) };
}

function placesOf(text: string, { explanation }: Finding): Range[] {
  const word = foundStopWord(explanation);
  if (word) return findPhrase(text, word);
  const limit = foundLimit(explanation);
  if (!limit) return [];
  if (limit.what === 'links') {
    return [...text.matchAll(linkPattern)].map(({ 0: link, index }) => [
      index,
      index + link.length,
    ]);
  }
  // The service counts whole characters, an emoji is one of them.
  return [[[...text].slice(0, limit.max).join('').length, text.length]];
}

/** Cuts a text into parts, so that the places found by the rules can be marked. The
 * model judges a text as a whole and has no places. */
export function markFindings(text: string, findings: Finding[]): Piece[] {
  const ranges = findings.flatMap((finding) => placesOf(text, finding)).sort((a, b) => a[0] - b[0]);
  const pieces: Piece[] = [];
  let done = 0;
  for (const [start, end] of ranges) {
    const from = Math.max(start, done);
    if (end <= from) continue;
    if (from > done) pieces.push({ text: text.slice(done, from), isMarked: false });
    pieces.push({ text: text.slice(from, end), isMarked: true });
    done = end;
  }
  if (done < text.length) pieces.push({ text: text.slice(done), isMarked: false });
  return pieces;
}

const nearby = 60;
const shortText = 300;

/** The first marked place with a few words around it. A short text needs no excerpt: the
 * whole of it is in sight. */
export function excerptOf(pieces: Piece[]): Piece[] | undefined {
  const at = pieces.findIndex(({ isMarked }) => isMarked);
  const marked = pieces[at];
  if (!marked || pieces.reduce((sum, { text }) => sum + text.length, 0) <= shortText) return;
  const before = [...(pieces[at - 1]?.text ?? '')];
  const after = [...(pieces[at + 1]?.text ?? '')];
  // Of a text that is too long only the beginning of the extra part is interesting.
  const found = [...marked.text];
  const cut = (letters: string[], isWhole: boolean) => (isWhole ? '' : '…') + letters.join('');
  return [
    { text: cut(before.slice(-nearby), before.length <= nearby && at <= 1), isMarked: false },
    { text: found.slice(0, 2 * nearby).join(''), isMarked: true },
    {
      text: after.slice(0, nearby).join('') + (at + 1 < pieces.length ? '…' : ''),
      isMarked: false,
    },
  ];
}
