import { useEffect, useRef, useState } from 'react';
import type { Post } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { Icon } from '../ui/Icon.tsx';

/** The images of a post. Each one opens in full over the page. */
export function PostImages({ images }: Pick<Post, 'images'>) {
  const t = useMessages();
  const [opened, setOpened] = useState<number | null>(null);
  const dialog = useRef<HTMLDialogElement>(null);
  const shown = opened === null ? undefined : images[opened];

  useEffect(() => {
    if (opened !== null && !dialog.current?.open) dialog.current?.showModal();
  }, [opened]);

  if (images.length === 0) return null;
  const name = (i: number) => t.community.image(i + 1, images.length);
  /** Opens the neighbour and goes around at the ends. */
  const step = (by: number) =>
    setOpened((old) => (old === null ? null : (old + by + images.length) % images.length));

  return (
    <>
      <ul className="post-images" data-count={images.length}>
        {images.map(({ id, url, width, height }, i) => (
          <li key={id}>
            {url ? (
              <button
                type="button"
                className="post-image"
                aria-label={t.community.openImage(i + 1, images.length)}
                onClick={() => setOpened(i)}
              >
                {/* The size keeps the place while the image loads. */}
                <img
                  src={url}
                  alt=""
                  width={width ?? undefined}
                  height={height ?? undefined}
                  loading="lazy"
                />
              </button>
            ) : (
              <p className="post-image-waiting">
                <Icon name="image" />
                <span className="visually-hidden">{t.community.imageWaits}</span>
              </p>
            )}
          </li>
        ))}
      </ul>
      <dialog
        ref={dialog}
        className="dialog post-image-dialog"
        aria-label={t.community.images}
        onClose={() => setOpened(null)}
      >
        {opened !== null && (
          <>
            {shown?.url && <img src={shown.url} alt={name(opened)} />}
            <div className="form-actions">
              {images.length > 1 && (
                <>
                  <button type="button" className="button button-quiet" onClick={() => step(-1)}>
                    {t.community.previousImage}
                  </button>
                  <button type="button" className="button button-quiet" onClick={() => step(1)}>
                    {t.community.nextImage}
                  </button>
                </>
              )}
              <button
                type="button"
                className="button button-quiet"
                onClick={() => dialog.current?.close()}
              >
                {t.common.close}
              </button>
            </div>
          </>
        )}
      </dialog>
    </>
  );
}
