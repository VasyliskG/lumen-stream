import { useEffect, useId, useRef, useState, type ReactNode } from 'react';
import { useMessages } from '../i18n/context.ts';
import { Icon } from '../ui/Icon.tsx';

const rates = [0.5, 0.75, 1, 1.25, 1.5, 1.75, 2];

type Props = {
  rate: number;
  onRate: (rate: number) => void;
  /** The choice of the quality, when there is one. */
  children: ReactNode;
};

/** Speed, quality and the list of keys. It is not a popover, because those stand
 * apart from the player and do not move with it. */
export function PlayerSettings({ rate, onRate, children }: Props) {
  const t = useMessages();
  const [isOpen, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const keys = useRef<HTMLDialogElement>(null);
  const id = useId();

  useEffect(() => {
    if (!isOpen) return undefined;
    function onPointerDown({ target }: PointerEvent) {
      if (target instanceof Node && !box.current?.contains(target)) setOpen(false);
    }
    function onKeyDown({ key }: KeyboardEvent) {
      // The window with the keys closes first.
      if (key !== 'Escape' || keys.current?.open) return;
      if (box.current?.contains(document.activeElement)) button.current?.focus();
      setOpen(false);
    }
    document.addEventListener('pointerdown', onPointerDown);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('pointerdown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [isOpen]);

  return (
    <div ref={box} className="player-settings">
      <button
        ref={button}
        type="button"
        className="icon-button"
        aria-label={t.watch.settings}
        title={t.watch.settings}
        aria-expanded={isOpen}
        aria-controls={id}
        onClick={() => setOpen(!isOpen)}
      >
        <Icon name="settings" />
      </button>
      <div id={id} className="player-panel" hidden={!isOpen}>
        <label htmlFor={`${id}-rate`}>{t.watch.speed}</label>
        <select
          id={`${id}-rate`}
          value={rate}
          onChange={({ target }) => onRate(Number(target.value))}
        >
          {rates.map((value) => (
            <option key={value} value={value}>
              {t.watch.speedOf(value)}
            </option>
          ))}
        </select>
        {children}
        <button
          type="button"
          className="link-button player-keys-button"
          onClick={() => keys.current?.showModal()}
        >
          {t.watch.keys}
        </button>
      </div>
      <dialog ref={keys} className="dialog" aria-labelledby={`${id}-keys`}>
        <h2 id={`${id}-keys`}>{t.watch.keys}</h2>
        <dl className="player-keys">
          {t.watch.keyList.map(({ keys, action }) => (
            <div key={keys}>
              <dt>{keys}</dt>
              <dd>{action}</dd>
            </div>
          ))}
        </dl>
        <button type="button" className="button" onClick={() => keys.current?.close()}>
          {t.common.close}
        </button>
      </dialog>
    </div>
  );
}
