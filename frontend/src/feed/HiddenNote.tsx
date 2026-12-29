import { useId } from 'react';
import { useMessages } from '../i18n/context.ts';
import type { Mark } from './useFeedMarks.ts';

/** Stands in place of a hidden video, so it can be brought back at once. */
export function HiddenNote({ mark, onUndo }: { mark: Mark; onUndo: (mark: Mark) => void }) {
  const t = useMessages();
  const id = useId();
  return (
    <>
      <p id={id}>
        {mark.kind === 'video'
          ? t.interests.videoHidden
          : t.interests.channelHidden(mark.video.channel.title)}
      </p>
      <button
        type="button"
        className="button button-quiet"
        aria-describedby={id}
        // The menu that was open is gone together with the video.
        ref={focusOnce}
        onClick={() => onUndo(mark)}
      >
        {t.interests.undo}
      </button>
    </>
  );
}

const focusOnce = (button: HTMLButtonElement | null) => button?.focus({ preventScroll: true });
