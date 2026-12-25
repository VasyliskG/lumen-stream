/** What the server says. The events have no data: the pages ask the API again. */
type LiveEvent = 'notification' | 'video_status' | 'comment' | 'sync';
const liveEvents: LiveEvent[] = ['notification', 'video_status', 'comment', 'sync'];

export type StreamHandlers = {
  onEvent: (event: LiveEvent) => void;
  /** False means that nothing comes, so the page has to ask by itself. */
  onLive: (isLive: boolean) => void;
  /** The server refused the stream, for example because the session has ended. */
  onRefused?: () => void;
  onPing?: () => void;
};

/** The server sends something every 25 seconds. A longer silence is a dead connection. */
const silenceLimit = 65_000;
const firstRetry = 5_000;
// With the random part it is still shorter than the silence limit. Otherwise other
// tabs would take the stream away from a tab that only waits for the server.
const lastRetry = 40_000;

/** Calls the function when nothing has been heard for too long. */
function watchSilence(onSilence: () => void) {
  let timer: ReturnType<typeof setTimeout> | undefined;
  return {
    heard() {
      clearTimeout(timer);
      timer = setTimeout(onSilence, silenceLimit);
    },
    stop: () => clearTimeout(timer),
  };
}

/** Opens a stream and keeps it open. Returns a function that closes it. */
export function openStream(path: string, handlers: StreamHandlers): () => void {
  if (!('EventSource' in window)) {
    handlers.onLive(false);
    return () => undefined;
  }
  let source: EventSource;
  let retry: ReturnType<typeof setTimeout> | undefined;
  let delay = firstRetry;
  const silence = watchSilence(() => {
    handlers.onLive(false);
    source.close();
    connect();
  });

  function connect() {
    source = new EventSource(`/api/v1${path}`);
    silence.heard();
    source.onopen = () => {
      delay = firstRetry;
      silence.heard();
      handlers.onLive(true);
    };
    source.onerror = () => {
      handlers.onLive(false);
      // After a broken connection the browser tries again itself, after an answer
      // with an error it does not.
      if (source.readyState !== EventSource.CLOSED) return;
      silence.stop();
      retry = setTimeout(connect, delay * (1 + Math.random() / 2));
      delay = Math.min(delay * 2, lastRetry);
      handlers.onRefused?.();
    };
    source.addEventListener('ping', () => {
      silence.heard();
      handlers.onPing?.();
    });
    for (const event of liveEvents) {
      source.addEventListener(event, () => {
        silence.heard();
        handlers.onEvent(event);
      });
    }
  }
  connect();

  return () => {
    clearTimeout(retry);
    silence.stop();
    source.close();
  };
}

type Message = LiveEvent | 'hello' | 'live' | 'off' | 'ping';

/**
 * Shares one stream between all tabs. A browser opens about six connections to a
 * site, so a stream in every tab would leave none for the pages. The tab that
 * holds the lock has the stream and passes the events to the others. When it is
 * closed, the browser gives the lock to the next tab.
 */
export function shareStream(path: string, handlers: StreamHandlers): () => void {
  // Locks work only with HTTPS and on localhost. Without them the pages poll.
  if (!('locks' in navigator) || !('BroadcastChannel' in window)) {
    handlers.onLive(false);
    return () => undefined;
  }
  const name = `live${path}`;
  const channel = new BroadcastChannel(name);
  let request: AbortController | undefined;
  let closeStream: (() => void) | undefined;
  let isLive = false;

  // Phones freeze hidden tabs, and a frozen tab keeps the lock. The visible tab
  // takes it away then.
  const silence = watchSilence(() => {
    setLive(false);
    if (closeStream) return;
    if (document.visibilityState === 'visible') lead({ steal: true });
    else silence.heard();
  });

  function setLive(next: boolean) {
    if (isLive === next) return;
    isLive = next;
    handlers.onLive(next);
  }

  function receive(message: Message) {
    if (message === 'hello') {
      if (closeStream) channel.postMessage(isLive ? 'live' : 'off');
      return;
    }
    silence.heard();
    setLive(message !== 'off');
    if (message !== 'live' && message !== 'off' && message !== 'ping') handlers.onEvent(message);
  }

  function tell(message: Message) {
    channel.postMessage(message);
    receive(message);
  }

  function lead({ steal }: { steal: boolean }) {
    request?.abort();
    const own = new AbortController();
    request = own;
    const hold = () =>
      new Promise<void>((release) => {
        // The page may be gone while the browser was giving the lock.
        if (own.signal.aborted) return release();
        own.signal.addEventListener('abort', () => release());
        closeStream = openStream(path, {
          onEvent: tell,
          onLive: (live) => tell(live ? 'live' : 'off'),
          onPing: () => tell('ping'),
          onRefused: handlers.onRefused,
        });
      });
    navigator.locks
      .request(name, steal ? { steal } : { signal: own.signal }, hold)
      .catch(() => undefined) // aborted here or stolen by another tab
      .then(() => {
        if (request !== own) return;
        closeStream?.();
        closeStream = undefined;
        // The pause protects from a loop if the browser refuses the lock at once.
        setTimeout(() => {
          if (request === own) lead({ steal: false });
        }, 1000);
      });
  }

  channel.onmessage = ({ data }: MessageEvent<Message>) => receive(data);
  silence.heard();
  channel.postMessage('hello');
  lead({ steal: false });

  return () => {
    const own = request;
    request = undefined;
    own?.abort();
    closeStream?.();
    closeStream = undefined;
    silence.stop();
    channel.close();
    setLive(false);
  };
}
