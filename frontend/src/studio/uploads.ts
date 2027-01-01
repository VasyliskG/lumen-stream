import { useSyncExternalStore } from 'react';
import { api, ApiError, unwrap, type SourceType } from '../api/client.ts';
import type { Text } from '../i18n/messages.ts';
import { errorMessage } from '../ui/errorMessage.ts';

const maxFileSize = 500 * (1 << 20);

const typeByExtension: Record<string, SourceType> = {
  mp4: 'video/mp4',
  m4v: 'video/mp4',
  mov: 'video/quicktime',
  webm: 'video/webm',
  mkv: 'video/x-matroska',
};

export const acceptedFiles = Object.keys(typeByExtension)
  .map((extension) => `.${extension}`)
  .join(',');

/** Browsers do not know the type of every container, so the extension decides. */
function sourceType(file: File): SourceType | undefined {
  return typeByExtension[file.name.split('.').pop()?.toLowerCase() ?? ''];
}

export function checkFile(file: File | null): Text | undefined {
  if (!file || file.size === 0) return (t) => t.studio.fileRequired;
  if (!sourceType(file)) return (t) => t.studio.fileType;
  if (file.size > maxFileSize) return (t) => t.studio.fileLarge;
  return undefined;
}

export type Upload = {
  file: File;
  /** From 0 to 1. */
  progress: number;
  /** The storage has the whole file. */
  isSent?: boolean;
  error?: Text;
};

type Entry = {
  upload: Upload;
  abort: AbortController;
  onChange: () => void;
  saved?: Promise<void>;
};

/**
 * Uploads that are running now. They live outside the pages, so the author can
 * open other pages of the site while a file is being sent.
 */
class Uploads {
  readonly #entries = new Map<string, Entry>();
  readonly #listeners = new Set<() => void>();

  subscribe = (listener: () => void) => {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };

  get(videoId: string): Upload | undefined {
    return this.#entries.get(videoId)?.upload;
  }

  /**
   * Sends the file and queues its processing. onChange is called at the end. The
   * processing waits for `saved`, when the author is still writing about the video.
   */
  async start(
    videoId: string,
    file: File,
    onChange: () => void,
    saved?: Promise<void>,
  ): Promise<void> {
    this.cancel(videoId);
    const entry: Entry = {
      upload: { file, progress: 0 },
      abort: new AbortController(),
      onChange,
      saved,
    };
    this.#entries.set(videoId, entry);
    this.#notify();
    const { signal } = entry.abort;
    const params = { path: { videoId } };
    try {
      const contentType = sourceType(file);
      if (!contentType) throw new Error('unsupported file');
      const target = await unwrap(
        api.POST('/studio/videos/{videoId}/upload', {
          params,
          body: { contentType, sizeBytes: file.size },
          signal,
        }),
      );
      await put(target.url, file, contentType, signal, (progress) =>
        this.#update(videoId, entry, { progress }),
      );
      this.#update(videoId, entry, { progress: 1, isSent: true });
      await saved;
      await unwrap(api.POST('/studio/videos/{videoId}/upload/complete', { params, signal }));
      if (this.#entries.get(videoId) === entry) this.#entries.delete(videoId);
    } catch (error) {
      if (signal.aborted) return;
      this.#update(videoId, entry, { error: uploadError(error) });
    }
    this.#notify();
    onChange();
  }

  retry(videoId: string) {
    const entry = this.#entries.get(videoId);
    if (entry) void this.start(videoId, entry.upload.file, entry.onChange, entry.saved);
  }

  cancel(videoId: string) {
    this.#entries.get(videoId)?.abort.abort();
    if (this.#entries.delete(videoId)) this.#notify();
  }

  cancelAll() {
    for (const videoId of [...this.#entries.keys()]) this.cancel(videoId);
  }

  #update(videoId: string, entry: Entry, change: Partial<Upload>) {
    if (this.#entries.get(videoId) !== entry) return;
    entry.upload = { ...entry.upload, ...change };
    this.#notify();
  }

  #notify() {
    const running = [...this.#entries.values()].some(({ upload }) => !upload.error);
    if (running) window.addEventListener('beforeunload', warnBeforeLeaving);
    else window.removeEventListener('beforeunload', warnBeforeLeaving);
    for (const listener of this.#listeners) listener();
  }
}

/** The browser asks for confirmation when the tab is closed during an upload. */
function warnBeforeLeaving(event: BeforeUnloadEvent) {
  event.preventDefault();
}

export const uploads = new Uploads();

export function useUpload(videoId: string): Upload | undefined {
  return useSyncExternalStore(uploads.subscribe, () => uploads.get(videoId));
}

class StorageError extends Error {}

/** fetch cannot report the progress of an upload, XMLHttpRequest can. */
export function put(
  url: string,
  file: File,
  contentType: string,
  signal: AbortSignal,
  onProgress: (progress: number) => void,
): Promise<void> {
  return new Promise((resolve, reject) => {
    signal.throwIfAborted();
    const request = new XMLHttpRequest();
    signal.addEventListener('abort', () => request.abort(), { once: true });
    request.upload.onprogress = (event) => onProgress(event.loaded / file.size);
    request.onload = () => {
      if (request.status >= 200 && request.status < 300) resolve();
      else reject(new StorageError(`HTTP ${request.status}`));
    };
    request.onerror = () => reject(new TypeError('network error'));
    request.onabort = () => reject(new DOMException('aborted', 'AbortError'));
    request.open('PUT', url);
    request.setRequestHeader('Content-Type', contentType);
    request.send(file);
  });
}

export function uploadError(error: unknown): Text {
  if (error instanceof StorageError) {
    return (t) => t.studio.storageRefused;
  }
  if (error instanceof ApiError && error.status === 409) {
    return (t) => t.studio.alreadyUploaded;
  }
  return errorMessage(error);
}
