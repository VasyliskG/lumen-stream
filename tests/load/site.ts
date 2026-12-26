import { newAddress } from '../stack.ts';

export const site = 'http://localhost:3100';

type Card = { id: string; title: string; durationMs: number };

/** A person who uses the API as the pages do, from an own address. */
export class Person {
  readonly #address = newAddress();
  cookie = '';

  static async signUp(name: string): Promise<Person> {
    const person = new Person();
    const answer = await person.send('POST', '/auth/register', {
      email: `${crypto.randomUUID()}@example.com`,
      password: 'only for the test stack',
      displayName: name,
    });
    person.cookie = answer.headers.getSetCookie()[0]?.split(';')[0] ?? '';
    return person;
  }

  async send(method: string, path: string, body?: unknown): Promise<Response> {
    const answer = await fetch(`${site}/api/v1${path}`, {
      method,
      headers: {
        'X-Forwarded-For': this.#address,
        'Content-Type': 'application/json',
        ...(this.cookie && { Cookie: this.cookie }),
      },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    if (!answer.ok) throw new Error(`${method} ${path}: ${answer.status} ${await answer.text()}`);
    return answer;
  }

  async get<T>(path: string): Promise<T> {
    return (await (await this.send('GET', path)).json()) as T;
  }
}

export async function publishedVideos(): Promise<Card[]> {
  const { items } = await new Person().get<{ items: Card[] }>('/videos?limit=50');
  if (items.length < 10) throw new Error('the catalog is empty, run tests/scripts/stack.sh demo');
  return items;
}

/** The value that the given share of the numbers does not exceed. */
export function percentile(numbers: number[], share: number): number {
  const sorted = numbers.toSorted((a, b) => a - b);
  return sorted[Math.max(0, Math.ceil(share * sorted.length) - 1)] ?? NaN;
}

export async function inParallel<T>(
  count: number,
  threads: number,
  work: (i: number) => Promise<T>,
): Promise<T[]> {
  const results: T[] = [];
  let next = 0;
  await Promise.all(
    Array.from({ length: threads }, async () => {
      for (let i = next++; i < count; i = next++) results[i] = await work(i);
    }),
  );
  return results;
}
