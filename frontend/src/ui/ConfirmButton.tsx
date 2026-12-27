import { useId, useRef, useState } from 'react';
import { useMessages, useText } from '../i18n/context.ts';
import type { Text } from '../i18n/messages.ts';

type Props = {
  label: string;
  /** The label with the name of the object, for screen readers. */
  fullLabel?: string;
  /** The button in the dialog, when the question makes a shorter label clear. */
  confirmLabel?: string;
  question: string;
  text: string;
  isDanger?: boolean;
  /** Does the work. A returned text tells what went wrong, and null means that the
   * session has ended and there is nothing to tell. */
  onConfirm: () => Promise<Text | null | undefined>;
  /** Runs after the dialog is closed, so it may move the focus. */
  onDone?: () => void;
};

/** A button that asks before it acts. */
export function ConfirmButton(props: Props) {
  const { label, fullLabel, confirmLabel = label, question, text, isDanger, onConfirm } = props;
  const t = useMessages();
  const dialog = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const [failure, setFailure] = useText();
  const [isPending, setPending] = useState(false);

  async function confirm() {
    setFailure();
    setPending(true);
    const problem = await onConfirm();
    setPending(false);
    if (problem) {
      setFailure(problem);
      return;
    }
    dialog.current?.close();
    if (problem === undefined) props.onDone?.();
  }

  return (
    <>
      <button
        type="button"
        className={`link-button${isDanger ? ' danger' : ''}`}
        aria-label={fullLabel}
        onClick={() => {
          setFailure();
          dialog.current?.showModal();
        }}
      >
        {label}
      </button>
      <dialog ref={dialog} className="dialog" aria-labelledby={titleId}>
        <h2 id={titleId}>{question}</h2>
        <p>{text}</p>
        <div role="alert">{failure && <p className="form-error">{failure}</p>}</div>
        <div className="form-actions">
          <button
            type="button"
            className={`button${isDanger ? ' button-danger' : ''}`}
            disabled={isPending}
            onClick={() => void confirm()}
          >
            {confirmLabel}
          </button>
          <button type="button" className="link-button" onClick={() => dialog.current?.close()}>
            {t.common.cancel}
          </button>
        </div>
      </dialog>
    </>
  );
}
