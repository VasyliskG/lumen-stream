import { useEffect, useRef, useState } from 'react';
import { api, unwrap, type Post, type PostImageType } from '../api/client.ts';
import type { Text } from '../i18n/messages.ts';
import { put, uploadError } from '../studio/uploads.ts';

export const maxImages = 4;
const maxFileSize = 10 * (1 << 20);

// An object, so TypeScript notices a type that is missing here.
const types: Record<PostImageType, true> = {
  'image/jpeg': true,
  'image/png': true,
  'image/webp': true,
};
export const acceptedImages = Object.keys(types).join(',');

const isImageType = (type: string): type is PostImageType => Object.hasOwn(types, type);

export type ImageDraft = {
  key: string;
  /** An image that the post has already. */
  url?: string | null;
  /** A file from the device of the author. */
  file?: File;
  /** The storage has the image. */
  id?: string;
  /** From 0 to 1. */
  progress?: number;
  error?: Text;
};

type Sending = { abort: AbortController; id: Promise<string | undefined> };

/** The images of a form. A file is sent at once, while the author writes the text. */
export function useImageUploads(initial: Post['images']) {
  const [images, setImages] = useState<ImageDraft[]>(() =>
    initial.map(({ id, url }) => ({ key: id, id, url })),
  );
  const sending = useRef(new Map<string, Sending>());

  useEffect(() => {
    const all = sending.current;
    return () => all.forEach(({ abort }) => abort.abort());
  }, []);

  function update(key: string, change: Partial<ImageDraft>) {
    setImages((old) => old.map((image) => (image.key === key ? { ...image, ...change } : image)));
  }

  async function send(key: string, file: File, contentType: PostImageType, signal: AbortSignal) {
    try {
      const { id, url } = await unwrap(
        api.POST('/studio/post-images', { body: { contentType, sizeBytes: file.size }, signal }),
      );
      await put(url, file, contentType, signal, (progress) => update(key, { progress }));
      update(key, { id });
      return id;
    } catch (error) {
      if (!signal.aborted) update(key, { error: uploadError(error) });
      return undefined;
    }
  }

  /** Takes the files that fit and returns what is wrong with the others. */
  function add(files: File[]): Text | undefined {
    let problem: Text | undefined;
    const added: ImageDraft[] = [];
    for (const file of files) {
      const { type } = file;
      if (!isImageType(type)) {
        problem = (t) => t.community.imageType;
      } else if (file.size > maxFileSize) {
        problem = (t) => t.community.imageLarge;
      } else if (images.length + added.length >= maxImages) {
        problem = (t) => t.community.tooManyImages(maxImages);
      } else {
        const key = crypto.randomUUID();
        const abort = new AbortController();
        sending.current.set(key, { abort, id: send(key, file, type, abort.signal) });
        added.push({ key, file, progress: 0 });
      }
    }
    setImages((old) => [...old, ...added]);
    return problem;
  }

  function remove(key: string) {
    sending.current.get(key)?.abort.abort();
    sending.current.delete(key);
    setImages((old) => old.filter((image) => image.key !== key));
  }

  /** Waits for the files. Undefined means that one of them was not sent. */
  async function ready(): Promise<string[] | undefined> {
    const ids = await Promise.all(images.map(({ key, id }) => id ?? sending.current.get(key)?.id));
    return ids.every((id) => id !== undefined) ? ids : undefined;
  }

  return { images, add, remove, ready };
}
