import { useEffect, useRef, useState } from 'react';
import { useMessages } from '../i18n/context.ts';
import { Icon } from '../ui/Icon.tsx';
import { Key } from './Key.tsx';
import { useQueueKeys } from './useQueueKeys.ts';

type Props = { urls: string[]; isSensitive: boolean };

/** Frames of a video. Sensitive ones are blurred until the moderator opens them. */
export function Frames({ urls, isSensitive }: Props) {
  const t = useMessages();
  const [isBlurred, setBlurred] = useState(isSensitive);
  // The links to the frames may have expired.
  const [failed, setFailed] = useState<number[]>([]);
  const [opened, setOpened] = useState<number | null>(null);
  const dialog = useRef<HTMLDialogElement>(null);

  useQueueKeys({ f: () => isSensitive && setBlurred((old) => !old) });

  useEffect(() => {
    if (opened !== null && !dialog.current?.open) dialog.current?.showModal();
  }, [opened]);

  /** Opens the neighbour and goes around at the ends. */
  const step = (by: number) =>
    setOpened((old) => (old === null ? null : (old + by + urls.length) % urls.length));

  return (
    <section className="queue-frames" aria-label={t.moderation.frames}>
      {isSensitive && (
        <p className="frames-warning">
          <span>{isBlurred ? t.moderation.framesBlurred : t.moderation.framesOpen}</span>
          <button
            type="button"
            className="button button-quiet"
            aria-keyshortcuts="F"
            onClick={() => setBlurred(!isBlurred)}
          >
            {isBlurred ? t.moderation.showFrames : t.moderation.blurFrames}
            <Key letter="F" />
          </button>
        </p>
      )}
      <ul className="frames">
        {urls.map((url, i) => (
          <li key={url}>
            {failed.includes(i) ? (
              <p className="frame-missing">{t.moderation.frameFailed(i + 1)}</p>
            ) : (
              <button
                type="button"
                className={`frame${isBlurred ? ' frame-blurred' : ''}`}
                aria-disabled={isBlurred}
                aria-label={t.moderation.openFrame(i + 1)}
                onClick={() => {
                  if (!isBlurred) setOpened(i);
                }}
              >
                <img
                  src={url}
                  alt=""
                  loading="lazy"
                  onError={() => setFailed((old) => [...old, i])}
                />
              </button>
            )}
          </li>
        ))}
      </ul>
      <dialog
        ref={dialog}
        className="dialog frame-dialog"
        aria-label={opened === null ? t.moderation.frames : t.moderation.frame(opened + 1)}
        onClose={() => setOpened(null)}
      >
        {opened !== null && (
          <>
            <img src={urls[opened]} alt={t.moderation.frame(opened + 1)} />
            <div className="form-actions">
              <button type="button" className="button button-quiet" onClick={() => step(-1)}>
                {t.moderation.previousFrame}
              </button>
              <button type="button" className="button button-quiet" onClick={() => step(1)}>
                {t.moderation.nextFrame}
              </button>
              <span className="queue-facts">{t.moderation.frameOf(opened + 1, urls.length)}</span>
              <button
                type="button"
                className="icon-button frame-close"
                aria-label={t.common.close}
                onClick={() => {
                  dialog.current?.close();
                  setOpened(null);
                }}
              >
                <Icon name="close" />
              </button>
            </div>
          </>
        )}
      </dialog>
    </section>
  );
}
