import type { QueryClient } from '@tanstack/react-query';
import { api, ApiError, unwrap, type VideoInput } from '../api/client.ts';
import { categoriesQuery, studioKey } from '../api/queries.ts';
import { uploads } from './uploads.ts';

/** "my-trip_2026.mp4" becomes "my trip 2026". */
export function titleFrom(file: File): string {
  return file.name
    .replace(/\.[^.]+$/, '')
    .replace(/[_-]+/g, ' ')
    .trim()
    .slice(0, 120);
}

/**
 * Sends the file while the author still fills in the form. The server needs a video
 * before a file, so the video gets the name of the file and any category at first.
 * Its processing starts only after save(): without the words of the author nothing
 * can be published.
 */
export class Draft {
  readonly #queryClient: QueryClient;
  readonly #saved: Promise<void>;
  #isOld: boolean;
  #release = () => {};
  #id: Promise<string | undefined> = Promise.resolve(undefined);
  #file: File | null = null;
  #sending = Promise.resolve();
  #isKept = false;

  /** `videoId` is a video that is left from another visit and has no file yet. */
  constructor(queryClient: QueryClient, videoId?: string) {
    this.#queryClient = queryClient;
    this.#isOld = Boolean(videoId);
    this.#id = Promise.resolve(videoId);
    this.#saved = new Promise((resolve) => {
      this.#release = resolve;
    });
  }

  /** Returns the video that gets the file, if it is already possible to send it. */
  async send(file: File | null): Promise<string | undefined> {
    this.#file = file;
    if (file) this.#id = this.#id.then((id) => id ?? this.#create(file));
    const id = await this.#id;
    // The author has already chosen another file, sent the form or left the page.
    if (this.#file !== file || this.#isKept || !id) return id;
    if (file) this.#sending = uploads.start(id, file, this.#refresh, this.#saved);
    else uploads.cancel(id);
    return id;
  }

  /** Saves the form and lets the server process the file. */
  async save(input: VideoInput, file: File): Promise<void> {
    this.#isKept = true;
    try {
      let id = await this.#id;
      if (id) {
        await unwrap(
          api.PUT('/studio/videos/{videoId}', { params: { path: { videoId: id } }, body: input }),
        );
      } else {
        id = (await unwrap(api.POST('/studio/videos', { body: input }))).id;
      }
      this.#release();
      const upload = uploads.get(id);
      if (upload?.file !== file) void uploads.start(id, file, this.#refresh);
      // Only a short request is left. Without it the list could show the old status.
      else if (upload.isSent) await this.#sending;
      this.#refresh();
    } catch (error) {
      this.#isKept = false;
      if (error instanceof ApiError && error.status === 404) {
        // Deleted in another tab. The next attempt creates a new video.
        const id = await this.#id;
        if (id) uploads.cancel(id);
        this.#id = Promise.resolve(undefined);
        this.#isOld = false;
      }
      throw error;
    }
  }

  /** The author has left the form, so the list must not keep a video without a file. */
  async discard(): Promise<void> {
    if (this.#isKept) return;
    this.#file = null;
    const id = await this.#id;
    if (!id) return;
    uploads.cancel(id);
    // The author has seen it in the list and can delete it there.
    if (this.#isOld) return;
    this.#id = Promise.resolve(undefined);
    try {
      await unwrap(api.DELETE('/studio/videos/{videoId}', { params: { path: { videoId: id } } }));
    } catch {
      // The video stays in the list without a file, and the author can delete it there.
    }
    this.#refresh();
  }

  readonly #refresh = () => void this.#queryClient.invalidateQueries({ queryKey: studioKey });

  async #create(file: File): Promise<string | undefined> {
    try {
      const [category] = await this.#queryClient.ensureQueryData(categoriesQuery);
      if (!category) return undefined;
      const body = { title: titleFrom(file), description: '', categoryId: category.id, tags: [] };
      return (await unwrap(api.POST('/studio/videos', { body }))).id;
    } catch {
      return undefined; // save() tries again and shows the error
    }
  }
}
