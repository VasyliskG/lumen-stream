import { useId, useRef, type ReactNode, type ToggleEvent } from 'react';
import type { Short, VideoCard } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import type { Messages } from '../i18n/messages.ts';
import { Icon } from '../ui/Icon.tsx';
import type { MarkKind } from './useFeedMarks.ts';

type Recommended = Pick<Short, 'source' | 'similarTo' | 'isSubscribed'> & { video: VideoCard };

type Props = {
  item: Recommended;
  className: string;
  /** What the button shows. */
  children: ReactNode;
  /** The video has just come back, and the button of "Undo" is gone. */
  isFocused: boolean;
  onHide: (kind: MarkKind, video: VideoCard) => void;
};

/** Space between the menu and the edges of the window, in pixels. */
const edge = 8;

function reasonOf({ source, similarTo }: Recommended, t: Messages): string {
  if (similarTo !== null && source === 'item_based') return t.interests.itemBasedOn(similarTo);
  if (similarTo !== null && source === 'content') return t.interests.contentOn(similarTo);
  return t.interests.reasons[source];
}

/** Tells why a video is recommended and lets a signed-in viewer refuse it. */
export function RecommendationMenu({ item, className, children, isFocused, onHide }: Props) {
  const t = useMessages();
  const { video, isSubscribed } = item;
  const id = useId();
  const titleId = useId();
  const button = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  const dialog = useRef<HTMLDialogElement>(null);

  /** The menu lies over the whole page, so its place follows from the button. */
  function place(event: ToggleEvent) {
    if (event.newState !== 'open' || !menu.current || !button.current) return;
    const from = button.current.getBoundingClientRect();
    const { offsetWidth: width, offsetHeight: height } = menu.current;
    const { clientWidth, clientHeight } = document.documentElement;
    const isBelow = from.bottom + height + edge <= clientHeight;
    const top = isBelow ? from.bottom : Math.max(edge, from.top - height);
    const left = Math.max(edge, Math.min(from.right - width, clientWidth - width - edge));
    // With the page, not with the window: the card moves away and the menu goes with it.
    menu.current.style.top = `${top + window.scrollY}px`;
    menu.current.style.left = `${left + window.scrollX}px`;
  }

  return (
    <>
      <button
        ref={button}
        type="button"
        className={className}
        popoverTarget={id}
        aria-label={t.interests.menu(video.title)}
        // eslint-disable-next-line jsx-a11y-x/no-autofocus
        autoFocus={isFocused}
      >
        {children}
      </button>
      <div ref={menu} id={id} popover="auto" className="menu menu-placed" onToggle={place}>
        <p className="menu-title">{t.interests.why}</p>
        <p className="menu-text">{reasonOf(item, t)}</p>
        <button type="button" className="menu-item" onClick={() => onHide('video', video)}>
          <Icon name="blocked" />
          {t.interests.hideVideo}
        </button>
        <button
          type="button"
          className="menu-item"
          onClick={() => {
            if (!isSubscribed) return onHide('channel', video);
            menu.current?.hidePopover?.();
            dialog.current?.showModal();
          }}
        >
          <Icon name="close" />
          {t.interests.hideChannel}
        </button>
      </div>
      <dialog ref={dialog} className="dialog" aria-labelledby={titleId}>
        <h2 id={titleId}>{t.interests.subscribedQuestion(video.channel.title)}</h2>
        <p>{t.interests.subscribedText}</p>
        <div className="form-actions">
          <button type="button" className="button" onClick={() => onHide('channel', video)}>
            {t.interests.hideChannel}
          </button>
          <button type="button" className="link-button" onClick={() => dialog.current?.close()}>
            {t.common.cancel}
          </button>
        </div>
      </dialog>
    </>
  );
}
