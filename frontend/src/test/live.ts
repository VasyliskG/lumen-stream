import { act } from '@testing-library/react';
import { vi } from 'vitest';

/** Stands for EventSource: tests decide what the server says. */
export class FakeEventSource extends EventTarget {
  static CLOSED = 2;
  static all: FakeEventSource[] = [];
  readyState = 0;
  onopen?: () => void;
  onerror?: () => void;
  readonly url: string;

  constructor(url: string) {
    super();
    this.url = url;
    FakeEventSource.all.push(this);
  }
  close() {
    this.readyState = 2;
  }
  open() {
    this.readyState = 1;
    this.onopen?.();
  }
  say(event: string) {
    this.dispatchEvent(new Event(event));
  }
  /** The browser tries again after a broken connection, but not after a refusal. */
  fail({ refused }: { refused: boolean }) {
    this.readyState = refused ? 2 : 0;
    this.onerror?.();
  }

  static opened(path: string) {
    return this.all.filter((s) => s.url === `/api/v1${path}` && s.readyState !== this.CLOSED);
  }
}

type Waiting = { start: () => void; isStolen?: boolean };

/** Stands for the Web Locks API, with one lock. */
class FakeLocks {
  #holder: { reject: (error: Error) => void } | undefined;
  #queue: Waiting[] = [];

  request(
    _name: string,
    options: { steal?: boolean; signal?: AbortSignal },
    hold: () => Promise<void>,
  ): Promise<void> {
    return new Promise((resolve, reject) => {
      const holder = { reject };
      const waiting = {
        start: () => {
          this.#holder = holder;
          void hold().then(() => {
            resolve();
            if (this.#holder === holder) this.#next();
          });
        },
      };
      options.signal?.addEventListener('abort', () => {
        if (!this.#queue.includes(waiting)) return;
        this.#queue = this.#queue.filter((other) => other !== waiting);
        reject(new DOMException('aborted', 'AbortError'));
      });
      if (options.steal) {
        this.#holder?.reject(new DOMException('stolen', 'AbortError'));
        waiting.start();
      } else {
        this.#queue.push(waiting);
        if (!this.#holder) this.#next();
      }
    });
  }

  #next() {
    this.#holder = undefined;
    this.#queue.shift()?.start();
  }
}

/** Gives the test a browser with streams. */
export function mockStreams() {
  FakeEventSource.all = [];
  vi.stubGlobal('EventSource', FakeEventSource);
  Object.defineProperty(navigator, 'locks', { value: new FakeLocks(), configurable: true });
}

export function removeStreams() {
  Reflect.deleteProperty(navigator, 'locks');
}

/** Waits for the stream of the page and lets it do something. */
export async function onStream(path: string, change: (source: FakeEventSource) => void) {
  const source = await vi.waitUntil(() => FakeEventSource.opened(path)[0]);
  act(() => change(source));
}
